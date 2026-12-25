package kt

// Bitrix24 and the request queue's timed work: writing a request and a number to Bitrix24 (a job, only when an
// admin has turned writing on), linking app requests to the KT items Bitrix24's robots make, reading flight
// dates, and the visit and flight reminders.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// KindBitrix writes one deal's request or number to Bitrix24.
const KindBitrix = "kt.bitrix"

type bitrixJob struct {
	DealID string `json:"dealId"`
	Step   string `json:"step"` // request | record
}

// ulaanbaatar: before the flight, visit times and their reminders are Mongolian time.
var ulaanbaatar = func() *time.Location {
	if z, err := time.LoadLocation("Asia/Ulaanbaatar"); err == nil {
		return z
	}
	return time.FixedZone("ULAT", 8*3600)
}()

// flightEvery: how often an open request's flight date is read again from Bitrix24.
const flightEvery = 6 * time.Hour

// perHour caps the Bitrix24 reads one hourly run makes for linking and flight dates.
const perHour = 40

type syncDeal struct {
	ID, Status    string
	Contact       *int64
	EntityType    *int
	ItemID        *int64
	Number        *string
	Fee           *float64
	FeeCurrency   *string
	Signed, Given *time.Time
}

func (m *Module) loadSyncDeal(ctx context.Context, q querier, id string) (syncDeal, error) {
	var d syncDeal
	err := q.QueryRow(ctx, `
		select d.id::text, d.status, s.bitrix_contact_id, d.bitrix_entity_type, d.bitrix_item_id, d.korean_number,
		       d.connection_fee::float8, d.connection_fee_currency, d.signed_on, d.sim_handed_on
		from app.kt_deals d join app.students s on s.account_id = d.student_id where d.id = $1`, id).
		Scan(&d.ID, &d.Status, &d.Contact, &d.EntityType, &d.ItemID, &d.Number, &d.Fee, &d.FeeCurrency, &d.Signed, &d.Given)
	return d, err
}

func (m *Module) setSync(ctx context.Context, id, state, msg string) error {
	_, err := m.d.DB.Exec(ctx, `update app.kt_deals set bitrix_sync = $2, bitrix_error = $3 where id = $1`, id, state, msg)
	return err
}

// runBitrixJob never asks the queue to retry: a failure is kept on the deal (bitrix_error) and the agent retries
// from the deal, so a broken item isn't written to every few minutes.
func (m *Module) runBitrixJob(ctx context.Context, payload json.RawMessage) error {
	var j bitrixJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return nil //nolint:nilerr // a broken payload can't be retried into shape: drop it
	}
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	d, err := m.loadSyncDeal(ctx, m.d.DB, j.DealID)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.Bitrix.Write || m.feed == nil {
		return m.setSync(ctx, d.ID, "none", "")
	}
	if d.Status == "cancelled" || d.Status == "ended" {
		return m.setSync(ctx, d.ID, "none", "")
	}
	if d.Contact == nil {
		return m.setSync(ctx, d.ID, "failed", "the student isn't linked to a Bitrix24 contact yet")
	}
	if d.ItemID == nil {
		linked, err := m.linkItem(ctx, d)
		if err != nil {
			return m.setSync(ctx, d.ID, "failed", "Bitrix24: "+err.Error())
		}
		if linked != nil {
			d.EntityType, d.ItemID = &linked.EntityType, &linked.ID
		}
	}
	switch j.Step {
	case "request":
		if d.ItemID != nil {
			return m.setSync(ctx, d.ID, "done", "") // a consultant had started it already: linked, nothing to write
		}
		if _, err := m.feed.KTRequest(ctx, *d.Contact); err != nil {
			if errors.Is(err, ErrNotInBitrix) {
				return m.setSync(ctx, d.ID, "failed", "the student has no Bitrix24 item at a stage that takes a KT request")
			}
			return m.setSync(ctx, d.ID, "failed", "Bitrix24: "+err.Error())
		}
		return m.setSync(ctx, d.ID, "done", "")
	case "record":
		if d.ItemID == nil {
			return m.setSync(ctx, d.ID, "failed", "no KT item in Bitrix24 for this student yet")
		}
		if d.Number == nil {
			return m.setSync(ctx, d.ID, "none", "")
		}
		on := m.today()
		if d.Signed != nil {
			on = *d.Signed
		} else if d.Given != nil {
			on = *d.Given
		}
		cur := "KRW"
		if d.FeeCurrency != nil {
			cur = *d.FeeCurrency
		}
		if err := m.feed.KTRecord(ctx, *d.EntityType, *d.ItemID, Record{Number: *d.Number, Fee: d.Fee, FeeCurrency: cur, On: on}); err != nil {
			return m.setSync(ctx, d.ID, "failed", "Bitrix24: "+err.Error())
		}
		return m.setSync(ctx, d.ID, "done", "")
	}
	return nil
}

// linkItem links a deal to the student's KT item in Bitrix24 that no other deal has: the one Bitrix24's robots
// made after the request, or one a consultant started by hand. The newest open item wins. nil: none yet.
func (m *Module) linkItem(ctx context.Context, d syncDeal) (*Item, error) {
	items, err := m.feed.KTItemsOf(ctx, *d.Contact)
	if err != nil {
		return nil, err
	}
	var pick *Item
	for i := range items {
		it := items[i]
		if it.Stage == "not_paid" {
			continue
		}
		var taken bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.kt_deals where bitrix_entity_type = $1 and bitrix_item_id = $2)`,
			it.EntityType, it.ID).Scan(&taken); err != nil {
			return nil, err
		}
		if !taken && (pick == nil || it.Created.After(pick.Created)) {
			pick = &it
		}
	}
	if pick == nil {
		return nil, nil
	}
	tag, err := m.d.DB.Exec(ctx, `update app.kt_deals set bitrix_entity_type = $2, bitrix_item_id = $3
		where id = $1 and bitrix_item_id is null`, d.ID, pick.EntityType, pick.ID)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return nil, nil // linked to another deal a moment ago
		}
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, nil
	}
	return pick, nil
}

// queueWork is the hourly run's part for requests: link new KT items, read flight dates, remind of visits and
// warn of a flight with no visit booked.
func (m *Module) queueWork(ctx context.Context) error {
	s, err := m.settings(ctx, m.d.DB)
	if err != nil {
		return err
	}
	var errs []error
	if m.feed != nil {
		if err := m.linkOpen(ctx); err != nil {
			errs = append(errs, fmt.Errorf("link: %w", err))
		}
		if err := m.readFlights(ctx); err != nil {
			errs = append(errs, fmt.Errorf("flights: %w", err))
		}
	}
	if err := m.visitReminders(ctx, s); err != nil {
		errs = append(errs, fmt.Errorf("visit reminders: %w", err))
	}
	if err := m.flightWarnings(ctx, s); err != nil {
		errs = append(errs, fmt.Errorf("flight warnings: %w", err))
	}
	return errors.Join(errs...)
}

// linkOpen: open deals (made in the app or by hand) not yet linked to a Bitrix24 KT item, newest first.
func (m *Module) linkOpen(ctx context.Context) error {
	rows, err := m.d.DB.Query(ctx, `
		select d.id::text from app.kt_deals d join app.students s on s.account_id = d.student_id
		where d.bitrix_item_id is null and d.status not in ('cancelled', 'ended') and s.bitrix_contact_id is not null
		  and d.created_at > now() - interval '120 days'
		order by d.created_at desc limit $1`, perHour)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, id := range ids {
		d, err := m.loadSyncDeal(ctx, m.d.DB, id)
		if err != nil {
			return err
		}
		if _, err := m.linkItem(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

// readFlights reads the flight date of requests not yet handed a SIM, every few hours each.
func (m *Module) readFlights(ctx context.Context) error {
	rows, err := m.d.DB.Query(ctx, `
		select d.id::text, s.bitrix_contact_id from app.kt_deals d join app.students s on s.account_id = d.student_id
		where d.status in ('requested', 'visit_booked', 'signed') and d.process = 'arrival' and s.bitrix_contact_id is not null
		  and (d.flight_checked_at is null or d.flight_checked_at < $1)
		order by d.flight_checked_at nulls first limit $2`, m.now().Add(-flightEvery), perHour)
	if err != nil {
		return err
	}
	type one struct {
		id      string
		contact int64
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (one, error) {
		var o one
		return o, r.Scan(&o.id, &o.contact)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		at, err := m.feed.KTFlight(ctx, o.contact)
		if err != nil {
			return err
		}
		if _, err := m.d.DB.Exec(ctx, `update app.kt_deals set flight_at = $2, flight_checked_at = $3 where id = $1`, o.id, at, m.now()); err != nil {
			return err
		}
	}
	return nil
}

// visitReminders: the day before a visit, from the reminder hour (Ulaanbaatar time, where the visit is). A
// moved visit gets its own reminder (the key has the time).
func (m *Module) visitReminders(ctx context.Context, s Settings) error {
	now := m.now().In(ulaanbaatar)
	if now.Hour() < s.Reminders.Hour || now.Hour() > lastReminderHour {
		return nil
	}
	from := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, ulaanbaatar)
	rows, err := m.d.DB.Query(ctx, `
		select id::text, student_id::text, visit_at from app.kt_deals
		where status = 'visit_booked' and visit_at >= $1 and visit_at < $2`, from, from.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	type one struct {
		id, student string
		at          time.Time
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (one, error) {
		var o one
		return o, r.Scan(&o.id, &o.student, &o.at)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		key := fmt.Sprintf("visit:%s:%d", o.id, o.at.Unix())
		body := fmt.Sprintf("Маргааш %s цагт (Улаанбаатарын цагаар) KT-д очно. Хаана очихыг аппаас харна уу.", o.at.In(ulaanbaatar).Format("15:04"))
		if err := m.sendOnce(ctx, key, o.student, "Маргааш KT-д очих цагтай", body, map[string]any{"route": requestRoute, "ktDealId": o.id}); err != nil {
			return err
		}
	}
	return nil
}

// flightWarnings: a request with no visit booked and the flight close: the student is told once.
func (m *Module) flightWarnings(ctx context.Context, s Settings) error {
	if s.Requests.FlightWarnDays == 0 {
		return nil
	}
	now := m.now()
	rows, err := m.d.DB.Query(ctx, `
		select id::text, student_id::text from app.kt_deals
		where status = 'requested' and process = 'arrival' and flight_at > $1 and flight_at <= $2`,
		now, now.Add(time.Duration(s.Requests.FlightWarnDays)*24*time.Hour))
	if err != nil {
		return err
	}
	type one struct{ id, student string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (one, error) {
		var o one
		return o, r.Scan(&o.id, &o.student)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		if err := m.sendOnce(ctx, "flight:"+o.id, o.student, "Нислэгээсээ өмнө KT-д очих цагаа товлоорой",
			"Нислэг ойртож байна. KT-ийн агенттай холбогдож очих цагаа товлоорой.", map[string]any{"route": requestRoute, "ktDealId": o.id}); err != nil {
			return err
		}
	}
	return nil
}

// sendOnce sends a message unless its key was sent before (app.kt_sent), in one transaction.
func (m *Module) sendOnce(ctx context.Context, key, student, title, body string, data map[string]any) error {
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into app.kt_sent (key) values ($1) on conflict do nothing`, key)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return m.notif.NotifyTx(ctx, tx, student, "app", title, body, data)
	})
}

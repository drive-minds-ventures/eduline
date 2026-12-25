package crm

// "Нэмэлт үйлчилгээ": what a student gets or pays besides the contract fee: the 1-month online course, a flight, a
// pick-up (pickups.go), a tuition refund, the visa through the Seoul office with its own contract, and the fee a
// university asks for an application. Each is added on the student's card (app.student_services). Consultants
// write what was agreed; accounting confirms the money; a university's fee is then paid by the general director. None
// of it is a contract fee: finance and the bonuses don't count it.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

var serviceNames = map[string]string{
	"course": "1 сарын онлайн сургалт", "flight": "Онгоцны тийз", "pickup": "Тосох үйлчилгээ", "refund": "Сургалтын төлбөрийн буцаалт",
	"visa_seoul": "Сөүлээр виз зуучлуулах", "app_fee": "Элсэлтийн хураамж", "other": "Бусад",
}

var serviceStatus = map[string]string{"wanted": "Хүссэн", "doing": "Хийгдэж байна", "done": "Дууссан", "cancelled": "Цуцалсан"}

type studentService struct {
	ID           string     `json:"id" db:"id"`
	EntityTypeID int        `json:"entityTypeId" db:"entity_type_id"`
	ItemID       int64      `json:"itemId" db:"item_id"`
	CategoryID   int        `json:"categoryId" db:"category_id"`
	ContactID    int64      `json:"contactId" db:"contact_id"`
	Kind         string     `json:"kind" db:"kind"`
	Status       string     `json:"status" db:"status"`
	Amount       *float64   `json:"amount" db:"amount"`
	Currency     string     `json:"currency" db:"currency"`
	OnDate       *string    `json:"onDate" db:"on_date"`
	Note         string     `json:"note" db:"note"`
	Receipt      *string    `json:"receipt" db:"receipt_name"`
	ConfirmedAt  *time.Time `json:"confirmedAt" db:"confirmed_at"`
	ConfirmedBy  string     `json:"confirmedBy" db:"confirmed_by"`
	PaidOutOn    *string    `json:"paidOutOn" db:"paid_out_on"`
	PaidOutBy    string     `json:"paidOutBy" db:"paid_out_by"`
	FlightNo     string     `json:"flightNo" db:"flight_no"`
	ArrivesAt    *time.Time `json:"arrivesAt" db:"arrives_at"`
	Airport      string     `json:"airport" db:"airport"`
	Area         string     `json:"area" db:"area"`
	RunID        *string    `json:"runId" db:"run_id"`
	Free         bool       `json:"free" db:"-"` // a pick-up the D4 contract includes
	Student      string     `json:"student,omitempty" db:"-"`
}

const serviceCols = `s.id::text, s.entity_type_id, s.item_id, s.category_id, s.contact_id, s.kind, s.status, s.amount::float8 as amount, s.currency,
	s.on_date::text as on_date, s.note, s.receipt_name, s.confirmed_at, coalesce(nullif(c.display_name, ''), '') as confirmed_by,
	s.paid_out_on::text as paid_out_on, coalesce(nullif(p.display_name, ''), '') as paid_out_by,
	s.flight_no, s.arrives_at, s.airport, s.area, s.run_id::text as run_id`

const serviceFrom = ` from app.student_services s
	left join app.staff_members c on c.account_id = s.confirmed_by left join app.staff_members p on p.account_id = s.paid_out_by `

func (m *Module) services(ctx context.Context, q rowsQuery, where string, args ...any) ([]studentService, error) {
	rows, err := q.Query(ctx, `select `+serviceCols+serviceFrom+where, args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[studentService])
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Free = freePickup(list[i])
	}
	return list, nil
}

// freePickup: the D4 contract (2.3) includes the pick-up for schools in Seoul and Gyeonggi only.
func freePickup(s studentService) bool {
	d4 := s.EntityTypeID == spD4 || (s.EntityTypeID == 2 && s.CategoryID == 5)
	return s.Kind == "pickup" && d4 && (s.Area == "seoul" || s.Area == "gyeonggi")
}

// serviceMoney: the currencies whose service money this person confirms. The Mongolian accountant the tögrög, the Seoul
// one the won; managers of the student teams, directors and admins both.
func serviceMoney(p Persona) []string {
	out := []string{}
	if EditsAll(p) || slices.Contains(p.Teams, "acc_mn") {
		out = append(out, "MNT")
	}
	if EditsAll(p) || slices.Contains(p.Teams, "acc_kr") {
		out = append(out, "KRW")
	}
	if !CanConfirmFee(p) {
		return []string{}
	}
	return out
}

// paysUniversities: who records that a university got its fee (CP-002: the general director sends it).
func paysUniversities(p Persona) bool {
	return EditsAll(p)
}

func seesServiceMoney(p Persona) bool { return slices.Contains(SensitiveGroupsFor(p), "financial") }

type serviceIn struct {
	EntityTypeID int      `json:"entityTypeId"`
	ItemID       int64    `json:"itemId"`
	Kind         string   `json:"kind"`
	Status       *string  `json:"status"`
	Amount       *float64 `json:"amount"`
	Currency     *string  `json:"currency"`
	OnDate       *string  `json:"onDate"`
	Note         *string  `json:"note"`
	FlightNo     *string  `json:"flightNo"`
	ArrivesAt    *string  `json:"arrivesAt"` // RFC 3339, or "" to clear
	Airport      *string  `json:"airport"`
	Area         *string  `json:"area"`
	ClearAmount  bool     `json:"clearAmount"`
}

// apply puts what was sent onto s and says what changed, for the log.
func (in serviceIn) apply(s *studentService) ([]Change, error) {
	bad := httpx.NewError(http.StatusBadRequest, "bad_value", "Оруулсан утгаа шалгана уу.")
	name := serviceNames[s.Kind]
	var changes []Change
	note := func(what string, before, after any) {
		if jsString(before) != jsString(after) {
			changes = append(changes, Change{Code: "SERVICE", Label: name + ": " + what, Before: before, After: after})
		}
	}
	if in.Amount != nil || in.ClearAmount || in.Currency != nil {
		was := amountText(s)
		if in.ClearAmount {
			s.Amount = nil
		} else if in.Amount != nil {
			if *in.Amount < 0 || *in.Amount > 1e11 {
				return nil, bad
			}
			s.Amount = in.Amount
		}
		if in.Currency != nil {
			if *in.Currency != "KRW" && *in.Currency != "MNT" {
				return nil, bad
			}
			s.Currency = *in.Currency
		}
		if now := amountText(s); now != was {
			if s.ConfirmedAt != nil {
				return nil, httpx.NewError(http.StatusConflict, "confirmed", "Нягтлан энэ мөнгийг баталгаажуулсан тул дүнг өөрчлөх боломжгүй. Эхлээд баталгаажуулалтыг буцаана.")
			}
			note("дүн", was, now)
		}
	}
	if in.Status != nil && *in.Status != s.Status {
		if serviceStatus[*in.Status] == "" {
			return nil, bad
		}
		if *in.Status == "cancelled" && s.ConfirmedAt != nil {
			return nil, httpx.NewError(http.StatusConflict, "confirmed", "Мөнгө нь баталгаажсан тул цуцлахын өмнө нягтлан баталгаажуулалтыг буцаана.")
		}
		note("төлөв", serviceStatus[s.Status], serviceStatus[*in.Status])
		s.Status = *in.Status
	}
	if in.OnDate != nil {
		if *in.OnDate != "" && !isDate(*in.OnDate) {
			return nil, bad
		}
		note("огноо", deref(s.OnDate), *in.OnDate)
		s.OnDate = in.OnDate
		if *in.OnDate == "" {
			s.OnDate = nil
		}
	}
	text := func(what string, dst *string, v *string, n int) {
		if v != nil {
			now := textIn(*v, n)
			note(what, *dst, now)
			*dst = now
		}
	}
	text("тэмдэглэл", &s.Note, in.Note, 1000)
	text("нислэг", &s.FlightNo, in.FlightNo, 40)
	text("буудал", &s.Airport, in.Airport, 60)
	if in.Area != nil {
		if !slices.Contains([]string{"", "seoul", "gyeonggi", "other"}, *in.Area) {
			return nil, bad
		}
		s.Area = *in.Area
	}
	if in.ArrivesAt != nil {
		var at *time.Time
		if *in.ArrivesAt != "" {
			t, err := time.Parse(time.RFC3339, *in.ArrivesAt)
			if err != nil {
				return nil, bad
			}
			at = &t
		}
		note("буух цаг", landing(s.ArrivesAt), landing(at))
		s.ArrivesAt = at
	}
	return changes, nil
}

// landing: an arrival as Seoul reads it.
func landing(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(feeZone).Format("2006-01-02 15:04")
}

func amountText(s *studentService) string {
	if s.Amount == nil {
		return ""
	}
	return strconv.FormatFloat(*s.Amount, 'f', -1, 64) + " " + s.Currency
}

// serviceItem: the card a service is on, when this person may change it.
func (m *Module) serviceItem(ctx context.Context, et int, id int64) (item, RecordRef, error) {
	if !slices.Contains([]int{2, spD4, spD2MN, spD2KR}, et) || id <= 0 {
		return nil, RecordRef{}, httpx.BadRequest("services belong to a deal or a university card")
	}
	it, ref, err := m.ownItem(ctx, et, id)
	if err != nil {
		return nil, ref, err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return nil, ref, errCantEdit
	}
	return it, ref, nil
}

// POST /admin/v1/crm/services
func (m *Module) addService(w http.ResponseWriter, r *http.Request) error {
	var in serviceIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.serviceItem(ctx, in.EntityTypeID, in.ItemID)
	if err != nil {
		return err
	}
	contact := num(it["contactId"])
	if serviceNames[in.Kind] == "" || contact == 0 {
		return httpx.BadRequest("kind is not known, or the card has no student")
	}
	if in.Kind == "app_fee" && (ref.EntityTypeID == 2 || in.EntityTypeID == spD2KR) {
		return httpx.BadRequest("an application fee belongs to a university card")
	}
	s := studentService{EntityTypeID: in.EntityTypeID, ItemID: in.ItemID, CategoryID: ref.CategoryID, ContactID: contact, Kind: in.Kind, Status: "wanted", Currency: "MNT"}
	if in.Kind == "visa_seoul" {
		fee, err := seoulVisaFee.Get(ctx, m.d.DB)
		if err != nil {
			return err
		}
		s.Amount, s.Currency = &fee, "KRW"
	}
	if in.Kind == "app_fee" {
		s.Currency = "KRW"
	}
	changes, err := in.apply(&s)
	if err != nil {
		return err
	}
	changes = append([]Change{{Code: "SERVICE", Label: "Нэмэлт үйлчилгээ", After: serviceNames[in.Kind]}}, changes...)
	s.ID = uuid.NewString()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := saveService(ctx, tx, s, actualFrom(ctx).AccountID); err != nil {
			return err
		}
		return m.logTx(ctx, tx, "update", in.EntityTypeID, in.ItemID, LogData{Title: str(it["title"]), Via: "person", Changes: changes})
	})
	if uniqueViolation(err) {
		return httpx.NewError(http.StatusConflict, "exists", "Энэ сурагчид ийм үйлчилгээ аль хэдийн нэмсэн байна.")
	}
	if err != nil {
		return err
	}
	m.pickupToBitrix(ctx, s, it, ref)
	return m.oneService(ctx, w, s.ID)
}

func saveService(ctx context.Context, tx pgx.Tx, s studentService, by string) error {
	_, err := tx.Exec(ctx, `insert into app.student_services (id, entity_type_id, item_id, category_id, contact_id, kind, status, amount, currency, on_date, note,
			flight_no, arrives_at, airport, area, created_by)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::date, $11, $12, $13, $14, $15, nullif($16, '')::uuid)
		on conflict (id) do update set status = excluded.status, amount = excluded.amount, currency = excluded.currency, on_date = excluded.on_date,
			note = excluded.note, flight_no = excluded.flight_no, arrives_at = excluded.arrives_at, airport = excluded.airport, area = excluded.area,
			run_id = case when excluded.status in ('wanted', 'doing') and student_services.arrives_at is not distinct from excluded.arrives_at then student_services.run_id end,
			updated_at = now()`,
		s.ID, s.EntityTypeID, s.ItemID, s.CategoryID, s.ContactID, s.Kind, s.Status, s.Amount, s.Currency, s.OnDate, s.Note,
		s.FlightNo, s.ArrivesAt, s.Airport, s.Area, by)
	return err
}

func (m *Module) oneService(ctx context.Context, w http.ResponseWriter, id string) error {
	list, err := m.services(ctx, m.d.DB, `where s.id = $1`, id)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return httpx.ErrNotFound
	}
	return httpx.OK(w, list[0])
}

func uniqueViolation(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23505"
}

// lockedService is the service of the path, kept from changing until tx ends.
func (m *Module) lockedService(ctx context.Context, tx pgx.Tx, id string) (studentService, error) {
	if uuid.Validate(id) != nil {
		return studentService{}, httpx.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `select 1 from app.student_services where id = $1 for update`, id); err != nil {
		return studentService{}, err
	}
	list, err := m.services(ctx, tx, `where s.id = $1`, id)
	if err != nil {
		return studentService{}, err
	}
	if len(list) == 0 {
		return studentService{}, httpx.ErrNotFound
	}
	return list[0], nil
}

// PATCH /admin/v1/crm/services/{sid}
func (m *Module) patchService(w http.ResponseWriter, r *http.Request) error {
	var in serviceIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	var s studentService
	var it item
	var ref RecordRef
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var err error
		if s, err = m.lockedService(ctx, tx, id); err != nil {
			return err
		}
		if it, ref, err = m.serviceItem(ctx, s.EntityTypeID, s.ItemID); err != nil {
			return err
		}
		changes, err := in.apply(&s)
		if err != nil {
			return err
		}
		if err := saveService(ctx, tx, s, ""); err != nil || len(changes) == 0 {
			return err
		}
		return m.logTx(ctx, tx, "update", s.EntityTypeID, s.ItemID, LogData{Title: str(it["title"]), Via: "person", Changes: changes})
	})
	if uniqueViolation(err) {
		return httpx.NewError(http.StatusConflict, "exists", "Энэ сурагчид ийм үйлчилгээ аль хэдийн нэмсэн байна.")
	}
	if err != nil {
		return err
	}
	m.pickupToBitrix(ctx, s, it, ref)
	return m.oneService(ctx, w, id)
}

// POST /admin/v1/crm/services/{sid}/confirm  {confirmed, reason?}: accounting saw the money. Nobody confirms their own
// student's. Taking it back needs a reason.
func (m *Module) confirmService(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Confirmed bool   `json:"confirmed"`
		Reason    string `json:"reason"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	p := personaFrom(ctx)
	reason := textIn(in.Reason, 500)
	if !in.Confirmed && reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_required", "Яагаад буцааж байгаагаа бичнэ үү.")
	}
	return m.moneyStep(w, r, id, func(tx pgx.Tx, s studentService, ref RecordRef) ([]Change, error) {
		if !slices.Contains(serviceMoney(p), s.Currency) || !CanConfirmFeeOn(p, ref) {
			return nil, httpx.NewError(http.StatusForbidden, "forbidden", "Мөнгийг нягтлан эсвэл ахлах баталгаажуулна. Өөрийн сурагчийнхыг өөр хүн баталгаажуулна.")
		}
		if in.Confirmed == (s.ConfirmedAt != nil) {
			return nil, nil
		}
		if in.Confirmed && (s.Amount == nil || s.Status == "cancelled") {
			return nil, httpx.NewError(http.StatusBadRequest, "no_amount", "Дүн бичээгүй эсвэл цуцалсан байна.")
		}
		if !in.Confirmed && s.PaidOutOn != nil {
			return nil, httpx.NewError(http.StatusConflict, "paid_out", "Сургуульд төлсөн хураамжийн баталгаажуулалтыг буцаах боломжгүй.")
		}
		_, err := tx.Exec(ctx, `update app.student_services set confirmed_at = case when $2 then now() end, confirmed_by = case when $2 then nullif($3, '')::uuid end,
			updated_at = now() where id = $1`, id, in.Confirmed, actualFrom(ctx).AccountID)
		after := "Баталгаажуулсан " + amountText(&s)
		if !in.Confirmed {
			after = "Баталгаажуулалтыг буцаасан: " + reason
		}
		return []Change{{Code: "SERVICE", Label: serviceNames[s.Kind], After: after}}, err
	})
}

// POST /admin/v1/crm/services/{sid}/paid-out  {date}: the general director sent the university its fee; "" takes it back.
func (m *Module) servicePaidOut(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Date string `json:"date"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.Date != "" && !isDate(in.Date) {
		return httpx.NewError(http.StatusBadRequest, "bad_value", "Огноогоо шалгана уу.")
	}
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	return m.moneyStep(w, r, id, func(tx pgx.Tx, s studentService, _ RecordRef) ([]Change, error) {
		if !paysUniversities(personaFrom(ctx)) {
			return nil, httpx.NewError(http.StatusForbidden, "forbidden", "Сургуульд төлснийг захирал эсвэл багийн ахлах тэмдэглэнэ.")
		}
		if s.Kind != "app_fee" || s.Status == "cancelled" {
			return nil, httpx.BadRequest("only an application fee is paid to the university")
		}
		if _, err := tx.Exec(ctx, `update app.student_services set paid_out_on = nullif($2, '')::date, paid_out_by = case when $2 <> '' then nullif($3, '')::uuid end,
			status = case when $2 <> '' then 'done' else 'doing' end, updated_at = now() where id = $1`, id, in.Date, actualFrom(ctx).AccountID); err != nil {
			return nil, err
		}
		return []Change{{Code: "SERVICE", Label: serviceNames[s.Kind] + ": сургуульд төлсөн", Before: deref(s.PaidOutOn), After: in.Date}}, nil
	})
}

// moneyStep runs a change to a service's money and logs it on the student's card.
func (m *Module) moneyStep(w http.ResponseWriter, r *http.Request, id string, step func(pgx.Tx, studentService, RecordRef) ([]Change, error)) error {
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		s, err := m.lockedService(ctx, tx, id)
		if err != nil {
			return err
		}
		it, ref, err := m.pageItem(ctx, s.EntityTypeID, s.ItemID)
		if err != nil {
			return err
		}
		changes, err := step(tx, s, ref)
		if err != nil || len(changes) == 0 {
			return err
		}
		return m.logTx(ctx, tx, "update", s.EntityTypeID, s.ItemID, LogData{Title: str(it["title"]), Via: "person", Changes: changes})
	})
	if err != nil {
		return err
	}
	return m.oneService(ctx, w, id)
}

// GET /admin/v1/crm/services: the money waiting for this person: confirm (amounts written, not seen yet) and pay (fees
// that came in and the university has not got).
func (m *Module) servicesWaiting(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	out := map[string][]studentService{"confirm": {}, "pay": {}}
	var err error
	if cur := serviceMoney(p); len(cur) > 0 {
		if out["confirm"], err = m.services(ctx, m.d.DB, `where s.amount > 0 and s.confirmed_at is null and s.status <> 'cancelled' and s.currency = any($1)
			order by s.created_at limit 500`, cur); err != nil {
			return err
		}
	}
	if paysUniversities(p) {
		if out["pay"], err = m.services(ctx, m.d.DB, `where s.kind = 'app_fee' and s.confirmed_at is not null and s.paid_out_on is null and s.status <> 'cancelled'
			order by s.confirmed_at limit 500`); err != nil {
			return err
		}
	}
	for _, list := range out {
		if err := m.nameServices(ctx, list); err != nil {
			return err
		}
	}
	return httpx.OK(w, out)
}

func (m *Module) nameServices(ctx context.Context, list []studentService) error {
	ids := make([]int64, len(list))
	for i, s := range list {
		ids[i] = s.ContactID
	}
	names, err := m.contactNames(ctx, ids)
	for i := range list {
		list[i].Student = names[list[i].ContactID]
	}
	return err
}

func (m *Module) contactNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	rows := make([]*Row, len(ids))
	for i, id := range ids {
		rows[i] = &Row{ContactID: &id}
	}
	if err := m.attachContacts(ctx, rows, nil); err != nil {
		return nil, bitrixUnavailable(err)
	}
	out := map[int64]string{}
	for _, r := range rows {
		if r.Contact != nil {
			out[*r.ContactID] = r.Contact.Name
		}
	}
	return out, nil
}

// maySeeReceipt: the people of the card, and who handles the money.
func (m *Module) maySeeReceipt(ctx context.Context, s studentService) (bool, error) {
	p := personaFrom(ctx)
	if slices.Contains(serviceMoney(p), s.Currency) {
		return true, nil
	}
	if !seesServiceMoney(p) {
		return false, nil
	}
	_, ref, err := m.pageItem(ctx, s.EntityTypeID, s.ItemID)
	return err == nil && CanRead(p, ref), err
}

// POST /admin/v1/crm/services/{sid}/receipt (multipart file): one receipt; another replaces it while the money is not
// confirmed.
func (m *Module) putServiceReceipt(w http.ResponseWriter, r *http.Request) error {
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	if !storage.Configured(m.d.Storage) {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be uploaded right now.")
	}
	name, contentType, data, err := readUpload(w, r)
	if err != nil {
		return err
	}
	key := storage.Key("service-receipts", id, name)
	old := ""
	stored := false
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		s, err := m.lockedService(ctx, tx, id)
		if err != nil {
			return err
		}
		it, ref, err := m.pageItem(ctx, s.EntityTypeID, s.ItemID)
		if err != nil {
			return err
		}
		p := personaFrom(ctx)
		if !CanEdit(p, ref) && !slices.Contains(serviceMoney(p), s.Currency) {
			return errCantEdit
		}
		if s.ConfirmedAt != nil && s.Receipt != nil && !slices.Contains(serviceMoney(p), s.Currency) {
			return httpx.NewError(http.StatusConflict, "confirmed", "Мөнгө нь баталгаажсан тул баримтыг нягтлан солино.")
		}
		if err := tx.QueryRow(ctx, `select coalesce(receipt_key, '') from app.student_services where id = $1`, id).Scan(&old); err != nil {
			return err
		}
		if err := m.d.Storage.Put(ctx, key, strings.NewReader(string(data)), int64(len(data)), contentType); err != nil {
			return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be uploaded right now.")
		}
		stored = true
		if _, err := tx.Exec(ctx, `update app.student_services set receipt_key = $2, receipt_name = $3, receipt_type = $4, updated_at = now() where id = $1`, id, key, name, contentType); err != nil {
			return err
		}
		return m.logTx(ctx, tx, "update", s.EntityTypeID, s.ItemID, LogData{Title: str(it["title"]), Via: "person",
			Changes: []Change{{Code: "SERVICE", Label: serviceNames[s.Kind] + ": баримт", Before: nilIfEmpty(deref(s.Receipt)), After: name}}})
	})
	if err != nil {
		if stored {
			_ = m.d.Storage.Delete(ctx, key)
		}
		return err
	}
	if old != "" {
		_ = m.d.Storage.Delete(ctx, old)
	}
	return m.oneService(ctx, w, id)
}

// readUpload is the one file of a multipart request.
func readUpload(w http.ResponseWriter, r *http.Request) (name, contentType string, data []byte, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCRMFile+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		return "", "", nil, httpx.NewError(http.StatusBadRequest, "bad_file", "Файл 25 MB-аас бага байна.")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		return "", "", nil, httpx.BadRequest("file is required")
	}
	defer file.Close()
	if data, err = io.ReadAll(io.LimitReader(file, maxCRMFile+1)); err != nil {
		return "", "", nil, err
	}
	contentType = http.DetectContentType(data)
	if len(data) == 0 || len(data) > maxCRMFile || !fileTypeAllowed(contentType) {
		return "", "", nil, httpx.NewError(http.StatusBadRequest, "bad_file", "Энэ файлыг нэмэх боломжгүй. Зураг эсвэл PDF сонгоно уу.")
	}
	return cleanFileName(header.Filename), contentType, data, nil
}

// GET /admin/v1/crm/services/{sid}/receipt
func (m *Module) serviceReceipt(w http.ResponseWriter, r *http.Request) error {
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	list, err := m.services(ctx, m.d.DB, `where s.id = $1 and s.receipt_key is not null`, id)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return httpx.ErrNotFound
	}
	if ok, err := m.maySeeReceipt(ctx, list[0]); err != nil || !ok {
		if err == nil {
			err = errCantOpen
		}
		return err
	}
	var key, name, contentType string
	if err := m.d.DB.QueryRow(ctx, `select receipt_key, receipt_name, receipt_type from app.student_services where id = $1`, id).Scan(&key, &name, &contentType); err != nil {
		return err
	}
	data, err := m.d.Storage.Get(ctx, key, maxCRMFile)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be opened right now.")
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mimeAttachment(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = w.Write(data) //nolint:gosec // G705: sent as an attachment with nosniff, never shown as a page
	return err
}

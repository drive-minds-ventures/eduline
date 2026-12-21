package kt

// Plan offers: the KT agent tells students who have a KT number about a plan or a deal. An offer is an
// announcement (app.announcements, the same inbox row and push as any announcement) whose audience is KT students:
// all of them, or those on the chosen plans. The send picks the students at that moment. Students can turn offers
// off; bill and request messages can't be turned off.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// The same limits as other announcements (notifications/announcements.go).
const (
	offerTitleMax = 120
	offerBodyMax  = 1000
	// offerShowMax: the longest an offer stays on the KT screen.
	offerShowMax = 366
	// offersOnHome: the most offers the KT screen lists.
	offersOnHome = 5
)

// offerTargets is who an offer reaches: students with a KT number now (signed or SIM handed over), on one of
// the plans when plans are given, whose account is live and who haven't turned offers off. $1 = plan ids.
const offerTargets = `
	select distinct d.student_id from app.kt_deals d
	join app.accounts a on a.id = d.student_id
	where d.status in ('signed', 'sim_handed') and d.korean_number is not null
	  and a.kind = 'student' and a.deleted_at is null
	  and (cardinality($1::uuid[]) = 0 or d.plan_id = any($1::uuid[]))`

type offerIn struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	PlanIDs   []string `json:"planIds"`   // empty = every student with a KT number
	PlanID    *string  `json:"planId"`    // the plan the offer opens, if any
	ShowUntil string   `json:"showUntil"` // the last day it shows on the KT screen (YYYY-MM-DD)
}

// planIDs checks the audience's plans: each must exist (an old plan that is off still has students on it).
func (m *Module) planIDs(ctx context.Context, q querier, in []string) ([]string, error) {
	out := []string{}
	for _, id := range in {
		id = strings.TrimSpace(id)
		if uuid.Validate(id) != nil {
			return nil, httpx.BadRequest("planIds: unknown plan")
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) > 0 {
		var known int
		if err := q.QueryRow(ctx, `select count(*) from app.kt_plans where id = any($1::uuid[])`, out).Scan(&known); err != nil {
			return nil, err
		}
		if known != len(out) {
			return nil, httpx.BadRequest("planIds: unknown plan")
		}
	}
	return out, nil
}

// offerCounts: how many students an offer to these plans would reach, and how many more turned offers off.
func (m *Module) offerCounts(ctx context.Context, q querier, plans []string) (reach, muted int, err error) {
	err = q.QueryRow(ctx, `
		select count(*) filter (where m.student_id is null)::int, count(m.student_id)::int
		from (`+offerTargets+`) t left join app.kt_offer_mutes m on m.student_id = t.student_id`, plans).Scan(&reach, &muted)
	return reach, muted, err
}

// POST /admin/v1/kt/offers/preview {planIds} → {recipients, muted}: the count the dashboard shows before Send.
func (m *Module) previewOffer(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).canWork() {
		return httpx.ErrForbidden
	}
	var in struct {
		PlanIDs []string `json:"planIds"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	plans, err := m.planIDs(r.Context(), m.d.DB, in.PlanIDs)
	if err != nil {
		return err
	}
	reach, muted, err := m.offerCounts(r.Context(), m.d.DB, plans)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"recipients": reach, "muted": muted})
}

// POST /admin/v1/kt/offers — sends an offer: one inbox row and one push for every student it reaches, all in one
// transaction (everyone gets it or nobody does). Refused when it would reach nobody.
func (m *Module) sendOffer(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.canWork() {
		return httpx.ErrForbidden
	}
	var in offerIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > offerTitleMax {
		return httpx.BadRequest("title: 1–120 characters")
	}
	if in.Body == "" || utf8.RuneCountInString(in.Body) > offerBodyMax {
		return httpx.BadRequest("body: 1–1000 characters")
	}
	until, err := time.Parse(time.DateOnly, strings.TrimSpace(in.ShowUntil))
	today := m.today()
	if err != nil || until.Before(today) || until.After(today.AddDate(0, 0, offerShowMax)) {
		return httpx.BadRequest("showUntil: a day from today to a year from now (YYYY-MM-DD)")
	}
	plans, err := m.planIDs(ctx, m.d.DB, in.PlanIDs)
	if err != nil {
		return err
	}
	data := map[string]any{"route": requestRoute, "ktOffer": true, "showUntil": until.Format(time.DateOnly)}
	if in.PlanID != nil && *in.PlanID != "" {
		p, err := m.loadPlan(ctx, m.d.DB, *in.PlanID)
		if err != nil {
			return httpx.BadRequest("planId: unknown plan")
		}
		// The offer opens the plan; a plan students can't pick would open on "not available".
		if !m.forSale(p) {
			return httpx.NewError(http.StatusConflict, "plan_unavailable", "That plan is switched off or past its “until” day, so students can’t pick it.")
		}
		data["planId"] = p.ID
	}

	var out struct {
		ID         string    `json:"id"`
		Recipients int       `json:"recipients"`
		Muted      int       `json:"muted"`
		CreatedAt  time.Time `json:"createdAt"`
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		reach, muted, err := m.offerCounts(ctx, tx, plans)
		if err != nil {
			return err
		}
		if reach == 0 {
			return httpx.NewError(http.StatusConflict, "no_recipients", "No student with a KT number would get this offer.")
		}
		out.Muted = muted
		if err := tx.QueryRow(ctx, `
			insert into app.announcements (title, body, data, kt_plan_ids, sent_by) values ($1, $2, $3, $4::uuid[], $5)
			returning id::text, created_at`, in.Title, in.Body, data, plans, a.AccountID).Scan(&out.ID, &out.CreatedAt); err != nil {
			return err
		}
		rowData := map[string]any{"announcementId": out.ID, "route": requestRoute, "ktOfferId": out.ID}
		if id, ok := data["planId"]; ok {
			rowData["ktPlanId"] = id
		}
		tag, err := tx.Exec(ctx, `
			with t as (`+offerTargets+`), n as (
				insert into app.notifications (account_id, source, title, body, data, announcement_id)
				select t.student_id, 'admin', $2, $3, $4, $5 from t
				where not exists (select 1 from app.kt_offer_mutes m where m.student_id = t.student_id)
				returning id
			)
			insert into app.jobs (kind, payload) select $6, jsonb_build_object('notificationId', id) from n`,
			plans, in.Title, in.Body, rowData, out.ID, jobs.KindPushSend)
		if err != nil {
			return err
		}
		out.Recipients = int(tag.RowsAffected())
		if _, err := tx.Exec(ctx, `update app.announcements set recipients = $2 where id = $1`, out.ID, out.Recipients); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "kt.offer.send", out.ID, map[string]any{
			"title": in.Title, "planIds": plans, "planId": data["planId"], "showUntil": data["showUntil"], "recipients": out.Recipients})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

type offer struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	PlanIDs    []string  `json:"planIds"`
	Plans      []string  `json:"plans"` // the audience plans' names
	PlanID     *string   `json:"planId"`
	PlanName   *string   `json:"planName"`
	ShowUntil  *string   `json:"showUntil"`
	Recipients int       `json:"recipients"`
	Read       int       `json:"read"`
	SentBy     *string   `json:"sentBy"`
	CreatedAt  time.Time `json:"createdAt"`
}

// GET /admin/v1/kt/offers — offers sent, newest first (the last 200), with how many students opened each.
func (m *Module) listOffers(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).canSeeDeals() {
		return httpx.ErrForbidden
	}
	rows, err := m.d.DB.Query(r.Context(), `
		select a.id::text, a.title, a.body, a.kt_plan_ids::text[],
		       coalesce((select array_agg(p.name_mn order by p.sort, p.name_mn) from app.kt_plans p where p.id = any(a.kt_plan_ids)), '{}'),
		       a.data->>'planId', (select p.name_mn from app.kt_plans p where p.id::text = a.data->>'planId'),
		       a.data->>'showUntil', a.recipients,
		       (select count(*)::int from app.notifications n where n.announcement_id = a.id and n.read_at is not null),
		       coalesce(nullif(s.display_name, ''), acc.email), a.created_at
		from app.announcements a
		left join app.staff_members s on s.account_id = a.sent_by
		left join app.accounts acc on acc.id = a.sent_by
		where a.kt_plan_ids is not null
		order by a.created_at desc, a.id desc limit 200`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (offer, error) {
		var o offer
		return o, r.Scan(&o.ID, &o.Title, &o.Body, &o.PlanIDs, &o.Plans, &o.PlanID, &o.PlanName, &o.ShowUntil, &o.Recipients,
			&o.Read, &o.SentBy, &o.CreatedAt)
	})
	if err != nil {
		return err
	}
	if list == nil {
		list = []offer{}
	}
	return httpx.OK(w, map[string]any{"items": list})
}

// studentOffer is an offer as the KT screen lists it.
type studentOffer struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	PlanID    *string   `json:"planId"`
	ShowUntil string    `json:"showUntil"`
	SentAt    time.Time `json:"sentAt"`
}

// studentOffers: offers this student received that still show (their "show until" day not past, Seoul).
func (m *Module) studentOffers(ctx context.Context, q querier, student string) ([]studentOffer, error) {
	rows, err := q.Query(ctx, `
		select a.id::text, a.title, a.body, a.data->>'planId', a.data->>'showUntil', a.created_at
		from app.announcements a
		where a.kt_plan_ids is not null and (a.data->>'showUntil') >= $2
		  and exists (select 1 from app.notifications n where n.announcement_id = a.id and n.account_id = $1)
		order by a.created_at desc limit $3`, student, m.today().Format(time.DateOnly), offersOnHome)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (studentOffer, error) {
		var o studentOffer
		return o, r.Scan(&o.ID, &o.Title, &o.Body, &o.PlanID, &o.ShowUntil, &o.SentAt)
	})
	if list == nil {
		list = []studentOffer{}
	}
	return list, err
}

// PUT /v1/kt/preferences {offersMuted} — the student turns plan offers off or on.
func (m *Module) putPreferences(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		OffersMuted *bool `json:"offersMuted"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.OffersMuted == nil {
		return httpx.BadRequest("offersMuted is required")
	}
	var err error
	if *in.OffersMuted {
		_, err = m.d.DB.Exec(r.Context(), `insert into app.kt_offer_mutes (student_id) values ($1) on conflict do nothing`, p.AccountID)
	} else {
		_, err = m.d.DB.Exec(r.Context(), `delete from app.kt_offer_mutes where student_id = $1`, p.AccountID)
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"offersMuted": *in.OffersMuted})
}

func offersMuted(ctx context.Context, q querier, student string) (bool, error) {
	var muted bool
	err := q.QueryRow(ctx, `select exists (select 1 from app.kt_offer_mutes where student_id = $1)`, student).Scan(&muted)
	return muted, err
}

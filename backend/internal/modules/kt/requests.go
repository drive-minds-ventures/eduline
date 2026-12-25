package kt

// The student's side of getting a KT number: which plans they can pick, whether they can ask yet, the request
// with their consent, and cancelling it while nothing is booked.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// requestRoute is the student app's KT screen (the request status shows there too).
const requestRoute = "/partners/kt"

// maxAppRequests: a student who cancelled can ask again once; after that the agent sorts it out with them.
const maxAppRequests = 2

// processOf (alias s): a student who applies from Mongolia gets the number before the flight ('arrival'); one who applies
// from Korea has lived there more than 6 months and gets an ordinary contract number ('resident'), so nothing about a
// flight or a Bitrix24 arrival item applies to their request.
const (
	processOf       = `case when s.apply_from = 'kr' then 'resident' else 'arrival' end`
	processResident = "resident"
)

// requestInfo tells the app whether to show the Request button, and if not, why.
type requestInfo struct {
	CanRequest bool `json:"canRequest"`
	// Reason when they can't: open_request (one is in progress), closed (requests are off), no_contract
	// (Eduline contract not signed yet), stage (not at the stage requests open, e.g. the visa), from_korea
	// (applying from Korea), ask_agent (cancelled before: the agent helps from here).
	Reason      string `json:"reason,omitempty"`
	ConsentText string `json:"consentText"`
}

// contractSigned: the student (alias s) has signed their Eduline contract, which is what opens the KT section
// to them. That is the study-abroad contract signed in the app (never a training class's contract, and not a
// voided one); for a student who was under 18 when they signed, only once a guardian has co-signed it, as the
// contract step itself counts it. students.contract_signed_at also counts, for a contract recorded another way.
// The contract only opens the section: taking a number is the student's own request, and the KT contract is
// signed at the office.
const contractSigned = `(s.contract_signed_at is not null or exists (
		select 1 from app.student_contracts c
		where c.student_id = s.account_id and c.voided_at is null and c.training_class_id is null
		  and (s.birth_date is null or s.birth_date + interval '18 years' <= c.signed_at
		       or exists (select 1 from app.guardian_contract_signatures g where g.contract_id = c.id))))`

// requestState works out whether the student may ask for a number now.
func (m *Module) requestState(ctx context.Context, q querier, studentID string, s Settings) (requestInfo, error) {
	out := requestInfo{ConsentText: s.Requests.ConsentText}
	var open, cancelled int
	var signed bool
	var applyFrom string
	var stage *string
	err := q.QueryRow(ctx, `
		select (select count(*)::int from app.kt_deals d where d.student_id = s.account_id and d.status not in ('cancelled', 'ended')),
		       (select count(*)::int from app.kt_deals d where d.student_id = s.account_id and d.status = 'cancelled' and d.source = 'app'),
		       `+contractSigned+`, s.apply_from,
		       (select b.stage_id from app.bitrix_stages b where b.entity_type_id = 2 and b.item_id = s.bitrix_deal_id)
		from app.students s where s.account_id = $1`, studentID).Scan(&open, &cancelled, &signed, &applyFrom, &stage)
	if db.IsNoRows(err) {
		return out, httpx.ErrForbidden
	}
	if err != nil {
		return out, err
	}
	r := s.Requests
	switch {
	case open > 0:
		out.Reason = "open_request"
	case !r.Open:
		out.Reason = "closed"
	case r.RequireContract && !signed:
		out.Reason = "no_contract"
	case applyFrom == "kr" && !r.FromKorea:
		out.Reason = "from_korea"
	case applyFrom != "kr" && len(r.StageIDs) > 0 && (stage == nil || !contains(r.StageIDs, *stage)):
		out.Reason = "stage"
	case cancelled >= maxAppRequests:
		out.Reason = "ask_agent"
	default:
		out.CanRequest = true
	}
	return out, nil
}

// studentDealOut is the student's own request or number, without staff notes, commission or Bitrix24 details.
type studentDeal struct {
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	Plan         json.RawMessage `json:"plan"` // the plan as it was when they asked
	PlanName     *string         `json:"planName"`
	SimType      *string         `json:"simType"`
	KoreanNumber *string         `json:"koreanNumber"`
	RequestedAt  time.Time       `json:"requestedAt"`
	RequestNote  string          `json:"requestNote"`
	VisitAt      *time.Time      `json:"visitAt"`
	VisitPlace   string          `json:"visitPlace"`
	SignedOn     *string         `json:"signedOn"`
	SimHandedOn  *string         `json:"simHandedOn"`
	EsimSentOn   *string         `json:"esimSentOn"`
	ContractEnds *string         `json:"contractEndsOn"`
	CancelReason string          `json:"cancelReason"`
	CancelledBy  *string         `json:"cancelledBy"`
	// CanCancel: only while nothing is booked; after that the agent cancels.
	CanCancel bool `json:"canCancel"`
	// FlightSoon: the flight is near and no visit is booked: "contact the KT agent".
	FlightSoon bool `json:"flightSoon"`
}

func (m *Module) studentDeal(ctx context.Context, q querier, studentID string, s Settings) (*studentDeal, error) {
	var d studentDeal
	var signed, handed, esim, ends *time.Time
	var flight *time.Time
	err := q.QueryRow(ctx, `
		select id::text, status, plan_snapshot, plan_snapshot->>'nameMn', sim_type, korean_number, created_at, request_note,
		       visit_at, visit_place, signed_on, sim_handed_on, esim_sent_on, contract_ends_on, cancel_reason, cancelled_by, flight_at
		from app.kt_deals where student_id = $1
		order by (status not in ('cancelled', 'ended')) desc, created_at desc limit 1`, studentID).
		Scan(&d.ID, &d.Status, &d.Plan, &d.PlanName, &d.SimType, &d.KoreanNumber, &d.RequestedAt, &d.RequestNote, &d.VisitAt,
			&d.VisitPlace, &signed, &handed, &esim, &ends, &d.CancelReason, &d.CancelledBy, &flight)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d.SignedOn, d.SimHandedOn, d.EsimSentOn, d.ContractEnds = dateStr(signed), dateStr(handed), dateStr(esim), dateStr(ends)
	if len(d.Plan) == 0 {
		d.Plan = nil
	}
	d.CanCancel = d.Status == "requested"
	// Requests cancelled before the staff note had its own place have it after the reason: "reason: note".
	for _, r := range s.Requests.CancelReasons {
		if strings.HasPrefix(d.CancelReason, r+": ") {
			d.CancelReason = r
		}
	}
	d.FlightSoon = m.flightSoon(d.Status, flight, s)
	return &d, nil
}

// flightSoon: still only requested (no visit booked) and the flight is within the warning days.
func (m *Module) flightSoon(status string, flight *time.Time, s Settings) bool {
	if status != "requested" || flight == nil || s.Requests.FlightWarnDays == 0 {
		return false
	}
	left := flight.Sub(m.now())
	return left > -24*time.Hour && left <= time.Duration(s.Requests.FlightWarnDays)*24*time.Hour
}

// GET /v1/kt/plans/{id} — a plan on sale, or the one the student already asked for.
func (m *Module) studentPlan(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	pl, err := m.loadPlan(ctx, m.d.DB, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	if !m.forSale(pl) {
		var mine bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.kt_deals where student_id = $1 and plan_id = $2)`,
			p.AccountID, pl.ID).Scan(&mine); err != nil {
			return err
		}
		if !mine {
			return httpx.ErrNotFound
		}
	}
	pl.UpdatedBy = ""
	return httpx.OK(w, pl)
}

// POST /v1/kt/requests {planId, simType, note, consent} — the student asks for a KT number. consent must be true:
// it is the student's own agreement to the text shown (requests.consentText), saved with the request.
func (m *Module) createRequest(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		PlanID  string `json:"planId"`
		SimType string `json:"simType"`
		Note    string `json:"note"`
		Consent bool   `json:"consent"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !in.Consent {
		return httpx.NewError(http.StatusBadRequest, "consent_needed", "agree to your details going to KT first")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 500 {
		return httpx.BadRequest("note must have at most 500 characters")
	}
	ctx := r.Context()
	var id string
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// One request at a time per student, even with two taps on two phones: the student's row is the lock.
		if _, err := tx.Exec(ctx, `select 1 from app.students where account_id = $1 for update`, p.AccountID); err != nil {
			return err
		}
		s, err := m.settings(ctx, tx)
		if err != nil {
			return err
		}
		st, err := m.requestState(ctx, tx, p.AccountID, s)
		if err != nil {
			return err
		}
		if !st.CanRequest {
			return httpx.NewError(http.StatusConflict, "cannot_request", "you can't ask for a KT number right now").With("reason", st.Reason)
		}
		pl, err := m.loadPlan(ctx, tx, in.PlanID)
		if err != nil && !errors.Is(err, httpx.ErrNotFound) {
			return err
		}
		if err != nil || !m.forSale(pl) {
			return httpx.NewError(http.StatusBadRequest, "plan_unavailable", "this plan is no longer offered: pick another")
		}
		simType, err := simTypeFor(pl.Kind, in.SimType)
		if err != nil {
			return err
		}
		snap, err := json.Marshal(pl.snapshot())
		if err != nil {
			return err
		}
		var process string
		if err := tx.QueryRow(ctx, `select `+processOf+` from app.students s where s.account_id = $1`, p.AccountID).Scan(&process); err != nil {
			return err
		}
		sync := "none"
		if s.Bitrix.Write && process != processResident { // Bitrix24 takes the request on an arriving student's item only
			sync = "pending"
		}
		if err := tx.QueryRow(ctx, `
			insert into app.kt_deals (student_id, status, plan_id, plan_snapshot, sim_type, request_note, consent_at, consent_text,
			  source, created_by, bitrix_sync, process)
			values ($1, 'requested', $2, $3, $4, $5, $6, $7, 'app', $1, $8, $9) returning id::text`,
			p.AccountID, pl.ID, snap, simType, in.Note, m.now(), s.Requests.ConsentText, sync, process).Scan(&id); err != nil {
			return uniqueError(err)
		}
		if sync == "pending" {
			if err := jobs.EnqueueTx(ctx, tx, KindBitrix, bitrixJob{DealID: id, Step: "request"}); err != nil {
				return err
			}
		}
		if err := audit.Log(ctx, tx, p.AccountID, "kt.request", id, map[string]any{"planId": pl.ID, "simType": simType, "process": process}); err != nil {
			return err
		}
		body := "KT-ийн агент тантай холбогдож, KT-д очих цагийг товлоно."
		if process == processResident {
			body = "KT-ийн агент тантай холбогдож, Солонгост дугаараа хэрхэн авахыг тохирно."
		}
		return m.notif.NotifyTx(ctx, tx, p.AccountID, "app", "KT-ийн хүсэлт тань ирлээ",
			body, map[string]any{"route": requestRoute, "ktDealId": id})
	})
	if err != nil {
		return err
	}
	return m.studentHome(w, r)
}

// simTypeFor: a SIM plan is a physical SIM and an eSIM plan an eSIM; rentals and purchases take either.
func simTypeFor(kind, asked string) (*string, error) {
	switch asked {
	case "", "sim", "esim":
	default:
		return nil, httpx.BadRequest("simType must be sim or esim")
	}
	if kind == "sim" || kind == "esim" {
		if asked != "" && asked != kind {
			return nil, httpx.BadRequest("this plan is for " + map[string]string{"sim": "a physical SIM", "esim": "an eSIM"}[kind])
		}
		return &kind, nil
	}
	if asked == "" {
		return nil, nil
	}
	return &asked, nil
}

// DELETE /v1/kt/requests/current — the student cancels while the request is only "requested". Once a visit is
// booked, cancelling goes through the agent (409 ask_agent).
func (m *Module) cancelRequest(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var id, status string
		err := tx.QueryRow(ctx, `select id::text, status from app.kt_deals
			where student_id = $1 and status not in ('cancelled', 'ended') for update`, p.AccountID).Scan(&id, &status)
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusConflict, "no_request", "you have no KT request to cancel")
		}
		if err != nil {
			return err
		}
		if status != "requested" {
			return httpx.NewError(http.StatusConflict, "ask_agent", "your visit is booked: ask the KT agent to cancel")
		}
		if _, err := tx.Exec(ctx, `update app.kt_deals set status = 'cancelled', cancelled_by = 'student', cancel_reason = $2,
			version = version + 1 where id = $1`, id, defaultCancelReasons[0]); err != nil {
			return err
		}
		return audit.Log(ctx, tx, p.AccountID, "kt.request.cancel", id, nil)
	})
	if err != nil {
		return err
	}
	return m.studentHome(w, r)
}

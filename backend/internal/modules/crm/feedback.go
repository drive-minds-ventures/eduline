package crm

// Complaints and thanks reception writes down, counted per consultant and month.
//
//   GET  /admin/v1/crm/feedback            what this person may see, newest first, with the counts
//   GET  /admin/v1/crm/feedback/people     the consultants one can be about
//   POST /admin/v1/crm/feedback            write one down
//   POST /admin/v1/crm/feedback/{id}/handled {note}   a manager has dealt with it
//
// Who sees what (seesFeedback): admins and directors all of it; a consultant team's manager their team's, but never a
// complaint about themselves; the customer centre's manager all, its people what they wrote down; a consultant only
// the thanks they got.

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const complaint = "complaint"

type feedback struct {
	ID             string     `json:"id"`
	Kind           string     `json:"kind"` // complaint | thanks
	Body           string     `json:"body"`
	Student        string     `json:"student"`
	DealID         *int64     `json:"dealId"`
	ConsultantID   *int64     `json:"consultantId"`
	ConsultantName string     `json:"consultantName"`
	Team           string     `json:"team"`
	CreatedBy      string     `json:"createdBy"`
	CreatedAt      time.Time  `json:"createdAt"`
	HandledBy      string     `json:"handledBy"`
	HandledAt      *time.Time `json:"handledAt"`
	HandledNote    string     `json:"handledNote"`
	CanHandle      bool       `json:"canHandle"`

	author string // account id
}

func (m *Module) feedbackRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Get("/feedback", httpx.H(m.listFeedback))
	r.With(write).Get("/feedback/people", httpx.H(m.feedbackPeople))
	r.With(write).Post("/feedback", httpx.H(m.addFeedback))
	r.With(write).Post("/feedback/{id}/handled", httpx.H(m.handleFeedback))
}

// mayRecordFeedback: whoever meets visitors (the customer centre and the deposit desk at reception), and managers. Not KT's own people:
// they aren't Eduline's staff, and the list of consultants to choose from isn't theirs to read.
func mayRecordFeedback(p Persona) bool {
	return (IsManager(p) && !KTOutsider(p)) || slices.Contains(p.Teams, "cc") || slices.Contains(p.Teams, "deposit")
}

func managesFeedback(p Persona, f feedback) bool {
	if IsAdmin(p) || slices.Contains(p.Teams, "mgmt") {
		return true
	}
	if p.Role != RoleManager {
		return false
	}
	if f.Kind == complaint && f.ConsultantID != nil && isUser(p, *f.ConsultantID) {
		return false // the directors deal with a complaint about a manager
	}
	return slices.Contains(p.Teams, "cc") || (f.Team != "" && slices.Contains(p.Teams, f.Team))
}

func seesFeedback(p Persona, account string, f feedback) bool {
	if managesFeedback(p, f) {
		return true
	}
	mine := f.ConsultantID != nil && isUser(p, *f.ConsultantID)
	if mine {
		return f.Kind != complaint
	}
	return f.author == account && p.ViewAs == nil
}

// readFeedback is what the person may see since a day.
func (m *Module) readFeedback(ctx context.Context, since time.Time) ([]feedback, error) {
	const name = `coalesce(nullif(%s.display_name, ''), split_part(coalesce(%s.email, ''), '@', 1), '')`
	by, handled := strings.NewReplacer("%s.d", "s.d", "%s.e", "a.e").Replace(name), strings.NewReplacer("%s.d", "hs.d", "%s.e", "ha.e").Replace(name)
	rows, err := m.d.DB.Query(ctx, `select f.id::text, f.kind, f.body, f.student, f.deal_id, f.consultant_id, f.consultant_name, f.team, `+by+`,
			f.created_at, `+handled+`, f.handled_at, f.handled_note, coalesce(f.created_by::text, '')
		from app.customer_feedback f
		left join app.accounts a on a.id = f.created_by left join app.staff_members s on s.account_id = f.created_by
		left join app.accounts ha on ha.id = f.handled_by left join app.staff_members hs on hs.account_id = f.handled_by
		where f.created_at >= $1 order by f.created_at desc`, since)
	if err != nil {
		return nil, err
	}
	p, me := personaFrom(ctx), actualFrom(ctx).AccountID
	out := []feedback{}
	var f feedback
	_, err = pgx.ForEachRow(rows, []any{&f.ID, &f.Kind, &f.Body, &f.Student, &f.DealID, &f.ConsultantID, &f.ConsultantName, &f.Team, &f.CreatedBy,
		&f.CreatedAt, &f.HandledBy, &f.HandledAt, &f.HandledNote, &f.author}, func() error {
		if seesFeedback(p, me, f) {
			f.CanHandle = f.Kind == complaint && managesFeedback(p, f)
			out = append(out, f)
		}
		return nil
	})
	return out, err
}

type feedbackCount struct {
	ConsultantID *int64 `json:"consultantId"`
	Name         string `json:"name"`
	Team         string `json:"team"`
	Month        string `json:"month"` // 2026-12
	Complaints   int    `json:"complaints"`
	Thanks       int    `json:"thanks"`
}

const feedbackItems = 200

// GET /admin/v1/crm/feedback?months=6: this month and the ones before it.
func (m *Module) listFeedback(w http.ResponseWriter, r *http.Request) error {
	ctx, p := r.Context(), personaFrom(r.Context())
	months := 6
	if r.URL.Query().Get("months") == "12" {
		months = 12
	}
	now := time.Now().In(ulaanbaatar)
	list, err := m.readFeedback(ctx, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, ulaanbaatar).AddDate(0, 1-months, 0))
	if err != nil {
		return err
	}
	counts, open := []*feedbackCount{}, 0
	for _, f := range list {
		if f.Kind == complaint && f.HandledAt == nil {
			open++
		}
		month := f.CreatedAt.In(ulaanbaatar).Format("2006-01")
		i := slices.IndexFunc(counts, func(c *feedbackCount) bool {
			same := c.ConsultantID == nil && f.ConsultantID == nil || c.ConsultantID != nil && f.ConsultantID != nil && *c.ConsultantID == *f.ConsultantID
			return same && c.Month == month
		})
		if i < 0 {
			i = len(counts)
			counts = append(counts, &feedbackCount{ConsultantID: f.ConsultantID, Name: f.ConsultantName, Team: f.Team, Month: month})
		}
		if f.Kind == complaint {
			counts[i].Complaints++
		} else {
			counts[i].Thanks++
		}
	}
	manages := IsManager(p) || slices.Contains(p.Teams, "mgmt")
	if !manages {
		counts = []*feedbackCount{}
	}
	return httpx.OK(w, map[string]any{"items": list[:min(len(list), feedbackItems)], "counts": counts, "openComplaints": open,
		"canRecord": mayRecordFeedback(p), "manages": manages})
}

type feedbackPerson struct {
	newStudentPerson
	Team string `json:"team"`
}

func (m *Module) consultantsOfAll(ctx context.Context) ([]feedbackPerson, error) {
	out := []feedbackPerson{}
	for _, d := range programmeDeals {
		people, err := m.teamPeople(ctx, d.Team)
		if err != nil {
			return nil, err
		}
		for _, x := range people {
			if !slices.ContainsFunc(out, func(y feedbackPerson) bool { return y.ID == x.ID }) {
				out = append(out, feedbackPerson{x, d.Team})
			}
		}
	}
	slices.SortFunc(out, func(a, b feedbackPerson) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// GET /admin/v1/crm/feedback/people
func (m *Module) feedbackPeople(w http.ResponseWriter, r *http.Request) error {
	if !mayRecordFeedback(personaFrom(r.Context())) {
		return httpx.ErrForbidden
	}
	list, err := m.consultantsOfAll(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": list})
}

// POST /admin/v1/crm/feedback {kind, body, student, dealId?, consultantId?}
func (m *Module) addFeedback(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Kind         string `json:"kind"`
		Body         string `json:"body"`
		Student      string `json:"student"`
		DealID       int64  `json:"dealId"`
		ConsultantID int64  `json:"consultantId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx, p := r.Context(), personaFrom(r.Context())
	if !mayRecordFeedback(p) {
		return httpx.ErrForbidden
	}
	in.Body, in.Student = strings.TrimSpace(in.Body), cleanName(in.Student)
	switch {
	case in.Kind != complaint && in.Kind != "thanks":
		return httpx.BadRequest("kind must be complaint or thanks")
	case in.Body == "" || utf8.RuneCountInString(in.Body) > 2000 || utf8.RuneCountInString(in.Student) > 200:
		return httpx.NewError(http.StatusBadRequest, "bad_text", "Юу болсныг 1–2000 тэмдэгтээр бичнэ үү.")
	}
	var who feedbackPerson
	if in.ConsultantID != 0 {
		people, err := m.consultantsOfAll(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(people, func(x feedbackPerson) bool { return x.ID == in.ConsultantID })
		if i < 0 {
			return httpx.NewError(http.StatusBadRequest, "bad_consultant", "Зөвлөхөө жагсаалтаас сонгоно уу.")
		}
		who = people[i]
	}
	if in.DealID != 0 {
		// Only a link to a card they could open themselves.
		if _, ref, err := m.ownItem(ctx, 2, in.DealID); err != nil {
			return err
		} else if !CanRead(p, ref) {
			return httpx.ErrNotFound
		}
	}
	var id string
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into app.customer_feedback (kind, body, student, deal_id, consultant_id, consultant_name, team, created_by)
				values ($1, $2, $3, $4, $5, $6, $7, $8) returning id::text`,
			in.Kind, in.Body, in.Student, nullable(in.DealID), nullable(in.ConsultantID), who.Name, who.Team, actualFrom(ctx).AccountID).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "feedback.create", "feedback:"+id, map[string]any{"kind": in.Kind, "consultant": in.ConsultantID})
	}); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id})
}

// POST /admin/v1/crm/feedback/{id}/handled {note}
func (m *Module) handleFeedback(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Note string `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	list, err := m.readFeedback(ctx, time.Time{})
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(f feedback) bool { return f.ID == id.String() })
	if i < 0 {
		return httpx.ErrNotFound
	}
	if !list[i].CanHandle {
		return httpx.ErrForbidden
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		me := actualFrom(ctx).AccountID
		if _, err := tx.Exec(ctx, `update app.customer_feedback set handled_by = $2, handled_at = coalesce(handled_at, now()), handled_note = $3 where id = $1`,
			id, me, cut(cmp.Or(strings.TrimSpace(in.Note), list[i].HandledNote), 1000)); err != nil {
			return err
		}
		return audit.Log(ctx, tx, me, "feedback.handled", "feedback:"+id.String(), nil)
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

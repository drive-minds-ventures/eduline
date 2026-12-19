// Package forms — the student's step 3 form ("Мэдээлэл"), saved as they go (app.student_forms). The questions
// are the app's (apps/student/src/features/step3/definitions.ts); the app sends its answers together with the
// questions as it showed them, so the dashboard shows each answer with its label (crm/app.go) without a second
// copy of the questions here. A saved form also tells where the student is: started = step 3, sent = step 4
// (accounts' Profile.formStartedAt / formSubmittedAt), and the document box opens with step 3 (documents).
package forms

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Limits on what a student can store: the form has about 20 questions in 4 sections.
const (
	maxAnswers  = 100
	maxKey      = 64
	maxText     = 1000
	maxChips    = 20
	maxSections = 8
	maxFields   = 30
	maxSection  = 3 // done holds section indexes 0..maxSection
)

type Module struct {
	d    *deps.Deps
	docs documentBox
}

// documentBox is what put needs from the documents module (which crm, and so forms, can't import): how many
// required documents the student hasn't sent yet.
type documentBox interface {
	Outstanding(ctx context.Context, studentID string) (int, error)
}

// rowQuerier is what Load needs: a pool or a transaction.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func New(d *deps.Deps, docs documentBox) *Module { return &Module{d: d, docs: docs} }

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/me/form", httpx.H(m.get))
		r.Put("/me/form", httpx.H(m.put))
	})
}

// AdminRoutes: staff read the form on the student's card, through the CRM record (crm/app.go), which checks
// the staff member may see that record.
func (m *Module) AdminRoutes(chi.Router) {}

// Field is one question as the app showed it.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Section is one card of the form.
type Section struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

// Form is the saved form. Answers values are a string (text, single chip) or a list of strings (multi chips).
type Form struct {
	Started         bool           `json:"started"`
	Answers         map[string]any `json:"answers"`
	Sections        []Section      `json:"sections"`
	Done            []int          `json:"done"`
	SubmittedAt     *time.Time     `json:"submittedAt"`
	VisaSubmittedAt *time.Time     `json:"visaSubmittedAt"`
	UpdatedAt       *time.Time     `json:"updatedAt"`
}

// Load reads a student's form; Started false (and empty lists) when there is none. Used by the dashboard too.
func Load(ctx context.Context, q rowQuerier, studentID string) (Form, error) {
	f := Form{Answers: map[string]any{}, Sections: []Section{}, Done: []int{}}
	var answers, sections []byte
	var done []int16
	var updated time.Time
	err := q.QueryRow(ctx, `select answers, sections, done, submitted_at, visa_submitted_at, updated_at
		from app.student_forms where student_id = $1`, studentID).
		Scan(&answers, &sections, &done, &f.SubmittedAt, &f.VisaSubmittedAt, &updated)
	if db.IsNoRows(err) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	f.Started, f.UpdatedAt = true, &updated
	if err := json.Unmarshal(answers, &f.Answers); err != nil {
		return f, err
	}
	if err := json.Unmarshal(sections, &f.Sections); err != nil {
		return f, err
	}
	for _, d := range done {
		f.Done = append(f.Done, int(d))
	}
	return f, nil
}

// GET /v1/me/form
func (m *Module) get(w http.ResponseWriter, r *http.Request) error {
	f, err := Load(r.Context(), m.d.DB, auth.MustFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, f)
}

type putIn struct {
	Answers  map[string]any `json:"answers"`
	Sections []Section      `json:"sections"`
	Done     []int          `json:"done"`
	// Submit: "info" = the student sent the form to the consultant (step 3 done); "visa" = higher-ed's step 4
	// part. Sending again keeps the first time.
	Submit string `json:"submit"`
}

func (in *putIn) validate() error {
	if in.Answers == nil {
		in.Answers = map[string]any{}
	}
	if len(in.Answers) > maxAnswers {
		return httpx.BadRequest("too many answers")
	}
	for k, v := range in.Answers {
		if k == "" || len(k) > maxKey {
			return httpx.BadRequest("bad answer key")
		}
		switch x := v.(type) {
		case string:
			if utf8.RuneCountInString(x) > maxText {
				return httpx.BadRequest("answer " + k + " is too long")
			}
		case []any:
			if len(x) > maxChips {
				return httpx.BadRequest("answer " + k + " has too many choices")
			}
			for _, c := range x {
				s, ok := c.(string)
				if !ok || utf8.RuneCountInString(s) > maxText {
					return httpx.BadRequest("answer " + k + " must be a list of strings")
				}
			}
		default:
			return httpx.BadRequest("answer " + k + " must be a string or a list of strings")
		}
	}
	if in.Sections == nil {
		in.Sections = []Section{}
	}
	if len(in.Sections) > maxSections {
		return httpx.BadRequest("too many sections")
	}
	for _, s := range in.Sections {
		if utf8.RuneCountInString(s.Title) > 200 || len(s.Fields) > maxFields {
			return httpx.BadRequest("bad section")
		}
		for _, f := range s.Fields {
			if f.Key == "" || len(f.Key) > maxKey || utf8.RuneCountInString(f.Label) > 200 {
				return httpx.BadRequest("bad field")
			}
		}
	}
	if in.Done == nil {
		in.Done = []int{}
	}
	if len(in.Done) > maxSection+1 {
		return httpx.BadRequest("too many done sections")
	}
	for _, d := range in.Done {
		if d < 0 || d > maxSection {
			return httpx.BadRequest("done holds section indexes 0–3")
		}
	}
	switch in.Submit {
	case "", "info", "visa":
	default:
		return httpx.BadRequest(`submit must be "info" or "visa"`)
	}
	return nil
}

// PUT /v1/me/form {answers, sections, done, submit?} → the saved form. Saving the same body twice changes nothing
// but updated_at.
func (m *Module) put(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in putIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var group string
	var test bool
	err := m.d.DB.QueryRow(r.Context(), `select coalesce(s.group_id, ''),
		  s.demo_journey_step is not null or coalesce(lower(a.email) like '%@example.com', false)
		from app.students s join app.accounts a on a.id = s.account_id where s.account_id = $1`, p.AccountID).
		Scan(&group, &test)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusConflict, "no_profile", "finish sign-up first (PUT /v1/me/profile)")
	}
	if err != nil {
		return err
	}
	// The part sent from the documents screen (higher-ed: step 4's "visa"; language: step 3) waits for every
	// required document. Test accounts (seed-demo, @example.com) may send without them.
	if !test && (in.Submit == "visa" || in.Submit == "info" && group == "language") {
		missing, err := m.docs.Outstanding(r.Context(), p.AccountID)
		if err != nil {
			return err
		}
		if missing > 0 {
			return httpx.NewError(http.StatusConflict, "documents_missing", "upload every required document first")
		}
	}
	answers, _ := json.Marshal(in.Answers)
	sections, _ := json.Marshal(in.Sections)
	done := make([]int16, 0, len(in.Done))
	for _, d := range in.Done {
		done = append(done, int16(d)) //nolint:gosec // validated 0..3
	}
	_, err = m.d.DB.Exec(r.Context(), `
		insert into app.student_forms (student_id, answers, sections, done, submitted_at, visa_submitted_at)
		values ($1, $2, $3, $4, case when $5 = 'info' then now() end, case when $5 = 'visa' then now() end)
		on conflict (student_id) do update set answers = excluded.answers, sections = excluded.sections,
		  done = excluded.done, updated_at = now(),
		  submitted_at = coalesce(app.student_forms.submitted_at, excluded.submitted_at),
		  visa_submitted_at = coalesce(app.student_forms.visa_submitted_at, excluded.visa_submitted_at)`,
		p.AccountID, answers, sections, done, in.Submit)
	if err != nil {
		return err
	}
	f, err := Load(r.Context(), m.d.DB, p.AccountID)
	if err != nil {
		return err
	}
	return httpx.OK(w, f)
}

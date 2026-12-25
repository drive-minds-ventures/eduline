package consent

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/alerts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// LineNote is what the student reads on an identity document's line while a parent hasn't agreed.
const LineNote = "Эцэг эх, асран хамгаалагч зөвшөөрсний дараа илгээнэ. Профайл → «Эцэг эх, асран хамгаалагч» хэсгээс урина уу."

// Notifier sends an inbox message and a phone alert (modules/notifications).
type Notifier interface {
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

// Todos asks the student's consultant (crm.Activity).
type Todos interface {
	ParentTodo(ctx context.Context, student, text, source string) func(pgx.Tx) error
}

// Gate stops an identity document that has no parent's agreement.
type Gate struct {
	d     *deps.Deps
	notif Notifier
	todos Todos
}

func NewGate(d *deps.Deps, notif Notifier, todos Todos) *Gate {
	return &Gate{d: d, notif: notif, todos: todos}
}

const todoSource = "consent:"

// tellAgain: a student who keeps trying is told once a day.
const tellAgain = 24 * time.Hour

// Check: may the student send this identity document? When a parent hasn't agreed: 403, the student is told how to
// invite one, and their consultant gets a to-do.
func (g *Gate) Check(ctx context.Context, student, label string) error {
	st, err := Of(ctx, g.d.DB, student)
	if err != nil || !st.Blocks() {
		return err
	}
	todo := g.todos.ParentTodo(ctx, student, "18 нас хүрээгүй сурагч «"+label+"» илгээх гэсэн ч эцэг эх нь зөвшөөрөөгүй байна. "+
		"Эцэг эхийг апп-д урихад нь туслах, эсвэл зөвшөөрлийг нь аваад карт дээр «Эцэг эх зөвшөөрсөн» гэж тэмдэглэнэ үү.", todoSource+student)
	if err := pgx.BeginFunc(ctx, g.d.DB, func(tx pgx.Tx) error {
		var tell bool
		if err := tx.QueryRow(ctx, `insert into app.parent_consent_waits as w (student_id) values ($1)
			on conflict (student_id) do update set last_at = now()
			returning w.told_at is null or w.told_at < now() - $2::interval`, student, tellAgain).Scan(&tell); err != nil {
			return err
		}
		if err := todo(tx); err != nil || !tell {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.parent_consent_waits set told_at = now() where student_id = $1`, student); err != nil {
			return err
		}
		return g.notif.NotifyTx(ctx, tx, student, "app", "Эцэг эхийн зөвшөөрөл хэрэгтэй",
			"18 нас хүрээгүй тул паспорт, иргэний үнэмлэхээ илгээхийн өмнө эцэг эх, асран хамгаалагчаа апп-д урина уу. "+
				"Асуух зүйл байвал зөвлөхдөө бичээрэй.",
			alerts.With(map[string]any{"route": "/profile"}, alerts.Meta{Kind: alerts.Consultant}))
	}); err != nil {
		return err
	}
	return httpx.NewError(http.StatusForbidden, "parent_consent_required", LineNote)
}

// Settle: a parent has agreed, so the consultant's to-do is done and the student no longer waits. student is an SQL
// expression over $1 (id).
func Settle(ctx context.Context, tx pgx.Tx, student, id, by string) error {
	if _, err := tx.Exec(ctx, `update app.staff_todos set done_at = now(), done_by = $2
		where source = '`+todoSource+`' || `+student+`::text and done_at is null`, id, by); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `delete from app.parent_consent_waits where student_id = `+student, id)
	return err
}

/* ───────────── the dashboard ───────────── */

// Access says which app students a person on staff may open (crm/student_access.go).
type Access interface {
	ReadsStudent(r *http.Request, studentID string) (bool, error)
}

// Module is the staff side: /admin/v1/parent-consents.
type Module struct {
	g      *Gate
	access Access
}

func New(g *Gate, access Access) *Module { return &Module{g: g, access: access} }

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/parent-consents", httpx.H(m.waiting))
	r.Get("/parent-consents/{id}", httpx.H(m.get))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireStaff(auth.RoleConsultant))
		r.Put("/parent-consents/{id}", httpx.H(m.record))
		r.Delete("/parent-consents/{id}", httpx.H(m.withdraw))
	})
}

func (m *Module) student(r *http.Request) (string, error) {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return "", httpx.ErrNotFound
	}
	ok, err := m.access.ReadsStudent(r, id)
	if err == nil && !ok {
		err = httpx.ErrForbidden
	}
	return id, err
}

type waitingRow struct {
	State
	StudentID string  `json:"studentId"`
	Name      string  `json:"name"`
	Phone     *string `json:"phone"`
	BirthDate string  `json:"birthDate"`
	DealID    *int64  `json:"dealId"`
}

// GET /admin/v1/parent-consents → the students under 18 the person may open whose identity documents wait for a parent.
func (m *Module) waiting(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	rows, err := m.g.d.DB.Query(ctx, Waiting)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	out := []waitingRow{}
	for _, id := range ids {
		if ok, err := m.access.ReadsStudent(r, id); err != nil {
			return err
		} else if !ok {
			continue
		}
		x := waitingRow{StudentID: id}
		if x.State, err = Of(ctx, m.g.d.DB, id); err != nil {
			return err
		}
		if err := m.g.d.DB.QueryRow(ctx, `select trim(concat_ws(' ', s.last_name, s.first_name)), a.phone, to_char(s.birth_date, 'YYYY-MM-DD'), s.bitrix_deal_id
			from app.students s join app.accounts a on a.id = s.account_id where s.account_id = $1`, id).
			Scan(&x.Name, &x.Phone, &x.BirthDate, &x.DealID); err != nil {
			return err
		}
		out = append(out, x)
	}
	return httpx.OK(w, map[string]any{"items": out})
}

func (m *Module) get(w http.ResponseWriter, r *http.Request) error {
	id, err := m.student(r)
	if err != nil {
		return err
	}
	return m.answer(w, r, id)
}

func (m *Module) answer(w http.ResponseWriter, r *http.Request, id string) error {
	st, err := Of(r.Context(), m.g.d.DB, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, st)
}

// PUT /admin/v1/parent-consents/{id} {parentName, relation, how, note}: a parent agreed in front of staff.
func (m *Module) record(w http.ResponseWriter, r *http.Request) error {
	id, err := m.student(r)
	if err != nil {
		return err
	}
	var in struct {
		ParentName string `json:"parentName"`
		Relation   string `json:"relation"`
		How        string `json:"how"`
		Note       string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.ParentName, in.Note = strings.TrimSpace(in.ParentName), strings.TrimSpace(in.Note)
	switch {
	case in.ParentName == "" || len([]rune(in.ParentName)) > 200:
		return httpx.BadRequest("Эцэг эхийн нэрийг бичнэ үү.")
	case !slices.Contains([]string{"mother", "father", "other"}, in.Relation):
		return httpx.BadRequest("relation: mother, father or other")
	case !slices.Contains([]string{"paper", "office", "phone"}, in.How):
		return httpx.BadRequest("how: paper, office or phone")
	case len([]rune(in.Note)) > 500:
		return httpx.BadRequest("note must have at most 500 characters")
	}
	ctx, by := r.Context(), auth.MustFrom(r.Context()).AccountID
	err = pgx.BeginFunc(ctx, m.g.d.DB, func(tx pgx.Tx) error {
		var waited bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.parent_consent_waits where student_id = s.account_id)
			from app.students s where s.account_id = $1 for update`, id).Scan(&waited); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update app.parent_consents set withdrawn_at = now(), withdrawn_by = $2
			where student_id = $1 and withdrawn_at is null`, id, by); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into app.parent_consents (student_id, parent_name, relation, how, note, recorded_by)
			values ($1, $2, $3, $4, $5, $6)`, id, in.ParentName, in.Relation, in.How, in.Note, by); err != nil {
			return err
		}
		if err := Settle(ctx, tx, "$1::uuid", id, by); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, by, "parent_consent.record", "student:"+id, map[string]any{"how": in.How, "relation": in.Relation}); err != nil {
			return err
		}
		if !waited {
			return nil
		}
		return m.g.notif.NotifyTx(ctx, tx, id, "app", "Бичиг баримтаа илгээж болно",
			"Эцэг эхийн тань зөвшөөрлийг бүртгэлээ. Паспорт, үнэмлэхээ одоо илгээнэ үү.",
			alerts.With(map[string]any{"route": "/documents"}, alerts.Meta{Kind: alerts.Consultant}))
	})
	if err != nil {
		return err
	}
	return m.answer(w, r, id)
}

// DELETE /admin/v1/parent-consents/{id}: written down by mistake, or the parent changed their mind. Files already sent stay.
func (m *Module) withdraw(w http.ResponseWriter, r *http.Request) error {
	id, err := m.student(r)
	if err != nil {
		return err
	}
	ctx, by := r.Context(), auth.MustFrom(r.Context()).AccountID
	err = pgx.BeginFunc(ctx, m.g.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.parent_consents set withdrawn_at = now(), withdrawn_by = $2
			where student_id = $1 and withdrawn_at is null`, id, by)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return audit.Log(ctx, tx, by, "parent_consent.withdraw", "student:"+id, nil)
	})
	if err != nil {
		return err
	}
	return m.answer(w, r, id)
}

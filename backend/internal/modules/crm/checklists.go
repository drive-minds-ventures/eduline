package crm

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Checklist contains only display labels and completion, never answers or file metadata.
type ChecklistRow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type Checklist struct {
	Rows  []ChecklistRow `json:"rows"`
	Done  int            `json:"done"`
	Total int            `json:"total"`
}

func (c *Checklist) Add(id, title string, done bool) {
	c.Rows = append(c.Rows, ChecklistRow{id, title, done})
	c.Total++
	if done {
		c.Done++
	}
}

type studentChecklists struct {
	ReviewCount int       `json:"reviewCount,omitempty"`
	Materials   Checklist `json:"materials"`
	Forms       Checklist `json:"forms"`
}

func (m *Module) checklists(ctx context.Context, sid string) (studentChecklists, error) {
	var out studentChecklists
	if m.docs == nil {
		return out, httpx.ErrNotFound
	}
	materials, err := m.docs.Checklist(ctx, sid)
	if err != nil {
		return out, err
	}
	out.Materials = materials
	out.Forms.Rows = []ChecklistRow{}
	// Only completion is shared. Private drafts and corrections remain incomplete.
	forms, err := m.formsFor(ctx, sid, "", auth.MustFrom(ctx).AccountID != sid)
	if err != nil {
		return out, err
	}
	for _, form := range forms {
		out.Forms.Add(form.Key, form.Title, form.Status == "submitted" || form.Status == "approved")
	}
	return out, nil
}

func (m *Module) studentChecklists(w http.ResponseWriter, r *http.Request) error {
	return m.sendChecklists(w, r, auth.MustFrom(r.Context()).AccountID)
}

func (m *Module) sendChecklists(w http.ResponseWriter, r *http.Request, sid string) error {
	w.Header().Set("Cache-Control", "no-store")
	lists, err := m.checklists(r.Context(), sid)
	if err != nil {
		return err
	}
	if auth.MustFrom(r.Context()).AccountID != sid {
		if err := m.d.DB.QueryRow(r.Context(), `select coalesce((select review_count from app.document_review_counts where student_id=$1),0)`, sid).Scan(&lists.ReviewCount); err != nil {
			return err
		}
	}
	return httpx.OK(w, lists)
}

func (m *Module) recordChecklists(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	contact, edit, _, err := m.recordContact(ctx, et, id)
	if err != nil {
		return err
	}
	if !edit || !canWriteApp(actualFrom(ctx)) {
		return httpx.ErrForbidden
	}
	student, err := m.studentByContact(ctx, contact)
	if err != nil {
		return err
	}
	if student == nil {
		return errNotInApp
	}
	if r.Method == http.MethodGet {
		return m.sendChecklists(w, r, student.ID)
	}
	// Verify a particular upload. Replacing the file cannot inherit this approval.
	docID := chi.URLParam(r, "docID")
	actor := actualFrom(ctx).AccountID
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.student_documents set verified_at=now()
   where id::text=$1 and student_id=$2 and status='uploaded' and deleted_at is null and (verified_at is null or id in (select id from app.document_ocr_reviews where stale))`, docID, student.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var verified bool
			if err := tx.QueryRow(ctx, `select exists(select 1 from app.student_documents where id::text=$1 and student_id=$2 and verified_at is not null and status='uploaded' and deleted_at is null)`, docID, student.ID).Scan(&verified); err != nil {
				return err
			}
			if !verified {
				return httpx.ErrNotFound
			}
			return nil
		}
		return audit.Log(ctx, tx, actor, "document.verify", "document:"+docID, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

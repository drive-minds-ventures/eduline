package finance

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// Proofs are payments to a school. Approval must never add money to Eduline's cash report.
type transferProof struct {
	ID      string    `json:"id"`
	Purpose string    `json:"purpose"`
	Amount  int64     `json:"amount"`
	Created time.Time `json:"createdAt"`
	Status  string    `json:"status"`
	Email   string    `json:"email,omitempty"`
}

func (m *Module) proofs(ctx context.Context, owner string) ([]transferProof, error) {
	rows, err := m.d.DB.Query(ctx, `select p.id::text,p.purpose,p.amount,p.created_at,p.status,case when $1='' then coalesce(a.email,'') else '' end
 from app.transfer_proofs p join app.accounts a on p.student_id=a.id where ($1='' or p.student_id::text=$1) and p.mode=$2 order by p.created_at desc`, owner, m.d.Config.QPay.Mode)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[transferProof])
}

func (m *Module) uploadProof(w http.ResponseWriter, r *http.Request) error {
	if m.d.Config.QPay.Mode != "mock" && m.d.Config.QPay.Mode != "bank" {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	student := auth.MustFrom(ctx).AccountID
	const limit = 10 << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: MaxBytesReader caps the entire request above.
		return httpx.BadRequest("invalid upload or file too large")
	}
	defer r.MultipartForm.RemoveAll() //nolint:errcheck // temporary files
	purpose := r.PostForm.Get("purpose")
	amount, err := strconv.ParseInt(r.PostForm.Get("amount"), 10, 64)
	if err != nil || amount < 1 || amount > 999999999999 || (purpose != "tuition" && purpose != "dorm") {
		return httpx.BadRequest("invalid purpose or KRW amount")
	}
	file, h, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file required")
	}
	defer file.Close()
	if h.Size > limit {
		return httpx.BadRequest("maximum 10 MB")
	}
	prefix, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil {
		return err
	}
	typ := http.DetectContentType(prefix)
	ext := map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png"}[typ]
	if ext == "" {
		return httpx.BadRequest("expected PDF, JPEG or PNG")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	key := storage.Key(m.d.Config.QPay.Mode+"-proofs", student, "receipt"+ext)
	if err = m.d.Storage.Put(ctx, key, file, h.Size, typ); err != nil {
		return err
	}
	id := uuid.NewString()
	err = m.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.transfer_proofs(id,student_id,purpose,amount,file_key,mode) values($1,$2,$3,$4,$5,$6)`, id, student, purpose, amount, key, m.d.Config.QPay.Mode); err != nil {
			return err
		}
		return audit.Log(ctx, tx, student, "finance.proof.upload", "proof:"+id, map[string]any{"purpose": purpose, "amount": amount})
	})
	if err != nil {
		_ = m.d.Storage.Delete(context.WithoutCancel(ctx), key)
		return err
	}
	return httpx.JSON(w, 201, map[string]string{"id": id})
}

func (m *Module) proofURL(w http.ResponseWriter, r *http.Request) error {
	if !accessFrom(r.Context()).keepsBooks("kr") {
		return httpx.ErrForbidden
	}
	if m.d.Config.QPay.Mode != "mock" && m.d.Config.QPay.Mode != "bank" {
		return httpx.ErrNotFound
	}
	var key string
	err := m.d.DB.QueryRow(r.Context(), `select file_key from app.transfer_proofs where id::text=$1 and mode=$2`, chi.URLParam(r, "id"), m.d.Config.QPay.Mode).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	url, err := m.d.Storage.PresignGet(r.Context(), key, 5*time.Minute)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return httpx.OK(w, map[string]string{"url": url})
}

func (m *Module) reviewProof(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.keepsBooks("kr") {
		return httpx.ErrForbidden
	}
	if m.d.Config.QPay.Mode != "mock" && m.d.Config.QPay.Mode != "bank" {
		return httpx.ErrNotFound
	}
	var in struct{ Status string }
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Status != "approved" && in.Status != "rejected" {
		return httpx.BadRequest("invalid status")
	}
	ctx, id := r.Context(), chi.URLParam(r, "id")
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		var student string
		err := tx.QueryRow(ctx, `update app.transfer_proofs set status=$2,reviewer=$3,reviewed_at=now() where id::text=$1 and status='pending' and mode=$4 returning student_id::text`, id, in.Status, a.AccountID, m.d.Config.QPay.Mode).Scan(&student)
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict("proof_unavailable", "Receipt missing or already reviewed")
		}
		if err != nil {
			return err
		}
		title := "Баримт баталгаажлаа"
		if in.Status == "rejected" {
			title = "Баримтаа дахин илгээнэ үү"
		}
		if _, err = tx.Exec(ctx, `insert into app.notifications(account_id,source,title,data,push_status) values($1,'admin',$2,'{"route":"/payments"}','skipped')`, student, title); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.proof.review", "proof:"+id, map[string]string{"status": in.Status})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"status": in.Status})
}

package files

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

func (m *Module) streamSniffed(w http.ResponseWriter, r *http.Request, objectKey, filename string, auditAction, auditTarget string, actual crm.Actual, persona crm.Persona, auditExtra map[string]any, forcePDF bool) error {
	rc, info, err := m.d.Storage.Open(r.Context(), objectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return httpx.ErrNotFound
	}
	if err != nil {
		slog.WarnContext(r.Context(), "files: open indexed object failed", "key", objectKey, "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	defer rc.Close()

	// Never trust stored content_type on direct-to-S3 student uploads: sniff the real bytes first.
	var prefix [512]byte
	n, readErr := io.ReadFull(rc, prefix[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sniffed := "application/octet-stream"
	if n > 0 {
		sniffed = http.DetectContentType(prefix[:n])
	}
	resolvedMIME, _ := resolveContentType(sniffed, filename)
	if forcePDF && resolvedMIME != "application/pdf" {
		resolvedMIME = "application/octet-stream"
	}

	data := map[string]any{"filename": filename}
	for k, v := range auditExtra {
		data[k] = v
	}
	if persona.ViewAs != nil {
		data["viewAs"] = persona.ViewAs.Label
	}
	if err := audit.Log(r.Context(), m.d.DB, actual.AccountID, auditAction, auditTarget, data); err != nil {
		return err
	}

	h := w.Header()
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")

	download := r.URL.Query().Get("download") == "1" || !isInlineSafe(resolvedMIME)
	if download {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", formatContentDisposition("attachment", filename))
	} else {
		h.Set("Content-Type", resolvedMIME)
		h.Set("Content-Disposition", formatContentDisposition("inline", filename))
	}
	http.ServeContent(w, r, filename, info.ModTime, rc)
	return nil
}

func (m *Module) studentDocContent(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	caller := callerFrom(ctx)
	actual, persona := caller.Actual, caller.Persona
	if !canViewSource(persona, "student_doc") {
		return httpx.ErrForbidden
	}

	var studentID, req, label, objectKey, filename string
	var contactID, dealID *int64
	var groupID *string
	err := m.d.DB.QueryRow(ctx, `
		select d.student_id::text, d.requirement, d.label, d.object_key, d.filename,
			s.bitrix_contact_id, s.bitrix_deal_id, s.group_id
		from app.student_documents d
		join app.students s on s.account_id = d.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where d.id = $1 and d.status = 'uploaded' and d.deleted_at is null`, id).
		Scan(&studentID, &req, &label, &objectKey, &filename, &contactID, &dealID, &groupID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	ok, err := personaCanReadStudentDoc(ctx, m.d.DB, persona, req, contactID, dealID, groupID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	return m.streamSniffed(w, r, objectKey, filename, "fs.student_document.open", "student_doc:"+id, actual, persona, map[string]any{
		"studentId": studentID, "label": label, "requirement": req,
	}, false)
}

func (m *Module) contractContent(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if _, err := uuid.Parse(id); err != nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	caller := callerFrom(ctx)
	actual, persona := caller.Actual, caller.Persona
	if !canViewSource(persona, "contract") {
		return httpx.ErrForbidden
	}

	var studentID, objectKey, studentName string
	var dealID *int64
	var trainingClassID *string
	err := m.d.DB.QueryRow(ctx, `
		select c.student_id::text, c.bitrix_deal_id, c.training_class_id::text, c.signed_pdf_key,
			btrim(coalesce(s.last_name, '') || ' ' || coalesce(s.first_name, ''))
		from app.student_contracts c
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where c.id = $1 and c.signed_pdf_key is not null and c.voided_at is null
			and (s.birth_date is null or (s.birth_date + interval '18 years') <= c.signed_at or exists (select 1 from app.guardian_contract_signatures g where g.contract_id = c.id))`, id).
		Scan(&studentID, &dealID, &trainingClassID, &objectKey, &studentName)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	ok, err := personaCanReadContract(ctx, m.d.DB, persona, dealID, trainingClassID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	filename := "contract.pdf"
	if studentName != "" {
		filename = studentName + " - Contract.pdf"
	}
	return m.streamSniffed(w, r, objectKey, filename, "fs.contract.open", "contract:"+id, actual, persona, map[string]any{
		"studentId": studentID, "dealId": dealID,
	}, true)
}

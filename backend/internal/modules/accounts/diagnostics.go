package accounts

import (
	"net/http"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

func (m *Module) postDiagnostics(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Operation string `json:"operation"`
		Platform  string `json:"platform"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	// Strict on purpose: the signal is two fixed words and nothing else.
	if err := httpx.DecodeStrict(r, &in); err != nil {
		return err
	}
	if !telemetry.ValidClientFailure(in.Operation, in.Platform) {
		return httpx.BadRequest("invalid diagnostics operation or platform")
	}
	ctx := r.Context()
	p := auth.MustFrom(ctx)
	allowed, err := m.permitsDiagnostics(ctx, p)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.ErrForbidden
	}
	var granted bool
	err = m.d.DB.QueryRow(ctx, `
		select coalesce((
			select granted and version = '1' from app.consents
			where account_id = $1 and kind = $2
			order by created_at desc limit 1
		), false)`, p.AccountID, diagnosticsConsent).Scan(&granted)
	if err != nil {
		return err
	}
	if !granted {
		return httpx.ErrForbidden
	}
	if m.countClientFailure != nil {
		m.countClientFailure(in.Operation, in.Platform)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

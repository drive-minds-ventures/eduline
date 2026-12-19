package crm

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type check struct {
	ID     string `json:"id"`
	OK     *bool  `json:"ok"` // nil = not checked / not needed
	Detail string `json:"detail"`
}

func tri(b bool) *bool { return &b }

// GET /admin/v1/crm/admin/health: is everything the dashboard needs set up and answering?
func (m *Module) health(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	checks := []check{}
	add := func(id string, ok *bool, detail string) { checks = append(checks, check{id, ok, detail}) }
	cfg := m.d.Config

	if m.d.Config.BitrixDemo {
		add("webhook", nil, "Demo portal (BITRIX_DEMO=1): made-up students, nothing reaches Bitrix24")
	} else if m.d.Bitrix.Configured() {
		add("webhook", tri(true), "Set")
	} else {
		add("webhook", tri(false), "BITRIX_WEBHOOK_URL is not set")
	}
	if m.d.BitrixOAuth != nil {
		add("oauth", tri(true), "People sign in with their Bitrix24 accounts")
	} else {
		add("oauth", tri(false), "Set BITRIX_PORTAL_URL, BITRIX_CLIENT_ID, BITRIX_CLIENT_SECRET and CRM_TOKEN_KEY")
	}
	if cfg.BitrixAppToken != "" {
		add("events", tri(true), "Set")
	} else {
		add("events", nil, "BITRIX_APP_TOKEN is not set: Bitrix24 changes show up only after the cache expires")
	}
	if m.d.Bitrix.WriteEnabled() {
		add("writes", tri(true), "Changes are sent to Bitrix24")
	} else {
		add("writes", tri(false), "BITRIX_WRITE_ENABLED is off: changes are refused")
	}
	var n int
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.staff_members`).Scan(&n); err != nil {
		add("db", tri(false), "Database: "+err.Error())
	} else {
		add("db", tri(true), "Database reachable")
	}
	if m.d.Bitrix.Configured() {
		t0 := time.Now()
		var serverTime string
		if err := m.d.Bitrix.Call(ctx, "server.time", map[string]any{}, &serverTime); err != nil {
			add("bitrix", tri(false), err.Error())
		} else {
			add("bitrix", tri(true), fmt.Sprintf("Bitrix24 answered in %d ms (server time %s)", time.Since(t0).Milliseconds(), serverTime))
		}
	} else {
		add("bitrix", nil, "Not checked: no webhook")
	}
	p := m.portalNow(ctx, false)
	detail := fmt.Sprintf("%s · %d pipelines", map[bool]string{true: "Live", false: "Snapshot only"}[p.Live], len(p.Pipelines))
	if len(p.Warnings) > 0 {
		detail += " · " + strings.Join(p.Warnings, " · ")
	}
	add("portal", tri(p.Live), detail)
	var event string
	var at time.Time
	if err := m.d.DB.QueryRow(ctx, `select event, at from app.crm_record_changes order by at desc limit 1`).Scan(&event, &at); err == nil {
		add("last_event", tri(true), fmt.Sprintf("%s at %s UTC", event, at.UTC().Format("2006-01-02 15:04:05")))
	} else {
		add("last_event", nil, "No events received yet")
	}
	ok, detail, err := m.mirrorHealth(ctx)
	if err != nil {
		return err
	}
	add("mirror", ok, detail)
	if ok, detail, err = m.unsentHealth(ctx); err != nil {
		return err
	}
	add("unsent", ok, detail)
	return httpx.OK(w, map[string]any{"checks": checks})
}

// MirrorTypes are the records copied to our database: deals, every smart process the dashboard shows, smart invoices
// (the accountants' list), and contacts last, because those come in with the others.
var MirrorTypes = []int{2, spSurgalt, spD4, spD2MN, spD2KR, spSeasons, spClasses, spAlumni, spRefund, spInvoice, 3}

// mirrorHealth: how current our own copy of the CRM is (internal/crmsync).
func (m *Module) mirrorHealth(ctx context.Context) (ok *bool, detail string, err error) {
	if !m.d.Config.CRMMirror {
		return nil, "CRM_MIRROR is off: no copy of Bitrix24 in our database", nil
	}
	var records, waiting, imported, differences int
	var checked *time.Time
	var failed *string
	err = m.d.DB.QueryRow(ctx, `select
		(select count(*) from app.crm_records where deleted_at is null),
		(select count(*) from app.crm_record_changes where pending),
		count(full_at), min(checked_at), coalesce(sum(differences), 0), string_agg(error, ' · ')
		from app.crm_sync_state`).Scan(&records, &waiting, &imported, &checked, &differences, &failed)
	if err != nil {
		return nil, "", err
	}
	detail = fmt.Sprintf("%d records", records)
	if imported < len(MirrorTypes) {
		detail += " so far, the first import is running"
	} else {
		detail += fmt.Sprintf(", checked %s UTC, %d waiting, %d differences at the last nightly comparison",
			checked.UTC().Format("2006-01-02 15:04:05"), waiting, differences)
		ok = tri(time.Since(*checked) < 2*time.Hour)
	}
	if failed != nil {
		return tri(false), detail + " · " + *failed, nil
	}
	return ok, detail, nil
}

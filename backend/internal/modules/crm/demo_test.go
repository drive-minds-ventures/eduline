package crm_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The dashboard's reads work on the made-up demo portal (BITRIX_DEMO=1), with nothing reaching Bitrix24.
func TestDemoPortal(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo())}
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")

	me := decode[struct {
		Config struct {
			Demo bool `json:"demo"`
		} `json:"config"`
	}](t, e.do(t, "GET", "/admin/v1/crm/me", admin, nil), 200)
	if !me.Config.Demo {
		t.Fatal("me: demo is off")
	}
	l := decode[listOut](t, e.do(t, "GET", "/admin/v1/crm/records?team=d2mn", admin, nil), 200)
	if len(l.Rows) == 0 || l.Rows[0].Contact == nil {
		t.Fatalf("demo records: %+v", l)
	}
	r := decode[recordOut](t, e.do(t, "GET", "/admin/v1/crm/record/2/"+strconv.FormatInt(l.Rows[0].ID, 10), admin, nil), 200)
	if r.ID != l.Rows[0].ID || r.Contact == nil {
		t.Fatalf("demo record: %+v", r)
	}
	if h := e.do(t, "GET", "/admin/v1/crm/admin/health", admin, nil); h.Code != 200 || !strings.Contains(h.Body.String(), "Demo portal") {
		t.Fatalf("health: %d %s", h.Code, h.Body.String())
	}
}

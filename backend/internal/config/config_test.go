package config_test

import (
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
)

// With the CRM copy on, changes are saved in our database first unless CRM_SAVE_FIRST says otherwise.
func TestSaveFirstDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_JWT_SECRET", "0123456789abcdef0123456789abcdef")
	for _, c := range []struct{ mirror, mode, want string }{
		{"1", "", "all"}, {"1", "off", ""}, {"1", "test", "test"}, {"", "", ""}, {"", "off", ""},
	} {
		t.Setenv("CRM_MIRROR", c.mirror)
		t.Setenv("CRM_SAVE_FIRST", c.mode)
		got, err := config.Load()
		if err != nil {
			t.Fatalf("CRM_MIRROR=%q CRM_SAVE_FIRST=%q: %v", c.mirror, c.mode, err)
		}
		if got.CRMSaveFirst != c.want {
			t.Errorf("CRM_MIRROR=%q CRM_SAVE_FIRST=%q: %q, want %q", c.mirror, c.mode, got.CRMSaveFirst, c.want)
		}
	}
}

// On the demo portal our app makes test students' contracts, school items and e-mails by default; on a real portal
// that stays off until someone turns it on (Bitrix24's robots would do it too).
func TestDemoTakesOverRobots(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_JWT_SECRET", "0123456789abcdef0123456789abcdef")
	for _, c := range []struct{ demo, mode, want string }{
		{"1", "", "test"}, {"1", "all", "all"}, {"0", "", ""}, {"0", "all", "all"},
	} {
		t.Setenv("BITRIX_DEMO", c.demo)
		for _, k := range []string{"CRM_WON_ITEMS", "CRM_CONTRACTS", "CRM_EMAILS"} {
			t.Setenv(k, c.mode)
		}
		got, err := config.Load()
		if err != nil {
			t.Fatalf("BITRIX_DEMO=%q mode %q: %v", c.demo, c.mode, err)
		}
		if got.CRMWonItems != c.want || got.CRMContracts != c.want || got.CRMEmails != c.want {
			t.Errorf("BITRIX_DEMO=%q mode %q: %q %q %q, want %q", c.demo, c.mode, got.CRMWonItems, got.CRMContracts, got.CRMEmails, c.want)
		}
	}
}

// Local development runs on the demo portal unless BITRIX_DEMO=0; no other environment does by default.
func TestDemoDefault(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_JWT_SECRET", "0123456789abcdef0123456789abcdef")
	for _, c := range []struct {
		env, demo string
		want      bool
	}{
		{"", "", true}, {"dev", "", true}, {"dev", "0", false}, {"staging", "", false}, {"staging", "1", true}, {"prod", "", false},
	} {
		t.Setenv("APP_ENV", c.env)
		t.Setenv("BITRIX_DEMO", c.demo)
		got, err := config.Load()
		if err != nil {
			t.Fatalf("APP_ENV=%q BITRIX_DEMO=%q: %v", c.env, c.demo, err)
		}
		if got.BitrixDemo != c.want {
			t.Errorf("APP_ENV=%q BITRIX_DEMO=%q: demo %v, want %v", c.env, c.demo, got.BitrixDemo, c.want)
		}
	}
}

// Register and passport numbers are only saved sealed. The local demo has a key of its own so contracts can be tried
// there; nowhere else is one made up.
func TestLocalDemoHasASealKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("AUTH_JWT_SECRET", "0123456789abcdef0123456789abcdef")
	for _, c := range []struct {
		env, demo, key string
		empty          bool
	}{{"dev", "1", "", false}, {"dev", "1", "mine", false}, {"dev", "0", "", true}, {"staging", "1", "", true}, {"prod", "", "", true}} {
		t.Setenv("APP_ENV", c.env)
		t.Setenv("BITRIX_DEMO", c.demo)
		t.Setenv("CRM_TOKEN_KEY", c.key)
		got, err := config.Load()
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if (got.CRMTokenKey == "") != c.empty || c.key != "" && got.CRMTokenKey != c.key {
			t.Errorf("%+v: %q", c, got.CRMTokenKey)
		}
	}
}

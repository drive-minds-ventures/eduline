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

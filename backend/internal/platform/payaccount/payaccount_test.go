package payaccount_test

import (
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/payaccount"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Each programme's account is the one its contract tells the student to pay to.
func TestAccountsMatchTheContracts(t *testing.T) {
	e := testutil.Open(t)
	for category, c := range map[int]struct{ template, currency string }{
		3: {"63", "MNT"}, 5: {"55", "MNT"}, 7: {"61", "MNT"}, 9: {"53", "KRW"},
	} {
		acc, err := payaccount.For(t.Context(), e.Pool, category)
		if err != nil || acc == nil {
			t.Fatalf("pipeline %d: no account (%v)", category, err)
		}
		paras, ok, err := contractdoc.Template(c.template)
		if err != nil || !ok {
			t.Fatalf("template %s: %v", c.template, err)
		}
		text := ""
		for _, p := range paras {
			text += p.Text + "\n"
		}
		for _, want := range []string{acc.Bank, acc.Number, acc.Holder} {
			if !strings.Contains(text, want) {
				t.Errorf("pipeline %d: contract %s doesn't print %q", category, c.template, want)
			}
		}
		if acc.Currency != c.currency {
			t.Errorf("pipeline %d: currency %s, want %s", category, acc.Currency, c.currency)
		}
	}
	if acc, err := payaccount.For(t.Context(), e.Pool, 1); err != nil || acc != nil {
		t.Fatalf("a pipeline without a contract: want no account, got %+v (%v)", acc, err)
	}
}

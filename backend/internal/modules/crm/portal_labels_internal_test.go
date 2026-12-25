package crm

import (
	"strings"
	"testing"
)

// Every name in plainLabels is the one the portal export has, so none of them has quietly stopped working; a field
// renamed in Bitrix24 keeps its new name.
func TestPlainLabels(t *testing.T) {
	for key, name := range plainLabels {
		et, code, _ := strings.Cut(key, "/")
		p := Snapshot()
		f := p.Fields[et][code]
		if f == nil || f.Label != name[1] {
			t.Errorf("%s: %+v, want the label %q", key, f, name[1])
			continue
		}
		f.Label = "Renamed"
		p.plainNames()
		if f.Label != "Renamed" {
			t.Errorf("%s: a field renamed in Bitrix24 became %q", key, f.Label)
		}
	}
}

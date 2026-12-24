package schools

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/migrations"
)

// Every page the app was seeded with survives being read into sections and written back: nothing the app reads is
// lost or changed by a save, and the numbers worked out from the rows are the ones the pages already had.
func TestPageSectionsKeepTheAppsData(t *testing.T) {
	raw, err := migrations.FS.ReadFile("00025_seed_schools.sql")
	if err != nil {
		t.Fatal(err)
	}
	type seedPage struct {
		ID              string
		Summary, Detail map[string]json.RawMessage
	}
	var pages []seedPage
	for _, m := range regexp.MustCompile(`(?s)\$seed\$(.*?)\$seed\$`).FindAllSubmatch(raw, -1) {
		var ps []seedPage
		if json.Unmarshal(m[1], &ps) == nil && len(ps) > 0 && ps[0].Detail != nil {
			pages = append(pages, ps...)
		}
	}
	if len(pages) != 79 {
		t.Fatalf("%d seeded pages", len(pages))
	}
	decode := func(m map[string]json.RawMessage) map[string]any {
		b, _ := json.Marshal(m)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return out
	}
	for _, p := range pages {
		summary, detail := decode(p.Summary), decode(p.Detail)
		c, err := storedPage{p.Summary, p.Detail}.content()
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		k := &checker{}
		c.check(k)
		if k.err != nil {
			t.Errorf("%s would not save: %v", p.ID, k.err)
		}
		if err := (storedPage{p.Summary, p.Detail}).put(c); err != nil {
			t.Fatal(err)
		}
		gotSummary, gotDetail := decode(p.Summary), decode(p.Detail)
		delete(detail["overview"].(map[string]any), labelRounds) // rewritten as the number of rounds
		delete(gotDetail["overview"].(map[string]any), labelRounds)
		for name, pair := range map[string][2]map[string]any{"summary": {summary, gotSummary}, "detail": {detail, gotDetail}} {
			for key, want := range pair[0] {
				if got := pair[1][key]; !reflect.DeepEqual(got, want) {
					a, _ := json.Marshal(want)
					b, _ := json.Marshal(got)
					n := 0
					for n < min(len(a), len(b)) && a[n] == b[n] {
						n++
					}
					t.Errorf("%s: %s.%s changed at %q → %q", p.ID, name, key, cutAt(a, n), cutAt(b, n))
				}
			}
			if len(pair[0]) != len(pair[1]) {
				t.Errorf("%s: %s has other keys", p.ID, name)
			}
		}
	}
}

func cutAt(b []byte, n int) string {
	return strings.ToValidUTF8(string(b[max(0, n-40):min(len(b), n+60)]), "")
}

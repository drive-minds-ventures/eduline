package crm

import (
	"slices"
	"testing"
)

// A corrected phone or e-mail takes the place the contract prints, keeps its Bitrix24 ID, and the old one moves behind.
func TestPutWays(t *testing.T) {
	way := func(id, v string) any { return map[string]any{"ID": id, "VALUE": v, "VALUE_TYPE": "MOBILE"} }
	for _, c := range []struct {
		name   string
		old    []any
		values []string
		want   []string
	}{
		{"empty", nil, []string{"99112233", "88112233"}, []string{"99112233", "88112233"}},
		{"same, written otherwise", []any{way("1", "+97699112233")}, []string{"99112233", ""}, nil},
		{"corrected, second kept", []any{way("1", "11111111"), way("2", "22222222")}, []string{"99112233", ""}, []string{"99112233", "22222222", "11111111"}},
		{"a lone old number isn't printed as the second", []any{way("1", "11111111")}, []string{"99112233", ""}, []string{"99112233"}},
		{"swapped", []any{way("1", "11111111"), way("2", "22222222")}, []string{"22222222", "11111111"}, []string{"22222222", "11111111"}},
		{"open-channel ids stay", []any{way("1", "imol|x"), way("2", "11111111")}, []string{"99112233"}, []string{"imol|x", "99112233", "11111111"}},
	} {
		fields := map[string]any{}
		putWays(fields, item{"PHONE": c.old}, "PHONE", "MOBILE", samePhone, c.values...)
		got := allValues(fields["PHONE"])
		if !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	old := []any{way("7", "11111111")}
	fields := map[string]any{}
	putWays(fields, item{"PHONE": old}, "PHONE", "MOBILE", samePhone, "99112233")
	if e := fields["PHONE"].([]any)[0].(map[string]any); e["ID"] != "7" || old[0].(map[string]any)["VALUE"] != "11111111" {
		t.Fatalf("the entry lost its id, or the record was changed: %v %v", e, old)
	}
}

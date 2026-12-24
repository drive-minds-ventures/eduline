package crm

import (
	"encoding/json"
	"testing"
)

// The same cases as apps/admin/test/isEmpty.test.ts: what the card calls missing, the server does too.
func TestIsEmptyReadsZeroAsNoneForLists(t *testing.T) {
	for _, c := range []struct {
		v    any
		typ  string
		want bool
	}{
		{json.Number("0"), "iblock_element", true},
		{"0", "employee", true},
		{[]any{float64(0)}, "crm", true},
		{json.Number("155"), "iblock_element", false},
		{json.Number("0"), "integer", false},
		{"0", "double", false},
		{"N", "boolean", true},
		{"N", "enumeration", false},
	} {
		if got := isEmpty(c.v, c.typ); got != c.want {
			t.Errorf("isEmpty(%v, %s) = %v, want %v", c.v, c.typ, got, c.want)
		}
	}
}

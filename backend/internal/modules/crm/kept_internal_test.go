package crm

import (
	"strconv"
	"testing"
)

// The list of file fields that go to Bitrix24 names real file fields, and the ones scans are put in aren't on it.
func TestFilesToBitrixList(t *testing.T) {
	p := Snapshot()
	n := 0
	for et, codes := range rules.FilesToBitrix {
		for _, code := range codes {
			n++
			if d := p.Fields[et][code]; d == nil || d.Type != "file" {
				t.Errorf("%s %s is not a file field in the portal", et, code)
			}
			if et, _ := strconv.Atoi(et); FileStaysHere(et, code) {
				t.Errorf("%d %s should go to Bitrix24", et, code)
			}
		}
	}
	if n == 0 {
		t.Fatal("the list is empty: no invoice or ticket would reach Bitrix24")
	}
	for _, x := range []struct {
		et   int
		code string
	}{
		{1042, "UF_CRM_9_1787547073"}, {1042, "UF_CRM_9_1790879270969"}, {1042, "UF_CRM_9_1787556064"}, {1042, "UF_CRM_9_1787908711202"}, {1042, "UF_CRM_9_COLL_PROOF"},
		{1046, "UF_CRM_11_1785670696"}, {1046, "UF_CRM_11_1787555566"}, {1050, "UF_CRM_13_1785669262"},
		{1042, "UF_CRM_9_ADDED_LATER"}, {2, "UF_CRM_ANY"},
	} {
		if !FileStaysHere(x.et, x.code) {
			t.Errorf("%d %s would go to Bitrix24", x.et, x.code)
		}
	}
}

package crm

import (
	"regexp"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

// Our own document templates parse, and each placeholder is one itemDocValues fills: the item's fields, its
// contact's, the date, the id or the responsible person.
func TestRobotDocumentTemplates(t *testing.T) {
	known := regexp.MustCompile(`^(UfCrm\d+|Contact(UfCrm\d+|Name|LastName|Phone|PhoneAnother|Email|Address|lmol)|CreatedTime|DateCreate(~Y)?|Id|Title|AssignedName)$`)
	for _, id := range []string{"21", "35"} {
		paras, ok, err := embeddedTemplate(id)
		if err != nil || !ok || len(paras) == 0 {
			t.Fatalf("template %s: ours %v, %d paragraphs, %v", id, ok, len(paras), err)
		}
		if len(contractdoc.Placeholders(paras)) < 5 {
			t.Errorf("template %s: only %v", id, contractdoc.Placeholders(paras))
		}
		for _, p := range contractdoc.Placeholders(paras) {
			if !known.MatchString(p) {
				t.Errorf("template %s: {%s} is filled by nothing", id, p)
			}
		}
	}
	if _, ok, _ := embeddedTemplate("33"); ok {
		t.Error("33 has no file here: it is read from Bitrix24 once")
	}
}

package crm

import (
	"bytes"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/sfnt"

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
	// The contracts' own templates: contractValues fills these, the parent's company and the fee's total too. {Id} is
	// the contract's code and must be on every one; so is the chosen schools' text where the contract names schools.
	contract := regexp.MustCompile(`^((Contact|Company)?UfCrm\d+(Name)?|(Contact|Company)(Name|LastName|Phone|PhoneAnother|Email|Address|lmol)|DateCreate(~Y)?|Id|Title|AssignedName|TotalRaw|OpportunityAccount)$`)
	font, err := sfnt.Parse(contractdoc.FontRegular)
	if err != nil {
		t.Fatal(err)
	}
	var buf sfnt.Buffer
	for cat, id := range contractTemplate {
		paras, ok, err := embeddedTemplate(id)
		if err != nil || !ok {
			t.Fatalf("contract template %s: ours %v, %v", id, ok, err)
		}
		// Every character has a glyph: a missing one prints as an empty box (the Seoul contract's bank is in Korean).
		for _, p := range paras {
			for _, r := range p.Text {
				if g, err := font.GlyphIndex(&buf, r); r > ' ' && (err != nil || g == 0) {
					t.Errorf("contract template %s: no glyph for %q in %q", id, r, p.Text)
				}
			}
		}
		have := contractdoc.Placeholders(paras)
		for _, p := range have {
			if !contract.MatchString(p) {
				t.Errorf("contract template %s: {%s} is filled by nothing", id, p)
			}
		}
		want := []string{"Id", "ContactName"}
		if cat == 7 || cat == 9 {
			want = append(want, "UfCrm"+strings.TrimPrefix(fContractText, "UF_CRM_"))
		}
		for _, p := range want {
			if !slices.Contains(have, p) {
				t.Errorf("contract template %s: no {%s}", id, p)
			}
		}
	}
	// The repository is public: no pictures in the contracts' files (the originals hold the stamp and a signature).
	files, err := documentFiles.ReadDir("data/documents")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if id, _, _ := strings.Cut(f.Name(), "-"); !slices.Contains(slices.Collect(maps.Values(contractTemplate)), id) {
			continue
		}
		raw, err := documentFiles.ReadFile("data/documents/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("word/media/")) {
			t.Errorf("%s has pictures in it: take them out before committing", f.Name())
		}
	}
	if _, ok, _ := embeddedTemplate("33"); ok {
		t.Error("33 has no file here: it is read from Bitrix24 once")
	}
}

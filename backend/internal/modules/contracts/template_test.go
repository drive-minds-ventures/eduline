package contracts_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// A test student reads the company's own contract for their programme, filled in: no placeholder, no blank, no draft.
func TestRenderIsTheCompanysContract(t *testing.T) {
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	training := &contracts.TrainingTerms{LevelCode: "2A", ClassName: "2A-Орой", ScheduleDays: "Мя/Пү", ScheduleTime: "18:30–20:30", TeacherName: "Ким багш", StartsOn: &at}
	for name, c := range map[string]struct {
		party    contracts.Party
		template string
		want     []string
	}{
		"academy":       {contracts.Party{Group: "academy"}, "63", []string{"Сургалтын гэрээ", "330,000"}},
		"class":         {contracts.Party{Group: "higher", Training: training}, "63", []string{"2A-Орой", "Мя/Пү · 18:30–20:30", "Ким багш", "2026.12.23"}},
		"language":      {contracts.Party{Group: "language"}, "55", []string{"хэлний бэлтгэлийн элсэлтийн"}},
		"university mn": {contracts.Party{Group: "higher", ApplyFrom: "mn"}, "61", []string{"D-2 визээр"}},
		"university kr": {contracts.Party{Group: "higher", ApplyFrom: "kr"}, "53", []string{"Сөүл хот"}},
	} {
		c.party.FirstName, c.party.LastName = "Болд", "Бат"
		doc, err := contracts.Render(c.party, at)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		all := doc.Title
		for _, s := range doc.Sections {
			all += "\n" + s.Heading + "\n" + strings.Join(s.Paragraphs, "\n")
			if s.Heading == "" {
				t.Errorf("%s: a section with no heading: %q", name, s.Paragraphs)
			}
		}
		if doc.Title == "" || len(doc.Sections) < 5 {
			t.Errorf("%s: title %q, %d sections", name, doc.Title, len(doc.Sections))
		}
		if m := regexp.MustCompile(`\{[^}]*\}|\[_+\]|ноорог|Төсөл`).FindString(all); m != "" {
			t.Errorf("%s: %q left in the contract", name, m)
		}
		for _, w := range append(c.want, "Болд", "Бат") {
			if !strings.Contains(all, w) {
				t.Errorf("%s: no %q in\n%s", name, w, all)
			}
		}
		paras, ok, err := contractdoc.Template(c.template)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		values := contractdoc.Sample(c.template, at, nil)
		for _, p := range contractdoc.Placeholders(paras) {
			if values[p] == "" {
				t.Errorf("template %s: {%s} has no sample value, so a test contract has a blank there", c.template, p)
			}
		}
	}
}

// In production without Bitrix24 a real student gets no contract, rather than one with made-up values.
func TestNoMadeUpContractInProduction(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) { c.Env = "prod" })
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'language', bitrix_deal_id = null where account_id = $1`, student)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", e.Token(t, student), nil)); s.Status != "not_ready" || s.Contract != nil {
		t.Fatalf("want no contract, got %+v", s)
	}
}

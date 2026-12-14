package crm

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The document list a student sees on a university's page in the student app. The app's university pages come from
// its own University Finder data, not app.schools, so the page asks by the university's name and the programme
// level, and the list is read from the requirement tables each time, so it shows what staff last saved. Only the
// documents themselves go out: their titles, their parts and whether they apply only in some cases. Notes, the
// how-and-where lines and anything about a student's progress stay with staff. A school doesn't have to be
// published: publishing is about the /v1/schools list, and these pages exist either way.

type schoolDocItem struct {
	Title       string   `json:"title"`
	Conditional bool     `json:"conditional"`
	Parts       []string `json:"parts"`
}

type schoolDocSection struct {
	Key       string          `json:"key"`
	Label     string          `json:"label"`
	Documents []schoolDocItem `json:"documents"`
}

// parenthetical drops "(SKKU)", "(Seoul)", "(Global Campus)" and the like from the app's names.
var parenthetical = regexp.MustCompile(`\s*\([^)]*\)`)

// matchStudentSchool finds the school an app page's name means: the name as it is, then without its brackets.
func (m *Module) matchStudentSchool(ctx context.Context, name string) (*reqSchoolRef, error) {
	tries := []string{name}
	if bare := strings.TrimSpace(parenthetical.ReplaceAllString(name, "")); bare != name && bare != "" {
		tries = append(tries, bare)
	}
	for _, n := range tries {
		s, _, err := m.matchSchool(ctx, n)
		if err != nil || s != nil {
			return s, err
		}
	}
	return nil, nil
}

// GET /v1/school-documents?name=&degree=ba|ma
func (m *Module) studentSchoolDocuments(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	name := strings.TrimSpace(cut(q.Get("name"), 200))
	degree := q.Get("degree")
	if name == "" || !slices.Contains(reqDegrees, degree) {
		return httpx.BadRequest("name and degree (ba or ma) are required")
	}
	ctx := r.Context()
	s, err := m.matchStudentSchool(ctx, name)
	if err != nil {
		return err
	}
	noList := httpx.NewError(http.StatusNotFound, "no_list", "No document list for this university and programme yet.")
	if s == nil {
		return noList
	}
	docs, ok, err := m.requirementDocs(ctx, s.ID, degree)
	if err != nil {
		return err
	}
	if !ok {
		return noList
	}
	sections := []schoolDocSection{}
	for _, d := range docs {
		if d.Kind != "document" {
			continue
		}
		if len(sections) == 0 || sections[len(sections)-1].Key != d.Section {
			sections = append(sections, schoolDocSection{Key: d.Section, Label: reqSectionLabels[d.Section], Documents: []schoolDocItem{}})
		}
		doc := schoolDocItem{Title: d.Title, Conditional: d.Conditional, Parts: []string{}}
		for _, p := range d.Parts {
			doc.Parts = append(doc.Parts, p.Title)
		}
		last := &sections[len(sections)-1]
		last.Documents = append(last.Documents, doc)
	}
	if len(sections) == 0 {
		return noList
	}
	return httpx.OK(w, map[string]any{"school": s, "degree": degree, "sections": sections})
}

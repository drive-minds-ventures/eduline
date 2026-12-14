package crm

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The document list a student sees on a university's page in the student app. The page (app.school_pages) belongs
// to a university (app.schools), and the list is read from the requirement tables each time, so it shows what staff
// last saved. Only the documents themselves go out: their titles, their parts and whether they apply only in some
// cases. Notes, the how-and-where lines and anything about a student's progress stay with staff.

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

// GET /v1/school-documents?page=<page id>[&degree=ba|ma], or ?name=<university name>&degree=ba|ma. A page's
// degree follows its level (graduate pages read the master's list, the others the bachelor's list, where the
// colleges are) unless degree is given.
func (m *Module) studentSchoolDocuments(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	page := strings.TrimSpace(cut(q.Get("page"), 200))
	name := strings.TrimSpace(cut(q.Get("name"), 200))
	degree := q.Get("degree")
	if (page == "" && name == "") || (degree != "" || page == "") && !slices.Contains(reqDegrees, degree) {
		return httpx.BadRequest("page, or name and degree (ba or ma), are required")
	}
	ctx := r.Context()
	var s *reqSchoolRef
	if page != "" {
		var ref reqSchoolRef
		var level string
		err := m.d.DB.QueryRow(ctx, `select s.id::text, s.slug, s.name, s.name_ko, p.level
			from app.school_pages p join app.schools s on s.id = p.school_id where p.id = $1 and s.published`, page).
			Scan(&ref.ID, &ref.Slug, &ref.Name, &ref.NameKo, &level)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		s = &ref
		if degree == "" {
			degree = "ba"
			if level == "grad" {
				degree = "ma"
			}
		}
	} else {
		var err error
		if s, err = m.matchStudentSchool(ctx, name); err != nil {
			return err
		}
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

package schools

// Editing what the student app shows on a university page (app.school_pages). The dashboard reads and saves a page in
// sections; a save writes the app's own shapes (University and UniversityDetail in apps/student/src/data/types.ts)
// and works out the numbers the app's list shows (tuition range, cheapest dorm, counts, search text) from the rows,
// so the list and the page can't disagree.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// pageContent is a page's sections (SchoolPageContent in openapi.yaml). In a save, only the sections sent change.
type pageContent struct {
	Basics       *pageBasics        `json:"basics,omitempty"`
	Language     *pageLanguage      `json:"language,omitempty"`
	Rounds       *[]pageRound       `json:"rounds,omitempty"`
	Overview     *map[string]string `json:"overview,omitempty"`
	Tuition      *[]pageTuition     `json:"tuition,omitempty"`
	Scholarships *[]pageScholarship `json:"scholarships,omitempty"`
	Dorms        *[]pageDorm        `json:"dorms,omitempty"`
	// Programs: in a save, only the programmes to change (by id) or add (no id). Removing one sets removed: it keeps
	// its place, because students' choices point at programmes by their place in the list.
	Programs *[]pageProgram `json:"programs,omitempty"`
}

type pageBasics struct {
	Name          string `json:"name"`
	KoreanName    string `json:"koreanName"`
	Region        string `json:"region"`
	Campus        string `json:"campus"`
	Intake        string `json:"intake"`
	SemesterStart string `json:"semesterStart"`
	AppFee        *int64 `json:"appFee"`
	// AppFeeText is the fee as the page's overview words it ("150,000 (буцаагдахгүй)").
	AppFeeText       string    `json:"appFeeText"`
	AgencyFee        *int64    `json:"agencyFee"`
	ScholMax         int       `json:"scholMax"`
	FullScholarship  bool      `json:"fullScholarship"`
	WomenOnly        bool      `json:"womenOnly"`
	Interview        string    `json:"interview"`
	English          bool      `json:"english"`
	TopikNotRequired bool      `json:"topikNotRequired"`
	Maps             []pageMap `json:"maps"`
}

type pageMap struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type pageLanguage struct {
	Topik             *int     `json:"topik"`
	Level             *int     `json:"level"`
	Ielts             *float64 `json:"ielts"`
	Grad              *int     `json:"grad"`
	Route             *string  `json:"route"`
	NoScore           bool     `json:"noScore"`
	TopikNote         string   `json:"topikNote,omitempty"`
	LevelNote         string   `json:"levelNote,omitempty"`
	IeltsNote         string   `json:"ieltsNote,omitempty"`
	GradNote          string   `json:"gradNote,omitempty"`
	AtStart           bool     `json:"atStart"`
	IeltsSomePrograms bool     `json:"ieltsSomePrograms"`
}

type pageRound struct {
	N           int     `json:"n"`
	App         string  `json:"app,omitempty"`
	Doc         string  `json:"doc,omitempty"`
	Res         string  `json:"res,omitempty"`
	Start       *string `json:"start"`
	End         *string `json:"end"`
	Closed      bool    `json:"closed"`
	OtherIntake bool    `json:"otherIntake"`
}

type pageTuition struct {
	Group       string `json:"group"`
	AppliesTo   string `json:"appliesTo,omitempty"`
	PerSemester *int64 `json:"perSemester"`
	OneTime     *int64 `json:"oneTime"`
	Basis       string `json:"basis,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

type pageScholarship struct {
	Type      string `json:"type"`
	AppliesTo string `json:"appliesTo,omitempty"`
	Track     string `json:"track,omitempty"`
	Criterion string `json:"criterion,omitempty"`
	Benefit   string `json:"benefit"`
	When      string `json:"when,omitempty"`
	Notes     string `json:"notes,omitempty"`
	Section   string `json:"section"`
	Period    string `json:"period,omitempty"`
}

type pageDorm struct {
	Name   string `json:"name"`
	Room   string `json:"room,omitempty"`
	Fee    *int64 `json:"fee"`
	Period string `json:"period,omitempty"`
	Notes  string `json:"notes,omitempty"`
}

type pageProgram struct {
	ID            string   `json:"id"`
	College       string   `json:"college,omitempty"`
	Name          string   `json:"name"`
	NameMn        string   `json:"nameMn,omitempty"`
	Field         string   `json:"field,omitempty"`
	Track         string   `json:"track,omitempty"`
	Langs         []string `json:"langs"`
	Freshman      string   `json:"freshman,omitempty"`
	Transfer      string   `json:"transfer,omitempty"`
	Degrees       []string `json:"degrees"`
	Selection     string   `json:"selection,omitempty"`
	SelectionKind string   `json:"selectionKind,omitempty"`
	Language      string   `json:"language,omitempty"`
	Tuition       *int64   `json:"tuition"`
	TuitionText   string   `json:"tuitionText,omitempty"`
	Notes         string   `json:"notes,omitempty"`
	Removed       bool     `json:"removed,omitempty"`
}

// The overview labels the basics write (the page's overview repeats them), so the overview section leaves them out.
const (
	labelName, labelKorean, labelCampus  = "University", "Korean name", "Campus / location"
	labelIntake, labelStart, labelAppFee = "Intake", "Semester start", "Application fee (KRW)"
	labelRounds                          = "No. of rounds"
)

var derivedLabels = []string{labelName, labelKorean, labelCampus, labelIntake, labelStart, labelAppFee, labelRounds}

// overviewLabels: the other texts the app's page shows (overviewGroups in the app's features/universities/logic.ts).
var overviewLabels = []string{
	"Degree levels offered", "Tuition payment / registration", "Selection method", "Interview / entrance exam?",
	"Gender restriction", "Nationality requirement", "Academic eligibility – Freshman", "Academic eligibility – Transfer",
	"Academic eligibility – Master's", "Academic eligibility – PhD", "Professor contact / recommendation",
	"TOPIK requirement", "Korean language institute alternative", "English-track requirement",
	"Other accepted language scores / proofs", "Language exceptions & post-admission obligations",
	"Financial requirement", "Key document rules", "Where to apply / submit", "Contact", "Notes / recent changes",
}

// storedPage is a page as the database holds it.
type storedPage struct{ summary, detail map[string]json.RawMessage }

func (p storedPage) content() (pageContent, error) {
	var b pageBasics
	var lang pageLanguage
	var rounds []pageRound
	var tuition []pageTuition
	var schol []pageScholarship
	var dorms []pageDorm
	var programs []pageProgram
	overview := map[string]string{}
	raw, err := json.Marshal(p.summary)
	if err != nil {
		return pageContent{}, err
	}
	for _, x := range []struct {
		raw json.RawMessage
		dst any
	}{
		{raw, &b}, {p.summary["lang"], &lang}, {p.summary["rounds"], &rounds}, {p.detail["overview"], &overview},
		{p.detail["tuition"], &tuition}, {p.detail["scholarships"], &schol}, {p.detail["dorms"], &dorms}, {p.detail["programs"], &programs},
	} {
		if len(x.raw) == 0 {
			continue
		}
		if err := json.Unmarshal(x.raw, x.dst); err != nil {
			return pageContent{}, fmt.Errorf("school page: %w", err)
		}
	}
	b.AppFeeText = overview[labelAppFee]
	b.Maps = nonNilOf(b.Maps)
	for _, l := range derivedLabels {
		delete(overview, l)
	}
	rounds, tuition, schol, dorms, programs = nonNilOf(rounds), nonNilOf(tuition), nonNilOf(schol), nonNilOf(dorms), nonNilOf(programs)
	return pageContent{&b, &lang, &rounds, &overview, &tuition, &schol, &dorms, &programs}, nil
}

func nonNilOf[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// put writes the sections that are set into the page.
func (p storedPage) put(c pageContent) error {
	var overview map[string]string
	if err := json.Unmarshal(p.detail["overview"], &overview); err != nil {
		return err
	}
	var err error
	set := func(m map[string]json.RawMessage, k string, v any) {
		raw, e := json.Marshal(v)
		if e != nil {
			err = e
		}
		m[k] = raw
	}
	label := func(k, v string) {
		if v == "" {
			delete(overview, k)
		} else {
			overview[k] = v
		}
	}
	if b := c.Basics; b != nil {
		for _, x := range []struct{ key, label, v string }{
			{"name", labelName, b.Name}, {"koreanName", labelKorean, b.KoreanName}, {"campus", labelCampus, b.Campus},
			{"intake", labelIntake, b.Intake}, {"semesterStart", labelStart, b.SemesterStart},
		} {
			label(x.label, x.v)
			if x.v == "" {
				delete(p.summary, x.key)
			} else {
				set(p.summary, x.key, x.v)
			}
		}
		label(labelAppFee, b.AppFeeText)
		for k, v := range map[string]any{"region": b.Region, "appFee": b.AppFee, "agencyFee": b.AgencyFee, "scholMax": b.ScholMax,
			"fullScholarship": b.FullScholarship, "womenOnly": b.WomenOnly, "interview": b.Interview, "english": b.English,
			"topikNotRequired": b.TopikNotRequired, "maps": b.Maps} {
			set(p.summary, k, v)
		}
	}
	if c.Language != nil {
		set(p.summary, "lang", c.Language)
	}
	if c.Rounds != nil {
		set(p.summary, "rounds", c.Rounds)
		label(labelRounds, strconv.Itoa(len(*c.Rounds)))
	}
	if c.Overview != nil {
		for _, k := range overviewLabels {
			label(k, (*c.Overview)[k])
		}
	}
	if c.Tuition != nil {
		var lo, hi *int64
		for _, t := range *c.Tuition {
			lo, hi = minMax(lo, hi, t.PerSemester)
		}
		set(p.detail, "tuition", c.Tuition)
		set(p.summary, "tuitionMin", lo)
		set(p.summary, "tuitionMax", hi)
	}
	if c.Scholarships != nil {
		set(p.detail, "scholarships", c.Scholarships)
		set(p.summary, "scholarshipCount", len(*c.Scholarships))
	}
	if c.Dorms != nil {
		var lo *int64
		for _, d := range *c.Dorms {
			lo, _ = minMax(lo, nil, d.Fee)
		}
		set(p.detail, "dorms", c.Dorms)
		set(p.summary, "dormMin", lo)
		set(p.summary, "hasDormFees", lo != nil)
	}
	if c.Programs != nil {
		fields, words, n := []string{}, []string{}, 0
		for _, x := range *c.Programs {
			if x.Removed {
				continue
			}
			n++
			if x.Field != "" && !slices.Contains(fields, x.Field) {
				fields = append(fields, x.Field)
			}
			for _, w := range []string{x.Name, x.NameMn, x.College} {
				if w = strings.ToLower(w); w != "" && !slices.Contains(words, w) {
					words = append(words, w)
				}
			}
		}
		set(p.detail, "programs", c.Programs)
		set(p.summary, "programCount", n)
		set(p.summary, "fields", fields)
		set(p.summary, "search", strings.Join(words, " | "))
	}
	set(p.detail, "overview", overview)
	return err
}

// minMax widens the range with v; an empty or zero amount says nothing about it.
func minMax(lo, hi, v *int64) (*int64, *int64) {
	if v == nil || *v == 0 {
		return lo, hi
	}
	if lo == nil || *v < *lo {
		lo = v
	}
	if hi == nil || *v > *hi {
		hi = v
	}
	return lo, hi
}

var isoDate = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)

// checker trims and checks what staff typed; the first problem is kept.
type checker struct{ err error }

func (c *checker) fail(format string, args ...any) {
	if c.err == nil {
		c.err = httpx.BadRequest(fmt.Sprintf(format, args...))
	}
}

func (c *checker) text(what string, s *string, required bool, limit int) {
	*s = strings.TrimSpace(*s)
	if required && *s == "" {
		c.fail("%s is required", what)
	}
	if len([]rune(*s)) > limit {
		c.fail("%s is longer than %d characters", what, limit)
	}
}

func (c *checker) money(what string, n *int64) {
	if n != nil && (*n < 0 || *n > 1_000_000_000) {
		c.fail("%s must be between 0 and 1,000,000,000 won", what)
	}
}

func (c *checker) oneOf(what, v string, allowed ...string) {
	if !slices.Contains(allowed, v) {
		c.fail("%s must be one of: %s", what, strings.Join(allowed, ", "))
	}
}

func (c *checker) level(what string, n *int, limit int) {
	if n != nil && (*n < 0 || *n > limit) {
		c.fail("%s must be between 0 and %d", what, limit)
	}
}

func (c *checker) count(what string, n, limit int) {
	if n > limit {
		c.fail("at most %d %s", limit, what)
	}
}

const longText = 3000

func (in *pageContent) check(c *checker) {
	if b := in.Basics; b != nil {
		c.text("name", &b.Name, true, 200)
		for _, s := range []*string{&b.KoreanName, &b.Campus, &b.Intake, &b.SemesterStart, &b.AppFeeText} {
			c.text("text", s, false, 500)
		}
		c.oneOf("region", b.Region, regions...)
		c.oneOf("interview", b.Interview, "yes", "some", "no")
		c.money("application fee", b.AppFee)
		c.money("agency fee", b.AgencyFee)
		c.level("highest scholarship", &b.ScholMax, 100)
		c.count("map links", len(b.Maps), 10)
		b.Maps = nonNilOf(b.Maps)
		for i := range b.Maps {
			c.text("map label", &b.Maps[i].Label, false, 200)
			c.text("map link", &b.Maps[i].URL, true, 1000)
			if !strings.HasPrefix(b.Maps[i].URL, "https://") {
				c.fail("a map link must start with https://")
			}
		}
	}
	if l := in.Language; l != nil {
		c.level("TOPIK", l.Topik, 6)
		c.level("language institute level", l.Level, 10)
		c.level("TOPIK before graduating", l.Grad, 6)
		if l.Ielts != nil && (*l.Ielts < 0 || *l.Ielts > 9) {
			c.fail("IELTS must be between 0 and 9")
		}
		if l.Route != nil {
			c.text("own exam", l.Route, false, longText)
			if *l.Route == "" {
				l.Route = nil
			}
		}
		for _, s := range []*string{&l.TopikNote, &l.LevelNote, &l.IeltsNote, &l.GradNote} {
			c.text("note", s, false, longText)
		}
	}
	if in.Rounds != nil {
		c.count("rounds", len(*in.Rounds), 20)
		for i := range *in.Rounds {
			r := &(*in.Rounds)[i]
			r.N = max(r.N, 1)
			for _, s := range []*string{&r.App, &r.Doc, &r.Res} {
				c.text("round", s, false, 500)
			}
			for _, d := range []**string{&r.Start, &r.End} {
				if *d != nil && **d == "" {
					*d = nil
				}
				if *d != nil && !isoDate.MatchString(**d) {
					c.fail("a round's dates must look like 2027-03-02")
				}
			}
			if r.Start != nil && r.End != nil && *r.Start > *r.End {
				c.fail("round %d ends before it starts", r.N)
			}
		}
	}
	if in.Overview != nil {
		for k, v := range *in.Overview {
			c.oneOf("overview", k, overviewLabels...)
			c.text(k, &v, false, longText)
			(*in.Overview)[k] = v
		}
	}
	if in.Tuition != nil {
		c.count("tuition rows", len(*in.Tuition), 200)
		for i := range *in.Tuition {
			t := &(*in.Tuition)[i]
			c.text("tuition group", &t.Group, true, 500)
			for _, s := range []*string{&t.AppliesTo, &t.Basis, &t.Notes} {
				c.text("tuition text", s, false, longText)
			}
			c.money("tuition", t.PerSemester)
			c.money("one-time fee", t.OneTime)
		}
	}
	if in.Scholarships != nil {
		c.count("scholarships", len(*in.Scholarships), 200)
		for i := range *in.Scholarships {
			s := &(*in.Scholarships)[i]
			c.text("scholarship name", &s.Type, true, 500)
			c.text("scholarship benefit", &s.Benefit, false, longText)
			c.oneOf("scholarship section", s.Section, "new", "enrolled", "both", "other")
			for _, x := range []*string{&s.AppliesTo, &s.Track, &s.Criterion, &s.When, &s.Notes, &s.Period} {
				c.text("scholarship text", x, false, longText)
			}
		}
	}
	if in.Dorms != nil {
		c.count("dorms", len(*in.Dorms), 100)
		for i := range *in.Dorms {
			d := &(*in.Dorms)[i]
			c.text("dorm name", &d.Name, true, 500)
			c.money("dorm fee", d.Fee)
			for _, s := range []*string{&d.Room, &d.Period, &d.Notes} {
				c.text("dorm text", s, false, longText)
			}
		}
	}
	if in.Programs != nil {
		c.count("programmes", len(*in.Programs), 1000)
		for i := range *in.Programs {
			p := &(*in.Programs)[i]
			c.text("programme name", &p.Name, true, 500)
			for _, s := range []*string{&p.College, &p.NameMn, &p.Track, &p.Selection, &p.Language, &p.TuitionText, &p.Notes} {
				c.text("programme text", s, false, longText)
			}
			c.money("programme tuition", p.Tuition)
			p.Langs, p.Degrees = nonNilOf(p.Langs), nonNilOf(p.Degrees)
			for _, l := range p.Langs {
				c.oneOf("programme language", l, "ko", "en", "zh")
			}
			for _, d := range p.Degrees {
				c.oneOf("programme degree", d, "M", "D", "I")
			}
			c.oneOf("freshman", p.Freshman, "", "Y", "N")
			c.oneOf("transfer", p.Transfer, "", "Y", "N")
			c.oneOf("selection kind", p.SelectionKind, "", "int", "port", "maybe")
		}
	}
}

// changes narrows in to what differs from now, and says what those parts were. Programmes compare one by one; the
// programmes to store come back whole.
func (in pageContent) changes(pageID string, now pageContent) (after, before, write pageContent, err error) {
	if in.Basics != nil {
		// The fee is on the page twice, as a number and as text: a new number replaces text that wasn't changed with it.
		if in.Basics.AppFeeText == now.Basics.AppFeeText && !same(in.Basics.AppFee, now.Basics.AppFee) {
			in.Basics.AppFeeText = won(in.Basics.AppFee)
		}
		if !same(in.Basics, now.Basics) {
			after.Basics, before.Basics = in.Basics, now.Basics
		}
	}
	if in.Language != nil && !same(in.Language, now.Language) {
		after.Language, before.Language = in.Language, now.Language
	}
	if in.Rounds != nil && !same(in.Rounds, now.Rounds) {
		after.Rounds, before.Rounds = in.Rounds, now.Rounds
	}
	if in.Overview != nil {
		maps := map[string]string{}
		for k, v := range *in.Overview {
			if v != "" {
				maps[k] = v
			}
		}
		if !same(maps, now.Overview) {
			after.Overview, before.Overview = &maps, now.Overview
		}
	}
	if in.Tuition != nil && !same(in.Tuition, now.Tuition) {
		after.Tuition, before.Tuition = in.Tuition, now.Tuition
	}
	if in.Scholarships != nil && !same(in.Scholarships, now.Scholarships) {
		after.Scholarships, before.Scholarships = in.Scholarships, now.Scholarships
	}
	if in.Dorms != nil && !same(in.Dorms, now.Dorms) {
		after.Dorms, before.Dorms = in.Dorms, now.Dorms
	}
	write = after
	if in.Programs != nil {
		all, was, is := slices.Clone(*now.Programs), []pageProgram{}, []pageProgram{}
		for _, p := range *in.Programs {
			i := slices.IndexFunc(all, func(x pageProgram) bool { return x.ID == p.ID })
			switch {
			case p.ID == "":
				p.ID = fmt.Sprintf("%s~%d", pageID, len(all))
				gone := p
				gone.Removed = true // undoing an added programme removes it
				all, was, is = append(all, p), append(was, gone), append(is, p)
			case i < 0:
				return after, before, write, httpx.BadRequest("no such programme on this page: " + p.ID)
			case !same(p, all[i]):
				was, is = append(was, all[i]), append(is, p)
				all[i] = p
			}
		}
		if len(is) > 0 {
			after.Programs, before.Programs, write.Programs = &is, &was, &all
		}
	}
	return after, before, write, nil
}

func same(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

// won: 150000 → "150,000".
func won(n *int64) string {
	if n == nil {
		return ""
	}
	s := strconv.FormatInt(*n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

const stampSQL = `to_char(updated_at at time zone 'utc', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`

type pageOut struct {
	ID        string      `json:"id"`
	Level     string      `json:"level"`
	UpdatedAt string      `json:"updatedAt"`
	Content   pageContent `json:"content"`
}

func loadPage(ctx context.Context, q querier, schoolID, pageID string, lock bool) (pageOut, storedPage, error) {
	out, p := pageOut{ID: pageID}, storedPage{}
	sql := `select level, ` + stampSQL + `, summary, detail from app.school_pages where id = $1 and school_id = $2`
	if lock {
		sql += ` for update`
	}
	err := q.QueryRow(ctx, sql, pageID, schoolID).Scan(&out.Level, &out.UpdatedAt, &p.summary, &p.detail)
	if db.IsNoRows(err) {
		return out, p, httpx.ErrNotFound
	}
	if err != nil {
		return out, p, err
	}
	out.Content, err = p.content()
	return out, p, err
}

// GET /admin/v1/schools/{id}/pages/{pageID} → SchoolPage
func (m *Module) adminGetPage(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	out, _, err := loadPage(r.Context(), m.d.DB, id, chi.URLParam(r, "pageID"), false)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

var errChangedSince = httpx.NewError(http.StatusConflict, "changed_since", "Someone else saved this while you were editing. Reload to see their changes.")

// PUT /admin/v1/schools/{id}/pages/{pageID} {updatedAt, content} → SchoolPage (editor). updatedAt is the page's when
// it was read: a page saved since then answers 409 changed_since.
func (m *Module) adminPutPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	var in struct {
		UpdatedAt string      `json:"updatedAt"`
		Content   pageContent `json:"content"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	out, err := savePage(ctx, tx, id, chi.URLParam(r, "pageID"), in.Content, &in.UpdatedAt, 0)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// savePage checks and stores a page's changed sections with their history row. seen, when set, must be the page's
// current updatedAt. undo is the history row this save undoes, or 0.
func savePage(ctx context.Context, tx pgx.Tx, schoolID, pageID string, in pageContent, seen *string, undo int64) (pageOut, error) {
	now, stored, err := loadPage(ctx, tx, schoolID, pageID, true)
	if err != nil {
		return now, err
	}
	if seen != nil && *seen != now.UpdatedAt {
		return now, errChangedSince
	}
	c := &checker{}
	in.check(c)
	if c.err != nil {
		return now, c.err
	}
	after, before, write, err := in.changes(pageID, now.Content)
	if err != nil {
		return now, err
	}
	if after == (pageContent{}) {
		return now, nil
	}
	if after.Programs != nil {
		keys := []string{}
		for _, p := range *after.Programs {
			if p.Field != "" {
				keys = append(keys, p.Field)
			}
		}
		var unknown *string
		if err := tx.QueryRow(ctx, `select min(k) from unnest($1::text[]) k where k not in (select key from app.study_fields)`, keys).Scan(&unknown); err != nil {
			return now, err
		}
		if unknown != nil {
			return now, httpx.BadRequest("unknown field of study: " + *unknown)
		}
	}
	if err := stored.put(write); err != nil {
		return now, err
	}
	if _, err := tx.Exec(ctx, `update app.school_pages set summary = $2, detail = $3 where id = $1`, pageID, stored.summary, stored.detail); err != nil {
		return now, err
	}
	if err := logChange(ctx, tx, actionPage, "school_page:"+pageID, before, after, undo); err != nil {
		return now, err
	}
	out, _, err := loadPage(ctx, tx, schoolID, pageID, false)
	return out, err
}

func logChange(ctx context.Context, tx pgx.Tx, action, target string, before, after any, undo int64) error {
	data := map[string]any{"before": before, "after": after}
	if undo != 0 {
		data["undo"] = undo
	}
	if ctx.Value(importing{}) != nil {
		data["import"] = true
	}
	return audit.Log(ctx, tx, auth.MustFrom(ctx).AccountID, action, target, data)
}

package crm

// University requirements: what each university asks a student for (documents, per programme) and the questions
// asked for the university applications. The data comes from the team's sheets through docs/requirements/convert.py
// into data/requirements.json, which ships with the API; ImportRequirements writes it to the database
// (app.school_requirements, app.application_forms) and links each university to the app's schools (app.schools).

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

//go:embed data/requirements.json
var requirementsJSON []byte

// Degrees with a requirements workbook: bachelor's and master's.
var reqDegrees = []string{"ba", "ma"}

// Sections of a university's list, in order. mn: gathered in Mongolia; mn_plus: the same, for special family
// cases (a parent who died, divorced, remarried); kr: brought in Korea, then its extra and after-the-result parts.
var reqSections = []string{"mn", "mn_plus", "kr", "kr_extra", "kr_after_interview", "kr_after_admission"}

type reqLine struct {
	Form  string `json:"form"`
	How   string `json:"how"`
	Where string `json:"where"`
}

type reqPart struct {
	Code  string    `json:"code"`
	Title string    `json:"title"`
	Lines []reqLine `json:"lines"`
}

type reqEntry struct {
	Kind        string    `json:"kind"` // item | note in the file; document | note in the database
	Section     string    `json:"section"`
	Code        string    `json:"code"`
	Position    int       `json:"position"`
	Number      string    `json:"number"`
	Title       string    `json:"title"`
	Text        string    `json:"text"` // a note's text
	Conditional bool      `json:"conditional"`
	Lines       []reqLine `json:"lines"`
	Parts       []reqPart `json:"parts"`
}

type reqSchool struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	NameKo    string   `json:"name_ko"`
	Aliases   []string `json:"aliases"`
	SheetName string   `json:"sheet_name"`
}

type reqList struct {
	SheetName string            `json:"sheet_name"`
	Tabs      map[string]string `json:"tabs"`
	Entries   []reqEntry        `json:"entries"`
}

type reqFormField struct {
	Code      string   `json:"code"`
	Position  int      `json:"position"`
	Number    string   `json:"number"`
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	SheetType string   `json:"sheet_type"`
	Format    string   `json:"format"`
	Options   []string `json:"options"`
}

type reqForm struct {
	Key    string         `json:"key"`
	Title  string         `json:"title"`
	Fields []reqFormField `json:"fields"`
}

type reqData struct {
	Source map[string]struct {
		File string `json:"file"`
	} `json:"source"`
	Schools []reqSchool                   `json:"schools"`
	Lists   map[string]map[string]reqList `json:"lists"` // degree → school slug → list
	Forms   []reqForm                     `json:"forms"`
}

func loadRequirements(raw []byte) (*reqData, error) {
	var d reqData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("requirements.json: %w", err)
	}
	known := map[string]bool{}
	for _, s := range d.Schools {
		known[s.Slug] = true
	}
	for deg, lists := range d.Lists {
		if !slices.Contains(reqDegrees, deg) {
			return nil, fmt.Errorf("requirements.json: unknown degree %q", deg)
		}
		for slug, l := range lists {
			if !known[slug] {
				return nil, fmt.Errorf("requirements.json: %s list for unknown school %q", deg, slug)
			}
			seen := map[string]bool{}
			for _, e := range l.Entries {
				if !slices.Contains(reqSections, e.Section) || (e.Kind != "item" && e.Kind != "note") || e.Code == "" || seen[e.Code] {
					return nil, fmt.Errorf("requirements.json: %s %s: bad entry %q", deg, slug, e.Code)
				}
				seen[e.Code] = true
				for _, p := range e.Parts {
					if p.Code == "" || seen[p.Code] {
						return nil, fmt.Errorf("requirements.json: %s %s: bad part %q", deg, slug, p.Code)
					}
					seen[p.Code] = true
				}
			}
		}
	}
	for _, f := range d.Forms {
		for _, fl := range f.Fields {
			if fl.Format != "" && (fieldFormatByKey[fl.Format] == nil || fl.Type != "string") {
				return nil, fmt.Errorf("requirements.json: form %s field %q: format %q needs a known format on a string field", f.Key, fl.Code, fl.Format)
			}
		}
	}
	return &d, nil
}

// normSchool squeezes a school name for matching: lower case, letters and digits only, without the words that
// every name has ("University", "of", "campus", 대학교). "KYUNGHEE (SEOUL) UNIVERSITY" and "Kyung Hee (Seoul)" both
// become "kyungheeseoul".
func normSchool(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch w {
		case "university", "univ", "of", "the", "campus":
			continue
		}
		w = strings.TrimSuffix(w, "대학교")
		b.WriteString(w)
	}
	return b.String()
}

// schoolMatchNames is every squeezed name a school can be found by.
func schoolMatchNames(s reqSchool) []string {
	out := []string{}
	for _, n := range append([]string{s.Name, s.NameKo, s.SheetName, strings.ReplaceAll(s.Slug, "-", " ")}, s.Aliases...) {
		if k := normSchool(n); k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// ImportResult says what ImportRequirements did.
type ImportResult struct {
	Skipped        bool           `json:"skipped"` // the same data was already imported
	SchoolsAdded   []string       `json:"schoolsAdded"`
	SchoolsMatched int            `json:"schoolsMatched"`
	Lists          map[string]int `json:"lists"`     // degree → universities
	Documents      map[string]int `json:"documents"` // degree → documents
	Forms          int            `json:"forms"`
	Fields         int            `json:"fields"`
}

const requirementsImport = "school_requirements"

// ImportRequirements writes data/requirements.json to the database. It is safe to run again: unless force is set
// it does nothing when this data was already imported; otherwise it replaces every university's lists and the
// forms, links each university to its app school (adding the missing ones unpublished, never renaming or publishing
// one) and leaves students' progress (app.crm_requirement_status) as it is.
func ImportRequirements(ctx context.Context, pool *pgxpool.Pool, force bool) (ImportResult, error) {
	return importRequirements(ctx, pool, requirementsJSON, force)
}

func importRequirements(ctx context.Context, pool *pgxpool.Pool, raw []byte, force bool) (ImportResult, error) {
	res := ImportResult{Lists: map[string]int{}, Documents: map[string]int{}, SchoolsAdded: []string{}}
	d, err := loadRequirements(raw)
	if err != nil {
		return res, err
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, requirementsImport); err != nil {
			return err
		}
		var last string
		err := tx.QueryRow(ctx, `select sha256 from app.reference_imports where name = $1`, requirementsImport).Scan(&last)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if last == hash && !force {
			res.Skipped = true
			return nil
		}
		ids, err := importSchools(ctx, tx, d, &res)
		if err != nil {
			return err
		}
		if err := importLists(ctx, tx, d, ids, &res); err != nil {
			return err
		}
		if err := importForms(ctx, tx, d, &res); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into app.reference_imports (name, sha256) values ($1, $2)
			on conflict (name) do update set sha256 = excluded.sha256, imported_at = now()`, requirementsImport, hash)
		return err
	})
	return res, err
}

type appSchool struct {
	id, slug  string
	matchKeys []string
}

// importSchools finds or adds the app school of every university in the data; returns slug → app school id.
func importSchools(ctx context.Context, tx pgx.Tx, d *reqData, res *ImportResult) (map[string]string, error) {
	rows, err := tx.Query(ctx, `select id::text, slug, name, coalesce(name_ko, ''), match_names from app.schools order by slug`)
	if err != nil {
		return nil, err
	}
	var existing []appSchool
	for rows.Next() {
		var s appSchool
		var name, nameKo string
		var match []string
		if err := rows.Scan(&s.id, &s.slug, &name, &nameKo, &match); err != nil {
			rows.Close()
			return nil, err
		}
		s.matchKeys = append(match, normSchool(name), normSchool(nameKo), normSchool(strings.ReplaceAll(s.slug, "-", " ")))
		existing = append(existing, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Every name must point at one university of the data, or a student's school could be found twice.
	owner := map[string]string{}
	for _, s := range d.Schools {
		for _, k := range schoolMatchNames(s) {
			if o, ok := owner[k]; ok && o != s.Slug {
				return nil, fmt.Errorf("requirements: %q matches both %s and %s", k, o, s.Slug)
			}
			owner[k] = s.Slug
		}
	}
	degrees := map[string][]string{}
	for _, deg := range reqDegrees {
		for slug := range d.Lists[deg] {
			degrees[slug] = append(degrees[slug], deg)
		}
	}
	ids := map[string]string{}
	taken := map[string]string{} // app school id → data slug
	for _, s := range d.Schools {
		keys := schoolMatchNames(s)
		id := ""
		for _, e := range existing { // the same slug first, then any shared name
			if e.slug == s.Slug {
				id = e.id
				break
			}
		}
		if id == "" {
			for _, e := range existing {
				if slices.ContainsFunc(e.matchKeys, func(k string) bool { return k != "" && slices.Contains(keys, k) }) {
					if id != "" && id != e.id {
						return nil, fmt.Errorf("requirements: %s matches more than one app school", s.Slug)
					}
					id = e.id
				}
			}
		}
		if prev, ok := taken[id]; ok && id != "" {
			return nil, fmt.Errorf("requirements: %s and %s are the same app school", prev, s.Slug)
		}
		if id == "" {
			err := tx.QueryRow(ctx, `insert into app.schools (slug, name, name_ko, degrees, match_names, published)
				values ($1, $2, nullif($3, ''), $4, $5, false) returning id::text`, s.Slug, s.Name, s.NameKo, degrees[s.Slug], keys).Scan(&id)
			if err != nil {
				return nil, fmt.Errorf("requirements: add %s: %w", s.Slug, err)
			}
			res.SchoolsAdded = append(res.SchoolsAdded, s.Slug)
		} else {
			if _, err := tx.Exec(ctx, `update app.schools set
					match_names = array(select distinct unnest(match_names || $2::text[]) order by 1),
					degrees = array(select distinct unnest(degrees || $3::text[]) order by 1),
					name_ko = coalesce(name_ko, nullif($4, '')), updated_at = now()
				where id = $1`, id, keys, degrees[s.Slug], s.NameKo); err != nil {
				return nil, err
			}
			res.SchoolsMatched++
		}
		taken[id] = s.Slug
		ids[s.Slug] = id
	}
	return ids, nil
}

func importLists(ctx context.Context, tx pgx.Tx, d *reqData, ids map[string]string, res *ImportResult) error {
	keep := [][2]string{}
	for _, deg := range reqDegrees {
		file := d.Source[deg].File
		for _, slug := range sortedKeys(d.Lists[deg]) {
			l := d.Lists[deg][slug]
			id := ids[slug]
			keep = append(keep, [2]string{id, deg})
			tabs := []string{}
			for _, part := range []string{"MN", "MN+", "KR"} {
				if t, ok := l.Tabs[part]; ok {
					tabs = append(tabs, t)
				}
			}
			source := file + ": " + strings.Join(tabs, ", ")
			if _, err := tx.Exec(ctx, `insert into app.school_requirement_sets (school_id, degree, source) values ($1, $2, $3)
				on conflict (school_id, degree) do update set source = excluded.source, imported_at = now()`, id, deg, source); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `delete from app.school_requirements where school_id = $1 and degree = $2`, id, deg); err != nil {
				return err
			}
			batch := &pgx.Batch{}
			for _, e := range l.Entries {
				kind, title := "document", e.Title
				if e.Kind == "note" {
					kind, title = "note", e.Text
				} else {
					res.Documents[deg]++
				}
				lines, _ := json.Marshal(nonNil(e.Lines))
				parts, _ := json.Marshal(nonNil(e.Parts))
				batch.Queue(`insert into app.school_requirements (school_id, degree, code, position, section, kind, number, title, conditional, lines, parts)
					values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
					id, deg, e.Code, e.Position, e.Section, kind, e.Number, title, e.Conditional, lines, parts)
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return fmt.Errorf("requirements: %s %s: %w", deg, slug, err)
			}
			res.Lists[deg]++
		}
	}
	// Lists no longer in the data (a university dropped from a workbook) go; students' progress stays.
	rows, err := tx.Query(ctx, `select school_id::text, degree from app.school_requirement_sets`)
	if err != nil {
		return err
	}
	var gone [][2]string
	for rows.Next() {
		var k [2]string
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			rows.Close()
			return err
		}
		if !slices.Contains(keep, k) {
			gone = append(gone, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range gone {
		if _, err := tx.Exec(ctx, `delete from app.school_requirement_sets where school_id = $1 and degree = $2`, k[0], k[1]); err != nil {
			return err
		}
	}
	return nil
}

func importForms(ctx context.Context, tx pgx.Tx, d *reqData, res *ImportResult) error {
	keys := []string{}
	for i, f := range d.Forms {
		keys = append(keys, f.Key)
		if _, err := tx.Exec(ctx, `insert into app.application_forms (key, title, position, source) values ($1, $2, $3, $4)
			on conflict (key) do update set title = excluded.title, position = excluded.position, source = excluded.source, imported_at = now()`,
			f.Key, f.Title, i+1, d.Source["forms"].File+": Forms"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from app.application_form_fields where form_key = $1`, f.Key); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, fl := range f.Fields {
			batch.Queue(`insert into app.application_form_fields (form_key, code, position, number, label, type, sheet_type, format, options)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, f.Key, fl.Code, fl.Position, fl.Number, fl.Label, fl.Type, fl.SheetType, fl.Format, nonNil(fl.Options))
			res.Fields++
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return fmt.Errorf("requirements: form %s: %w", f.Key, err)
		}
		res.Forms++
	}
	_, err := tx.Exec(ctx, `delete from app.application_forms where not (key = any($1))`, keys)
	return err
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

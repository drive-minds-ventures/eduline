package schools

// Bringing in new school data for an intake: the file "Экспорт" gives (history.go), brought up to date outside, for
// example by an AI reading the universities' new guides. Nothing is written over unseen: the preview lists each part
// that would change and who changed it here last, the person picks, and each save goes in the page's history, where it
// can be undone. Only what the file says is taken: a school, page or programme it leaves out stays.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// importing marks a context whose saves come from a file.
type importing struct{}

const maxImport = 20 << 20 // the whole export is about 4 MB

type importFile struct {
	Schools []struct {
		Slug  string `json:"slug"`
		Pages []struct {
			ID      string                     `json:"id"`
			Summary map[string]json.RawMessage `json:"summary"`
			Detail  map[string]json.RawMessage `json:"detail"`
		} `json:"pages"`
		Requirements map[string][]reqDoc `json:"requirements"`
	} `json:"schools"`
	Apply []importPick `json:"apply"`
}

type importPick struct {
	Key  string `json:"key"`
	Seen string `json:"seen"`
}

type editedBy struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
}

// importChange is one part of a page, or one list of papers, that the file has differently.
type importChange struct {
	Key     string          `json:"key"` // <page id>/<section> or <slug>:<degree>
	School  string          `json:"school"`
	Level   string          `json:"level"`   // the page's level, or the list's degree
	Section string          `json:"section"` // as in the page's history
	Before  json.RawMessage `json:"before"`
	After   json.RawMessage `json:"after"`
	Seen    string          `json:"seen"`
	Edited  *editedBy       `json:"edited"` // the person who last changed this part here; null = it is as it was imported

	schoolID, page, slug, degree string
	content                      pageContent
	docs                         []reqDoc
}

func decodeImport(r *http.Request) (importFile, error) {
	var in importFile
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxImport)).Decode(&in); err != nil {
		return in, httpx.NewError(http.StatusBadRequest, "bad_file", "Файл уншигдсангүй. Экспортоор татсан файлтай ижил бүтэцтэй JSON байх ёстой.")
	}
	if len(in.Schools) == 0 {
		return in, httpx.NewError(http.StatusBadRequest, "bad_file", "Файлд сургууль алга. Экспортоор татсан файлтай ижил бүтэцтэй байх ёстой.")
	}
	return in, nil
}

// importChanges compares the file with what we have. problems: what can't be taken, in words for the person.
func importChanges(ctx context.Context, q querier, in importFile) (changes []importChange, problems []string, err error) {
	changes, problems = []importChange{}, []string{}
	for _, s := range in.Schools {
		var id, name string
		err := q.QueryRow(ctx, `select id::text, name from app.schools where slug = $1`, s.Slug).Scan(&id, &name)
		if db.IsNoRows(err) {
			problems = append(problems, "Ийм сургууль алга: "+s.Slug)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, p := range s.Pages {
			now, _, err := loadPage(ctx, q, id, p.ID, false)
			if err == httpx.ErrNotFound { //nolint:errorlint // loadPage returns the very value
				problems = append(problems, name+": ийм хуудас алга ("+p.ID+")")
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			got, err := storedPage{p.Summary, p.Detail}.content()
			if err != nil {
				problems = append(problems, name+": "+p.ID+" хуудас буруу бүтэцтэй байна")
				continue
			}
			got.onlyIn(p.Summary, p.Detail)
			if got.Basics != nil && got.Overview == nil {
				got.Basics.AppFeeText = now.Content.Basics.AppFeeText // it is kept in the overview
			}
			for i := range nonNilOf(deref2(got.Programs)) { // one the file made up an id for is new
				x := &(*got.Programs)[i]
				if !slices.ContainsFunc(*now.Content.Programs, func(n pageProgram) bool { return n.ID == x.ID }) {
					x.ID = ""
				}
			}
			c := &checker{}
			got.check(c)
			if c.err != nil {
				problems = append(problems, name+" ("+p.ID+"): "+c.err.Error())
				continue
			}
			after, before, _, err := got.changes(p.ID, now.Content)
			if err != nil {
				return nil, nil, err
			}
			for _, part := range after.parts() {
				raw, prev, err := twoJSON(part.value, before.part(part.name))
				if err != nil {
					return nil, nil, err
				}
				x := importChange{Key: p.ID + "/" + part.name, School: name, Level: now.Level, Section: part.name, Before: prev, After: raw,
					Seen: schoolinfo.Version(prev), schoolID: id, page: p.ID, content: got.only(part.name)}
				if x.Edited, err = lastEdit(ctx, q, actionPage, "school_page:"+p.ID, part.name); err != nil {
					return nil, nil, err
				}
				changes = append(changes, x)
			}
		}
		for _, degree := range []string{"ba", "ma"} {
			docs, ok := s.Requirements[degree]
			if !ok {
				continue
			}
			now, err := loadRequirements(ctx, q, id, degree)
			if err != nil {
				return nil, nil, err
			}
			if err := checkRequirements(docs); err != nil {
				problems = append(problems, name+" ("+degree+"): "+err.Error())
				continue
			}
			if same(docs, now.Documents) {
				continue
			}
			raw, prev, err := twoJSON(docs, now.Documents)
			if err != nil {
				return nil, nil, err
			}
			x := importChange{Key: s.Slug + ":" + degree, School: name, Level: degree, Section: "documents", Before: prev, After: raw,
				Seen: schoolinfo.Version(prev), schoolID: id, slug: s.Slug, degree: degree, docs: docs}
			if x.Edited, err = lastEdit(ctx, q, actionRequirements, "school_requirements:"+s.Slug+":"+degree, ""); err != nil {
				return nil, nil, err
			}
			changes = append(changes, x)
		}
	}
	return changes, problems, nil
}

func deref2[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

func twoJSON(a, b any) (x, y json.RawMessage, err error) {
	if x, err = json.Marshal(a); err == nil {
		y, err = json.Marshal(b)
	}
	return x, y, err
}

// onlyIn drops the sections the file doesn't have, so an empty one is never taken for "remove it all".
func (c *pageContent) onlyIn(summary, detail map[string]json.RawMessage) {
	has := func(m map[string]json.RawMessage, k string) bool { _, ok := m[k]; return ok }
	if !has(summary, "name") || !has(summary, "region") {
		c.Basics = nil
	}
	if !has(summary, "lang") {
		c.Language = nil
	}
	if !has(summary, "rounds") {
		c.Rounds = nil
	}
	if !has(detail, "overview") {
		c.Overview = nil
	}
	if !has(detail, "tuition") {
		c.Tuition = nil
	}
	if !has(detail, "scholarships") {
		c.Scholarships = nil
	}
	if !has(detail, "dorms") {
		c.Dorms = nil
	}
	if !has(detail, "programs") {
		c.Programs = nil
	}
}

type contentPart struct {
	name  string
	value any
}

// parts: the sections that are set, by their names in the history.
func (c *pageContent) parts() []contentPart {
	out := []contentPart{}
	if c.Basics != nil {
		out = append(out, contentPart{"basics", c.Basics})
	}
	if c.Language != nil {
		out = append(out, contentPart{"language", c.Language})
	}
	if c.Rounds != nil {
		out = append(out, contentPart{"rounds", c.Rounds})
	}
	if c.Overview != nil {
		out = append(out, contentPart{"overview", c.Overview})
	}
	if c.Tuition != nil {
		out = append(out, contentPart{"tuition", c.Tuition})
	}
	if c.Scholarships != nil {
		out = append(out, contentPart{"scholarships", c.Scholarships})
	}
	if c.Dorms != nil {
		out = append(out, contentPart{"dorms", c.Dorms})
	}
	if c.Programs != nil {
		out = append(out, contentPart{"programs", c.Programs})
	}
	return out
}

func (c *pageContent) part(name string) any {
	for _, p := range c.parts() {
		if p.name == name {
			return p.value
		}
	}
	return nil
}

// only is the content with one section.
func (c *pageContent) only(name string) pageContent {
	switch name {
	case "basics":
		return pageContent{Basics: c.Basics}
	case "language":
		return pageContent{Language: c.Language}
	case "rounds":
		return pageContent{Rounds: c.Rounds}
	case "overview":
		return pageContent{Overview: c.Overview}
	case "tuition":
		return pageContent{Tuition: c.Tuition}
	case "scholarships":
		return pageContent{Scholarships: c.Scholarships}
	case "dorms":
		return pageContent{Dorms: c.Dorms}
	}
	return pageContent{Programs: c.Programs}
}

// lastEdit: who last changed the part by hand, if that is the last thing that happened to it.
func lastEdit(ctx context.Context, q querier, action, target, section string) (*editedBy, error) {
	var e editedBy
	var imported bool
	err := q.QueryRow(ctx, `select coalesce(nullif(sm.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), l.created_at, l.data ? 'import'
		from app.audit_log l left join app.accounts a on a.id = l.actor_id left join app.staff_members sm on sm.account_id = l.actor_id
		where l.action = $1 and l.target = $2 and ($3 = '' or l.data->'after' ? $3) order by l.id desc limit 1`, action, target, section).Scan(&e.By, &e.At, &imported)
	if db.IsNoRows(err) || (err == nil && imported) {
		return nil, nil //nolint:nilnil // nobody did
	}
	return &e, err
}

// POST /admin/v1/schools/import/preview {schools} → {changes, problems} (editor): nothing is saved.
func (m *Module) importPreview(w http.ResponseWriter, r *http.Request) error {
	in, err := decodeImport(r)
	if err != nil {
		return err
	}
	changes, problems, err := importChanges(r.Context(), m.d.DB, in)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"changes": changes, "problems": problems})
}

// POST /admin/v1/schools/import {schools, apply: [{key, seen}]} → {saved} (editor): saves the picked parts, all or none.
// A part that changed since the preview answers 409 changed_since.
func (m *Module) importApply(w http.ResponseWriter, r *http.Request) error {
	in, err := decodeImport(r)
	if err != nil {
		return err
	}
	ctx := context.WithValue(r.Context(), importing{}, true)
	saved := 0
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		slugs := []string{}
		for _, s := range in.Schools {
			slugs = append(slugs, s.Slug)
		}
		// Nobody saves these schools until we have: what is compared below is what is written over.
		for _, sql := range []string{`select 1 from app.schools where slug = any($1) order by id for update`,
			`select 1 from app.school_pages where school_id in (select id from app.schools where slug = any($1)) order by id for update`} {
			if _, err := tx.Exec(ctx, sql, slugs); err != nil {
				return err
			}
		}
		changes, _, err := importChanges(ctx, tx, in)
		if err != nil {
			return err
		}
		for _, pick := range in.Apply {
			i := slices.IndexFunc(changes, func(c importChange) bool { return c.Key == pick.Key })
			if i < 0 || changes[i].Seen != pick.Seen {
				school, _, _ := strings.Cut(pick.Key, "/")
				if i >= 0 {
					school = changes[i].School
				}
				return httpx.NewError(http.StatusConflict, "changed_since", school+": харьцуулснаас хойш өөрчлөгдсөн байна. Файлаа дахин сонгож харьцуулна уу.")
			}
			c := changes[i]
			if c.degree != "" {
				_, err = saveRequirements(ctx, tx, c.schoolID, c.degree, c.docs, nil, 0)
			} else {
				_, err = savePage(ctx, tx, c.schoolID, c.page, c.content, nil, 0)
			}
			if err != nil {
				return err
			}
			saved++
		}
		return nil
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"saved": saved})
}

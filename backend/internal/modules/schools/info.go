package schools

// Сургуулийн мэдээлэл: what our staff and the robots go by for each school (internal/schoolinfo), edited in the
// dashboard one small part at a time. A manager of the team changes it at once; a consultant's change waits for a
// manager (platform/changereq), and the D4 schools' visa type and interview always for an admin. The D2 rounds are the
// ones on the student app's pages: a change here is a change there.

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/changereq"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// The kinds of suggested change (server.go gives them to modules/settings).
const (
	kindInfo      = "school.info"
	kindInfoAdmin = "school.info.admin"
)

// InfoChanges: how an approved suggestion is made.
func (m *Module) InfoChanges() map[string]changereq.Kind {
	return map[string]changereq.Kind{
		kindInfo:      {Apply: m.applyInfo},
		kindInfoAdmin: {AdminOnly: true, Apply: m.applyInfo},
	}
}

// partName is a part's team in the API: "all" for what every team shares.
func partName(team string) string {
	if team == schoolinfo.Shared {
		return "all"
	}
	return team
}

func partOf(name string) (string, bool) {
	if name == "all" {
		return schoolinfo.Shared, true
	}
	return name, name != "" && slices.Contains(schoolinfo.Parts, name)
}

// partTeams: whose part it is, of the teams that send students to the school.
func partTeams(i *schoolinfo.Info, part string) []string {
	out := []string{}
	for _, t := range i.Teams {
		if part == schoolinfo.Shared || t == part || (part == schoolinfo.D2 && t != schoolinfo.D4MN) {
			out = append(out, t)
		}
	}
	return out
}

func sectionsOf(part string) []string {
	s := schoolinfo.Sections(part)
	if part == schoolinfo.D2 {
		s = append([]string{"rounds"}, s...) // the app pages' rounds
	}
	return s
}

const (
	editDirect  = "direct"
	editSuggest = "suggest"
)

// infoEdit: how this person may change a part: at once, by a suggestion, or not ("").
func infoEdit(p crm.Persona, i *schoolinfo.Info, part, section string) string {
	if crm.IsAdmin(p) {
		return editDirect
	}
	of := slices.Contains(p.Teams, "mgmt") || slices.ContainsFunc(partTeams(i, part), func(t string) bool { return slices.Contains(p.Teams, t) })
	switch {
	case !of:
		return ""
	case crm.IsManager(p) && !schoolinfo.AdminOnly(part, section):
		return editDirect
	}
	return editSuggest
}

/* ───────────── reading ───────────── */

type infoRow struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Teams   []string            `json:"teams"`
	Missing map[string][]string `json:"missing"` // by team: address, visa, interview, round
}

// GET /admin/v1/school-info → {teams, schools, canAdd}: every school with what each team still has to find out.
func (m *Module) infoList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	_, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	all, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		return err
	}
	pages, err := m.infoPages(ctx, m.d.DB, nil)
	if err != nil {
		return err
	}
	known, err := m.crm.D4RoundRows(ctx)
	if err != nil {
		return err
	}
	today := time.Now().In(seoul).Format(time.DateOnly)
	out := []infoRow{}
	for _, i := range all {
		row := infoRow{ID: i.ID, Name: i.Name, Teams: i.Teams, Missing: map[string][]string{}}
		for _, t := range i.Teams {
			miss := i.Missing(t)
			if t == schoolinfo.D4MN && !openD4(d4Rounds(i, known), today) || t != schoolinfo.D4MN && !openPages(pages[deref(i.SchoolID)], today) {
				miss = append(miss, "round")
			}
			row.Missing[t] = miss
		}
		out = append(out, row)
	}
	teams := []string{}
	for _, t := range schoolinfo.Teams {
		if slices.Contains(p.Teams, t) {
			teams = append(teams, t)
		}
	}
	if len(teams) == 0 {
		teams = schoolinfo.Teams
	}
	return httpx.OK(w, map[string]any{"teams": teams, "schools": out, "canAdd": crm.EditsAll(p)})
}

var seoul = time.FixedZone("KST", 9*3600)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type infoPage struct {
	ID     string      `json:"id"`
	Level  string      `json:"level"`
	Intake string      `json:"intake"`
	Rounds []pageRound `json:"rounds"`
}

type pageRounds struct {
	Pages []infoPage `json:"pages"`
}

// infoPages: the student app's pages and their rounds, by school (all schools when ids is nil).
func (m *Module) infoPages(ctx context.Context, q querier, ids []string) (map[string][]infoPage, error) {
	rows, err := q.Query(ctx, `select school_id::text, id, level, coalesce(summary->>'intake', ''), coalesce(summary->'rounds', '[]')
		from app.school_pages where $1::text[] is null or school_id::text = any($1) order by school_id, position, id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]infoPage{}
	for rows.Next() {
		var school string
		var p infoPage
		if err := rows.Scan(&school, &p.ID, &p.Level, &p.Intake, &p.Rounds); err != nil {
			return nil, err
		}
		p.Rounds = nonNilOf(p.Rounds)
		out[school] = append(out[school], p)
	}
	return out, rows.Err()
}

func openPages(pages []infoPage, today string) bool {
	return slices.ContainsFunc(pages, func(p infoPage) bool {
		return slices.ContainsFunc(p.Rounds, func(r pageRound) bool { return !r.Closed && r.End != nil && *r.End >= today })
	})
}

type d4Round struct {
	schoolinfo.Round
	// FromBitrix: dates we don't have ourselves, from the round's row in Bitrix24.
	FromBitrix bool `json:"fromBitrix"`
}

func d4Rounds(i *schoolinfo.Info, known map[string]map[string]string) []d4Round {
	out := []d4Round{}
	for _, r := range i.Rounds(schoolinfo.D4MN) {
		x := d4Round{Round: r}
		x.Dates = map[string]string{}
		for k, d := range r.Dates {
			x.Dates[k] = d
		}
		for k, d := range known[r.Key] {
			if r.Key != "" && x.Dates[k] == "" && d != "" {
				x.Dates[k], x.FromBitrix = d, true
			}
		}
		out = append(out, x)
	}
	return out
}

// openD4: students can still apply for some round.
func openD4(rounds []d4Round, today string) bool {
	return slices.ContainsFunc(rounds, func(r d4Round) bool {
		last := max(r.Dates["documents"], r.Dates["online"])
		if last == "" {
			last = r.Dates["classes"]
		}
		return last >= today
	})
}

type infoRequest struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Mine   bool            `json:"mine"`
	By     string          `json:"by"`
	At     time.Time       `json:"at"`
	Note   string          `json:"note"` // what the person who decided wrote
	Value  json.RawMessage `json:"value"`
}

type infoSection struct {
	Part      string          `json:"part"` // all, d2, d2mn, d4mn
	Section   string          `json:"section"`
	Value     json.RawMessage `json:"value"` // null when nobody filled it in
	Source    string          `json:"source"`
	By        *string         `json:"by"`
	At        *time.Time      `json:"at"`
	Seen      string          `json:"seen"`
	Edit      string          `json:"edit"`      // direct, suggest or ""
	AdminOnly bool            `json:"adminOnly"` // an admin approves
	Requests  []infoRequest   `json:"requests"`
}

type infoOut struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Teams       []string      `json:"teams"`
	SchoolID    *string       `json:"schoolId"` // the school in the student app
	SeoulOffice string        `json:"seoulOffice"`
	Sections    []infoSection `json:"sections"`
}

// GET /admin/v1/school-info/{id}
func (m *Module) infoGet(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	all, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		return err
	}
	n := slices.IndexFunc(all, func(i *schoolinfo.Info) bool { return i.ID == id })
	if n < 0 {
		return httpx.ErrNotFound
	}
	i := all[n]
	requests, err := m.infoRequests(ctx, i, p, a.AccountID)
	if err != nil {
		return err
	}
	out := infoOut{ID: i.ID, Name: i.Name, Teams: i.Teams, SchoolID: i.SchoolID, Sections: []infoSection{}}
	if out.SeoulOffice, err = crm.SeoulOfficeAddress(ctx, m.d.DB); err != nil {
		return err
	}
	for _, part := range schoolinfo.Parts {
		if len(partTeams(i, part)) == 0 {
			continue
		}
		for _, name := range sectionsOf(part) {
			meta := i.Meta(part, name)
			s := infoSection{Part: partName(part), Section: name, Value: i.Raw(part, name), Source: meta.Source, By: meta.By, At: meta.At, Seen: meta.Version,
				Edit: infoEdit(p, i, part, name), AdminOnly: schoolinfo.AdminOnly(part, name), Requests: nonNilOf(requests[partName(part)+"/"+name])}
			switch {
			case part == schoolinfo.D2 && name == "rounds":
				if s.Value, err = m.pageRoundsOf(ctx, m.d.DB, i); err != nil {
					return err
				}
				s.Seen = schoolinfo.Version(s.Value)
				if s.Value == nil {
					s.Edit = "" // no page in the app: made in the school editor
				}
			case part == schoolinfo.D4MN && name == "rounds":
				known, err := m.crm.D4RoundRows(ctx)
				if err != nil {
					return err
				}
				if s.Value, err = json.Marshal(map[string]any{"rounds": d4Rounds(i, known)}); err != nil {
					return err
				}
			case part == schoolinfo.D2 && name == "steps":
				steps, err := m.crm.SeoulSteps(ctx, all, i)
				if err != nil {
					return err
				}
				if s.Value, err = json.Marshal(steps); err != nil {
					return err
				}
			}
			out.Sections = append(out.Sections, s)
		}
	}
	return httpx.OK(w, out)
}

// pageRoundsOf: the D2 rounds' value; nil when the app has no page for the school.
func (m *Module) pageRoundsOf(ctx context.Context, q querier, i *schoolinfo.Info) (json.RawMessage, error) {
	if i.SchoolID == nil {
		return nil, nil
	}
	pages, err := m.infoPages(ctx, q, []string{*i.SchoolID})
	if err != nil || len(pages[*i.SchoolID]) == 0 {
		return nil, err
	}
	return json.Marshal(pageRounds{Pages: pages[*i.SchoolID]})
}

// infoRequests: by "<part>/<section>", the suggestions still waiting that the person made or can decide, and what came
// of their own of the last month.
func (m *Module) infoRequests(ctx context.Context, i *schoolinfo.Info, p crm.Persona, account string) (map[string][]infoRequest, error) {
	rows, err := m.d.DB.Query(ctx, `select r.id::text, r.target, r.status, coalesce(r.requested_by = $2, false), coalesce(nullif(s.display_name, ''), a.email, ''),
			coalesce(r.decided_at, r.created_at), r.decision_note, coalesce(r.after->'value', 'null')
		from app.change_requests r left join app.accounts a on a.id = r.requested_by left join app.staff_members s on s.account_id = r.requested_by
		where r.kind = any($3) and starts_with(r.target, $1 || '/')
			and (r.status = 'pending' or (r.status in ('approved', 'declined') and r.requested_by = $2 and r.decided_at > now() - interval '30 days'))
		order by r.created_at desc limit 100`, i.ID, account, []string{kindInfo, kindInfoAdmin})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]infoRequest{}
	decided := map[string]bool{}
	for rows.Next() {
		var x infoRequest
		var target string
		if err := rows.Scan(&x.ID, &target, &x.Status, &x.Mine, &x.By, &x.At, &x.Note, &x.Value); err != nil {
			return nil, err
		}
		_, key, _ := strings.Cut(target, "/")
		name, section, _ := strings.Cut(key, "/")
		part, _ := partOf(name)
		switch {
		case x.Status == "pending" && !x.Mine && infoEdit(p, i, part, section) != editDirect:
			continue
		case x.Status != "pending": // only the last answer
			if decided[key] {
				continue
			}
			decided[key] = true
		}
		out[key] = append(out[key], x)
	}
	return out, rows.Err()
}

/* ───────────── changing ───────────── */

// PUT /admin/v1/school-info/{id}/{part}/{section} {value, seen, note} → {applied, requestId}. seen is the version the
// person edited: a value changed since then answers 409 changed_since.
func (m *Module) infoPut(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, section := chi.URLParam(r, "id"), chi.URLParam(r, "section")
	part, ok := partOf(chi.URLParam(r, "part"))
	if uuid.Validate(id) != nil || !ok || !slices.Contains(sectionsOf(part), section) {
		return httpx.ErrNotFound
	}
	var in struct {
		Value json.RawMessage `json:"value"`
		Seen  string          `json:"seen"`
		Note  string          `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	var requestID *string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		found, err := schoolinfo.Load(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return httpx.ErrNotFound
		}
		i := found[0]
		edit := infoEdit(p, i, part, section)
		if edit == "" {
			return httpx.ErrForbidden
		}
		value, before, err := m.cleanInfo(ctx, tx, i, part, section, in.Value)
		if err != nil {
			return err
		}
		if edit == editDirect {
			return m.saveInfo(ctx, tx, i, part, section, value, in.Seen, a.AccountID)
		}
		if schoolinfo.Version(before) != in.Seen {
			return schoolinfo.ErrChanged
		}
		if schoolinfo.Version(before) == schoolinfo.Version(value) {
			return httpx.NewError(http.StatusBadRequest, "no_change", "Өөрчлөлт алга.")
		}
		kind, team := kindInfo, ""
		if schoolinfo.AdminOnly(part, section) {
			kind = kindInfoAdmin
		}
		for _, t := range partTeams(i, part) { // the person's own team's manager decides
			if slices.Contains(p.Teams, t) {
				team = t
				break
			}
		}
		rid, err := changereq.Create(ctx, tx, a.AccountID, changereq.Request{Kind: kind, Target: i.ID + "/" + partName(part) + "/" + section,
			Title: i.Name + ": " + sectionTitle(part, section), Team: team, Before: map[string]any{"value": before},
			After: map[string]any{"value": value, "seen": in.Seen}, Note: cutRunes(strings.TrimSpace(in.Note), 1000)})
		requestID = &rid
		return err
	})
	if err != nil {
		return err
	}
	if requestID == nil {
		m.crm.Bump(crmSeoulItems)
	}
	return httpx.OK(w, map[string]any{"applied": requestID == nil, "requestId": requestID})
}

// crmSeoulItems: the Seoul lists show each student's next step in the school's order.
const crmSeoulItems = 1050

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func sectionTitle(part, section string) string {
	title := map[string]string{"address": "шуудангийн хаяг", "programs": "хөтөлбөрийн төрөл", "notes": "тэмдэглэл", "steps": "ярилцлага, алхмын дараалал",
		"online": "онлайн бүртгэл", "visa": "визний төрөл", "payment": "төлбөр, байр", "rounds": "элсэлтийн хугацаа"}[section]
	switch part {
	case schoolinfo.D4MN:
		if section == "steps" {
			title = "ярилцлагатай эсэх"
		}
		return title + " (хэлний бэлтгэл)"
	case schoolinfo.D2, schoolinfo.D2MN:
		return title + " (их сургууль)"
	}
	return title
}

// cleanInfo checks a new value, and returns what is there now with it.
func (m *Module) cleanInfo(ctx context.Context, q querier, i *schoolinfo.Info, part, section string, raw json.RawMessage) (value, before json.RawMessage, err error) {
	if part == schoolinfo.D2 && section == "rounds" {
		before, err = m.pageRoundsOf(ctx, q, i)
		if err != nil {
			return nil, nil, err
		}
		var now, in pageRounds
		if before == nil {
			return nil, nil, httpx.ErrNotFound
		}
		if json.Unmarshal(raw, &in) != nil || json.Unmarshal(before, &now) != nil {
			return nil, nil, httpx.BadRequest("Буруу утга.")
		}
		for _, x := range in.Pages {
			n := slices.IndexFunc(now.Pages, func(p infoPage) bool { return p.ID == x.ID })
			if n < 0 {
				return nil, nil, httpx.BadRequest("no such page: " + x.ID)
			}
			x.Rounds = nonNilOf(x.Rounds)
			roundTexts(x.Rounds, now.Pages[n].Rounds)
			c := &checker{}
			(&pageContent{Rounds: &x.Rounds}).check(c)
			if c.err != nil {
				return nil, nil, c.err
			}
			now.Pages[n].Rounds = x.Rounds
		}
		value, err = json.Marshal(now)
		return value, before, err
	}
	if part == schoolinfo.D4MN && section == "rounds" { // as the page sends them back
		var in struct {
			Rounds []d4Round `json:"rounds"`
		}
		if json.Unmarshal(raw, &in) != nil {
			return nil, nil, httpx.BadRequest("Буруу утга.")
		}
		plain := schoolinfo.Rounds{}
		for _, x := range in.Rounds {
			plain.Rounds = append(plain.Rounds, x.Round)
		}
		if raw, err = json.Marshal(plain); err != nil {
			return nil, nil, err
		}
	}
	value, err = schoolinfo.Clean(part, section, raw)
	return value, i.Raw(part, section), err
}

// roundTexts: the app shows a round's dates as a text of their own. New dates replace a text nobody changed with them.
func roundTexts(rounds, was []pageRound) {
	for i := range rounds {
		r := &rounds[i]
		old := slices.IndexFunc(was, func(x pageRound) bool { return x.N == r.N && x.OtherIntake == r.OtherIntake })
		if old >= 0 && same([]*string{was[old].Start, was[old].End}, []*string{r.Start, r.End}) || old >= 0 && was[old].App != r.App || old < 0 && r.App != "" {
			continue
		}
		r.App = strings.TrimSpace(deref(r.Start) + " → " + deref(r.End))
		if r.App == "→" {
			r.App = ""
		}
	}
}

func (m *Module) saveInfo(ctx context.Context, tx pgx.Tx, i *schoolinfo.Info, part, section string, value json.RawMessage, seen, by string) error {
	if part != schoolinfo.D2 || section != "rounds" {
		return schoolinfo.Save(ctx, tx, i.ID, part, section, value, seen, by)
	}
	// One save at a time: a second one compares with what the first left.
	if _, err := tx.Exec(ctx, `select 1 from app.school_pages where school_id = $1 order by id for update`, i.SchoolID); err != nil {
		return err
	}
	now, err := m.pageRoundsOf(ctx, tx, i)
	if err != nil {
		return err
	}
	if schoolinfo.Version(now) == schoolinfo.Version(value) {
		return nil
	}
	if schoolinfo.Version(now) != seen {
		return schoolinfo.ErrChanged
	}
	var v pageRounds
	if err := json.Unmarshal(value, &v); err != nil {
		return err
	}
	for _, p := range v.Pages {
		if _, err := savePage(ctx, tx, *i.SchoolID, p.ID, pageContent{Rounds: &p.Rounds}, nil, 0); err != nil {
			return err
		}
	}
	return nil
}

var errOutdated = httpx.NewError(http.StatusConflict, "changed_since",
	"Энэ санал ирснээс хойш мэдээлэл өөрчлөгдсөн тул батлах боломжгүй. Сургуулийн хуудаснаас одоогийн утгыг хараад, саналыг татгалзаж шинээр засна уу.")

// applyInfo makes an approved suggestion, unless the value changed since it was made.
func (m *Module) applyInfo(ctx context.Context, tx pgx.Tx, target string, after json.RawMessage, by string) error {
	id, rest, _ := strings.Cut(target, "/")
	name, section, _ := strings.Cut(rest, "/")
	part, ok := partOf(name)
	var in struct {
		Value json.RawMessage `json:"value"`
		Seen  string          `json:"seen"`
	}
	if !ok || uuid.Validate(id) != nil || json.Unmarshal(after, &in) != nil {
		return httpx.ErrNotFound
	}
	found, err := schoolinfo.Load(ctx, tx, id)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return httpx.NewError(http.StatusConflict, "gone", "Энэ сургууль бүртгэлд алга болсон байна.")
	}
	err = m.saveInfo(ctx, tx, found[0], part, section, in.Value, in.Seen, by)
	if err == schoolinfo.ErrChanged { //nolint:errorlint // the very value, never wrapped
		return errOutdated
	}
	if err == nil {
		m.crm.Bump(crmSeoulItems)
	}
	return err
}

// POST /admin/v1/school-info {name, teams} → {id}: a school we start to work with (managers).
func (m *Module) infoCreate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in struct {
		Name  string   `json:"name"`
		Teams []string `json:"teams"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	a, p, err := crm.LoadPersona(ctx, m.d.DB, r)
	if err != nil {
		return err
	}
	if !crm.EditsAll(p) {
		return httpx.ErrForbidden
	}
	in.Name = strings.TrimSpace(in.Name)
	key := schoolinfo.Squeeze(in.Name)
	if key == "" || utf8.RuneCountInString(in.Name) > 200 || len(in.Teams) == 0 ||
		slices.ContainsFunc(in.Teams, func(t string) bool { return !slices.Contains(schoolinfo.Teams, t) }) {
		return httpx.NewError(http.StatusBadRequest, "bad_value", "Сургуулийн нэр, багаа сонгоно уу.")
	}
	var id string
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `lock table app.school_info in share row exclusive mode`); err != nil {
			return err
		}
		all, err := schoolinfo.Load(ctx, tx)
		if err != nil {
			return err
		}
		if s := schoolinfo.Find(all, 0, in.Name); s != nil {
			return httpx.NewError(http.StatusConflict, "already_there", s.Name+" бүртгэлд байна.")
		}
		var app *string
		if err := tx.QueryRow(ctx, `select id::text from app.schools where $1 = any(match_names) and kind <> 'language_school' order by sort, name limit 1`, key).Scan(&app); err != nil && !db.IsNoRows(err) {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into app.school_info (name, school_id, teams, created_by) values ($1, $2, $3, $4) returning id::text`,
			in.Name, app, in.Teams, a.AccountID).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "school.info.create", "school_info:"+id, map[string]any{"name": in.Name, "teams": in.Teams})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]string{"id": id})
}

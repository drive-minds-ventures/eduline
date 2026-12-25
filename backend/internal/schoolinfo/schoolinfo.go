// Package schoolinfo is what our staff and the robots go by for each school (app.school_info): the postal address, the
// application links, the steps, the visa type, how tuition is paid, the D4 rounds. Staff edit it in the dashboard; the
// robots (modules/crm) and the school pages (modules/schools) read it here.
package schoolinfo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The teams that send students to schools. Shared is a part that is the same for all of them, D2 for both D2 teams.
const (
	Shared = ""
	D2     = "d2"
	D2KR   = "d2kr"
	D2MN   = "d2mn"
	D4MN   = "d4mn"
)

// Teams in the order the dashboard shows them.
var Teams = []string{D2KR, D2MN, D4MN}

// Parts are the teams a section can belong to.
var Parts = []string{Shared, D2, D2MN, D4MN}

// Degrees a school teaches. Any ("*") stands for every degree, or for a team without them (D4).
const Any = "*"

var degrees = []string{"bachelor", "master", "doctor", "college", "language"}

// Visa types. D2 Mongolia: top (Шилдэг магадлан), paper (Цахим бус), evisa (Е-ВИЗ). D4: code (e-visa), group (Шилдэг
// магадлан - Урилга), invite (Урилга).
var visaTypes = map[string][]string{D2MN: {"top", "paper", "evisa"}, D4MN: {"code", "group", "invite"}}

type Address struct {
	Office  string `json:"office,omitempty"` // whom the parcel is for, in Korean
	Address string `json:"address,omitempty"`
	Phone   string `json:"phone,omitempty"`
}

type Programs struct {
	Degrees []string `json:"degrees"`
}

type Notes struct {
	Text string `json:"text"`
}

// Steps of an application at the school. Interview and Exam are "yes" or "no" by degree; missing = nobody said.
type Steps struct {
	Order     []string          `json:"order,omitempty"` // Seoul: online, interview, exam
	Interview map[string]string `json:"interview,omitempty"`
	Exam      map[string]string `json:"exam,omitempty"`
}

// Online registration: Online "no" = the school has none; Links by degree.
type Online struct {
	Online string            `json:"online,omitempty"`
	Links  map[string]string `json:"links,omitempty"`
}

type Visa struct {
	Types map[string]string `json:"types"`
}

type Payment struct {
	Pay  string `json:"pay,omitempty"`  // paper, flywire_or_account, email_account, flywire
	Room string `json:"room,omitempty"` // good, low, none
}

// Round is one D4 round. Dates are YYYY-MM-DD. Key is the row Bitrix24's ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ (SPA 1056) has for it.
type Round struct {
	Intake string            `json:"intake"` // YYYY-MM
	N      int               `json:"n"`
	Dates  map[string]string `json:"dates,omitempty"` // by RoundDates
	Key    string            `json:"key,omitempty"`
}

type Rounds struct {
	Rounds []Round `json:"rounds"`
}

// RoundDates: the dates a D4 round has, in the order they come.
var RoundDates = []string{"documents", "online", "interview", "tuition", "dormPayment", "pickup", "dormMoveIn", "entry", "classes", "levelTest"}

// Meta says where a section's value came from.
type Meta struct {
	Source  string     `json:"source"` // seed, person; "" when nobody filled it in
	By      *string    `json:"by"`
	At      *time.Time `json:"at"`
	Version string     `json:"version"` // of the value, "" when there is none
}

// Info is one school.
type Info struct {
	ID           string
	Name         string
	SchoolID     *string // app.schools
	Teams        []string
	BitrixIDs    []int
	BitrixUni    int // its option in ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ
	BitrixChosen int // and in ҮНДСЭН АНГИЙН СОНГОСОН СУРГУУЛЬ
	// NameKeys: every spelling that means this school, squeezed (see Squeeze).
	NameKeys []string
	raw      map[string]json.RawMessage // by team + "/" + section
	meta     map[string]Meta
}

// Raw is a section as stored, nil when it isn't.
func (i *Info) Raw(team, section string) json.RawMessage { return i.raw[team+"/"+section] }

func (i *Info) Meta(team, section string) Meta { return i.meta[team+"/"+section] }

func section[T any](i *Info, team, name string) T {
	var v T
	if i != nil {
		_ = json.Unmarshal(i.raw[team+"/"+name], &v) // checked when it was saved; none = nothing known
	}
	return v
}

func (i *Info) Address() Address            { return section[Address](i, Shared, "address") }
func (i *Info) Steps(team string) Steps     { return section[Steps](i, team, "steps") }
func (i *Info) Online(team string) Online   { return section[Online](i, team, "online") }
func (i *Info) Payment(team string) Payment { return section[Payment](i, team, "payment") }
func (i *Info) Rounds(team string) []Round  { return section[Rounds](i, team, "rounds").Rounds }

// Visa is the visa type for a degree ("" = unknown): the degree's own, else the one for every degree.
func (i *Info) Visa(team, degree string) string {
	return byDegree(section[Visa](i, team, "visa").Types, degree)
}

// Interview is "yes", "no" or "" (nobody said).
func (i *Info) Interview(team, degree string) string {
	return byDegree(i.Steps(team).Interview, degree)
}

// Link is the application site for a degree.
func (i *Info) Link(team, degree string) string { return byDegree(i.Online(team).Links, degree) }

func byDegree(m map[string]string, degree string) string {
	if v := m[degree]; v != "" {
		return v
	}
	return m[Any]
}

// Round is the round of an intake, nil when there is none.
func (i *Info) Round(team, intake string, n int) *Round {
	for _, r := range i.Rounds(team) {
		if r.Intake == intake && r.N == n {
			return &r
		}
	}
	return nil
}

// Missing says what the team still has to find out about the school: address, visa, interview.
func (i *Info) Missing(team string) []string {
	out := []string{}
	if team != D2KR && i.Address().Address == "" { // Seoul hands its papers in itself
		out = append(out, "address")
	}
	if visaTypes[team] != nil && len(section[Visa](i, team, "visa").Types) == 0 {
		out = append(out, "visa")
	}
	if team == D4MN && i.Interview(team, Any) == "" {
		out = append(out, "interview")
	}
	return out
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// New makes a school that isn't in the database, with these values by "<team>/<section>" (for tests).
func New(name string, values map[string]any) (*Info, error) {
	i := &Info{Name: name, NameKeys: []string{Squeeze(name)}, raw: map[string]json.RawMessage{}, meta: map[string]Meta{}}
	for k, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		team, section, _ := strings.Cut(k, "/")
		if i.raw[k], err = Clean(team, section, raw); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	return i, nil
}

// Load reads the schools: all of them, or those with these ids.
func Load(ctx context.Context, q querier, ids ...string) ([]*Info, error) {
	where, args := "", []any{}
	if len(ids) > 0 {
		where, args = " where i.id = any($1)", append(args, ids)
	}
	rows, err := q.Query(ctx, `select i.id::text, i.name, i.school_id::text, i.teams, i.bitrix_ids, i.bitrix_uni, i.bitrix_chosen,
			coalesce(s.name, ''), coalesce(s.match_names, '{}')
		from app.school_info i left join app.schools s on s.id = i.school_id`+where+` order by i.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Info
	byID, used := map[string]*Info{}, map[string]int{}
	for rows.Next() {
		i := &Info{raw: map[string]json.RawMessage{}, meta: map[string]Meta{}}
		var app string
		var names []string
		if err := rows.Scan(&i.ID, &i.Name, &i.SchoolID, &i.Teams, &i.BitrixIDs, &i.BitrixUni, &i.BitrixChosen, &app, &names); err != nil {
			return nil, err
		}
		i.NameKeys = append([]string{Squeeze(i.Name)}, names...)
		if app != "" {
			i.NameKeys = append(i.NameKeys, Squeeze(app))
		}
		if i.SchoolID != nil {
			used[*i.SchoolID]++
		}
		out = append(out, i)
		byID[i.ID] = i
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, i := range out { // two campuses share one app page: each goes by its own name only
		if i.SchoolID != nil && used[*i.SchoolID] > 1 {
			i.NameKeys = i.NameKeys[:1]
		}
	}
	rows, err = q.Query(ctx, `select i.info_id::text, i.team, i.section, i.value, i.source, coalesce(nullif(s.display_name, ''), a.email), i.updated_at
		from app.school_info_sections i left join app.accounts a on a.id = i.updated_by left join app.staff_members s on s.account_id = i.updated_by`+
		strings.Replace(where, "i.id", "i.info_id", 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, team, name string
		var raw json.RawMessage
		var m Meta
		var at time.Time
		if err := rows.Scan(&id, &team, &name, &raw, &m.Source, &m.By, &at); err != nil {
			return nil, err
		}
		m.At, m.Version = &at, Version(raw)
		if i := byID[id]; i != nil {
			i.raw[team+"/"+name], i.meta[team+"/"+name] = raw, m
		}
	}
	return out, rows.Err()
}

// Find is the school a record names: by Bitrix24's list element, else by the name it prints. nil when we don't know it.
func Find(all []*Info, element int, name string) *Info {
	if element != 0 {
		for _, i := range all {
			if slices.Contains(i.BitrixIDs, element) {
				return i
			}
		}
	}
	key := Squeeze(name)
	if key == "" {
		return nil
	}
	for _, i := range all {
		if i.NameKeys[0] == key {
			return i
		}
	}
	for _, i := range all {
		if slices.Contains(i.NameKeys, key) {
			return i
		}
	}
	return nil
}

// FindUni is the school of an option of ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ.
func FindUni(all []*Info, option int) *Info {
	for _, i := range all {
		if option != 0 && i.BitrixUni == option {
			return i
		}
	}
	return nil
}

// Version names a value, so a save can tell that it changed in between. "" = no value.
func Version(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "?"
	}
	canon, err := json.Marshal(v) // sorted keys
	if err != nil {
		return "?"
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:8])
}

// AdminOnly: the parts only an admin decides (the D4 schools' visa type and interview; the owner, Dec 2026).
func AdminOnly(team, section string) bool {
	return team == D4MN && (section == "visa" || section == "steps")
}

// Sections a school has for a team (Shared for the parts that are the same for all).
func Sections(team string) []string {
	switch team {
	case Shared:
		return []string{"address", "programs", "notes"}
	case D2:
		return []string{"steps", "online"}
	case D2MN:
		return []string{"visa"}
	case D4MN:
		return []string{"steps", "visa", "rounds", "online", "payment"}
	}
	return nil
}

func bad(format string, args ...any) error {
	return httpx.NewError(http.StatusBadRequest, "bad_value", fmt.Sprintf(format, args...))
}

// Clean checks a section's value and returns it as it is stored. The messages are shown to the person.
func Clean(team, name string, raw json.RawMessage) (json.RawMessage, error) {
	if !slices.Contains(Sections(team), name) {
		return nil, httpx.ErrNotFound
	}
	dec := func(v any) error {
		if json.Unmarshal(raw, v) != nil {
			return bad("Буруу утга.")
		}
		return nil
	}
	text := func(s *string, limit int) error {
		*s = strings.TrimSpace(*s)
		if utf8.RuneCountInString(*s) > limit {
			return bad("Текст хэт урт байна (%d тэмдэгтээс ихгүй).", limit)
		}
		return nil
	}
	degreeMap := func(m map[string]string, allowed ...string) error {
		for k, v := range m {
			if v == "" {
				delete(m, k)
				continue
			}
			if k != Any && !slices.Contains(degrees, k) || len(allowed) > 0 && !slices.Contains(allowed, v) {
				return bad("Буруу утга: %s", v)
			}
		}
		return nil
	}
	var out any
	var err error
	switch name {
	case "address":
		var v Address
		if err = dec(&v); err == nil {
			for _, s := range []*string{&v.Office, &v.Address, &v.Phone} {
				if e := text(s, 500); e != nil {
					err = e
				}
			}
		}
		out = v
	case "notes":
		var v Notes
		if err = dec(&v); err == nil {
			err = text(&v.Text, 3000)
		}
		out = v
	case "programs":
		var v Programs
		err = dec(&v)
		keep := []string{}
		for _, d := range degrees {
			if slices.Contains(v.Degrees, d) {
				keep = append(keep, d)
			}
		}
		out = Programs{Degrees: keep}
	case "steps":
		var v Steps
		if err = dec(&v); err == nil {
			if err = degreeMap(v.Interview, "yes", "no"); err == nil {
				err = degreeMap(v.Exam, "yes", "no")
			}
		}
		if team != D2 {
			v.Order, v.Exam = nil, nil
		} else if v.Order = CleanOrder(v.Order); slices.Equal(v.Order, DefaultOrder) {
			v.Order = nil
		}
		out = v
	case "online":
		var v Online
		if err = dec(&v); err == nil {
			err = degreeMap(v.Links)
			for k, u := range v.Links {
				if e := text(&u, 2000); e != nil {
					err = e
				}
				if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
					err = bad("Холбоос https:// гэж эхлэх ёстой.")
				}
				v.Links[k] = u
			}
			if v.Online != "" && v.Online != "yes" && v.Online != "no" {
				err = bad("Буруу утга: %s", v.Online)
			}
		}
		out = v
	case "visa":
		var v Visa
		if err = dec(&v); err == nil {
			if v.Types == nil {
				v.Types = map[string]string{}
			}
			err = degreeMap(v.Types, visaTypes[team]...)
		}
		out = v
	case "payment":
		var v Payment
		if err = dec(&v); err == nil && (!slices.Contains([]string{"", "paper", "flywire_or_account", "email_account", "flywire"}, v.Pay) ||
			!slices.Contains([]string{"", "good", "low", "none"}, v.Room)) {
			err = bad("Буруу утга.")
		}
		out = v
	case "rounds":
		var v Rounds
		if err = dec(&v); err == nil {
			err = cleanRounds(&v)
		}
		out = v
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(out)
}

func cleanRounds(v *Rounds) error {
	if len(v.Rounds) > 40 {
		return bad("Хэт олон ээлж байна.")
	}
	seen := map[string]bool{}
	for i := range v.Rounds {
		r := &v.Rounds[i]
		if _, err := time.Parse("2006-01", r.Intake); err != nil || r.N < 1 || r.N > 9 {
			return bad("Ээлж бүрт элсэлтийн сар, ээлжийн дугаар хэрэгтэй.")
		}
		id := fmt.Sprintf("%s/%d", r.Intake, r.N)
		if seen[id] {
			return bad("%s элсэлтийн %d-р ээлж хоёр удаа байна.", r.Intake, r.N)
		}
		seen[id] = true
		r.Key = strings.TrimSpace(r.Key)
		for k, d := range r.Dates {
			if d == "" {
				delete(r.Dates, k)
				continue
			}
			if _, err := time.Parse(time.DateOnly, d); err != nil || !slices.Contains(RoundDates, k) {
				return bad("Огноо буруу байна: %s", d)
			}
		}
	}
	if v.Rounds == nil {
		v.Rounds = []Round{}
	}
	slices.SortFunc(v.Rounds, func(a, b Round) int {
		if c := strings.Compare(a.Intake, b.Intake); c != 0 {
			return c
		}
		return a.N - b.N
	})
	return nil
}

// DefaultOrder of the Seoul steps that differ by school (shared/krflow.ts MOVABLE; crm's rules test compares them).
var DefaultOrder = []string{"online", "interview", "exam"}

// CleanOrder keeps the known steps once each and adds the ones left out.
func CleanOrder(in []string) []string {
	out := []string{}
	for _, k := range slices.Concat(in, DefaultOrder) {
		if slices.Contains(DefaultOrder, k) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// ErrChanged: the value is no longer the one the change was made to.
var ErrChanged = httpx.NewError(http.StatusConflict, "changed_since", "Энэ мэдээллийг өөр хүн саяхан өөрчилсөн байна. Шинэ утгыг хараад дахин засна уу.")

// Save stores a section (already through Clean) and its audit row, unless it is no longer the version the person saw.
// before is what it replaced.
func Save(ctx context.Context, tx pgx.Tx, id, team, name string, value json.RawMessage, seen, by string) error {
	var school string
	if err := tx.QueryRow(ctx, `select name from app.school_info where id = $1 for update`, id).Scan(&school); err != nil {
		return err
	}
	var before json.RawMessage
	err := tx.QueryRow(ctx, `select value from app.school_info_sections where info_id = $1 and team = $2 and section = $3`, id, team, name).Scan(&before)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if Version(before) == Version(value) {
		return nil // somebody already made the same change
	}
	if Version(before) != seen {
		return ErrChanged
	}
	if _, err := tx.Exec(ctx, `insert into app.school_info_sections (info_id, team, section, value, source, updated_by) values ($1, $2, $3, $4, 'person', $5)
		on conflict (info_id, team, section) do update set value = excluded.value, source = 'person', updated_by = excluded.updated_by, updated_at = now()`,
		id, team, name, value, by); err != nil {
		return err
	}
	return audit.Log(ctx, tx, by, "school.info", "school_info:"+id, map[string]any{"school": school, "team": team, "section": name, "before": before, "after": value})
}

// Squeeze makes two spellings of a school's name the same: lower case, letters and digits only, without the words that
// every name has ("University", "of", "campus", 대학교). "KYUNGHEE (SEOUL) UNIVERSITY" and "Kyung Hee (Seoul)" both
// become "kyungheeseoul". app.schools.match_names holds every squeezed name a school goes by.
func Squeeze(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch w {
		case "university", "univ", "of", "the", "campus":
			continue
		}
		b.WriteString(strings.TrimSuffix(w, "대학교"))
	}
	return b.String()
}

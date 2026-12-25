package crm

// What the robots and screens go by for each school (internal/schoolinfo, app.school_info): the address, application
// links, interview, visa type, how tuition is paid and the D4 rounds. Staff edit it in the dashboard (modules/schools).

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// SeoulOffice is where D2 Mongolia students' papers are posted first: the Seoul office receives them and sends them on
// to the school (the owner, Dec 2026).
var SeoulOffice = orgset.Words(orgset.Def{Key: "office.seoul_address", Group: "office", Managers: true, Max: 500,
	Label: orgset.Text{MN: "Сөүлийн оффисын хаяг", EN: "Seoul office address", KO: "서울 사무소 주소"},
	Hint: orgset.Text{MN: "Монголоос явуулах бичиг баримт эхлээд энэ хаягаар очно. Сөүлийн баг хүлээн аваад сургууль руу илгээнэ.",
		EN: "Papers posted from Mongolia go to this address first. The Seoul team then sends them to the school.",
		KO: "몽골에서 보내는 서류는 먼저 이 주소로 도착합니다. 서울 팀이 받아서 학교로 보냅니다."}}, noSeoulAddress)

const noSeoulAddress = "Хаяг оруулаагүй байна"

// SeoulOfficeAddress is where papers from Mongolia go first; "" until someone has typed it in the settings.
func SeoulOfficeAddress(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (string, error) {
	v, err := SeoulOffice.Get(ctx, q)
	if v = strings.TrimSpace(v); v == noSeoulAddress {
		v = ""
	}
	return v, err
}

// SeoulPost: the line that says to post the papers to the Seoul office, for the shipping to-do.
func (x *robot) SeoulPost() (string, error) {
	to := ""
	if x.r.check == nil {
		var err error
		if to, err = SeoulOfficeAddress(x.r.ctx, x.r.m.d.DB); err != nil {
			return "", err
		}
	}
	if to == "" {
		return "• Эхлээд Сөүлийн оффис руу илгээнэ (хаягийг Тохиргоо → Дүрэм хэсэгт оруулаагүй байна)\n", nil
	}
	return "• Эхлээд Сөүлийн оффис руу илгээнэ: " + to + "\n", nil
}

// programDegree: the programmes of Bitrix24 list 61, grouped as the robots group them.
var programDegree = func() map[int]string {
	out := map[int]string{}
	for degree, ids := range map[string][]int{"bachelor": programBachelor, "master": programMaster, "college": programCollege, "doctor": programDoctor} {
		for _, id := range ids {
			out[id] = degree
		}
	}
	return out
}()

// Degree: the record's programme ("bachelor", …), "" when it has none.
func (x *robot) Degree(program string) string {
	for id := range programDegree { // asked by option, so the tests try each
		if x.Is(program, id) {
			return programDegree[id]
		}
	}
	return ""
}

func (r *bpRun) allSchools() ([]*schoolinfo.Info, error) {
	if r.schools == nil {
		all, err := schoolinfo.Load(r.ctx, r.m.d.DB)
		if err != nil {
			return nil, err
		}
		r.schools = all
	}
	return r.schools, nil
}

// School: the school one of these list fields holds; nil when none does, or we don't know it.
func (x *robot) School(codes ...string) (*schoolinfo.Info, error) {
	if x.r.check != nil {
		return x.r.check.school, nil
	}
	all, err := x.r.allSchools()
	if err != nil {
		return nil, err
	}
	for _, code := range codes {
		if x.Empty(code) {
			continue
		}
		id, _ := strconv.Atoi(x.Text(code))
		name := x.Printed(code)
		if isOtherOption(name) {
			name = x.Text(otherNameFor(code))
		}
		if s := schoolinfo.Find(all, id, name); s != nil {
			return s, nil
		}
	}
	return nil, nil //nolint:nilnil // no school is an answer
}

// UniSchool: the school of an option of ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ.
func (x *robot) UniSchool(code string) (*schoolinfo.Info, error) {
	if x.r.check != nil {
		return x.r.check.school, nil
	}
	all, err := x.r.allSchools()
	if err != nil {
		return nil, err
	}
	id, _ := strconv.Atoi(x.Text(code))
	if s := schoolinfo.FindUni(all, id); s != nil {
		return s, nil
	}
	return schoolinfo.Find(all, 0, x.Printed(code)), nil
}

// d4VisaClass: the option of Визний ангилал (SPA 1042) for a school's visa type.
var d4VisaClass = map[string]int{"code": visaCode, "group": visaTopInvite, "invite": visaInvite}

// defaultD4Visa puts the school's visa type on a new D4 item, so the papers e-mail at 2.1 goes out whoever runs the
// robots. An unreadable school page doesn't stop the item: staff can still choose the type.
func (m *Module) defaultD4Visa(ctx context.Context, p *Portal, fields map[string]any) {
	all, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		logWarn(ctx, "crm: school info not read", err)
		return
	}
	id, _ := strconv.Atoi(jsString(first(fields[d4sSchool])))
	s := schoolinfo.Find(all, id, m.printableIn(ctx, p, spD4, d4sSchool, fields[d4sSchool]))
	if class := d4VisaClass[s.Visa(schoolinfo.D4MN, schoolinfo.Any)]; class != 0 {
		fields[d4sVisaClass] = class
	}
}

/* ───────────── the steps of a Seoul application ───────────── */

// schoolOfKey: the school a Seoul application's key (schoolKey) means.
func (m *Module) schoolOfKey(ctx context.Context, portal *Portal, all []*schoolinfo.Info, key string) *schoolinfo.Info {
	element, typed, _ := strings.Cut(key, ":")
	id, _ := strconv.Atoi(element)
	name := m.schoolName(ctx, portal, spa(), rules.KR.SchoolField, element)
	if isOtherOption(name) || (typed != "" && strings.HasPrefix(name, "#")) {
		return schoolinfo.Find(all, 0, typed)
	}
	return schoolinfo.Find(all, id, name)
}

// prefsOf: the school's step order, and the steps it doesn't have for the degree.
func prefsOf(s schoolinfo.Steps, degree string) StepPrefs {
	out := StepPrefs{Order: schoolinfo.CleanOrder(s.Order), Skip: []string{}}
	for step, m := range map[string]map[string]string{"interview": s.Interview, "exam": s.Exam} {
		v := m[degree]
		if degree == "" || v == "" {
			v = m[schoolinfo.Any]
		}
		if v == "no" {
			out.Skip = append(out.Skip, step)
		}
	}
	slices.Sort(out.Skip)
	return out
}

// stepsFromPrefs is the old way round: what the dashboard kept per list element until Dec 2026.
func stepsFromPrefs(p StepPrefs) schoolinfo.Steps {
	out := schoolinfo.Steps{Order: p.Order}
	for _, k := range p.Skip {
		no := map[string]string{schoolinfo.Any: "no"}
		if k == "interview" {
			out.Interview = no
		} else {
			out.Exam = no
		}
	}
	return out
}

// savedPrefs: the step orders kept per list element before schools had their own page (app.crm_school_prefs). One is
// gone by until somebody edits that school's steps there.
func (m *Module) savedPrefs(ctx context.Context) (map[string]StepPrefs, error) {
	rows, err := m.d.DB.Query(ctx, `select school_key, steps from app.crm_school_prefs where steps is not null and steps <> 'null'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]StepPrefs{}
	for rows.Next() {
		var k string
		var raw json.RawMessage
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, err
		}
		out[k] = cleanPrefs(raw)
	}
	return out, rows.Err()
}

// SeoulSteps is a school's steps as the Seoul team's cards go by them: edited on its page, else kept from before.
func (m *Module) SeoulSteps(ctx context.Context, all []*schoolinfo.Info, s *schoolinfo.Info) (schoolinfo.Steps, error) {
	steps := s.Steps(schoolinfo.D2)
	if s.Meta(schoolinfo.D2, "steps").Source == "person" {
		return steps, nil
	}
	saved, err := m.savedPrefs(ctx)
	if err != nil || len(saved) == 0 {
		return steps, err
	}
	portal := m.portalNow(ctx, false).Portal
	for _, key := range sortedKeys(saved) {
		if m.schoolOfKey(ctx, portal, all, key) == s {
			return mergeSteps(steps, saved[key]), nil
		}
	}
	return steps, nil
}

// mergeSteps lays a saved order and its left-out steps over what we know of the school's interviews.
func mergeSteps(s schoolinfo.Steps, saved StepPrefs) schoolinfo.Steps {
	old := stepsFromPrefs(saved)
	s.Order = old.Order
	if old.Interview != nil {
		s.Interview = old.Interview
	}
	if old.Exam != nil {
		s.Exam = old.Exam
	}
	return s
}

// stepPrefs: the steps of Seoul applications, by school key and degree ("<key>|<degree>").
func (m *Module) stepPrefs(ctx context.Context, portal *Portal, keys []string) (map[string]StepPrefs, error) {
	out := map[string]StepPrefs{}
	if len(keys) == 0 {
		return out, nil
	}
	all, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	saved, err := m.savedPrefs(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		key, degree := k, ""
		if i := strings.LastIndex(k, "|"); i >= 0 {
			key, degree = k[:i], k[i+1:]
		}
		s := m.schoolOfKey(ctx, portal, all, key)
		steps := schoolinfo.Steps{}
		if s != nil {
			steps = s.Steps(schoolinfo.D2)
		}
		if old, ok := saved[key]; ok && (s == nil || s.Meta(schoolinfo.D2, "steps").Source != "person") {
			steps = mergeSteps(steps, old)
		}
		out[k] = prefsOf(steps, degree)
	}
	return out, nil
}

// prefsKey: a Seoul application's key in stepPrefs.
func prefsKey(values map[string]any) string {
	k := schoolKey(values)
	if k == "" {
		return ""
	}
	id, _ := strconv.Atoi(jsString(first(values[f1050Program])))
	return k + "|" + programDegree[id]
}

// D4RoundRows: the dates each D4 round has in Bitrix24's ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ (SPA 1056, our copy), by the round's
// key and schoolinfo.RoundDates.
func (m *Module) D4RoundRows(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := m.d.DB.Query(ctx, `select fields->>$2, fields from app.crm_records where entity_type_id = $1 and deleted_at is null and coalesce(fields->>$2, '') <> ''`, d4sInfoEntity, d4sInfoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]string{}
	for rows.Next() {
		var key string
		var fields map[string]any
		if err := rows.Scan(&key, &fields); err != nil {
			return nil, err
		}
		dates := map[string]string{}
		for _, d := range d4sDeadlines {
			if v := jsString(first(fields[d[1]])); len(v) >= 10 {
				dates[d[2]] = v[:10]
			}
		}
		out[key] = dates
	}
	return out, rows.Err()
}

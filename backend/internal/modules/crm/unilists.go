package crm

// University lists (/admin/v1/crm/uni-lists): every application of an intake, per university, as management kept them
// in a spreadsheet. A student in Bitrix24 comes from their university items (1046 D2 Mongolia, 1050 D2 Seoul), one row
// per university; a student who isn't in Bitrix24 (Vietnam, Myanmar) from app.uni_students (unilists_own.go). What the
// stages and fields already say is shown and locked; the blanks are filled in here, in app.uni_answers.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// uniFields are the columns a row can carry, with their choices (nil = free text).
var uniFields = map[string][]string{
	"nameKo": nil, "degree": {"bachelor", "master", "doctor", "college", "language"}, "round": {"1", "2", "3", "4", "5"},
	"major": nil, "major2": nil, "entry": {"new", "transfer"}, "visaType": nil, "topik": nil, "ielts": nil, "cert": nil, "ownTest": {"passed", "failed"}, "examNo": nil,
	"result": {"accepted", "rejected"}, "scholarship": nil, "enrol": {"yes", "no"}, "enrolMajor": nil, "reason": nil,
	"visa": {"approved", "refused", "pending"}, "final": {"yes", "no", "left"}, "note": nil,
}

type uniConsultant struct {
	ID   string `json:"id"` // "b:<Bitrix24 user>" or "a:<account>"; "" when only the spreadsheet's name is known
	Name string `json:"name"`
}

type uniRow struct {
	Key          string            `json:"key"` // "1050-123" (item) or "own-7" (app.uni_applications)
	EntityTypeID int               `json:"entityTypeId"`
	ItemID       int64             `json:"itemId"`
	StageID      string            `json:"stageId"`
	StudentID    int64             `json:"studentId"` // app.uni_students, 0 for a Bitrix24 student
	Name         string            `json:"name"`
	Gender       string            `json:"gender"`
	BirthDate    string            `json:"birthDate"`
	Nationality  string            `json:"nationality"`
	HasPassport  bool              `json:"hasPassport"`
	School       string            `json:"school"`
	Intake       string            `json:"intake"` // "2027-spring", "" when nobody filled it in
	Consultant   uniConsultant     `json:"consultant"`
	Values       map[string]string `json:"values"`
	Locked       []string          `json:"locked"`    // columns Bitrix24 answers
	Corrected    []string          `json:"corrected"` // of those, the ones a manager answered differently here
	Missing      []string          `json:"missing"`   // columns someone still has to fill in
	Mine         bool              `json:"mine"`
	CanEdit      bool              `json:"canEdit"`

	person string // one student across their rows
	refs   []RecordRef
	items  []int64
	// examItem: the Seoul application item whose admissions details hold the exam number, 0 for the others.
	examItem int64
	dealID   int64
	// at: when the application last moved or was answered; visaAt: the visa's own date, when the card has it.
	at, visaAt time.Time
}

// uniAccess: what a person may do with the lists. The D2 teams work on them (consultants on their own students),
// general management and accounting read them all.
type uniAccess struct{ Read, All, Add bool }

func uniAccessOf(p Persona) uniAccess {
	if p.Role == RoleAdmin {
		return uniAccess{true, true, true}
	}
	var a uniAccess
	for _, t := range p.Teams {
		switch t {
		case "d2mn", "d2kr":
			a.Read, a.Add = true, true
			a.All = a.All || p.Role == RoleManager
		case "mgmt", "acc_mn", "acc_kr":
			a.Read, a.All = true, true
		}
	}
	return a
}

/* ───────────── what a Bitrix24 application says ───────────── */

const (
	uniMNPassed  = "UF_CRM_11_1788692381632" //nolint:gosec // a field code. 1813 yes, 1815 no
	uniMNVisa    = "UF_CRM_11_1792017834774" // 2605 yes, 2607 no
	uniKRResult  = "UF_CRM_13_1791991306425" // 2333 yes, 2335 no
	uniKREnroled = "UF_CRM_13_1792000467223" // 2443 yes, 2445 no
	uniKRReason  = "UF_CRM_13_1792001051030"
	uniDealYear  = "UF_CRM_1785654583"
	uniDealTerm  = "UF_CRM_1785654620"
	uniDealTopik = "UF_CRM_1795355454"
	uniDealIelts = "UF_CRM_1795355675"
	uniDealLang  = "UF_CRM_1779951046"
	uniDealLevel = "UF_CRM_1779951119"
	uniVisaDate  = "UF_CRM_11_1792214877851"
	uniGender    = "UF_CRM_1788404690" // 1759 male, 1761 female
	uniPassport  = "UF_CRM_1779882735" //nolint:gosec // a field code; sealed apart (secrets.go)
)

// uniSpa: the descriptive fields of each university process.
var uniSpa = map[int]struct{ year, term, program, major, lang string }{
	spD2MN: {"UF_CRM_11_1785659473", "UF_CRM_11_1785659504", "UF_CRM_11_1788612375", "UF_CRM_11_1789723086", "UF_CRM_11_1785658958"},
	spD2KR: {"UF_CRM_13_1788959711", "UF_CRM_13_1786430257", "UF_CRM_13_1788612651", "UF_CRM_13_1789723148", "UF_CRM_13_1786430284"},
}

// uniOutcome is what the stages of one application (all its items) and their fields say about how it went.
func uniOutcome(et int, items []item) map[string]string {
	out := map[string]string{}
	set := func(k, v string) { out[k] = v }
	has := map[string]bool{}
	val := func(code string) string {
		for _, it := range items {
			if v := jsString(first(it[code])); v != "" && v != "0" {
				return v
			}
		}
		return ""
	}
	for _, it := range items {
		has[str(it["stageId"])] = true
	}
	hasAny := func(ids ...string) bool { return slices.ContainsFunc(ids, func(s string) bool { return has[s] }) }
	pipe := func(p string) bool {
		for s := range has {
			if strings.HasPrefix(s, p+":") {
				return true
			}
		}
		return false
	}
	switch et {
	case spD2MN:
		s, v := "DT1046_25:", "DT1046_31:"
		switch {
		case hasAny(s+"FAIL") && !pipe("DT1046_31"):
			set("result", "rejected")
		case pipe("DT1046_31") || hasAny(s+"SUCCESS", s+"UC_1NFBPZ", s+"UC_N5RWDO", s+"UC_BKCXGD", s+"UC_3V444Z") || val(uniMNPassed) == "1813":
			set("result", "accepted")
		case val(uniMNPassed) == "1815":
			set("result", "rejected")
		}
		switch {
		case pipe("DT1046_31") || hasAny(s+"SUCCESS"):
			set("enrol", "yes")
		case hasAny(s + "UC_4RXEOX"):
			set("enrol", "no")
		}
		switch {
		case hasAny(v + "FAIL"):
			set("visa", "refused")
			set("final", "no")
		case hasAny(v+"PREPARATION", v+"UC_1U747V", v+"SUCCESS"):
			set("visa", "approved")
		case hasAny(v + "UC_N7DNTQ"):
			set("visa", "pending")
		case pipe("DT1046_31") && val(uniMNVisa) == "2605":
			set("visa", "approved")
		case pipe("DT1046_31") && val(uniMNVisa) == "2607":
			set("visa", "refused")
		}
		if hasAny(v + "SUCCESS") {
			set("final", "yes")
		}
	case spD2KR:
		s, v := "DT1050_27:", "DT1050_35:"
		switch {
		case hasAny(s+"FAIL") && !pipe("DT1050_35"):
			set("result", "rejected")
		case pipe("DT1050_35") || hasAny(s+"SUCCESS", s+"UC_ME3XE2") || val(uniKRResult) == "2333":
			set("result", "accepted")
		case val(uniKRResult) == "2335":
			set("result", "rejected")
		}
		enrolled := val(uniKREnroled)
		switch {
		case hasAny(v+"FAIL") || hasAny(s+"UC_OW1CBD", s+"UC_9RTVKX", "DT1050_33:FAIL") && !pipe("DT1050_35") || enrolled == "2445":
			set("enrol", "no")
		case pipe("DT1050_35") || hasAny(s+"SUCCESS"):
			set("enrol", "yes")
		}
		switch {
		case hasAny(v + "SUCCESS"):
			set("visa", "approved")
		case hasAny(v + "CLIENT"):
			set("visa", "pending")
		}
		switch {
		case enrolled == "2443" || hasAny(v+"SUCCESS"):
			set("final", "yes")
		case enrolled == "2445" || hasAny(v+"FAIL"):
			set("final", "no")
		}
		if out["result"] == "rejected" { // the school said no: nothing to decide
			delete(out, "enrol")
		}
	}
	return out
}

func uniDegree(program string) string {
	p := strings.ToLower(program)
	for _, x := range [][2]string{{"бакалавр", "bachelor"}, {"магистр", "master"}, {"доктор", "doctor"}, {"коллеж", "college"}, {"хэл", "language"}} {
		if strings.Contains(p, x[0]) {
			return x[1]
		}
	}
	return ""
}

// uniIntake joins the year and season lists' names ("2027", "Хавар") into "2027-spring"; "" when either is missing.
func uniIntake(year, season string) string {
	year = strings.TrimSpace(year)
	if n, err := strconv.Atoi(year); err != nil || n < 2000 || n > 2100 {
		return ""
	}
	switch s := strings.ToLower(season); {
	case strings.Contains(s, "хавар"):
		return year + "-spring"
	case strings.Contains(s, "намар"):
		return year + "-fall"
	}
	return ""
}

// uniStart: the day an intake's classes begin in Korea.
func uniStart(intake string) (time.Time, bool) {
	y, s, ok := strings.Cut(intake, "-")
	n, err := strconv.Atoi(y)
	if !ok || err != nil {
		return time.Time{}, false
	}
	month := time.March
	if s == "fall" {
		month = time.September
	}
	return time.Date(n, month, 1, 0, 0, 0, 0, feeZone), true
}

func uniSchoolKey(name string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(shortSchool(name), isJSSpace), " "))
}

const uniMax = 20000

// uniCRM reads every Bitrix24 application, not limited to anyone (uniRows does that).
func (m *Module) uniCRM(ctx context.Context) ([]uniRow, error) {
	cacheKey := "uni-lists|" + m.lists.versions([]int{2, 3, spD2MN, spD2KR})
	pipes := [][2]int{{spD2MN, 25}, {spD2MN, 31}, {spD2KR, 27}, {spD2KR, 33}, {spD2KR, 35}}
	keep := !m.copy.Copied(ctx, pipes)
	if v, ok := m.lists.get(cacheKey); ok && keep {
		return cloneUniRows(v.([]uniRow)), nil
	}
	portal := m.portalNow(ctx, false).Portal
	byKey := map[string]item{}
	var rows []*Row
	for et, cats := range map[int][]int{spD2MN: {25, 31}, spD2KR: {27, 33, 35}} {
		f := uniSpa[et]
		sel := append(slices.Clone(baseSelect), f.year, f.term, f.program, f.major, f.lang)
		if et == spD2MN {
			sel = append(sel, uniMNPassed, uniMNVisa, uniVisaDate)
		} else {
			sel = append(sel, uniKRResult, uniKREnroled, uniKRReason)
		}
		for code, other := range rules.Schools.OtherName[strconv.Itoa(et)] {
			sel = append(sel, code, other)
		}
		for _, code := range spaMajors[et] {
			if code != f.major {
				sel = append(sel, code)
			}
		}
		items, err := m.listItems(ctx, et, map[string]any{"@categoryId": cats}, sel, map[string]string{"id": "ASC"}, uniMax)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			// A school swapped for another before it was sent isn't an application.
			if num(it["id"]) == 0 || num(it["contactId"]) == 0 || str(it["stageId"]) == "DT1050_27:UC_OLUV5K" {
				continue
			}
			key := fmt.Sprintf("%d-%d", et, num(it["id"]))
			if byKey[key] != nil {
				continue
			}
			byKey[key] = it
			rows = append(rows, &Row{Key: key, EntityTypeID: et, ID: num(it["id"]), StageID: str(it["stageId"]),
				ContactID: nullable(num(it["contactId"])), ParentID2: nullable(num(it["parentId2"]))})
		}
	}
	if err := m.attachContacts(ctx, rows, []string{"BIRTHDATE", uniGender}); err != nil {
		return nil, err
	}
	if err := m.attachDeals(ctx, rows); err != nil {
		return nil, err
	}
	deals, owns, err := m.uniDeals(ctx, rows)
	if err != nil {
		return nil, err
	}

	// One application: the contact's items for one school and intake, two when they applied there twice (twice.go). An
	// item without an intake belongs with the others.
	type group struct {
		et            int
		contact, deal int64
		c             *RowContact
		school        string
		items         []item
		intakes       []string
	}
	groups := map[string]*group{}
	var order []string
	name := func(et int, code string, v any) string {
		if isEmpty(first(v), "") || jsString(first(v)) == "0" {
			return ""
		}
		if n := m.schoolName(ctx, portal, et, code, first(v)); !strings.HasPrefix(n, "#") {
			return n
		}
		return ""
	}
	for _, r := range rows {
		it := byKey[r.Key]
		school := deref(m.itemSchoolName(ctx, portal, r.EntityTypeID, it))
		k := fmt.Sprintf("%d|%d|%s", r.EntityTypeID, *r.ContactID, uniSchoolKey(school))
		f := uniSpa[r.EntityTypeID]
		intake := uniIntake(name(r.EntityTypeID, f.year, it[f.year]), name(r.EntityTypeID, f.term, it[f.term]))
		it["_intake"], it["_deal"] = intake, r.DealID
		g := groups[k]
		if g == nil {
			g = &group{et: r.EntityTypeID, contact: *r.ContactID, c: r.Contact, school: school}
			groups[k] = g
			order = append(order, k)
		}
		g.deal = max(g.deal, r.DealID)
		g.items = append(g.items, it)
		if intake != "" && !slices.Contains(g.intakes, intake) {
			g.intakes = append(g.intakes, intake)
		}
	}
	adm, err := m.uniAdmissions(ctx)
	if err != nil {
		return nil, err
	}
	passports, err := m.uniPassportHolders(ctx)
	if err != nil {
		return nil, err
	}

	var out []uniRow
	for _, k := range order {
		g := groups[k]
		if len(g.intakes) == 0 {
			deal := deals[g.deal]
			g.intakes = []string{uniIntake(name(2, uniDealYear, deal[uniDealYear]), name(2, uniDealTerm, deal[uniDealTerm]))}
		}
		slices.Sort(g.intakes)
		for n, intake := range g.intakes {
			var items []item
			for _, it := range g.items {
				if own := it["_intake"]; own == intake || (own == "" && n == len(g.intakes)-1) {
					items = append(items, it)
				}
			}
			lines := splitTwice(items, func(it item) applying { a, _ := applyingOf(g.et, it); return a },
				func(it item) bool { c := num(it["categoryId"]); return c == 25 || c == 27 },
				func(it item) bool { return strings.HasSuffix(str(it["stageId"]), ":SUCCESS") })
			for _, line := range lines {
				from, slot := g.deal, 0
				if len(lines) > 1 { // each may be of its own contract, and is of its own choice
					from = 0
					for _, it := range line {
						from = max(from, it["_deal"].(int64))
						if a, _ := applyingOf(g.et, it); slot == 0 {
							slot = a.slot
						}
					}
					if from == 0 {
						from = g.deal
					}
				}
				row := m.uniCRMRow(ctx, portal, g.et, g.contact, g.c, g.school, intake, slot, line, deals[from], owns[from], adm, passports, name)
				row.dealID = from
				out = append(out, row)
			}
		}
	}
	if keep {
		m.lists.put(cacheKey, cloneUniRows(out))
	}
	return out, nil
}

func cloneUniRows(in []uniRow) []uniRow {
	out := make([]uniRow, len(in))
	for i, r := range in {
		v := make(map[string]string, len(r.Values))
		for k, x := range r.Values {
			v[k] = x
		}
		r.Values, r.Locked = v, slices.Clone(r.Locked)
		out[i] = r
	}
	return out
}

// uniDeals reads the rows' deals (intake, languages, chosen schools) and the teams' own columns on them.
func (m *Module) uniDeals(ctx context.Context, rows []*Row) (map[int64]item, map[int64]map[string]string, error) {
	seen := map[int64]bool{}
	var ids []int64
	for _, r := range rows {
		if r.DealID != 0 && !seen[r.DealID] {
			seen[r.DealID] = true
			ids = append(ids, r.DealID)
		}
	}
	fields := []string{uniDealYear, uniDealTerm, uniDealTopik, uniDealIelts, uniDealLang, uniDealLevel}
	for _, s := range rules.KR.Slots {
		fields = append(fields, s.School, s.Other, s.Major)
	}
	deals, err := m.dealsByID(ctx, ids, fields)
	if err != nil {
		return nil, nil, err
	}
	owns, err := ownValues(ctx, m.d.DB, ids)
	return deals, owns, err
}

// uniCRMRow: slot is which of the student's choices the row is, when they applied to the school twice (0 = any).
func (m *Module) uniCRMRow(ctx context.Context, portal *Portal, et int, contact int64, c *RowContact, school, intake string, slot int, items []item, deal item,
	own map[string]string, adm map[int64]map[string]any, passports map[string]bool, name func(int, string, any) string) uniRow {
	r := uniRow{EntityTypeID: et, School: school, Intake: intake, Nationality: "MN", person: fmt.Sprintf("c%d", contact), Values: map[string]string{}}
	if c != nil {
		r.Name = c.Name
		if b := str(c.Values["BIRTHDATE"]); len(b) >= 10 {
			r.BirthDate = b[:10]
		}
		r.Gender = map[string]string{"1759": "m", "1761": "f"}[jsString(first(c.Values[uniGender]))]
	}
	r.HasPassport = passports[fmt.Sprintf("3/%d", contact)]
	// The row is kept under its first item, which stays when robots copy it to the next pipeline. It opens on, and
	// belongs to whoever holds, the furthest one.
	var places []spaItem
	byID := map[int64]item{}
	for _, it := range items {
		id := num(it["id"])
		byID[id] = it
		r.items = append(r.items, id)
		r.refs = append(r.refs, refOf(et, it))
		if num(it["categoryId"]) == 27 && (r.examItem == 0 || id < r.examItem) {
			r.examItem = id
		}
		if t, err := time.Parse(time.RFC3339, str(it["movedTime"])); err == nil && t.After(r.at) {
			r.at = t
		}
		if d := str(it[uniVisaDate]); len(d) >= 10 {
			if t, err := time.ParseInLocation("2006-01-02", d[:10], feeZone); err == nil {
				r.visaAt = t.Add(12 * time.Hour)
			}
		}
		place, _ := SPAStepOf(str(it["stageId"]))
		places = append(places, spaItem{et: et, id: id, stage: str(it["stageId"]), movedAt: str(it["movedTime"]), place: place})
	}
	slices.Sort(r.items)
	r.Key = fmt.Sprintf("%d-%d", et, r.items[0])
	_, lead, _ := strings.Cut(toApplication(places).Key, ":")
	r.ItemID, _ = strconv.ParseInt(lead, 10, 64)
	at := byID[r.ItemID]
	r.StageID = str(at["stageId"])
	if a := num(at["assignedById"]); a != 0 {
		r.Consultant.ID = fmt.Sprintf("b:%d", a)
	}

	set := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" && r.Values[k] == "" {
			r.Values[k] = v
			r.Locked = append(r.Locked, k)
		}
	}
	option := func(code string) string {
		id := jsString(first(deal[code]))
		if f := portal.Fields["2"][code]; f != nil {
			for _, o := range f.Items {
				if o.ID == id {
					return o.Value
				}
			}
		}
		return ""
	}
	for k, v := range uniOutcome(et, items) {
		set(k, v)
	}
	f := uniSpa[et]
	for _, it := range items {
		set("degree", uniDegree(name(et, f.program, it[f.program])))
		if _, major := applyingOf(et, it); major != "" {
			set("major", major)
		} else if slot == 0 {
			set("major", jsString(it[f.major]))
		}
		if et == spD2KR && r.Values["enrol"] == "no" {
			if d := portal.Fields[strconv.Itoa(et)][uniKRReason]; d != nil {
				for _, o := range d.Items {
					if o.ID == jsString(first(it[uniKRReason])) {
						set("reason", o.Value)
					}
				}
			}
		}
	}
	for _, id := range r.items {
		a := adm[id]
		if a == nil || et != spD2KR {
			continue
		}
		set("nameKo", jsString(a["nameKorean"]))
		if r.Values["examNo"] == "" { // not locked: the list and the card write the same number
			r.Values["examNo"] = strings.TrimSpace(jsString(a["applicationNo"]))
		}
		set("visaType", jsString(a["visaType"]))
		set("topik", jsString(a["topikLevel"]))
		set("ielts", jsString(a["englishTest"]))
		if latin := joinNonEmpty(jsString(a["lastNameLatin"]), jsString(a["firstNameLatin"])); latin != "" {
			r.Name = latin
		}
		if n := jsString(a["nationality"]); n != "" {
			r.Nationality = uniNation(n)
		}
		r.HasPassport = r.HasPassport || passports[fmt.Sprintf("%d/%d", et, id)]
	}
	set("topik", option(uniDealTopik))
	set("ielts", option(uniDealIelts))
	for _, it := range items {
		set("topik", jsString(it[f.lang]))
	}
	set("cert", joinNonEmpty(jsString(deal[uniDealLang]), option(uniDealLevel)))
	set("entry", own["OWN_ENTRY"])
	for _, s := range rules.KR.Slots {
		if slot != 0 && s.N != slot { // the round and major of the other application
			continue
		}
		n := name(2, s.School, deal[s.School])
		if isOtherOption(n) {
			n = jsString(deal[s.Other])
		}
		if n != "" && uniSchoolKey(n) == uniSchoolKey(school) {
			set("round", own[fmt.Sprintf("OWN_ROUND_%d", s.N)])
			set("major", jsString(deal[s.Major]))
		}
	}
	return r
}

// uniAdmissions: the admissions details typed for each Seoul university item (not the sealed numbers).
func (m *Module) uniAdmissions(ctx context.Context) (map[int64]map[string]any, error) {
	rows, err := m.d.DB.Query(ctx, `select item_id, value from app.crm_extras where entity_type_id = $1 and key = 'admissions'`, spD2KR)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]map[string]any{}
	for rows.Next() {
		var id int64
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var v map[string]any
		if json.Unmarshal(raw, &v) == nil && v != nil {
			out[id] = v
		}
	}
	return out, rows.Err()
}

// uniPassportHolders: which contacts ("3/<id>") and Seoul items ("1050/<id>") have a passport number with us.
func (m *Module) uniPassportHolders(ctx context.Context) (map[string]bool, error) {
	list, err := m.uniPassports(ctx, nil)
	out := make(map[string]bool, len(list))
	for k := range list {
		out[k] = true
	}
	return out, err
}

// uniPassports opens the passport numbers of the Bitrix24 students: all of them, or those whose key is in only.
func (m *Module) uniPassports(ctx context.Context, only map[string]bool) (map[string]string, error) {
	out := map[string]string{}
	box, err := m.secretsBox()
	if err != nil {
		return nil, err
	}
	if box != nil {
		rows, err := m.d.DB.Query(ctx, `select entity_type_id, id, sealed, true from app.crm_secrets where entity_type_id = 3 and field = $1
			union all select entity_type_id, item_id, sealed, false from app.crm_extras_sealed where entity_type_id = $2`, uniPassport, spD2KR)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var et int
			var id int64
			var sealed []byte
			var secret bool
			if err := rows.Scan(&et, &id, &sealed, &secret); err != nil {
				return nil, err
			}
			key := fmt.Sprintf("%d/%d", et, id)
			if only != nil && !only[key] {
				continue
			}
			ad := adAdmissions(et, id)
			if secret {
				ad = SecretAD(et, id, uniPassport)
			}
			plain, err := box.Open(sealed, ad)
			if err != nil { // sealed with another key: as if we had none
				continue
			}
			var v any
			if json.Unmarshal(plain, &v) != nil {
				continue
			}
			if o, ok := v.(map[string]any); ok {
				v = o["passportNo"]
			}
			if s := uniPassportNo(jsString(v)); s != "" {
				out[key] = s
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return out, nil
	}
	// Without the key the admissions details keep the number themselves (putAdmissions).
	adm, err := m.uniAdmissions(ctx)
	if err != nil {
		return nil, err
	}
	for id, a := range adm {
		key := fmt.Sprintf("%d/%d", spD2KR, id)
		if s := uniPassportNo(jsString(a["passportNo"])); s != "" && (only == nil || only[key]) {
			out[key] = s
		}
	}
	return out, nil
}

// uniPassportNo: a passport number without spaces and dashes, in capitals.
func uniPassportNo(s string) string {
	return cut(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, strings.ToUpper(s)), 20)
}

/* ───────────── the rows a person sees ───────────── */

type uniAnswer struct {
	value string
	at    time.Time
	over  bool // a manager's correction of what the card says
}

func uniAnswers(ctx context.Context, q rowsQuery) (map[string]map[string]uniAnswer, error) {
	rows, err := q.Query(ctx, `select subject, field, value, updated_at, over from app.uni_answers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]uniAnswer{}
	for rows.Next() {
		var s, f string
		var v uniAnswer
		if err := rows.Scan(&s, &f, &v.value, &v.at, &v.over); err != nil {
			return nil, err
		}
		if out[s] == nil {
			out[s] = map[string]uniAnswer{}
		}
		out[s][f] = v
	}
	return out, rows.Err()
}

// uniAll is every application, with the answers typed here; nothing is limited to anyone yet.
func (m *Module) uniAll(ctx context.Context) ([]uniRow, error) {
	rows, err := m.uniCRM(ctx)
	if err != nil {
		return nil, bitrixUnavailable(err)
	}
	own, err := m.uniOwnRows(ctx)
	if err != nil {
		return nil, err
	}
	rows = append(rows, own...)
	answers, err := uniAnswers(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		r := &rows[i]
		subjects := []string{strings.Replace("crm:"+r.Key, "-", ":", 1)}
		if r.StudentID != 0 {
			subjects = []string{strings.Replace(r.Key, "-", ":", 1)}
		}
		for _, id := range r.items { // whichever item the answer was first given on
			subjects = append(subjects, fmt.Sprintf("crm:%d:%d", r.EntityTypeID, id))
		}
		for _, s := range subjects {
			for f, v := range answers[s] {
				if v.over && !slices.Contains(r.Corrected, f) {
					r.Corrected = append(r.Corrected, f)
					r.Values[f] = ""
				}
				if r.Values[f] == "" {
					r.Values[f] = v.value
					if v.at.After(r.at) && slices.Contains([]string{"result", "enrol", "visa"}, f) {
						r.at = v.at
					}
				}
			}
		}
	}
	// Someone who chose another university, or their other application at this one: that is the reason, so nobody has
	// to type it.
	chosen := map[string]uniRow{}
	for _, r := range rows {
		if r.Values["enrol"] == "yes" {
			chosen[r.person+"|"+r.Intake] = r
		}
	}
	now := time.Now()
	for i := range rows {
		r := &rows[i]
		c := chosen[r.person+"|"+r.Intake]
		here := uniSchoolKey(c.School) == uniSchoolKey(r.School)
		// The same school in the other team's process is the same application.
		if c.Key != "" && c.Key != r.Key && (!here || c.EntityTypeID == r.EntityTypeID) {
			to := c.School
			if here {
				to = uniLine(c)
			}
			if r.Values["result"] == "accepted" && r.Values["enrol"] == "" {
				r.Values["enrol"] = "no"
			}
			if r.Values["enrol"] == "no" && r.Values["reason"] == "" {
				r.Values["reason"] = "→ " + to
			}
		}
		r.Missing = uniMissing(*r, now)
	}
	return rows, nil
}

// uniLine names one of two applications at the same university by what tells it apart.
func uniLine(r uniRow) string {
	if n := r.Values["round"]; n != "" {
		return joinNonEmpty(r.School+", "+n+"-р ээлж", r.Values["major"])
	}
	return joinNonEmpty(r.School, r.Values["major"])
}

// uniMissing: what someone still has to answer on a row.
func uniMissing(r uniRow, now time.Time) []string {
	out := []string{}
	need := func(k string, when bool) {
		if when && r.Values[k] == "" {
			out = append(out, k)
		}
	}
	start, ok := uniStart(r.Intake)
	begun := ok && now.After(start)
	v := r.Values
	need("examNo", v["result"] != "" && v["result"] != "rejected")
	need("result", begun && v["enrol"] == "")
	need("enrol", v["result"] == "accepted")
	need("reason", v["result"] == "accepted" && v["enrol"] == "no")
	need("final", begun && v["enrol"] == "yes")
	return out
}

// uniRows is what this person may see: consultants their own students.
func (m *Module) uniRows(ctx context.Context) ([]uniRow, uniAccess, error) {
	persona, actual := personaFrom(ctx), actualFrom(ctx)
	acc := uniAccessOf(persona)
	if !acc.Read {
		return nil, acc, httpx.ErrForbidden
	}
	all, err := m.uniAll(ctx)
	if err != nil {
		return nil, acc, err
	}
	names := map[string]string{}
	if users, err := m.bitrixUsers(ctx); err == nil {
		for _, u := range users {
			names[fmt.Sprintf("b:%d", u.ID)] = u.Name
		}
	}
	mine := []string{}
	if persona.BitrixUserID != nil {
		mine = append(mine, fmt.Sprintf("b:%d", *persona.BitrixUserID))
	}
	if persona.ViewAs == nil {
		mine = append(mine, "a:"+actual.AccountID)
	}
	immigration := slices.Contains(SensitiveGroupsFor(persona), "immigration")
	out := []uniRow{}
	for _, r := range all {
		r.Mine = r.Consultant.ID != "" && slices.Contains(mine, r.Consultant.ID)
		if r.StudentID != 0 {
			if !acc.All && !r.Mine {
				continue
			}
			r.CanEdit = acc.Add && (acc.All || r.Mine)
		} else {
			if !acc.All && !slices.ContainsFunc(r.refs, func(x RecordRef) bool { return CanRead(persona, x) }) {
				continue
			}
			r.CanEdit = slices.ContainsFunc(r.refs, func(x RecordRef) bool { return CanEdit(persona, x) }) && acc.Add
		}
		if n := names[r.Consultant.ID]; n != "" {
			r.Consultant.Name = n
		}
		if r.Consultant.Name == "" && r.Consultant.ID != "" {
			r.Consultant.Name = "#" + r.Consultant.ID[2:]
		}
		if !immigration {
			delete(r.Values, "visaType")
			r.Locked = append(r.Locked, "visaType")
		}
		r.CanEdit = r.CanEdit && actual.AppRole != auth.RoleViewer
		if r.Locked == nil {
			r.Locked = []string{}
		}
		if r.Corrected == nil {
			r.Corrected = []string{}
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b uniRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, acc, nil
}

type uniIntakeCount struct {
	Key      string `json:"key"`
	Students int    `json:"students"`
}

type uniSheet struct {
	School   string    `json:"school"`
	Students int       `json:"students"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

type uniStaff struct {
	ID   string `json:"id"` // account
	Name string `json:"name"`
}

// GET /admin/v1/crm/uni-lists?intake=2027-spring (none = the intake that starts next)
func (m *Module) uniLists(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	rows, acc, err := m.uniRows(ctx)
	if err != nil {
		return err
	}
	count := map[string]int{}
	for _, x := range rows {
		count[x.Intake]++
	}
	intakes := []uniIntakeCount{}
	for k, n := range count {
		intakes = append(intakes, uniIntakeCount{k, n})
	}
	slices.SortFunc(intakes, func(a, b uniIntakeCount) int { return strings.Compare(uniOrder(b.Key), uniOrder(a.Key)) })
	intake := r.URL.Query().Get("intake")
	if !r.URL.Query().Has("intake") {
		intake = uniDefault(intakes, time.Now())
	}
	list := []uniRow{}
	for _, x := range rows {
		if x.Intake == intake {
			list = append(list, x)
		}
	}
	sheets, err := m.uniSheets(ctx, intake)
	if err != nil {
		return err
	}
	staff := []uniStaff{}
	if acc.Add {
		if staff, err = m.uniStaff(ctx); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"intakes": intakes, "intake": intake, "rows": list, "sheets": sheets, "schools": m.uniSchools(ctx, rows),
		"staff": staff, "all": acc.All, "canAdd": acc.Add && actualFrom(ctx).AppRole != auth.RoleViewer,
		"canImport": acc.Add && acc.All && actualFrom(ctx).AppRole != auth.RoleViewer})
}

// uniOrder sorts intakes by time: spring before fall of the same year, "no intake" last in a newest-first list.
func uniOrder(k string) string {
	return strings.NewReplacer("spring", "1", "fall", "2").Replace(k)
}

// uniDefault: the intake that starts next, still open two months after it began; else the newest.
func uniDefault(list []uniIntakeCount, now time.Time) string {
	best := ""
	for _, x := range list { // newest first
		start, ok := uniStart(x.Key)
		if !ok {
			continue
		}
		if best == "" || start.After(now.AddDate(0, -2, 0)) {
			best = x.Key
		}
	}
	return best
}

// uniSchools: the universities to choose from: Bitrix24's lists and every one already in use.
func (m *Module) uniSchools(ctx context.Context, rows []uniRow) []string {
	seen := map[string]string{}
	add := func(n string) {
		if k := uniSchoolKey(n); k != "" && seen[k] == "" && !isOtherOption(n) {
			seen[k] = shortSchool(n)
		}
	}
	portal := m.portalNow(ctx, false).Portal
	for et, codes := range rules.Schools.Fields {
		if et != "1046" && et != "1050" {
			continue
		}
		for _, code := range codes {
			if d := portal.Fields[et][code]; d != nil && d.IblockID != 0 {
				opts, _ := m.listOptions(ctx, d.IblockID)
				for _, o := range opts {
					add(o.Value)
				}
			}
		}
	}
	for _, r := range rows {
		add(r.School)
	}
	out := make([]string, 0, len(seen))
	for _, n := range seen {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (m *Module) uniSheets(ctx context.Context, intake string) ([]uniSheet, error) {
	rows, err := m.d.DB.Query(ctx, `select distinct on (lower(s.school)) s.school, s.students, coalesce(nullif(f.display_name, ''), split_part(a.email, '@', 1), ''), s.created_at
		from app.uni_sheets s left join app.accounts a on a.id = s.created_by left join app.staff_members f on f.account_id = s.created_by
		where s.intake = $1 order by lower(s.school), s.created_at desc`, intake)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uniSheet{}
	for rows.Next() {
		var s uniSheet
		if err := rows.Scan(&s.School, &s.Students, &s.By, &s.At); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GET /admin/v1/crm/uni-lists/missing: how many of my students still need an answer (the home page's reminder), from
// the intakes of the last eight months on. People without the lists get 0.
func (m *Module) uniListsMissing(w http.ResponseWriter, r *http.Request) error {
	if !uniAccessOf(personaFrom(r.Context())).Read {
		return httpx.OK(w, map[string]any{"count": 0, "intake": ""})
	}
	rows, _, err := m.uniRows(r.Context())
	if err != nil {
		return err
	}
	n, intake := 0, ""
	for _, x := range rows {
		start, ok := uniStart(x.Intake)
		if !x.Mine || !x.CanEdit || len(x.Missing) == 0 || !ok || start.Before(time.Now().AddDate(0, -8, 0)) {
			continue
		}
		n++
		if intake == "" || uniOrder(x.Intake) < uniOrder(intake) {
			intake = x.Intake
		}
	}
	return httpx.OK(w, map[string]any{"count": n, "intake": intake})
}

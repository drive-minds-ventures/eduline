package crm

// GET /v1/applications: the student's journey after the contract, from the smart-process items on their contact
// (spa_steps.go says what each stage means to them). One track per smart process the student is in; in a
// per-school process, one application per university with the newest item of each.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type appMilestone struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

type application struct {
	Key       string   `json:"key"` // "et:id" of the item shown
	School    *string  `json:"school"`
	Milestone int      `json:"milestone"`
	Step      string   `json:"step"`
	StepIndex int      `json:"stepIndex"` // -1 once the milestone ended
	StepTotal int      `json:"stepTotal"`
	WaitingOn *string  `json:"waitingOn"`
	Action    *string  `json:"action"`
	Outcome   *string  `json:"outcome"`
	Items     []string `json:"items"` // "et:id" of every item of this school: the document box's groups
	MovedAt   *string  `json:"movedAt"`
	// Payment: what a "pay" step is for and where the money goes (step_payment.go).
	Payment *stepPayment `json:"payment,omitempty"`
	// Details: what the student should know at this step (registration.go).
	Details []appDetail `json:"details"`
	// Parts: D2 Солонгос only, while the school is applied to: its two records side by side, Mongolia's papers and the
	// application. The fields above stay the one record older app builds show.
	Parts []applicationPart `json:"parts,omitempty"`
}

type applicationPart struct {
	Key       string  `json:"key"` // "et:id", also its group in the document box
	Title     string  `json:"title"`
	Step      string  `json:"step"`
	WaitingOn *string `json:"waitingOn"`
	Action    *string `json:"action"`
	Outcome   *string `json:"outcome"`
}

type appTrack struct {
	Process      int            `json:"process"`
	Title        string         `json:"title"`
	Milestones   []appMilestone `json:"milestones"`
	Current      int            `json:"current"`  // the furthest milestone an application still on its way reached
	Finished     bool           `json:"finished"` // the last milestone is done
	Applications []application  `json:"applications"`
}

// spaItem is one smart-process item of the student, with where its stage sits and its school.
type spaItem struct {
	et      int
	id      int64
	stage   string
	movedAt string
	school  *string
	place   SPAPlace
	payment *stepPayment
	// interviewAt: Bitrix24's own interview date (D2 Mongolia).
	interviewAt string
	// for the two applications a student may have at one school (twice.go)
	applying applying
	major    string
}

// GET /v1/applications → {linked, tracks}
func (m *Module) studentApplications(w http.ResponseWriter, r *http.Request) error {
	res, err := m.applications(r.Context(), auth.MustFrom(r.Context()).AccountID, true)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

// Applications is what GET /v1/applications answers for the student. Guardians read their child's (modules/guardians),
// payments included: what is due, by when and to which account.
func (m *Module) Applications(ctx context.Context, studentID string) (map[string]any, error) {
	return m.applications(ctx, studentID, false)
}

// applications: notices are written to the student ("your phone bill…"), so only they get them.
func (m *Module) applications(ctx context.Context, studentID string, notices bool) (map[string]any, error) {
	var contactID, dealID *int64
	var demo bool
	var group, applyFrom *string
	err := m.d.DB.QueryRow(ctx, `select bitrix_contact_id, bitrix_deal_id, demo_after_contract, group_id, apply_from
		from app.students where account_id = $1`, studentID).Scan(&contactID, &dealID, &demo, &group, &applyFrom)
	if err == nil && demo && contactID == nil { // a seeded test account off the demo portal: the fixture (applications_demo.go)
		return map[string]any{"linked": true, "tracks": buildTracks(demoSPAItems(deref(group), deref(applyFrom)))}, nil
	}
	if db.IsNoRows(err) || (err == nil && contactID == nil) || !m.d.Bitrix.Configured() {
		return map[string]any{"linked": false, "tracks": []appTrack{}}, nil
	}
	if err != nil {
		return nil, err
	}
	found, err := m.spaItems(ctx, *contactID, dealID)
	if err != nil {
		return nil, bitrixUnavailable(err)
	}
	if err := m.finishPayments(ctx, studentID, dealID, found); err != nil {
		return nil, err
	}
	for i := range found.items {
		if p := found.items[i].payment; p != nil && p.beside {
			found.notices = append(found.notices, agencyNotice(*p, Invoiced(m.d.Config)))
			found.items[i].payment = nil
		}
	}
	tracks := buildTracks(found.items)
	if err := m.addDetails(ctx, tracks, found.items); err != nil {
		return nil, err
	}
	res := map[string]any{"linked": true, "tracks": tracks}
	if notices && len(found.notices) > 0 {
		res["notices"] = found.notices
	}
	return res, nil
}

// spaFound is what a student's smart-process items say.
type spaFound struct {
	items    []spaItem
	notices  []appNotice
	dealMade string // the deal's createdTime, "" when it wasn't read
}

// spaItems reads the contact's smart-process items (one batch) and names each one's school.
func (m *Module) spaItems(ctx context.Context, contactID int64, dealID *int64) (spaFound, error) {
	var out spaFound
	cmds := map[string]bitrix.Cmd{}
	for _, p := range SPAProcesses {
		sel := []string{"id", "stageId", "categoryId", "movedTime", "contactId", "parentId2", "createdTime"}
		sel = append(sel, payFields(p.EntityTypeID)...)
		if p.EntityTypeID == spD2MN {
			sel = append(sel, f1046InterviewAt)
		}
		for code, other := range rules.Schools.OtherName[strconv.Itoa(p.EntityTypeID)] {
			sel = append(sel, code, other)
		}
		for _, code := range spaMajors[p.EntityTypeID] {
			sel = append(sel, code)
		}
		cmds[strconv.Itoa(p.EntityTypeID)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": p.EntityTypeID,
			"filter": map[string]any{"contactId": contactID}, "select": sel, "useOriginalUfNames": "Y"}}
	}
	if dealID != nil {
		sel := []string{"id", "contactId", "createdTime"}
		for code, other := range rules.Schools.OtherName["2"] {
			sel = append(sel, code, other)
		}
		cmds["deal"] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2,
			// "@id": our copy answers a list of numbers; a plain "id" would go to Bitrix24.
			"filter": map[string]any{"@id": []int64{*dealID}, "contactId": contactID}, "select": sel, "useOriginalUfNames": "Y"}}
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return out, err
	}
	p := m.portalNow(ctx, false).Portal
	// D4's first pipeline has no school field: the school is the deal's.
	var dealSchool *string
	if deals := decodeItems(res.Results["deal"], "items"); len(deals) > 0 {
		dealSchool = m.itemSchoolName(ctx, p, 2, deals[0])
		out.dealMade = str(deals[0]["createdTime"])
	}
	steps, err := StepsNow(ctx, m.d.DB)
	if err != nil {
		return out, err
	}
	for _, proc := range SPAProcesses {
		key := strconv.Itoa(proc.EntityTypeID)
		if msg := res.Errors[key]; msg != "" {
			logWarn(ctx, "applications: "+key, errString(msg))
			continue
		}
		list := decodeItems(res.Results[key], "items")
		var fee *AgencyFee
		if agencyPay[proc.EntityTypeID].To != "" {
			records := map[int64]map[string]any{}
			for _, it := range list {
				if num(it["contactId"]) == contactID {
					records[num(it["id"])] = it
				}
			}
			if fee, err = agencyFeeOf(ctx, m.d.DB, proc.EntityTypeID, dealID, out.dealMade, records); err != nil {
				return out, err
			}
		}
		for _, it := range list {
			if num(it["contactId"]) != contactID { // the filter should have done it; another student's items never go out
				continue
			}
			stage := str(it["stageId"])
			if numberFeeStages[stage] && len(out.notices) == 0 {
				out.notices = append(out.notices, numberFeeNotice)
			}
			place, ok := steps.Of(stage)
			if !ok {
				continue
			}
			carries := fee != nil && fee.ItemID == num(it["id"])
			if payStages[stage].To == payEduline && !carries {
				// Nothing to pay (free, or paid already), or staff haven't said which fee it is.
				place.SPAStep = us("Зуучлалын төлбөрийн төлөв шалгаж байна")
			}
			school := m.itemSchoolName(ctx, p, proc.EntityTypeID, it)
			if school == nil && proc.EntityTypeID == 1042 {
				school = dealSchool
			}
			ap, major := applyingOf(proc.EntityTypeID, it)
			out.items = append(out.items, spaItem{applying: ap, major: major, et: proc.EntityTypeID, id: num(it["id"]), stage: stage,
				movedAt: str(it["movedTime"]), school: school, place: place, payment: stepPaymentOf(stage, num(it["id"]), it),
				interviewAt: str(first(it[f1046InterviewAt]))})
			if carries {
				showAgencyFee(&out.items[len(out.items)-1], fee)
			}
		}
	}
	waits, err := m.talksPending(ctx, out.items)
	if err != nil {
		return out, err
	}
	for i := range out.items {
		if it := &out.items[i]; waits[itemKey{it.et, it.id}] {
			it.place, it.movedAt, it.payment = held(it.stage), "", nil // result_talks.go
		}
	}
	return out, nil
}

type errString string

func (e errString) Error() string { return string(e) }

// itemSchoolName: the school a record names, short ("Ёнсэй"), from the first filled school field; nil when none.
func (m *Module) itemSchoolName(ctx context.Context, p *Portal, et int, it item) *string {
	slots := rules.Schools.OtherName[strconv.Itoa(et)]
	for _, code := range sortedKeys(slots) {
		v := first(it[code])
		if isEmpty(v, "") || jsString(v) == "0" {
			continue
		}
		name := m.schoolName(ctx, p, et, code, v)
		if isOtherOption(name) {
			name = strings.TrimFunc(jsString(it[slots[code]]), isJSSpace)
		}
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		s := shortSchool(name)
		return &s
	}
	return nil
}

// buildTracks groups the items into tracks and applications. Pure, so the test can feed it items.
func buildTracks(items []spaItem) []appTrack {
	tracks := []appTrack{}
	for _, proc := range SPAProcesses {
		var mine []spaItem
		for _, it := range items {
			if it.et == proc.EntityTypeID {
				mine = append(mine, it)
			}
		}
		if len(mine) == 0 {
			continue
		}
		t := appTrack{Process: proc.EntityTypeID, Title: proc.Title, Applications: []application{}}
		for _, ms := range proc.Milestones {
			t.Milestones = append(t.Milestones, appMilestone{Key: ms.Key, Title: ms.Title})
		}
		// One application per school; two when the student applied there twice, named by their majors.
		var order []string
		bySchool := map[string][]spaItem{}
		for _, it := range mine {
			k := ""
			if it.school != nil {
				k = strings.ToLower(*it.school)
			}
			if bySchool[k] == nil {
				order = append(order, k)
			}
			bySchool[k] = append(bySchool[k], it)
		}
		for _, k := range order {
			lines := splitTwice(bySchool[k], func(it spaItem) applying { return it.applying },
				func(it spaItem) bool {
					return strings.HasPrefix(it.stage, "DT1046_25:") || strings.HasPrefix(it.stage, "DT1050_27:")
				},
				func(it spaItem) bool { return strings.HasSuffix(it.stage, ":SUCCESS") })
			for n, line := range lines {
				a := toApplication(line)
				if len(lines) > 1 && a.School != nil {
					which := strconv.Itoa(n + 1)
					for _, it := range line {
						if it.major != "" {
							which = it.major
						}
					}
					name := *a.School + " · " + which
					a.School = &name
				}
				t.Applications = append(t.Applications, a)
			}
		}
		// Still on its way first, then by school name.
		slices.SortStableFunc(t.Applications, func(a, b application) int {
			if ea, eb := ended(a), ended(b); ea != eb {
				if ea {
					return 1
				}
				return -1
			}
			return strings.Compare(deref(a.School), deref(b.School))
		})
		t.Current = -1
		for _, a := range t.Applications {
			if !failed(a) && a.Milestone > t.Current {
				t.Current = a.Milestone
			}
			if a.Milestone == len(proc.Milestones)-1 && a.Outcome != nil && *a.Outcome == OutcomeDone {
				t.Finished = true
			}
		}
		if t.Current < 0 { // every application stopped: show where the furthest one got
			for _, a := range t.Applications {
				t.Current = max(t.Current, a.Milestone)
			}
		}
		tracks = append(tracks, t)
	}
	return tracks
}

// toApplication: the item that says where this school's application is. The furthest milestone wins; within it,
// a stage still under way over an ended one, a step the student must take over one they wait on (1050 runs two
// pipelines at once), the application over the papers sent from Mongolia, then the later step, then the newest move.
func toApplication(items []spaItem) application {
	keys := make([]string, 0, len(items))
	for _, it := range items {
		keys = append(keys, strconv.Itoa(it.et)+":"+strconv.FormatInt(it.id, 10))
	}
	every := items
	// 1050: once the school said no, papers still open in Mongolia are no longer the student's to collect.
	var main []spaItem
	for _, it := range items {
		if it.place.Main {
			main = append(main, it)
		}
	}
	if len(main) > 0 && !slices.ContainsFunc(main, func(it spaItem) bool { return !failedOutcome(it.place.Outcome) }) {
		items = main
	}
	// … and once it said yes, that is the news, whatever is still open in Mongolia (a part below keeps it in sight).
	var yes []spaItem
	for _, it := range main {
		if it.place.Milestone > 0 || it.place.Outcome == OutcomeAccepted || it.place.Outcome == OutcomeChosen {
			yes = append(yes, it)
		}
	}
	if len(yes) > 0 {
		items = yes
	}
	better := func(a, b spaItem) bool {
		if a.place.Milestone != b.place.Milestone {
			return a.place.Milestone > b.place.Milestone
		}
		if ao, bo := a.place.Index >= 0, b.place.Index >= 0; ao != bo {
			return ao
		}
		if ay, by := a.place.WaitingOn == WaitYou, b.place.WaitingOn == WaitYou; ay != by {
			return ay
		}
		if a.place.Main != b.place.Main { // 1050: the application over Mongolia's papers
			return a.place.Main
		}
		if a.place.Index != b.place.Index {
			return a.place.Index > b.place.Index
		}
		return a.movedAt > b.movedAt
	}
	lead := items[0]
	for _, it := range items {
		if better(it, lead) {
			lead = it
		}
	}
	a := application{Key: strconv.Itoa(lead.et) + ":" + strconv.FormatInt(lead.id, 10), School: lead.school,
		Milestone: lead.place.Milestone, Step: lead.place.Label, StepIndex: lead.place.Index, StepTotal: lead.place.Total, Items: keys, Payment: lead.payment, Details: []appDetail{}}
	a.WaitingOn = nilIfBlank(lead.place.WaitingOn)
	a.Action = nilIfBlank(lead.place.Action)
	a.Outcome = nilIfBlank(lead.place.Outcome)
	a.MovedAt = nilIfBlank(lead.movedAt)
	if a.Milestone == 0 && !failed(a) {
		a.Parts = sideBySide(every, lead, better)
	}
	return a
}

// sideBySide: a school's Mongolia papers and its application (the one leading the row, if it does), when it has both.
func sideBySide(items []spaItem, lead spaItem, better func(a, b spaItem) bool) []applicationPart {
	var papers, main *spaItem
	for i := range items {
		it := &items[i]
		if it.place.Milestone != 0 {
			continue
		}
		slot := &papers
		if it.place.Main {
			slot = &main
		}
		if *slot == nil || better(*it, **slot) {
			*slot = it
		}
	}
	if papers == nil || main == nil {
		return nil
	}
	if lead.place.Main {
		main = &lead
	}
	part := func(title string, it *spaItem) applicationPart {
		return applicationPart{Key: strconv.Itoa(it.et) + ":" + strconv.FormatInt(it.id, 10), Title: title, Step: it.place.Label,
			WaitingOn: nilIfBlank(it.place.WaitingOn), Action: nilIfBlank(it.place.Action), Outcome: nilIfBlank(it.place.Outcome)}
	}
	return []applicationPart{part("Монголоос ирэх бичиг баримт", papers), part("Сургуулийн өргөдөл", main)}
}

func nilIfBlank(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ended(a application) bool {
	return a.StepIndex < 0 && !(a.Outcome != nil && *a.Outcome == OutcomeChosen)
}

func failed(a application) bool {
	return failedOutcome(deref(a.Outcome))
}

func failedOutcome(o string) bool {
	return o == OutcomeNotChosen || o == OutcomeRejected || o == OutcomeStopped
}

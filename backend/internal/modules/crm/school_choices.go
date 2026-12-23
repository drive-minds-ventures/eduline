package crm

// The universities a student picks in the app, up to five in their order of preference (app.student_school_choices).
// The student's list lives only in our database. Their consultant sees it on the student's card and approves or
// declines each choice; approving writes the university (and the programme, as the major) into a free school slot
// of the student's degree deal (C7 from Mongolia, C9 from Korea), declining keeps it here with the reason.
//
// The slots are read by Bitrix24's robots at 4.1 Гэрээ байгуулах (349 and 413 price the contract from them and
// write it) and at WON (355 and 415 make one university item per slot), so approving is only possible before the
// deal reaches 4.1. After that, changes go through the swap flows as before. An approved choice is never taken back
// from here: it is in Bitrix24, where the consultant changes it.

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const maxSchoolChoices = 5

// Notifier sends the student an alert (notifications.Module.Notify).
type Notifier interface {
	Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error
}

type schoolChoice struct {
	ID            string       `json:"id"`
	Rank          int          `json:"rank"`
	PageID        *string      `json:"pageId"`
	ProgramIndex  *int         `json:"programIndex"`
	ProgramName   *string      `json:"programName"`
	School        reqSchoolRef `json:"school"`
	Status        string       `json:"status"` // pending | approved | declined
	DeclineReason *string      `json:"declineReason"`
	DecidedBy     *string      `json:"decidedBy"`
	DecidedAt     *time.Time   `json:"decidedAt"`
	Slot          *int         `json:"slot"` // the deal's school slot an approved choice was written into
}

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func schoolChoicesOf(ctx context.Context, q rowQuerier, studentID string, lock bool) ([]schoolChoice, error) {
	sql := `select c.id::text, c.rank, c.page_id, c.program_index, c.program_name, s.id::text, s.slug, s.name, s.name_ko,
		c.status, c.decline_reason, c.decided_name, c.decided_at, c.bitrix_slot
		from app.student_school_choices c join app.schools s on s.id = c.school_id
		where c.student_id = $1 order by c.rank`
	if lock {
		sql += ` for update of c`
	}
	rows, err := q.Query(ctx, sql, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schoolChoice{}
	for rows.Next() {
		var c schoolChoice
		if err := rows.Scan(&c.ID, &c.Rank, &c.PageID, &c.ProgramIndex, &c.ProgramName, &c.School.ID, &c.School.Slug, &c.School.Name,
			&c.School.NameKo, &c.Status, &c.DeclineReason, &c.DecidedBy, &c.DecidedAt, &c.Slot); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

/* ───────────── the student's side: /v1/school-choices ───────────── */

// GET /v1/school-choices → {max, choices, submittedAt}
func (m *Module) studentSchoolChoices(w http.ResponseWriter, r *http.Request) error {
	return m.answerSchoolChoices(w, r)
}

func (m *Module) answerSchoolChoices(w http.ResponseWriter, r *http.Request) error {
	ctx, studentID := r.Context(), auth.MustFrom(r.Context()).AccountID
	list, err := schoolChoicesOf(ctx, m.d.DB, studentID, false)
	if err != nil {
		return err
	}
	submitted, err := choicesSubmittedAt(ctx, m.d.DB, studentID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"max": maxSchoolChoices, "choices": list, "submittedAt": submitted})
}

// choicesSubmittedAt: when the student sent the list as it is now to their consultant, nil when they haven't.
func choicesSubmittedAt(ctx context.Context, q rowQuerier, studentID string) (*time.Time, error) {
	rows, err := q.Query(ctx, `select school_choices_submitted_at from app.students where account_id = $1`, studentID)
	if err != nil {
		return nil, err
	}
	at, err := pgx.CollectOneRow(rows, pgx.RowTo[*time.Time])
	if db.IsNoRows(err) {
		return nil, nil
	}
	return at, err
}

// POST /v1/school-choices/submit: the student is done choosing. The consultant hears of it as a message from the
// student in their chat; once they have approved every university, the app goes on to step 3.
func (m *Module) submitSchoolChoices(w http.ResponseWriter, r *http.Request) error {
	ctx, studentID := r.Context(), auth.MustFrom(r.Context()).AccountID
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		list, err := schoolChoicesOf(ctx, tx, studentID, true) // locked: the list can't change under the message
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return httpx.NewError(http.StatusConflict, "no_choices", "Choose at least one university first.")
		}
		body, key, waiting := "Сургуулиудаа сонголоо. Шалгаж баталгаажуулна уу:", "", false
		for _, c := range list {
			if c.Status == "declined" {
				return httpx.NewError(http.StatusConflict, "declined_left", "Remove or replace the university your consultant declined first.")
			}
			waiting = waiting || c.Status == "pending"
			body += fmt.Sprintf("\n%d. %s", c.Rank, c.School.Name)
			key += c.ID
			if c.ProgramName != nil {
				body += " · " + *c.ProgramName
				key += *c.ProgramName
			}
		}
		if waiting && m.chat != nil {
			conv, err := m.chat.ConversationFor(ctx, studentID, "higher")
			if err != nil {
				return err
			}
			// The list is the message's key, so a retry doesn't send it twice.
			if _, err := m.chat.Send(ctx, conv, studentID, body, "schools-"+uuid.NewSHA1(uuid.Nil, []byte(key)).String()); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `update app.students set school_choices_submitted_at = coalesce(school_choices_submitted_at, now())
			where account_id = $1`, studentID)
		return err
	})
	if err != nil {
		return err
	}
	return m.answerSchoolChoices(w, r)
}

type choiceIn struct {
	ID           string `json:"id"`           // a choice already in the list (keeps its status)
	PageID       string `json:"pageId"`       // or a university page …
	ProgramIndex *int   `json:"programIndex"` // … and, optionally, one of its programmes
}

var (
	errTooManyChoices = httpx.NewError(http.StatusBadRequest, "too_many", fmt.Sprintf("Choose at most %d universities.", maxSchoolChoices))
	errChoiceTwice    = httpx.NewError(http.StatusBadRequest, "duplicate", "The same university is in the list twice.")
	errApprovedStays  = httpx.NewError(http.StatusConflict, "approved_kept",
		"Your consultant approved this university, so it stays in your list. Ask your consultant to change it.")
)

// PUT /v1/school-choices {choices: [{id} | {pageId, programIndex?}]}: the whole list, in order of preference, one
// entry per university page. New entries wait for the consultant; entries already in the list keep their status. A
// page already in the list with another programme (or none) changes that entry in place, which then waits for the
// consultant again. Approved ones can't be left out or changed.
func (m *Module) putStudentSchoolChoices(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Choices []choiceIn `json:"choices"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Choices) > maxSchoolChoices {
		return errTooManyChoices
	}
	ctx := r.Context()
	studentID := auth.MustFrom(ctx).AccountID
	tx, err := m.d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after commit

	var isStudent bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from app.students where account_id = $1)`, studentID).Scan(&isStudent); err != nil {
		return err
	}
	if !isStudent {
		return httpx.ErrNotFound
	}
	current, err := schoolChoicesOf(ctx, tx, studentID, true)
	if err != nil {
		return err
	}
	byID := map[string]schoolChoice{}
	byPage := map[string]schoolChoice{}
	for _, c := range current {
		byID[c.ID] = c
		if c.PageID != nil {
			byPage[*c.PageID] = c
		}
	}

	// page reads a university page and checks the programme is on it.
	page := func(id string, index *int) (schoolID string, program *string, err error) {
		var programs int
		err = tx.QueryRow(ctx, `select s.id::text, coalesce(jsonb_array_length(p.detail->'programs'), 0),
				case when $2::int is null then null else p.detail->'programs'->$2::int->>'name' end
			from app.school_pages p join app.schools s on s.id = p.school_id where p.id = $1 and s.published`, id, index).
			Scan(&schoolID, &programs, &program)
		if db.IsNoRows(err) {
			return "", nil, httpx.NewError(http.StatusBadRequest, "unknown_page", "There is no such university page.")
		}
		if err != nil {
			return "", nil, err
		}
		if index != nil && (*index < 0 || *index >= programs || program == nil) {
			return "", nil, httpx.NewError(http.StatusBadRequest, "unknown_program", "That programme is not on the university's page.")
		}
		return schoolID, program, nil
	}

	type want struct {
		existing *schoolChoice
		change   bool // the existing choice gets this programme (it waits for the consultant again)
		schoolID string
		pageID   string
		index    *int
		program  *string
	}
	wants := make([]want, 0, len(in.Choices))
	seen := map[string]bool{} // "id:<choice>" and "page:<page id>": one entry per university page
	for _, ci := range in.Choices {
		if ci.ID != "" {
			c, ok := byID[ci.ID]
			if !ok {
				return httpx.NewError(http.StatusBadRequest, "unknown_choice", "That choice is not in your list.")
			}
			if seen["id:"+c.ID] || (c.PageID != nil && seen["page:"+*c.PageID]) {
				return errChoiceTwice
			}
			seen["id:"+c.ID] = true
			if c.PageID != nil {
				seen["page:"+*c.PageID] = true
			}
			wants = append(wants, want{existing: &c})
			continue
		}
		pageID := strings.TrimSpace(ci.PageID)
		if pageID == "" {
			return httpx.BadRequest("each choice needs an id or a pageId")
		}
		if seen["page:"+pageID] {
			return errChoiceTwice
		}
		seen["page:"+pageID] = true
		if c, ok := byPage[pageID]; ok {
			// The university is in the list already: choosing it again (or one of its programmes) changes that entry.
			if seen["id:"+c.ID] {
				return errChoiceTwice
			}
			seen["id:"+c.ID] = true
			if sameIndex(c.ProgramIndex, ci.ProgramIndex) {
				wants = append(wants, want{existing: &c})
				continue
			}
			if c.Status == "approved" {
				return errApprovedStays.With("school", c.School.Name)
			}
			_, program, err := page(pageID, ci.ProgramIndex)
			if err != nil {
				return err
			}
			wants = append(wants, want{existing: &c, change: true, index: ci.ProgramIndex, program: program})
			continue
		}
		schoolID, program, err := page(pageID, ci.ProgramIndex)
		if err != nil {
			return err
		}
		wants = append(wants, want{schoolID: schoolID, pageID: pageID, index: ci.ProgramIndex, program: program})
	}

	changed := false // more than the order: the student sends the list to the consultant again
	for _, c := range current {
		if seen["id:"+c.ID] {
			continue
		}
		changed = true
		if c.Status == "approved" {
			return errApprovedStays.With("school", c.School.Name)
		}
		if _, err := tx.Exec(ctx, `delete from app.student_school_choices where id = $1`, c.ID); err != nil {
			return err
		}
	}
	for i, wnt := range wants {
		rank := i + 1
		changed = changed || wnt.change || wnt.existing == nil
		switch {
		case wnt.change:
			if _, err := tx.Exec(ctx, `update app.student_school_choices set rank = $2, program_index = $3, program_name = $4,
				status = 'pending', decline_reason = null, decided_by = null, decided_name = null, decided_at = null where id = $1`,
				wnt.existing.ID, rank, wnt.index, wnt.program); err != nil {
				return err
			}
		case wnt.existing != nil:
			if wnt.existing.Rank != rank {
				if _, err := tx.Exec(ctx, `update app.student_school_choices set rank = $2 where id = $1`, wnt.existing.ID, rank); err != nil {
					return err
				}
			}
		default:
			if _, err := tx.Exec(ctx, `insert into app.student_school_choices (student_id, rank, school_id, page_id, program_index, program_name)
				values ($1, $2, $3, $4, $5, $6)`, studentID, rank, wnt.schoolID, wnt.pageID, wnt.index, wnt.program); err != nil {
				return err
			}
		}
	}
	if changed {
		if _, err := tx.Exec(ctx, `update app.students set school_choices_submitted_at = null where account_id = $1`, studentID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return m.answerSchoolChoices(w, r)
}

func sameIndex(a, b *int) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

/* ───────────── the consultant's side: the student's card ───────────── */

// Why a consultant can't decide on choices for this record right now (empty = they can).
const (
	choicesNoDeal        = "no_deal"          // the card is not a degree deal (C7/C9) or one of its items
	choicesContractStage = "contract_started" // the deal is at 4.1 or later: the contract is made from the slots
	choicesWritesOff     = "writes_off"       // this server doesn't write to Bitrix24
	choicesReadOnly      = "read_only"        // the person can see the card but not change it
)

type choiceSlot struct {
	N      int    `json:"n"`
	School string `json:"school"`
	Major  string `json:"major"`
}

type choicesCard struct {
	info    recordInfo
	student *appStudent
	deal    item // nil when the record has no degree deal
	dealRef RecordRef
}

func (m *Module) choicesCard(ctx context.Context, r *http.Request) (*choicesCard, error) {
	et, id, err := etID(r)
	if err != nil {
		return nil, err
	}
	info, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return nil, err
	}
	c := &choicesCard{info: info}
	if c.student, err = m.studentByContact(ctx, info.contactID); err != nil {
		return nil, err
	}
	if info.dealID != 0 {
		deal, ref, err := m.pageItem(ctx, 2, info.dealID)
		if err == nil && (ref.CategoryID == bitrix.PipelineDegreeMN || ref.CategoryID == bitrix.PipelineDegreeKR) {
			c.deal, c.dealRef = deal, ref
		}
	}
	return c, nil
}

// blocked says why the person can't approve choices on this card, or "".
func (m *Module) choicesBlocked(ctx context.Context, c *choicesCard) string {
	switch {
	case c.deal == nil:
		return choicesNoDeal
	case !c.info.canEdit || !CanEdit(personaFrom(ctx), c.dealRef):
		return choicesReadOnly
	case !beforeContract(m.portalNow(ctx, false).Portal, c.dealRef.CategoryID, str(c.deal["stageId"])):
		return choicesContractStage
	case !m.d.Bitrix.WriteEnabled():
		return choicesWritesOff
	}
	return ""
}

// beforeContract: the deal's stage comes before 4.1 Гэрээ байгуулах and is still open.
func beforeContract(p *Portal, category int, stageID string) bool {
	contract := bitrix.ContractStage[category]
	pipe := p.PipelineOf(2, category)
	if pipe == nil || contract == "" {
		return false
	}
	var cur, con *Stage
	for i := range pipe.Stages {
		switch pipe.Stages[i].ID {
		case stageID:
			cur = &pipe.Stages[i]
		case contract:
			con = &pipe.Stages[i]
		}
	}
	return cur != nil && con != nil && cur.Semantics == "process" && cur.Sort < con.Sort
}

var noSchoolRe = regexp.MustCompile(`(?i)сонгоогүй`) // slot 2's "Сургууль сонгоогүй" means the slot is free

// slotValue: the school in one of the deal's slots ("" when the slot is free).
func (m *Module) slotValue(ctx context.Context, p *Portal, deal item, s dealSlot) string {
	v := first(deal[s.School])
	if isEmpty(v, "") {
		return ""
	}
	name := m.schoolName(ctx, p, 2, s.School, v)
	if noSchoolRe.MatchString(name) {
		return ""
	}
	if o := strings.TrimSpace(jsString(deal[s.Other])); o != "" && otherWordRe.MatchString(name) {
		return o
	}
	return name
}

func (m *Module) dealSlots(ctx context.Context, p *Portal, deal item) []choiceSlot {
	out := []choiceSlot{}
	for _, s := range rules.KR.Slots {
		out = append(out, choiceSlot{N: s.N, School: m.slotValue(ctx, p, deal, s), Major: strings.TrimSpace(jsString(deal[s.Major]))})
	}
	return out
}

// GET /admin/v1/crm/record/{et}/{id}/school-choices → {inApp, choices, slots, blocked}
func (m *Module) recordSchoolChoices(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	c, err := m.choicesCard(ctx, r)
	if err != nil {
		return err
	}
	out := map[string]any{"inApp": c.student != nil, "max": maxSchoolChoices, "choices": []schoolChoice{}, "slots": []choiceSlot{},
		"blocked": m.choicesBlocked(ctx, c)}
	if c.deal != nil {
		out["slots"] = m.dealSlots(ctx, m.portalNow(ctx, false).Portal, c.deal)
	}
	if c.student != nil {
		if out["choices"], err = schoolChoicesOf(ctx, m.d.DB, c.student.ID, false); err != nil {
			return err
		}
	}
	return httpx.OK(w, out)
}

// The choice the path names, which must be this card's student's.
func (m *Module) cardChoice(ctx context.Context, r *http.Request, c *choicesCard) (*schoolChoice, []string, error) {
	if c.student == nil {
		return nil, nil, httpx.ErrNotFound
	}
	list, err := schoolChoicesOf(ctx, m.d.DB, c.student.ID, false)
	if err != nil {
		return nil, nil, err
	}
	id := chi.URLParam(r, "choiceID")
	for i := range list {
		if list[i].ID == id {
			var names []string
			if err := m.d.DB.QueryRow(ctx, `select match_names from app.schools where id = $1`, list[i].School.ID).Scan(&names); err != nil {
				return nil, nil, err
			}
			return &list[i], names, nil
		}
	}
	return nil, nil, httpx.ErrNotFound
}

var choiceBlockedErr = map[string]error{
	choicesNoDeal:        httpx.NewError(http.StatusConflict, choicesNoDeal, "This student has no degree deal (C7 or C9) to write the university to."),
	choicesReadOnly:      errCantEdit,
	choicesContractStage: httpx.NewError(http.StatusConflict, choicesContractStage, "The deal is at 4.1 Гэрээ байгуулах or later: its contract is made from the school slots. Change the schools on the deal instead."),
	choicesWritesOff:     errWritesOff,
}

// One approval per deal at a time, so two consultants can't fill the same free slot.
var dealSlotLocks sync.Map // deal id → *sync.Mutex

func lockDeal(id int64) func() {
	mu, _ := dealSlotLocks.LoadOrStore(id, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

// POST /admin/v1/crm/record/{et}/{id}/school-choices/{choiceID}/approve → {ok, slot, choice}: writes the university
// (and programme) into the deal's slot that already holds it, or the first free one.
func (m *Module) approveSchoolChoice(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	c, err := m.choicesCard(ctx, r)
	if err != nil {
		return err
	}
	choice, names, err := m.cardChoice(ctx, r, c)
	if err != nil {
		return err
	}
	if choice.Status == "approved" {
		return httpx.NewError(http.StatusConflict, "already_approved", "This choice is already approved.")
	}
	if why := m.choicesBlocked(ctx, c); why != "" {
		return choiceBlockedErr[why]
	}
	dealID := c.info.dealID
	defer lockDeal(dealID)()
	deal, _, err := m.ownItem(ctx, 2, dealID) // again, now that no other approval runs on it
	if err != nil {
		return err
	}
	portal := m.portalNow(ctx, false).Portal
	program := ""
	if choice.ProgramName != nil {
		program = strings.TrimSpace(*choice.ProgramName)
	}
	isThis := func(name string) bool {
		k := normSchool(name)
		return k != "" && (k == normSchool(choice.School.Name) || slices.Contains(names, k))
	}

	// The slot that already holds this university (and no other programme), else the first free one.
	var slot *dealSlot
	for i, s := range rules.KR.Slots {
		name := m.slotValue(ctx, portal, deal, s)
		major := strings.TrimSpace(jsString(deal[s.Major]))
		if name != "" && isThis(name) && (program == "" || major == "" || strings.EqualFold(major, program)) {
			slot = &rules.KR.Slots[i]
			break
		}
	}
	if slot == nil {
		for i, s := range rules.KR.Slots {
			if m.slotValue(ctx, portal, deal, s) == "" {
				slot = &rules.KR.Slots[i]
				break
			}
		}
	}
	if slot == nil {
		return httpx.NewError(http.StatusConflict, "slots_full", "All five school slots on the deal are taken. Free one on the deal first.")
	}

	input := map[string]any{}
	if m.slotValue(ctx, portal, deal, *slot) == "" {
		def := portal.Fields["2"][slot.School]
		if def == nil || def.IblockID == 0 {
			return httpx.NewError(http.StatusConflict, "no_slot_list", "The deal's school slot has no school list.")
		}
		opts, err := m.listOptions(ctx, def.IblockID)
		if err != nil {
			return bitrixErr(err)
		}
		elem, other := "", ""
		for _, o := range opts {
			if isThis(o.Value) {
				elem = o.ID
				break
			}
		}
		if elem == "" {
			for _, o := range opts {
				if otherWordRe.MatchString(o.Value) {
					elem, other = o.ID, choice.School.Name
					break
				}
			}
		}
		if elem == "" {
			return httpx.NewError(http.StatusConflict, "not_in_list", "The university is not in the slot's school list and the list has no Бусад entry.")
		}
		input[slot.School] = elem
		if other != "" && portal.Fields["2"][slot.Other] != nil {
			input[slot.Other] = other
		}
	}
	if program != "" && strings.TrimSpace(jsString(deal[slot.Major])) == "" && portal.Fields["2"][slot.Major] != nil {
		input[slot.Major] = program
	}
	if len(input) > 0 {
		if _, err := m.writeRecord(ctx, portal, 2, dealID, input, "", ours); err != nil {
			return err
		}
	}

	a := actualFrom(ctx)
	if _, err := m.d.DB.Exec(ctx, `update app.student_school_choices set status = 'approved', decline_reason = null,
		decided_by = nullif($2, '')::uuid, decided_name = $3, decided_at = now(), bitrix_deal_id = $4, bitrix_slot = $5 where id = $1`,
		choice.ID, a.AccountID, a.Name, dealID, slot.N); err != nil {
		return err
	}
	what := choice.School.Name
	if program != "" {
		what += " · " + program
	}
	m.timelineComment(ctx, 2, dealID, fmt.Sprintf("%s: аппын сургуулийн сонголтыг зөвшөөрөв → %d дэх сургууль: %s", a.Name, slot.N, what), "")
	list, err := schoolChoicesOf(ctx, m.d.DB, c.student.ID, false)
	if err != nil {
		return err
	}
	submitted, err := choicesSubmittedAt(ctx, m.d.DB, c.student.ID)
	if err != nil {
		return err
	}
	if submitted != nil && !slices.ContainsFunc(list, func(c schoolChoice) bool { return c.Status != "approved" }) {
		m.notifyChoice(ctx, c.student.ID, "Бүх сургууль зөвшөөрөгдлөө", "Дараагийн алхам нээгдлээ: мэдээллээ бөглөж эхлээрэй.", "/journey")
	} else {
		m.notifyChoice(ctx, c.student.ID, "Сургуулийн сонголт зөвшөөрөгдлөө", what+": зөвлөх тань зөвшөөрлөө.", "/my-schools")
	}
	return httpx.OK(w, map[string]any{"ok": true, "slot": slot.N, "choices": list})
}

// POST /admin/v1/crm/record/{et}/{id}/school-choices/{choiceID}/decline {reason} → {ok, choices}
func (m *Module) declineSchoolChoice(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in reasonIn
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	c, err := m.choicesCard(ctx, r)
	if err != nil {
		return err
	}
	choice, _, err := m.cardChoice(ctx, r, c)
	if err != nil {
		return err
	}
	if !c.info.canEdit {
		return errCantEdit
	}
	if choice.Status == "approved" {
		return httpx.NewError(http.StatusConflict, "already_approved", "This choice is already on the deal. Change it on the deal instead.")
	}
	reason := textIn(in.Reason, 1000)
	a := actualFrom(ctx)
	if _, err := m.d.DB.Exec(ctx, `update app.student_school_choices set status = 'declined', decline_reason = nullif($2, ''),
		decided_by = nullif($3, '')::uuid, decided_name = $4, decided_at = now() where id = $1`, choice.ID, reason, a.AccountID, a.Name); err != nil {
		return err
	}
	m.logAction(ctx, "school_choice.decline", 2, c.info.dealID, LogData{})
	body := choice.School.Name + ": зөвлөх тань өөр сургууль санал болгож байна."
	if reason != "" {
		body = choice.School.Name + ": " + reason
	}
	m.notifyChoice(ctx, c.student.ID, "Сургуулийн сонголт", body, "/my-schools")
	list, err := schoolChoicesOf(ctx, m.d.DB, c.student.ID, false)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "choices": list})
}

// notifyChoice: an alert that opens route (the student's list of universities, or the document box). A lost alert
// never fails the decision.
func (m *Module) notifyChoice(ctx context.Context, studentID, title, body, route string) {
	if m.notify == nil {
		return
	}
	if err := m.notify.Notify(ctx, studentID, "admin", title, body, map[string]any{"route": route}); err != nil {
		logWarn(ctx, "crm: school choice alert not sent", err)
	}
}

package crm

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Step 5 of the sync plan: our system does what Bitrix24's robots did. This is the first piece. When a D2 deal is
// confirmed (C7:WON, C9:WON), Bitrix24's robots 355 and 415 make one school item per chosen school, then set the
// deal's UF_CRM_AUTO_SLOTn_ITEMS flag so they never make it twice. With CRM_WON_ITEMS on, the dashboard makes those
// items itself and sends the flags with the stage move. The robots still run on the move, find the flags set and
// only send their e-mails (guarded by UF_CRM_AUTO_WON_RAN, which they still set). Nothing is switched off in
// Bitrix24, so turning CRM_WON_ITEMS off again gives the robots their job back.
//
// The mapping is the robots' own, read from the live portal on 19 Dec 2026 (and the same in the Dec 18 export).

// wonSlot is one school the student chose on the deal.
type wonSlot struct {
	school string // deal field: the chosen school (a list; each slot has its own)
	major  string // deal field: the major for that school
	lang   string // deal field: the language the school teaches in (a list, copied as its name)
	other  string // deal field: the school's name when it isn't in the list
	// Where it goes on the item.
	mnSchool, mnMajor string // 1046 (C7)
	krSchool, krMajor string // 1050 (C9)
}

var wonSlots = [5]wonSlot{
	{"UF_CRM_1785406192", "UF_CRM_1789722943", "UF_CRM_1795352324", "UF_CRM_1795444427",
		"UF_CRM_11_1785406270", "UF_CRM_11_1789723086", "UF_CRM_13_1786430297", "UF_CRM_13_1789723148"},
	{"UF_CRM_1785639619", "UF_CRM_1789722957", "UF_CRM_1795352351", "UF_CRM_1795444442",
		"UF_CRM_11_1785641792", "UF_CRM_11_1789723093", "UF_CRM_13_1786430324", "UF_CRM_13_1789723156"},
	{"UF_CRM_1785639651", "UF_CRM_1789722976", "UF_CRM_1795352374", "UF_CRM_1795444453",
		"UF_CRM_11_1785641824", "UF_CRM_11_1789723102", "UF_CRM_13_1786430340", "UF_CRM_13_1789723165"},
	{"UF_CRM_1785639689", "UF_CRM_1789723007", "UF_CRM_1795352400", "UF_CRM_1795444464",
		"UF_CRM_11_1785641852", "UF_CRM_11_1789723116", "UF_CRM_13_1786430379", "UF_CRM_13_1789723175"},
	{"UF_CRM_1785639714", "UF_CRM_1789723054", "UF_CRM_1795352431", "UF_CRM_1795444477",
		"UF_CRM_11_1785641877", "UF_CRM_11_1789723124", "UF_CRM_13_1786430399", "UF_CRM_13_1789723186"},
}

// noSecondSchool is the "none" option of the second school's list: the robots skip slot 2 when it's chosen.
const noSecondSchool = "987"

func wonSlotFlag(n int) string { return fmt.Sprintf("UF_CRM_AUTO_SLOT%d_ITEMS", n+1) }

// wonItemsStage: the stage moves that make school or course items (БАТАЛГААЖСАН of D2, C3 and C5).
func wonItemsStage(et int, stageID string) bool {
	return et == 2 && (stageID == "C7:WON" || stageID == "C9:WON" || courseWon(stageID))
}

// makesWonItems: this move is one where we make the school items, not the robot.
func (m *Module) makesWonItems(ctx context.Context, et int, it item, stageID string) bool {
	if !wonItemsStage(et, stageID) || str(it["stageId"]) == stageID {
		return false
	}
	// Our "robot ran" flag also stops robot 255's e-mail, so C3's items are ours only when its e-mail is too.
	if stageID == "C3:WON" && !m.emailsTakenOver(ctx, et, it, stageID, false) {
		return false
	}
	switch m.d.Config.CRMWonItems {
	case "all":
		return true
	case "test":
		return m.isTestStudent(ctx, it)
	}
	return false
}

// wonItem is one school item to make.
type wonItem struct {
	et     int
	fields map[string]any
	slot   int
}

// planWonItems lists the items robot 355 (C7) or 415 (C9) would make for this deal now, in the robot's order.
func (m *Module) planWonItems(ctx context.Context, p *Portal, deal item, stageID string, contact map[string]any) []wonItem {
	if courseWon(stageID) {
		items := courseWonItems(deal, stageID, contact)
		for _, w := range items {
			if w.et == spD4 {
				m.defaultD4Visa(ctx, p, w.fields)
			}
		}
		return items
	}
	get := func(code string) any { return deal[code] }
	printable := func(code string) string { return m.printable(ctx, p, code, deal[code]) }
	common := map[string]any{
		"assignedById": deal["assignedById"],
		"opened":       "Y",
		"companyId":    deal["companyId"],
		"contactId":    deal["contactId"],
	}
	last, name := jsString(contact["LAST_NAME"]), jsString(contact["NAME"])
	scores := fmt.Sprintf("TOPIK: %s | IELTS: %s | TOEFL: %s | %s", printable("UF_CRM_1795355454"),
		printable("UF_CRM_1795355675"), jsString(get("UF_CRM_1795355714")), jsString(get("UF_CRM_1795355741")))

	var out []wonItem
	for n, s := range wonSlots {
		if bxEmpty(get(s.school)) || !bxEmpty(get(wonSlotFlag(n))) || (n == 1 && jsString(get(s.school)) == noSecondSchool) {
			continue
		}
		lang := printable(s.lang)
		if stageID == "C7:WON" {
			f := clone(common)
			f["title"] = fmt.Sprintf("%s %s - %d", last, name, n+1)
			f["categoryId"], f["stageId"] = 25, "DT1046_25:NEW"
			f[s.mnSchool] = get(s.school)
			f["UF_CRM_11_1785658958"] = scores
			f["UF_CRM_11_1785659473"] = get("UF_CRM_1785654583")
			f["UF_CRM_11_1785659504"] = get("UF_CRM_1785654620")
			f["UF_CRM_11_1788612375"] = get("UF_CRM_1785657202")
			f[s.mnMajor] = get(s.major)
			f["UF_CRM_11_1795366736"] = lang
			f["UF_CRM_11_1795444574"] = get(s.other)
			out = append(out, wonItem{et: 1046, fields: f, slot: n})
			continue
		}
		// C9: one item in "1. МОНГОЛ" (33) and one in "2. СОЛОНГОС" (27).
		for _, cat := range []int{33, 27} {
			f := clone(common)
			if n == 0 && cat == 33 {
				f["title"] = strings.TrimSpace(fmt.Sprintf("%s %s | %s", last, name, phones(contact, "")))
			} else {
				f["title"] = strings.TrimSpace(fmt.Sprintf("%s %s %s", last, name, phones(contact, "WORK")))
			}
			f["categoryId"], f["stageId"] = cat, fmt.Sprintf("DT1050_%d:NEW", cat)
			f["UF_CRM_13_1786430257"] = get("UF_CRM_1785654620")
			f["UF_CRM_13_1786430284"] = "LEVEL: " + printable("UF_CRM_1779951119") + " | " + scores
			f[s.krSchool] = get(s.school)
			f["UF_CRM_13_1788612651"] = get("UF_CRM_1785657202")
			f["UF_CRM_13_1788959711"] = get("UF_CRM_1785654583")
			f[s.krMajor] = get(s.major)
			f["UF_CRM_13_1790556589"] = "DT1056_57:CLIENT"
			f["UF_CRM_13_1795353709"] = lang
			f["UF_CRM_13_1795444548"] = get(s.other)
			out = append(out, wonItem{et: 1050, fields: f, slot: n})
		}
	}
	return out
}

// makeWonItems makes the deal's school items and returns the flags to send with the stage move. When one fails, the
// flags of the slots already made are still returned with the error, so the robot doesn't make those twice.
func (m *Module) makeWonItems(ctx context.Context, p *Portal, deal item, stageID, token string) (map[string]any, error) {
	var contact map[string]any
	if id := num(deal["contactId"]); id > 0 {
		if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &contact); err != nil {
			return nil, err
		}
	}
	flags := map[string]any{}
	for _, w := range m.planWonItems(ctx, p, deal, stageID, contact) {
		var out struct {
			Item item `json:"item"`
		}
		params := map[string]any{"entityTypeId": w.et, "fields": w.fields, "useOriginalUfNames": "Y"}
		if err := m.copy.CallAs(ctx, token, "crm.item.add", params, &out); err != nil {
			// A C9 slot whose "1. МОНГОЛ" item was made keeps its flag: staff add the other by hand rather than
			// the robot making the first one twice.
			return flags, err
		}
		if w.slot >= 0 {
			flags[wonSlotFlag(w.slot)] = "Y"
		}
		m.logAction(ctx, "won.item", w.et, num(out.Item["id"]), LogData{Title: str(w.fields["title"]),
			Changes: []Change{{Code: "DEAL", Label: "Deal", After: num(deal["id"])}}})
		m.Bump(w.et)
	}
	if courseWon(stageID) {
		flags[fWonRan] = stageID
	}
	return flags, nil
}

// FieldNewItem carries a school item to make in a change saved here first, on the deal's queue: crmsync makes it with
// crm.item.add before the move after it. Value: {"entityTypeId": et, "fields": {...}}.
const FieldNewItem = "newItem"

// wonItemChanges are the deal's school items as changes to send before the move (template: the move's change), and
// the slot flags the move carries.
func (m *Module) wonItemChanges(ctx context.Context, p *Portal, deal item, stageID string, template Unsent) ([]Unsent, map[string]any, error) {
	var contact map[string]any
	if id := num(deal["contactId"]); id > 0 {
		if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &contact); err != nil {
			return nil, nil, err
		}
	}
	var out []Unsent
	flags := map[string]any{}
	for _, w := range m.planWonItems(ctx, p, deal, stageID, contact) {
		c := template
		c.Fields = map[string]any{FieldNewItem: map[string]any{"entityTypeId": w.et, "fields": w.fields}}
		c.Action = "won.item"
		c.Log = LogData{Title: str(w.fields["title"]), Changes: []Change{{Code: "NEW_ITEM", Label: "Сургуулийн карт", After: w.fields["title"]}}, Via: template.Via}
		out = append(out, c)
		if w.slot >= 0 {
			flags[wonSlotFlag(w.slot)] = "Y"
		}
	}
	if courseWon(stageID) {
		flags[fWonRan] = stageID // robots 255 and 265 skip their items and e-mail
	}
	return out, flags, nil
}

// printable is how a Bitrix24 robot writes a field as text ({=Document:X_PRINTABLE}, {=Document:X > printable}): a
// list option's name instead of its id.
func (m *Module) printable(ctx context.Context, p *Portal, code string, v any) string {
	return m.printableIn(ctx, p, 2, code, v)
}

// printableIn is printable for a field of any entity type.
func (m *Module) printableIn(ctx context.Context, p *Portal, et int, code string, v any) string {
	if bxEmpty(v) {
		return ""
	}
	id := jsString(first(v))
	d := p.Fields[strconv.Itoa(et)][code]
	if d == nil {
		return id
	}
	for _, o := range d.Items {
		if o.ID == id {
			return o.Value
		}
	}
	if d.IblockID != 0 {
		opts, _ := m.listOptions(ctx, d.IblockID)
		for _, o := range opts {
			if o.ID == id {
				return o.Value
			}
		}
	}
	return id
}

// phones: the contact's phone numbers of one kind ("" = all), as a robot prints them.
func phones(contact map[string]any, kind string) string {
	list, _ := contact["PHONE"].([]any)
	var out []string
	for _, x := range list {
		ph, _ := x.(map[string]any)
		if ph == nil || (kind != "" && str(ph["VALUE_TYPE"]) != kind) {
			continue
		}
		if v := strings.TrimSpace(str(ph["VALUE"])); v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, ", ")
}

// bxEmpty is a robot condition's "empty": nothing, 0 or an empty list.
func bxEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == "" || x == "0"
	case []any:
		return len(x) == 0
	case bool:
		return !x
	case float64:
		return x == 0
	}
	s := jsString(v)
	return s == "" || s == "0"
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m)+16)
	for k, v := range m {
		out[k] = v
	}
	return out
}

// sendWonFlags sends only the "item created" flags among fields, after the stage move carrying them failed.
func (m *Module) sendWonFlags(ctx context.Context, token string, et int, id int64, fields map[string]any) {
	flags := map[string]any{}
	for n := range wonSlots {
		if v, ok := fields[wonSlotFlag(n)]; ok {
			flags[wonSlotFlag(n)] = v
		}
	}
	if v, ok := fields[fWonRan]; ok { // a course item was made
		flags[fWonRan] = v
	}
	if len(flags) == 0 {
		return
	}
	if err := m.copy.CallAs(ctx, token, "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": flags, "useOriginalUfNames": "Y"}, nil); err != nil {
		logWarn(ctx, "crm: school item flags not saved", err)
	}
}

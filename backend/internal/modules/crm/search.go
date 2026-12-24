package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var nonDigits = regexp.MustCompile(`\D`)
var onlyDigits = regexp.MustCompile(`^\d+$`)

// maxFound is how many people one search looks up the records of.
const maxFound = 50

// GET /admin/v1/crm/search?q=: phone (or part of one), e-mail or name across everything this persona may read (top 40), without the
// Customer Center: our copy doesn't have it. Only the Customer Center's own people search there too, in Bitrix24.
func (m *Module) search(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		return httpx.OK(w, map[string]any{"rows": []any{}})
	}
	ctx := r.Context()
	p := personaFrom(ctx)
	var bx lister = m.copy
	ccTeam := slices.Contains(p.Teams, "cc")
	if ccTeam {
		bx = m.d.Bitrix
	}
	contactIDs, err := m.searchContacts(ctx, bx, q, ccTeam)
	if err != nil {
		return bitrixUnavailable(err)
	}

	var types []int
	scopes := ScopesFor(p)
	if EditsAll(p) {
		scopes = append(scopes, Scope{EntityTypeID: -1}) // a manager finds every student, whichever team's
	}
	for _, s := range scopes {
		ts := []int{s.EntityTypeID}
		if s.EntityTypeID == -1 {
			ts = []int{2, spSurgalt, spD4, spD2MN, spD2KR}
		}
		for _, t := range ts {
			if t != spSeasons && !slices.Contains(types, t) {
				types = append(types, t)
			}
		}
	}
	sel := []string{"id", "title", "stageId", "categoryId", "assignedById", "updatedTime", "contactId"}
	cmds := map[string]bitrix.Cmd{}
	for _, t := range types {
		// Plus the fields a team's scope filters on, for CanRead below.
		tsel := append(slices.Clone(sel), whereFields[t]...)
		filter := func(k string, v any) map[string]any {
			f := map[string]any{k: v}
			if t == 2 && !ccTeam {
				f["!categoryId"] = bitrix.PipelineCustomerCenter
			}
			return f
		}
		if !onlyDigits.MatchString(q) && !strings.Contains(q, "@") {
			cmds[fmt.Sprintf("t%d", t)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": t, "filter": filter("%title", q), "select": tsel, "useOriginalUfNames": "Y"}}
		}
		if len(contactIDs) > 0 {
			cmds[fmt.Sprintf("c%d", t)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": t, "filter": filter("@contactId", contactIDs), "select": tsel, "useOriginalUfNames": "Y"}}
		}
	}
	rows := []*Row{}
	if len(cmds) > 0 {
		res, err := bx.Batch(ctx, cmds)
		if err != nil {
			return bitrixUnavailable(err)
		}
		keys := make([]string, 0, len(res.Results))
		for k := range res.Results {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		seen := map[string]bool{}
		for _, k := range keys {
			t, _ := strconv.Atoi(k[1:])
			for _, it := range decodeItems(res.Results[k], "items") {
				key := fmt.Sprintf("%d:%d", t, num(it["id"]))
				ref := refOf(t, it)
				if seen[key] || !CanRead(p, ref) {
					continue
				}
				seen[key] = true
				rows = append(rows, &Row{Key: key, EntityTypeID: t, ID: num(it["id"]), Title: it["title"], StageID: ref.StageID,
					CategoryID: ref.CategoryID, AssignedByID: ref.AssignedByID, UpdatedTime: it["updatedTime"], ContactID: nullable(num(it["contactId"])),
					CanEdit: CanEdit(p, ref)})
			}
		}
	}
	sort.SliceStable(rows, func(a, b int) bool { return str(rows[a].UpdatedTime) > str(rows[b].UpdatedTime) })
	if len(rows) > 40 {
		rows = rows[:40]
	}
	if err := m.attachContacts(ctx, rows, nil); err != nil {
		return bitrixUnavailable(err)
	}
	return httpx.OK(w, map[string]any{"rows": rows})
}

// searchContacts finds the people a search names. Our copy finds part of a phone and the words of a name in any order.
// Bitrix24 is asked, in one batch, when the copy can't answer or the search is the Customer Center's, whose callers
// aren't in the copy; it finds only whole phone numbers.
func (m *Module) searchContacts(ctx context.Context, bx lister, q string, live bool) ([]int64, error) {
	var ids []int64
	addID := func(id int64) {
		if id != 0 && len(ids) < maxFound && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	words := strings.Fields(q)
	digits := nonDigits.ReplaceAllString(q, "")
	email, phone := strings.Contains(q, "@"), phoneText.MatchString(q) && len(digits) >= 4
	var inCopy []int64
	if !email {
		byName, byPhone := words, []string(nil)
		if phone {
			byName, byPhone = nil, phoneParts(q)
		}
		found, ok, err := m.copy.FindContacts(ctx, byName, byPhone, maxFound)
		if err != nil {
			return nil, err
		}
		inCopy, live = found, live || !ok
	}
	cmds := map[string]bitrix.Cmd{}
	byComm := func(kind string, values []string) bitrix.Cmd {
		return bitrix.Cmd{Method: "crm.duplicate.findbycomm", Params: map[string]any{"entity_type": "CONTACT", "type": kind, "values": values}}
	}
	switch {
	case email:
		cmds["email"] = byComm("EMAIL", []string{q})
	case !live:
	case phone && len(digits) >= 6:
		cmds["phone"] = byComm("PHONE", phoneSearchValues(digits))
	default:
		for i, f := range nameFilters(words) {
			cmds[fmt.Sprintf("n%02d", i)] = bitrix.Cmd{Method: "crm.contact.list", Params: map[string]any{"filter": f, "select": []string{"ID"}}}
		}
	}
	if len(cmds) == 0 {
		return inCopy, nil
	}
	found, err := bx.Batch(ctx, cmds)
	if err != nil {
		return nil, err
	}
	for _, k := range sortedKeys(found.Results) {
		if k == "email" || k == "phone" {
			var dup struct {
				Contact []json.Number `json:"CONTACT"`
			}
			_ = json.Unmarshal(found.Results[k], &dup)
			for _, id := range dup.Contact {
				addID(num(id))
			}
			continue
		}
		for _, x := range decodeItems(found.Results[k], "") {
			addID(num(x["ID"]))
		}
	}
	for _, id := range inCopy { // after Bitrix24's, which has the Customer Center's callers too
		addID(id)
	}
	return ids, nil
}

// nameFilters are Bitrix24's contact filters for a name: all of it in one field, or its words split between the first
// and last name, in either order.
func nameFilters(words []string) []map[string]any {
	all := strings.Join(words, " ")
	out := []map[string]any{{"%NAME": all}, {"%LAST_NAME": all}}
	for i := 1; i < len(words) && i <= 3; i++ {
		a, b := strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		out = append(out, map[string]any{"%NAME": a, "%LAST_NAME": b}, map[string]any{"%NAME": b, "%LAST_NAME": a})
	}
	return out
}

// phoneText: a search that is a phone number or part of one, in any way people write it.
var phoneText = regexp.MustCompile(`^\+?[\d\s().-]+$`)

// phoneParts: the digits to look for inside the stored numbers. The same rule as phoneMatches in
// apps/admin/shared/text.ts, plus a start typed with its country code ("+976 9911") or the Korean 0 ("010-1234").
func phoneParts(q string) []string {
	digits := nonDigits.ReplaceAllString(q, "")
	out := []string{digits}
	core := digits
	n, plus := len(digits), strings.HasPrefix(q, "+")
	switch {
	case strings.HasPrefix(digits, "976") && (n == 11 || plus):
		core = digits[3:]
	case strings.HasPrefix(digits, "82") && (n == 11 || n == 12 || plus):
		core = digits[2:]
	case strings.HasPrefix(digits, "010"), strings.HasPrefix(digits, "0") && (n == 10 || n == 11):
		core = digits[1:]
	}
	if len(core) >= 4 && core != digits {
		out = append(out, core)
	}
	return out
}

// phoneSearchValues: the forms a number may be stored in on the contact card. Bitrix24 matches phones by their
// digits as stored, so "99112233" doesn't find a card saved as "+976 9911 2233" (and the other way round), nor
// "010-1234-5678" one saved as "+82 10 1234 5678". Staff type whichever form they have in front of them.
func phoneSearchValues(digits string) []string {
	out := []string{}
	add := func(v string) {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	add(digits)
	switch {
	case len(digits) == 8: // Mongolian local number
		add("976" + digits)
	case strings.HasPrefix(digits, "976") && len(digits) == 11:
		add(digits[3:])
	case strings.HasPrefix(digits, "0") && len(digits) >= 10 && len(digits) <= 11: // Korean, 010-1234-5678
		add("82" + digits[1:])
	case strings.HasPrefix(digits, "82") && len(digits) >= 11 && len(digits) <= 12: // Korean, +82 10 1234 5678
		add("0" + digits[2:])
		add(digits[2:])
	case strings.HasPrefix(digits, "10") && len(digits) == 10: // Korean mobile without the 0
		add("0" + digits)
		add("82" + digits)
	}
	// Also with a plus, in case a portal keeps it in the index.
	for _, v := range slices.Clone(out) {
		if strings.HasPrefix(v, "976") || strings.HasPrefix(v, "82") {
			add("+" + v)
		}
	}
	return out
}

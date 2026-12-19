package crm

// The home screen's warm bits: this week's wins (students who reached a big milestone) and how
// many students the person helped move forward. Never a ranking: the count is only ever the person's own (or, for
// a manager, the whole team's together), and nobody else's number is sent.

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const maxWins = 12

type win struct {
	Key       string  `json:"key"`
	First     string  `json:"first"`
	School    *string `json:"school"`
	Milestone string  `json:"milestone"`
	At        string  `json:"at"`
	Mine      bool    `json:"mine"`
	Dest      string  `json:"dest"`
}

type cheerOut struct {
	Wins   []win `json:"wins"`
	Helped struct {
		Count int    `json:"count"`
		Scope string `json:"scope"` // me | team | all
	} `json:"helped"`
}

func journeyTeams() []*Team {
	var out []*Team
	for i := range rules.Teams {
		if rules.Teams[i].Workspace == "consultant" {
			out = append(out, &rules.Teams[i])
		}
	}
	return out
}

// GET /admin/v1/crm/cheer?team=
func (m *Module) cheer(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	var team *Team
	if t := TeamByID(r.URL.Query().Get("team")); t != nil && (p.Role == RoleAdmin || slices.Contains(p.Teams, t.ID)) {
		team = t
	}
	bid := "-"
	if p.BitrixUserID != nil {
		bid = fmt.Sprint(*p.BitrixUserID)
	}
	teamID := "-"
	if team != nil {
		teamID = team.ID
	}
	key := fmt.Sprintf("cheer:%s:%s:%s:%s:%s", teamID, p.Role, bid, p.Email, actualFrom(ctx).AccountID)
	if v, ok := m.cache.get(key); ok {
		return httpx.OK(w, v)
	}
	portal := m.portalNow(ctx, false).Portal
	since := time.Now().Add(-7 * 24 * time.Hour).UTC()
	winTeams := journeyTeams()
	if team != nil && team.Workspace == "consultant" {
		winTeams = []*Team{team}
	}
	out := cheerOut{}
	var err error
	if out.Wins, err = m.weekWins(ctx, portal, p, winTeams, since); err != nil {
		return bitrixUnavailable(err)
	}
	if err := m.helped(ctx, portal, p, team, since, &out); err != nil {
		return err
	}
	m.cache.put(key, out, 2*time.Minute)
	return httpx.OK(w, out)
}

func schoolCodes(et int) []string {
	codes := slices.Clone(rules.Schools.Fields[fmt.Sprint(et)])
	for _, c := range rules.Schools.Fields[fmt.Sprint(et)] {
		if n := otherNameFor(c); n != "" {
			codes = append(codes, n)
		}
	}
	return codes
}

func schoolValue(it item, et int) (code, value string, ok bool) {
	for _, c := range rules.Schools.Fields[fmt.Sprint(et)] {
		v := it[c]
		if list, isList := v.([]any); isList {
			v = nil
			if len(list) > 0 {
				v = list[0]
			}
		}
		s := jsString(v)
		if v != nil && s != "" && s != "0" {
			return c, s, true
		}
	}
	return "", "", false
}

type etItem struct {
	item
	et int
}

func (m *Module) weekWins(ctx context.Context, portal *Portal, p Persona, teams []*Team, since time.Time) ([]win, error) {
	pipes := map[[2]int]bool{}
	for _, t := range teams {
		for _, s := range t.Scopes {
			pipes[pipeKey(s.EntityTypeID, s.CategoryID)] = true
		}
	}
	byType := map[int][]string{}
	var types []int
	for _, stages := range rules.Milestones {
		for _, stageID := range stages {
			pipe := portal.PipelineOfStage(stageID)
			if pipe == nil || !pipes[pipeKey(pipe.EntityTypeID, pipe.CategoryID)] {
				continue
			}
			if byType[pipe.EntityTypeID] == nil {
				types = append(types, pipe.EntityTypeID)
			}
			byType[pipe.EntityTypeID] = append(byType[pipe.EntityTypeID], stageID)
		}
	}
	if len(types) == 0 {
		return []win{}, nil
	}
	cmds := map[string]bitrix.Cmd{}
	for et, stages := range byType {
		sel := append([]string{"id", "stageId", "categoryId", "assignedById", "movedTime", "contactId", "parentId2"}, schoolCodes(et)...)
		cmds[fmt.Sprintf("w%d", et)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": et,
			"filter": map[string]any{"@stageId": stages, ">=movedTime": since.Format(time.RFC3339)}, "order": map[string]string{"movedTime": "DESC"},
			"useOriginalUfNames": "Y", "select": sel}}
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		return nil, err
	}
	var items []etItem
	slices.Sort(types)
	for _, et := range types {
		for _, it := range decodeItems(res.Results[fmt.Sprintf("w%d", et)], "items") {
			items = append(items, etItem{it, et})
		}
	}
	slices.SortStableFunc(items, func(a, b etItem) int { return strings.Compare(str(b.item["movedTime"]), str(a.item["movedTime"])) })

	// One win per student and milestone, and a mix of milestones (a week of many contracts still shows its visas).
	seen := map[string]bool{}
	var order []string
	groups := map[string][]etItem{}
	for _, it := range items {
		ms := milestoneOf(str(it.item["stageId"]))
		who := jsString(it.item["contactId"])
		if who == "" || who == "0" {
			who = fmt.Sprintf("%d:%d", it.et, num(it.item["id"]))
		}
		if ms == "" || seen[who+":"+ms] {
			continue
		}
		seen[who+":"+ms] = true
		if groups[ms] == nil {
			order = append(order, ms)
		}
		groups[ms] = append(groups[ms], it)
	}
	var picked []etItem
	for i := 0; len(picked) < maxWins; i++ {
		found := false
		for _, ms := range order {
			if g := groups[ms]; i < len(g) {
				found = true
				if len(picked) < maxWins {
					picked = append(picked, g[i])
				}
			}
		}
		if !found {
			break
		}
	}
	if len(picked) == 0 {
		return []win{}, nil
	}

	// First names, and the parent deal's school for items that don't carry their own.
	// Robots leave parentId2 empty, so the deal is mostly found by contact (student_link.go).
	var contactIDs, parentIDs, byContact []int64
	for _, x := range picked {
		if id := num(x.item["contactId"]); id != 0 && !slices.Contains(contactIDs, id) {
			contactIDs = append(contactIDs, id)
		}
		if _, _, own := schoolValue(x.item, x.et); x.et != 2 && !own {
			if id := num(x.item["parentId2"]); id != 0 && !slices.Contains(parentIDs, id) {
				parentIDs = append(parentIDs, id)
			} else if c := num(x.item["contactId"]); id == 0 && c != 0 && !slices.Contains(byContact, c) {
				byContact = append(byContact, c)
			}
		}
	}
	more := map[string]bitrix.Cmd{}
	if len(contactIDs) > 0 {
		more["contacts"] = bitrix.Cmd{Method: "crm.contact.list", Params: map[string]any{"filter": map[string]any{"@ID": contactIDs}, "select": []string{"ID", "NAME"}}}
	}
	if len(parentIDs) > 0 {
		more["parents"] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2, "filter": map[string]any{"@id": parentIDs},
			"select": append([]string{"id"}, schoolCodes(2)...), "useOriginalUfNames": "Y"}}
	}
	if len(byContact) > 0 {
		more["contactDeals"] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2,
			"filter": map[string]any{"@contactId": byContact, "@categoryId": studentPipelines}, "order": map[string]string{"id": "DESC"},
			"select": append([]string{"id", "contactId"}, schoolCodes(2)...), "useOriginalUfNames": "Y"}}
	}
	extra := bitrix.BatchResult{}
	if len(more) > 0 {
		if extra, err = m.copy.Batch(ctx, more); err != nil {
			return nil, err
		}
	}
	names := map[int64]string{}
	for _, c := range decodeItems(extra.Results["contacts"], "") {
		names[num(c["ID"])] = strings.TrimFunc(str(c["NAME"]), isJSSpace)
	}
	parents := map[int64]item{}
	for _, d := range decodeItems(extra.Results["parents"], "items") {
		parents[num(d["id"])] = d
	}
	contactDeal := map[int64]item{} // the contact's newest deal
	for _, d := range decodeItems(extra.Results["contactDeals"], "items") {
		if c := num(d["contactId"]); contactDeal[c] == nil {
			contactDeal[c] = d
		}
	}
	schoolName := m.schoolResolver(ctx, portal)
	out := []win{}
	for _, x := range picked {
		var school *string
		if code, v, ok := schoolValue(x.item, x.et); ok {
			school = schoolName(x.et, code, v, x.item)
		} else if par := parents[num(x.item["parentId2"])]; par != nil || (x.et != 2 && contactDeal[num(x.item["contactId"])] != nil) {
			if par == nil {
				par = contactDeal[num(x.item["contactId"])]
			}
			if code, v, ok := schoolValue(par, 2); ok {
				school = schoolName(2, code, v, par)
			}
		}
		first := names[num(x.item["contactId"])]
		if first == "" {
			continue
		}
		out = append(out, win{Key: fmt.Sprintf("%d:%d", x.et, num(x.item["id"])), First: first, School: school,
			Milestone: milestoneOf(str(x.item["stageId"])), At: str(x.item["movedTime"]),
			Mine: p.BitrixUserID != nil && num(x.item["assignedById"]) == *p.BitrixUserID, Dest: destinationOf(x.et, int(num(x.item["categoryId"])))})
	}
	return out, nil
}

// schoolResolver: school list value → its short name; "Бусад" → the typed name. Unreadable lists give no name.
func (m *Module) schoolResolver(ctx context.Context, portal *Portal) func(et int, code, value string, it item) *string {
	lists := map[int]map[string]string{}
	for et, codes := range rules.Schools.Fields {
		for _, c := range codes {
			f := portal.Fields[et][c]
			if f == nil || f.IblockID == 0 || lists[f.IblockID] != nil {
				continue
			}
			byID := map[string]string{}
			if opts, err := m.listOptions(ctx, f.IblockID); err == nil {
				for _, o := range opts {
					byID[o.ID] = o.Value
				}
			}
			lists[f.IblockID] = byID
		}
	}
	return func(et int, code, value string, it item) *string {
		def := portal.Fields[fmt.Sprint(et)][code]
		label := ""
		if def != nil && def.IblockID != 0 {
			label = lists[def.IblockID][value]
		} else if def != nil {
			for _, x := range def.Items {
				if x.ID == value {
					label = x.Value
				}
			}
		}
		if label == "" {
			return nil
		}
		if isOtherOption(label) {
			typed := strings.TrimFunc(jsString(it[otherNameFor(code)]), isJSSpace)
			if typed == "" {
				return nil
			}
			s := shortSchool(typed)
			return &s
		}
		s := shortSchool(label)
		return &s
	}
}

// helped: students moved forward this week, by the person (or their team, for a manager; everyone, for an admin).
func (m *Module) helped(ctx context.Context, portal *Portal, p Persona, team *Team, since time.Time, out *cheerOut) error {
	scope := "me"
	var scopes []Scope
	mine := false
	switch {
	case team != nil && team.Workspace == "consultant":
		for _, s := range team.Scopes {
			if s.Access == "edit" {
				scopes = append(scopes, s)
			}
		}
		if p.Role == RoleManager || p.Role == RoleAdmin {
			scope = "team"
		} else {
			mine = true
		}
	case team == nil && p.Role == RoleAdmin:
		for _, t := range journeyTeams() {
			for _, s := range t.Scopes {
				if s.Access == "edit" {
					scopes = append(scopes, s)
				}
			}
		}
		scope = "all"
	}
	if mine && p.BitrixUserID == nil {
		scopes = nil
	}
	students := map[string]bool{}
	studentOf := map[string]string{}
	seenPipe := map[[2]int]bool{}
	for _, s := range scopes {
		k := pipeKey(s.EntityTypeID, s.CategoryID)
		if seenPipe[k] {
			continue
		}
		seenPipe[k] = true
		filter := map[string]any{"categoryId": s.CategoryID, ">=movedTime": since.Format(time.RFC3339)}
		if mine {
			filter["assignedById"] = *p.BitrixUserID
		}
		items, err := m.listItems(ctx, s.EntityTypeID, filter, []string{"id", "stageId", "contactId", "parentId2"}, map[string]string{"movedTime": "DESC"}, 500)
		if err != nil {
			continue // as the Worker: a failed pipeline counts nothing
		}
		for _, it := range items {
			key := fmt.Sprintf("%d:%d", s.EntityTypeID, num(it["id"]))
			who := key
			if c := num(it["contactId"]); c != 0 {
				who = fmt.Sprintf("c%d", c)
			} else if d := num(it["parentId2"]); d != 0 {
				who = fmt.Sprintf("d%d", d)
			}
			studentOf[key] = who
			if st := portal.StageOf(str(it["stageId"])); st == nil || st.Semantics != "failure" {
				students[who] = true
			}
		}
	}
	// What the person moved here themselves (accountants confirming payments, documents ticked through…).
	if scope == "me" {
		rows, err := m.d.DB.Query(ctx, `select distinct target from app.audit_log
			where actor_id = $1 and action = 'stage' and target like 'crm:%' and created_at >= $2
			  and coalesce((data->>'ok')::boolean, true)`, actualFrom(ctx).AccountID, since)
		if err != nil {
			return err
		}
		for rows.Next() {
			var target string
			if rows.Scan(&target) == nil {
				key := strings.TrimPrefix(target, "crm:")
				if who, ok := studentOf[key]; ok {
					students[who] = true
				} else {
					students[key] = true
				}
			}
		}
		rows.Close()
	}
	out.Helped.Count, out.Helped.Scope = len(students), scope
	return nil
}

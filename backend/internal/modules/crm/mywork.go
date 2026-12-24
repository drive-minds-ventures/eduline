package crm

// My work: the person's open records, what each needs before its next stage, and their Bitrix24 tasks.

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// zeroIsEmpty: the types whose value is a record's number, so Bitrix24 sends 0 for none (a school nobody picked).
var zeroIsEmpty = []string{"boolean", "iblock_element", "enumeration", "employee", "crm", "crm_status"}

// isEmpty: Bitrix24's idea of an unfilled field (shared/portal.ts isEmpty).
func isEmpty(v any, typ string) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == "" || (typ == "boolean" && x == "N") || (x == "0" && slices.Contains(zeroIsEmpty, typ))
	case bool:
		return !x
	case []any:
		for _, e := range x {
			if !isEmpty(e, typ) {
				return false
			}
		}
		return true
	case json.Number:
		return x.String() == "0" && slices.Contains(zeroIsEmpty, typ)
	case float64:
		return x == 0 && slices.Contains(zeroIsEmpty, typ)
	}
	return false
}

type workRow struct {
	*Row
	Next    *stageRef `json:"next"`
	Missing []string  `json:"missing"`
	Stale   bool      `json:"stale"`
}

type stageRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GET /admin/v1/crm/mywork
func (m *Module) mywork(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	if p.BitrixUserID == nil {
		return httpx.OK(w, map[string]any{"needsUser": true, "rows": []any{}, "tasks": []any{}})
	}
	portal := m.portalNow(ctx, false).Portal
	scopes := scopesForQuery(p, ListQuery{Active: true})
	var cols []string
	var ets []int
	add := func(c string) {
		if !slices.Contains(cols, c) {
			cols = append(cols, c)
		}
	}
	for _, s := range scopes {
		if !containsInt(ets, s.EntityTypeID) {
			ets = append(ets, s.EntityTypeID)
		}
		if pipe := portal.PipelineOf(s.EntityTypeID, s.CategoryID); pipe != nil {
			for _, st := range pipe.Stages {
				for _, code := range portal.RequiredAt(s.EntityTypeID, s.CategoryID, st.ID) {
					if strings.HasPrefix(code, "UF_") && len(cols) < 60 {
						add(code)
					}
				}
			}
		}
	}
	// School fields and their "Бусад" name fields, so a school set to Бусад with no name counts as missing.
	for et, fields := range rules.Schools.OtherName {
		if !slices.ContainsFunc(scopes, func(s Scope) bool { return jsString(s.EntityTypeID) == et }) {
			continue
		}
		for school, name := range fields {
			add(school)
			add(name)
		}
	}
	add(rules.KR.SchoolField)
	add(rules.KR.OtherName)
	// The university a stage or field belongs to (Soongsil's property step), so other students' next step passes over it.
	for et, main := range rules.SchoolOnly.MainSchoolField {
		if slices.ContainsFunc(scopes, func(s Scope) bool { return jsString(s.EntityTypeID) == et }) {
			add(main)
		}
	}
	list, err := m.listRecords(ctx, portal, p, ListQuery{Mine: true, Active: true, Columns: cols})
	if err != nil {
		return bitrixUnavailable(err)
	}
	isOther := m.otherChecker(ctx, portal, ets)
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	spa, krPipe := rules.KR.SPA["ET"], rules.KR.SPA["KR"]
	isKrApp := func(r *Row) bool { return r.EntityTypeID == spa && r.CategoryID == krPipe }

	// Seoul applications follow their university's own step order, not the pipeline's stage order.
	var keys []string
	for _, r := range list.Rows {
		if k := schoolKey(r.Values); isKrApp(r) && k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	prefs := map[string]StepPrefs{}
	if len(keys) > 0 {
		rows, err := m.d.DB.Query(ctx, `select school_key, steps from app.crm_school_prefs where steps is not null and school_key = any($1)`, keys)
		if err != nil {
			return err
		}
		for rows.Next() {
			var k string
			var raw []byte
			if rows.Scan(&k, &raw) == nil {
				prefs[k] = cleanPrefs(raw)
			}
		}
		rows.Close()
	}
	krNext := func(r *Row) *Stage {
		pr, ok := prefs[schoolKey(r.Values)]
		if !ok {
			pr = cleanPrefs(nil)
		}
		steps := stepsFor(pr)
		cur := currentStep(steps, r.StageID, "")
		for i, s := range steps {
			if s.Key == cur && cur != "" && i+1 < len(steps) && steps[i+1].Stage != nil {
				return portal.StageOf(*steps[i+1].Stage)
			}
		}
		return nil
	}
	out := make([]workRow, 0, len(list.Rows))
	for _, r := range list.Rows {
		var next *Stage
		var skipped map[string]bool
		if isKrApp(r) {
			next = krNext(r)
		} else if pipe := portal.PipelineOf(r.EntityTypeID, r.CategoryID); pipe != nil {
			skips := Skips{}
			if hasSchoolOnly(r.EntityTypeID, r.CategoryID) {
				skips = skipsFor(r.EntityTypeID, r.CategoryID, m.schoolNames(ctx, portal, r.EntityTypeID, r.Values))
			}
			next = nextStageSkipping(pipe, r.StageID, skips.Stages)
			skipped = skips.Fields
		}
		wr := workRow{Row: r, Missing: []string{}}
		if next != nil {
			wr.Next = &stageRef{ID: next.ID, Name: next.Name}
			defs := portal.Fields[jsString(r.EntityTypeID)]
			for _, code := range portal.RequiredAt(r.EntityTypeID, r.CategoryID, next.ID) {
				typ := ""
				if defs[code] != nil {
					typ = defs[code].Type
				}
				if strings.HasPrefix(code, "UF_") && !skipped[code] && isEmpty(r.Values[code], typ) {
					wr.Missing = append(wr.Missing, code)
				}
			}
			for _, code := range otherNamesMissing(r.EntityTypeID, r.Values, isOther) {
				if defs[code] != nil {
					wr.Missing = append(wr.Missing, code)
				}
			}
		}
		if t, err := time.Parse(time.RFC3339, str(r.UpdatedTime)); err == nil && t.Before(weekAgo) {
			wr.Stale = true
		}
		out = append(out, wr)
	}

	tasks := []map[string]any{}
	var t struct {
		Tasks []map[string]any `json:"tasks"`
	}
	if err := m.copy.Call(ctx, "tasks.task.list", map[string]any{
		"filter": map[string]any{"RESPONSIBLE_ID": *p.BitrixUserID, "!REAL_STATUS": []int{4, 5}},
		"select": []string{"ID", "TITLE", "DEADLINE", "STATUS", "UF_CRM_TASK"}, "order": map[string]string{"DEADLINE": "ASC"}}, &t); err == nil {
		for _, x := range t.Tasks {
			pick := func(a, b string) any {
				if v, ok := x[a]; ok && v != nil {
					return v
				}
				return x[b]
			}
			crm := pick("ufCrmTask", "UF_CRM_TASK")
			if crm == nil {
				crm = []any{}
			}
			tasks = append(tasks, map[string]any{"id": num(pick("id", "ID")), "title": pick("title", "TITLE"), "deadline": pick("deadline", "DEADLINE"), "crm": crm})
		}
	} // the tasks scope may be missing from the webhook: that's fine
	return httpx.OK(w, map[string]any{"rows": out, "tasks": tasks})
}

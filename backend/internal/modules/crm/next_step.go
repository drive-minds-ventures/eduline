package crm

// What a record needs next: its next stage and the required fields still empty for it. Every list (GET records) and
// "my work" send the same answer, so a student never shows two different next steps.

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// NextStep is on every row of a list. Next is null at the end of a pipeline and on a record the person can't edit.
type NextStep struct {
	Next    *stageRef `json:"next"`
	Missing []string  `json:"missing"`
}

type stageRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// stepColumns: the fields a pipeline's next steps are worked out from.
func stepColumns(portal *Portal, et, categoryID int) []string {
	var cols []string
	add := func(c string) {
		if c != "" && !slices.Contains(cols, c) {
			cols = append(cols, c)
		}
	}
	if pipe := portal.PipelineOf(et, categoryID); pipe != nil {
		for _, st := range pipe.Stages {
			for _, code := range portal.RequiredAt(et, categoryID, st.ID) {
				if strings.HasPrefix(code, "UF_") {
					add(code)
				}
			}
		}
	}
	// School fields and their "Бусад" name fields, so a school set to Бусад with no name counts as missing.
	names := rules.Schools.OtherName[jsString(et)]
	for _, school := range sortedKeys(names) {
		add(school)
		add(names[school])
	}
	if et == rules.KR.SPA["ET"] {
		add(rules.KR.SchoolField)
		add(rules.KR.OtherName)
	}
	// The university a stage or field belongs to (Soongsil's property step), so other students' next step passes over it.
	add(rules.SchoolOnly.MainSchoolField[jsString(et)])
	return cols
}

// addNextSteps fills NextStep on rows whose work values are read. A field the person may not see is never named as
// missing: whether it is filled in isn't theirs to know.
func (m *Module) addNextSteps(ctx context.Context, portal *Portal, p Persona, rows []*Row) error {
	spa, krPipe := rules.KR.SPA["ET"], rules.KR.SPA["KR"]
	isKrApp := func(r *Row) bool { return r.EntityTypeID == spa && r.CategoryID == krPipe }
	var ets []int
	hidden := map[int]map[string]bool{}
	var keys []string
	for _, r := range rows {
		if hidden[r.EntityTypeID] == nil {
			ets = append(ets, r.EntityTypeID)
			hidden[r.EntityTypeID] = HiddenFor(portal, p, r.EntityTypeID)
		}
		if k := schoolKey(r.work); isKrApp(r) && k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if len(ets) == 0 {
		return nil
	}
	isOther := m.otherChecker(ctx, portal, ets)

	// Seoul applications follow their university's own step order, not the pipeline's stage order.
	prefs, err := m.stepPrefs(ctx, keys)
	if err != nil {
		return err
	}
	krNext := func(r *Row) *Stage {
		pr, ok := prefs[schoolKey(r.work)]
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
	required := map[string][]string{} // by pipeline and stage; a list has many rows at the same one
	for _, r := range rows {
		step := &NextStep{Missing: []string{}}
		r.NextStep = step
		if !r.CanEdit {
			continue
		}
		var next *Stage
		var skipped map[string]bool
		if isKrApp(r) {
			next = krNext(r)
		} else if pipe := portal.PipelineOf(r.EntityTypeID, r.CategoryID); pipe != nil {
			skips := Skips{}
			if hasSchoolOnly(r.EntityTypeID, r.CategoryID) {
				skips = skipsFor(r.EntityTypeID, r.CategoryID, m.schoolNames(ctx, portal, r.EntityTypeID, r.work))
			}
			next = nextStageSkipping(pipe, r.StageID, skips.Stages)
			skipped = skips.Fields
		}
		if next == nil {
			continue
		}
		step.Next = &stageRef{ID: next.ID, Name: next.Name}
		defs := portal.Fields[jsString(r.EntityTypeID)]
		at := fmt.Sprintf("%d:%d:%s", r.EntityTypeID, r.CategoryID, next.ID)
		if _, ok := required[at]; !ok {
			required[at] = portal.RequiredAt(r.EntityTypeID, r.CategoryID, next.ID)
		}
		for _, code := range required[at] {
			typ := ""
			if defs[code] != nil {
				typ = defs[code].Type
			}
			if strings.HasPrefix(code, "UF_") && !skipped[code] && !hidden[r.EntityTypeID][code] && isEmpty(r.work[code], typ) {
				step.Missing = append(step.Missing, code)
			}
		}
		for _, code := range otherNamesMissing(r.EntityTypeID, r.work, isOther) {
			if defs[code] != nil && !hidden[r.EntityTypeID][code] && !slices.Contains(step.Missing, code) {
				step.Missing = append(step.Missing, code)
			}
		}
		slices.Sort(step.Missing) // RequiredAt has no order of its own
	}
	return nil
}

// stepPrefs: the universities' own step orders, by school key.
func (m *Module) stepPrefs(ctx context.Context, keys []string) (map[string]StepPrefs, error) {
	prefs := map[string]StepPrefs{}
	if len(keys) == 0 {
		return prefs, nil
	}
	rows, err := m.d.DB.Query(ctx, `select school_key, steps from app.crm_school_prefs where steps is not null and school_key = any($1)`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return nil, err
		}
		prefs[k] = cleanPrefs(raw)
	}
	return prefs, rows.Err()
}

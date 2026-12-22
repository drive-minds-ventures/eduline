package files

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

func (m *Module) indexFilters(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	caller := callerFrom(ctx)
	persona := caller.Persona

	// Mirror health status (1 hour staleness threshold matches crmsync/serve.go).
	const expectedMirrorTypes = 5
	var fullCount, checkedCount int
	var minChecked *time.Time
	if err := m.d.DB.QueryRow(ctx, `
		select count(full_at), count(checked_at), min(checked_at)
		from app.crm_sync_state
		where entity_type_id in (2, 1038, 1042, 1046, 1050)`).Scan(&fullCount, &checkedCount, &minChecked); err != nil {
		return err
	}
	mirrorReady := fullCount == expectedMirrorTypes
	mirrorStale := checkedCount < expectedMirrorTypes || minChecked == nil || time.Since(*minChecked) > time.Hour

	type schoolOpt struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	schoolMap := map[string]*schoolOpt{}
	addSchool := func(k, nm string, n int) {
		if k == "" || nm == "" {
			return
		}
		if cur, ok := schoolMap[k]; ok {
			cur.Count += n
		} else {
			schoolMap[k] = &schoolOpt{Key: k, Name: nm, Count: n}
		}
	}

	args := []any{}
	scopeSQL := buildFacetScopeSQL(persona, "f", &args)
	sRows, err := m.d.DB.Query(ctx, `
		select k, min(nm), count(*)
		from (
			select unnest(f.school_keys) as k, unnest(f.school_names) as nm
			from app.crm_application_facets f
			where `+scopeSQL+`
		) s
		where k <> ''
		group by k`, args...)
	if err != nil {
		return err
	}
	for sRows.Next() {
		var k, nm string
		var cnt int
		if err := sRows.Scan(&k, &nm, &cnt); err != nil {
			sRows.Close()
			return err
		}
		addSchool(k, nm, cnt)
	}
	sRows.Close()
	if err := sRows.Err(); err != nil {
		return err
	}

	// Pre-contract school choices.
	cArgs := []any{}
	cScope := buildFacetScopeSQL(persona, "f", &cArgs)
	cCond := "true"
	if !crm.IsAdmin(persona) {
		if slices.Contains(persona.Teams, "surgalt") {
			cCond = fmt.Sprintf(`(exists(select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s) or (s.bitrix_contact_id is null and s.group_id = 'academy'))`, cScope)
		} else {
			cCond = fmt.Sprintf(`exists(select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s)`, cScope)
		}
	}
	chRows, err := m.d.DB.Query(ctx, `
		select sc.slug, sc.name, count(distinct c.student_id)
		from app.student_school_choices c
		join app.schools sc on sc.id = c.school_id
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where c.status <> 'declined' and `+cCond+`
		group by sc.slug, sc.name`, cArgs...)
	if err != nil {
		return err
	}
	for chRows.Next() {
		var k, nm string
		var cnt int
		if err := chRows.Scan(&k, &nm, &cnt); err != nil {
			chRows.Close()
			return err
		}
		addSchool(k, nm, cnt)
	}
	chRows.Close()
	if err := chRows.Err(); err != nil {
		return err
	}

	// Schools tagged on staff files (kind = 'file') visible to caller.
	adminAll := caller.isAdmin() && !caller.ViewAs
	tArgs := []any{}
	tRootCond := accessibleRootCond(adminAll, caller, &tArgs)
	tRows, err := m.d.DB.Query(ctx, `
		with recursive acc(id, kind, school_key, school_name, depth) as (
			select n.id, n.kind, n.school_key, n.school_name, 0
			from app.fs_nodes n
			where n.deleted_at is null and `+tRootCond+`
			union all
			select c.id, c.kind, coalesce(c.school_key, a.school_key), coalesce(c.school_name, a.school_name), a.depth + 1
			from acc a join app.fs_nodes c on c.parent_id = a.id and c.deleted_at is null
			where a.depth < 32
		) cycle id set is_cycle using path,
		dedup as (
			select distinct on (id) id, kind, school_key, school_name
			from acc
			where not is_cycle and kind = 'file'
			order by id, depth desc
		)
		select school_key, min(school_name), count(*)
		from dedup
		where school_key is not null and school_key <> ''
		group by school_key`, tArgs...)
	if err != nil {
		return err
	}
	for tRows.Next() {
		var k, nm string
		var cnt int
		if err := tRows.Scan(&k, &nm, &cnt); err != nil {
			tRows.Close()
			return err
		}
		addSchool(k, nm, cnt)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return err
	}

	schools := make([]schoolOpt, 0, len(schoolMap))
	for _, s := range schoolMap {
		schools = append(schools, *s)
	}
	sort.Slice(schools, func(i, j int) bool {
		if schools[i].Count != schools[j].Count {
			return schools[i].Count > schools[j].Count
		}
		return schools[i].Name < schools[j].Name
	})

	// Pipelines & stages from Snapshot enriched by accessible facets.
	type stageOpt struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	type pipeOpt struct {
		Key          string     `json:"key"`
		EntityTypeID int        `json:"entityTypeId"`
		CategoryID   int        `json:"categoryId"`
		Name         string     `json:"name"`
		Stages       []stageOpt `json:"stages"`
	}
	snap := crm.Snapshot()
	pipeNames := map[string]string{}
	pipeStages := map[string][]stageOpt{}
	for _, p := range snap.Pipelines {
		pk := fmt.Sprintf("%d:%d", p.EntityTypeID, p.CategoryID)
		pipeNames[pk] = p.Name
		for _, st := range p.Stages {
			pipeStages[pk] = append(pipeStages[pk], stageOpt{ID: st.ID, Name: st.Name})
		}
	}

	pArgs := []any{}
	pScope := buildFacetScopeSQL(persona, "f", &pArgs)
	pRows, err := m.d.DB.Query(ctx, `
		select distinct f.entity_type_id, f.category_id
		from app.crm_application_facets f
		where `+pScope+`
		order by 1, 2`, pArgs...)
	if err != nil {
		return err
	}
	pipelines := []pipeOpt{}
	for pRows.Next() {
		var et, cat int
		if err := pRows.Scan(&et, &cat); err != nil {
			pRows.Close()
			return err
		}
		pk := fmt.Sprintf("%d:%d", et, cat)
		nm := pipeNames[pk]
		if nm == "" {
			nm = pk
		}
		sts := pipeStages[pk]
		if sts == nil {
			sts = []stageOpt{}
		}
		pipelines = append(pipelines, pipeOpt{Key: pk, EntityTypeID: et, CategoryID: cat, Name: nm, Stages: sts})
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return err
	}

	// Doc types from student_documents visible to caller.
	docTypes := []string{}
	if canViewSource(persona, "student_doc") {
		dArgs := []any{}
		dScope := buildFacetScopeSQL(persona, "f", &dArgs)
		dRows, err := m.d.DB.Query(ctx, `
			select distinct d.label
			from app.student_documents d
			join app.students s on s.account_id = d.student_id
			join app.accounts a on a.id = s.account_id and a.deleted_at is null
			where d.status = 'uploaded' and d.deleted_at is null and `+studentDocScopeWhere(persona, dScope)+`
			order by 1
			limit 200`, dArgs...)
		if err != nil {
			return err
		}
		for dRows.Next() {
			var lbl string
			if err := dRows.Scan(&lbl); err != nil {
				dRows.Close()
				return err
			}
			docTypes = append(docTypes, lbl)
		}
		dRows.Close()
		if err := dRows.Err(); err != nil {
			return err
		}
	}

	// Consultants dropdown (for managers, admins, and queue teams).
	type consultantOpt struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	consultants := []consultantOpt{}
	allowConsult := canFilterConsultant(persona)
	if allowConsult {
		nameByBX := map[int64]string{}
		var rawUsers []byte
		if err := m.d.DB.QueryRow(ctx, `select data from app.crm_reference where key = 'users'`).Scan(&rawUsers); err == nil {
			var us []struct {
				ID       json.RawMessage `json:"ID"`
				Name     string          `json:"NAME"`
				LastName string          `json:"LAST_NAME"`
				Email    string          `json:"EMAIL"`
			}
			if json.Unmarshal(rawUsers, &us) == nil {
				for _, u := range us {
					id, err := strconv.ParseInt(strings.Trim(string(u.ID), `" `), 10, 64)
					if err != nil || id <= 0 {
						continue
					}
					nm := strings.TrimSpace(u.Name + " " + u.LastName)
					if nm == "" {
						nm = u.Email
					}
					nameByBX[id] = nm
				}
			}
		}
		uRows, err := m.d.DB.Query(ctx, `
			select coalesce(s.bitrix_user_id, t.bitrix_user_id),
				coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1))
			from app.staff_members s
			join app.accounts a on a.id = s.account_id
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where coalesce(s.bitrix_user_id, t.bitrix_user_id) is not null`)
		if err == nil {
			for uRows.Next() {
				var bid int64
				var nm string
				if uRows.Scan(&bid, &nm) == nil && bid > 0 && nm != "" {
					nameByBX[bid] = nm
				}
			}
			uRows.Close()
		}
		bArgs := []any{}
		bScope := buildFacetScopeSQL(persona, "f", &bArgs)
		bRows, err := m.d.DB.Query(ctx, `
			select distinct f.assigned_by_id
			from app.crm_application_facets f
			where f.assigned_by_id is not null and `+bScope, bArgs...)
		if err != nil {
			return err
		}
		for bRows.Next() {
			var bid int64
			if err := bRows.Scan(&bid); err != nil {
				bRows.Close()
				return err
			}
			nm := nameByBX[bid]
			if nm == "" {
				nm = fmt.Sprintf("#%d", bid)
			}
			consultants = append(consultants, consultantOpt{ID: bid, Name: nm})
		}
		bRows.Close()
		if err := bRows.Err(); err != nil {
			return err
		}
		sort.Slice(consultants, func(i, j int) bool { return consultants[i].Name < consultants[j].Name })
	}

	return httpx.OK(w, map[string]any{
		"schools":             schools,
		"pipelines":           pipelines,
		"docTypes":            docTypes,
		"consultants":         consultants,
		"canFilterConsultant": allowConsult,
		"mirrorReady":         mirrorReady,
		"mirrorStale":         mirrorStale,
	})
}

func (m *Module) searchStudents(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	persona := callerFrom(ctx).Persona
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	type studentRef struct {
		StudentID       *string `json:"studentId"`
		BitrixContactID *int64  `json:"bitrixContactId"`
		Name            string  `json:"name"`
		Phone           *string `json:"phone"`
	}
	args := []any{}
	scopeSQL := buildFacetScopeSQL(persona, "f", &args)
	searchCond := "true"
	if q != "" {
		args = append(args, escapeLike(q))
		sp := len(args)
		searchCond = fmt.Sprintf(`((coalesce(s.last_name,'') || ' ' || coalesce(s.first_name,'')) ilike $%d escape '\' or coalesce(a.email,'') ilike $%d escape '\' or coalesce(a.phone,'') ilike $%d escape '\')`, sp, sp, sp)
	}
	accessCond := "true"
	if !crm.IsAdmin(persona) {
		if slices.Contains(persona.Teams, "surgalt") {
			accessCond = fmt.Sprintf(`(exists(select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s) or (s.bitrix_contact_id is null and s.group_id = 'academy'))`, scopeSQL)
		} else {
			accessCond = fmt.Sprintf(`exists(select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s)`, scopeSQL)
		}
	}
	rows, err := m.d.DB.Query(ctx, `
		select s.account_id::text, s.bitrix_contact_id,
			coalesce(nullif(btrim(coalesce(s.last_name,'') || ' ' || coalesce(s.first_name,'')), ''), coalesce(a.email, '')),
			a.phone
		from app.students s
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where `+accessCond+` and `+searchCond+`
		order by 3
		limit 30`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []studentRef{}
	var seenContacts []int64
	for rows.Next() {
		var sr studentRef
		if err := rows.Scan(&sr.StudentID, &sr.BitrixContactID, &sr.Name, &sr.Phone); err != nil {
			return err
		}
		if sr.BitrixContactID != nil && *sr.BitrixContactID > 0 {
			seenContacts = append(seenContacts, *sr.BitrixContactID)
		}
		out = append(out, sr)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Also include mirrored Bitrix-only contacts (no mobile app account yet) if room remains.
	if len(out) < 30 {
		bArgs := []any{}
		bScope := buildFacetScopeSQL(persona, "f", &bArgs)
		bSearch := "true"
		if q != "" {
			bArgs = append(bArgs, escapeLike(q))
			sp := len(bArgs)
			bSearch = fmt.Sprintf(`((coalesce(c.fields->>'LAST_NAME','') || ' ' || coalesce(c.fields->>'NAME','')) ilike $%d escape '\' or coalesce(c.fields->'PHONE'->0->>'VALUE','') ilike $%d escape '\')`, sp, sp)
		}
		excludeCond := "true"
		if len(seenContacts) > 0 {
			bArgs = append(bArgs, seenContacts)
			excludeCond = fmt.Sprintf(`not (c.id = any($%d::bigint[]))`, len(bArgs))
		}
		bArgs = append(bArgs, 30-len(out))
		cRows, err := m.d.DB.Query(ctx, `
			select c.id,
				btrim(coalesce(c.fields->>'LAST_NAME','') || ' ' || coalesce(c.fields->>'NAME','')),
				nullif(c.fields->'PHONE'->0->>'VALUE', '')
			from app.crm_records c
			where c.entity_type_id = 3 and c.deleted_at is null
				and `+bSearch+`
				and `+excludeCond+`
				and exists(select 1 from app.crm_application_facets f where f.contact_id = c.id and `+bScope+`)
			order by 2
			limit $`+strconv.Itoa(len(bArgs)), bArgs...)
		if err != nil {
			return err
		}
		for cRows.Next() {
			var cid int64
			var nm string
			var ph *string
			if err := cRows.Scan(&cid, &nm, &ph); err != nil {
				cRows.Close()
				return err
			}
			if nm == "" {
				continue
			}
			c := cid
			out = append(out, studentRef{BitrixContactID: &c, Name: nm, Phone: ph})
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"items": out})
}

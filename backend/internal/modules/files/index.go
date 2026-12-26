package files

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type FsSchoolRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type FsIndexedRecord struct {
	EntityTypeID int    `json:"entityTypeId"`
	CategoryID   int    `json:"categoryId"`
	RecordID     int64  `json:"recordId"`
	StageID      string `json:"stageId"`
	Title        string `json:"title"`
}

type FsIndexedItem struct {
	Source          string           `json:"source"` // student_doc | staff_file | contract
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	DocType         *string          `json:"docType"`
	ContentType     *string          `json:"contentType"`
	SizeBytes       *int64           `json:"sizeBytes"`
	PreviewKind     string           `json:"previewKind"`
	ContentUrl      string           `json:"contentUrl"`
	StudentID       *string          `json:"studentId"`
	StudentName     *string          `json:"studentName"`
	BitrixContactID *int64           `json:"bitrixContactId"`
	Record          *FsIndexedRecord `json:"record"`
	Schools         []FsSchoolRef    `json:"schools"`
	StageID         *string          `json:"stageId"`
	// Requirement: the checklist line a staff file was added for ("<et>:<recordId>:<field>"), or null.
	Requirement *string   `json:"requirement"`
	OwnerName   string    `json:"ownerName"`
	UpdatedAt   time.Time `json:"updatedAt"`

	pinnedET  int   `json:"-"`
	pinnedRID int64 `json:"-"`
}

type indexCursor struct {
	T  string `json:"t"`
	S  string `json:"s"`
	ID string `json:"id"`
}

func parseIndexCursor(raw string) (*time.Time, string, string, error) {
	if raw == "" {
		return nil, "", "", nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return nil, "", "", httpx.BadRequest("invalid cursor")
	}
	var c indexCursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, "", "", httpx.BadRequest("invalid cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, c.T)
	if err != nil {
		return nil, "", "", httpx.BadRequest("invalid cursor")
	}
	if _, err := uuid.Parse(c.ID); err != nil {
		return nil, "", "", httpx.BadRequest("invalid cursor")
	}
	if c.S != "student_doc" && c.S != "staff_file" && c.S != "contract" {
		return nil, "", "", httpx.BadRequest("invalid cursor")
	}
	return &t, c.S, c.ID, nil
}

func encodeIndexCursor(t time.Time, source, id string) string {
	b, _ := json.Marshal(indexCursor{T: t.UTC().Format(time.RFC3339Nano), S: source, ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func indexCursorCond(tsExpr, idExpr, thisSource string, curT *time.Time, curS, curID string, args *[]any) string {
	if curT == nil {
		return ""
	}
	if thisSource < curS {
		*args = append(*args, *curT)
		return fmt.Sprintf(" and %s < $%d", tsExpr, len(*args))
	}
	if thisSource > curS {
		*args = append(*args, *curT)
		return fmt.Sprintf(" and %s <= $%d", tsExpr, len(*args))
	}
	*args = append(*args, *curT, curID)
	tp, ip := len(*args)-1, len(*args)
	return fmt.Sprintf(" and (%s < $%d or (%s = $%d and %s < $%d::uuid))", tsExpr, tp, tsExpr, tp, idExpr, ip)
}

// previewKindForUpload conservatively maps student-uploaded filename extensions without trusting client MIME.
func previewKindForUpload(filename string) string {
	switch strings.ToLower(path.Ext(filename)) {
	case ".pdf":
		return "pdf"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return "image"
	case ".md", ".markdown":
		return "markdown"
	case ".csv":
		return "csv"
	case ".txt", ".json":
		return "text"
	default:
		return "none"
	}
}

type indexFilters struct {
	school    string
	hasPipe   bool
	pipeET    int
	pipeCat   int
	stage     string
	studentID string
	contactID int64
	// requirement: staff files added for checklist lines starting with it ("1050:12:" = every line of record 12).
	requirement string
	docType     string
	source      string
	assignedBy  int64
	search      string
	limit       int
	curT        *time.Time
	curS        string
	curID       string
}

func (m *Module) listIndex(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	caller := callerFrom(ctx)
	persona := caller.Persona

	q := r.URL.Query()
	var f indexFilters
	f.school = strings.TrimSpace(q.Get("school"))
	f.stage = strings.TrimSpace(q.Get("stage"))
	f.studentID = strings.TrimSpace(q.Get("studentId"))
	f.docType = strings.TrimSpace(q.Get("docType"))
	f.source = strings.TrimSpace(q.Get("source"))
	f.requirement = strings.TrimSpace(q.Get("requirement"))
	if raw := strings.TrimSpace(q.Get("contactId")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return httpx.BadRequest("invalid contactId")
		}
		f.contactID = n
	}
	if len(f.requirement) > 100 {
		return httpx.BadRequest("requirement is too long")
	}
	f.search = strings.TrimSpace(q.Get("q"))
	f.limit = 50

	if f.source != "" && f.source != "student_doc" && f.source != "staff_file" && f.source != "contract" {
		return httpx.BadRequest("source must be student_doc, staff_file, or contract")
	}
	if f.studentID != "" {
		if _, err := uuid.Parse(f.studentID); err != nil {
			return httpx.BadRequest("invalid studentId")
		}
	}
	if raw := strings.TrimSpace(q.Get("pipeline")); raw != "" {
		parts := strings.SplitN(raw, ":", 2)
		if len(parts) != 2 {
			return httpx.BadRequest("pipeline must be entityTypeId:categoryId")
		}
		et, e1 := strconv.Atoi(parts[0])
		cat, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil {
			return httpx.BadRequest("invalid pipeline")
		}
		f.hasPipe, f.pipeET, f.pipeCat = true, et, cat
	}
	if raw := strings.TrimSpace(q.Get("assignedBy")); raw != "" && canFilterConsultant(persona) {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return httpx.BadRequest("invalid assignedBy")
		}
		f.assignedBy = n
	}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return httpx.BadRequest("limit must be a positive integer")
		}
		f.limit = min(n, 200)
	}
	var err error
	f.curT, f.curS, f.curID, err = parseIndexCursor(q.Get("cursor"))
	if err != nil {
		return err
	}

	var all []FsIndexedItem
	// A contact or checklist line names staff files only (the card's Materials pop-up).
	staffOnly := f.contactID > 0 || f.requirement != ""
	want := func(src string) bool {
		return (f.source == "" || f.source == src) && (!staffOnly || src == "staff_file") && canViewSource(persona, src)
	}

	if want("student_doc") {
		items, err := m.queryStudentDocs(ctx, persona, f)
		if err != nil {
			return err
		}
		all = append(all, items...)
	}
	if want("contract") {
		items, err := m.queryContracts(ctx, persona, f)
		if err != nil {
			return err
		}
		all = append(all, items...)
	}
	if want("staff_file") {
		items, err := m.queryTaggedStaffFiles(ctx, caller, persona, f)
		if err != nil {
			return err
		}
		all = append(all, items...)
	}

	sort.Slice(all, func(i, j int) bool {
		if !all[i].UpdatedAt.Equal(all[j].UpdatedAt) {
			return all[i].UpdatedAt.After(all[j].UpdatedAt)
		}
		if all[i].Source != all[j].Source {
			return all[i].Source < all[j].Source
		}
		return all[i].ID > all[j].ID
	})

	next := ""
	if len(all) > f.limit {
		last := all[f.limit-1]
		next = encodeIndexCursor(last.UpdatedAt, last.Source, last.ID)
		all = all[:f.limit]
	}
	if all == nil {
		all = []FsIndexedItem{}
	}
	if err := m.enrichIndexItems(ctx, persona, all); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": all, "nextCursor": next})
}

func studentDocScopeWhere(persona crm.Persona, scopeSQL string) string {
	if crm.IsAdmin(persona) {
		return "true"
	}
	reqET := `case when d.requirement ~ '^[0-9]+:[0-9]+:' then split_part(d.requirement, ':', 1)::int end`
	reqID := `case when d.requirement ~ '^[0-9]+:[0-9]+:' then split_part(d.requirement, ':', 2)::bigint end`
	surgaltCond := "false"
	if slices.Contains(persona.Teams, "surgalt") {
		surgaltCond = `(s.bitrix_contact_id is null and s.group_id = 'academy')`
	}
	return fmt.Sprintf(`(
		case
			when d.requirement ~ '^[0-9]+:[0-9]+:' then
				exists (
					select 1 from app.crm_application_facets f
					where f.entity_type_id = %s and f.record_id = %s and %s
				)
				or (
					not exists (
						select 1 from app.crm_application_facets f2
						where f2.entity_type_id = %s and f2.record_id = %s
					)
					and s.bitrix_deal_id is not null
					and exists (
						select 1 from app.crm_application_facets f
						where f.entity_type_id = 2 and f.record_id = s.bitrix_deal_id and %s
					)
				)
			else
				exists (select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s)
				or %s
		end
	)`, reqET, reqID, scopeSQL, reqET, reqID, scopeSQL, scopeSQL, surgaltCond)
}

func (m *Module) queryStudentDocs(ctx context.Context, persona crm.Persona, f indexFilters) ([]FsIndexedItem, error) {
	args := []any{}
	scopeSQL := buildFacetScopeSQL(persona, "f", &args)
	reqET := `case when d.requirement ~ '^[0-9]+:[0-9]+:' then split_part(d.requirement, ':', 1)::int end`
	reqID := `case when d.requirement ~ '^[0-9]+:[0-9]+:' then split_part(d.requirement, ':', 2)::bigint end`
	where := []string{
		`d.status = 'uploaded' and d.deleted_at is null`,
		studentDocScopeWhere(persona, scopeSQL),
	}

	var facetExtra []string
	if f.hasPipe {
		args = append(args, f.pipeET, f.pipeCat)
		facetExtra = append(facetExtra, fmt.Sprintf("f.entity_type_id = $%d and f.category_id = $%d", len(args)-1, len(args)))
	}
	if f.stage != "" {
		args = append(args, f.stage)
		facetExtra = append(facetExtra, fmt.Sprintf("f.stage_id = $%d", len(args)))
	}
	if f.assignedBy > 0 {
		args = append(args, f.assignedBy)
		facetExtra = append(facetExtra, fmt.Sprintf("f.assigned_by_id = $%d", len(args)))
	}
	if len(facetExtra) > 0 {
		where = append(where, fmt.Sprintf(`exists (
			select 1 from app.crm_application_facets f
			where (
				(d.requirement ~ '^[0-9]+:[0-9]+:' and f.entity_type_id = %s and f.record_id = %s)
				or (not (d.requirement ~ '^[0-9]+:[0-9]+:') and f.contact_id = s.bitrix_contact_id)
			) and %s and %s
		)`, reqET, reqID, scopeSQL, strings.Join(facetExtra, " and ")))
	}
	if f.school != "" {
		args = append(args, f.school)
		sp := len(args)
		where = append(where, fmt.Sprintf(`(
			exists (
				select 1 from app.crm_application_facets f
				where (
					(d.requirement ~ '^[0-9]+:[0-9]+:' and f.entity_type_id = %s and f.record_id = %s)
					or (not (d.requirement ~ '^[0-9]+:[0-9]+:') and f.contact_id = s.bitrix_contact_id)
				) and %s and $%d = any(f.school_keys)
			)
			or (
				not (d.requirement ~ '^[0-9]+:[0-9]+:')
				and exists (
					select 1 from app.student_school_choices c
					join app.schools sc on sc.id = c.school_id
					where c.student_id = d.student_id and c.status <> 'declined' and sc.slug = $%d
				)
			)
		)`, reqET, reqID, scopeSQL, sp, sp))
	}
	if f.studentID != "" {
		args = append(args, f.studentID)
		where = append(where, fmt.Sprintf("d.student_id = $%d::uuid", len(args)))
	}
	if f.docType != "" {
		args = append(args, f.docType)
		where = append(where, fmt.Sprintf("d.label = $%d", len(args)))
	}
	if f.search != "" {
		args = append(args, escapeLike(f.search))
		sp := len(args)
		where = append(where, fmt.Sprintf("(d.filename ilike $%d escape '\\' or d.label ilike $%d escape '\\' or (coalesce(s.last_name,'') || ' ' || coalesce(s.first_name,'')) ilike $%d escape '\\')", sp, sp, sp))
	}
	tsExpr := `coalesce(d.uploaded_at, d.created_at)`
	curCond := indexCursorCond(tsExpr, "d.id", "student_doc", f.curT, f.curS, f.curID, &args)
	args = append(args, f.limit+1)

	sql := fmt.Sprintf(`
		select d.id::text, d.filename, d.label, d.requirement, nullif(d.content_type, ''), d.size_bytes,
			d.student_id::text, btrim(coalesce(s.last_name, '') || ' ' || coalesce(s.first_name, '')),
			s.bitrix_contact_id, %s
		from app.student_documents d
		join app.students s on s.account_id = d.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where %s %s
		order by %s desc, d.id desc
		limit $%d`, tsExpr, strings.Join(where, " and "), curCond, tsExpr, len(args))

	rows, err := m.d.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FsIndexedItem
	for rows.Next() {
		var it FsIndexedItem
		var label, req, stuName string
		if err := rows.Scan(&it.ID, &it.Name, &label, &req, &it.ContentType, &it.SizeBytes, &it.StudentID, &stuName, &it.BitrixContactID, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if et, rid, ok := parseDocRequirement(req); ok {
			it.pinnedET, it.pinnedRID = et, rid
		}
		it.Source = "student_doc"
		it.DocType = &label
		if stuName != "" {
			it.StudentName = &stuName
		}
		it.OwnerName = stuName
		it.PreviewKind = previewKindForUpload(it.Name)
		it.ContentUrl = "/api/files/student-documents/" + it.ID + "/content"
		it.Schools = []FsSchoolRef{}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (m *Module) queryContracts(ctx context.Context, persona crm.Persona, f indexFilters) ([]FsIndexedItem, error) {
	if f.docType != "" && !strings.EqualFold(f.docType, "contract") {
		return nil, nil
	}
	args := []any{}
	scopeSQL := buildFacetScopeSQL(persona, "f", &args)
	isAdmin := crm.IsAdmin(persona)
	canDeal := canViewDealContracts(persona)
	canTraining := canViewTrainingContracts(persona)

	var where []string
	where = append(where, `c.signed_pdf_key is not null and c.voided_at is null and (s.birth_date is null or (s.birth_date + interval '18 years') <= c.signed_at or exists (select 1 from app.guardian_contract_signatures g where g.contract_id = c.id))`)
	if !isAdmin {
		var parts []string
		if canDeal {
			parts = append(parts, fmt.Sprintf(`(c.training_class_id is null and c.bitrix_deal_id is not null and exists (select 1 from app.crm_application_facets f where f.entity_type_id = 2 and f.record_id = c.bitrix_deal_id and %s))`, scopeSQL))
		}
		if canTraining {
			parts = append(parts, `c.training_class_id is not null`)
		}
		if len(parts) == 0 {
			return nil, nil
		}
		where = append(where, "("+strings.Join(parts, " or ")+")")
	}

	if !canDeal && !f.hasPipe && f.stage == "" && f.assignedBy <= 0 && f.school == "" {
		args = nil // nothing below uses scopeSQL, and Postgres refuses a value the query never mentions
	}

	var facetExtra []string
	if f.hasPipe {
		args = append(args, f.pipeET, f.pipeCat)
		facetExtra = append(facetExtra, fmt.Sprintf("f.entity_type_id = $%d and f.category_id = $%d", len(args)-1, len(args)))
	}
	if f.stage != "" {
		args = append(args, f.stage)
		facetExtra = append(facetExtra, fmt.Sprintf("f.stage_id = $%d", len(args)))
	}
	if f.assignedBy > 0 {
		args = append(args, f.assignedBy)
		facetExtra = append(facetExtra, fmt.Sprintf("f.assigned_by_id = $%d", len(args)))
	}
	if len(facetExtra) > 0 {
		where = append(where, fmt.Sprintf(`exists (
			select 1 from app.crm_application_facets f
			where ((c.bitrix_deal_id is not null and f.entity_type_id = 2 and f.record_id = c.bitrix_deal_id) or (c.bitrix_deal_id is null and f.contact_id = s.bitrix_contact_id))
				and %s and %s
		)`, scopeSQL, strings.Join(facetExtra, " and ")))
	}
	if f.school != "" {
		args = append(args, f.school)
		sp := len(args)
		where = append(where, fmt.Sprintf(`(
			exists (select 1 from app.crm_application_facets f where ((c.bitrix_deal_id is not null and f.entity_type_id = 2 and f.record_id = c.bitrix_deal_id) or (c.bitrix_deal_id is null and f.contact_id = s.bitrix_contact_id)) and %s and $%d = any(f.school_keys))
			or (c.bitrix_deal_id is null and exists (select 1 from app.student_school_choices sc join app.schools sch on sch.id = sc.school_id where sc.student_id = c.student_id and sc.status <> 'declined' and sch.slug = $%d))
		)`, scopeSQL, sp, sp))
	}
	if f.studentID != "" {
		args = append(args, f.studentID)
		where = append(where, fmt.Sprintf("c.student_id = $%d::uuid", len(args)))
	}
	if f.search != "" {
		args = append(args, escapeLike(f.search))
		sp := len(args)
		where = append(where, fmt.Sprintf(`((coalesce(s.last_name,'') || ' ' || coalesce(s.first_name,'')) ilike $%d escape '\' or 'contract' ilike $%d escape '\')`, sp, sp))
	}

	tsExpr := `coalesce(c.signed_pdf_at, c.signed_at)`
	curCond := indexCursorCond(tsExpr, "c.id", "contract", f.curT, f.curS, f.curID, &args)
	args = append(args, f.limit+1)

	sql := fmt.Sprintf(`
		select c.id::text, c.student_id::text, btrim(coalesce(s.last_name, '') || ' ' || coalesce(s.first_name, '')),
			s.bitrix_contact_id, c.bitrix_deal_id, %s
		from app.student_contracts c
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where %s %s
		order by %s desc, c.id desc
		limit $%d`, tsExpr, strings.Join(where, " and "), curCond, tsExpr, len(args))

	rows, err := m.d.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FsIndexedItem
	for rows.Next() {
		var it FsIndexedItem
		var stuName string
		var dealID *int64
		if err := rows.Scan(&it.ID, &it.StudentID, &stuName, &it.BitrixContactID, &dealID, &it.UpdatedAt); err != nil {
			return nil, err
		}
		if dealID != nil && *dealID > 0 {
			it.pinnedET, it.pinnedRID = 2, *dealID
		}
		dt := "contract"
		ct := "application/pdf"
		it.Source = "contract"
		it.DocType = &dt
		it.ContentType = &ct
		it.PreviewKind = "pdf"
		it.Name = "Contract.pdf"
		if stuName != "" {
			it.Name = stuName + " - Contract.pdf"
			it.StudentName = &stuName
		}
		it.OwnerName = stuName
		it.ContentUrl = "/api/files/contracts/" + it.ID + "/content"
		it.Schools = []FsSchoolRef{}
		out = append(out, it)
	}
	return out, rows.Err()
}

func accessibleRootCond(adminAll bool, caller callerInfo, args *[]any) string {
	if adminAll {
		return `(n.parent_id is null or not exists (select 1 from app.fs_nodes p where p.id = n.parent_id and p.deleted_at is null))`
	}
	*args = append(*args, caller.AccountID, caller.Teams)
	acctP := fmt.Sprintf("$%d", len(*args)-1)
	teamsP := fmt.Sprintf("$%d", len(*args))
	return fmt.Sprintf(`(
		(n.owner_id = %s::uuid and not (n.parent_id is not null and exists (
			select 1 from app.fs_nodes p where p.id = n.parent_id and p.owner_id = %s::uuid and p.deleted_at is null
		)))
		or exists (select 1 from app.fs_shares sh where sh.node_id = n.id and %s)
	)`, acctP, acctP, shareMatchSQL("sh", acctP, teamsP))
}

func (m *Module) queryTaggedStaffFiles(ctx context.Context, caller callerInfo, persona crm.Persona, f indexFilters) ([]FsIndexedItem, error) {
	if f.docType != "" {
		return nil, nil
	}
	args := []any{}
	adminAll := caller.isAdmin() && !caller.ViewAs
	rootCond := accessibleRootCond(adminAll, caller, &args)
	scopeSQL := ""
	if f.school != "" || f.stage != "" || f.hasPipe || f.assignedBy > 0 {
		scopeSQL = buildFacetScopeSQL(persona, "f", &args)
	}

	// Seed only accessible roots and pick depth DESC so files inherit all accessible ancestor tags
	// while coalesce(c.col, a.eff_col) keeps closer overrides.
	cte := fmt.Sprintf(`
		with recursive accessible(id, parent_id, kind, owner_id, created_by, name, content_type, size_bytes, updated_at,
			eff_student_id, eff_contact_id, eff_school_key, eff_school_name, eff_stage_id, requirement, depth) as (
			select n.id, n.parent_id, n.kind, n.owner_id, n.created_by, n.name, n.content_type, n.size_bytes, n.updated_at,
				n.student_id, n.bitrix_contact_id, n.school_key, n.school_name, n.stage_id, n.requirement, 0
			from app.fs_nodes n
			where n.deleted_at is null and %s
			union all
			select c.id, c.parent_id, c.kind, c.owner_id, c.created_by, c.name, c.content_type, c.size_bytes, c.updated_at,
				coalesce(c.student_id, a.eff_student_id),
				coalesce(c.bitrix_contact_id, a.eff_contact_id),
				coalesce(c.school_key, a.eff_school_key),
				coalesce(c.school_name, a.eff_school_name),
				coalesce(c.stage_id, a.eff_stage_id),
				c.requirement,
				a.depth + 1
			from accessible a
			join app.fs_nodes c on c.parent_id = a.id and c.deleted_at is null
			where a.depth < 32
		) cycle id set is_cycle using path,
		dedup as (
			select distinct on (id) *
			from accessible
			where not is_cycle and kind = 'file'
				and (eff_student_id is not null or eff_contact_id is not null or eff_school_key is not null or eff_stage_id is not null)
			order by id, depth desc
		)`, rootCond)

	where := []string{"true"}
	if f.studentID != "" {
		args = append(args, f.studentID)
		where = append(where, fmt.Sprintf("d.eff_student_id = $%d::uuid", len(args)))
	}
	if f.contactID > 0 {
		args = append(args, f.contactID)
		where = append(where, fmt.Sprintf("d.eff_contact_id = $%d", len(args)))
	}
	if f.requirement != "" {
		args = append(args, escapeLike(f.requirement))
		where = append(where, fmt.Sprintf(`d.requirement like $%d || '%%' escape '\'`, len(args)))
	}
	if f.school != "" {
		args = append(args, f.school)
		sp := len(args)
		choicePerm := "true"
		if !crm.IsAdmin(persona) {
			if slices.Contains(persona.Teams, "surgalt") {
				choicePerm = fmt.Sprintf(`(exists (select 1 from app.crm_application_facets f where f.contact_id = stu.bitrix_contact_id and %s) or (stu.bitrix_contact_id is null and stu.group_id = 'academy'))`, scopeSQL)
			} else {
				choicePerm = fmt.Sprintf(`exists (select 1 from app.crm_application_facets f where f.contact_id = stu.bitrix_contact_id and %s)`, scopeSQL)
			}
		}
		where = append(where, fmt.Sprintf(`(
			d.eff_school_key = $%d
			or (d.eff_contact_id is not null and exists (select 1 from app.crm_application_facets f where f.contact_id = d.eff_contact_id and %s and $%d = any(f.school_keys)))
			or (d.eff_student_id is not null and %s and exists (select 1 from app.student_school_choices sc join app.schools sch on sch.id = sc.school_id where sc.student_id = d.eff_student_id and sc.status <> 'declined' and sch.slug = $%d))
		)`, sp, scopeSQL, sp, choicePerm, sp))
	}
	if f.stage != "" {
		args = append(args, f.stage)
		sp := len(args)
		where = append(where, fmt.Sprintf(`(
			d.eff_stage_id = $%d
			or (d.eff_contact_id is not null and exists (select 1 from app.crm_application_facets f where f.contact_id = d.eff_contact_id and %s and f.stage_id = $%d))
		)`, sp, scopeSQL, sp))
	}
	if f.hasPipe {
		args = append(args, f.pipeET, f.pipeCat)
		where = append(where, fmt.Sprintf(`(d.eff_contact_id is not null and exists (select 1 from app.crm_application_facets f where f.contact_id = d.eff_contact_id and %s and f.entity_type_id = $%d and f.category_id = $%d))`, scopeSQL, len(args)-1, len(args)))
	}
	if f.assignedBy > 0 {
		args = append(args, f.assignedBy)
		where = append(where, fmt.Sprintf(`(d.eff_contact_id is not null and exists (select 1 from app.crm_application_facets f where f.contact_id = d.eff_contact_id and %s and f.assigned_by_id = $%d))`, scopeSQL, len(args)))
	}
	if f.search != "" {
		args = append(args, escapeLike(f.search))
		sp := len(args)
		where = append(where, fmt.Sprintf(`(d.name ilike $%d escape '\' or coalesce(d.eff_school_name, '') ilike $%d escape '\' or coalesce(stu.last_name || ' ' || stu.first_name, '') ilike $%d escape '\')`, sp, sp, sp))
	}
	curCond := indexCursorCond("d.updated_at", "d.id", "staff_file", f.curT, f.curS, f.curID, &args)
	args = append(args, f.limit+1)

	sql := fmt.Sprintf(`%s
		select d.id::text, d.name, d.content_type, d.size_bytes,
			d.eff_student_id::text, nullif(btrim(coalesce(stu.last_name, '') || ' ' || coalesce(stu.first_name, '')), ''),
			d.eff_contact_id, d.eff_school_key, d.eff_school_name, d.eff_stage_id,
			coalesce(nullif(os.display_name, ''), split_part(coalesce(oa.email, ''), '@', 1)),
			d.updated_at, d.requirement
		from dedup d
		join app.accounts oa on oa.id = d.owner_id
		left join app.staff_members os on os.account_id = d.owner_id
		left join app.students stu on stu.account_id = d.eff_student_id
		where %s %s
		order by d.updated_at desc, d.id desc
		limit $%d`, cte, strings.Join(where, " and "), curCond, len(args))

	rows, err := m.d.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FsIndexedItem
	for rows.Next() {
		var it FsIndexedItem
		var sk, sn *string
		if err := rows.Scan(&it.ID, &it.Name, &it.ContentType, &it.SizeBytes, &it.StudentID, &it.StudentName, &it.BitrixContactID, &sk, &sn, &it.StageID, &it.OwnerName, &it.UpdatedAt, &it.Requirement); err != nil {
			return nil, err
		}
		it.Source = "staff_file"
		it.PreviewKind = "none"
		if it.ContentType != nil {
			it.PreviewKind = previewKindFor(*it.ContentType)
		}
		it.ContentUrl = "/api/files/nodes/" + it.ID + "/content"
		it.Schools = []FsSchoolRef{}
		if sk != nil && *sk != "" && sn != nil && *sn != "" {
			it.Schools = append(it.Schools, FsSchoolRef{Key: *sk, Name: *sn})
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (m *Module) enrichIndexItems(ctx context.Context, persona crm.Persona, items []FsIndexedItem) error {
	if len(items) == 0 {
		return nil
	}
	type pinnedKey struct {
		et  int
		rid int64
	}
	var contactIDs []int64
	var studentIDs []string
	var pinnedETs []int32
	var pinnedRIDs []int64
	seenC, seenS, seenP := map[int64]bool{}, map[string]bool{}, map[pinnedKey]bool{}
	for _, it := range items {
		if it.pinnedET > 0 && it.pinnedRID > 0 {
			pk := pinnedKey{et: it.pinnedET, rid: it.pinnedRID}
			if !seenP[pk] {
				seenP[pk] = true
				pinnedETs = append(pinnedETs, int32(pk.et))
				pinnedRIDs = append(pinnedRIDs, pk.rid)
			}
		}
		if it.BitrixContactID != nil && *it.BitrixContactID > 0 && !seenC[*it.BitrixContactID] {
			seenC[*it.BitrixContactID] = true
			contactIDs = append(contactIDs, *it.BitrixContactID)
		}
		if it.StudentID != nil && *it.StudentID != "" && !seenS[*it.StudentID] {
			seenS[*it.StudentID] = true
			studentIDs = append(studentIDs, *it.StudentID)
		}
	}

	pinnedRecs := map[pinnedKey]*FsIndexedRecord{}
	pinnedSchools := map[pinnedKey][]FsSchoolRef{}
	if len(pinnedETs) > 0 {
		args := []any{pinnedETs, pinnedRIDs}
		scopeSQL := buildFacetScopeSQL(persona, "f", &args)
		rows, err := m.d.DB.Query(ctx, `
			select f.entity_type_id, f.record_id, f.category_id, f.stage_id, f.title, f.school_keys, f.school_names
			from unnest($1::int[], $2::bigint[]) as p(et, rid)
			join app.crm_application_facets f on f.entity_type_id = p.et and f.record_id = p.rid
			where `+scopeSQL, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var et, cat int
			var rid int64
			var stage, title string
			var sks, sns []string
			if err := rows.Scan(&et, &rid, &cat, &stage, &title, &sks, &sns); err != nil {
				rows.Close()
				return err
			}
			pk := pinnedKey{et: et, rid: rid}
			pinnedRecs[pk] = &FsIndexedRecord{EntityTypeID: et, CategoryID: cat, RecordID: rid, StageID: stage, Title: title}
			for i := 0; i < len(sks) && i < len(sns); i++ {
				pinnedSchools[pk] = append(pinnedSchools[pk], FsSchoolRef{Key: sks[i], Name: sns[i]})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	facetRecs := map[int64]*FsIndexedRecord{}
	facetSchools := map[int64][]FsSchoolRef{}
	if len(contactIDs) > 0 {
		args := []any{contactIDs}
		scopeSQL := buildFacetScopeSQL(persona, "f", &args)
		rows, err := m.d.DB.Query(ctx, `
			select f.contact_id, f.entity_type_id, f.category_id, f.record_id, f.stage_id, f.title, f.school_keys, f.school_names
			from app.crm_application_facets f
			where f.contact_id = any($1::bigint[]) and `+scopeSQL+`
			order by (case when f.entity_type_id <> 2 then 0 else 1 end), f.updated_at desc`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid, rid int64
			var et, cat int
			var stage, title string
			var sks, sns []string
			if err := rows.Scan(&cid, &et, &cat, &rid, &stage, &title, &sks, &sns); err != nil {
				rows.Close()
				return err
			}
			if _, ok := facetRecs[cid]; !ok {
				facetRecs[cid] = &FsIndexedRecord{EntityTypeID: et, CategoryID: cat, RecordID: rid, StageID: stage, Title: title}
			}
			for i := 0; i < len(sks) && i < len(sns); i++ {
				facetSchools[cid] = append(facetSchools[cid], FsSchoolRef{Key: sks[i], Name: sns[i]})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	choiceSchools := map[string][]FsSchoolRef{}
	if len(studentIDs) > 0 {
		cArgs := []any{studentIDs}
		cPerm := "true"
		if !crm.IsAdmin(persona) {
			cScope := buildFacetScopeSQL(persona, "f", &cArgs)
			if slices.Contains(persona.Teams, "surgalt") {
				cPerm = fmt.Sprintf(`(exists (select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s) or (s.bitrix_contact_id is null and s.group_id = 'academy'))`, cScope)
			} else {
				cPerm = fmt.Sprintf(`exists (select 1 from app.crm_application_facets f where f.contact_id = s.bitrix_contact_id and %s)`, cScope)
			}
		}
		rows, err := m.d.DB.Query(ctx, `
			select c.student_id::text, sc.slug, sc.name
			from app.student_school_choices c
			join app.schools sc on sc.id = c.school_id
			join app.students s on s.account_id = c.student_id
			where c.student_id = any($1::uuid[]) and c.status <> 'declined' and `+cPerm+`
			order by c.rank`, cArgs...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var sid, slug, nm string
			if err := rows.Scan(&sid, &slug, &nm); err != nil {
				rows.Close()
				return err
			}
			choiceSchools[sid] = append(choiceSchools[sid], FsSchoolRef{Key: slug, Name: nm})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	for i := range items {
		it := &items[i]
		seen := map[string]bool{}
		addSchool := func(s FsSchoolRef) {
			if s.Key == "" || seen[s.Key] {
				return
			}
			seen[s.Key] = true
			it.Schools = append(it.Schools, s)
		}
		existing := it.Schools
		it.Schools = []FsSchoolRef{}
		for _, s := range existing {
			addSchool(s)
		}
		if it.pinnedET > 0 && it.pinnedRID > 0 {
			pk := pinnedKey{et: it.pinnedET, rid: it.pinnedRID}
			if rec := pinnedRecs[pk]; rec != nil {
				it.Record = rec
				if it.StageID == nil && rec.StageID != "" {
					st := rec.StageID
					it.StageID = &st
				}
			}
			for _, s := range pinnedSchools[pk] {
				addSchool(s)
			}
			continue
		}
		if it.BitrixContactID != nil {
			if rec := facetRecs[*it.BitrixContactID]; rec != nil {
				it.Record = rec
				if it.StageID == nil && rec.StageID != "" {
					st := rec.StageID
					it.StageID = &st
				}
			}
			for _, s := range facetSchools[*it.BitrixContactID] {
				addSchool(s)
			}
		}
		if it.StudentID != nil {
			for _, s := range choiceSchools[*it.StudentID] {
				addSchool(s)
			}
		}
	}
	return nil
}

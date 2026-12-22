package files

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

var studentDocTeams = map[string]bool{
	"d2mn":    true,
	"d2kr":    true,
	"d4mn":    true,
	"surgalt": true,
	"docs":    true,
	"fr":      true,
	"mgmt":    true,
}

func canViewTrainingContracts(p crm.Persona) bool {
	return crm.IsAdmin(p) || slices.Contains(p.Teams, "surgalt") || slices.Contains(p.Teams, "acc_mn")
}

func canViewDealContracts(p crm.Persona) bool {
	return crm.IsAdmin(p) || slices.Contains(crm.SensitiveGroupsFor(p), "financial")
}

func canViewSource(p crm.Persona, source string) bool {
	switch source {
	case "student_doc":
		if crm.IsAdmin(p) {
			return true
		}
		for _, t := range p.Teams {
			if studentDocTeams[t] {
				return true
			}
		}
		return false
	case "contract":
		return canViewTrainingContracts(p) || canViewDealContracts(p)
	case "staff_file":
		return true
	default:
		return false
	}
}

func canFilterConsultant(p crm.Persona) bool {
	if crm.IsManager(p) {
		return true
	}
	for _, t := range p.Teams {
		if t == "docs" || t == "fr" || t == "acc_mn" || t == "acc_kr" || t == "mgmt" {
			return true
		}
	}
	return false
}

// buildFacetScopeSQL compiles crm.ScopesFor(p) into a parameterized SQL predicate over a
// crm_application_facets alias so filtering happens before LIMIT/pagination.
func buildFacetScopeSQL(p crm.Persona, alias string, args *[]any) string {
	if p.Role == crm.RoleAdmin {
		return "true"
	}
	scopes := crm.ScopesFor(p)
	var clauses []string
	for _, s := range scopes {
		if s.EntityTypeID == -1 {
			return "true"
		}
		if s.Own && p.BitrixUserID == nil {
			continue
		}
		var parts []string
		*args = append(*args, s.EntityTypeID)
		parts = append(parts, fmt.Sprintf("%s.entity_type_id = $%d", alias, len(*args)))
		if s.CategoryID != -1 {
			*args = append(*args, s.CategoryID)
			parts = append(parts, fmt.Sprintf("%s.category_id = $%d", alias, len(*args)))
		}
		if s.Own {
			*args = append(*args, *p.BitrixUserID)
			parts = append(parts, fmt.Sprintf("%s.assigned_by_id = $%d", alias, len(*args)))
		}
		if s.Where != nil {
			parts = append(parts, buildWhereClause(alias, s.Where.Field, s.Where.In, s.Where.NotIn, args))
		}
		clauses = append(clauses, "("+strings.Join(parts, " and ")+")")
	}
	if len(clauses) == 0 {
		return "false"
	}
	return "(" + strings.Join(clauses, " or ") + ")"
}

// buildWhereClause mirrors crm/perms.go optionIDs + whereOK semantics on alias.where_values.
func buildWhereClause(alias, field string, inVals, notInVals []string, args *[]any) string {
	*args = append(*args, field)
	fieldParam := len(*args)
	valExpr := fmt.Sprintf(`(select coalesce(array_agg(v), '{}'::text[]) from (
		select case
			when jsonb_typeof(e) = 'boolean' then case when e::boolean then 'true' else '' end
			when jsonb_typeof(e) = 'null' then ''
			else e #>> '{}'
		end as v
		from jsonb_array_elements(
			case
				when jsonb_typeof(%s.where_values -> $%d) = 'array' then %s.where_values -> $%d
				when (%s.where_values -> $%d) is null or jsonb_typeof(%s.where_values -> $%d) = 'null' then '[]'::jsonb
				else jsonb_build_array(%s.where_values -> $%d)
			end
		) e
	) s where v <> '')`, alias, fieldParam, alias, fieldParam, alias, fieldParam, alias, fieldParam, alias, fieldParam)

	var parts []string
	if inVals != nil {
		*args = append(*args, inVals)
		parts = append(parts, fmt.Sprintf("%s && $%d::text[]", valExpr, len(*args)))
	}
	if notInVals != nil {
		*args = append(*args, notInVals)
		parts = append(parts, fmt.Sprintf("not (%s && $%d::text[])", valExpr, len(*args)))
	}
	if len(parts) == 0 {
		return "true"
	}
	return strings.Join(parts, " and ")
}

func parseDocRequirement(req string) (et int, recordID int64, ok bool) {
	parts := strings.SplitN(req, ":", 3)
	if len(parts) < 3 {
		return 0, 0, false
	}
	e, err1 := strconv.Atoi(parts[0])
	r, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || e <= 0 || r <= 0 {
		return 0, 0, false
	}
	return e, r, true
}

func canonicalizeSchool(ctx context.Context, q querier, raw string) (key, name string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", nil
	}
	norm := crm.NormalizeSchoolName(raw)
	if norm == "" {
		return "", "", nil
	}
	rows, err := q.Query(ctx, `select slug, name, coalesce(name_ko, ''), match_names from app.schools`)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	for rows.Next() {
		var slug, nm, nmKo string
		var matches []string
		if err := rows.Scan(&slug, &nm, &nmKo, &matches); err != nil {
			return "", "", err
		}
		for _, alias := range append([]string{nm, nmKo}, matches...) {
			if crm.NormalizeSchoolName(alias) == norm {
				return slug, nm, nil
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	return norm, raw, nil
}

func personaCanReadContact(ctx context.Context, q querier, p crm.Persona, contactID int64) (bool, error) {
	if crm.IsAdmin(p) {
		return true, nil
	}
	if contactID <= 0 {
		return false, nil
	}
	args := []any{contactID}
	scopeSQL := buildFacetScopeSQL(p, "f", &args)
	var ok bool
	err := q.QueryRow(ctx, `
		select exists(
			select 1 from app.crm_application_facets f
			where f.contact_id = $1 and `+scopeSQL+`
		)`, args...).Scan(&ok)
	return ok, err
}

func personaCanReadFacet(ctx context.Context, q querier, p crm.Persona, et int, recordID int64) (bool, bool, error) {
	var categoryID int
	var stageID string
	var assigned *int64
	var whereVals map[string]any
	err := q.QueryRow(ctx, `
		select category_id, stage_id, assigned_by_id, where_values
		from app.crm_application_facets
		where entity_type_id = $1 and record_id = $2`, et, recordID).Scan(&categoryID, &stageID, &assigned, &whereVals)
	if err != nil {
		if db.IsNoRows(err) {
			return false, false, nil
		}
		return false, false, err
	}
	ref := crm.RecordRef{
		EntityTypeID: et,
		CategoryID:   categoryID,
		StageID:      stageID,
		AssignedByID: assigned,
		Values:       whereVals,
	}
	return true, crm.CanRead(p, ref), nil
}

func personaCanReadStudentDoc(ctx context.Context, q querier, p crm.Persona, req string, contactID, dealID *int64, groupID *string) (bool, error) {
	if !canViewSource(p, "student_doc") {
		return false, nil
	}
	if crm.IsAdmin(p) {
		return true, nil
	}
	if et, recID, ok := parseDocRequirement(req); ok {
		exists, readable, err := personaCanReadFacet(ctx, q, p, et, recID)
		if err != nil {
			return false, err
		}
		if exists {
			return readable, nil
		}
		// Fallback to parent deal facet if the SPA item was deleted or is absent from facets.
		if dealID != nil && *dealID > 0 {
			dExists, dReadable, err := personaCanReadFacet(ctx, q, p, 2, *dealID)
			if err != nil {
				return false, err
			}
			if dExists {
				return dReadable, nil
			}
		}
		return false, nil
	}
	if contactID != nil && *contactID > 0 {
		return personaCanReadContact(ctx, q, p, *contactID)
	}
	if groupID != nil && *groupID == "academy" && slices.Contains(p.Teams, "surgalt") {
		return true, nil
	}
	return false, nil
}

func personaCanReadContract(ctx context.Context, q querier, p crm.Persona, dealID *int64, trainingClassID *string) (bool, error) {
	if !canViewSource(p, "contract") {
		return false, nil
	}
	if crm.IsAdmin(p) {
		return true, nil
	}
	if trainingClassID != nil && *trainingClassID != "" {
		return canViewTrainingContracts(p), nil
	}
	if dealID != nil && *dealID > 0 && canViewDealContracts(p) {
		exists, readable, err := personaCanReadFacet(ctx, q, p, 2, *dealID)
		if err != nil {
			return false, err
		}
		return exists && readable, nil
	}
	return false, nil
}

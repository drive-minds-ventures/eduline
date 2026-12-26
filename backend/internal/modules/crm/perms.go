package crm

// Who may see and change what: a port of apps/admin/shared/perms.ts. It mirrors the Bitrix24 CRM roles:
// consultants (staff) see only records assigned to them, managers and admins every student (a manager's lists open on
// their own team). Queue teams (accounting, documents, KT) work on other people's
// students, so their stage queues are not limited to their own records.
// testdata/rule-cases.json holds the TypeScript's answers; perms_test.go checks these functions agree.

import (
	"fmt"
	"slices"
	"strconv"
)

// Persona is who the dashboard acts for: the signed-in staff member, or who an admin is viewing as.
type Persona struct {
	Email        string   `json:"email"`
	Name         string   `json:"name"`
	Teams        []string `json:"teams"`
	Role         Role     `json:"role"`
	BitrixUserID *int64   `json:"bitrixUserId"`
	// HideRefunds: a refund approver doesn't see the other side's refunds: "kr" Seoul's service fees, "mn" every other
	// one, "" nothing hidden (platform/approvers).
	HideRefunds string `json:"hideRefunds,omitempty"`
	// Sensitive: the groups of sensitive fields the person sees, from the settings (access.go). nil = the teams' defaults;
	// none is an empty list, which the dashboard must get too.
	Sensitive []string `json:"sensitive"`
	// Overview: a director who sees every team's overview and lists, not only what waits for their approval.
	Overview bool   `json:"overview,omitempty"`
	CCSide   string `json:"-"` // which customer centre list they work, when an admin said so (CustomerSides)
	// Pages: which team has which page (team_pages.go); nil = the defaults.
	Pages  teamPages `json:"-"`
	ViewAs *struct {
		Label string `json:"label"`
	} `json:"viewAs,omitempty"`
}

// RecordRef is what the rules need to know about a record. AssignedByID nil = nobody (or not loaded),
// which never passes an "own" check.
type RecordRef struct {
	EntityTypeID int
	CategoryID   int
	StageID      string
	AssignedByID *int64
	// Values: the record's values of the fields a scope's Where reads (whereFields); refOf fills them.
	Values map[string]any
}

var allGroups = []string{"identity", "financial", "credentials", "immigration", "property"}

func pipeKey(et, cat int) [2]int { return [2]int{et, cat} }

func IsManager(p Persona) bool { return p.Role == RoleManager || p.Role == RoleAdmin }
func IsAdmin(p Persona) bool   { return p.Role == RoleAdmin }

// EditsAll: a manager of a consultant team, or a director. No field or stage of a student is closed to them, whichever
// team's the student is (Cyberio, 24 Dec 2026: a mistake in the dashboard or the app must never stop the work). Mirrors
// editsAll in apps/admin/shared/perms.ts. Customer Center only takes in leads, so its managers keep to those.
func EditsAll(p Persona) bool {
	return p.Role == RoleAdmin || (p.Role == RoleManager && slices.ContainsFunc(p.Teams, func(id string) bool {
		t := teamByID[id]
		return t != nil && (t.Workspace == "consultant" || t.ID == "mgmt")
	}))
}

// CanConfirmFee: who may confirm that a student paid their fee, which moves a consultant pipeline's deal to its
// success stage (the signed contract that finance counts for bonus and income). Accounting and managers only: the
// consultant earns a bonus on the deal, so they send the receipt but don't confirm it (decided Dec 2026, replacing
// the process map's CP-006 to-be step). Mirrors canConfirmFee in apps/admin/shared/perms.ts.
func CanConfirmFee(p Persona) bool {
	return IsManager(p) || p.Role == RoleAccountant
}

// CanChangeFee: who may change a Seoul deal's contract amount by hand (always with a reason). Bitrix24 works the
// amount out; consultants earn a bonus on it, so they don't override it (decided Dec 2026: "lock the amount only").
// Mirrors canChangeFee in apps/admin/shared/perms.ts.
func CanChangeFee(p Persona) bool {
	return IsManager(p) || p.Role == RoleAccountant
}

// CanConfirmFeeOn adds the one rule that needs the record: nobody confirms the fee of a student assigned to them,
// manager and accountant included. Mirrors canConfirmFeeOn in apps/admin/shared/perms.ts.
func CanConfirmFeeOn(p Persona, r RecordRef) bool {
	if !CanConfirmFee(p) {
		return false
	}
	return p.BitrixUserID == nil || r.AssignedByID == nil || *p.BitrixUserID != *r.AssignedByID
}

// feePipelines: the consultant deal pipelines whose success stage means the fee was paid (СУРГАЛТ ГЭРЭЭ
// БАЙГУУЛСАН, the three БАТАЛГААЖСАН). The finance feed counts the same pipelines (finance_feed.go).
func isFeePipeline(et, cat int) bool {
	_, ok := contractPipelines[cat]
	return et == 2 && ok
}

// teamScopes is a team's pipelines as this person may use them: consultants get only their own records. The Customer
// Center's people share one inbox: whoever is free picks someone up.
func teamScopes(p Persona, t *Team) []Scope {
	own := p.Role != RoleAdmin && p.Role != RoleManager && t.Kind == "consultant" && t.Workspace != "intake"
	out := make([]Scope, 0, len(t.Scopes))
	for _, s := range t.Scopes {
		s.Own = own
		out = append(out, s)
	}
	if p.Role == RoleManager && t.Kind == "consultant" {
		out = append(out, peekScopes(p)...)
	}
	return out
}

// peekScopes: the other consultant teams' pipelines, for their managers: listed as tables of their own ("read"), edited
// like their own students' (EditsAll).
func peekScopes(p Persona) []Scope {
	mine := map[[2]int]bool{}
	for _, t := range rules.Teams {
		if slices.Contains(p.Teams, t.ID) {
			for _, s := range t.Scopes {
				mine[pipeKey(s.EntityTypeID, s.CategoryID)] = true
			}
		}
	}
	seen := map[[2]int]bool{}
	var out []Scope
	for _, t := range rules.Teams {
		if t.Kind != "consultant" || slices.Contains(p.Teams, t.ID) {
			continue
		}
		for _, s := range t.Scopes {
			k := pipeKey(s.EntityTypeID, s.CategoryID)
			if mine[k] || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, Scope{EntityTypeID: s.EntityTypeID, CategoryID: s.CategoryID, Access: "read"})
		}
	}
	return out
}

// ScopesFor lists every part of the CRM the persona may use. An admin gets one scope matching everything (-1).
func ScopesFor(p Persona) []Scope {
	if p.Role == RoleAdmin {
		return []Scope{{EntityTypeID: -1, CategoryID: -1, Access: "edit"}}
	}
	out := []Scope{}
	peeks := map[[2]int]bool{}
	for _, id := range p.Teams {
		t := teamByID[id]
		if t == nil {
			continue
		}
		for _, s := range teamScopes(p, t) {
			if s.Access == "read" && s.Stages == nil {
				k := pipeKey(s.EntityTypeID, s.CategoryID)
				if peeks[k] {
					continue
				}
				peeks[k] = true
			}
			out = append(out, s)
		}
	}
	if KTOutsider(p) {
		return out // the universities' season records are Eduline's
	}
	for _, s := range rules.SeasonScope {
		s.Access = "read"
		if p.Role == RoleManager {
			s.Access = "edit"
		}
		out = append(out, s)
	}
	return out
}

func scopeMatches(s Scope, r RecordRef) bool {
	return (s.EntityTypeID == -1 || s.EntityTypeID == r.EntityTypeID) && (s.CategoryID == -1 || s.CategoryID == r.CategoryID) && whereOK(s, r)
}

// optionIDs: the option ids a list field holds, as strings ("" and nil left out).
func optionIDs(v any) []string {
	var vs []any
	if a, ok := v.([]any); ok {
		vs = a
	} else {
		vs = []any{v}
	}
	out := []string{}
	for _, x := range vs {
		switch x := x.(type) {
		case nil:
		case bool:
			if x {
				out = append(out, "true")
			}
		case string:
			if x != "" {
				out = append(out, x)
			}
		case float64:
			out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
		default:
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

// whereOK: whether a record passes a scope's field condition.
func whereOK(s Scope, r RecordRef) bool {
	if s.Where == nil {
		return true
	}
	got := optionIDs(r.Values[s.Where.Field])
	if s.Where.In != nil && !slices.ContainsFunc(got, func(x string) bool { return slices.Contains(s.Where.In, x) }) {
		return false
	}
	if s.Where.NotIn != nil && slices.ContainsFunc(got, func(x string) bool { return slices.Contains(s.Where.NotIn, x) }) {
		return false
	}
	return true
}

func ownOK(s Scope, p Persona, r RecordRef) bool {
	return !s.Own || (p.BitrixUserID != nil && r.AssignedByID != nil && *r.AssignedByID == *p.BitrixUserID)
}

// refundHidden: the other approver's refund (Cyberio, 25 Dec 2026: "Hide the other's refunds"). Their own student's stays.
// Mirrors refundHidden in apps/admin/shared/perms.ts.
func refundHidden(p Persona, r RecordRef) bool {
	if p.HideRefunds == "" || r.EntityTypeID != spRefund {
		return false
	}
	if p.BitrixUserID != nil && r.AssignedByID != nil && *p.BitrixUserID == *r.AssignedByID {
		return false
	}
	seoul := slices.Contains(optionIDs(r.Values[f1080RefundType]), strconv.Itoa(refundSeoulFee))
	return seoul == (p.HideRefunds == "kr")
}

// CanRead: queue teams may read the whole pipeline (to see where a student went next), but list and
// edit only their stages; their managers edit at every stage of those pipelines.
func CanRead(p Persona, r RecordRef) bool {
	if p.Role != RoleAdmin && refundHidden(p, r) {
		return false
	}
	if EditsAll(p) {
		return true
	}
	for _, s := range ScopesFor(p) {
		if scopeMatches(s, r) && ownOK(s, p, r) {
			return true
		}
	}
	return false
}

func CanEdit(p Persona, r RecordRef) bool {
	if p.Role != RoleAdmin && refundHidden(p, r) {
		return false
	}
	if EditsAll(p) {
		return true
	}
	for _, s := range ScopesFor(p) {
		if scopeMatches(s, r) && ownOK(s, p, r) && s.Access == "edit" &&
			(s.Stages == nil || p.Role == RoleManager || (r.StageID != "" && slices.Contains(s.Stages, r.StageID))) {
			return true
		}
	}
	return false
}

// SensitiveGroupsFor: which groups of sensitive fields the persona may see.
func SensitiveGroupsFor(p Persona) []string {
	if EditsAll(p) {
		return slices.Clone(allGroups)
	}
	if p.Sensitive != nil {
		return slices.Clone(p.Sensitive)
	}
	out := []string{}
	for _, id := range p.Teams {
		if t := teamByID[id]; t != nil {
			for _, g := range t.Sensitive {
				if !slices.Contains(out, g) {
					out = append(out, g)
				}
			}
		}
	}
	return out
}

package crm

// The dashboard's rules, generated from apps/admin/shared (TypeScript) into data/rules.json and
// data/portal.json by `npm run export-rules` in apps/admin. That npm test fails when the files are stale,
// and testdata/rule-cases.json (expected answers computed by the TypeScript) keeps the Go logic honest.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

//go:embed data/rules.json
var rulesJSON []byte

type Role string

const (
	RoleStaff      Role = "staff"
	RoleAccountant Role = "accountant"
	RoleManager    Role = "manager"
	RoleAdmin      Role = "admin"
)

// Scope is a part of the CRM a team works in (apps/admin/shared/teams.ts).
type Scope struct {
	EntityTypeID int      `json:"entityTypeId"`
	CategoryID   int      `json:"categoryId"`
	Access       string   `json:"access"` // edit | read
	Stages       []string `json:"stages,omitempty"`
	Own          bool     `json:"own,omitempty"`
	// Where: only records whose list field holds (In) or doesn't hold (NotIn) one of these option ids.
	Where *ScopeWhere `json:"where,omitempty"`
}

// ScopeWhere is a scope's field condition (teams.ts ScopeWhere). An empty field counts for NotIn, not for In.
type ScopeWhere struct {
	Field string   `json:"field"`
	In    []string `json:"in,omitempty"`
	NotIn []string `json:"notIn,omitempty"`
}

type L10n struct {
	MN string `json:"mn"`
	EN string `json:"en"`
	KO string `json:"ko"`
}

type Team struct {
	ID        string   `json:"id"`
	Name      L10n     `json:"name"`
	Kind      string   `json:"kind"` // consultant | queue
	Workspace string   `json:"workspace"`
	Scopes    []Scope  `json:"scopes"`
	Sensitive []string `json:"sensitive"`
	Roles     []Role   `json:"roles"`
	Note      string   `json:"note,omitempty"`
}

type jsRegex struct {
	Source string `json:"source"`
	Flags  string `json:"flags"`
}

var rules struct {
	Roles       []Role  `json:"roles"`
	Teams       []Team  `json:"teams"`
	SeasonScope []Scope `json:"seasonScope"`
	Sensitive   struct {
		Codes    map[string]string `json:"codes"`
		Patterns []struct {
			jsRegex
			Group string `json:"group"`
		} `json:"patterns"`
	} `json:"sensitive"`
	// FilesToBitrix: entity type → the file fields whose files go to Bitrix24 too (sensitive.ts, kept.go).
	FilesToBitrix map[string][]string `json:"filesToBitrix"`
	Hidden        struct {
		Retired     jsRegex     `json:"retired"`
		RobotLabels []jsRegex   `json:"robotLabels"`
		ItemSets    [][]jsRegex `json:"itemSets"`
	} `json:"hidden"`
	SideStages []string `json:"sideStages"`
	// NoNextStages: stages whose next one a person picks on the card (apps/admin/shared/portal.ts).
	NoNextStages []string `json:"noNextStages"`
	FormsOwned   []string `json:"formsOwned"`
	Schools      struct {
		Fields      map[string][]string          `json:"fields"`
		OtherName   map[string]map[string]string `json:"otherName"`
		OtherOption jsRegex                      `json:"otherOption"`
	} `json:"schools"`
	SchoolOnly struct {
		Rules           []SchoolOnly      `json:"rules"`
		MainSchoolField map[string]string `json:"mainSchoolField"`
	} `json:"schoolOnly"`
	Milestones map[string][]string `json:"milestones"`
	KR         struct {
		Deal            map[string]any    `json:"deal"`
		SPA             map[string]int    `json:"spa"`
		Item            map[string]string `json:"item"`
		Steps           []Step            `json:"steps"`
		Movable         []string          `json:"movable"`
		Skippable       []string          `json:"skippable"`
		DefaultOrder    []string          `json:"defaultOrder"`
		SchoolField     string            `json:"schoolField"`
		OtherName       string            `json:"otherName"`
		RecontactDate   string            `json:"recontactDate"`
		RecontactReason string            `json:"recontactReason"`
		FeeDate         string            `json:"feeDate"`
		Slots           []dealSlot        `json:"slots"`
		SchoolLimit     map[string]int    `json:"schoolLimit"`
		OnlineDone      string            `json:"onlineDone"`
		MNDropped       string            `json:"mnDropped"`
		MNDone          string            `json:"mnDone"`
	} `json:"kr"`
	// ContractFields: the deal fields a contract stage also needs, by stage (apps/admin/shared/portal.ts).
	ContractFields map[string][]string `json:"contractFields"`
	Admissions     []admissionsField   `json:"admissions"`
	Dates          []dateField         `json:"dates"`
	OwnFields      []ownField          `json:"ownFields"`
	// Turns: the stages where the dashboard says the student, or the school or embassy, moves next (shared/turns.ts).
	Turns struct {
		Student []string `json:"student"`
		Answer  []string `json:"answer"`
	} `json:"turns"`
}

// dateField is a Bitrix24 date in a student's journey (apps/admin/shared/dates.ts DATE_FIELDS).
type dateField struct {
	ET        int      `json:"et"`
	Code      string   `json:"code"`
	Kind      string   `json:"kind"`               // interview | payment | documents | travel | class | expiry
	Deadline  bool     `json:"deadline,omitempty"` // stays on the list for a while after it passes, as late
	OpenAt    []string `json:"openAt,omitempty"`   // only while the record is in one of these stages ("DT1042_21:*" = any)
	ValidDays int      `json:"validDays,omitempty"`
}

// dealSlot is one of the Seoul deal's five school choices (krflow.ts DEAL_SLOTS).
type dealSlot struct {
	N      int    `json:"n"`
	School string `json:"school"`
	Major  string `json:"major"`
	Lang   string `json:"lang"`
	Other  string `json:"other"`
	Flag   string `json:"flag"`
}

// admissionsField is one field of the Seoul admissions form (apps/admin/shared/admissions.ts).
type admissionsField struct {
	Section   string   `json:"section"`
	Title     string   `json:"title"`
	Options   []string `json:"options"`
	Key       string   `json:"key"`
	Type      string   `json:"type"`
	Label     string   `json:"label"` // Mongolian, for the change log
	Sensitive string   `json:"sensitive"`
	Required  bool     `json:"required"` // the student's anket can't be sent without it
	PerItem   bool     `json:"perItem"`  // differs per university: not copied to the student's other items
}

type groupPattern struct {
	re    *regexp.Regexp
	group string
}

var (
	teamByID          = map[string]*Team{}
	sensitivePatterns []groupPattern
	retiredRe         *regexp.Regexp
	robotLabelRes     []*regexp.Regexp
	hiddenItemSets    [][]*regexp.Regexp
	sideStages        = map[string]bool{}
	noNextStages      = map[string]bool{}
	otherOptionRe     *regexp.Regexp
	milestoneByStage  = map[string]string{}
	// whereFields: every field a team scope filters on, per entity type (perms.ts WHERE_FIELDS).
	whereFields = map[int][]string{}
)

// WhereFieldsFor returns the field codes checked by team scope filters for an entity type.
func WhereFieldsFor(et int) []string { return slices.Clone(whereFields[et]) }

func init() {
	if err := json.Unmarshal(rulesJSON, &rules); err != nil {
		panic(fmt.Sprintf("crm: data/rules.json: %v", err))
	}
	for i := range rules.Teams {
		teamByID[rules.Teams[i].ID] = &rules.Teams[i]
		for _, s := range rules.Teams[i].Scopes {
			if s.Where != nil && !slices.Contains(whereFields[s.EntityTypeID], s.Where.Field) {
				whereFields[s.EntityTypeID] = append(whereFields[s.EntityTypeID], s.Where.Field)
			}
		}
	}
	for _, p := range rules.Sensitive.Patterns {
		sensitivePatterns = append(sensitivePatterns, groupPattern{mustJS(p.jsRegex), p.Group})
	}
	retiredRe = mustJS(rules.Hidden.Retired)
	for _, r := range rules.Hidden.RobotLabels {
		robotLabelRes = append(robotLabelRes, mustJS(r))
	}
	for _, set := range rules.Hidden.ItemSets {
		var res []*regexp.Regexp
		for _, r := range set {
			res = append(res, mustJS(r))
		}
		hiddenItemSets = append(hiddenItemSets, res)
	}
	for _, s := range rules.SideStages {
		sideStages[s] = true
	}
	for _, s := range rules.NoNextStages {
		noNextStages[s] = true
	}
	otherOptionRe = mustJS(rules.Schools.OtherOption)
	for m, stages := range rules.Milestones {
		for _, s := range stages {
			milestoneByStage[s] = m
		}
	}
	declareAccess()
}

// Teams returns every team, in the order of teams.ts.
func Teams() []Team { return rules.Teams }

// TeamByID returns the team, or nil.
func TeamByID(id string) *Team { return teamByID[id] }

// jsSpaces is what JavaScript's \s matches; Go's \s is ASCII only. Labels typed in Bitrix24 can carry
// no-break and thin spaces, so the translated patterns must match them the way the TypeScript does.
const jsSpaces = `\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// jsRegexToGo translates the JavaScript patterns the rules use (flags i/u/g, \s) into Go syntax.
func jsRegexToGo(r jsRegex) (string, error) {
	var b strings.Builder
	if strings.Contains(r.Flags, "i") {
		b.WriteString("(?i)")
	}
	for _, f := range r.Flags {
		if !strings.ContainsRune("iug", f) {
			return "", fmt.Errorf("unsupported flag %q in /%s/", f, r.Source)
		}
	}
	inClass := false
	src := []rune(r.Source)
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src):
			n := src[i+1]
			i++
			switch n {
			case 's':
				if inClass {
					b.WriteString(jsSpaces)
				} else {
					b.WriteString("[" + jsSpaces + "]")
				}
			case 'S', 'b', 'B':
				return "", fmt.Errorf(`\%c in /%s/ has no exact Go equivalent; extend jsRegexToGo`, n, r.Source)
			default:
				b.WriteRune('\\')
				b.WriteRune(n)
			}
		case c == '[' && !inClass:
			inClass = true
			b.WriteRune(c)
		case c == ']' && inClass:
			inClass = false
			b.WriteRune(c)
		default:
			b.WriteRune(c)
		}
	}
	return b.String(), nil
}

func mustJS(r jsRegex) *regexp.Regexp {
	s, err := jsRegexToGo(r)
	if err != nil {
		panic("crm: " + err.Error())
	}
	return regexp.MustCompile(s)
}

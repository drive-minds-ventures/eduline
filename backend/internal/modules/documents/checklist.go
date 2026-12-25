package documents

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// Which documents a student still has to bring comes from Bitrix24, not from us: the smart-process item
// for the student's current phase (a child of their deal) has a card section such as "Бүрдүүлэх материал",
// full of yes/no fields ("Гадаад пасспорт", "Цээж зураг"…). Staff tick a field when the document arrives.
// So the checklist is: those fields on the student's open items. See docs/bitrix-architecture §5 and the
// dashboard's materialGroups (apps/admin/web/components/StudentFlow.tsx), which reads the same sections.
//
// Today that is (export of 2026-11):
//
//	1042:21  Хэлний бэлтгэл · 2. VISA           "Бүрдүүлэх материал"                   10 lines
//	1046:31  Үндсэн анги (mn) · 2. ВИЗ МЭДҮҮЛЭХ "Материал бүрдүүлэлт"                  10 lines
//	1050:27  Үндсэн анги (kr) · 2. СОЛОНГОС     "…СОЛОНГОСООС БҮРДҮҮЛЭХ МАТЕРИАЛ", "НЭМЭЛТ МАТЕРИАЛ"
//	1050:33  Үндсэн анги (kr) · 1. МОНГОЛ       "Заавал бүрдүүлэх материал"            1 line (апостиль)
//
// New sections or pipelines show up by themselves after the portal snapshot is refreshed.

// sectionRe picks the card sections that are document checklists.
var sectionRe = regexp.MustCompile(`(?i)бүрдүүл|материал`)

// checklistTypes are the smart processes a deal's document checklists live on.
var checklistTypes = []int{1042, 1046, 1050}

// groupTitles: what the student sees above each item's list. 1050 has one item per university, so its
// title is the item's own (the school).
var groupTitles = map[string]string{
	"1042:21": "Визийн бичиг баримт",
	"1046:31": "Визийн бичиг баримт",
	"1050:33": "Монголоос бүрдүүлэх",
}

type line struct {
	Code, Label, Section string
}

type checklistIndex struct {
	byPipeline map[string][]line // "et:cat" → lines in card order
	codesByET  map[int][]string  // every field any pipeline of et uses (for crm.item.list select)
	portal     *crm.Portal
}

var loadIndex = sync.OnceValue(func() *checklistIndex { return buildIndex(crm.Snapshot()) })

func buildIndex(p *crm.Portal) *checklistIndex {
	var cards map[string][]struct {
		Title  string   `json:"title"`
		Fields []string `json:"fields"`
	}
	if err := json.Unmarshal(p.Cards, &cards); err != nil {
		panic(fmt.Sprintf("documents: portal cards: %v", err))
	}
	ix := &checklistIndex{byPipeline: map[string][]line{}, codesByET: map[int][]string{}, portal: p}
	for _, et := range checklistTypes {
		defs := p.Fields[fmt.Sprint(et)]
		seen := map[string]bool{}
		for key, sections := range cards {
			if !strings.HasPrefix(key, fmt.Sprintf("%d:", et)) {
				continue
			}
			for _, s := range sections {
				if !sectionRe.MatchString(s.Title) {
					continue
				}
				for _, code := range s.Fields {
					def := defs[code]
					if def == nil || def.Type != "boolean" || crm.IsHiddenField(def) {
						continue
					}
					ix.byPipeline[key] = append(ix.byPipeline[key], line{Code: code, Label: cleanLabel(def.Label), Section: cleanLabel(s.Title)})
					if !seen[code] {
						seen[code] = true
						ix.codesByET[et] = append(ix.codesByET[et], code)
					}
				}
			}
		}
		sort.Strings(ix.codesByET[et])
	}
	return ix
}

var spaceRe = regexp.MustCompile(`\s+`)

// cleanLabel: "⭐ Гадаад пасспорт /Өөрийн/ " → "Гадаад пасспорт /Өөрийн/". Staff labels carry markers and stray spaces.
func cleanLabel(s string) string {
	s = strings.TrimLeft(s, "⭐❤\uFE0F ")
	s = spaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	// "ОЮУТНЫ СОЛОНГОСООС БҮРДҮҮЛЭХ МАТЕРИАЛ" → "Оюутны солонгосоос бүрдүүлэх материал"
	if s == strings.ToUpper(s) && s != strings.ToLower(s) {
		r := []rune(strings.ToLower(s))
		s = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return s
}

// bxItem is one smart-process item as crm.item.list returns it (useOriginalUfNames=Y).
type bxItem struct {
	EntityTypeID int
	ID           int64
	Title        string
	StageID      string
	CategoryID   int
	Values       map[string]any
}

// Requirement is one checklist line on one item.
type Requirement struct {
	ID       string // "<et>:<itemId>:<code>", "app:<docId>" or "school:<code>"
	Label    string
	Section  string
	Received bool // ticked by staff in Bitrix24
	// Detail: the line's explanation (a university list's title can carry one after its first line).
	Detail string
	// NeededFor: the chosen universities that ask for it (school lines only).
	NeededFor []string
	// Optional: only in some cases ("… тохиолдолд"); not counted as missing.
	Optional bool
}

type Group struct {
	ID    string // "<et>:<itemId>" (its property papers; then ":papers" is its own list), "app", "app-sponsor" or "school:<section>"
	Title string
	Stage string
	// Hint: one line on what the group is for or when it is due ("D-2 визэнд", "Тэнцсэний дараа").
	Hint string
	// Later: due after a later step (interview, admission); shown, not counted as missing.
	Later bool
	// Past: its time is over (phase.go). The student sees only what they sent or were asked for in it.
	Past  bool
	Lines []Requirement
}

// checklist turns the student's items into groups. Only items in a working stage count: a closed school
// application asks for nothing. Staff progress also retains successful items.
func (ix *checklistIndex) checklist(items []bxItem, cumulative bool) []Group {
	var out []Group
	for _, it := range items {
		key := fmt.Sprintf("%d:%d", it.EntityTypeID, it.CategoryID)
		lines := ix.byPipeline[key]
		if len(lines) == 0 {
			continue
		}
		st := ix.portal.StageOf(it.StageID)
		if st == nil || (st.Semantics != "process" && !(cumulative && st.Semantics == "success")) {
			continue
		}
		title := groupTitles[key]
		if title == "" {
			title = strings.TrimSpace(it.Title)
		}
		g := Group{ID: fmt.Sprintf("%d:%d", it.EntityTypeID, it.ID), Title: title, Stage: st.Name}
		if key == "1046:31" {
			g.Hint = "Виз мэдүүлэхээс өмнөх 10 хоногт бүх материалаа бүрдүүлнэ үү. Огноог зөвлөхтэйгөө нягтлаарай."
		}
		if papersDone[it.StageID] {
			g.at(duePast)
		}
		lineOf := g.ID
		if crm.AtPropertyStage(it.StageID) {
			// The property papers take the record's own id (property.go), so the step counts and opens those.
			g.ID += ":papers"
		}
		// 1050 lists the papers for after admission with the application's.
		after := Group{ID: g.ID + ":after", Title: "Тэнцсэний дараа", Stage: st.Name, Hint: title}
		if !admitted[it.StageID] {
			after.at(dueLater)
		}
		for _, l := range lines {
			line := Requirement{ID: fmt.Sprintf("%s:%s", lineOf, l.Code), Label: l.Label, Section: l.Section,
				Received: ticked(it.Values[l.Code]), Optional: strings.Contains(l.Label, "тохиолдолд")}
			if strings.Contains(l.Label, "Тэнцсэний дараа") {
				after.Lines = append(after.Lines, line)
				continue
			}
			g.Lines = append(g.Lines, line)
		}
		out = append(out, g)
		if len(after.Lines) > 0 {
			out = append(out, after)
		}
	}
	return out
}

// ticked reads a Bitrix24 yes/no field: "Y"/"N" over REST, sometimes true/false or 1/0.
func ticked(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "Y" || x == "1"
	case float64:
		return x == 1
	}
	return false
}

// decodeItems reads a crm.item.list result: {"items":[{"id":1,"title":"…","stageId":"…","categoryId":31,"UF_…":"Y"}]}.
func decodeItems(et int, raw json.RawMessage) []bxItem {
	var wrap struct {
		Items []map[string]any `json:"items"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &wrap) != nil {
		return nil
	}
	out := make([]bxItem, 0, len(wrap.Items))
	for _, it := range wrap.Items {
		title, _ := it["title"].(string)
		stage, _ := it["stageId"].(string)
		out = append(out, bxItem{EntityTypeID: et, ID: int64(number(it["id"])), Title: title, StageID: stage,
			CategoryID: int(number(it["categoryId"])), Values: it})
	}
	return out
}

func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		var f float64
		_, _ = fmt.Sscan(x, &f) // not a number: 0
		return f
	}
	return 0
}

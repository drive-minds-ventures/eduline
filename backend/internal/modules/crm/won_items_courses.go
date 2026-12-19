package crm

import "fmt"

// The course pipelines' items on БАТАЛГААЖСАН, as robots 255 (C3, СУРГАЛТ) and 265 (C5, ХЭЛНИЙ БЭЛТГЭЛ) make them,
// read from the live portal on 19 Dec 2026. Both robots skip their item and e-mail steps once UF_CRM_AUTO_WON_RAN is
// the stage, so our move sets it and Bitrix24 needs no change. Robot 255's seat count on the course (SPA 1062) stays
// with the robot: it doesn't look at that flag.

const fWonRan = "UF_CRM_AUTO_WON_RAN"

// courseLevel is robot 255's item for one "Тохирсон түвшин" (UF_CRM_1781515601) option: a 1038 item in the level's
// pipeline and stage, with the fields that branch copies. Some branches copy fewer fields than others (no contact or
// title for 3-B, 4-A, 4-B, 5); that is how the robot has them.
type courseLevel struct {
	category int
	stage    string
	full     bool   // contact, company, title, consultant and the course fields
	noTitle  bool   // 4-A, 4-B, 5: no title, no consultant
	group    string // the deal field copied into UF_CRM_7_1788609383
	twoSpace bool   // 1-A's title has "  -  "
}

var courseLevels = map[string]courseLevel{
	"691": {category: 15, stage: "DT1038_15:NEW", full: true, group: "UF_CRM_1791265298", twoSpace: true}, // 1-A
	"693": {category: 15, stage: "DT1038_15:CLIENT", full: true, group: "UF_CRM_1791265298"},              // 1-B
	"695": {category: 29, stage: "DT1038_29:NEW", full: true, group: "UF_CRM_1791265298"},                 // 2-A
	"697": {category: 29, stage: "DT1038_29:CLIENT", full: true, group: "UF_CRM_1791265298"},              // 2-B
	"699": {category: 49, stage: "DT1038_49:NEW", full: true, group: "UF_CRM_1791265298"},                 // 3-A
	"701": {category: 49, stage: "DT1038_49:CLIENT", group: "UF_CRM_1791265298"},                          // 3-B
	"703": {category: 51, stage: "DT1038_51:NEW", noTitle: true, group: "UF_CRM_1791265298"},              // 4-A
	"705": {category: 51, stage: "DT1038_51:CLIENT", noTitle: true, group: "UF_CRM_1783302755"},           // 4-B
	"707": {category: 53, stage: "DT1038_53:NEW", noTitle: true, group: "UF_CRM_1783302755"},              // 5 (TOPIK)
}

// courseWonItems lists the items robot 255 (C3:WON) or 265 (C5:WON) would make for this deal now.
func courseWonItems(deal item, stageID string, contact map[string]any) []wonItem {
	if jsString(deal[fWonRan]) == stageID { // the robot already ran
		return nil
	}
	get := func(code string) any { return deal[code] }
	switch stageID {
	case "C5:WON":
		if bxEmpty(get("UF_CRM_1787655271")) {
			return nil
		}
		f := map[string]any{
			"assignedById": deal["assignedById"], "companyId": deal["companyId"], "contactId": deal["contactId"], "opened": "Y",
			"title":      jsString(contact["LAST_NAME"]),
			"categoryId": 19, "stageId": "DT1042_19:NEW",
			"UF_CRM_9_1787546589": get("UF_CRM_1785657202"), "UF_CRM_9_1787546688": get("UF_CRM_1785654620"),
			"UF_CRM_9_1787546738": get("UF_CRM_1785636278"), "UF_CRM_9_1787655637": get("UF_CRM_1787655271"),
			"UF_CRM_9_1788071172": get("UF_CRM_1785654583"), "UF_CRM_9_1795444592": get("UF_CRM_1795444427"),
		}
		return []wonItem{{et: 1042, fields: f, slot: -1}}
	case "C3:WON":
		lv, ok := courseLevels[jsString(first(get("UF_CRM_1781515601")))]
		if !ok {
			return nil
		}
		course := get("UF_CRM_1791257294968")
		f := map[string]any{"opened": "Y", "categoryId": lv.category, "stageId": lv.stage,
			"UF_CRM_7_1788609383": get(lv.group), "UF_CRM_7_1791805636": course}
		if !lv.noTitle {
			sep := " - "
			if lv.twoSpace {
				sep = "  -  "
			}
			f["title"] = fmt.Sprintf("%s %s%s%s", jsString(contact["NAME"]), jsString(contact["LAST_NAME"]), sep, jsString(course))
			f["assignedById"] = get("UF_CRM_1782108767")
		}
		if lv.full {
			f["companyId"], f["contactId"] = deal["companyId"], deal["contactId"]
			f["UF_CRM_7_1788609287"], f["UF_CRM_7_1788609330"] = get("UF_CRM_1791776987"), get("UF_CRM_1779886415")
			f["UF_CRM_7_1791776709"], f["UF_CRM_7_1791776736"] = get("UF_CRM_1791776373"), get("UF_CRM_1791775656")
		}
		if lv.stage == "DT1038_51:CLIENT" || lv.stage == "DT1038_53:NEW" {
			delete(f, "UF_CRM_7_1791805636") // 4-B and 5 copy only the group
		}
		return []wonItem{{et: 1038, fields: f, slot: -1}}
	}
	return nil
}

// courseWon: the course pipelines' БАТАЛГААЖСАН.
func courseWon(stageID string) bool { return stageID == "C3:WON" || stageID == "C5:WON" }

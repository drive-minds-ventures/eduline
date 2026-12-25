package demo

import (
	"fmt"
	"slices"
	"time"
)

// addRefunds puts two more made-up refund requests (smart process 1080) on the demo's own students: a Seoul service
// fee, which the exported demo has none of, and a D4 registration fee.
func (p *Portal) addRefunds() {
	deals := func(category int64) []record {
		var out []record
		for _, d := range p.table(2) {
			if toInt(d["categoryId"]) == category && toInt(d["contactId"]) > 0 && toInt(d["assignedById"]) > 0 {
				out = append(out, d)
			}
		}
		slices.SortFunc(out, func(a, b record) int { return int(toInt(a["id"]) - toInt(b["id"])) })
		return out
	}
	for i, r := range []struct {
		category, nth   int
		stage, typ, cur string
		paid            int64
		reason          string
	}{
		{9, 0, "CLIENT", "2913", "2927", 300000, "Гэр бүлийн шалтгаанаар цуцалж байна"},
		{5, 0, "CLIENT", "2917", "2925", 330000, "Сургуулиа сольсон"},
	} {
		list := deals(int64(r.category))
		if r.nth >= len(list) {
			continue
		}
		d := list[r.nth]
		p.seq++
		at := p.now().Add(-time.Duration(i+1) * 26 * time.Hour).UTC().Format(jsISO)
		p.table(1080)[p.seq] = record{"id": p.seq, "categoryId": 71, "stageId": "DT1080_71:" + r.stage, "title": fmt.Sprint(d["title"]) + " - буцаалт",
			"assignedById": d["assignedById"], "contactId": d["contactId"], "parentId2": d["id"], "createdTime": at, "updatedTime": at, "movedTime": at,
			"UF_CRM_23_REFUND_TYPE": r.typ, "UF_CRM_23_CURRENCY": r.cur, "UF_CRM_23_PAID_AMOUNT": r.paid, "UF_CRM_23_REASON": r.reason}
	}
}

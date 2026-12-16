package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

func client(p *Portal) *bitrix.Client {
	return bitrix.New(bitrix.Options{WebhookURL: WebhookURL, RatePerSec: 1000, WriteEnabled: true, Transport: p})
}

func TestLoadsAndShiftsDates(t *testing.T) {
	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	same := newAt(func() time.Time { return anchor })
	later := newAt(func() time.Time { return anchor.Add(10 * 24 * time.Hour) })
	if len(same.items[2]) < 100 || len(same.contacts) < 100 || len(same.users) < 20 {
		t.Fatalf("seed: %d deals, %d contacts, %d users", len(same.items[2]), len(same.contacts), len(same.users))
	}
	var checked int
	for id, it := range same.items[2] {
		a, _ := it["updatedTime"].(string)
		b, _ := later.items[2][id]["updatedTime"].(string)
		ta, err1 := time.Parse(time.RFC3339Nano, a)
		tb, err2 := time.Parse(time.RFC3339Nano, b)
		if err1 != nil || err2 != nil {
			continue
		}
		if tb.Sub(ta) != 10*24*time.Hour {
			t.Fatalf("deal %d: %s → %s", id, a, b)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no dated deals")
	}
	if shiftOne("2026-12-03", 48*time.Hour+time.Hour) != "2026-12-05" || shiftOne("hello", time.Hour) != "hello" {
		t.Fatal("shiftOne")
	}
}

func TestDecodeQuery(t *testing.T) {
	enc, _ := bitrix.EncodeQuery(map[string]any{"filter": map[string]any{"@stageId": []string{"C9:NEW", "C9:WON"}, "%title": "Бат"}, "select": []string{"id"}, "start": 50, "on": true})
	got := DecodeQuery(enc)
	b, _ := json.Marshal(got)
	if string(b) != `{"filter":{"%title":"Бат","@stageId":["C9:NEW","C9:WON"]},"on":"Y","select":["id"],"start":"50"}` {
		t.Fatalf("decoded: %s", b)
	}
}

func TestMethodsThroughTheClient(t *testing.T) {
	p := New()
	c := client(p)
	ctx := context.Background()

	// Lists page by 50 with a total, directly and inside a batch.
	full, err := c.CallFull(ctx, "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"categoryId": 9}, "select": []string{"id"}})
	if err != nil || full.Total == nil || *full.Total < 50 {
		t.Fatalf("list: %v %v", err, full.Total)
	}
	res, err := c.Batch(ctx, map[string]bitrix.Cmd{
		"p2":   {Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2, "filter": map[string]any{"categoryId": 9}, "start": 50}},
		"st":   {Method: "crm.status.list", Params: map[string]any{"filter": map[string]any{"ENTITY_ID": "DEAL_STAGE_9"}}},
		"bad":  {Method: "no.such.method", Params: map[string]any{}},
		"list": {Method: "lists.element.get", Params: map[string]any{"IBLOCK_TYPE_ID": "lists", "IBLOCK_ID": 37}},
	})
	if err != nil || res.Totals["p2"] != *full.Total || res.Errors["bad"] == "" {
		t.Fatalf("batch: %v %+v", err, res.Errors)
	}
	var stages []map[string]any
	_ = json.Unmarshal(res.Results["st"], &stages)
	if len(stages) == 0 || stages[0]["STATUS_ID"] != "C9:NEW" {
		t.Fatalf("stages: %v", stages)
	}
	var opts []map[string]string
	_ = json.Unmarshal(res.Results["list"], &opts)
	if len(opts) == 0 || opts[0]["ID"] != "3701" || !strings.HasPrefix(opts[len(opts)-1]["NAME"], "Бусад") {
		t.Fatalf("list 37: %v", opts)
	}

	// Moving a Seoul deal to БАТАЛГААЖСАН makes two university items per chosen school, once.
	var deal map[string]any
	for _, id := range sortedIDs(p.items[2]) {
		d := p.items[2][id]
		if toInt(d["categoryId"]) == 9 && d["stageId"] == "C9:PREPARATION" && !truthy(d["UF_CRM_AUTO_SLOT1_ITEMS"]) {
			deal = d
			break
		}
	}
	if deal == nil {
		t.Fatal("no Seoul deal at consultation")
	}
	before := len(p.items[1050])
	id := toInt(deal["id"])
	for _, stage := range []string{"C9:WON", "C9:LOSE", "C9:WON"} { // the second confirmation makes nothing more
		if err := c.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id,
			"fields": map[string]any{"stageId": stage, "UF_CRM_1785406192": "3901", // slot 1 only
				"UF_CRM_1785639619": "", "UF_CRM_1785639651": "", "UF_CRM_1785639689": "", "UF_CRM_1785639714": ""}}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var cats []int64
	for _, it := range p.items[1050] {
		if toInt(it["parentId2"]) == id {
			cats = append(cats, toInt(it["categoryId"]))
			if it["UF_CRM_13_1786430297"] != "3701" { // list 39's "Gachon University" is list 37's first
				t.Fatalf("item school: %v", it["UF_CRM_13_1786430297"])
			}
		}
	}
	slices.Sort(cats)
	if len(p.items[1050])-before != 2 || !slices.Equal(cats, []int64{27, 33}) || deal["UF_CRM_AUTO_SLOT1_ITEMS"] != "Y" {
		t.Fatalf("robot made %d items: %v", len(p.items[1050])-before, cats)
	}
	// Notes and duplicates.
	if err := c.Call(ctx, "crm.timeline.comment.add", map[string]any{"fields": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": "deal", "COMMENT": "Утсаар ярьсан"}}, nil); err != nil {
		t.Fatal(err)
	}
	var notes []map[string]any
	if err := c.Call(ctx, "crm.timeline.comment.list", map[string]any{"filter": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": "deal"}}, &notes); err != nil || len(notes) != 1 {
		t.Fatalf("notes: %v %v", err, notes)
	}
	var contact map[string]any
	for _, cid := range sortedIDs(p.contacts) {
		if l, ok := p.contacts[cid]["PHONE"].([]any); ok && len(l) > 0 {
			contact = p.contacts[cid]
			break
		}
	}
	phone := jsStr(contact["PHONE"].([]any)[0].(map[string]any)["VALUE"])
	var dup struct {
		Contact []int64 `json:"CONTACT"`
	}
	if err := c.Call(ctx, "crm.duplicate.findbycomm", map[string]any{"entity_type": "CONTACT", "type": "PHONE", "values": []string{phone}}, &dup); err != nil ||
		!slices.Contains(dup.Contact, toInt(contact["ID"])) {
		t.Fatalf("findbycomm %s: %v %v", phone, err, dup)
	}
	// An e-mail with digits in it is matched as written, not by its digits.
	var mailContact map[string]any
	for _, cid := range sortedIDs(p.contacts) {
		if l, ok := p.contacts[cid]["EMAIL"].([]any); ok && len(l) > 0 {
			mailContact = p.contacts[cid]
			break
		}
	}
	mail := jsStr(mailContact["EMAIL"].([]any)[0].(map[string]any)["VALUE"])
	dup.Contact = nil
	if err := c.Call(ctx, "crm.duplicate.findbycomm", map[string]any{"entity_type": "CONTACT", "type": "EMAIL", "values": []string{strings.ToUpper(mail)}}, &dup); err != nil ||
		!slices.Contains(dup.Contact, toInt(mailContact["ID"])) {
		t.Fatalf("findbycomm %s: %v %v", mail, err, dup)
	}
	if err := c.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": 1}, nil); err == nil {
		t.Fatal("missing item should fail")
	}
}

// The other teams' "contract confirmed" robots: a deal moved to WON goes on into its smart process, once.
func TestWonRobotsMakeTheFirstStep(t *testing.T) {
	p := New()
	c := client(p)
	ctx := context.Background()
	cases := []struct {
		cat    int64
		fields map[string]any
		et     int
		stage  string
	}{
		{7, map[string]any{"UF_CRM_1785406192": "3701", "UF_CRM_AUTO_SLOT1_ITEMS": nil}, 1046, "DT1046_25:NEW"},
		{5, map[string]any{"UF_CRM_1787655271": "5501", "UF_CRM_AUTO_WON_RAN": nil}, 1042, "DT1042_19:NEW"},
		{3, map[string]any{"UF_CRM_1781515601": "697", "UF_CRM_AUTO_WON_RAN": nil}, 1038, "DT1038_29:CLIENT"}, // 2-B
	}
	for _, tc := range cases {
		var deal map[string]any
		for _, id := range sortedIDs(p.items[2]) {
			if d := p.items[2][id]; toInt(d["categoryId"]) == tc.cat && !strings.HasSuffix(jsStr(d["stageId"]), "WON") {
				deal = d
				break
			}
		}
		id := toInt(deal["id"])
		count := func() int {
			n := 0
			for _, it := range p.items[tc.et] {
				if toInt(it["parentId2"]) == id && it["stageId"] == tc.stage {
					n++
				}
			}
			return n
		}
		for _, stage := range []string{fmt.Sprintf("C%d:WON", tc.cat), fmt.Sprintf("C%d:LOSE", tc.cat), fmt.Sprintf("C%d:WON", tc.cat)} {
			f := map[string]any{"stageId": stage}
			if stage != fmt.Sprintf("C%d:LOSE", tc.cat) && count() == 0 {
				for k, v := range tc.fields {
					f[k] = v
				}
			}
			if err := c.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": f}, nil); err != nil {
				t.Fatal(err)
			}
		}
		if count() != 1 {
			t.Errorf("C%d: %d items at %s, want 1", tc.cat, count(), tc.stage)
		}
	}
}

func TestJourneyReadsDashboardDeal(t *testing.T) {
	p := newAt(time.Now)
	for id, it := range p.items[2] {
		if it["contactId"] == nil || it["stageId"] == nil {
			continue
		}
		var deal map[string]any
		if err := client(p).Read(t.Context(), "crm.deal.get", map[string]any{"id": id}, &deal); err != nil {
			t.Fatal(err)
		}
		for legacy, field := range map[string]string{"CONTACT_ID": "contactId", "CATEGORY_ID": "categoryId", "STAGE_ID": "stageId"} {
			if fmt.Sprint(deal[legacy]) != fmt.Sprint(it[field]) {
				t.Fatalf("mismatched %s", legacy)
			}
		}
		return
	}
	t.Fatal("no linked deals")
}

// Package demo is a made-up Bitrix24 for the dashboard's demo (BITRIX_DEMO=1; never in production): the real
// pipelines, stages and fields with fake students. It is a port of apps/admin/demo/fake.ts. The
// students themselves are seeded by that TypeScript and exported to portal.json.gz (npm run export-rules in
// apps/admin), so both demos show the same people; dates are shifted so the demo always looks current.
//
// Portal is an http.RoundTripper: give it to bitrix.Options.Transport and every call stays in memory.
package demo

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
)

//go:embed portal.json.gz
var portalGz []byte

// WebhookURL is the made-up webhook the client is pointed at; nothing ever leaves the process.
const WebhookURL = "https://demo.invalid/rest/0/demo/"

type record = map[string]any

type stage struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Sort      int     `json:"sort"`
	Color     *string `json:"color"`
	Semantics string  `json:"semantics"`
}

type pipeline struct {
	EntityTypeID int     `json:"entityTypeId"`
	CategoryID   int     `json:"categoryId"`
	Stages       []stage `json:"stages"`
}

type fieldDef struct {
	Label     string `json:"label"`
	Type      string `json:"type"`
	Multiple  bool   `json:"multiple"`
	Mandatory bool   `json:"mandatory"`
	Items     []struct {
		ID    string `json:"id"`
		Value string `json:"value"`
	} `json:"items"`
	IblockID int `json:"iblockId"`
}

type comment struct {
	EntityType string `json:"entityType"`
	ID         int64  `json:"id"`
	Text       string `json:"text"`
	At         string `json:"at"`
}

// Portal is the demo's whole state. Changes (stage moves, notes) live until the process restarts.
type Portal struct {
	mu          sync.Mutex
	seq         int64
	users       []record
	items       map[int]map[int64]record
	contacts    map[int64]record
	companies   map[int64]record
	comments    []comment
	pipelines   []pipeline
	fields      map[string]map[string]fieldDef
	lists       map[int][]string
	schoolLists []int
	allSchools  bool       // the lists have realSchools too (schools.go)
	Workflows   [][2]int64 // business processes started: [template id, deal id]
	files       map[int64]demoFile
	now         func() time.Time
	// copyRobotsOff: the "Copy SPA"/"Move SPA" robots are switched off, as Bitrix24's are on a pipeline whose
	// robots our app runs (tests turn it on with the demo-only method demo.copyRobots.off).
	copyRobotsOff bool
	// toPDF sets the contracts as Bitrix24 does, in the Word file's own layout; nil = our simple layout.
	toPDF contractdoc.Convert
}

type seed struct {
	Anchor      time.Time                      `json:"anchor"`
	Seq         int64                          `json:"seq"`
	Users       []record                       `json:"users"`
	Items       map[string][]record            `json:"items"`
	Contacts    []record                       `json:"contacts"`
	Comments    []comment                      `json:"comments"`
	Pipelines   []pipeline                     `json:"pipelines"`
	Fields      map[string]map[string]fieldDef `json:"fields"`
	Lists       map[string][]string            `json:"lists"`
	SchoolLists []int                          `json:"schoolLists"`
}

// New loads the demo, with every date moved forward by the time since it was seeded.
func New() *Portal { return newAt(time.Now) }

func newAt(now func() time.Time) *Portal {
	zr, err := gzip.NewReader(bytes.NewReader(portalGz))
	if err != nil {
		panic(fmt.Sprintf("demo: portal.json.gz: %v", err))
	}
	dec := json.NewDecoder(zr)
	dec.UseNumber()
	var s seed
	if err := dec.Decode(&s); err != nil {
		panic(fmt.Sprintf("demo: portal.json.gz: %v", err))
	}
	shift := now().Sub(s.Anchor)
	p := &Portal{seq: s.Seq, users: s.Users, items: map[int]map[int64]record{}, contacts: map[int64]record{}, companies: map[int64]record{},
		pipelines: s.Pipelines, fields: s.Fields, lists: map[int][]string{}, schoolLists: s.SchoolLists, now: now}
	for et, list := range s.Items {
		n, _ := strconv.Atoi(et)
		t := map[int64]record{}
		for _, it := range list {
			shiftDates(it, shift)
			t[toInt(it["id"])] = it
		}
		p.items[n] = t
	}
	for _, c := range s.Contacts {
		shiftDates(c, shift)
		if c["DATE_MODIFY"] == nil {
			c["DATE_MODIFY"] = now().UTC().Format(jsISO)
		}
		p.contacts[toInt(c["ID"])] = c
	}
	for _, c := range s.Comments {
		c.At = shiftOne(c.At, shift).(string)
		p.comments = append(p.comments, c)
	}
	for id, names := range s.Lists {
		n, _ := strconv.Atoi(id)
		p.lists[n] = names
	}
	p.addRefunds()
	return p
}

var (
	reDateTime = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$`)
	reDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

const jsISO = "2006-01-02T15:04:05.000Z"

func shiftDates(r record, d time.Duration) {
	for k, v := range r {
		r[k] = shiftOne(v, d)
	}
}

func shiftOne(v any, d time.Duration) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	if reDateTime.MatchString(s) {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t.Add(d).UTC().Format(jsISO)
		}
	}
	if reDate.MatchString(s) {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			return t.AddDate(0, 0, int(d/(24*time.Hour))).Format("2006-01-02")
		}
	}
	return v
}

func (p *Portal) nowISO() string { return p.now().UTC().Format(jsISO) }

func (p *Portal) table(et int) map[int64]record {
	if p.items[et] == nil {
		p.items[et] = map[int64]record{}
	}
	return p.items[et]
}

/* ───────────── values the way JavaScript compares them ───────────── */

func toInt(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, _ := x.Float64()
		return int64(f)
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

// jsStr is JavaScript's String(v).
func jsStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = jsStr(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v)
}

// jsStrOrEmpty is String(v ?? ”).
func jsStrOrEmpty(v any) string {
	if v == nil {
		return ""
	}
	return jsStr(v)
}

func asList(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

var reFilterKey = regexp.MustCompile(`^(!@|[@%!>]=?|<=?)?(.+)$`)

// match is fake.ts's filter: @ in, !@ not in, % contains, ! not, >= and <= as strings, else equal (or "contains" for lists).
func match(it record, filter map[string]any) bool {
	for raw, want := range filter {
		m := reFilterKey.FindStringSubmatch(raw)
		op, key := m[1], m[2]
		v := it[key]
		switch op {
		case "@":
			found := false
			for _, w := range asList(want) {
				if jsStr(w) == jsStr(v) {
					found = true
				}
			}
			if !found {
				return false
			}
		case "!@":
			for _, w := range asList(want) {
				if jsStr(w) == jsStr(v) {
					return false
				}
			}
		case "%":
			if !strings.Contains(strings.ToLower(jsStrOrEmpty(v)), strings.ToLower(jsStr(want))) {
				return false
			}
		case "!":
			if jsStr(v) == jsStr(want) {
				return false
			}
		case ">":
			if !(jsStr(v) > jsStr(want)) {
				return false
			}
		case ">=":
			if !(jsStr(v) >= jsStr(want)) {
				return false
			}
		case "<=":
			if !(jsStr(v) <= jsStr(want)) {
				return false
			}
		default:
			if l, ok := v.([]any); ok {
				if !slices.ContainsFunc(l, func(e any) bool { return jsStr(e) == jsStr(want) }) {
					return false
				}
			} else if jsStrOrEmpty(v) != jsStr(want) {
				return false
			}
		}
	}
	return true
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

/* ───────────── transport ───────────── */

// RoundTrip answers a Bitrix24 REST call (POST <webhook>/<method>.json with a JSON body).
func (p *Portal) RoundTrip(req *http.Request) (*http.Response, error) {
	method := strings.TrimSuffix(req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:], ".json")
	params := map[string]any{}
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		_ = dec.Decode(&params)
	}
	if method == templateDocx {
		id := req.URL.Query().Get("id")
		docx, found, _ := contractdoc.TemplateFile(id)
		if !found {
			docx = templateFile(id)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document"}},
			Body: io.NopCloser(bytes.NewReader(docx)), ContentLength: int64(len(docx)), Request: req}, nil
	}
	if method == itemFile {
		p.mu.Lock()
		f, found := p.files[toInt(req.URL.Query().Get("fileId"))]
		p.mu.Unlock()
		if !found {
			return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/octet-stream"},
			"Content-Disposition": {mime.FormatMediaType("attachment", map[string]string{"filename": f.name})}},
			Body: io.NopCloser(bytes.NewReader(f.data)), ContentLength: int64(len(f.data)), Request: req}, nil
	}
	if method == contractPDF {
		pdf, err := p.contractPDF(req.Context(), req.URL.Query().Get("id"))
		if err != nil {
			return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(err.Error())), Request: req}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/pdf"}},
			Body: io.NopCloser(bytes.NewReader(pdf)), ContentLength: int64(len(pdf)), Request: req}, nil
	}
	p.mu.Lock()
	out, err := p.dispatch(method, params)
	p.mu.Unlock()
	status := http.StatusOK
	if err != nil {
		status = http.StatusBadRequest
		out = response{"error": "FAKE_ERROR", "error_description": err.Error()}
	}
	body, _ := json.Marshal(out)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)), Request: req}, nil
}

type response map[string]any

func ok(result any) response { return response{"result": result} }

func (p *Portal) dispatch(method string, q map[string]any) (response, error) {
	switch method {
	case "demo.copyRobots.off":
		p.copyRobotsOff = true
		return ok(true), nil
	case "server.time":
		return ok(p.nowISO()), nil
	case "profile", "user.current":
		return ok(p.users[0]), nil
	case "user.get":
		ids := asMap(q["filter"])["ID"]
		if ids == nil {
			ids = q["ID"]
		}
		list := p.users
		if ids != nil {
			want := asList(ids)
			list = slices.DeleteFunc(slices.Clone(p.users), func(u record) bool {
				return !slices.ContainsFunc(want, func(w any) bool { return jsStr(w) == jsStr(u["ID"]) })
			})
		}
		return response{"result": list, "total": len(list)}, nil
	case "crm.item.fields":
		fields := map[string]any{}
		for code, f := range p.fields[jsStr(q["entityTypeId"])] {
			var items []map[string]string
			for _, x := range f.Items {
				items = append(items, map[string]string{"ID": x.ID, "VALUE": x.Value})
			}
			settings := map[string]any{}
			if f.IblockID != 0 {
				settings["IBLOCK_ID"] = f.IblockID
			}
			fields[code] = map[string]any{"title": code, "formLabel": f.Label, "type": f.Type, "isMultiple": f.Multiple, "isRequired": f.Mandatory,
				"upperName": code, "items": items, "settings": settings}
		}
		return ok(map[string]any{"fields": fields}), nil
	case "crm.status.list":
		return ok(p.statuses(jsStrOrEmpty(asMap(q["filter"])["ENTITY_ID"]))), nil
	case "crm.item.list":
		if f, ok := q["filter"].(map[string]any); ok && len(f) == 0 { // as the real portal does
			return nil, fmt.Errorf("Invalid value {} to match with parameter {filter}. Should be value of type array.")
		}
		for k := range asMap(q["filter"]) { // as the real portal does: deals and their items are joined by contact
			if reFilterKey.FindStringSubmatch(k)[2] == "parentId2" {
				return nil, fmt.Errorf("field 'PARENT_ID_2' is not allowed in filter")
			}
		}
		if toInt(q["entityTypeId"]) == 3 { // contacts, as crm.item.list names their fields
			t := map[int64]record{}
			for id, c := range p.contacts {
				t[id] = record{"id": id, "updatedTime": c["DATE_MODIFY"]}
			}
			return listOf(t, q), nil
		}
		return p.itemList(q), nil
	case "crm.documentgenerator.document.list":
		var docs []map[string]any
		f := asMap(q["filter"])
		if after, all := f[">id"]; all { // the import of contract numbers: every deal's, a page at a time
			for _, id := range sortedIDs(p.table(2)) {
				if d := p.contract(id); d != nil && contractIDs+id > toInt(after) && len(docs) < 50 {
					docs = append(docs, d)
				}
			}
		} else if d := p.contract(toInt(f["entityId"])); d != nil {
			docs = append(docs, d)
		}
		return ok(map[string]any{"documents": docs}), nil
	case "crm.documentgenerator.template.get":
		id := jsStr(q["id"])
		if !slices.Contains([]string{"33", "53", "55", "61", "63"}, id) {
			return nil, fmt.Errorf("Template not found")
		}
		return ok(map[string]any{"template": map[string]any{"id": id, "name": "Demo contract " + id, "active": "Y",
			"updateTime": "2026-12-19T00:00:00+08:00", "downloadMachine": WebhookURL + templateDocx + "?id=" + id}}), nil
	case "crm.documentgenerator.document.get":
		d := p.contract(toInt(q["id"]) - contractIDs)
		if d == nil {
			return nil, fmt.Errorf("Document not found")
		}
		return ok(map[string]any{"document": d}), nil
	case "crm.deal.list": // older servers' sign-up link looked for the contact's open deal this way
		f := asMap(q["filter"])
		var out []map[string]string
		ids := sortedIDs(p.table(2))
		slices.Reverse(ids) // ID DESC, the only order the link asks for
		for _, id := range ids {
			d := p.table(2)[id]
			if (f["CONTACT_ID"] != nil && jsStr(f["CONTACT_ID"]) != jsStr(d["contactId"])) ||
				(f["CATEGORY_ID"] != nil && jsStr(f["CATEGORY_ID"]) != jsStr(d["categoryId"])) ||
				(f["CLOSED"] != nil && jsStr(f["CLOSED"]) != map[bool]string{true: "N", false: "Y"}[p.open(d)]) {
				continue
			}
			out = append(out, map[string]string{"ID": strconv.FormatInt(id, 10)})
		}
		return response{"result": out, "total": len(out)}, nil
	case "crm.deal.add": // the deal older servers' sign-up link made, as crm.item.add would
		fields := map[string]any{}
		for k, name := range map[string]string{"TITLE": "title", "CATEGORY_ID": "categoryId", "CONTACT_ID": "contactId",
			"COMMENTS": "comments", "SOURCE_DESCRIPTION": "sourceDescription"} {
			if v, ok := asMap(q["fields"])[k]; ok {
				fields[name] = v
			}
		}
		res, err := p.dispatch("crm.item.add", map[string]any{"entityTypeId": 2, "fields": fields})
		if err != nil {
			return nil, err
		}
		return ok(res["result"].(map[string]any)["item"].(record)["id"]), nil
	case "crm.item.get":
		it := p.table(int(toInt(q["entityTypeId"])))[toInt(q["id"])]
		if it == nil {
			return nil, fmt.Errorf("Not found")
		}
		return ok(map[string]any{"item": it}), nil
	case "crm.item.add":
		et := int(toInt(q["entityTypeId"]))
		f := map[string]any{}
		for k, v := range asMap(q["fields"]) {
			f[k] = v
		}
		if f["stageId"] == nil || f["stageId"] == "" {
			for _, pipe := range p.pipelines {
				if pipe.EntityTypeID == et && int64(pipe.CategoryID) == toInt(f["categoryId"]) && len(pipe.Stages) > 0 {
					f["stageId"] = pipe.Stages[0].ID
				}
			}
		}
		if ids, ok := f["contactIds"].([]any); ok && len(ids) > 0 && f["contactId"] == nil {
			f["contactId"] = ids[0]
		}
		it := p.add(et, f)
		for k, v := range f {
			it[k] = p.fileValue(et, it, k, v)
		}
		return ok(map[string]any{"item": it}), nil
	case "crm.item.update":
		et := int(toInt(q["entityTypeId"]))
		it := p.table(et)[toInt(q["id"])]
		if it == nil {
			return nil, fmt.Errorf("Not found")
		}
		now := p.nowISO()
		prev := it["stageId"]
		fields := asMap(q["fields"])
		if s, ok := fields["stageId"]; ok && s != nil && s != "" && jsStr(s) != jsStr(it["stageId"]) {
			it["movedTime"] = now
		}
		for k, v := range fields {
			it[k] = p.fileValue(et, it, k, v)
		}
		it["updatedTime"] = now
		if jsStr(it["stageId"]) != jsStr(prev) {
			p.robots(et, it)
		}
		return ok(map[string]any{"item": it}), nil
	case "crm.item.productrow.set":
		// Deals and smart invoices: the rows replace the record's, and the amount follows them as on the portal. A
		// row's price is the price after its discount; a percentage discount of 100% needs discountSum, as on the portal.
		owner := rowOwner(jsStr(q["ownerType"]))
		if owner == 0 {
			return nil, fmt.Errorf("ownerType must be D or SI")
		}
		it := p.table(owner)[toInt(q["ownerId"])]
		if it == nil {
			return nil, fmt.Errorf("Not found")
		}
		rows, _ := q["productRows"].([]any)
		total := 0.0
		for _, r := range rows {
			row := asMap(r)
			if toInt(row["discountTypeId"]) == 2 && toFloat(row["discountRate"]) == 100 && row["discountSum"] == nil {
				return nil, fmt.Errorf("CRM_PRODUCTROW_NORMALIZATION_DISCOUNT_SUM_REQUIRED")
			}
			total += toFloat(row["price"]) * toFloat(row["quantity"])
		}
		it["productRows"], it["opportunity"] = rows, math.Round(total*100)/100
		return ok(map[string]any{"productRows": rows}), nil
	case "crm.item.productrow.list":
		f := asMap(q["filter"])
		it := p.table(max(rowOwner(jsStr(f["=ownerType"])), 2))[toInt(f["=ownerId"])]
		if it == nil {
			return ok(map[string]any{"productRows": []any{}}), nil
		}
		rows, _ := it["productRows"].([]any)
		return ok(map[string]any{"productRows": rows}), nil
	case "crm.item.delete":
		delete(p.table(int(toInt(q["entityTypeId"]))), toInt(q["id"]))
		return ok([]any{}), nil
	case "imopenlines.crm.chat.getLastId":
		// Every other deal came in through an open channel.
		id := toInt(q["CRM_ENTITY"])
		if id%2 != 0 {
			return nil, fmt.Errorf("Chat not found")
		}
		return ok(7000 + id), nil
	case "crm.contact.get":
		id := q["id"]
		if id == nil {
			id = q["ID"]
		}
		c := p.contacts[toInt(id)]
		if c == nil {
			return nil, fmt.Errorf("Not found")
		}
		return ok(c), nil
	case "crm.contact.list":
		ids := sortedIDs(p.contacts)
		all := []record{}
		for _, id := range ids {
			if c := p.contacts[id]; match(c, asMap(q["filter"])) {
				all = append(all, c)
			}
		}
		return response{"result": all[:min(50, len(all))], "total": len(all)}, nil
	case "crm.contact.add":
		return ok(p.addContact(asMap(q["fields"]))), nil
	case "crm.contact.update":
		c := p.contacts[toInt(q["id"])]
		if c == nil {
			return nil, fmt.Errorf("Not found")
		}
		for k, v := range asMap(q["fields"]) {
			c[k] = v
		}
		c["DATE_MODIFY"] = p.nowISO()
		return ok(true), nil
	case "crm.contact.delete":
		delete(p.contacts, toInt(q["id"]))
		return ok(true), nil
	case "crm.company.add": // a registration form's parent phone (crm/forms.go)
		p.seq++
		id := p.seq // the phones below take the next ones
		c := record{"ID": strconv.FormatInt(id, 10), "DATE_CREATE": p.nowISO(), "DATE_MODIFY": p.nowISO()}
		for k, v := range asMap(q["fields"]) {
			c[k] = v
		}
		for _, k := range []string{"PHONE", "EMAIL", "IM"} {
			if c[k] != nil {
				c[k] = p.mergeComms(nil, asList(c[k]))
			}
		}
		p.companies[id] = c
		return ok(id), nil
	case "crm.company.get":
		c := p.companies[toInt(q["id"])]
		if c == nil {
			return nil, fmt.Errorf("Not found")
		}
		return ok(c), nil
	case "crm.company.update":
		c := p.companies[toInt(q["id"])]
		if c == nil {
			return nil, fmt.Errorf("Not found")
		}
		for k, v := range asMap(q["fields"]) {
			if k == "PHONE" || k == "EMAIL" || k == "IM" {
				old, _ := c[k].([]any)
				c[k] = p.mergeComms(old, asList(v))
				continue
			}
			c[k] = v
		}
		return ok(true), nil
	case "crm.company.list":
		all := []record{}
		for _, id := range sortedIDs(p.companies) {
			if c := p.companies[id]; match(c, asMap(q["filter"])) {
				all = append(all, c)
			}
		}
		return response{"result": all[:min(50, len(all))], "total": len(all)}, nil
	case "crm.duplicate.findbycomm":
		return ok(p.findByComm(jsStr(q["type"]), asList(q["values"]))), nil
	case "crm.timeline.comment.add":
		f := asMap(q["fields"])
		p.comments = append(p.comments, comment{EntityType: jsStr(f["ENTITY_TYPE"]), ID: toInt(f["ENTITY_ID"]), Text: jsStrOrEmpty(f["COMMENT"]), At: p.nowISO()})
		return ok(len(p.comments)), nil
	case "crm.timeline.comment.get":
		i := toInt(q["id"]) - 1
		if i < 0 || i >= int64(len(p.comments)) {
			return nil, fmt.Errorf("Not found")
		}
		c := p.comments[i]
		return ok(map[string]any{"ID": jsStr(q["id"]), "ENTITY_ID": c.ID, "ENTITY_TYPE": c.EntityType, "CREATED": c.At, "COMMENT": c.Text}), nil
	case "crm.timeline.comment.list":
		f := asMap(q["filter"])
		out := []map[string]any{}
		for i := len(p.comments) - 1; i >= 0; i-- {
			c := p.comments[i]
			if c.ID == toInt(f["ENTITY_ID"]) && c.EntityType == jsStr(f["ENTITY_TYPE"]) {
				out = append(out, map[string]any{"ID": strconv.Itoa(i + 1), "CREATED": c.At, "AUTHOR_ID": "1", "COMMENT": c.Text})
			}
		}
		return ok(out), nil
	case "tasks.task.list":
		return response{"result": map[string]any{"tasks": []any{}}, "total": 0}, nil
	case "bizproc.workflow.template.list":
		return ok([]map[string]any{{"ID": "77", "NAME": "Хураамж баталгаажсан и-мэйл", "DOCUMENT_TYPE": []string{"crm", "CCrmDocumentDeal", "DEAL"}}}), nil
	case "bizproc.workflow.start":
		doc := ""
		if l := asList(q["DOCUMENT_ID"]); len(l) > 2 {
			doc = jsStrOrEmpty(l[2])
		}
		p.Workflows = append(p.Workflows, [2]int64{toInt(q["TEMPLATE_ID"]), toInt(strings.TrimPrefix(doc, "DEAL_"))})
		return ok(fmt.Sprintf("wf%d", len(p.Workflows))), nil
	case "lists.element.get":
		id := int(toInt(q["IBLOCK_ID"]))
		all := p.elements(id)
		from, to := 0, len(all)
		if start, ok := q["start"]; ok { // asked by the page, as every reader of ours does: 50 at a time
			from = min(max(int(toInt(start)), 0), len(all))
			to = min(from+50, len(all))
		}
		out := make([]map[string]string, 0, to-from)
		for _, e := range all[from:to] {
			out = append(out, map[string]string{"ID": e.id, "NAME": e.name})
		}
		res := response{"result": out, "total": len(all)}
		if to < len(all) {
			res["next"] = to
		}
		return res, nil
	case "batch":
		return p.batch(asMap(q["cmd"])), nil
	}
	return nil, fmt.Errorf("Fake portal has no %s", method)
}

func sortedIDs[T any](m map[int64]T) []int64 {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (p *Portal) statuses(entityID string) []map[string]any {
	var et, cat int
	if m := regexp.MustCompile(`^DEAL_STAGE(?:_(\d+))?$`).FindStringSubmatch(entityID); m != nil {
		et = 2
		cat, _ = strconv.Atoi(m[1])
	} else if m := regexp.MustCompile(`^DYNAMIC_(\d+)_STAGE_(\d+)$`).FindStringSubmatch(entityID); m != nil {
		et, _ = strconv.Atoi(m[1])
		cat, _ = strconv.Atoi(m[2])
	} else {
		return []map[string]any{}
	}
	out := []map[string]any{}
	for _, pipe := range p.pipelines {
		if pipe.EntityTypeID != et || pipe.CategoryID != cat {
			continue
		}
		for _, s := range pipe.Stages {
			var sem any
			switch s.Semantics {
			case "success":
				sem = "S"
			case "failure":
				sem = "F"
			}
			out = append(out, map[string]any{"STATUS_ID": s.ID, "NAME": s.Name, "SORT": strconv.Itoa(s.Sort), "COLOR": s.Color, "SEMANTICS": sem})
		}
	}
	return out
}

func (p *Portal) itemList(q map[string]any) response {
	et := int(toInt(q["entityTypeId"]))
	t := p.table(et)
	if et == 2 { // a deal's closed, as Bitrix24 keeps it: Y once it is in a won or lost stage
		with := make(map[int64]record, len(t))
		for id, d := range t {
			c := maps.Clone(d)
			c["closed"] = map[bool]string{true: "N", false: "Y"}[p.open(d)]
			with[id] = c
		}
		t = with
	}
	return listOf(t, q)
}

func listOf(t map[int64]record, q map[string]any) response {
	all := []record{}
	for _, id := range sortedIDs(t) { // Map order in fake.ts is insertion order: ids ascend
		if it := t[id]; match(it, asMap(q["filter"])) {
			all = append(all, it)
		}
	}
	key, dir := "id", "ASC"
	if o := asMap(q["order"]); len(o) > 0 {
		for k, v := range o { // fake.ts reads the first entry; the dashboard always sends one
			key, dir = k, strings.ToUpper(jsStr(v))
		}
	}
	sort.SliceStable(all, func(a, b int) bool {
		x, y := jsStr(all[a][key]), jsStr(all[b][key])
		if x == y {
			return false
		}
		if dir == "DESC" {
			return x > y
		}
		return x < y
	})
	start := int(toInt(q["start"]))
	page := all[min(start, len(all)):min(start+50, len(all))]
	r := response{"result": map[string]any{"items": page}, "total": len(all)}
	if start+50 < len(all) {
		r["next"] = start + 50
	}
	return r
}

var nonDigit = regexp.MustCompile(`\D`)

func (p *Portal) findByComm(typ string, values []any) any {
	want := make([]string, len(values))
	for i, v := range values {
		s := jsStr(v)
		if d := nonDigit.ReplaceAllString(s, ""); typ == "PHONE" && d != "" {
			want[i] = d // phones compare by their digits; e-mails (student24@example.com) as they are
		} else {
			want[i] = strings.ToLower(s)
		}
	}
	var ids []int64
	for _, id := range sortedIDs(p.contacts) {
		c := p.contacts[id]
		list := c["EMAIL"]
		if typ == "PHONE" {
			list = c["PHONE"]
		}
		l, _ := list.([]any)
		hit := false
		for _, x := range l {
			val := jsStrOrEmpty(asMap(x)["VALUE"])
			for _, v := range want {
				if typ == "PHONE" {
					tail := v
					if len(tail) > 8 {
						tail = tail[len(tail)-8:]
					}
					if strings.HasSuffix(nonDigit.ReplaceAllString(val, ""), tail) {
						hit = true
					}
				} else if strings.ToLower(val) == v {
					hit = true
				}
			}
		}
		if hit {
			ids = append(ids, toInt(c["ID"]))
		}
	}
	if len(ids) == 0 {
		return []any{}
	}
	return map[string]any{"CONTACT": ids}
}

func (p *Portal) batch(cmds map[string]any) response {
	result, errs, totals, next := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	for k, c := range cmds {
		cmd := jsStr(c)
		method, query, _ := strings.Cut(cmd, "?")
		r, err := p.dispatch(method, DecodeQuery(query))
		if err != nil {
			errs[k] = map[string]string{"error": "FAKE_ERROR", "error_description": err.Error()}
			continue
		}
		result[k] = r["result"]
		if t, ok := r["total"]; ok {
			totals[k] = t
		}
		if n, ok := r["next"]; ok {
			next[k] = n
		}
	}
	return ok(map[string]any{"result": result, "result_error": errs, "result_total": totals, "result_next": next})
}

func (p *Portal) list(iblock int) []string {
	if l, ok := p.lists[iblock]; ok {
		return l
	}
	base := []string{"Сонголт 1", "Сонголт 2"}
	if slices.Contains(p.schoolLists, iblock) {
		return []string{"Gachon University", "Inha University", "Бусад / Сургуулийн нэр бичих/"}
	}
	return base
}

// mergeComms changes the phones, e-mails or messengers sent with their ID and adds the others, as Bitrix24 does.
func (p *Portal) mergeComms(old, sent []any) []any {
	out := slices.Clone(old)
	for _, x := range sent {
		e := record{}
		for k, v := range asMap(x) {
			e[k] = v
		}
		i := slices.IndexFunc(out, func(o any) bool { return e["ID"] != nil && jsStr(asMap(o)["ID"]) == jsStr(e["ID"]) })
		if i >= 0 {
			out[i] = e
			continue
		}
		p.seq++
		e["ID"] = strconv.FormatInt(p.seq, 10)
		out = append(out, e)
	}
	return out
}

func (p *Portal) addContact(fields map[string]any) int64 {
	p.seq++
	c := record{"ID": strconv.FormatInt(p.seq, 10), "DATE_CREATE": p.nowISO(), "DATE_MODIFY": p.nowISO()}
	for k, v := range fields {
		c[k] = v
	}
	p.contacts[p.seq] = c
	return p.seq
}

func (p *Portal) add(et int, fields map[string]any) record {
	p.seq++
	now := p.nowISO()
	it := record{"id": p.seq, "entityTypeId": et, "createdTime": now, "updatedTime": now, "assignedById": 1}
	for k, v := range fields {
		it[k] = v
	}
	p.table(et)[p.seq] = it
	return it
}

// sameSchool: the same school in another slot's list (each choice slot has its own Bitrix24 list).
func (p *Portal) sameSchool(id any, to int) any {
	want := strconv.FormatInt(toInt(id), 10)
	for _, from := range choiceLists {
		name := p.elementName(from, want)
		if name == "" {
			continue
		}
		for _, e := range p.elements(to) {
			if e.name == name {
				return e.id
			}
		}
	}
	return nil
}

// robots: the few Bitrix24 robots the D2 Korea card depends on. 4.1 makes a confirmation link, 4.2 with a 0 fee
// confirms itself, and БАТАЛГААЖСАН creates one item per chosen university in "1. МОНГОЛ" and "2. СОЛОНГОС",
// only for slots whose "item created" flag is empty, then sets it.
func (p *Portal) robots(et int, it record) {
	if st := jsStr(it["stageId"]); et == 2 && (st == "C3:WON" || st == "C5:WON" || st == "C7:WON") {
		p.wonRobots(it)
	}
	p.nextPipeline(et, it)
	if et != 2 || toInt(it["categoryId"]) != 9 {
		return
	}
	// 413's eduline-forms step skips a deal whose 4.1 e-mails (and so its confirmation link) are our app's.
	if it["stageId"] == "C9:EXECUTING" && jsStr(it["UF_CRM_EMAIL_BY_APP"]) != "C9:EXECUTING" {
		it["UF_CRM_1795160647816"] = fmt.Sprintf("https://eduline-forms.example/contract/%d", toInt(it["id"]))
		it["UF_CRM_1795160621745"] = nil
	}
	if it["stageId"] == "C9:PREPAYMENT_INVOICE" && toFloat(it["opportunity"]) == 0 {
		it["stageId"], it["movedTime"] = "C9:WON", p.nowISO()
	}
	if it["stageId"] != "C9:WON" {
		return
	}
	slots := [][3]string{
		{"UF_CRM_1785406192", "UF_CRM_1789722943", "UF_CRM_1795444427"}, {"UF_CRM_1785639619", "UF_CRM_1789722957", "UF_CRM_1795444442"},
		{"UF_CRM_1785639651", "UF_CRM_1789722976", "UF_CRM_1795444453"}, {"UF_CRM_1785639689", "", "UF_CRM_1795444464"}, {"UF_CRM_1785639714", "", "UF_CRM_1795444477"},
	}
	name, _, _ := strings.Cut(jsStrOrEmpty(it["title"]), " — ")
	for n, s := range slots {
		school, major, other := s[0], s[1], s[2]
		flag := fmt.Sprintf("UF_CRM_AUTO_SLOT%d_ITEMS", n+1)
		if !truthy(it[school]) || truthy(it[flag]) {
			continue
		}
		it[flag] = "Y"
		for _, cat := range []int{33, 27} {
			label := "1. МОНГОЛ"
			if cat == 27 {
				label = "2. СОЛОНГОС"
			}
			var majorV any
			if major != "" {
				majorV = it[major]
			}
			otherV := it[other]
			if !truthy(otherV) {
				otherV = nil
			}
			now := p.nowISO()
			p.add(1050, map[string]any{
				"title": name + " — " + label, "categoryId": cat, "stageId": fmt.Sprintf("DT1050_%d:NEW", cat),
				"contactId": it["contactId"], "assignedById": it["assignedById"], "UF_CRM_13_1786430297": p.sameSchool(it[school], 37),
				"UF_CRM_13_1788612651": it["UF_CRM_1785657202"], "UF_CRM_13_1789723148": majorV, "UF_CRM_13_1795444548": otherV,
				"createdTime": now, "updatedTime": now, "movedTime": now,
			})
		}
	}
}

// copyTo: the "Copy SPA" robots (375, 485, 533, 515, 385, 437): an item that reaches the stage is copied, fields and
// all, into the smart process's next pipeline.
var copyTo = map[string]string{
	"DT1042_19:SUCCESS": "DT1042_21:NEW", "DT1042_21:SUCCESS": "DT1042_41:PREPARATION", "DT1042_41:CLIENT": "DT1042_47:NEW",
	"DT1042_41:SUCCESS": "DT1042_43:NEW", "DT1046_25:SUCCESS": "DT1046_31:NEW", "DT1050_27:SUCCESS": "DT1050_35:NEW",
}

// moveTo: the "Move SPA" robots of Сургалт (303, 321, 565, 567, 569): a passed level's item goes to the next level.
var moveTo = map[string]string{
	"DT1038_15:SUCCESS": "DT1038_29:NEW", "DT1038_29:SUCCESS": "DT1038_49:NEW", "DT1038_49:SUCCESS": "DT1038_51:NEW",
	"DT1038_51:SUCCESS": "DT1038_53:NEW", "DT1038_53:SUCCESS": "DT1038_55:NEW",
}

// customerTo: the customer centre's hand-over stages, whose robots (463, 635, 637) copy the deal to the team.
var customerTo = map[string]string{"C1:UC_VYB9IX": "C9:PREPARATION", "C1:UC_Z57UA5": "C5:NEW", "C1:UC_FIUPZ1": "C7:NEW"}

func (p *Portal) nextPipeline(et int, it record) {
	if p.copyRobotsOff {
		return
	}
	var cat int
	stage := jsStr(it["stageId"])
	if et == 2 {
		if to := customerTo[stage]; to != "" {
			f := maps.Clone(it)
			for _, k := range []string{"id", "createdTime", "updatedTime"} {
				delete(f, k)
			}
			copied := p.add(2, f)
			_, _ = fmt.Sscanf(to, "C%d:", &cat)
			copied["categoryId"], copied["stageId"], copied["movedTime"] = cat, to, p.nowISO()
		}
		return
	}
	to, isCopy := copyTo[stage]
	if !isCopy {
		if to = moveTo[stage]; to == "" {
			return
		}
	}
	if _, err := fmt.Sscanf(to, "DT%d_%d:", &et, &cat); err != nil {
		return
	}
	if isCopy {
		f := maps.Clone(it)
		for _, k := range []string{"id", "createdTime", "updatedTime"} {
			delete(f, k)
		}
		it = p.add(et, f)
	}
	it["categoryId"], it["stageId"], it["movedTime"] = cat, to, p.nowISO()
}

// wonRobots: the other teams' "contract confirmed" robots (fake.ts wonRobots), so a deal confirmed in the demo goes
// on into its smart process as it does on the portal: D2 Mongolia one 1046 school item per chosen slot, D4 one 1042
// school item, Сургалт one 1038 item in the class of the student's level.
func (p *Portal) wonRobots(it record) {
	now := p.nowISO()
	name, _, _ := strings.Cut(jsStrOrEmpty(it["title"]), " — ")
	mk := func(et, cat int, stage, label string, extra map[string]any) {
		f := map[string]any{"title": name + " — " + label, "categoryId": cat, "stageId": stage,
			"contactId": it["contactId"], "assignedById": it["assignedById"], "createdTime": now, "updatedTime": now, "movedTime": now}
		for k, v := range extra {
			f[k] = v
		}
		p.add(et, f)
	}
	switch toInt(it["categoryId"]) {
	case 7:
		slots := []string{"UF_CRM_1785406192", "UF_CRM_1785639619", "UF_CRM_1785639651", "UF_CRM_1785639689", "UF_CRM_1785639714"}
		itemSlots := []string{"UF_CRM_11_1785406270", "UF_CRM_11_1785641792", "UF_CRM_11_1785641824", "UF_CRM_11_1785641852", "UF_CRM_11_1785641877"}
		for n, school := range slots {
			flag := fmt.Sprintf("UF_CRM_AUTO_SLOT%d_ITEMS", n+1)
			if !truthy(it[school]) || truthy(it[flag]) || (n == 1 && jsStr(it[school]) == "987") {
				continue
			}
			it[flag] = "Y"
			mk(1046, 25, "DT1046_25:NEW", "1. СУРГУУЛЬ", map[string]any{itemSlots[n]: it[school]})
		}
	case 5:
		if jsStr(it["UF_CRM_AUTO_WON_RAN"]) != jsStr(it["stageId"]) && truthy(it["UF_CRM_1787655271"]) {
			mk(1042, 19, "DT1042_19:NEW", "1. СУРГУУЛЬ", nil)
			it["UF_CRM_AUTO_WON_RAN"] = it["stageId"]
		}
	case 3:
		// Тохирсон түвшин (UF_CRM_1781515601): 1-A … 5 (TOPIK) → the level's pipeline, A at NEW and B at CLIENT.
		levels := map[string][2]any{"691": {15, "NEW"}, "693": {15, "CLIENT"}, "695": {29, "NEW"}, "697": {29, "CLIENT"},
			"699": {49, "NEW"}, "701": {49, "CLIENT"}, "703": {51, "NEW"}, "705": {51, "CLIENT"}, "707": {53, "NEW"}}
		l, ok := levels[jsStr(it["UF_CRM_1781515601"])]
		if jsStr(it["UF_CRM_AUTO_WON_RAN"]) == jsStr(it["stageId"]) || !ok {
			return
		}
		cat := l[0].(int)
		// Robot 255 takes the class start from "Хичээл эхлэх өдөр" up to 4A, from "Хичээл эхлэх хугацаа" after it.
		start := "UF_CRM_1791265298"
		if l[1] == "CLIENT" && cat == 51 || cat == 53 {
			start = "UF_CRM_1783302755"
		}
		mk(1038, cat, fmt.Sprintf("DT1038_%d:%s", cat, l[1]), fmt.Sprintf("%d-Р ТҮВШИН", map[int]int{15: 1, 29: 2, 49: 3, 51: 4, 53: 5}[cat]),
			map[string]any{"UF_CRM_7_1788609383": it[start]})
		it["UF_CRM_AUTO_WON_RAN"] = it["stageId"]
	}
}

// truthy is JavaScript's !!v.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case json.Number:
		return toFloat(x) != 0
	case float64:
		return x != 0
	case int, int64:
		return toInt(x) != 0
	}
	return true
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case float64:
		return x
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	case int, int64:
		return float64(toInt(x))
	}
	return 0
}

// NewClient is a Bitrix24 client on a fresh demo portal. Writes are on: they only change the demo.
func NewClient(cacheTTL time.Duration) *bitrix.Client { return newClient(New(), cacheTTL) }

// NewClientWith is the client of a running demo server: with a converter for the contracts' Word files (deps.ToPDF) and
// the real schools in the school lists, so the price list is as long as the real one.
func NewClientWith(cacheTTL time.Duration, toPDF contractdoc.Convert) *bitrix.Client {
	p := New()
	p.toPDF, p.allSchools = toPDF, true
	return newClient(p, cacheTTL)
}

func newClient(p *Portal, cacheTTL time.Duration) *bitrix.Client {
	return bitrix.New(bitrix.Options{WebhookURL: WebhookURL, RatePerSec: 1000, CacheTTL: cacheTTL, WriteEnabled: true, Transport: p})
}

// The contract Bitrix24's robot generates at stage 4.1: one document per deal at the contract stage or past it, as
// crm.documentgenerator.document.get describes it. Its PDF is served at contractPDF (a made-up method).
const (
	contractIDs = 500_000 // document id = this + the deal's id
	contractPDF = "demo.contract.pdf"
)

var contractTemplate = map[string]string{"5": "55", "7": "61", "9": "53"}

// contractTitle: the document's title is its template's name and number, as the portal's own are.
var contractTitle = map[string]string{"5": "Хэлний бэлтгэлийн гэрээ", "7": "Үндсэн ангийн гэрээ", "9": "Сөүл салбарын гэрээ"}

var contractStage = regexp.MustCompile(`^C(5:(PREPARATION|PREPAYMENT_INVOICE|WON)|7:(PREPAYMENT_INVOICE|EXECUTING|WON)|9:(EXECUTING|PREPAYMENT_INVOICE|WON))$`)

func (p *Portal) contract(dealID int64) map[string]any {
	d := p.table(2)[dealID]
	// The robot skips the document once our app made the contract (the condition Cyberio adds to robots 349/413).
	if d == nil || !contractStage.MatchString(jsStr(d["stageId"])) || jsStr(d["UF_CRM_CONTRACT_BY_APP"]) == "Y" {
		return nil
	}
	id := strconv.FormatInt(contractIDs+dealID, 10)
	return map[string]any{"id": id, "templateId": contractTemplate[jsStr(d["categoryId"])], "title": fmt.Sprintf("%s 2026/%d", contractTitle[jsStr(d["categoryId"])], dealID%1000+200),
		"entityId": strconv.FormatInt(dealID, 10), "number": fmt.Sprintf("2026/%d", dealID%1000+200), "createTime": "2026-01-01T00:00:00+08:00",
		// Newer than the simpler PDFs this portal served before, so a database that kept one reads the contract again.
		"updateTime": "2026-12-25T00:00:00+08:00", "publicUrl": "", "pdfUrlMachine": WebhookURL + contractPDF + "?id=" + id}
}

// contractPDF is the document's PDF: the company's own contract (contractdoc/templates), filled in from the deal and
// its contact as Bitrix24's generator does, with made-up values for what the demo records don't have.
func (p *Portal) contractPDF(ctx context.Context, id string) ([]byte, error) {
	template, title, at, values, ok := p.contractParts(id)
	if !ok {
		return nil, fmt.Errorf("Document not found")
	}
	// Outside the lock: the conversion takes a second or more.
	return contractdoc.PDFOrText(ctx, p.toPDF, template, title, contractdoc.Sample(template, at, values), at)
}

func (p *Portal) contractParts(id string) (template, title string, at time.Time, values map[string]string, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	dealID := toInt(id) - contractIDs
	d, deal := p.contract(dealID), p.table(2)[dealID]
	if d == nil {
		return "", "", at, nil, false
	}
	at = p.now()
	if t, err := time.Parse(time.RFC3339, jsStrOrEmpty(deal["movedTime"])); err == nil {
		at = t
	}
	return jsStr(d["templateId"]), jsStr(d["title"]), at, p.contractValues(deal), true
}

// contractValues: what the demo deal and its contact hold, by placeholder.
func (p *Portal) contractValues(deal record) map[string]string {
	v := map[string]string{"Id": fmt.Sprintf("ТЕСТ-%06d", toInt(deal["id"]))}
	for code, x := range deal {
		def, isField := p.fields["2"][code]
		if !isField || !truthy(x) {
			continue
		}
		if s := p.printed(def, x); s != "" {
			v["UfCrm"+strings.TrimPrefix(code, "UF_CRM_")] = s
		}
	}
	if o := toFloat(deal["opportunity"]); o > 0 {
		v["TotalRaw"] = strconv.FormatFloat(o, 'f', 0, 64)
	}
	c := p.contacts[toInt(deal["contactId"])]
	multi := func(field string, n int) string {
		if l := asList(c[field]); n < len(l) {
			return jsStrOrEmpty(asMap(l[n])["VALUE"])
		}
		return ""
	}
	v["ContactLastName"], v["ContactName"] = jsStrOrEmpty(c["LAST_NAME"]), jsStrOrEmpty(c["NAME"])
	v["ContactPhone"], v["ContactPhoneAnother"], v["ContactEmail"] = multi("PHONE", 0), multi("PHONE", 1), multi("EMAIL", 0)
	for _, code := range []string{"UF_CRM_1779882720", "UF_CRM_1779882735"} { // register and passport numbers
		v["ContactUfCrm"+strings.TrimPrefix(code, "UF_CRM_")] = jsStrOrEmpty(c[code])
	}
	for _, u := range p.users {
		if toInt(u["ID"]) == toInt(deal["assignedById"]) {
			v["AssignedName"] = strings.TrimSpace(jsStrOrEmpty(u["LAST_NAME"]) + " " + jsStrOrEmpty(u["NAME"]))
		}
	}
	return v
}

// printed: a field's value in words. A list field's is its option's name ("" for an option the demo doesn't have).
func (p *Portal) printed(def fieldDef, v any) string {
	if l := asList(v); len(l) > 0 {
		v = l[0]
	}
	id := jsStrOrEmpty(v)
	switch def.Type {
	case "enumeration":
		for _, o := range def.Items {
			if o.ID == id {
				return o.Value
			}
		}
		return ""
	case "iblock_element":
		if name := p.elementName(def.IblockID, id); !strings.HasPrefix(name, "Сонголт") {
			return name
		}
		return ""
	case "string":
		return id
	}
	return "" // dates and people: nothing on the contracts of the pipelines that have a document
}

// open: the deal is at a working stage (not won or lost), as Bitrix24's CLOSED = N.
func (p *Portal) open(d record) bool {
	for _, pipe := range p.pipelines {
		if pipe.EntityTypeID == 2 && jsStr(pipe.CategoryID) == jsStr(d["categoryId"]) {
			for _, st := range pipe.Stages {
				if st.ID == jsStr(d["stageId"]) {
					return st.Semantics == "process"
				}
			}
		}
	}
	return true
}

// templateDocx (a made-up method) serves a document template: our own file, or for one we have none for (33), a few
// paragraphs with placeholders.
const templateDocx = "demo.template.docx"

func templateFile(id string) []byte {
	paras := []string{
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Демо гэрээ ` + id + `</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>{DateCreate}   № {DateCreate~Y} / {Id}</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>Овог: {Contact</w:t></w:r><w:r><w:t>LastName}</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>Нэр: {ContactName}, утас: {ContactPhone}, и-мэйл: {ContactEmail}</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>Сургууль: {UfCrm1795359989}. Хөтөлбөр: {UfCrm1785657202}.</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>Төлбөр: {TotalRaw}. Хураамжийн төрөл: {UfCrm1789377157591}.</w:t></w:r></w:p>`,
		`<w:p><w:r><w:t>Зөвлөх: {AssignedName}</w:t></w:r></w:p>`,
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		strings.Join(paras, "") + `</w:body></w:document>`
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	_, _ = w.Write([]byte(doc))
	_ = z.Close()
	return b.Bytes()
}

// itemFile (a made-up method) serves a file kept in a record's file field: the field's urlMachine points here, as
// the portal's points to crm.controller.item.getFile.
const itemFile = "demo.item.file"

type demoFile struct {
	name string
	data []byte
}

// fileValue: a value written to a file field, ["name", "base64"] or {"fileData": [...]} (a list of them when the
// field is multiple, where {"id": n} keeps a file it has), is kept and shown as the portal shows a file:
// {id, url, urlMachine}. Anything else is as is.
func (p *Portal) fileValue(et int, it record, code string, v any) any {
	d, found := p.fields[strconv.Itoa(et)][code]
	if !found || d.Type != "file" {
		return v
	}
	id := toInt(it["id"])
	had, _ := it[code].([]any)
	one := func(x any) any {
		if m := asMap(x); m != nil && m["fileData"] == nil && m["id"] != nil && m["url"] == nil {
			// {"id": n}: keep that file (a multiple field's update lists the files it keeps).
			for _, h := range had {
				if toInt(asMap(h)["id"]) == toInt(m["id"]) {
					return h
				}
			}
			return x
		}
		if m := asMap(x); m != nil && m["fileData"] != nil {
			x = m["fileData"]
		}
		pair, _ := x.([]any)
		if len(pair) != 2 {
			return x
		}
		data, err := base64.StdEncoding.DecodeString(jsStr(pair[1]))
		if err != nil {
			return x
		}
		p.seq++
		if p.files == nil {
			p.files = map[int64]demoFile{}
		}
		p.files[p.seq] = demoFile{name: jsStr(pair[0]), data: data}
		q := fmt.Sprintf("?entityTypeId=%d&id=%d&fieldName=%s&fileId=%d", et, id, code, p.seq)
		return map[string]any{"id": p.seq, "url": "https://demo.invalid/bitrix/services/main/ajax.php" + q, "urlMachine": WebhookURL + itemFile + q}
	}
	if d.Multiple {
		if l, ok := v.([]any); ok && len(l) > 0 {
			if _, isList := l[0].([]any); isList || asMap(l[0]) != nil {
				out := make([]any, 0, len(l))
				for _, x := range l {
					out = append(out, one(x))
				}
				return out
			}
		}
		return []any{one(v)}
	}
	return one(v)
}

// rowOwner: the entity type a product row owner type names (D = deal, SI = smart invoice), 0 if neither.
func rowOwner(t string) int {
	switch t {
	case "D":
		return 2
	case "SI":
		return 31
	}
	return 0
}

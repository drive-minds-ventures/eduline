package crm

// Admin → Test students: make a dummy student in any deal pipeline, step it through the
// stages with made-up values in the required fields, then remove it and everything robots created for it.
// Test students are titled "[ТЕСТ] …" and kept in app.crm_test_records so they can be found and removed.

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	testPrefix = "[ТЕСТ]"
	spInvoice  = 31 // smart invoices
)

var testChildTypes = []int{spSurgalt, spD4, spD2MN, spD2KR, spClasses, spAlumni, spRefund, spInvoice}

type testRecord struct {
	ID           int64       `json:"id"`
	CreatedBy    string      `json:"created_by"`
	CreatedAt    string      `json:"created_at"`
	EntityTypeID int         `json:"entity_type_id"`
	ItemID       int64       `json:"item_id"`
	ContactID    *int64      `json:"contact_id"`
	Title        string      `json:"title"`
	RemovedAt    *string     `json:"removed_at"`
	StageID      *string     `json:"stageId"`
	Gone         bool        `json:"gone"`
	Children     []testChild `json:"children"`
}

type testChild struct {
	EntityTypeID int    `json:"entityTypeId"`
	ID           int64  `json:"id"`
	Title        any    `json:"title"`
	StageID      string `json:"stageId"`
}

func (m *Module) openTestRecords(ctx context.Context) ([]testRecord, error) {
	rows, err := m.d.DB.Query(ctx, `select id, created_by, created_at, entity_type_id, item_id, contact_id, title
		from app.crm_test_records where removed_at is null order by id desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []testRecord{}
	for rows.Next() {
		var r testRecord
		var at time.Time
		if err := rows.Scan(&r.ID, &r.CreatedBy, &at, &r.EntityTypeID, &r.ItemID, &r.ContactID, &r.Title); err != nil {
			return nil, err
		}
		r.CreatedAt = at.UTC().Format(d1Time)
		r.Children = []testChild{}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GET /admin/v1/crm/test/records: the open test students, their stage, and what robots made for them.
func (m *Module) testRecords(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	recs, err := m.openTestRecords(ctx)
	if err != nil {
		return err
	}
	cmds := map[string]bitrix.Cmd{}
	for _, x := range recs {
		cmds[fmt.Sprintf("d%d", x.ItemID)] = bitrix.Cmd{Method: "crm.item.get", Params: map[string]any{"entityTypeId": x.EntityTypeID, "id": x.ItemID}}
		if x.EntityTypeID == 2 && x.ContactID != nil && *x.ContactID > 0 {
			for _, t := range testChildTypes {
				cmds[fmt.Sprintf("c%d_%d", x.ItemID, t)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
					"entityTypeId": t, "filter": map[string]any{"contactId": *x.ContactID}, "select": []string{"id", "title", "stageId", "categoryId", "parentId2"}}}
			}
		}
	}
	if len(cmds) > 0 {
		res, err := m.d.Bitrix.Batch(ctx, cmds)
		if err != nil {
			return bitrixUnavailable(err)
		}
		for i := range recs {
			x := &recs[i]
			it := decodeItem(res.Results[fmt.Sprintf("d%d", x.ItemID)], "item")
			x.Gone = it == nil
			if it != nil {
				s := str(it["stageId"])
				x.StageID = &s
			}
			for _, t := range testChildTypes {
				for _, ch := range decodeItems(res.Results[fmt.Sprintf("c%d_%d", x.ItemID, t)], "items") {
					if !ofDeal(ch, x.ItemID) {
						continue
					}
					x.Children = append(x.Children, testChild{EntityTypeID: t, ID: num(ch["id"]), Title: ch["title"], StageID: str(ch["stageId"])})
				}
			}
		}
	}
	return httpx.OK(w, recs)
}

// POST /admin/v1/crm/test/records  {categoryId, email?, phone?}: a test student (contact + deal) at the
// pipeline's first stage, owned by the admin.
func (m *Module) createTestRecord(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		CategoryID int    `json:"categoryId"`
		Email      string `json:"email"`
		Phone      string `json:"phone"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	a := actualFrom(ctx)
	portal := m.portalNow(ctx, false).Portal
	pipe := portal.PipelineOf(2, in.CategoryID)
	if pipe == nil || len(pipe.Stages) == 0 {
		return httpx.NewError(http.StatusBadRequest, "bad_pipeline", "No such deal pipeline.")
	}
	token, via := m.via(ctx, a)
	stamp := time.Now().UTC().Format("01-02 15:04")
	email := strings.TrimSpace(in.Email)
	if email == "" {
		email = a.Email
	}
	contact := map[string]any{"NAME": testPrefix, "LAST_NAME": pipe.Name + " " + stamp, "EMAIL": []map[string]string{{"VALUE": email, "VALUE_TYPE": "WORK"}}}
	if in.Phone != "" {
		contact["PHONE"] = []map[string]string{{"VALUE": in.Phone, "VALUE_TYPE": "MOBILE"}}
	}
	var contactID int64
	if err := m.copy.CallAs(ctx, token, "crm.contact.add", map[string]any{"fields": contact}, &contactID); err != nil {
		return bitrixErr(err)
	}
	title := fmt.Sprintf("%s %s · %s", testPrefix, pipe.Name, stamp)
	fields := map[string]any{"title": title, "categoryId": pipe.CategoryID, "stageId": pipe.Stages[0].ID, "contactIds": []int64{contactID}}
	if a.BitrixUserID != nil {
		fields["assignedById"] = *a.BitrixUserID
	}
	var out struct {
		Item item `json:"item"`
	}
	if err := m.copy.CallAs(ctx, token, "crm.item.add", map[string]any{"entityTypeId": 2, "fields": fields, "useOriginalUfNames": "Y"}, &out); err != nil {
		return bitrixErr(err)
	}
	id := num(out.Item["id"])
	if _, err := m.d.DB.Exec(ctx, `insert into app.crm_test_records (created_by, entity_type_id, item_id, contact_id, title) values ($1, 2, $2, $3, $4)`,
		a.Email, id, contactID, title); err != nil {
		return err
	}
	m.logAction(ctx, "test.create", 2, id, LogData{Title: title, Via: via})
	m.Bump(2)
	return httpx.OK(w, map[string]any{"ok": true, "entityTypeId": 2, "id": id})
}

// POST /admin/v1/crm/test/fill/{et}/{id}  {stageId?}: made-up values for the fields a test record needs before
// moving to a stage (the next one by default). Nothing is saved.
func (m *Module) fillTestRecord(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		StageID string `json:"stageId"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	portal := m.portalNow(ctx, false).Portal
	it, ref, err := m.loadItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !isTestTitle(it["title"]) && !m.parentIsTest(ctx, it) {
		return httpx.NewError(http.StatusBadRequest, "not_test", "Only test records can be auto-filled.")
	}
	target := in.StageID
	if pipe := portal.PipelineOf(et, ref.CategoryID); target == "" && pipe != nil {
		if s := NextStage(pipe, str(it["stageId"])); s != nil {
			target = s.ID
		}
	}
	if target == "" {
		return httpx.OK(w, map[string]any{"stageId": nil, "values": map[string]any{}, "skipped": []string{}})
	}
	defs := portal.Fields[fmt.Sprint(et)]
	values, skipped := map[string]any{}, []string{}
	for _, code := range missingFor(portal, et, it, target) {
		d := defs[code]
		if d == nil {
			if typ, ok := systemTypes[code]; ok {
				d = &FieldDef{Type: typ}
			}
		}
		var v any
		if d != nil {
			v = m.dummy(ctx, d)
		}
		// Not an answer that stops the contract (contract_stops.go).
		for _, f := range contractFields {
			if f.Code == code && slices.Contains(f.Risk, jsString(first(v))) {
				for _, o := range d.Items {
					if !slices.Contains(f.Risk, o.ID) {
						v = o.ID
						break
					}
				}
			}
		}
		if v == nil {
			skipped = append(skipped, code)
		} else {
			values[code] = v
		}
	}
	return httpx.OK(w, map[string]any{"stageId": target, "values": values, "skipped": skipped})
}

// parentIsTest: the item belongs to a test student: its deal or its contact is one the test lab made.
func (m *Module) parentIsTest(ctx context.Context, it item) bool {
	parent, contact := num(it["parentId2"]), num(it["contactId"])
	if parent == 0 && contact == 0 {
		return false
	}
	var ok bool
	_ = m.d.DB.QueryRow(ctx, `select exists (select 1 from app.crm_test_records where removed_at is null
		and ((entity_type_id = 2 and item_id = $1) or contact_id = $2))`, parent, contact).Scan(&ok)
	return ok
}

// dummy is a made-up value for a field; nil when it must be filled by hand (files, CRM links).
func (m *Module) dummy(ctx context.Context, d *FieldDef) any {
	one := func(v any) any {
		if d.Multiple {
			return []any{v}
		}
		return v
	}
	switch d.Type {
	case "string", "text":
		return one("ТЕСТ")
	case "integer", "double":
		return one(1)
	case "date":
		return one(today())
	case "datetime":
		return one(time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	case "boolean":
		return "Y"
	case "url":
		return one("https://example.com")
	case "money":
		return one("1|MNT")
	case "enumeration":
		if len(d.Items) > 0 {
			return one(safeOption(d))
		}
	case "employee":
		if b := actualFrom(ctx).BitrixUserID; b != nil {
			return one(*b)
		}
	case "iblock_element":
		if d.IblockID != 0 {
			if opts, err := m.listOptions(ctx, d.IblockID); err == nil && len(opts) > 0 {
				return one(opts[0].ID)
			}
		}
	}
	return nil
}

// DELETE /admin/v1/crm/test/records: remove every test student, its contact, and the smart-process items robots
// made for it.
func (m *Module) removeTestRecords(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	recs, err := m.openTestRecords(ctx)
	if err != nil {
		return err
	}
	removed := 0
	problems := []string{}
	for _, x := range recs {
		if err := m.removeTest(ctx, x, &removed); err != nil {
			problems = append(problems, x.Title+": "+err.Error())
			continue
		}
		if _, err := m.d.DB.Exec(ctx, `update app.crm_test_records set removed_at = now() where id = $1`, x.ID); err != nil {
			return err
		}
	}
	d := LogData{Title: fmt.Sprintf("%d records removed", removed)}
	if len(problems) > 0 {
		d.OK, d.Error = falsePtr(), strings.Join(problems, "; ")
	}
	m.logAction(ctx, "test.cleanup", 0, 0, d)
	for _, t := range append([]int{2}, testChildTypes...) {
		m.Bump(t)
	}
	return httpx.OK(w, map[string]any{"removed": removed, "problems": problems})
}

func (m *Module) removeTest(ctx context.Context, x testRecord, removed *int) error {
	if x.EntityTypeID == 2 && x.ContactID != nil && *x.ContactID > 0 {
		// Robots' items for the test student share its contact, which the test lab made for it alone.
		cmds := map[string]bitrix.Cmd{}
		for _, t := range testChildTypes {
			cmds[fmt.Sprintf("c%d", t)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
				"entityTypeId": t, "filter": map[string]any{"contactId": *x.ContactID}, "select": []string{"id", "parentId2"}}}
		}
		res, err := m.d.Bitrix.Batch(ctx, cmds)
		if err != nil {
			return err
		}
		for _, t := range testChildTypes {
			for _, ch := range decodeItems(res.Results[fmt.Sprintf("c%d", t)], "items") {
				if num(ch["id"]) == 0 || !ofDeal(ch, x.ItemID) {
					continue
				}
				if err := m.copy.Call(ctx, "crm.item.delete", map[string]any{"entityTypeId": t, "id": num(ch["id"])}, nil); err != nil {
					return err
				}
				*removed++
			}
		}
	}
	if err := m.copy.Call(ctx, "crm.item.delete", map[string]any{"entityTypeId": x.EntityTypeID, "id": x.ItemID}, nil); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "not found") {
		return err
	}
	if x.ContactID != nil {
		_ = m.d.Bitrix.Call(ctx, "crm.contact.delete", map[string]any{"id": *x.ContactID}, nil)
	}
	*removed++
	return nil
}

// safeOption: the first option that doesn't rule the test student out (neverRegistered). Option ids are unique in the portal.
func safeOption(d *FieldDef) string {
	for _, o := range d.Items {
		if !slices.ContainsFunc(contractFields, func(f contractField) bool { return slices.Contains(f.Never, o.ID) }) {
			return o.ID
		}
	}
	return d.Items[0].ID
}

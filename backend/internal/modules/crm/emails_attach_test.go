package crm_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// itemForEmail picks a demo item in the pipeline with a contact, gives the contact the address and sets the fields
// (as staff do on the portal, file uploads included).
func (e env) itemForEmail(t *testing.T, et, category int, addr string, fields map[string]any, destination ...string) int64 {
	t.Helper()
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.list", map[string]any{"entityTypeId": et, "filter": map[string]any{"categoryId": category}}, &list); err != nil {
		t.Fatal(err)
	}
	var id, contact int64
	for _, it := range list.Items {
		// A repeated save on the destination stage intentionally does not send an email.
		if len(destination) > 0 && it["stageId"] == destination[0] {
			continue
		}
		if c, _ := it["contactId"].(float64); c > 0 {
			id, contact = int64(it["id"].(float64)), int64(c)
			break
		}
	}
	if id == 0 {
		t.Fatalf("no %d item with a contact in category %d", et, category)
	}
	e.Exec(t, `delete from app.crm_files where entity_type_id = $1 and item_id = $2`, et, id) // the test database is shared
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.contact.update", map[string]any{"id": contact, "fields": map[string]any{"EMAIL": []any{map[string]any{"VALUE": addr, "VALUE_TYPE": "WORK"}}}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Deps.Bitrix.Call(t.Context(), "crm.item.update", map[string]any{"entityTypeId": et, "id": id, "fields": fields}, nil); err != nil {
		t.Fatal(err)
	}
	return id
}

// The robots' e-mails with a file attached (tuition invoice, flight ticket, admission letter) go out from our app
// with the record's file.
func TestAttachmentEmailsSentHere(t *testing.T) {
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMEmails = "all" })}
	box := &mailBox{}
	e.Deps.Mail = box
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	pdf := []byte("%PDF-1.4 invoice")
	file := func(name string) []any { return []any{name, base64.StdEncoding.EncodeToString(pdf)} }
	move := func(et int, id int64, stage string) {
		t.Helper()
		e.Exec(t, `delete from app.jobs where kind = 'crm.email'`)
		decode[map[string]any](t, e.do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/%d/%d/stage", et, id), admin, map[string]any{"stageId": stage}), 200)
		e.runJobs(t)
	}

	// Robot 371, Flywire: the invoice e-mail with the invoice, and none of the other payment types' e-mails.
	inv := e.itemForEmail(t, 1042, 19, "invoice.mail@example.com", map[string]any{
		"UF_CRM_9_1788073911": "1725", "UF_CRM_9_1787827666520": file("Нэхэмжлэл.pdf"), "UF_CRM_9_1788074866": "ok"}, "DT1042_19:UC_SA20MK")
	move(1042, inv, "DT1042_19:UC_SA20MK")
	got := box.to("invoice.mail@example.com")
	if len(got) != 1 || got[0].Subject != "💳 СУРГАЛТЫН ТӨЛБӨРИЙН НЭХЭМЖЛЭЛ ИРЛЭЭ" || strings.Contains(got[0].HTML, "{=") {
		t.Fatalf("371 e-mails: %+v", got)
	}
	if a := got[0].Attachments; len(a) != 1 || a[0].Filename != "Нэхэмжлэл.pdf" || string(a[0].Content) != string(pdf) {
		t.Fatalf("371 attachment: %+v", a)
	}

	// Robot 675: the admission letter, with the school's name worked out as the robot does.
	adm := e.itemForEmail(t, 1046, 25, "letter.mail@example.com", map[string]any{
		"UF_CRM_11_1792220886542": file("Тэнцсэн бичиг.pdf"), "UF_CRM_11_1785406270": "217", "UF_CRM_11_1795444574": "Демо их сургууль"}, "DT1046_25:UC_1NFBPZ")
	move(1046, adm, "DT1046_25:UC_1NFBPZ")
	got = box.to("letter.mail@example.com")
	var letter bool
	for _, m := range got {
		if m.Subject == "🎓 СУРГУУЛИЙН ХАРИУ ГАРЛАА" {
			letter = len(m.Attachments) == 1 && m.Attachments[0].Filename == "Тэнцсэн бичиг.pdf" && strings.Contains(m.HTML, "Демо их сургууль")
		}
	}
	if !letter {
		t.Fatalf("675 e-mail: %+v", got)
	}
}

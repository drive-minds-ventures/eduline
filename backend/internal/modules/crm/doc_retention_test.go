package crm_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// Old documents (doc_retention.go): off, nothing is deleted; on, only for students whose every record ended long ago,
// a week after they were listed, and never the ones an admin keeps.
func TestDocRetention(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	ctx, files := t.Context(), storage.NewMemory()
	env.Deps.Storage = files
	env.Exec(t, `delete from app.document_retention`)
	env.Exec(t, `delete from app.org_settings where key like 'privacy.%'`)
	t.Cleanup(func() { env.Exec(t, `delete from app.org_settings where key like 'privacy.%'`) })
	base := 400_000_000 + int64(uuid.New().ID()%90_000_000)
	old, recent := time.Now().AddDate(-4, 0, 0).Format(time.RFC3339), time.Now().AddDate(-1, 0, 0).Format(time.RFC3339)
	type who struct {
		contact           int64
		student, key, own string
	}
	n := int64(0)
	record := func(et int, contact int64, cat int, stage, moved string) int64 {
		n++
		env.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at) values ($1, $2, jsonb_build_object('contactId', $3::bigint,
			'categoryId', $4::int, 'stageId', $5::text, 'movedTime', $6::text), now())`, et, base+n, contact, cat, stage, moved)
		return base + n
	}
	// make: a student with a passport sent in the app and visa papers on their D4 card, all four years old.
	make := func(stage, moved string) who {
		n++
		x := who{contact: base + n}
		x.student, _ = env.SeedStudent(t, "Old", fmt.Sprint("Papers", n))
		env.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, x.student, x.contact)
		x.key = "students/" + x.student + "/p.png"
		_ = files.Put(ctx, x.key, strings.NewReader("p"), 1, "")
		env.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, status, uploaded_at, created_at)
			values ($1, 'app:passport', 'Гадаад паспорт', $2, 'my passport.png', 'uploaded', $3::text::timestamptz, $3::text::timestamptz)`, x.student, x.key, old)
		item := record(1042, x.contact, 21, stage, moved)
		for _, f := range []string{"UF_CRM_9_1787547073", "UF_CRM_9_1787827741481", "UF_CRM_9_1787832157192"} { // visa papers; a receipt and the pledge contract stay
			key := "crm-files/" + x.student + "/" + f
			_ = files.Put(ctx, key, strings.NewReader("v"), 1, "")
			env.Exec(t, `insert into app.crm_files (id, entity_type_id, item_id, field, filename, content_type, size, object_key, uploaded_at)
				values (gen_random_uuid(), 1042, $1, $2, 'v.pdf', '', 1, $3, $4::text::timestamptz)`, item, f, key, old)
		}
		x.own = "crm-files/" + x.student + "/"
		return x
	}
	gone, kept, fresh, open, again, phone := make("DT1042_21:SUCCESS", old), make("DT1042_21:FAIL", old), make("DT1042_21:SUCCESS", recent),
		make("DT1042_21:SUCCESS", old), make("DT1042_21:SUCCESS", old), make("DT1042_21:SUCCESS", old)
	record(2, open.contact, 7, "C7:NEW", old)             // another deal still under way
	record(2, gone.contact, 1, "C1:NEW", recent)          // a Customer Center lead isn't a service
	record(1046, again.contact, 25, "no such stage", old) // a stage we don't know isn't an end
	env.Exec(t, `insert into app.kt_deals (student_id, status, source) values ($1, 'sim_handed', 'app')`, phone.student)

	admin, _ := env.SeedStaff(t, auth.RoleAdmin)
	env.SetDashboard(t, admin, "admin")
	manager, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.SetDashboard(t, manager, "manager", "mgmt")
	const path = "/admin/v1/crm/document-retention"
	type list struct {
		On    bool
		Items []struct {
			ContactID           int64
			Files               int
			ListedAt, DeletesOn *string
			Keep                bool
		}
		Deleted []struct {
			ContactID     int64
			Label, Source string
		}
	}
	read := func() (l list, mine map[int64]int) {
		t.Helper()
		rec := env.Do(t, "GET", path, env.Token(t, admin), nil)
		if rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		mine = map[int64]int{}
		for _, x := range l.Items {
			if x.ContactID > base && x.ContactID <= base+n {
				mine[x.ContactID] = x.Files
			}
		}
		return l, mine
	}
	run := func() {
		t.Helper()
		if _, err := env.App.CRM.RunDocRetention(ctx); err != nil {
			t.Fatal(err)
		}
	}
	has := func(key string) bool { _, err := files.Size(ctx, key); return err == nil }
	set := func(key string, v any) {
		t.Helper()
		if rec := env.Do(t, "PUT", "/admin/v1/settings/"+key, env.Token(t, admin), map[string]any{"value": v}); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
	}

	if c := env.Do(t, "GET", path, env.Token(t, manager), nil).Code; c != 403 {
		t.Errorf("a manager reads the list: %d", c)
	}
	if c := env.Do(t, "PUT", "/admin/v1/settings/privacy.delete_documents", env.Token(t, manager), map[string]any{"value": true}).Code; c != 403 {
		t.Errorf("a manager turns it on: %d", c)
	}
	// Off: the list shows who it would be, and running deletes nothing however old the list is.
	env.Exec(t, `insert into app.document_retention (contact_id, ended_on, listed_at) values ($1, '2020-01-01', '2020-01-01')`, gone.contact)
	run()
	l, mine := read()
	if l.On || len(mine) != 2 || mine[gone.contact] != 2 || mine[kept.contact] != 2 || !has(gone.key) {
		t.Fatalf("off: %v on=%v", mine, l.On)
	}
	if rec := env.Do(t, "PUT", fmt.Sprint(path, "/", kept.contact), env.Token(t, admin), map[string]any{"keep": true, "reason": "маргаантай"}); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	if c := env.Do(t, "PUT", fmt.Sprint(path, "/", fresh.contact), env.Token(t, admin), map[string]any{"keep": true}).Code; c != 409 {
		t.Errorf("keep someone who isn't listed: %d", c)
	}

	// On: listed first; a week later (and a week after the switch) deleted.
	set("privacy.delete_documents", true)
	run()
	if !has(gone.key) {
		t.Fatal("deleted on the first day")
	}
	env.Exec(t, `update app.document_retention set listed_at = now() - interval '8 days'`)
	run()
	if !has(gone.key) {
		t.Fatal("deleted within a week of being turned on")
	}
	env.Exec(t, `update app.org_settings set updated_at = now() - interval '8 days' where key = 'privacy.delete_documents'`)
	run()
	run()
	if has(gone.key) || has(gone.own+"UF_CRM_9_1787547073") {
		t.Error("the old papers are still there")
	}
	if !has(gone.own+"UF_CRM_9_1787827741481") || !has(gone.own+"UF_CRM_9_1787832157192") {
		t.Error("a receipt or a contract was deleted")
	}
	for name, x := range map[string]who{"kept": kept, "recent": fresh, "open deal": open, "unknown stage": again, "KT number": phone} {
		if !has(x.key) || !has(x.own+"UF_CRM_9_1787547073") {
			t.Errorf("%s: files deleted", name)
		}
	}
	l, mine = read()
	labels := map[string]string{}
	for _, d := range l.Deleted {
		if d.ContactID == gone.contact {
			labels[d.Source] = d.Label
		}
	}
	if len(mine) != 1 || labels["app"] != "Гадаад паспорт" || labels["card"] == "" || strings.Contains(labels["card"], "UF_CRM") {
		t.Errorf("after: %v, deleted %v", mine, labels)
	}
	var left int
	_ = env.Pool.QueryRow(ctx, `select count(*) from app.crm_records where entity_type_id in (2, 1042) and fields->>'contactId' = $1`, fmt.Sprint(gone.contact)).Scan(&left)
	if left != 2 {
		t.Errorf("the student's records: %d", left)
	}
}

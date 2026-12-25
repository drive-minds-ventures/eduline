package accounts_test

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/accounts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// TestPurge: a deleted account keeps everything for 30 days, then loses its personal data and files.
func TestPurge(t *testing.T) {
	e := testutil.Open(t)
	files := storage.NewMemory()
	d := *e.Deps
	d.Storage = files
	m := accounts.New(&d, nil, nil)

	id, _ := e.SeedStudent(t, "test", "Purge")
	contact := 600_000_000 + rand.Int64N(99_000_000) // the test database is shared and never cleaned
	e.Exec(t, `update app.students set bitrix_contact_id = $2, birth_date = '2008-01-02' where account_id = $1`, id, contact)
	e.Exec(t, `update app.accounts set phone = '+97699001122' where id = $1`, id)
	e.Exec(t, `insert into app.credentials (account_id, password_hash) values ($1, 'x')`, id)
	proof := "proof/" + id
	if err := files.Put(t.Context(), proof, strings.NewReader("proof"), 5, "application/pdf"); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `insert into app.transfer_proofs(id,student_id,purpose,amount,file_key) values(gen_random_uuid(),$1,'dorm',100,$2)`, id, proof)
	key := "students/" + id + "/passport.pdf"
	if err := files.Put(t.Context(), key, strings.NewReader("scan"), 4, "application/pdf"); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `insert into app.student_documents (student_id, requirement, label, object_key, filename, content_type, status)
		values ($1, 'passport', 'Passport', $2, 'passport.pdf', 'application/pdf', 'uploaded')`, id, key)
	e.Exec(t, `insert into app.student_forms (student_id, answers) values ($1, '{"passportNo": "E1234567"}')`, id)
	e.Exec(t, `insert into app.advisor_forms (student_id, form_key, status, answers) values ($1, 'study_plan', 'submitted', '{"plan": "x"}')`, id)
	e.Exec(t, `insert into app.app_installs (account_id, platform, version) values ($1, 'ios', '1.3.0')`, id)

	left := func() (docs, forms int, name string, email *string) {
		t.Helper()
		if err := e.Pool.QueryRow(t.Context(), `select
			(select count(*) from app.student_documents where student_id = $1),
			(select count(*) from app.student_forms where student_id = $1)
				+ (select count(*) from app.advisor_forms where student_id = $1)
				+ (select count(*) from app.app_installs where account_id = $1),
			(select first_name from app.students where account_id = $1),
			(select email from app.accounts where id = $1)`, id).Scan(&docs, &forms, &name, &email); err != nil {
			t.Fatal(err)
		}
		return
	}

	// Inside the grace period nothing goes.
	e.Exec(t, `update app.accounts set deleted_at = now() - interval '29 days' where id = $1`, id)
	if err := m.Purge(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if docs, forms, name, _ := left(); docs != 1 || forms != 3 || name != "test" {
		t.Fatalf("purged early: docs %d forms %d name %q", docs, forms, name)
	}

	e.Exec(t, `update app.accounts set deleted_at = now() - interval '31 days' where id = $1`, id)
	for range 2 { // a job may run twice
		if err := m.Purge(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if docs, forms, name, email := left(); docs != 0 || forms != 0 || name != "" || email != nil {
		t.Fatalf("still there: docs %d forms %d name %q email %v", docs, forms, name, email)
	}
	if _, err := files.Size(t.Context(), key); err == nil {
		t.Fatal("the uploaded file is still in storage")
	}

	if _, err := files.Size(t.Context(), proof); err == nil {
		t.Fatal("proof file retained")
	}
	var retained bool
	if err := e.Pool.QueryRow(t.Context(), `select exists(select 1 from app.transfer_proofs where student_id=$1)`, id).Scan(&retained); err != nil || retained {
		t.Fatal(retained, err)
	}
	// The person signs up again: the new account can take the same Bitrix24 contact.
	again, _ := e.SeedStudent(t, "test", "Again")
	e.Exec(t, `update app.students set bitrix_contact_id = $2 where account_id = $1`, again, contact)
}

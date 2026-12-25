package guardians_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// A parent reads their own child's invoices and nobody else's; there is no way to the chat.
func TestParentSeesOwnChildsPayments(t *testing.T) {
	e := testutil.Open(t, func(c *config.Config) { c.QPay.Mode = "sandbox" })
	child, _ := e.SeedStudent(t, "Child", "One")
	other, _ := e.SeedStudent(t, "Child", "Two")
	parent, _ := e.SeedGuardian(t)
	e.Exec(t, `insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status) values
		($1, $3, 'mother', 'M', '99110011', 'active'), ($2, $3, 'mother', 'M', '99110011', 'revoked')`, child, other, parent)
	for i, s := range []string{child, other} {
		id := uuid.NewString()
		e.Exec(t, `insert into app.qpay_invoices (id, mode, student_id, issued_by, reference, amount, description, provider_id, callback_key, qr, links)
			values ($1::text::uuid, 'sandbox', $2, $2, $1::text, $3, $4, $1::text, $1::text::uuid, 'secret-qr', '[]')`, id, s, 1000+i, []string{"Mine", "Theirs"}[i])
	}
	tok := e.Token(t, parent)
	res := e.Do(t, "GET", "/v1/guardian/children/"+child+"/payments", tok, nil)
	if b := res.Body.String(); res.Code != 200 || !strings.Contains(b, `"Mine"`) || strings.Contains(b, "Theirs") || strings.Contains(b, "secret-qr") {
		t.Fatalf("%d %s", res.Code, b)
	}
	for _, path := range []string{"payments", "applications", "key-dates", "status"} {
		if res := e.Do(t, "GET", "/v1/guardian/children/"+other+"/"+path, tok, nil); res.Code != 404 {
			t.Fatalf("%s of a child that isn't theirs: %d", path, res.Code)
		}
	}
	if res := e.Do(t, "GET", "/v1/chat", tok, nil); res.Code == 200 {
		t.Fatal("a parent reads the chat")
	}
}

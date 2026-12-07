package content_test

import (
	"net/http"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/content"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// publish creates and publishes a post as the editor and returns its id.
func publish(t *testing.T, env *testutil.Env, editor string, body map[string]any) string {
	t.Helper()
	rec := env.Do(t, "POST", "/admin/v1/posts", editor, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	id := decode[content.AdminPost](t, rec.Body.Bytes()).ID
	if rec := env.Do(t, "POST", "/admin/v1/posts/"+id+"/publish", editor, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}
	return id
}

func TestGuardianSeesWhatTheirChildSees(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)

	childID, _ := env.SeedStudent(t, "Tuya", "Bat") // academy
	guardianID, _ := env.SeedGuardian(t)
	env.LinkGuardian(t, guardianID, childID)
	guardian := env.Token(t, guardianID)

	invitedID, _ := env.SeedGuardian(t) // link not accepted yet
	env.Exec(t, `insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status)
		values ($1, $2, 'father', 'Invited', $3, 'invited')`, childID, invitedID, "+976"+invitedID[:8])
	invited := env.Token(t, invitedID)

	strangerID, _ := env.SeedGuardian(t)
	stranger := env.Token(t, strangerID)

	everyone := publish(t, env, editor, map[string]any{"kind": "news", "title": "for everyone"})
	academy := publish(t, env, editor, map[string]any{"kind": "news", "title": "academy only", "groupIds": []string{"academy"}})
	higher := publish(t, env, editor, map[string]any{"kind": "news", "title": "higher only", "groupIds": []string{"higher"}})
	kt := publish(t, env, editor, map[string]any{"kind": "kt", "title": "contract only", "requiresContract": true})

	check := func(who, tok, id string, want bool) {
		t.Helper()
		if got := feedHas(t, env, tok, id); got != want {
			t.Errorf("%s sees %s in the feed: %v, want %v", who, id, got, want)
		}
		code := env.Do(t, "GET", "/v1/posts/"+id, tok, nil).Code
		if (code == http.StatusOK) != want {
			t.Errorf("%s opens %s: %d, want visible=%v", who, id, code, want)
		}
	}

	for _, c := range []struct {
		who, tok string
	}{{"guardian", guardian}, {"invited guardian", invited}, {"unlinked guardian", stranger}} {
		check(c.who, c.tok, everyone, true)
		check(c.who, c.tok, higher, false)
		check(c.who, c.tok, kt, false)
	}
	check("guardian", guardian, academy, true)
	check("invited guardian", invited, academy, false)
	check("unlinked guardian", stranger, academy, false)

	// Once the child signs the contract, the guardian sees KT content too.
	env.Exec(t, `update app.students set contract_signed_at = now() where account_id = $1`, childID)
	check("guardian", guardian, kt, true)
	check("invited guardian", invited, kt, false)

	// A revoked link sees what any signed-in account sees.
	env.Exec(t, `update app.guardian_links set status = 'revoked' where guardian_id = $1`, guardianID)
	check("revoked guardian", guardian, academy, false)
	check("revoked guardian", guardian, everyone, true)
}

package content_test

import (
	"context"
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

// Someone who registers today isn't shown the announcements sent before that; guides (blog, KT) show whatever their
// date, and so does everything published after they joined. A parent's own registration counts, not their child's.
func TestNewReaderSeesNoOldNews(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)

	oldID, _ := env.SeedStudent(t, "Bat", "Early")
	env.Exec(t, `update app.accounts set created_at = now() - interval '30 days' where id = $1`, oldID)
	newID, _ := env.SeedStudent(t, "Bat", "Today")
	parentID, _ := env.SeedGuardian(t) // joined today, of a child who joined long ago
	env.LinkGuardian(t, parentID, oldID)
	early, today, parent := env.Token(t, oldID), env.Token(t, newID), env.Token(t, parentID)

	old := map[string]string{}
	for _, kind := range []string{"news", "blog", "kt"} {
		id := publish(t, env, editor, map[string]any{"kind": kind, "title": "old " + kind})
		t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, id) })
		env.Exec(t, `update app.posts set published_at = now() - interval '7 days' where id = $1`, id)
		old[kind] = id
	}
	fresh := publish(t, env, editor, map[string]any{"kind": "news", "title": "fresh news"})
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, fresh) })

	for _, c := range []struct {
		who, tok string
		oldNews  bool
	}{{"early student", early, true}, {"new student", today, false}, {"new parent", parent, false}} {
		if got := feedHas(t, env, c.tok, old["news"]); got != c.oldNews {
			t.Errorf("%s: old news in the feed = %v, want %v", c.who, got, c.oldNews)
		}
		for _, id := range []string{old["blog"], old["kt"], fresh} {
			if !feedHas(t, env, c.tok, id) {
				t.Errorf("%s doesn't see %s", c.who, id)
			}
		}
	}

	// The dashboard's "N of M opened" counts the same readers.
	inAudience := func(accountID string) bool {
		t.Helper()
		var in bool
		if err := env.Pool.QueryRow(context.Background(), `select $2::uuid in (select x.account_id from app.posts p,
			lateral (`+content.AudienceOf+`) x(account_id) where p.id::text = $1)`, old["news"], accountID).Scan(&in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	if !inAudience(oldID) || inAudience(newID) || inAudience(parentID) {
		t.Errorf("audience of old news: early %v, new %v, parent %v; want only the early one", inAudience(oldID), inAudience(newID), inAudience(parentID))
	}

	// A link to an older announcement still opens, and what the reader opened stays in their list.
	if code := env.Do(t, "GET", "/v1/posts/"+old["news"], today, nil).Code; code != http.StatusOK {
		t.Fatalf("open old news from a link: %d", code)
	}
	if !feedHas(t, env, today, old["news"]) || !inAudience(newID) {
		t.Error("news the reader opened should stay in their feed and count")
	}
}

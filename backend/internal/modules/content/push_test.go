package content_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/content"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// runJobs works the queue until it is empty of due jobs (other packages' jobs included; they are harmless here).
func runJobs(t *testing.T, env *testutil.Env) {
	t.Helper()
	for range 200 {
		worked, err := env.Deps.Jobs.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("job: %v", err)
		}
		if !worked {
			return
		}
	}
}

func inbox(t *testing.T, env *testutil.Env, accountID, postID string) int {
	t.Helper()
	var n int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from app.notifications
		where account_id = $1 and data->>'postId' = $2 and data->>'route' = '/news/' || $2`, accountID, postID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPublishPushesOnceToReaders(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "Push") // academy
	guardianID, _ := env.SeedGuardian(t)
	env.LinkGuardian(t, guardianID, studentID)
	otherID, _ := env.SeedStudent(t, "Other", "Group")
	env.Exec(t, `update app.students set group_id = 'higher' where account_id = $1`, otherID)

	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{
		"kind": "news", "title": "test push", "summary": "Хуваарь гарлаа", "groupIds": []string{"academy"}, "notify": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })
	if !p.Notify || p.Audience < 2 {
		t.Fatalf("created: %+v", p)
	}

	if rec = env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}
	runJobs(t, env)
	if inbox(t, env, studentID, p.ID) != 1 || inbox(t, env, guardianID, p.ID) != 1 {
		t.Fatal("the student and their guardian should each get one push")
	}
	if inbox(t, env, otherID, p.ID) != 0 {
		t.Fatal("a student of another group got the push")
	}

	// Unpublish and publish again: no second push.
	env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"status": "draft"})
	env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil)
	runJobs(t, env)
	if inbox(t, env, studentID, p.ID) != 1 {
		t.Fatal("publishing again pushed again")
	}
}

func TestScheduledPost(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "Later")
	student := env.Token(t, studentID)

	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "test later"})
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })

	if rec = env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, map[string]any{
		"publishAt": time.Now().Add(100 * 24 * time.Hour)}); rec.Code != http.StatusBadRequest {
		t.Fatalf("100 days ahead: %d", rec.Code)
	}
	at := time.Now().Add(2 * time.Hour).Truncate(time.Second)
	rec = env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, map[string]any{"publishAt": at, "notify": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("schedule: %d %s", rec.Code, rec.Body)
	}
	s := decode[content.AdminPost](t, rec.Body.Bytes())
	if !s.Scheduled || !s.Notify || s.PublishedAt == nil || !s.PublishedAt.Equal(at) {
		t.Fatalf("scheduled: %+v", s)
	}
	if feedHas(t, env, student, p.ID) {
		t.Fatal("a scheduled post is in the feed before its time")
	}
	runJobs(t, env)
	if inbox(t, env, studentID, p.ID) != 0 {
		t.Fatal("pushed before its time")
	}

	// The time comes (moved into the past here): it shows, and the booked job sends the push.
	env.Exec(t, `update app.accounts set created_at = now() - interval '1 day' where id = $1`, studentID) // registered before it
	env.Exec(t, `update app.posts set published_at = now() - interval '1 minute' where id = $1`, p.ID)
	env.Exec(t, `update app.jobs set run_at = now() where kind = $1 and payload->>'postId' = $2`, content.KindNotify, p.ID)
	runJobs(t, env)
	if !feedHas(t, env, student, p.ID) || inbox(t, env, studentID, p.ID) != 1 {
		t.Fatal("the post should show and push once its time has come")
	}
}

func TestReadsCounted(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "Reader")
	student := env.Token(t, studentID)

	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "blog", "title": "test reads"})
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })
	env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil)

	for range 2 { // opening it twice is one read
		if rec = env.Do(t, "GET", "/v1/posts/"+p.ID, student, nil); rec.Code != http.StatusOK {
			t.Fatalf("open: %d", rec.Code)
		}
	}
	env.Do(t, "GET", "/v1/posts/"+p.ID, editor, nil) // staff don't count
	list := decode[struct{ Items []content.AdminPost }](t, env.Do(t, "GET", "/admin/v1/posts?kind=blog", editor, nil).Body.Bytes())
	for _, it := range list.Items {
		if it.ID == p.ID {
			if it.Reads != 1 {
				t.Fatalf("reads = %d, want 1", it.Reads)
			}
			return
		}
	}
	t.Fatal("post not in the list")
}

// showTo: a post for students only isn't in their guardians' feed and doesn't push to them, and the other way round.
func TestShowTo(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "ShowTo")
	guardianID, _ := env.SeedGuardian(t)
	env.LinkGuardian(t, guardianID, studentID)
	student, guardian := env.Token(t, studentID), env.Token(t, guardianID)

	if rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "t", "showTo": "parents"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown showTo: %d", rec.Code)
	}
	for _, c := range []struct {
		showTo                    string
		studentSees, guardianSees bool
	}{{"all", true, true}, {"students", true, false}, {"guardians", false, true}} {
		rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "test " + c.showTo, "showTo": c.showTo, "notify": true})
		p := decode[content.AdminPost](t, rec.Body.Bytes())
		t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })
		if p.ShowTo != c.showTo {
			t.Fatalf("created showTo = %q, want %q", p.ShowTo, c.showTo)
		}
		env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, nil)
		runJobs(t, env)
		if feedHas(t, env, student, p.ID) != c.studentSees || feedHas(t, env, guardian, p.ID) != c.guardianSees {
			t.Errorf("%s: feed student=%v guardian=%v", c.showTo, feedHas(t, env, student, p.ID), feedHas(t, env, guardian, p.ID))
		}
		if (inbox(t, env, studentID, p.ID) == 1) != c.studentSees || (inbox(t, env, guardianID, p.ID) == 1) != c.guardianSees {
			t.Errorf("%s: push went to the wrong readers", c.showTo)
		}
		if code := env.Do(t, "GET", "/v1/posts/"+p.ID, guardian, nil).Code; (code == http.StatusOK) != c.guardianSees {
			t.Errorf("%s: guardian opening it: %d", c.showTo, code)
		}
	}

	// Changed later: a students-only post can be opened up to everyone.
	rec := env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "test patch", "showTo": "students"})
	p := decode[content.AdminPost](t, rec.Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })
	if after := decode[content.AdminPost](t, env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"showTo": "all"}).Body.Bytes()); after.ShowTo != "all" {
		t.Fatalf("patched showTo = %q", after.ShowTo)
	}
}

// Publishing with an empty body sent chunked (ContentLength -1, as some proxies do) publishes now, not a 400.
func TestPublishEmptyChunkedBody(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	p := decode[content.AdminPost](t, env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "test chunked"}).Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })

	req := httptest.NewRequest("POST", "/admin/v1/posts/"+p.ID+"/publish", io.NopCloser(strings.NewReader("")))
	req.ContentLength = -1
	req.Header.Set("Authorization", "Bearer "+editor)
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || decode[content.AdminPost](t, rec.Body.Bytes()).Status != "published" {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}
}

// A post planned without a push, then edited to push: the push is booked for when it goes live.
func TestScheduledPostNotifyTurnedOnLater(t *testing.T) {
	env := testutil.Open(t)
	editorID, _ := env.SeedStaff(t, auth.RoleEditor)
	editor := env.Token(t, editorID)
	studentID, _ := env.SeedStudent(t, "Bat", "NotifyLater")
	p := decode[content.AdminPost](t, env.Do(t, "POST", "/admin/v1/posts", editor, map[string]any{"kind": "news", "title": "test notify later"}).Body.Bytes())
	t.Cleanup(func() { env.Exec(t, `delete from app.posts where id = $1`, p.ID) })

	at := time.Now().Add(2 * time.Hour)
	if rec := env.Do(t, "POST", "/admin/v1/posts/"+p.ID+"/publish", editor, map[string]any{"publishAt": at}); rec.Code != http.StatusOK {
		t.Fatalf("schedule: %d %s", rec.Code, rec.Body)
	}
	if rec := env.Do(t, "PATCH", "/admin/v1/posts/"+p.ID, editor, map[string]any{"notify": true}); rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}
	var booked int
	if err := env.Pool.QueryRow(context.Background(), `select count(*) from app.jobs where kind = $1 and payload->>'postId' = $2`,
		content.KindNotify, p.ID).Scan(&booked); err != nil || booked != 1 {
		t.Fatalf("booked pushes = %d (%v), want 1", booked, err)
	}

	// Its time comes: the student gets it once.
	env.Exec(t, `update app.accounts set created_at = now() - interval '1 day' where id = $1`, studentID) // registered before it
	env.Exec(t, `update app.posts set published_at = now() - interval '1 minute' where id = $1`, p.ID)
	env.Exec(t, `update app.jobs set run_at = now() where kind = $1 and payload->>'postId' = $2`, content.KindNotify, p.ID)
	runJobs(t, env)
	if inbox(t, env, studentID, p.ID) != 1 {
		t.Fatal("the push turned on later didn't go out")
	}
}

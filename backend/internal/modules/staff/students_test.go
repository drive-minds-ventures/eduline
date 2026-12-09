package staff_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type studentPage struct {
	Items []struct {
		ID           string `json:"id"`
		FirstName    string `json:"firstName"`
		BitrixStatus string `json:"bitrixStatus"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func TestAppStudentsList(t *testing.T) {
	env := testutil.Open(t)
	viewer, _ := env.SeedStaff(t, auth.RoleViewer)
	tok := env.Token(t, viewer)
	tag := uuid.NewString()[:8] // this test's students only: the database is shared
	a, _ := env.SeedStudent(t, "Alpha"+tag, "Bat")
	b, _ := env.SeedStudent(t, "Beta"+tag, "Bold")
	env.Exec(t, `update app.students set bitrix_status = 'error', bitrix_error = 'no phone', bitrix_contact_id = $2 where account_id = $1`, b, int64(900000000)+int64(uuid.New().ID()%1000000))

	get := func(path string) studentPage {
		t.Helper()
		rec := env.Do(t, "GET", path, tok, nil)
		if rec.Code != 200 {
			t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
		}
		var p studentPage
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	p := get("/admin/v1/students?q=" + tag)
	if len(p.Items) != 2 || p.Items[0].ID != b || p.Items[1].ID != a {
		t.Fatalf("search by name: want [b a] newest first, got %+v", p.Items)
	}
	if p := get("/admin/v1/students?q=" + tag + "&bitrixStatus=error"); len(p.Items) != 1 || p.Items[0].ID != b {
		t.Fatalf("status filter: got %+v", p.Items)
	}
	// Pages of one: the cursor walks to the second student and stops.
	p1 := get("/admin/v1/students?q=" + tag + "&limit=1")
	if len(p1.Items) != 1 || p1.NextCursor == nil {
		t.Fatalf("page 1: %+v", p1)
	}
	p2 := get("/admin/v1/students?q=" + tag + "&limit=1&cursor=" + *p1.NextCursor)
	if len(p2.Items) != 1 || p2.Items[0].ID != a || p2.NextCursor != nil {
		t.Fatalf("page 2: %+v", p2)
	}
	if rec := env.Do(t, "GET", "/admin/v1/students?bitrixStatus=nope", tok, nil); rec.Code != 400 {
		t.Fatalf("bad status: %d", rec.Code)
	}
	if rec := env.Do(t, "GET", "/admin/v1/students/"+a, tok, nil); rec.Code != 200 {
		t.Fatalf("one student: %d", rec.Code)
	}
}

func TestAppStudentRelink(t *testing.T) {
	env := testutil.Open(t)
	consultant, _ := env.SeedStaff(t, auth.RoleConsultant)
	id, _ := env.SeedStudent(t, "Relink", "Me")
	env.Exec(t, `update app.students set bitrix_status = 'error', bitrix_error = 'timeout' where account_id = $1`, id)

	rec := env.Do(t, "POST", "/admin/v1/students/"+id+"/relink", env.Token(t, consultant), nil)
	if rec.Code != 200 {
		t.Fatalf("relink: %d %s", rec.Code, rec.Body.String())
	}
	var s struct {
		BitrixStatus string  `json:"bitrixStatus"`
		BitrixError  *string `json:"bitrixError"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &s)
	if s.BitrixStatus != "pending" || s.BitrixError != nil {
		t.Fatalf("after relink: %+v", s)
	}
	var jobs, logs int
	_ = env.Pool.QueryRow(t.Context(), `select count(*) from app.jobs where kind = 'bitrix.link' and payload->>'accountId' = $1`, id).Scan(&jobs)
	_ = env.Pool.QueryRow(t.Context(), `select count(*) from app.audit_log where action = 'student.relink' and target = $1`, "student:"+id).Scan(&logs)
	if jobs != 1 || logs != 1 {
		t.Fatalf("want 1 queued link job and 1 log row, got %d and %d", jobs, logs)
	}
}

package training_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
)

// The dashboard's classes own the level, so grading and chapter progress are what tell the student about it.
func TestStudentHearsOfExamAndLevel(t *testing.T) {
	e := openTestEnv(t)
	ctx := context.Background()
	adminID, adminEmail := e.seedStaff(t, "admin")
	tok := e.token(t, adminID, adminEmail)
	code1, code2 := "N1-"+uuid.NewString()[:4], "N2-"+uuid.NewString()[:4]
	level1, steps := e.seedCourseWithSteps(t, code1, "Level 1", []string{"1-р бүлэг", "Явцын шалгалт", "2-р бүлэг", "Төгсөлтийн шалгалт"})
	level2, _ := e.seedCourseWithSteps(t, code2, "Level 2", []string{"3-р бүлэг"})
	if _, err := e.pool.Exec(ctx, `update app.courses set next_course_id = $2 where id = $1`, level1, level2); err != nil {
		t.Fatal(err)
	}
	teacher, _ := e.seedTeacher(t, "Teacher N")
	class := e.seedClass(t, level1, teacher, "N cohort", "in_progress", 10)
	student := func(name string) string {
		id, _ := e.seedStudent(t, name, "N")
		if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'active')`, class, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := student("Anu"), student("Bat")
	// Bat studies in a class beside another programme: no switch to the academy view.
	if _, err := e.pool.Exec(ctx, `update app.student_programs set group_id = 'language' where student_id = $1`, b); err != nil {
		t.Fatal(err)
	}

	type note struct{ title, body, route, group string }
	inbox := func(id string) (out []note) {
		t.Helper()
		rows, err := e.pool.Query(ctx, `select title, body, coalesce(data->>'route', ''), coalesce(data->>'group', '')
			from app.notifications where account_id = $1 order by id`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var n note
			if err := rows.Scan(&n.title, &n.body, &n.route, &n.group); err != nil {
				t.Fatal(err)
			}
			out = append(out, n)
		}
		return out
	}
	patch := func(path string, body map[string]any) {
		t.Helper()
		if rec := e.do(t, http.MethodPatch, "/admin/v1/training/classes/"+class+path, tok, body); rec.Code != http.StatusOK {
			t.Fatalf("PATCH %s %v: %d %s", path, body, rec.Code, rec.Body.String())
		}
	}
	chapter := func(step string) map[string]any { return map[string]any{"lastCompletedStepId": step} }

	// Chapters say nothing, a test in the middle neither, until only the level exam is left; then once per class.
	patch("/progress", chapter(steps[0]))
	patch("/progress", chapter(steps[1]))
	if n := inbox(a); len(n) != 0 {
		t.Fatalf("mid-course: %+v", n)
	}
	patch("/progress", chapter(steps[2]))
	patch("/students/"+a+"/progress", chapter(steps[1]))
	patch("/students/"+a+"/progress", chapter(steps[2]))
	for _, id := range []string{a, b} {
		if n := inbox(id); len(n) != 1 || n[0].title != training.ExamNextTitle || !strings.Contains(n[0].body, code1) || n[0].route != "/training" {
			t.Fatalf("exam next: %+v", n)
		}
	}
	if ga, gb := inbox(a)[0].group, inbox(b)[0].group; ga != "academy" || gb != "" {
		t.Fatalf("groups = %q, %q, want academy and none", ga, gb)
	}

	// Passed: the level and the next one. The same grade again is not news.
	patch("/enrollments/"+a, map[string]any{"examResult": "passed"})
	patch("/enrollments/"+a, map[string]any{"examResult": "passed"})
	if n := inbox(a); len(n) != 2 || n[1].title != training.LevelFinishedTitle || !strings.Contains(n[1].body, code1) || !strings.Contains(n[1].body, code2) {
		t.Fatalf("passed: %+v", n)
	}
	// Failed: the result, and no next level.
	patch("/enrollments/"+b, map[string]any{"examResult": "failed"})
	if n := inbox(b); len(n) != 2 || n[1].title != training.LevelFailedTitle || strings.Contains(n[1].body, code2) {
		t.Fatalf("failed: %+v", n)
	}
	// A grade corrected after the student moved on to the next class doesn't ask them to choose one.
	next := e.seedClass(t, level2, teacher, "N next", "in_progress", 10)
	if _, err := e.pool.Exec(ctx, `insert into app.enrollments (class_id, student_id, status) values ($1, $2, 'active')`, next, a); err != nil {
		t.Fatal(err)
	}
	patch("/enrollments/"+a, map[string]any{"examResult": "failed"})
	if n := inbox(a); len(n) != 3 || strings.Contains(n[2].body, "сонгоно уу") {
		t.Fatalf("corrected: %+v", n)
	}
}

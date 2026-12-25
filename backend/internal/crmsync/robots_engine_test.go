package crmsync_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// The robot engine as production runs it: staff move records on the dashboard, every change is saved here first and
// new records get our own numbers. What each stage's robots do is in robots_scenarios_test.go.

func openLiveRobots(t *testing.T) (robotLab, *outbox) {
	s := openSaver(t, "all", func(c *config.Config) { c.CRMRules, c.CRMEmails, c.CRMOwnIDs = "all", "all", "all" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines, app.crm_bizproc_steps,
		app.staff_todos, app.crm_emails`)
	box := &outbox{}
	s.Deps.Mail = box
	return robotLab{s: s, ctx: context.Background()}, box
}

// student makes a contact with this e-mail and a language-course record parked at a stage since long ago.
func (l robotLab) student(t *testing.T, email string, category int, stage string, more map[string]any) (contact, id int64) {
	t.Helper()
	if err := l.s.Deps.Bitrix.Call(l.ctx, "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Бат", "LAST_NAME": "Тест",
		"EMAIL": []any{map[string]any{"VALUE": email, "VALUE_TYPE": "WORK"}}}}, &contact); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"title": "test robots", "categoryId": category, "stageId": stage, "assignedById": 5,
		"contactId": contact, "movedTime": "2026-01-01T00:00:00Z"}
	for k, v := range more {
		fields[k] = v
	}
	return contact, l.add(t, 1042, fields)
}

// staffMove moves a record as the dashboard does, filling what the stage requires.
func (l robotLab) staffMove(t *testing.T, id int64, stage string) {
	t.Helper()
	fields := map[string]any{}
	defs := crm.Snapshot().Fields["1042"]
	portal := crm.Snapshot()
	for _, code := range portal.RequiredAt(1042, portal.PipelineOfStage(stage).CategoryID, stage) {
		if l.field(t, 1042, id, code) != "" {
			continue
		}
		switch d := defs[code]; {
		case d == nil:
		case d.Type == "file": // staff attach it on its own route
			theirs := get[int64](t, l.s.env, `select coalesce((select bitrix_id from app.crm_ids where own_id = $1), $1)`, id)
			l.s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1042, "id": theirs, "useOriginalUfNames": "Y",
				"fields": map[string]any{code: aFile[0]}})
			l.s.run(t)
		case d.Type == "enumeration":
			fields[code] = d.Items[0].ID
		case strings.HasPrefix(d.Type, "date"):
			fields[code] = "2030-03-04"
		case d.Type == "money":
			fields[code] = "1000|MNT"
		default:
			fields[code] = "1"
		}
	}
	w := l.s.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1042/%d/stage", id), l.s.tok, map[string]any{"stageId": stage, "fields": fields})
	if w.Code != 200 {
		t.Fatalf("staff move to %s: %d %s", stage, w.Code, w.Body)
	}
}

// talked: the consultant says they told the student. A refusal's e-mail waits for that (crm/result_talks.go).
func (l *robotLab) talked(t *testing.T, id int64) {
	t.Helper()
	if w := l.s.Do(t, "POST", fmt.Sprintf("/admin/v1/crm/record/1042/%d/talked", id), l.s.tok, nil); w.Code >= 300 {
		t.Fatalf("talked: %d %s", w.Code, w.Body)
	}
}

func subjects(b *outbox, addr string) []string {
	out := []string{}
	for _, m := range b.to(addr) {
		out = append(out, strings.TrimSpace(m.Subject))
	}
	return out
}

// Staff move a student to ВИЗ ГАРААГҮЙ on the dashboard, with the dashboard's own e-mails (CRM_EMAILS) and the
// robots both on: one refusal e-mail, not two, also after the change has been to Bitrix24 and back.
func TestRobotsEmailOnceForAStaffMove(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "one.email@example.com", 21, "DT1042_21:UC_41LF8J", nil)
	l.on(t, "1042-21")
	l.staffMove(t, id, "DT1042_21:FAIL")
	for range 3 {
		l.sweep(t)
		l.drain(t)
		l.s.run(t)
	}
	if got := subjects(box, "one.email@example.com"); len(got) != 0 {
		t.Errorf("e-mails %q before anyone talked with the student, want none", got)
	}
	l.talked(t, id)
	for range 2 {
		l.sweep(t)
		l.drain(t)
		l.s.run(t)
	}
	if got := subjects(box, "one.email@example.com"); len(got) != 1 {
		t.Errorf("e-mails %q, want one", got)
	}
}

// One language student the whole way: staff move them out of each pipeline, the robots hand them to the next one, and
// that pipeline's robots pick up the new record. Each record is made once, for the same student, in Bitrix24 too.
func TestRobotsHandAStudentOn(t *testing.T) {
	l, _ := openLiveRobots(t)
	contact, id := l.student(t, "whole.way@example.com", 19, "DT1042_19:UC_C8L9ZE", nil)
	for _, p := range []string{"1042-19", "1042-21", "1042-41", "1042-43", "1042-47"} {
		l.on(t, p)
	}
	settle := func() {
		for range 2 {
			l.sweep(t)
			l.drain(t)
			l.s.run(t)
		}
	}
	in := func(category int) []int64 {
		return get[[]int64](t, l.s.env, `select coalesce(array_agg(id order by id), '{}') from app.crm_records where entity_type_id = 1042
			and deleted_at is null and fields->>'contactId' = $1 and fields->>'categoryId' = $2`, fmt.Sprint(contact), fmt.Sprint(category))
	}
	for _, step := range []struct {
		leave    string
		category int
		robots   int // the robot template that starts the new record's first stage
	}{
		{"DT1042_19:SUCCESS", 21, 477},
		{"DT1042_21:SUCCESS", 41, 531},
		{"DT1042_41:CLIENT", 47, 703},
		{"DT1042_41:SUCCESS", 43, 517},
	} {
		l.staffMove(t, id, step.leave)
		settle()
		next := in(step.category)
		if len(next) != 1 {
			t.Fatalf("after %s: records in pipeline %d: %v, want one", step.leave, step.category, next)
		}
		if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and template_id = $2 and step like '%.entered'`,
			next[0], step.robots); n != 1 {
			t.Errorf("after %s: robot %d ran %d times on the new record, want once", step.leave, step.robots, n)
		}
		if n := l.s.waiting(t); n != 0 {
			t.Errorf("after %s: %d changes not in Bitrix24", step.leave, n)
		}
		if step.category != 47 { // the phone record is a side line: the student goes on in 41
			id = next[0]
		}
	}
	var theirs struct {
		Items []map[string]any `json:"items"`
	}
	if err := l.s.Deps.Bitrix.Call(l.ctx, "crm.item.list", map[string]any{"entityTypeId": 1042, "filter": map[string]any{"contactId": contact}}, &theirs); err != nil {
		t.Fatal(err)
	}
	made := []string{}
	for _, it := range theirs.Items {
		made = append(made, fmt.Sprint(it["categoryId"]))
	}
	slices.Sort(made)
	if !slices.Equal(made, []string{"19", "21", "41", "43", "47"}) {
		t.Errorf("records in Bitrix24 by pipeline: %v", made)
	}
}

// A pipeline switched off during a pause: what is left of the stage's robots is dropped, also when it is switched on
// again (the record stays with whoever had it when it entered).
func TestRobotsSwitchedOffDuringAPause(t *testing.T) {
	l := openRobotLab(t)
	id := l.add(t, 2, map[string]any{"title": "test robots", "categoryId": 5, "stageId": "C5:UC_41CK1S", "assignedById": 5})
	l.on(t, "2-5")
	l.enter(t, 2, id, "C5:UC_ACIQ3T")
	if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and status = 'waiting'`, id); n != 1 {
		t.Fatalf("%d pauses, want 1", n)
	}
	l.s.Exec(t, `update app.crm_rule_entries set entered_at = entered_at - interval '1 hour'`)
	for _, mode := range []string{"off", "on"} {
		l.s.json(t, "PUT", "/admin/v1/crm/automation/2-5", map[string]any{"mode": mode}, nil)
		l.s.Exec(t, `update app.crm_bizproc_steps set due_at = now() - interval '1 minute' where status = 'waiting'`)
		l.sweep(t)
		if n := l.todos(t, id, 5); n != 0 {
			t.Errorf("switched %s: %d to-dos, want none", mode, n)
		}
	}
}

// Staff take a record out of a stage and back, as the 3.1 to-do tells them to ("картыг өөр шат руу шилжүүлээд 3.1 руу
// буцааж оруулна уу"): Bitrix24 runs the stage's robots again.
func TestRobotsRunAgainAfterLeavingAndComingBack(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "back.again@example.com", 21, "DT1042_21:UC_41LF8J", nil)
	l.on(t, "1042-21")
	l.staffMove(t, id, "DT1042_21:FAIL")
	l.sweep(t)
	l.drain(t)
	l.talked(t, id)
	l.staffMove(t, id, "DT1042_21:UC_41LF8J")
	l.staffMove(t, id, "DT1042_21:FAIL")
	l.sweep(t)
	l.drain(t)
	l.talked(t, id)
	l.drain(t)
	if n := len(box.to("back.again@example.com")); n != 2 {
		t.Errorf("out of the stage and back between two sweeps (5 minutes): %d e-mails, want 2", n)
	}
}

// A record that passes through a stage between two sweeps: Bitrix24 runs that stage's robots as it enters.
func TestRobotsRunForAStagePassedQuickly(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "quick@example.com", 21, "DT1042_21:UC_41LF8J", nil)
	l.on(t, "1042-21")
	l.staffMove(t, id, "DT1042_21:FAIL")
	l.staffMove(t, id, "DT1042_21:UC_41LF8J")
	l.sweep(t)
	l.drain(t)
	if n := len(box.to("quick@example.com")); n != 1 {
		t.Errorf("in and out of a stage between two sweeps (5 minutes): %d e-mails, want 1", n)
	}
}

// ХУГАЦАА ЗАСВАРЛАХ sends the record back to the stage staff took it from, also before the staff move has reached
// Bitrix24: our copy sets previousStageId with the move, as Bitrix24 will.
func TestRobotsGoBackToTheRightStage(t *testing.T) {
	l, _ := openLiveRobots(t)
	_, id := l.student(t, "deadlines@example.com", 19, "DT1042_19:UC_T9JOE9", map[string]any{"previousStageId": "DT1042_19:CLIENT"})
	l.on(t, "1042-19")
	l.staffMove(t, id, "DT1042_19:UC_ZEAZOL")
	l.s.rules(t) // before the move is sent
	if got := l.field(t, 1042, id, "stageId"); got != "DT1042_19:UC_T9JOE9" {
		t.Errorf("a student at 1.4 came back to %s", got)
	}
}

// A lookup that can't be answered yet (our copy of the classes is being read in) is tried again, as a failed step
// must not empty what the deal had.
func TestRobotsWaitForALookup(t *testing.T) {
	l := openRobotLab(t)
	l.add(t, 1062, map[string]any{"title": "test robots class", "categoryId": 59, "stageId": "DT1062_59:PREPARATION",
		"UF_CRM_17_1791221970": "TEST-WAIT", "UF_CRM_17_1791222445": 7})
	id := l.add(t, 2, map[string]any{"title": "test robots", "categoryId": 3, "stageId": "C3:LOSE", "assignedById": 5,
		"UF_CRM_1791257294968": "TEST-WAIT", "UF_CRM_1782108767": 9})
	l.on(t, "2-3")
	l.s.call(t, "crm.item.update", map[string]any{"entityTypeId": 2, "id": id, "fields": map[string]any{"stageId": "C3:NEW"}})
	l.s.run(t)
	l.s.Exec(t, `update app.crm_sync_state set full_at = null where entity_type_id = 1062`)
	l.s.rules(t)
	l.s.run(t)
	l.sweep(t)
	if got := l.field(t, 2, id, "UF_CRM_1782108767"); got != "7" {
		t.Errorf("the deal's teacher is %q, want the class's 7: a failed lookup counts as an empty answer", got)
	}
}

// A student with no D4 UNIVERSITY ID gets no deadlines, whatever the ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ rows hold.
func TestRobotsLookupWithNoKeyFindsNothing(t *testing.T) {
	l := openRobotLab(t)
	l.add(t, 1056, map[string]any{"title": "test robots row with no id", "UF_CRM_15_1789390878": "2026-10-01"})
	id := l.add(t, 1042, map[string]any{"title": "test robots", "categoryId": 19, "stageId": "DT1042_19:FAIL", "assignedById": 5,
		"UF_CRM_9_1787655637": "631"})
	l.on(t, "1042-19")
	l.enter(t, 1042, id, "DT1042_19:UC_RSS1BZ")
	if got := l.field(t, 1042, id, "UF_CRM_9_1789392201838"); got != "" {
		t.Errorf("got the deadline %s of a row that has no UNIVERSITY ID either", got)
	}
}

// A stage passed through between two sweeps runs its robots once, but not a move: the record is already where staff
// took it next. 1.0 e-mails the contract and moves the record on to 1.1; staff had moved it to 1.2 meanwhile.
func TestRobotsPassedStageDoesNotMoveTheRecord(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "passed.move@example.com", 19, "DT1042_19:UC_C8L9ZE", nil)
	l.on(t, "1042-19")
	l.staffMove(t, id, "DT1042_19:NEW")
	l.staffMove(t, id, "DT1042_19:PREPARATION")
	for range 2 {
		l.sweep(t)
		l.drain(t)
	}
	if got := l.field(t, 1042, id, "stageId"); got == "DT1042_19:UC_RSS1BZ" {
		t.Errorf("the passed stage's robot moved the record back to %s", got)
	}
	if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and step = '361:to-documents' and status = 'skipped'`, id); n != 1 {
		t.Errorf("the passed stage's move: %d skipped steps, want 1", n)
	}
	if got := subjects(box, "passed.move@example.com"); len(got) != 1 {
		t.Errorf("e-mails %q, want the contract once", got)
	}
}

// A passed stage whose robots would move the record on does nothing after that move either: a Seoul student whose
// school has no interview gets no interview e-mail. One whose school has one still does.
func TestRobotsPassedStageStopsAtItsMove(t *testing.T) {
	l, box := openLiveRobots(t)
	l.on(t, "1050-27")
	for _, x := range []struct {
		email, choice, school, program string
		want                           int
	}{
		{"passed.hongik@example.com", "UF_CRM_13_1786430340", "297", "719", 0}, // Hongik, master's: no interview
		{"passed.ajou@example.com", "UF_CRM_13_1786430297", "163", "717", 1},   // Ajou, bachelor's: an interview
	} {
		var contact int64
		if err := l.s.Deps.Bitrix.Call(l.ctx, "crm.contact.add", map[string]any{"fields": map[string]any{"NAME": "Бат", "LAST_NAME": "Тест",
			"EMAIL": []any{map[string]any{"VALUE": x.email, "VALUE_TYPE": "WORK"}}}}, &contact); err != nil {
			t.Fatal(err)
		}
		id := l.add(t, 1050, map[string]any{"title": "test robots", "categoryId": 27, "stageId": "DT1050_27:FAIL", "assignedById": 5,
			"contactId": contact, "movedTime": "2026-01-01T00:00:00Z", x.choice: x.school, "UF_CRM_13_1788612651": x.program})
		for _, stage := range []string{"DT1050_27:CLIENT", "DT1050_27:SUCCESS"} {
			l.s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1050, "id": id, "fields": map[string]any{"stageId": stage}})
			l.s.run(t)
		}
		l.sweep(t)
		l.drain(t)
		if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1 and template_id = 423 and status = 'entered'`, id); n != 1 {
			t.Fatalf("%s: the interview stage's robots ran %d times, want 1", x.email, n)
		}
		if n := get[int](t, l.s.env, `select count(*) from app.crm_emails where deal_id = $1 and email_key = '1050-423-0'`, id); n != x.want {
			t.Errorf("%s: %d interview e-mails, want %d (all: %q)", x.email, n, x.want, subjects(box, x.email))
		}
	}
}

// A record deleted before the sweep: the stages it passed through run no robots, and its moves aren't tried again.
func TestRobotsPassedStageOfADeletedRecord(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "deleted@example.com", 21, "DT1042_21:UC_41LF8J", nil)
	l.on(t, "1042-21")
	l.staffMove(t, id, "DT1042_21:FAIL")
	l.staffMove(t, id, "DT1042_21:UC_41LF8J")
	l.s.Exec(t, `update app.crm_records set deleted_at = now() where entity_type_id = 1042 and id = $1`, id)
	l.s.rules(t)
	if n := get[int](t, l.s.env, `select count(*) from app.crm_bizproc_steps where item_id = $1`, id); n != 0 {
		t.Errorf("%d robot steps for a deleted record, want none", n)
	}
	l.drain(t)
	if got := subjects(box, "deleted@example.com"); len(got) != 0 {
		t.Errorf("e-mails %q to a deleted record's student", got)
	}
	if n := get[int](t, l.s.env, `select count(*) from app.crm_stage_moves m join app.crm_rule_entries e using (entity_type_id, item_id)
		where m.item_id = $1 and m.id > coalesce(e.move_id, 0)`, id); n != 0 {
		t.Errorf("%d moves still to note", n)
	}
}

// A read that fetched the record before our stage move reached Bitrix24 mustn't take our copy back to the old stage:
// it would move on again with the next read, and the stage's robots would run twice.
func TestRobotsReadDuringSendDoesNotRepeatAStage(t *testing.T) {
	l, box := openLiveRobots(t)
	_, id := l.student(t, "read.race@example.com", 21, "DT1042_21:UC_41LF8J", nil)
	l.on(t, "1042-21")
	l.sweep(t)
	l.drain(t)
	l.staffMove(t, id, "DT1042_21:FAIL")
	l.s.Exec(t, `update app.jobs set run_at = now() + interval '1 hour' where kind = 'crm.sync.send' and done_at is null`)
	l.s.bx.mu.Lock()
	l.s.bx.meanwhile.method, l.s.bx.meanwhile.do = "crm.timeline.comment.list", func() { // the move arrives mid-read
		l.s.Exec(t, `update app.jobs set run_at = now() where kind = 'crm.sync.send' and done_at is null`)
		if _, err := l.s.Deps.Jobs.RunOnce(context.Background()); err != nil {
			t.Error(err)
		}
	}
	l.s.bx.mu.Unlock()
	theirs := get[int64](t, l.s.env, `select coalesce((select bitrix_id from app.crm_ids where own_id = $1), $1)`, id)
	l.s.webhook(t, "ONCRMDYNAMICITEMUPDATE", theirs, 1042)
	if l.s.bx.meanwhile.do != nil {
		t.Fatal("the read never asked for comments: the move wasn't sent during it")
	}
	l.sweep(t)
	l.drain(t)
	l.sweep(t)
	l.drain(t)
	l.talked(t, id)
	l.drain(t)
	if got := subjects(box, "read.race@example.com"); len(got) != 1 {
		t.Errorf("e-mails %q, want the refusal once", got)
	}
	if n := get[int](t, l.s.env, `select count(*) from app.crm_stage_moves where item_id = $1 and stage_id = 'DT1042_21:FAIL'`, id); n != 1 {
		t.Errorf("our copy went back to the old stage and on again: %d moves to FAIL, want 1", n)
	}
}

package crmsync_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

type outbox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (b *outbox) Send(_ context.Context, m mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent = append(b.sent, m)
	return nil
}

func (b *outbox) to(addr string) []mail.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []mail.Message
	for _, m := range b.sent {
		if m.To == addr {
			out = append(out, m)
		}
	}
	return out
}

// rules runs the robot rules now, as their next run would.
func (s saver) rules(t *testing.T) {
	t.Helper()
	s.Exec(t, `update app.jobs set run_at = now() where kind = 'crm.rules' and done_at is null and failed_at is null`)
	for range 10 {
		n := get[int](t, s.env, `select count(*) from app.jobs where kind = 'crm.rules' and done_at is null and failed_at is null and run_at <= now()`)
		if n == 0 {
			return
		}
		if _, err := s.Deps.Jobs.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	fStart = "UF_CRM_7_1788609383"
	fPaid  = "UF_CRM_7_1788610704"
	fLevel = "UF_CRM_7_1792151935422"
	fByApp = "UF_CRM_7_RULES_BY_APP"
)

// With CRM_RULES the course's robots run here: a test student's course item that enters 1А ИДЭВХИТЭЙ gets its
// half reset, the invoice e-mail once, and moves on to 1B ИДЭВХИТЭЙ when paid, with the start date moved forward.
// Records already at their stage when the rules were switched on stay with Bitrix24's robots.
func TestCourseRulesRunHere(t *testing.T) {
	s := openSaver(t, "", func(c *config.Config) { c.CRMRules = "test" })
	s.Exec(t, `truncate app.crm_rule_entries, app.crm_rule_runs, app.crm_rule_state, app.crm_rule_pipelines`)
	box := &outbox{}
	s.Deps.Mail = box
	ulat := time.FixedZone("", 8*3600)
	day := func(n int) string { return time.Now().In(ulat).AddDate(0, 0, n).Format("2006-01-02") }

	var contactID int64
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.contact.add", map[string]any{"fields": map[string]any{
		"NAME": "Тест", "LAST_NAME": "Cyberio", "EMAIL": []any{map[string]any{"VALUE": "course.rules@example.com", "VALUE_TYPE": "WORK"}},
		"PHONE": []any{map[string]any{"VALUE": "99001122", "VALUE_TYPE": "WORK"}}}}, &contactID); err != nil {
		t.Fatal(err)
	}
	var made struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.add", map[string]any{"entityTypeId": 1038, "fields": map[string]any{
		"title": "test Cyberio", "categoryId": 15, "stageId": "DT1038_15:CLIENT", "contactId": contactID,
		fStart: day(-22), fPaid: 1791}}, &made); err != nil {
		t.Fatal(err)
	}
	id := made.Item.ID
	s.run(t)
	field := func(k string) string {
		return get[string](t, s.env, `select coalesce(fields->>$2, '') from app.crm_records where entity_type_id = 1038 and id = $1`, id, k)
	}
	s.rules(t)
	if n := get[int](t, s.env, `select count(*) from app.crm_rule_entries where ours`); n != 0 {
		t.Fatalf("records already at their stage were taken from the robots: %d", n)
	}
	// Moves from here on are a second or more after the switch-on, as in real life (movedTime has whole seconds).
	s.Exec(t, `update app.crm_rule_state set since = since - interval '2 seconds'`)

	// Staff move it in Bitrix24: the A half starts.
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1038, "id": id, "fields": map[string]any{"stageId": "DT1038_15:PREPARATION"}})
	s.run(t)
	s.rules(t)
	s.rules(t)
	sent := box.to("course.rules@example.com")
	if len(sent) != 1 {
		t.Fatalf("invoice e-mails: %d", len(sent))
	}
	due, _ := time.Parse("2006-01-02", day(-22))
	m := sent[0]
	for _, want := range []string{"Одоогийн суралцаж буй анги : 1А", "Дараагийн төлбөрөөр суралцах анги : 1В", due.AddDate(0, 0, 28).Format("02.01.2006"), "Тест – 99001122 – 1В"} {
		if !strings.Contains(m.HTML, want) {
			t.Fatalf("e-mail lacks %q: %s", want, m.HTML)
		}
	}
	if field(fPaid) != "1793" || field(fLevel) != "2609" || field(fByApp) != "DT1038_15:PREPARATION" {
		t.Fatalf("on entry: paid %s, level %s, by app %s", field(fPaid), field(fLevel), field(fByApp))
	}
	s.work(t)

	// Paid, and the half is over: on to 1B, with the start date 30 days on.
	s.call(t, "crm.item.update", map[string]any{"entityTypeId": 1038, "id": id, "fields": map[string]any{fStart: day(-31), fPaid: 1791}})
	s.run(t)
	s.rules(t)
	if st := field("stageId"); st != "DT1038_15:UC_CRC79P" || !strings.HasPrefix(field(fStart), day(-1)) {
		t.Fatalf("after paying: %s, start %s", st, field(fStart))
	}
	if n := get[int](t, s.env, `select count(*) from app.crm_rule_runs where item_id = $1 and rule_key = '1038-L1-A4' and status = 'skipped'`, id); n != 1 {
		t.Fatal("the unpaid move should have been skipped")
	}
	s.rules(t)
	if field(fPaid) != "1793" || field(fLevel) != "2611" || field(fByApp) != "DT1038_15:UC_CRC79P" {
		t.Fatalf("1B on entry: paid %s, level %s, by app %s", field(fPaid), field(fLevel), field(fByApp))
	}
	if len(box.to("course.rules@example.com")) != 1 {
		t.Fatal("1B's invoice isn't due yet")
	}
	s.work(t)
	var got struct {
		Item map[string]any `json:"item"`
	}
	if err := s.Deps.Bitrix.Call(context.Background(), "crm.item.get", map[string]any{"entityTypeId": 1038, "id": id, "useOriginalUfNames": "Y"}, &got); err != nil {
		t.Fatal(err)
	}
	if got.Item["stageId"] != "DT1038_15:UC_CRC79P" || fmt.Sprint(got.Item[fLevel]) != "2611" || got.Item[fByApp] != "DT1038_15:UC_CRC79P" {
		t.Fatalf("in Bitrix24: %v %v %v", got.Item["stageId"], got.Item[fLevel], got.Item[fByApp])
	}
}

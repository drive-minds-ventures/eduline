package crm_test

import (
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

type feedbackOut struct {
	Items []struct {
		ID        string `json:"id"`
		Kind      string `json:"kind"`
		CanHandle bool   `json:"canHandle"`
	} `json:"items"`
	Counts []struct {
		Name       string `json:"name"`
		Complaints int    `json:"complaints"`
		Thanks     int    `json:"thanks"`
	} `json:"counts"`
	OpenComplaints int `json:"openComplaints"`
}

func (e env) withUser(t *testing.T, role string, user int64, teams ...string) string {
	t.Helper()
	id, _, tok := e.staff(t, auth.RoleConsultant, role, teams...)
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, user)
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, user)
	return tok
}

// Who sees a complaint and a thank-you: the consultant only the thanks, their manager both, another team neither.
func TestFeedbackIsSeenByTheRightPeople(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `truncate app.customer_feedback`)
	desk, desk2 := e.withUser(t, "staff", 880001, "cc"), e.withUser(t, "staff", 880002, "cc")
	about, colleague := e.withUser(t, "staff", 880003, "d2mn"), e.withUser(t, "staff", 880004, "d2mn")
	boss, otherBoss := e.withUser(t, "manager", 880005, "d2mn"), e.withUser(t, "manager", 880006, "d4mn")
	director := e.withUser(t, "staff", 880007, "mgmt")
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	const path = "/admin/v1/crm/feedback"
	add := func(tok, kind string, consultant int64, code int) {
		t.Helper()
		if w := e.do(t, "POST", path, tok, map[string]any{"kind": kind, "body": "test", "student": "Test", "consultantId": consultant}); w.Code != code {
			t.Fatalf("add: %d %s, want %d", w.Code, w.Body, code)
		}
	}
	add(desk, "complaint", 880003, 201)
	add(desk, "thanks", 880003, 201)
	add(desk, "complaint", 880005, 201) // about the manager
	add(desk, "thanks", 999, 400)
	add(about, "thanks", 880003, 403)
	ktBoss := e.withUser(t, "manager", 880008, "kt") // KT's own manager is not Eduline's
	add(ktBoss, "thanks", 880003, 403)
	if w := e.do(t, "GET", path+"/people", ktBoss, nil); w.Code != 403 {
		t.Fatalf("KT reads the consultants: %d", w.Code)
	}
	for _, c := range []struct {
		who, tok           string
		complaints, thanks int
	}{{"who wrote them", desk, 2, 1}, {"another at the desk", desk2, 0, 0}, {"the consultant", about, 0, 1}, {"a colleague", colleague, 0, 0},
		{"their manager", boss, 1, 1}, {"another manager", otherBoss, 0, 0}, {"a director", director, 2, 1}, {"an admin", admin, 2, 1}} {
		out := decode[feedbackOut](t, e.do(t, "GET", path, c.tok, nil), 200)
		complaints, thanks := 0, 0
		for _, x := range out.Items {
			if x.Kind == "complaint" {
				complaints++
			} else {
				thanks++
			}
		}
		if complaints != c.complaints || thanks != c.thanks {
			t.Errorf("%s sees %d complaints and %d thanks, want %d and %d", c.who, complaints, thanks, c.complaints, c.thanks)
		}
	}
	out := decode[feedbackOut](t, e.do(t, "GET", path, boss, nil), 200)
	if len(out.Counts) != 1 || out.Counts[0].Complaints != 1 || out.Counts[0].Thanks != 1 || out.OpenComplaints != 1 {
		t.Fatalf("counts: %+v", out)
	}
	for _, x := range out.Items {
		if x.Kind != "complaint" {
			continue
		}
		if w := e.do(t, "POST", path+"/"+x.ID+"/handled", desk, map[string]any{}); w.Code != 403 {
			t.Fatalf("the desk closes it: %d", w.Code)
		}
		if w := e.do(t, "POST", path+"/"+x.ID+"/handled", boss, map[string]any{"note": "ярилцсан"}); w.Code != 200 {
			t.Fatalf("handled: %d %s", w.Code, w.Body)
		}
	}
	if out := decode[feedbackOut](t, e.do(t, "GET", path, boss, nil), 200); out.OpenComplaints != 0 {
		t.Fatal("still open")
	}
}

// Only managers and admins take lists out, accountants their finance reports, and each download is written down.
func TestExportsAreGuardedAndRecorded(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `delete from app.audit_log where action = 'export'`)
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	_, _, viewer := e.staff(t, auth.RoleViewer, "staff", "d2mn")
	tok := map[string]string{"consultant": e.withUser(t, "staff", 881001, "d2mn"), "accountant": e.withUser(t, "accountant", 881002, "acc_mn"),
		"manager": e.withUser(t, "manager", 881003, "d2mn"), "admin": admin, "viewer": viewer}
	for _, c := range []struct {
		who     string
		finance bool
		code    int
	}{{"consultant", false, 403}, {"consultant", true, 403}, {"viewer", false, 403}, {"accountant", false, 403}, {"accountant", true, 200}, {"manager", false, 200}, {"admin", true, 200}} {
		if w := e.do(t, "POST", "/admin/v1/crm/exports", tok[c.who], map[string]any{"what": "Оюутнууд", "format": "xlsx", "rows": 12, "finance": c.finance}); w.Code != c.code {
			t.Errorf("%s (finance %v): %d, want %d", c.who, c.finance, w.Code, c.code)
		}
	}
	type out struct {
		Items []struct {
			By   string `json:"by"`
			What string `json:"what"`
			Rows int    `json:"rows"`
		} `json:"items"`
	}
	got := decode[out](t, e.do(t, "GET", "/admin/v1/crm/exports", admin, nil), 200)
	if len(got.Items) != 3 || got.Items[0].Rows != 12 || got.Items[0].By == "" || got.Items[0].What != "Оюутнууд" {
		t.Fatalf("recorded: %+v", got)
	}
	if w := e.do(t, "GET", "/admin/v1/crm/exports", tok["manager"], nil); w.Code != 403 {
		t.Fatalf("a manager reads the list: %d", w.Code)
	}
}

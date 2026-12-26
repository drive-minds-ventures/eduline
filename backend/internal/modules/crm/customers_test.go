package crm_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

const customersPath = "/admin/v1/crm/customers"

func errorCode(body []byte) string {
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Error.Code
}

// waitingCustomer is somebody in Mongolia's list.
func (e env) waitingCustomer(t *testing.T, tok string) string {
	t.Helper()
	list := decode[struct {
		Items []struct {
			ID      int64  `json:"id"`
			TakenBy string `json:"takenBy"`
		} `json:"items"`
	}](t, e.do(t, "GET", customersPath+"?side=mn", tok, nil), 200)
	for _, c := range list.Items {
		if c.TakenBy == "" {
			return fmt.Sprintf("%s/%d", customersPath, c.ID)
		}
	}
	t.Fatal("nobody is waiting in the demo portal")
	return ""
}

// Two people end the same talk at the same moment: one hand-over, one deal.
func TestCustomerIsHandedOverOnce(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `truncate app.customer_intakes`)
	desk, desk2 := e.withUser(t, "staff", 882001, "cc"), e.withUser(t, "staff", 882002, "cc")
	e.withUser(t, "staff", 882003, "d2mn")
	e.withUser(t, "staff", 882004, "d4mn")
	who := e.waitingCustomer(t, desk)
	deals := func() int {
		var n struct {
			Items []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		}
		e.InBitrix(t, "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"@assignedById": []int64{882003, 882004}, "@categoryId": []int{5, 7}}}, &n)
		return len(n.Items)
	}
	ends := []map[string]any{{"service": "d2mn", "outcome": "consult", "team": "d2mn", "consultantId": 882003},
		{"service": "d4mn", "outcome": "consult", "team": "d4mn", "consultantId": 882004}}
	codes, start, wg := make([]int, 8), make(chan struct{}), sync.WaitGroup{}
	for i := range codes {
		wg.Go(func() {
			<-start
			codes[i] = e.do(t, "POST", who+"/finish", []string{desk, desk2}[i%2], ends[i%2]).Code
		})
	}
	close(start)
	wg.Wait()
	slices.Sort(codes)
	if codes[0] != 200 || codes[1] != 409 {
		t.Errorf("answers %v, want one 200, the rest 409", codes)
	}
	if n := deals(); n != 1 {
		t.Errorf("%d deals with the two consultants, want 1", n)
	}
}

// Once a colleague took the person over, the window still open at the first desk can't push them off or write over them.
func TestCustomerTakenOverStaysWithTheColleague(t *testing.T) {
	e := openDemo(t)
	e.Exec(t, `truncate app.customer_intakes`)
	first, second := e.withUser(t, "staff", 882001, "cc"), e.withUser(t, "staff", 882002, "cc")
	_, _, admin := e.staff(t, auth.RoleAdmin, "admin")
	who := e.waitingCustomer(t, first)
	ok := func(tok, method, what string, body any) {
		t.Helper()
		if w := e.do(t, method, who+"/"+what, tok, body); w.Code != 200 {
			t.Fatalf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	ok(first, "PUT", "answers", map[string]any{"note": "before anyone took them"})
	ok(first, "POST", "take", map[string]any{})
	ok(second, "POST", "take", map[string]any{"force": true})
	ok(second, "PUT", "answers", map[string]any{"note": "the colleague's"})
	for _, x := range []struct {
		method, what string
		body         map[string]any
	}{{"POST", "release", map[string]any{}}, {"PUT", "answers", map[string]any{"note": "old window"}}, {"POST", "side", map[string]any{"side": "kr"}},
		{"POST", "finish", map[string]any{"outcome": "question", "reason": "Мэдээлэл аваад дууссан"}}} {
		for _, tok := range []string{first, admin} {
			if w := e.do(t, x.method, who+"/"+x.what, tok, x.body); w.Code != 409 || errorCode(w.Body.Bytes()) != "already_taken" {
				t.Errorf("%s over the colleague: %d %s, want 409 already_taken", x.what, w.Code, w.Body)
			}
		}
	}
	if w := e.do(t, "GET", customersPath+"?side=mn", second, nil); !strings.Contains(w.Body.String(), "the colleague's") {
		t.Error("the colleague's note is gone")
	}
	ok(admin, "POST", "take", map[string]any{"force": true}) // nobody is ever stuck: anyone can take over
	ok(admin, "POST", "finish", map[string]any{"outcome": "question", "reason": "Мэдээлэл аваад дууссан"})
}

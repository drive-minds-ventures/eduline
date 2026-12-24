package crm_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// openTodos: who has the deal's signed-contract to-do on their list now.
func (e stopEnv) openTodos(t *testing.T) []int64 {
	t.Helper()
	rows, err := e.Pool.Query(t.Context(), `select bitrix_user_id from app.staff_todos
		where item_id = $1 and source like 'signed:%' and done_at is null order by 1`, e.deal)
	if err != nil {
		t.Fatal(err)
	}
	who, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	return who
}

// signPath signs what the path offers, as the student or their parent.
func (e stopEnv) signPath(t *testing.T, get, sign, tok string) {
	t.Helper()
	c := decode[struct {
		Contract struct{ Version, Hash string }
	}](t, e.do(t, "GET", get, tok, nil), 200).Contract
	decode[map[string]any](t, e.do(t, "POST", sign, tok, map[string]any{"version": c.Version, "hash": c.Hash, "agreed": true,
		"signerName": "Test Name", "signature": map[string]any{"path": "M10 60 L20 20 L40 70 L60 25 L90 60", "width": 200, "height": 100}}), 200)
}

func (e stopEnv) signedCard(t *testing.T) string {
	t.Helper()
	x := decode[struct{ AppContract *struct{ Status, At string } }](t, e.do(t, "GET", fmt.Sprintf("/admin/v1/crm/flow/extras/2/%d", e.deal), e.admin, nil), 200)
	if x.AppContract == nil {
		return ""
	}
	return x.AppContract.Status
}

// A signed contract is a to-do of the deal's own consultant until the deal moves on; a parent signs first for a
// student under 18; without a consultant who can sign in it is the team managers', one of whom is enough.
func TestSignedContractTodo(t *testing.T) {
	const contract, after = "C5:PREPARATION", "C5:PREPAYMENT_INVOICE"
	e := openStops(t, 5, "C5:UC_ACIQ3T", contract)
	e.Deps.Storage = storage.NewMemory()
	t.Cleanup(func() { e.Exec(t, `delete from app.jobs where kind = 'contract.finalize'`) }) // other tests run the shared queue
	e.Exec(t, `delete from app.staff_todos where item_id = $1`, e.deal)
	e.Exec(t, `delete from app.contract_bitrix_documents where deal_id = $1`, e.deal) // an earlier run's PDF
	e.Exec(t, `update app.student_contracts set bitrix_deal_id = null where bitrix_deal_id = $1`, e.deal)
	e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id in (1, 9001, 9002)`)
	e.Exec(t, `delete from app.crm_bitrix_tokens where bitrix_user_id in (1, 9001, 9002)`)
	own, _, ownTok := e.staff(t, auth.RoleConsultant, "staff", "d4mn")
	m1, _, m1Tok := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	m2, _, _ := e.staff(t, auth.RoleConsultant, "manager", "d4mn")
	other, _, _ := e.staff(t, auth.RoleConsultant, "manager", "d2kr")
	for id, user := range map[string]int{own: 1, m1: 9001, m2: 9002, other: 9003} {
		e.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, user)
		e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, user)
	}
	decode[map[string]any](t, e.do(t, "PATCH", e.record, e.admin, map[string]any{"fields": map[string]any{"ASSIGNED_BY_ID": 1}}), 200)
	e.Exec(t, `update app.students set group_id = 'language', birth_date = $2 where account_id = $1`, e.sid, time.Now().AddDate(-20, 0, 0))
	e.move(t, e.admin, contract, "ok", 200)
	void := func() {
		t.Helper()
		if w := e.do(t, "POST", "/admin/v1/students/"+e.sid+"/contract/void", e.admin, map[string]any{}); w.Code != 204 {
			t.Fatalf("void: %d %s", w.Code, w.Body)
		}
	}

	if got := e.signedCard(t); got != "" {
		t.Fatalf("not signed yet, the card says %s", got)
	}
	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if got := e.openTodos(t); !slices.Equal(got, []int64{1}) {
		t.Fatalf("the to-do is the consultant's own: %v", got)
	}
	if got := e.signedCard(t); got != "signed" {
		t.Fatalf("the card: %q", got)
	}
	void()
	if got := e.openTodos(t); len(got) != 0 {
		t.Fatalf("voided: %v", got)
	}

	// Under 18: nothing until the parent has signed too.
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, e.sid, time.Now().AddDate(-16, 0, 0))
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, e.sid)
	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if got := e.openTodos(t); len(got) != 0 || e.signedCard(t) != "pending_guardian" {
		t.Fatalf("before the parent: %v %s", got, e.signedCard(t))
	}
	path := "/v1/guardian/children/" + e.sid + "/contract"
	e.signPath(t, path, path+"/sign", e.Token(t, guardian))
	if got := e.openTodos(t); !slices.Equal(got, []int64{1}) || e.signedCard(t) != "signed" {
		t.Fatalf("after the parent: %v", got)
	}
	void()

	// The consultant left: both managers of the D-4 team hear of it, and one of them is enough.
	e.Exec(t, `update app.staff_members set active = false where dashboard_role = 'manager' and 'd4mn' = any(teams) and account_id not in ($1, $2)`, m1, m2)
	e.Exec(t, `update app.staff_members set active = false where account_id = $1`, own)
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, e.sid, time.Now().AddDate(-20, 0, 0))
	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if got := e.openTodos(t); !slices.Equal(got, []int64{9001, 9002}) {
		t.Fatalf("the managers: %v", got)
	}
	list := decode[[]struct {
		ID, Text string
	}](t, e.do(t, "GET", "/admin/v1/crm/todos", m1Tok, nil), 200)
	bell := decode[[]actRow](t, e.do(t, "GET", "/admin/v1/crm/activity", m1Tok, nil), 200)
	if len(list) != 1 || len(bell) == 0 || bell[0].Kind != "signed" || !bell[0].Unread {
		t.Fatalf("a manager's list: %+v, bell: %+v", list, bell)
	}
	if w := e.do(t, "POST", "/admin/v1/crm/todos/"+list[0].ID+"/done", m1Tok, nil); w.Code != 204 || len(e.openTodos(t)) != 0 {
		t.Fatalf("one manager did it: %d, still open for %v", w.Code, e.openTodos(t))
	}
	void()

	// Moving the deal on is doing it.
	e.Exec(t, `update app.staff_members set active = true where account_id = $1`, own)
	e.signPath(t, "/v1/contract", "/v1/contract/sign", e.student)
	if got := e.openTodos(t); !slices.Equal(got, []int64{1}) {
		t.Fatalf("again the consultant's: %v", got)
	}
	e.move(t, ownTok, after, "", 200)
	if got := e.openTodos(t); len(got) != 0 {
		t.Fatalf("the deal moved on: %v", got)
	}
}

// When someone else is responsible for the student by the time more arrives, the open to-do goes to them.
func TestOpenTodoFollowsTheResponsiblePerson(t *testing.T) {
	e := openDemo(t)
	const source = "papers:test-moves"
	type todo struct {
		Who  int64
		Text string
		Days int
	}
	clean := func() { e.Exec(t, `delete from app.staff_todos where source = $1`, source) }
	clean()
	t.Cleanup(clean)
	put := func(text string, who ...int64) []todo {
		t.Helper()
		if err := pgx.BeginFunc(t.Context(), e.Pool, func(tx pgx.Tx) error { return crm.PutTodo(t.Context(), tx, 1, who, text, source) }); err != nil {
			t.Fatal(err)
		}
		rows, err := e.Pool.Query(t.Context(), `select bitrix_user_id, text, extract(day from now() - created_at)::int
			from app.staff_todos where source = $1 and done_at is null order by 1`, source)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[todo])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	put("1 paper", 9101)
	e.Exec(t, `update app.staff_todos set created_at = now() - interval '3 days 1 hour' where source = $1`, source)
	for _, x := range []struct {
		text string
		who  []int64
		want []todo
	}{
		{"2 papers", []int64{9101}, []todo{{9101, "2 papers", 3}}},
		{"3 papers", []int64{9102}, []todo{{9102, "3 papers", 3}}},
		{"4 papers", []int64{9102, 9103}, []todo{{9102, "4 papers", 3}, {9103, "4 papers", 3}}},
		{"5 papers", nil, []todo{{9102, "5 papers", 3}, {9103, "5 papers", 3}}}, // nobody found: it stays where it is
	} {
		if got := put(x.text, x.who...); !slices.Equal(got, x.want) {
			t.Fatalf("%s for %v: %v, want %v", x.text, x.who, got, x.want)
		}
	}
}

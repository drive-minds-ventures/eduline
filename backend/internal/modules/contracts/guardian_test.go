package contracts_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type guardianState struct {
	Status           string `json:"status"`
	GuardianRequired bool   `json:"guardianRequired"`
	Contract         *struct {
		Version string `json:"version"`
		Hash    string `json:"hash"`
	} `json:"contract"`
	StudentSignature *struct {
		SignerName string `json:"signerName"`
	} `json:"studentSignature"`
	GuardianSignature *struct {
		SignerName string `json:"signerName"`
		Relation   string `json:"relation"`
	} `json:"guardianSignature"`
}

func TestGuardianCoSigns(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-16, 0, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)
	path := "/v1/guardian/children/" + student + "/contract"

	get := func() guardianState {
		t.Helper()
		res := e.Do(t, "GET", path, gtok, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("guardian get: %d %s", res.Code, res.Body)
		}
		var s guardianState
		if err := json.Unmarshal(res.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Before the child signs there is nothing to co-sign.
	if s := get(); s.Status != "waiting_child" || !s.GuardianRequired || s.Contract != nil {
		t.Fatalf("before the child signs: %+v", s)
	}
	if res := e.Do(t, "POST", path+"/sign", gtok, signBody(contracts.TemplateVersion, "x")); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("co-sign first: want 422, got %d %s", res.Code, res.Body)
	}

	// The child signs.
	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("child signs: %d %s", res.Code, res.Body)
	}
	s := get()
	if s.Status != "ready" || s.Contract == nil || s.Contract.Hash != c.Contract.Hash || s.StudentSignature == nil || s.GuardianSignature != nil {
		t.Fatalf("after the child signs: %+v", s)
	}
	// The child's contract waits for the parent, and staff see it waiting.
	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Status != "pending_guardian" {
		t.Fatalf("child's view before the co-signature: want pending_guardian, got %s", s.Status)
	}
	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	e.SetDashboard(t, viewer, "admin")
	appContract := func() string {
		t.Helper()
		var v struct {
			Status      string  `json:"status"`
			AppContract *string `json:"appContract"`
		}
		res := e.Do(t, "GET", "/admin/v1/students/"+student+"/contract", e.Token(t, viewer), nil)
		_ = json.Unmarshal(res.Body.Bytes(), &v)
		res = e.Do(t, "GET", "/admin/v1/students/"+student, e.Token(t, viewer), nil)
		_ = json.Unmarshal(res.Body.Bytes(), &v)
		if v.AppContract == nil {
			return v.Status + "/<nil>"
		}
		return v.Status + "/" + *v.AppContract
	}
	if got := appContract(); got != "pending_guardian/pending_guardian" {
		t.Fatalf("staff before the co-signature: %s", got)
	}

	// Another guardian, a student and staff can't see or sign it.
	stranger, _ := e.SeedGuardian(t)
	if res := e.Do(t, "GET", path, e.Token(t, stranger), nil); res.Code != http.StatusNotFound {
		t.Fatalf("someone else's child: want 404, got %d", res.Code)
	}
	if res := e.Do(t, "POST", path+"/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusForbidden {
		t.Fatalf("student on the guardian route: want 403, got %d", res.Code)
	}
	staff, _ := e.SeedStaff(t, auth.RoleAdmin)
	if res := e.Do(t, "GET", path, e.Token(t, staff), nil); res.Code != http.StatusForbidden {
		t.Fatalf("staff on the guardian route: want 403, got %d", res.Code)
	}

	// The guardian must sign the text they read.
	if res := e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, "deadbeef")); res.Code != http.StatusConflict {
		t.Fatalf("stale hash: want 409, got %d %s", res.Code, res.Body)
	}
	res := e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash))
	if res.Code != http.StatusOK {
		t.Fatalf("co-sign: %d %s", res.Code, res.Body)
	}
	if s := get(); s.Status != "signed" || s.GuardianSignature == nil || s.GuardianSignature.SignerName != "Бат Болд" || s.GuardianSignature.Relation == "" {
		t.Fatalf("after co-signing: %+v", s)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Status != "signed" {
		t.Fatalf("child's view after the co-signature: want signed, got %s", s.Status)
	}
	// Pushes: the guardian was told their signature is needed, the child that the contract is complete.
	pushes := func(account, route string) int {
		t.Helper()
		var n int
		if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.notifications where account_id = $1 and data->>'route' = $2`,
			account, route).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := pushes(guardian, "/guardian/contract/"+student); n != 1 {
		t.Fatalf("guardian pushes = %d, want 1", n)
	}
	if n := pushes(student, "/contract"); n != 1 {
		t.Fatalf("child pushes = %d, want 1", n)
	}
	if got := appContract(); got != "signed/signed" {
		t.Fatalf("staff after the co-signature: %s", got)
	}
	if res := e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusConflict {
		t.Fatalf("second co-sign: want 409, got %d", res.Code)
	}

	// The child and staff see the co-signature.
	var child struct {
		GuardianSignature *struct{ SignerName string } `json:"guardianSignature"`
	}
	_ = json.Unmarshal(e.Do(t, "GET", "/v1/contract", stok, nil).Body.Bytes(), &child)
	if child.GuardianSignature == nil {
		t.Fatal("the child's contract should show the guardian's signature")
	}
	var copy struct {
		GuardianSignature *struct {
			SignatureSVG string `json:"signatureSvg"`
		} `json:"guardianSignature"`
	}
	_ = json.Unmarshal(e.Do(t, "GET", "/admin/v1/students/"+student+"/contract", e.Token(t, staff), nil).Body.Bytes(), &copy)
	if copy.GuardianSignature == nil || copy.GuardianSignature.SignatureSVG == "" {
		t.Fatal("staff should see the guardian's signature")
	}

	// Voiding the child's contract starts both signatures over.
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, staff), nil); res.Code != http.StatusNoContent {
		t.Fatalf("void: %d", res.Code)
	}
	if s := get(); s.Status != "waiting_child" || s.GuardianSignature != nil {
		t.Fatalf("after void: %+v", s)
	}
}

// Follow-up to PR 68: a parent can't co-sign the contract of a child who is 18 or over (contract §8 only asks
// for a parent's signature under 18), even by calling the API directly.
func TestGuardianCantCoSignForAdult(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-19, 0, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)
	path := "/v1/guardian/children/" + student + "/contract"

	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("child signs: %d %s", res.Code, res.Body)
	}
	var s guardianState
	if err := json.Unmarshal(e.Do(t, "GET", path, gtok, nil).Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.GuardianRequired || s.Contract == nil {
		t.Fatalf("adult child's contract: %+v", s)
	}
	res := e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash))
	if res.Code != http.StatusUnprocessableEntity || !containsCode(res, "guardian_not_required") {
		t.Fatalf("co-sign for an adult: want 422 guardian_not_required, got %d %s", res.Code, res.Body)
	}
	var n int
	if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.guardian_contract_signatures g
		join app.student_contracts c on c.id = g.contract_id where c.student_id = $1`, student).Scan(&n); err != nil || n != 0 {
		t.Fatalf("co-signatures saved: %d (%v)", n, err)
	}
}

// Follow-up to PR 68: when staff void the contract while a parent's co-signature is on its way, the
// co-signature isn't saved on the voided copy; the parent is told to reload.
func TestGuardianCoSignRacesVoid(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-16, 0, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)
	path := "/v1/guardian/children/" + student + "/contract"

	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("child signs: %d %s", res.Code, res.Body)
	}

	// A void in progress: the same row lock adminVoid's update takes, held until we commit.
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var contractID string
	if err := tx.QueryRow(ctx, `select id from app.student_contracts where student_id = $1 and voided_at is null for no key update`, student).Scan(&contractID); err != nil {
		t.Fatal(err)
	}

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash)) }()

	// Wait until the co-signature is blocked on the row (or has already finished, as it did before the fix).
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(done) == 0 {
		var waiting bool
		_ = e.Pool.QueryRow(ctx, `select exists (select 1 from pg_stat_activity
			where wait_event_type = 'Lock' and query like '%guardian_contract_signatures%')`).Scan(&waiting)
		if waiting {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := tx.Exec(ctx, `update app.student_contracts set voided_at = now() where id = $1`, contractID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	res := <-done
	if res.Code != http.StatusConflict || !containsCode(res, "contract_changed") {
		t.Fatalf("co-sign during a void: want 409 contract_changed, got %d %s", res.Code, res.Body)
	}
	var n int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.guardian_contract_signatures where contract_id = $1`, contractID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("co-signatures on the voided copy: %d (%v)", n, err)
	}
}

func containsCode(res *httptest.ResponseRecorder, code string) bool {
	var body struct {
		Code  string `json:"code"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	return body.Code == code || body.Error.Code == code
}

// A child who signed at 17 and has turned 18 since still needs the parent's co-signature: what counts is their age
// when they signed.
func TestGuardianCoSignsAfterChildTurns18(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-17, -11, 0))
	stok := e.Token(t, student)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)

	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("child signs: %d %s", res.Code, res.Body)
	}
	// Two months pass: the child was 17 when they signed and is 18 now.
	e.Exec(t, `update app.student_contracts set signed_at = now() - interval '2 months' where student_id = $1`, student)
	e.Exec(t, `update app.students set birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-18, -1, 0))

	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Status != "pending_guardian" || !s.GuardianRequired {
		t.Fatalf("child now 18, signed at 17: want pending_guardian, got %+v", s)
	}
	path := "/v1/guardian/children/" + student + "/contract"
	if res := e.Do(t, "POST", path+"/sign", gtok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("co-sign after the 18th birthday: want 200, got %d %s", res.Code, res.Body)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Status != "signed" {
		t.Fatalf("after the co-signature: want signed, got %s", s.Status)
	}
}

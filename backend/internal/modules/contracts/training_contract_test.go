package contracts_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type trainingFixture struct {
	editorTok string
	course1ID string
	course2ID string
	class1AID string
	class1A2  string
	class1BID string
}

func setupTrainingFixture(t *testing.T, e *testutil.Env) trainingFixture {
	t.Helper()
	editor, _ := e.SeedStaff(t, auth.RoleAdmin)
	editorTok := e.Token(t, editor)
	var f trainingFixture
	f.editorTok = editorTok

	postJSON := func(path string, body any) map[string]any {
		res := e.Do(t, "POST", path, editorTok, body)
		if res.Code < 200 || res.Code >= 300 {
			t.Fatalf("POST %s: %d %s", path, res.Code, res.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return out
	}

	// Create 2A first so 1A can link nextCourseId -> 2A.
	c2 := postJSON("/admin/v1/training/courses", map[string]any{
		"levelCode": "T2A", "title": "Анхан дунд 2A", "sortOrder": 20, "mode": "offline", "active": true,
	})
	f.course2ID = c2["id"].(string)

	c1 := postJSON("/admin/v1/training/courses", map[string]any{
		"levelCode": "T1A", "title": "Анхан шат 1A", "sortOrder": 10, "nextCourseId": f.course2ID, "mode": "offline", "active": true,
	})
	f.course1ID = c1["id"].(string)

	st := postJSON("/admin/v1/training/schedule-types", map[string]any{
		"code": "t_evening_" + strings.ReplaceAll(t.Name(), "/", "_"), "label": "Оройн анги", "sortOrder": 1, "active": true,
	})
	stID := st["id"].(string)

	cl1 := postJSON("/admin/v1/training/courses/"+f.course1ID+"/classes", map[string]any{
		"name": "1A-Орой", "scheduleTypeId": stID, "seats": 12, "status": "open",
		"startsOn": "2027-01-10", "schedule": map[string]any{"days": "Мя/Пү", "time": "18:30–20:30", "location": "Салбар 1"},
	})
	f.class1AID = cl1["id"].(string)

	cl1b := postJSON("/admin/v1/training/courses/"+f.course1ID+"/classes", map[string]any{
		"name": "1A-Өглөө", "scheduleTypeId": stID, "seats": 12, "status": "open",
	})
	f.class1A2 = cl1b["id"].(string)

	cl2 := postJSON("/admin/v1/training/courses/"+f.course2ID+"/classes", map[string]any{
		"name": "2A-Орой", "scheduleTypeId": stID, "seats": 12, "status": "open",
	})
	f.class1BID = cl2["id"].(string)

	t.Cleanup(func() {
		e.Exec(t, `delete from app.student_contracts where training_class_id in ($1, $2, $3)`, f.class1AID, f.class1A2, f.class1BID)
		e.Exec(t, `delete from app.enrollments where class_id in ($1, $2, $3)`, f.class1AID, f.class1A2, f.class1BID)
		e.Exec(t, `delete from app.student_progress where course_id in ($1, $2)`, f.course1ID, f.course2ID)
		e.Exec(t, `update app.students set eligible_course_id = null where eligible_course_id in ($1, $2)`, f.course1ID, f.course2ID)
		e.Exec(t, `delete from app.course_classes where id in ($1, $2, $3)`, f.class1AID, f.class1A2, f.class1BID)
		e.Exec(t, `delete from app.courses where id in ($1, $2)`, f.course1ID, f.course2ID)
		e.Exec(t, `delete from app.training_schedule_types where id = $1`, stID)
	})
	return f
}

func getTrainingMe(t *testing.T, e *testutil.Env, tok string) struct {
	Enrollments []struct {
		ClassID          string  `json:"classId"`
		EnrollmentStatus string  `json:"enrollmentStatus"`
		ContractStatus   string  `json:"contractStatus"`
		PaidAt           *string `json:"paidAt"`
		ContractSignedAt *string `json:"contractSignedAt"`
		ClassStatus      string  `json:"classStatus"`
		StartsOn         *string `json:"startsOn"`
	} `json:"enrollments"`
} {
	t.Helper()
	res := e.Do(t, "GET", "/v1/training/me", tok, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /v1/training/me: %d %s", res.Code, res.Body)
	}
	var out struct {
		Enrollments []struct {
			ClassID          string  `json:"classId"`
			EnrollmentStatus string  `json:"enrollmentStatus"`
			ContractStatus   string  `json:"contractStatus"`
			PaidAt           *string `json:"paidAt"`
			ContractSignedAt *string `json:"contractSignedAt"`
			ClassStatus      string  `json:"classStatus"`
			StartsOn         *string `json:"startsOn"`
		} `json:"enrollments"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode training/me: %v", err)
	}
	return out
}

func TestTrainingContractLifecycleAndMultiLevel(t *testing.T) {
	// Include a fake Bitrix URL to verify training contracts stay Postgres-driven even when Bitrix is configured.
	deal := map[string]any{"id": 9531, "contactId": 97301, "categoryId": 3, "stageId": "C3:UC_OQQN2T", "createdTime": "2026-12-01T10:00:00+03:00",
		"opportunity": 0, "currencyId": "MNT"}
	fb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/crm.item.get.json") {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"item": deal}})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(fb.Close)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.BitrixCacheTTL = 0
	})
	mem := storage.NewMemory()
	e.Deps.Storage = mem

	f := setupTrainingFixture(t, e)
	student, _ := e.SeedStudent(t, "Тэмүүлэн", "Бат")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, student) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		student, time.Now().AddDate(-20, 0, 0), f.course1ID)
	stok := e.Token(t, student)

	// 1. Before enrolling in a class, contract is not_ready even though Bitrix is configured/unconfigured.
	if got := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); got.Status != "not_ready" || got.Contract != nil {
		t.Fatalf("academy without enrollment: want not_ready, got %+v", got)
	}

	// 2. Enroll in 1A-Орой -> pending enrollment unlocks enriched training contract.
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", stok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll 1A: %d %s", res.Code, res.Body)
	}
	// Nobody has set a price: the contract names it, so there is nothing to sign yet. With the student's training centre
	// deal it is the deal's amount, else the price of its class type, less the deal's discount.
	if got := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); got.Status != "not_ready" || got.Contract != nil {
		t.Fatalf("class without a price: want not_ready, got %+v", got)
	}
	bare := maps.Clone(deal)
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 97301`)
	e.Exec(t, `update app.students set bitrix_contact_id = 97301, bitrix_deal_id = 9531 where account_id = $1`, student)
	var classType, price int
	if err := e.Pool.QueryRow(t.Context(), `select fee_type, price::int from app.contract_prices where category_id = 3 and price > 0 order by id limit 1`).Scan(&classType, &price); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		deal map[string]any
		want int // 0: nothing to sign
	}{
		{map[string]any{}, 0},
		{map[string]any{"UF_CRM_1791775656": classType}, price},
		{map[string]any{"UF_CRM_1791775656": classType, "UF_CRM_1795152770637": 10}, price * 9 / 10},
		{map[string]any{"opportunity": 410000}, 410000},
		{map[string]any{"opportunity": 410000, "currencyId": nil}, 410000}, // no currency: the training centre's own
		{map[string]any{"opportunity": 410000, "currencyId": "KRW"}, 0},
	} {
		deal = maps.Clone(bare)
		maps.Copy(deal, c.deal)
		got := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
		if (c.want > 0) != (got.Contract != nil) {
			t.Fatalf("%v: %+v", c.deal, got)
		}
		if got.Contract != nil {
			text, _ := json.Marshal(got.Contract.Sections)
			if want := fmt.Sprintf("төлбөр %d,%03d төгрөг", c.want/1000, c.want%1000); !strings.Contains(string(text), want) {
				t.Fatalf("%v: the contract doesn't say %q", c.deal, want)
			}
		}
	}
	deal = bare
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where account_id = $1`, student)
	e.Exec(t, `update app.course_classes set monthly_fee = 330000 where id in ($1, $2, $3)`, f.class1AID, f.class1A2, f.class1BID)
	c1 := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	// A real student (Bitrix24 is set, and it isn't the demo portal): the company's contract, nothing made up in it.
	if c1.Status != "ready" || c1.Contract == nil || c1.Contract.Version != contracts.TrainingBlanksVersion || c1.Contract.Draft {
		t.Fatalf("pending enrollment contract: want the company's class contract, got %+v", c1)
	}
	joined := ""
	for _, sec := range c1.Contract.Sections {
		joined += sec.Heading + " " + strings.Join(sec.Paragraphs, " ") + "\n"
	}
	if !strings.Contains(joined, "1A-Орой") || !strings.Contains(joined, "Мя/Пү") || strings.Contains(joined, "элчин сайдын яам") {
		t.Fatalf("training contract text mismatch: %s", joined)
	}

	// 3. Adult student signs -> enrollment stays pending (unpaid) with contractSignedAt stamped.
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c1.Contract.Version, c1.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign 1A: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	me := getTrainingMe(t, e, stok)
	if len(me.Enrollments) != 1 || me.Enrollments[0].EnrollmentStatus != "pending" ||
		me.Enrollments[0].ContractStatus != "signed" || me.Enrollments[0].ContractSignedAt == nil || me.Enrollments[0].PaidAt != nil ||
		me.Enrollments[0].ClassStatus != "open" || me.Enrollments[0].StartsOn == nil {
		t.Fatalf("after sign unpaid: %+v", me.Enrollments)
	}

	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Payment == nil || s.Payment.Amount != 330000 || s.Payment.AccountNumber != "39000500 5128100244" || !s.Confirmed ||
		!strings.HasSuffix(s.Payment.Note, " Бат Тэмүүлэн") || s.Payment.Reference != s.Payment.Note {
		t.Fatalf("signed, unpaid: want the price the contract names on the training centre's account, got %+v", s.Payment)
	}

	// "I've paid" shows on the roster; the place still waits for staff.
	if res := e.Do(t, "POST", "/v1/contract/payment-reported", stok, nil); res.Code != http.StatusOK {
		t.Fatalf("report payment: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "GET", "/admin/v1/training/classes/"+f.class1AID+"/enrollments", f.editorTok, nil); !strings.Contains(res.Body.String(), `"paymentReportedAt":"`) {
		t.Fatalf("roster: want paymentReportedAt, got %s", res.Body)
	}
	if got := getTrainingMe(t, e, stok).Enrollments[0]; got.EnrollmentStatus != "pending" || got.PaidAt != nil {
		t.Fatalf("reporting must not confirm the payment: %+v", got)
	}

	// 4. Admin marks paid -> automatically activates pending -> active!
	res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+student, f.editorTok, map[string]any{"markPaid": true})
	if res.Code != http.StatusOK {
		t.Fatalf("markPaid: %d %s", res.Code, res.Body)
	}
	me = getTrainingMe(t, e, stok)
	if me.Enrollments[0].EnrollmentStatus != "active" || me.Enrollments[0].PaidAt == nil {
		t.Fatalf("expected auto-activation on markPaid: %+v", me.Enrollments[0])
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil)); s.Status != "signed" || s.Payment != nil || !s.Confirmed {
		t.Fatalf("paid: want it in force without transfer details, got %v %+v", s.Confirmed, s.Payment)
	}

	// 5. Same-level transfer keeps 1A signed PDF accessible.
	if res := e.Do(t, "POST", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+student+"/transfer", f.editorTok, map[string]any{"targetClassId": f.class1A2}); res.Code != http.StatusOK {
		t.Fatalf("transfer: %d %s", res.Code, res.Body)
	}
	link1 := signedURL(t, e, "/v1/contract?classId="+f.class1A2, stok)
	if link1 == "" {
		t.Fatal("expected signed PDF URL after transfer")
	}
	_, pdf1 := open(t, e, mem, link1)
	if len(pdf1) == 0 {
		t.Fatal("empty pdf1")
	}

	// 6. Student passes 1A -> unlocks 2A -> enrolls in 2A -> admin marks paid FIRST -> student signs -> auto-activates!
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1A2+"/enrollments/"+student, f.editorTok, map[string]any{"examResult": "passed"}); res.Code != http.StatusOK {
		t.Fatalf("pass 1A: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1BID+"/enroll", stok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll 2A: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1BID+"/enrollments/"+student, f.editorTok, map[string]any{"markPaid": true}); res.Code != http.StatusOK {
		t.Fatalf("markPaid 2A: %d %s", res.Code, res.Body)
	}
	me = getTrainingMe(t, e, stok)
	if me.Enrollments[0].ClassID != f.class1BID || me.Enrollments[0].EnrollmentStatus != "pending" || me.Enrollments[0].PaidAt == nil {
		t.Fatalf("2A paid before sign should stay pending: %+v", me.Enrollments[0])
	}
	// Student cannot self-cancel a pending enrollment once paid.
	if res := e.Do(t, "DELETE", "/v1/training/classes/"+f.class1BID+"/enroll", stok, nil); res.Code != http.StatusConflict {
		t.Fatalf("cancel paid pending: want 409, got %d %s", res.Code, res.Body)
	}

	c2 := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if c2.Status != "ready" || c2.Contract == nil {
		t.Fatalf("2A contract should be ready: %+v", c2)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c2.Contract.Version, c2.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign 2A: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	me = getTrainingMe(t, e, stok)
	if me.Enrollments[0].EnrollmentStatus != "active" || me.Enrollments[0].ContractStatus != "signed" {
		t.Fatalf("2A should auto-activate when signed after payment: %+v", me.Enrollments[0])
	}

	// 7. Blast-radius proof: 2 live contracts on same student -> staff list does NOT crash (PG 21000) & both PDFs serve!
	if res := e.Do(t, "GET", "/admin/v1/students", f.editorTok, nil); res.Code != http.StatusOK {
		t.Fatalf("GET /admin/v1/students with 2 live contracts: %d %s", res.Code, res.Body)
	}
	link2 := signedURL(t, e, "/v1/contract?classId="+f.class1BID, stok)
	_, pdf2 := open(t, e, mem, link2)
	_, pdf1Again := open(t, e, mem, link1)
	if len(pdf2) == 0 || len(pdf1Again) == 0 {
		t.Fatal("expected both live contract PDFs to remain accessible")
	}
}

func TestMinorTrainingContractGuardianAndVoid(t *testing.T) {
	e := testutil.Open(t)
	f := setupTrainingFixture(t, e)

	student, _ := e.SeedStudent(t, "Ану", "Болд")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, student) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		student, time.Now().AddDate(-16, 0, 0), f.course1ID)
	stok := e.Token(t, student)

	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, student)
	gtok := e.Token(t, guardian)

	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", stok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+student, f.editorTok, map[string]any{"markPaid": true}); res.Code != http.StatusOK {
		t.Fatalf("markPaid: %d %s", res.Code, res.Body)
	}

	// Minor signs -> pending_guardian; enrollment remains pending until guardian co-signs.
	c := decode(t, e.Do(t, "GET", "/v1/contract", stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("minor sign: %d %s", res.Code, res.Body)
	}
	me := getTrainingMe(t, e, stok)
	if me.Enrollments[0].EnrollmentStatus != "pending" || me.Enrollments[0].ContractStatus != "pending_guardian" || me.Enrollments[0].ContractSignedAt != nil {
		t.Fatalf("minor signed without guardian should stay pending_guardian: %+v", me.Enrollments[0])
	}

	// Guardian reads & co-signs -> stamps contractSignedAt and auto-activates!
	gpath := "/v1/guardian/children/" + student + "/contract"
	gc := decode(t, e.Do(t, "GET", gpath, gtok, nil))
	if gc.Status != "ready" || !gc.GuardianRequired || gc.Contract == nil {
		t.Fatalf("guardian state: %+v", gc)
	}
	if res := e.Do(t, "POST", gpath+"/sign", gtok, signBody(gc.Contract.Version, gc.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("guardian sign: %d %s", res.Code, res.Body)
	}
	me = getTrainingMe(t, e, stok)
	if me.Enrollments[0].EnrollmentStatus != "active" || me.Enrollments[0].ContractStatus != "signed" || me.Enrollments[0].ContractSignedAt == nil {
		t.Fatalf("guardian co-sign should auto-activate paid enrollment: %+v", me.Enrollments[0])
	}
	// Both pushes open this class's training contract, not the service contract.
	for account, route := range map[string]string{
		guardian: "/guardian/contract/" + student + "?classId=" + f.class1AID,
		student:  "/contract?classId=" + f.class1AID,
	} {
		var n int
		if err := e.Pool.QueryRow(context.Background(), `select count(*) from app.notifications where account_id = $1 and data->>'route' = $2`,
			account, route).Scan(&n); err != nil || n != 1 {
			t.Fatalf("push to %s with route %s: %d (%v)", account, route, n, err)
		}
	}

	// Unpaid pending cancellation voids signed contract cleanly so re-enrolling starts fresh.
	student2, _ := e.SeedStudent(t, "Сод", "Бат")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, student2) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		student2, time.Now().AddDate(-20, 0, 0), f.course1ID)
	s2tok := e.Token(t, student2)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", s2tok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll s2: %d %s", res.Code, res.Body)
	}
	cs2 := decode(t, e.Do(t, "GET", "/v1/contract", s2tok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", s2tok, signBody(cs2.Contract.Version, cs2.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign s2: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "DELETE", "/v1/training/classes/"+f.class1A2+"/enroll", s2tok, nil); res.Code != http.StatusNoContent {
		t.Fatalf("cancel s2: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", s2tok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("re-enroll s2: %d %s", res.Code, res.Body)
	}
	cs2Again := decode(t, e.Do(t, "GET", "/v1/contract", s2tok, nil))
	if cs2Again.Status != "ready" {
		t.Fatalf("re-enrolled after cancel should offer fresh ready contract, got %+v", cs2Again)
	}

	// Admin voiding a pending training contract by ?classId= clears its contractSignedAt without touching other classes.
	if res := e.Do(t, "POST", "/v1/contract/sign", s2tok, signBody(cs2Again.Contract.Version, cs2Again.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign s2 again: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student2+"/contract/void?classId="+f.class1A2, f.editorTok, nil); res.Code != http.StatusNoContent {
		t.Fatalf("admin void training contract: %d %s", res.Code, res.Body)
	}
	meS2 := getTrainingMe(t, e, s2tok)
	if meS2.Enrollments[0].ContractSignedAt != nil || meS2.Enrollments[0].ContractStatus != "unsigned" {
		t.Fatalf("voided pending training contract should clear contractSignedAt: %+v", meS2.Enrollments[0])
	}

	// A higher-ed student can hold both a live deal contract (training_class_id IS NULL) and a live training contract (?classId=).
	higher, _ := e.SeedStudent(t, "Номин", "Сүх")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, higher) })
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		higher, time.Now().AddDate(-20, 0, 0), f.course1ID)
	e.AddStudentProgram(t, higher, "higher")
	htok := e.Token(t, higher)
	hd := decode(t, e.Do(t, "GET", "/v1/contract", htok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign", htok, signBody(hd.Contract.Version, hd.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign deal contract: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", htok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("higher enroll in training: %d %s", res.Code, res.Body)
	}
	ht := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1A2, htok, nil))
	if ht.Status != "ready" || ht.Contract == nil || ht.Contract.Version != contracts.TrainingTemplateVersion {
		t.Fatalf("higher training contract: %+v", ht)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1A2, htok, signBody(ht.Contract.Version, ht.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign higher training contract: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "GET", "/admin/v1/students", f.editorTok, nil); res.Code != http.StatusOK {
		t.Fatalf("GET /admin/v1/students with deal+training contracts: %d %s", res.Code, res.Body)
	}

	// Honest activation override: activating without markContracted/markPaid leaves contractStatus='unsigned'
	// and paidAt=nil, and lets the early-activated student still read & sign their real contract in-app.
	earlyStu, _ := e.SeedStudent(t, "Эрхэм", "Баатар")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, earlyStu) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		earlyStu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	etok := e.Token(t, earlyStu)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", etok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("early enroll: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1A2+"/enrollments/"+earlyStu, f.editorTok, map[string]any{"status": "active"}); res.Code != http.StatusOK {
		t.Fatalf("honest activate: %d %s", res.Code, res.Body)
	}
	earlyMe := getTrainingMe(t, e, etok)
	if earlyMe.Enrollments[0].EnrollmentStatus != "active" ||
		earlyMe.Enrollments[0].ContractStatus != "unsigned" ||
		earlyMe.Enrollments[0].ContractSignedAt != nil ||
		earlyMe.Enrollments[0].PaidAt != nil {
		t.Fatalf("honest activate must keep contract unsigned & unpaid: %+v", earlyMe.Enrollments[0])
	}
	earlyContract := decode(t, e.Do(t, "GET", "/v1/contract", etok, nil))
	if earlyContract.Status != "ready" || earlyContract.Contract == nil || earlyContract.Contract.Version != contracts.TrainingTemplateVersion {
		t.Fatalf("early-activated unsigned student should still get ready contract: %+v", earlyContract)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", etok, signBody(earlyContract.Contract.Version, earlyContract.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign after early activate: %d %s", res.Code, res.Body)
	}
	runJobs(t, e)
	earlyMe = getTrainingMe(t, e, etok)
	if earlyMe.Enrollments[0].ContractStatus != "signed" || earlyMe.Enrollments[0].ContractSignedAt == nil || earlyMe.Enrollments[0].PaidAt != nil {
		t.Fatalf("signing after early activate should stamp contractSignedAt without faking paidAt: %+v", earlyMe.Enrollments[0])
	}

	// Direct admin enroll as active also leaves paidAt and contractSignedAt null.
	directStu, _ := e.SeedStudent(t, "Дөлгөөн", "Ган")
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		directStu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	dtok := e.Token(t, directStu)
	if res := e.Do(t, "POST", "/admin/v1/training/classes/"+f.class1A2+"/enrollments", f.editorTok, map[string]any{
		"studentId": directStu, "status": "active",
	}); res.Code != http.StatusCreated {
		t.Fatalf("direct enroll active: %d %s", res.Code, res.Body)
	}
	directMe := getTrainingMe(t, e, dtok)
	if directMe.Enrollments[0].EnrollmentStatus != "active" ||
		directMe.Enrollments[0].ContractStatus != "unsigned" ||
		directMe.Enrollments[0].ContractSignedAt != nil ||
		directMe.Enrollments[0].PaidAt != nil {
		t.Fatalf("direct active enroll must not fabricate contract/payment: %+v", directMe.Enrollments[0])
	}
}

func TestTrainingContractReviewRegressions(t *testing.T) {
	e := testutil.Open(t)
	ctx := context.Background()
	f := setupTrainingFixture(t, e)

	// 1. Voiding an active student's training contract clears contractSignedAt and lets them re-sign cleanly.
	stu, _ := e.SeedStudent(t, "Идэвхтэй", "Оюун")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, stu) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		stu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	stok := e.Token(t, stu)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", stok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll active void test: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+stu, f.editorTok, map[string]any{"markPaid": true}); res.Code != http.StatusOK {
		t.Fatalf("markPaid: %d %s", res.Code, res.Body)
	}
	c := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1AID, stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1AID, stok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("initial sign: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+stu+"/contract/void?classId="+f.class1AID, f.editorTok, nil); res.Code != http.StatusNoContent {
		t.Fatalf("void active training contract: %d %s", res.Code, res.Body)
	}
	me := getTrainingMe(t, e, stok)
	if me.Enrollments[0].EnrollmentStatus != "active" || me.Enrollments[0].ContractSignedAt != nil || me.Enrollments[0].ContractStatus != "unsigned" {
		t.Fatalf("voided active contract should reset contractStatus=unsigned & contractSignedAt=nil: %+v", me.Enrollments[0])
	}
	cRe := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1AID, stok, nil))
	if cRe.Status != "ready" || cRe.Contract == nil {
		t.Fatalf("voided active student should receive ready contract to re-sign: %+v", cRe)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1AID, stok, signBody(cRe.Contract.Version, cRe.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("re-sign after active void: %d %s", res.Code, res.Body)
	}
	me = getTrainingMe(t, e, stok)
	if me.Enrollments[0].ContractStatus != "signed" || me.Enrollments[0].ContractSignedAt == nil {
		t.Fatalf("re-sign should restore signed status: %+v", me.Enrollments[0])
	}

	// 2. Under-18 higher student in a training class surfaces their pending_guardian contract even without ?classId=.
	hMinor, _ := e.SeedStudent(t, "Сувд", "Эрдэнэ")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, hMinor) })
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		hMinor, time.Now().AddDate(-16, 0, 0), f.course1ID)
	e.AddStudentProgram(t, hMinor, "higher")
	hmTok := e.Token(t, hMinor)
	guardian, _ := e.SeedGuardian(t)
	e.LinkGuardian(t, guardian, hMinor)
	gtok := e.Token(t, guardian)

	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", hmTok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll higher minor: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1A2+"/enrollments/"+hMinor, f.editorTok, map[string]any{"markPaid": true}); res.Code != http.StatusOK {
		t.Fatalf("markPaid higher minor: %d %s", res.Code, res.Body)
	}
	hmc := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1A2, hmTok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1A2, hmTok, signBody(hmc.Contract.Version, hmc.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign higher minor training: %d %s", res.Code, res.Body)
	}
	gNoClass := decode(t, e.Do(t, "GET", "/v1/guardian/children/"+hMinor+"/contract", gtok, nil))
	if gNoClass.Status != "ready" || !gNoClass.GuardianRequired || gNoClass.ClassID == nil || *gNoClass.ClassID != f.class1A2 {
		t.Fatalf("guardian lookup without classId should surface higher minor training contract: %+v", gNoClass)
	}
	if res := e.Do(t, "POST", "/v1/guardian/children/"+hMinor+"/contract/sign?classId="+f.class1A2, gtok, signBody(gNoClass.Contract.Version, gNoClass.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("guardian co-sign higher minor training: %d %s", res.Code, res.Body)
	}
	hmMe := getTrainingMe(t, e, hmTok)
	if hmMe.Enrollments[0].EnrollmentStatus != "active" || hmMe.Enrollments[0].ContractStatus != "signed" {
		t.Fatalf("higher minor guardian co-sign should activate & mark signed: %+v", hmMe.Enrollments[0])
	}

	// 3. Cancelling a class voids pending signed contracts AND records contract.void audit rows.
	// 4. Attempting to sign after cancelling a pending enrollment returns 422 not_ready and leaves no live contract row.
	clsCancelRes := e.Do(t, "POST", "/admin/v1/training/courses/"+f.course1ID+"/classes", f.editorTok, map[string]any{
		"name": "Cancel-Void-Class", "seats": 10, "status": "open",
	})
	if clsCancelRes.Code != http.StatusCreated {
		t.Fatalf("create cancel class: %d %s", clsCancelRes.Code, clsCancelRes.Body)
	}
	var cancelCls struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(clsCancelRes.Body.Bytes(), &cancelCls); err != nil {
		t.Fatalf("decode cancel class: %v", err)
	}
	t.Cleanup(func() {
		e.Exec(t, `delete from app.student_contracts where training_class_id = $1`, cancelCls.ID)
		e.Exec(t, `delete from app.enrollments where class_id = $1`, cancelCls.ID)
		e.Exec(t, `delete from app.course_classes where id = $1`, cancelCls.ID)
	})
	sSignedCancel, _ := e.SeedStudent(t, "Цуцлах", "Бат")
	sRaceCancel, _ := e.SeedStudent(t, "Уралдаан", "Болд")
	t.Cleanup(func() {
		e.Exec(t, `delete from app.student_contracts where student_id in ($1, $2)`, sSignedCancel, sRaceCancel)
	})
	for _, sid := range []string{sSignedCancel, sRaceCancel} {
		e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
			sid, time.Now().AddDate(-20, 0, 0), f.course1ID)
	}
	tokSC := e.Token(t, sSignedCancel)
	tokRC := e.Token(t, sRaceCancel)

	if res := e.Do(t, "POST", "/v1/training/classes/"+cancelCls.ID+"/enroll", tokSC, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll sSignedCancel: %d %s", res.Code, res.Body)
	}
	csc := decode(t, e.Do(t, "GET", "/v1/contract?classId="+cancelCls.ID, tokSC, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+cancelCls.ID, tokSC, signBody(csc.Contract.Version, csc.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign sSignedCancel: %d %s", res.Code, res.Body)
	}
	var signedContractID string
	if err := e.Pool.QueryRow(ctx, `select id from app.student_contracts where student_id = $1 and training_class_id = $2 and voided_at is null`, sSignedCancel, cancelCls.ID).Scan(&signedContractID); err != nil {
		t.Fatalf("find live signed contract: %v", err)
	}

	// Simulate reading the draft before the pending enrollment is cancelled, then attempting to sign afterward.
	if res := e.Do(t, "POST", "/v1/training/classes/"+cancelCls.ID+"/enroll", tokRC, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll sRaceCancel: %d %s", res.Code, res.Body)
	}
	crc := decode(t, e.Do(t, "GET", "/v1/contract?classId="+cancelCls.ID, tokRC, nil))
	if res := e.Do(t, "DELETE", "/v1/training/classes/"+cancelCls.ID+"/enroll", tokRC, nil); res.Code != http.StatusNoContent {
		t.Fatalf("cancel sRaceCancel: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+cancelCls.ID, tokRC, signBody(crc.Contract.Version, crc.Contract.Hash)); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sign after pending cancel should return 422 not_ready, got %d (%s)", res.Code, res.Body.String())
	}
	var liveRC int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.student_contracts where student_id = $1 and voided_at is null`, sRaceCancel).Scan(&liveRC); err != nil {
		t.Fatalf("check live contract count: %v", err)
	}
	if liveRC != 0 {
		t.Fatalf("expected 0 live contracts for cancelled enrollment, got %d", liveRC)
	}

	// Now cancel the class and verify sSignedCancel's contract is voided AND audited.
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+cancelCls.ID, f.editorTok, map[string]any{"status": "cancelled"}); res.Code != http.StatusOK {
		t.Fatalf("cancel class: %d %s", res.Code, res.Body)
	}
	var voidedAt *time.Time
	if err := e.Pool.QueryRow(ctx, `select voided_at from app.student_contracts where id = $1`, signedContractID).Scan(&voidedAt); err != nil {
		t.Fatalf("check voided contract: %v", err)
	}
	if voidedAt == nil {
		t.Fatalf("cancelling class should void pending signed contract %s", signedContractID)
	}
	var auditCount int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.audit_log where action = 'contract.void' and target = $1`, signedContractID).Scan(&auditCount); err != nil {
		t.Fatalf("check contract.void audit log: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("expected 1 contract.void audit log row for %s, got %d", signedContractID, auditCount)
	}

	// 5. Voiding a transferred student's contract via target classId clears the active class's contractSignedAt so they can re-sign.
	txStu, _ := e.SeedStudent(t, "Шилжсэн", "Эрдэнэ")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, txStu) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		txStu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	txTok := e.Token(t, txStu)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", txTok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll transfer void stu: %d %s", res.Code, res.Body)
	}
	txC := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1AID, txTok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1AID, txTok, signBody(txC.Contract.Version, txC.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign class1A before transfer: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+txStu, f.editorTok, map[string]any{"markPaid": true}); res.Code != http.StatusOK {
		t.Fatalf("markPaid class1A before transfer: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/training/classes/"+f.class1AID+"/enrollments/"+txStu+"/transfer", f.editorTok, map[string]any{"targetClassId": f.class1A2}); res.Code != http.StatusOK {
		t.Fatalf("transfer class1A -> class1A2: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+txStu+"/contract/void?classId="+f.class1A2, f.editorTok, nil); res.Code != http.StatusNoContent {
		t.Fatalf("void transferred contract via target classId: %d %s", res.Code, res.Body)
	}
	txMe := getTrainingMe(t, e, txTok)
	var targetRow *struct {
		ClassID          string  `json:"classId"`
		EnrollmentStatus string  `json:"enrollmentStatus"`
		ContractStatus   string  `json:"contractStatus"`
		PaidAt           *string `json:"paidAt"`
		ContractSignedAt *string `json:"contractSignedAt"`
		ClassStatus      string  `json:"classStatus"`
		StartsOn         *string `json:"startsOn"`
	}
	for i := range txMe.Enrollments {
		if txMe.Enrollments[i].ClassID == f.class1A2 {
			targetRow = &txMe.Enrollments[i]
		}
	}
	if targetRow == nil || targetRow.EnrollmentStatus != "active" || targetRow.ContractStatus != "unsigned" || targetRow.ContractSignedAt != nil {
		t.Fatalf("void after transfer should clear active target class contractSignedAt: %+v", txMe.Enrollments)
	}
	txCRe := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1A2, txTok, nil))
	if txCRe.Status != "ready" || txCRe.Contract == nil {
		t.Fatalf("transferred student after void should get ready contract on target class: %+v", txCRe)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1A2, txTok, signBody(txCRe.Contract.Version, txCRe.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("re-sign on target class after void: %d %s", res.Code, res.Body)
	}
	txMe = getTrainingMe(t, e, txTok)
	if txMe.Enrollments[0].ClassID != f.class1A2 || txMe.Enrollments[0].ContractStatus != "signed" || txMe.Enrollments[0].ContractSignedAt == nil {
		t.Fatalf("re-sign on target class should restore signed status: %+v", txMe.Enrollments)
	}

	// 6. Training contracts for higher/language students must not leak their study-abroad bitrix_deal_id.
	dealStu, _ := e.SeedStudent(t, "Сургалт", "Виз")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, dealStu) })
	e.Exec(t, `update app.students set group_id = 'higher', bitrix_deal_id = 77777, birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		dealStu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	e.AddStudentProgram(t, dealStu, "higher")
	dealTok := e.Token(t, dealStu)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1A2+"/enroll", dealTok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll higher deal student: %d %s", res.Code, res.Body)
	}
	dealTr := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1A2, dealTok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1A2, dealTok, signBody(dealTr.Contract.Version, dealTr.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign training contract for higher deal student: %d %s", res.Code, res.Body)
	}
	var leakedDealID *int64
	if err := e.Pool.QueryRow(ctx, `select bitrix_deal_id from app.student_contracts where student_id = $1 and training_class_id = $2 and voided_at is null`, dealStu, f.class1A2).Scan(&leakedDealID); err != nil {
		t.Fatalf("read bitrix_deal_id on training contract: %v", err)
	}
	if leakedDealID != nil {
		t.Fatalf("training contract must have null bitrix_deal_id, got %d", *leakedDealID)
	}
}

func TestAdminVoidTrainingContractRBAC(t *testing.T) {
	e := testutil.Open(t)
	f := setupTrainingFixture(t, e)

	seedStaffRole := func(role auth.StaffRole, dashRole string, teams []string) string {
		t.Helper()
		id, _ := e.SeedStaff(t, role)
		e.Exec(t, `update app.staff_members set dashboard_role = $2, teams = $3, active = true where account_id = $1`, id, dashRole, teams)
		return e.Token(t, id)
	}
	tokSurgaltMgr := seedStaffRole(auth.RoleConsultant, "manager", []string{"surgalt"})
	tokDashAdmin := seedStaffRole(auth.RoleConsultant, "admin", []string{"d2mn"})
	tokSurgaltTeacher := seedStaffRole(auth.RoleConsultant, "staff", []string{"surgalt"})
	tokOtherMgr := seedStaffRole(auth.RoleConsultant, "manager", []string{"d2mn"})
	tokViewer := seedStaffRole(auth.RoleViewer, "manager", []string{"surgalt"})

	// Seed a signed training contract.
	stu, _ := e.SeedStudent(t, "Войд", "Тест")
	t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, stu) })
	e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
		stu, time.Now().AddDate(-20, 0, 0), f.course1ID)
	stok := e.Token(t, stu)
	if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", stok, map[string]any{}); res.Code != http.StatusCreated {
		t.Fatalf("enroll: %d %s", res.Code, res.Body)
	}
	tr := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1AID, stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1AID, stok, signBody(tr.Contract.Version, tr.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign training: %d %s", res.Code, res.Body)
	}

	// Teacher, non-surgalt manager, and viewer (even with dashboard_role=manager) -> 403.
	for name, tok := range map[string]string{
		"surgalt teacher": tokSurgaltTeacher,
		"other manager":   tokOtherMgr,
		"viewer":          tokViewer,
	} {
		if res := e.Do(t, "POST", "/admin/v1/students/"+stu+"/contract/void?classId="+f.class1AID+"&scope=training", tok, nil); res.Code != http.StatusForbidden {
			t.Fatalf("%s void training contract: want 403, got %d (%s)", name, res.Code, res.Body)
		}
	}

	// Surgalt manager and dashboard_role=admin consultant CANNOT void a study-abroad deal contract -> 403.
	dealStu, _ := e.SeedStudent(t, "Дил", "Войд")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, dealStu, time.Now().AddDate(-20, 0, 0))
	e.AddStudentProgram(t, dealStu, "higher")
	for name, tok := range map[string]string{
		"surgalt manager":      tokSurgaltMgr,
		"dashboard admin role": tokDashAdmin,
	} {
		if res := e.Do(t, "POST", "/admin/v1/students/"+dealStu+"/contract/void?scope=deal", tok, nil); res.Code != http.StatusForbidden {
			t.Fatalf("%s void deal contract: want 403, got %d (%s)", name, res.Code, res.Body)
		}
	}

	// Surgalt manager CAN void a training contract -> 204.
	if res := e.Do(t, "POST", "/admin/v1/students/"+stu+"/contract/void?classId="+f.class1AID+"&scope=training", tokSurgaltMgr, nil); res.Code != http.StatusNoContent {
		t.Fatalf("surgalt manager void training contract: want 204, got %d (%s)", res.Code, res.Body)
	}

	// Re-sign and confirm consultant with dashboard_role=admin CAN also void a training contract -> 204.
	tr2 := decode(t, e.Do(t, "GET", "/v1/contract?classId="+f.class1AID, stok, nil))
	if res := e.Do(t, "POST", "/v1/contract/sign?classId="+f.class1AID, stok, signBody(tr2.Contract.Version, tr2.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("re-sign training: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+stu+"/contract/void?classId="+f.class1AID+"&scope=training", tokDashAdmin, nil); res.Code != http.StatusNoContent {
		t.Fatalf("dashboard_role=admin void training contract: want 204, got %d (%s)", res.Code, res.Body)
	}
}

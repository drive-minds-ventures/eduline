package contracts_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type trainingContract struct {
	Status          string `json:"status"`
	Needs           string `json:"needs"`
	TrainingDetails *struct {
		RegistrationNo string `json:"registrationNo"`
		ParentPhone    string `json:"parentPhone"`
	} `json:"trainingDetails"`
	Contract *struct {
		Version  string              `json:"version"`
		Draft    bool                `json:"draft"`
		Hash     string              `json:"hash"`
		Sections []contracts.Section `json:"sections"`
	} `json:"contract"`
	Payment *struct {
		Amount float64 `json:"amount"`
		Note   string  `json:"note"`
	} `json:"payment"`
}

func (c trainingContract) text() string {
	var b strings.Builder
	for _, s := range c.Contract.Sections {
		b.WriteString(strings.Join(s.Paragraphs, "\n") + "\n")
	}
	return b.String()
}

// A real student in a class with a monthly fee signs the company's contract, once we have their register number and a
// parent's phone. An app that can't ask for them, and a class without a fee, still have the draft.
func TestTrainingContractDetails(t *testing.T) {
	fb := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(fb.Close)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.CRMTokenKey = base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	})
	e.Deps.Storage = storage.NewMemory()
	f := setupTrainingFixture(t, e)
	ctx := context.Background()

	get := func(tok, query string) trainingContract {
		t.Helper()
		res := e.Do(t, "GET", "/v1/contract"+query, tok, nil)
		var out trainingContract
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || res.Code != http.StatusOK || out.Contract == nil {
			t.Fatalf("GET contract%s: %d %s (%v)", query, res.Code, res.Body, err)
		}
		return out
	}
	enrolled := func(first, last string) (id, tok string) {
		t.Helper()
		id, _ = e.SeedStudent(t, first, last)
		t.Cleanup(func() { e.Exec(t, `delete from app.student_contracts where student_id = $1`, id) })
		e.Exec(t, `update app.students set group_id = 'academy', birth_date = $2, eligible_course_id = $3, eligibility_source = 'assessment' where account_id = $1`,
			id, time.Now().AddDate(-20, 0, 0), f.course1ID)
		tok = e.Token(t, id)
		if res := e.Do(t, "POST", "/v1/training/classes/"+f.class1AID+"/enroll", tok, map[string]any{}); res.Code != http.StatusCreated {
			t.Fatalf("enroll: %d %s", res.Code, res.Body)
		}
		return id, tok
	}
	student, tok := enrolled("Тэмүүлэн", "Бат")

	// No fee on the class yet: the contract names it, so there is none to sign.
	if res := e.Do(t, "GET", "/v1/contract?details=1", tok, nil); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"status":"not_ready"`) {
		t.Fatalf("class without a fee: %d %s", res.Code, res.Body)
	}
	for _, bad := range []int{0, 330, -5} {
		if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID, f.editorTok, map[string]any{"monthlyFee": bad}); res.Code != http.StatusBadRequest {
			t.Fatalf("fee %d: %d", bad, res.Code)
		}
	}
	if res := e.Do(t, "PATCH", "/admin/v1/training/classes/"+f.class1AID, f.editorTok, map[string]any{"monthlyFee": 330000}); res.Code != http.StatusOK {
		t.Fatalf("set the fee: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "GET", "/admin/v1/training/classes/"+f.class1AID, f.editorTok, nil); !strings.Contains(res.Body.String(), `"monthlyFee":330000`) {
		t.Fatalf("the class doesn't say its fee: %s", res.Body)
	}

	// An app from before this can't ask: the same contract with dotted lines, and it can be signed.
	if c := get(tok, ""); c.Contract.Version != contracts.TrainingBlanksVersion || c.Contract.Draft || c.Needs != "" || c.TrainingDetails != nil ||
		!strings.Contains(c.text(), "Регистрийн дугаар : ………") || !strings.Contains(c.text(), "330,000") || !strings.Contains(c.text(), "Чингэлтэй дүүрэг, 1-р хороо Дельта төв 2 давхар") {
		t.Fatalf("older app: %+v", c)
	}
	old, oldTok := enrolled("Хуучин", "Апп")
	if c := get(oldTok, ""); true {
		if res := e.Do(t, "POST", "/v1/contract/sign", oldTok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
			t.Fatalf("older app signs %s: %d %s", old, res.Code, res.Body)
		}
	}

	c := get(tok, "?details=1")
	if c.Contract.Version != contracts.TrainingTemplateVersion || c.Contract.Draft || c.Needs != "training_details" || c.TrainingDetails == nil || c.TrainingDetails.RegistrationNo != "" {
		t.Fatalf("details missing: %+v", c)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "training_details_required") {
		t.Fatalf("signing without the details: %d %s", res.Code, res.Body)
	}

	for _, bad := range []map[string]any{
		{"registrationNo": "УБ9911", "parentPhone": "99112233"}, {"registrationNo": "УБ99112233", "parentPhone": "12"}, {"registrationNo": "УБ99112233", "parentPhone": " "},
	} {
		if res := e.Do(t, "PUT", "/v1/contract/training-details", tok, bad); res.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%v: want 422, got %d %s", bad, res.Code, res.Body)
		}
	}
	if res := e.Do(t, "PUT", "/v1/contract/training-details", tok, map[string]any{"registrationNo": "уб 99112233", "parentPhone": "99887766"}); res.Code != http.StatusNoContent {
		t.Fatalf("save details: %d %s", res.Code, res.Body)
	}
	c = get(tok, "?details=1")
	text := c.text()
	if c.Needs != "" || c.TrainingDetails.RegistrationNo != "УБ99112233" {
		t.Fatalf("details given: %+v", c)
	}
	for _, want := range []string{"УБ99112233", "330,000", "99887766", "1A-Орой", "СТ-", "Салбар 1", "2027.01.10"} {
		if !strings.Contains(text, want) {
			t.Errorf("the contract doesn't say %q", want)
		}
	}
	for _, made := range []string{"ТЕСТ", "test", "Тест", "12-р анги", "{", "………"} { // contractdoc.Sample's values, and gaps
		if strings.Contains(text, made) {
			t.Errorf("the contract says %q", made)
		}
	}

	// The register number is kept sealed, and the consultant gets the form to check.
	var answers, status string
	if err := e.Pool.QueryRow(ctx, `select answers::text, status from app.advisor_forms where student_id = $1 and form_key = 'contract_academy'`, student).Scan(&answers, &status); err != nil {
		t.Fatal(err)
	}
	if status != "submitted" || strings.Contains(answers, "99112233") || !strings.Contains(answers, "99887766") || !strings.Contains(answers, "Бат") {
		t.Fatalf("form: %s %s", status, answers)
	}

	// Sent back by the consultant: the student checks the two again before signing.
	e.Exec(t, `update app.advisor_forms set status = 'correction' where student_id = $1`, student)
	if c := get(tok, "?details=1"); c.Needs != "training_details" || c.TrainingDetails.RegistrationNo != "УБ99112233" {
		t.Fatalf("sent back: %+v", c)
	}
	if res := e.Do(t, "PUT", "/v1/contract/training-details", tok, map[string]any{"registrationNo": "УБ99112234", "parentPhone": "99887766"}); res.Code != http.StatusNoContent {
		t.Fatalf("save details again: %d %s", res.Code, res.Body)
	}

	// With both known an older app has the company's contract too, the same text.
	c = get(tok, "")
	if c.Contract.Hash != get(tok, "?details=1").Contract.Hash || !strings.Contains(c.text(), "УБ99112234") {
		t.Fatalf("older app, details known: %s", c.Contract.Version)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(c.Contract.Version, c.Contract.Hash)); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	var payload string
	if err := e.Pool.QueryRow(ctx, `select payload::text from app.jobs where kind = 'contract.finalize' order by id desc limit 1`).Scan(&payload); err != nil || strings.Contains(payload, "УБ9911") || !strings.Contains(payload, "99887766") {
		t.Fatalf("the queue must not hold the register number: %v", err)
	}
	runJobs(t, e)
	if c := get(tok, ""); c.Status != "signed" || c.Payment == nil || c.Payment.Amount != 330000 {
		t.Fatalf("signed: %s %+v", c.Status, c.Payment)
	}
	// The note names the number the signed contract prints, not the deal's.
	var number string
	if err := e.Pool.QueryRow(ctx, `select 'СТ-' || contract_no from app.enrollments where student_id = $1`, student).Scan(&number); err != nil {
		t.Fatal(err)
	}
	if note := get(tok, "").Payment.Note; !strings.Contains(text, number) || !strings.HasPrefix(note, "20") || !strings.HasSuffix(note, "/"+number+" Бат Тэмүүлэн") {
		t.Fatalf("payment note %q, want the contract's number %s", note, number)
	}
	if res := e.Do(t, "PUT", "/v1/contract/training-details", tok, map[string]any{"registrationNo": "УБ99112235", "parentPhone": "99887766"}); res.Code != http.StatusConflict {
		t.Fatalf("details after signing: %d %s", res.Code, res.Body)
	}

	// Asked once: the anket's register number and the invited parent's phone are used.
	other, otok := enrolled("Ану", "Дорж")
	e.Exec(t, `insert into app.advisor_forms (student_id, form_key, answers, status) values ($1, 'admission_personal', '{"registrationNo":["УК01234567"]}', 'draft')`, other)
	e.Exec(t, `insert into app.guardian_links (student_id, relation, full_name, phone, status) values ($1, 'mother', 'Ээж', '+976 88001122', 'invited')`, other)
	if c := get(otok, "?details=1"); c.Needs != "" || c.TrainingDetails.RegistrationNo != "УК01234567" || !strings.Contains(c.text(), "+976 88001122") {
		t.Fatalf("known already: needs %q %+v", c.Needs, c.TrainingDetails)
	}
}

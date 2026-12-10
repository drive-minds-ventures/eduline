package contracts_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type state struct {
	Status           string `json:"status"`
	GuardianRequired bool   `json:"guardianRequired"`
	Contract         *struct {
		Version  string `json:"version"`
		Draft    bool   `json:"draft"`
		Hash     string `json:"hash"`
		Title    string `json:"title"`
		Sections []struct {
			Heading    string   `json:"heading"`
			Paragraphs []string `json:"paragraphs"`
		} `json:"sections"`
	} `json:"contract"`
	Signature *struct {
		SignerName string `json:"signerName"`
	} `json:"signature"`
}

func decode(t *testing.T, res *httptest.ResponseRecorder) state {
	t.Helper()
	var s state
	if err := json.Unmarshal(res.Body.Bytes(), &s); err != nil {
		t.Fatalf("decode %s: %v", res.Body, err)
	}
	return s
}

func signBody(version, hash string) map[string]any {
	return map[string]any{
		"version": version, "hash": hash, "signerName": "  Бат   Болд ", "agreed": true,
		"signature": map[string]any{"path": "M10 20 L12.5 21 L14 23 M40 8 L41 9", "width": 320, "height": 160},
	}
}

// Without Bitrix24 (tests, local dev) the contract is always open.
func TestSignContract(t *testing.T) {
	e := testutil.Open(t)
	student, _ := e.SeedStudent(t, "Болд", "Бат")
	e.Exec(t, `update app.students set group_id = 'higher', birth_date = $2 where account_id = $1`, student, time.Now().AddDate(-17, 0, 0))
	tok := e.Token(t, student)

	res := e.Do(t, "GET", "/v1/contract", tok, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("get: %d %s", res.Code, res.Body)
	}
	got := decode(t, res)
	if got.Status != "ready" || got.Contract == nil || !got.GuardianRequired || got.Contract.Version != contracts.TemplateVersion {
		t.Fatalf("want a ready contract for a minor, got %+v", got)
	}
	if !strings.Contains(got.Contract.Sections[0].Paragraphs[2], "Бат Болд") {
		t.Fatalf("the student's name should be in the parties section: %q", got.Contract.Sections[0].Paragraphs[2])
	}

	// A hash of some other text is refused: the student must sign what they read.
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, "deadbeef")); res.Code != http.StatusConflict {
		t.Fatalf("stale hash: want 409, got %d %s", res.Code, res.Body)
	}
	// No drawing, no signature.
	bad := signBody(contracts.TemplateVersion, got.Contract.Hash)
	bad["signature"] = map[string]any{"path": `M0 0"/><script>`, "width": 320, "height": 160}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, bad); res.Code != http.StatusBadRequest {
		t.Fatalf("bad path: want 400, got %d %s", res.Code, res.Body)
	}

	res = e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, got.Contract.Hash))
	if res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	if s := decode(t, res); s.Status != "signed" || s.Signature == nil || s.Signature.SignerName != "Бат Болд" {
		t.Fatalf("after sign: %+v", s)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, got.Contract.Hash)); res.Code != http.StatusConflict {
		t.Fatalf("second sign: want 409, got %d", res.Code)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "signed" || s.Contract.Hash != got.Contract.Hash {
		t.Fatalf("get after sign: %+v", s)
	}

	// Staff read the signed copy; a viewer can't void it, an editor can, and the student signs again.
	viewer, _ := e.SeedStaff(t, auth.RoleViewer)
	editor, _ := e.SeedStaff(t, auth.RoleEditor)
	res = e.Do(t, "GET", "/admin/v1/students/"+student+"/contract", e.Token(t, viewer), nil)
	var signedCopy struct {
		SignatureSVG string `json:"signatureSvg"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &signedCopy)
	if res.Code != http.StatusOK || !strings.HasPrefix(signedCopy.SignatureSVG, "<svg") {
		t.Fatalf("admin get: %d %s", res.Code, res.Body)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, viewer), nil); res.Code != http.StatusForbidden {
		t.Fatalf("viewer void: want 403, got %d", res.Code)
	}
	if res := e.Do(t, "POST", "/admin/v1/students/"+student+"/contract/void", e.Token(t, editor), nil); res.Code != http.StatusNoContent {
		t.Fatalf("void: %d %s", res.Code, res.Body)
	}
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "ready" {
		t.Fatalf("after void: want ready, got %s", s.Status)
	}
	if res := e.Do(t, "GET", "/admin/v1/students/not-a-uuid/contract", e.Token(t, viewer), nil); res.Code != http.StatusNotFound {
		t.Fatalf("bad id: want 404, got %d", res.Code)
	}
}

// With Bitrix24 the contract opens at stage 4.1 (or later) of the student's own deal.
func TestContractFollowsDealStage(t *testing.T) {
	stage := "C9:UC_2V8BP4" // 3. БҮРТГЭХ БОЛОМЖТОЙ
	fb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/crm.deal.get.json") {
			http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"ID": "530", "CONTACT_ID": "7301", "STAGE_ID": stage, "CATEGORY_ID": "9"}})
	}))
	t.Cleanup(fb.Close)
	e := testutil.Open(t, func(c *config.Config) {
		c.BitrixWebhookURL = fb.URL + "/rest/1/secret/"
		c.BitrixCacheTTL = 0
	})

	unlinked, _ := e.SeedStudent(t, "test", "unlinked")
	if s := decode(t, e.Do(t, "GET", "/v1/contract", e.Token(t, unlinked), nil)); s.Status != "not_ready" || s.Contract != nil {
		t.Fatalf("no deal: %+v", s)
	}

	// A seed-demo test account at step 5 has no deal but gets the contract.
	e.Exec(t, `update app.students set demo_journey_step = 5 where account_id = $1`, unlinked)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", e.Token(t, unlinked), nil)); s.Status != "ready" {
		t.Fatalf("demo step 5: want ready, got %s", s.Status)
	}

	student, _ := e.SeedStudent(t, "test", "contract")
	// The test database outlives a run: free the contact id an earlier run linked.
	e.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = 7301`)
	e.Exec(t, `update app.students set bitrix_contact_id = 7301, bitrix_deal_id = 530, group_id = 'higher', apply_from = 'kr' where account_id = $1`, student)
	tok := e.Token(t, student)
	if s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil)); s.Status != "not_ready" {
		t.Fatalf("stage 3: want not_ready, got %s", s.Status)
	}
	if res := e.Do(t, "POST", "/v1/contract/sign", tok, signBody(contracts.TemplateVersion, "x")); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sign before 4.1: want 422, got %d %s", res.Code, res.Body)
	}

	stage = "C9:EXECUTING" // 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ
	s := decode(t, e.Do(t, "GET", "/v1/contract", tok, nil))
	if s.Status != "ready" {
		t.Fatalf("stage 4.1: want ready, got %s", s.Status)
	}
	for _, sec := range s.Contract.Sections {
		for _, p := range sec.Paragraphs {
			if strings.Contains(p, "D-2") {
				t.Fatalf("applying from Korea: no visa wording, got %q", p)
			}
		}
	}
}

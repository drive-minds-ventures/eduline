package crmsync_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

// The student app's pages that show Bitrix24 data (application status, document box) read our copy: the same
// answer as from Bitrix24, without asking it. One student per pipeline the app serves, on the demo portal's deals.
func TestStudentPagesFromTheCopy(t *testing.T) {
	p := openPair(t)
	// Per pipeline, a deal whose student has paperwork items (the document box's checklist) and is past the first
	// stage (a consultant is shown), where there is one.
	rows, err := p.Pool.Query(context.Background(), `select distinct on (d.fields->>'categoryId') d.id, (d.fields->>'contactId')::bigint
		from app.crm_records d where d.entity_type_id = 2 and d.deleted_at is null and d.fields->>'categoryId' in ('3', '5', '7', '9')
			and coalesce(d.fields->>'contactId', '0') <> '0'
		order by d.fields->>'categoryId',
			exists (select 1 from app.crm_records i where i.entity_type_id in (1038, 1042, 1046, 1050) and i.deleted_at is null
				and i.fields->>'contactId' = d.fields->>'contactId') desc,
			d.fields->>'stageId' like '%:NEW' or d.fields->>'stageId' = 'NEW', d.id`)
	if err != nil {
		t.Fatal(err)
	}
	var deals [][2]int64
	for rows.Next() {
		var d [2]int64
		if err := rows.Scan(&d[0], &d[1]); err != nil {
			t.Fatal(err)
		}
		deals = append(deals, d)
	}
	if rows.Err() != nil || len(deals) < 3 {
		t.Fatalf("demo deals with a contact: %d, %v", len(deals), rows.Err())
	}
	var consultants, checklists, applied int
	for _, d := range deals {
		deal, contact := d[0], d[1]
		id, _ := p.SeedStudent(t, "test", "copy")
		p.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1`, contact)
		p.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3, group_id = 'higher' where account_id = $1`, id, deal, contact)
		tok := p.Token(t, id)
		for _, path := range []string{"/v1/application-status", "/v1/documents", "/v1/applications", "/v1/key-dates"} {
			want := p.live.Do(t, "GET", path, tok, nil)
			p.portal.requests()
			got := p.Do(t, "GET", path, tok, nil)
			if asked := p.portal.requests(); asked != 0 {
				t.Errorf("deal %d %s asked Bitrix24 %d times", deal, path, asked)
			}
			if want.Code != 200 || got.Code != 200 {
				t.Fatalf("deal %d %s: %d from Bitrix24, %d from the copy: %s", deal, path, want.Code, got.Code, got.Body)
			}
			if strings.Contains(got.Body.String(), `"consultant":{`) {
				consultants++
			}
			if path == "/v1/applications" && got.Body.Len() > 60 {
				applied++
			}
			if path == "/v1/documents" && !strings.Contains(got.Body.String(), `"groups":[]`) {
				checklists++
			}
			if sorted(t, want.Body.Bytes()) != sorted(t, got.Body.Bytes()) {
				t.Errorf("deal %d %s differs\nBitrix24: %.800s\ncopy:     %.800s", deal, path, want.Body, got.Body)
			}
		}
	}
	if applied == 0 {
		t.Error("want a student with school applications")
	}
	if consultants == 0 || checklists == 0 {
		t.Errorf("want a student with a consultant (%d) and one with a document checklist (%d)", consultants, checklists)
	}
}

// The contract: the deal is read from our copy, and the PDF Bitrix24 generated is kept in our storage the first
// time, so after that the student opens it without asking Bitrix24. Signing goes by our copy's deal too, and asks
// Bitrix24 only which document is its newest (a contract our app made needs no Bitrix24 at all: robots_test.go).
func TestStudentContractFromOurCopy(t *testing.T) {
	p := openPair(t)
	mem := storage.NewMemory()
	p.Deps.Storage = mem
	var deal, contact int64
	if err := p.Pool.QueryRow(context.Background(), `select id, (fields->>'contactId')::bigint from app.crm_records
		where entity_type_id = 2 and deleted_at is null and fields->>'stageId' in ('C9:EXECUTING', 'C7:EXECUTING')
			and coalesce(fields->>'contactId', '0') <> '0' order by id limit 1`).Scan(&deal, &contact); err != nil {
		t.Fatalf("a demo deal at the contract stage: %v", err)
	}
	p.Exec(t, `delete from app.contract_bitrix_documents where deal_id = $1`, deal)
	id, _ := p.SeedStudent(t, "test", "contract")
	p.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1`, contact)
	p.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3, group_id = 'higher', birth_date = '2000-01-01'
		where account_id = $1`, id, deal, contact)
	t.Cleanup(func() { p.Exec(t, `delete from app.student_contracts where student_id = $1`, id) })
	tok := p.Token(t, id)

	type contract struct {
		Status   string `json:"status"`
		Contract *struct {
			Version     string `json:"version"`
			Hash        string `json:"hash"`
			DocumentURL string `json:"documentUrl"`
		} `json:"contract"`
	}
	read := func() contract {
		t.Helper()
		res := p.Do(t, "GET", "/v1/contract", tok, nil)
		var c contract
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &c) != nil {
			t.Fatalf("contract: %d %s", res.Code, res.Body)
		}
		return c
	}
	p.portal.requests()
	first := read()
	if first.Status != "ready" || first.Contract == nil || first.Contract.Version != fmt.Sprintf("bitrix-%d", 500_000+deal) {
		t.Fatalf("want the generated contract, got %+v", first)
	}
	if asked := p.portal.requests(); asked != 3 { // the document list, the document, its PDF; not the deal
		t.Errorf("first read: want 3 requests to Bitrix24, got %d", asked)
	}
	if again := read(); again.Contract == nil || again.Contract.Hash != first.Contract.Hash {
		t.Fatalf("second read: %+v", again)
	}
	if asked := p.portal.requests(); asked != 0 {
		t.Errorf("second read asked Bitrix24 %d times", asked)
	}

	res := p.Do(t, "GET", first.Contract.DocumentURL, "", nil)
	key := strings.TrimPrefix(res.Header().Get("Location"), "memory://")
	pdf, err := mem.Get(context.Background(), key, 1<<20)
	if res.Code != http.StatusFound || err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("document link: want a redirect to our copy, got %d %q (%v)", res.Code, key, err)
	}
	if sum := sha256.Sum256(pdf); hex.EncodeToString(sum[:]) != first.Contract.Hash {
		t.Fatal("the stored PDF isn't the one whose hash the student signs")
	}
	if p.portal.requests() != 0 {
		t.Error("opening the stored PDF asked Bitrix24")
	}

	sign := map[string]any{"version": first.Contract.Version, "hash": first.Contract.Hash, "signerName": "test contract", "agreed": true,
		"signature": map[string]any{"path": "M10 20 L12.5 21 L14 23", "width": 320, "height": 160}}
	if res := p.Do(t, "POST", "/v1/contract/sign", tok, sign); res.Code != http.StatusOK {
		t.Fatalf("sign: %d %s", res.Code, res.Body)
	}
	if c := read(); c.Status != "signed" {
		t.Fatalf("after signing: %+v", c)
	}
}

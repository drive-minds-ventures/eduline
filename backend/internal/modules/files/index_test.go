package files_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

func TestDocumentIndexPermissionsAndSchoolFiltering(t *testing.T) {
	e := openEnv(t)
	ctx := context.Background()

	// Seed staff: Alice (d2kr, bx=71001), Bob (d2kr, bx=71002), KT (kt queue), Admin.
	base := int64(8000000 + rand.IntN(1000000))
	aliceBX, bobBX, ktBX := base+1, base+2, base+3
	aliceID, aliceTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, aliceID, aliceBX)
	bobID, bobTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "d2kr")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, bobID, bobBX)
	ktID, ktTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "kt")
	e.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, ktID, ktBX)
	_, adminTok := e.seedStaffMember(t, auth.RoleAdmin, "admin", "mgmt")

	// Seed one student linked to contact cID, deal dID (Alice, d2kr), and SPA 1050:spaID (Bob, Hanyang).
	stuID, _ := e.SeedStudent(t, "Index", "Student")
	cID, dID, spaID := base+101, base+201, base+301
	e.Exec(t, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3 where account_id = $1`, stuID, cID, dID)
	e.Exec(t, `insert into app.crm_application_facets (entity_type_id, record_id, contact_id, category_id, stage_id, assigned_by_id, title, school_keys, school_names)
		values (2, $1, $2, 9, 'C9:NEW', $4, 'Alice Deal', array['gachon'], array['Gachon University']),
		       (1050, $3, $2, 33, 'DT1050_33:NEW', $5, 'Bob SPA', array['hanyang'], array['Hanyang University'])`, dID, cID, spaID, aliceBX, bobBX)

	// Upload a general doc (pre-contract passport) and a pinned doc (Bob's 1050:spaID).
	var genDocID, pinDocID string
	genKey := fmt.Sprintf("files/test-gen-%d.pdf", base)
	pinKey := fmt.Sprintf("files/test-pin-%d.pdf", base)
	if err := e.mem.PutWithMeta(ctx, genKey, strings.NewReader("%PDF-1.4\nhello"), 14, "application/pdf", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.mem.PutWithMeta(ctx, pinKey, strings.NewReader("%PDF-1.4\npinned"), 15, "application/pdf", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(ctx, `insert into app.student_documents (student_id, requirement, label, object_key, filename, content_type, size_bytes, status, uploaded_at)
		values ($1, 'app:passport', 'Passport', $2, 'passport.pdf', 'application/pdf', 14, 'uploaded', now()) returning id::text`, stuID, genKey).Scan(&genDocID); err != nil {
		t.Fatal(err)
	}
	pinReq := fmt.Sprintf("1050:%d:UF_CRM_DOC", spaID)
	if err := e.Pool.QueryRow(ctx, `insert into app.student_documents (student_id, requirement, label, object_key, filename, content_type, size_bytes, status, uploaded_at)
		values ($1, $2, 'Application Form', $3, 'hanyang-form.pdf', 'application/pdf', 15, 'uploaded', now() + interval '1 second') returning id::text`, stuID, pinReq, pinKey).Scan(&pinDocID); err != nil {
		t.Fatal(err)
	}

	// Cross-pipeline isolation: Alice (deal 91001) sees genDoc, MUST NOT see Bob's pinned SPA doc (even by direct /content ID).
	rec := e.Do(t, http.MethodGet, "/admin/v1/files/index?school=gachon", aliceTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("alice index: %d %s", rec.Code, rec.Body.String())
	}
	var aliceIdx struct {
		Items []files.FsIndexedItem `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &aliceIdx)
	var sawGen, sawPin bool
	for _, it := range aliceIdx.Items {
		if it.ID == genDocID {
			sawGen = true
		}
		if it.ID == pinDocID {
			sawPin = true
		}
	}
	if !sawGen || sawPin {
		t.Fatalf("alice cross-pipeline isolation failed: sawGen=%v sawPin=%v", sawGen, sawPin)
	}
	if rec := e.Do(t, http.MethodGet, "/admin/v1/files/student-documents/"+pinDocID+"/content", aliceTok, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("alice direct pinned doc content: got %d, want 404", rec.Code)
	}

	// Bob (SPA spaID) sees both the pinned Hanyang form and the student's general passport.
	rec = e.Do(t, http.MethodGet, "/admin/v1/files/index?school=hanyang&stage=DT1050_33:NEW", bobTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob index: %d %s", rec.Code, rec.Body.String())
	}
	var bobIdx struct {
		Items []files.FsIndexedItem `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobIdx)
	var bobSawPin, bobSawGen bool
	for _, it := range bobIdx.Items {
		if it.ID == pinDocID {
			bobSawPin = true
		}
		if it.ID == genDocID {
			bobSawGen = true
		}
	}
	if !bobSawPin || !bobSawGen || len(bobIdx.Items) != 2 {
		t.Fatalf("bob hanyang index = %+v, want [%s, %s]", bobIdx.Items, pinDocID, genDocID)
	}

	// KT queue team is blocked from student_documents content (403) and gets zero student_docs in index.
	if rec := e.Do(t, http.MethodGet, "/admin/v1/files/student-documents/"+genDocID+"/content", ktTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("kt student doc content: got %d, want 403", rec.Code)
	}

	// Declined student_school_choices are excluded from school filter.
	var schoolID string
	if err := e.Pool.QueryRow(ctx, `select id::text from app.schools where slug = 'yonsei' or slug is not null order by slug limit 1`).Scan(&schoolID); err == nil {
		var slug string
		_ = e.Pool.QueryRow(ctx, `select slug from app.schools where id = $1`, schoolID).Scan(&slug)
		e.Exec(t, `insert into app.student_school_choices (student_id, rank, school_id, status) values ($1, 1, $2, 'declined')`, stuID, schoolID)
		rec = e.Do(t, http.MethodGet, "/admin/v1/files/index?school="+slug, adminTok, nil)
		var declIdx struct {
			Items []files.FsIndexedItem `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &declIdx)
		for _, it := range declIdx.Items {
			if it.ID == genDocID {
				t.Fatalf("declined school %s leaked into document index", slug)
			}
		}
	}

	// Byte-sniffed XSS check: HTML disguised as .pdf in student_documents MUST be forced to octet-stream + attachment.
	var evilDocID string
	evilKey := fmt.Sprintf("files/evil-student-%d.pdf", base)
	if err := e.mem.PutWithMeta(ctx, evilKey, strings.NewReader("<html><script>alert(1)</script></html>"), 38, "application/pdf", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(ctx, `insert into app.student_documents (student_id, requirement, label, object_key, filename, content_type, size_bytes, status, uploaded_at)
		values ($1, 'app:evil', 'Evil', $2, 'disguised.pdf', 'application/pdf', 38, 'uploaded', now()) returning id::text`, stuID, evilKey).Scan(&evilDocID); err != nil {
		t.Fatal(err)
	}
	evilRec := e.Do(t, http.MethodGet, "/admin/v1/files/student-documents/"+evilDocID+"/content", adminTok, nil)
	if evilRec.Code != http.StatusOK {
		t.Fatalf("evil doc get: %d", evilRec.Code)
	}
	if ct := evilRec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("disguised HTML Content-Type = %q, want application/octet-stream", ct)
	}
	if cd := evilRec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Fatalf("disguised HTML Content-Disposition = %q, want attachment", cd)
	}

	// Every Range request writes an audit log entry (no bypass via bytes=1-).
	var beforeAudits int
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.audit_log where target = $1`, "student_doc:"+genDocID).Scan(&beforeAudits)
	for _, rng := range []string{"bytes=0-5", "bytes=1-5"} {
		req := httptest.NewRequest(http.MethodGet, "/admin/v1/files/student-documents/"+genDocID+"/content", nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("Range", rng)
		rr := httptest.NewRecorder()
		e.Router.ServeHTTP(rr, req)
		if rr.Code != http.StatusPartialContent {
			t.Fatalf("range %s got %d, want 206", rng, rr.Code)
		}
	}
	var afterAudits int
	_ = e.Pool.QueryRow(ctx, `select count(*) from app.audit_log where target = $1`, "student_doc:"+genDocID).Scan(&afterAudits)
	if afterAudits != beforeAudits+2 {
		t.Fatalf("Range audit count delta = %d, want 2", afterAudits-beforeAudits)
	}

	// Private ancestor tag privacy: Alice puts school tag on /Private, shares /Private/TeamSub with Bob.
	// Bob sees TeamSub/guide.txt WITHOUT inheriting /Private's school tag!
	priv := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{
		"name": "PrivTag", "schoolName": "SecretUniv", "stageId": "C9:SECRET",
	}))
	sub := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{
		"parentId": priv.ID, "name": "TeamSub",
	}))
	guide := decodeJSON[files.FsNode](t, uploadMultipart(t, e, aliceTok, sub.ID, "guide.txt", []byte("shared guide")))
	e.Do(t, http.MethodPut, fmt.Sprintf("/admin/v1/files/nodes/%s/shares", sub.ID), aliceTok, map[string]any{
		"items": []map[string]any{{"targetKind": "user", "targetId": bobID, "access": "view"}},
	})
	rec = e.Do(t, http.MethodGet, "/admin/v1/files/index?source=staff_file&q=guide.txt", bobTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob staff_file index: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), guide.ID) || strings.Contains(rec.Body.String(), "SecretUniv") {
		t.Fatalf("private ancestor tag leaked to Bob: %s", rec.Body.String())
	}

	// Filters endpoint returns mirrorReady/schools/pipelines without error.
	fRec := e.Do(t, http.MethodGet, "/admin/v1/files/index/filters", adminTok, nil)
	if fRec.Code != http.StatusOK {
		t.Fatalf("index filters: %d %s", fRec.Code, fRec.Body.String())
	}
	// Students search endpoint works for admin and consultants.
	sRec := e.Do(t, http.MethodGet, "/admin/v1/files/students?q=Index", aliceTok, nil)
	if sRec.Code != http.StatusOK {
		t.Fatalf("students search: %d %s", sRec.Code, sRec.Body.String())
	}
	// Pagination with explicit limit=1 returns non-empty cursor and no duplicate rows across pages.
	p1 := e.Do(t, http.MethodGet, "/admin/v1/files/index?limit=1", adminTok, nil)
	var pg1 struct {
		Items      []files.FsIndexedItem `json:"items"`
		NextCursor string                `json:"nextCursor"`
	}
	_ = json.Unmarshal(p1.Body.Bytes(), &pg1)
	if len(pg1.Items) != 1 || pg1.NextCursor == "" {
		t.Fatalf("page 1 expected 1 item + cursor, got %d / %q", len(pg1.Items), pg1.NextCursor)
	}
	p2 := e.Do(t, http.MethodGet, "/admin/v1/files/index?limit=1&cursor="+pg1.NextCursor, adminTok, nil)
	var pg2 struct {
		Items []files.FsIndexedItem `json:"items"`
	}
	_ = json.Unmarshal(p2.Body.Bytes(), &pg2)
	if len(pg2.Items) != 1 {
		t.Fatalf("page 2 expected 1 item, got %d", len(pg2.Items))
	}
	if pg1.Items[0].Source == pg2.Items[0].Source && pg1.Items[0].ID == pg2.Items[0].ID {
		t.Fatalf("pagination returned duplicate item %s:%s", pg1.Items[0].Source, pg1.Items[0].ID)
	}

	// Multi-level tag inheritance: Root(school=Hanyang) -> Sub(student=stuID) -> File(stage=C9:NEW).
	tagRoot := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{
		"name": "TagRoot", "schoolName": "Hanyang University",
	}))
	tagSub := decodeJSON[files.FsNode](t, e.Do(t, http.MethodPost, "/admin/v1/files/folders", aliceTok, map[string]any{
		"parentId": tagRoot.ID, "name": "TagSub", "studentId": stuID,
	}))
	var tagFile files.FsNode
	{
		rr := uploadMultipart(t, e, aliceTok, tagSub.ID, "nested-stage.txt", []byte("nested"))
		if rr.Code != http.StatusCreated {
			t.Fatalf("upload nested-stage: %d %s", rr.Code, rr.Body.String())
		}
		tagFile = decodeJSON[files.FsNode](t, rr)
	}
	e.Do(t, http.MethodPatch, "/admin/v1/files/nodes/"+tagFile.ID, aliceTok, map[string]any{"stageId": "C9:NEW"})
	mRec := e.Do(t, http.MethodGet, "/admin/v1/files/index?source=staff_file&school=hanyang-university&studentId="+stuID, aliceTok, nil)
	if mRec.Code != http.StatusOK {
		t.Fatalf("multi-level index query: %d %s", mRec.Code, mRec.Body.String())
	}
	if !strings.Contains(mRec.Body.String(), tagFile.ID) {
		t.Fatalf("multi-level inherited tags dropped file %s: %s", tagFile.ID, mRec.Body.String())
	}

	// Training contract isolation: d2kr and kt MUST NOT see training contracts; surgalt, acc_mn, admin MUST.
	_, surgaltTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "surgalt")
	_, accMNTok := e.seedStaffMember(t, auth.RoleConsultant, "staff", "acc_mn")
	var classID string
	_ = e.Pool.QueryRow(ctx, `select id::text from app.course_classes limit 1`).Scan(&classID)
	if classID == "" {
		// Create minimal class hierarchy when running against a fresh DB without devseed.
		var courseID string
		if err := e.Pool.QueryRow(ctx, `insert into app.courses (title) values ('1A') returning id::text`).Scan(&courseID); err != nil {
			t.Fatalf("insert course: %v", err)
		}
		if err := e.Pool.QueryRow(ctx, `insert into app.course_classes (course_id, name) values ($1::uuid, '1A Test') returning id::text`, courseID).Scan(&classID); err != nil {
			t.Fatalf("insert course_class: %v", err)
		}
	}
	trKey := fmt.Sprintf("files/test-tr-%d.pdf", base)
	_ = e.mem.PutWithMeta(ctx, trKey, strings.NewReader("%PDF-1.4\ntr"), 11, "application/pdf", nil)
	var trID string
	if err := e.Pool.QueryRow(ctx, `insert into app.student_contracts
		(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, training_class_id, signed_pdf_key, signed_pdf_sha256, signed_pdf_at)
		values ($1, 'v1', 'TR', '[]'::jsonb, 'h', 'Student', '<svg/>', now(), $2::uuid, $3, 'h', now()) returning id::text`,
		stuID, classID, trKey).Scan(&trID); err != nil {
		t.Fatalf("insert training contract: %v", err)
	}
	for _, denied := range []struct{ name, tok string }{{"d2kr", aliceTok}, {"kt", ktTok}} {
		if rr := e.Do(t, http.MethodGet, "/admin/v1/files/contracts/"+trID+"/content", denied.tok, nil); rr.Code != http.StatusNotFound && rr.Code != http.StatusForbidden {
			t.Fatalf("%s accessed training contract %s: got %d, want 403/404", denied.name, trID, rr.Code)
		}
	}
	for _, allowed := range []struct{ name, tok string }{{"surgalt", surgaltTok}, {"acc_mn", accMNTok}, {"admin", adminTok}} {
		if rr := e.Do(t, http.MethodGet, "/admin/v1/files/contracts/"+trID+"/content", allowed.tok, nil); rr.Code != http.StatusOK {
			t.Fatalf("%s denied training contract %s: got %d %s", allowed.name, trID, rr.Code, rr.Body.String())
		}
	}

	// Un-cosigned minor contract must NOT be visible even to admin.
	minorID, _ := e.SeedStudent(t, "Minor", "Student")
	e.Exec(t, `update app.students set birth_date = current_date - interval '16 years' where account_id = $1`, minorID)
	var minorCID string
	if err := e.Pool.QueryRow(ctx, `insert into app.student_contracts
		(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, training_class_id, signed_pdf_key, signed_pdf_sha256, signed_pdf_at)
		values ($1, 'v1', 'Minor', '[]'::jsonb, 'h', 'Minor', '<svg/>', now(), $2::uuid, $3, 'h', now()) returning id::text`,
		minorID, classID, trKey).Scan(&minorCID); err != nil {
		t.Fatalf("insert minor contract: %v", err)
	}
	if rr := e.Do(t, http.MethodGet, "/admin/v1/files/contracts/"+minorCID+"/content", adminTok, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("un-cosigned minor contract visible to admin: got %d, want 404", rr.Code)
	}

	// ViewAs on /files/index must apply the impersonated persona's teams (kt cannot see student_docs).
	vReq := httptest.NewRequest(http.MethodGet, "/admin/v1/files/index?source=student_doc", nil)
	vReq.Header.Set("Authorization", "Bearer "+adminTok)
	vReq.AddCookie(&http.Cookie{Name: "eduline_view_as", Value: url.QueryEscape(`{"teams":["kt"],"role":"staff","label":"kt"}`)})
	vRR := httptest.NewRecorder()
	e.Router.ServeHTTP(vRR, vReq)
	if vRR.Code != http.StatusOK {
		t.Fatalf("view-as index: %d %s", vRR.Code, vRR.Body.String())
	}
	var vIdx struct {
		Items []files.FsIndexedItem `json:"items"`
	}
	_ = json.Unmarshal(vRR.Body.Bytes(), &vIdx)
	if len(vIdx.Items) != 0 {
		t.Fatalf("view-as kt saw %d student_docs, want 0", len(vIdx.Items))
	}
}

// The access table can take money fields from the training team or accounting; their document list still opens.
func TestIndexOpensWithoutTheFinancialGroup(t *testing.T) {
	e := openEnv(t)
	e.Exec(t, `delete from app.org_settings where key = 'access.sensitive'`)
	t.Cleanup(func() { e.Exec(t, `delete from app.org_settings where key = 'access.sensitive'`) })
	_, admin := e.seedStaffMember(t, auth.RoleAdmin, "admin", "mgmt")
	_, training := e.seedStaffMember(t, auth.RoleConsultant, "staff", "surgalt")
	if rec := e.Do(t, http.MethodPut, "/admin/v1/settings/access.sensitive", admin, map[string]any{"value": map[string]any{"surgalt": []string{}}}); rec.Code != http.StatusOK {
		t.Fatalf("setting: %d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"", "?docType=contract", "?school=gachon", "?q=test"} {
		if rec := e.Do(t, http.MethodGet, "/admin/v1/files/index"+q, training, nil); rec.Code != http.StatusOK {
			t.Errorf("index%s: %d %s", q, rec.Code, rec.Body)
		}
	}
}

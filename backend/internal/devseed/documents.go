package devseed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

const seedTrainingClass1BEve = "31000000-0000-4000-8000-000000000004"

type docStudentSpec struct {
	email    string
	first    string
	last     string
	group    string
	entityET int
	filter   map[string]any
}

type docStudent struct {
	accountID string
	contactID *int64
	dealID    *int64
	recordID  int64
}

func seedDocuments(ctx context.Context, d *deps.Deps, passwordHash string) error {
	var dashID, teacherID string
	if err := d.DB.QueryRow(ctx, `select id::text from app.accounts where lower(email) = 'dashboard@example.com' and deleted_at is null limit 1`).Scan(&dashID); err != nil {
		return fmt.Errorf("seed documents: dashboard account: %w", err)
	}
	if err := d.DB.QueryRow(ctx, `select id::text from app.accounts where lower(email) = 'test.teacher@example.com' and deleted_at is null limit 1`).Scan(&teacherID); err != nil {
		return fmt.Errorf("seed documents: teacher account: %w", err)
	}

	academy, err := loadStudentByEmail(ctx, d, "test.academy@example.com")
	if err != nil {
		return fmt.Errorf("seed documents: academy student: %w", err)
	}

	specs := []docStudentSpec{
		{
			email:    "demo.d4.inha@example.com",
			first:    "Болд",
			last:     "Бат",
			group:    "language",
			entityET: 1042,
			filter:   map[string]any{"stageId": "DT1042_19:PREPARATION"},
		},
		{
			email:    "demo.d4.gachon@example.com",
			first:    "Саран",
			last:     "Ганбат",
			group:    "language",
			entityET: 1042,
			filter:   map[string]any{"stageId": "DT1042_19:CLIENT"},
		},
		{
			email:    "demo.d2mn.korea@example.com",
			first:    "Энхжин",
			last:     "Дорж",
			group:    "higher",
			entityET: 2,
			filter:   map[string]any{"categoryId": 7, "stageId": "C7:EXECUTING"},
		},
		{
			email:    "demo.d2mn.hongik@example.com",
			first:    "Төгөлдөр",
			last:     "Эрдэнэ",
			group:    "higher",
			entityET: 2,
			filter:   map[string]any{"categoryId": 7, "stageId": "C7:PREPAYMENT_INVOICE"},
		},
		{
			email:    "demo.d2kr.hanyang@example.com",
			first:    "Хулан",
			last:     "Оюун",
			group:    "higher",
			entityET: 2,
			filter:   map[string]any{"categoryId": 9, "stageId": "C9:EXECUTING"},
		},
	}

	students := make(map[string]docStudent, len(specs))
	for _, sp := range specs {
		st, err := upsertDocStudent(ctx, d, passwordHash, sp)
		if err != nil {
			return fmt.Errorf("seed documents: student %s: %w", sp.email, err)
		}
		students[sp.email] = st
	}

	if err := seedStudentDocs(ctx, d, students, academy); err != nil {
		return err
	}
	if err := seedStudentContracts(ctx, d, students, academy); err != nil {
		return err
	}
	return seedAdminFiles(ctx, d, dashID, teacherID, students, academy)
}

func loadStudentByEmail(ctx context.Context, d *deps.Deps, email string) (docStudent, error) {
	var st docStudent
	err := d.DB.QueryRow(ctx, `
		select s.account_id::text, s.bitrix_contact_id, s.bitrix_deal_id
		from app.students s
		join app.accounts a on a.id = s.account_id
		where lower(a.email) = lower($1) and a.deleted_at is null
		limit 1`, email).Scan(&st.accountID, &st.contactID, &st.dealID)
	return st, err
}

func upsertDocStudent(ctx context.Context, d *deps.Deps, passwordHash string, sp docStudentSpec) (docStudent, error) {
	var st docStudent
	err := d.DB.QueryRow(ctx, `
		with ins as (
			insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
			on conflict do nothing returning id
		)
		select id::text from ins
		union all
		select id::text from app.accounts where lower(email) = $1 and deleted_at is null
		limit 1`, sp.email).Scan(&st.accountID)
	if err != nil {
		return st, err
	}
	if _, err := d.DB.Exec(ctx, `
		insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`,
		st.accountID, passwordHash); err != nil {
		return st, err
	}
	if _, err := d.DB.Exec(ctx, `
		insert into app.students (account_id, first_name, last_name, birth_date, group_id)
		values ($1, $2, $3, '2003-04-12', $4)
		on conflict (account_id) do update set
			first_name = excluded.first_name,
			last_name = excluded.last_name,
			birth_date = excluded.birth_date,
			group_id = excluded.group_id`,
		st.accountID, sp.first, sp.last, sp.group); err != nil {
		return st, err
	}
	if err := d.DB.QueryRow(ctx, `select bitrix_contact_id, bitrix_deal_id from app.students where account_id = $1`, st.accountID).
		Scan(&st.contactID, &st.dealID); err != nil {
		return st, err
	}

	if !d.Config.BitrixDemo {
		return st, nil
	}

	if st.contactID == nil {
		var page struct {
			Items []struct {
				ID        int64  `json:"id"`
				ContactID *int64 `json:"contactId"`
				ParentID2 *int64 `json:"parentId2"`
			} `json:"items"`
		}
		if err := d.Bitrix.Call(ctx, "crm.item.list", map[string]any{
			"entityTypeId": sp.entityET,
			"filter":       sp.filter,
			"order":        map[string]any{"id": "asc"},
		}, &page); err != nil {
			return st, fmt.Errorf("demo list %d: %w", sp.entityET, err)
		}
		for _, it := range page.Items {
			if it.ContactID == nil {
				continue
			}
			var dealID *int64
			if sp.entityET == 2 {
				idCopy := it.ID
				dealID = &idCopy
			} else if it.ParentID2 != nil {
				pCopy := *it.ParentID2
				dealID = &pCopy
			}
			tag, err := d.DB.Exec(ctx, `
				update app.students
				set bitrix_contact_id = $2,
					bitrix_deal_id = $3,
					bitrix_status = 'matched',
					bitrix_linked_at = now(),
					bitrix_error = null
				where account_id = $1
					and bitrix_contact_id is null
					and not exists (select 1 from app.students where bitrix_contact_id = $2)`,
				st.accountID, *it.ContactID, dealID)
			if err != nil {
				return st, err
			}
			if tag.RowsAffected() == 1 {
				cCopy := *it.ContactID
				st.contactID = &cCopy
				st.dealID = dealID
				st.recordID = it.ID
				break
			}
		}
		return st, nil
	}

	if sp.entityET == 2 && st.dealID != nil {
		st.recordID = *st.dealID
	} else if sp.entityET != 2 && st.contactID != nil {
		var page struct {
			Items []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		}
		if err := d.Bitrix.Call(ctx, "crm.item.list", map[string]any{
			"entityTypeId": sp.entityET,
			"filter":       map[string]any{"contactId": *st.contactID},
			"order":        map[string]any{"id": "asc"},
		}, &page); err == nil && len(page.Items) > 0 {
			st.recordID = page.Items[0].ID
		}
	}
	return st, nil
}

func seedStudentDocs(ctx context.Context, d *deps.Deps, students map[string]docStudent, academy docStudent) error {
	inha := students["demo.d4.inha@example.com"]
	gachon := students["demo.d4.gachon@example.com"]
	korea := students["demo.d2mn.korea@example.com"]
	hongik := students["demo.d2mn.hongik@example.com"]
	hanyang := students["demo.d2kr.hanyang@example.com"]

	req := func(et int, recID int64, code, fallback string) string {
		if recID > 0 {
			return fmt.Sprintf("%d:%d:%s", et, recID, code)
		}
		return "seed:" + fallback
	}

	type docSpec struct {
		id          string
		studentID   string
		requirement string
		label       string
		key         string
		filename    string
		contentType string
		ageHours    int
		data        []byte
	}

	docs := []docSpec{
		{
			id:          "82000000-0000-4000-8000-000000000001",
			studentID:   inha.accountID,
			requirement: req(1042, inha.recordID, "UF_CRM_PASSPORT", "inha-passport"),
			label:       "Гадаад паспорт",
			key:         "seed/docs/inha-passport.png",
			filename:    "Bold_Passport_Scan.png",
			contentType: "image/png",
			ageHours:    4,
			data:        buildSamplePNG(color.RGBA{22, 62, 108, 255}, color.RGBA{214, 232, 248, 255}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000002",
			studentID:   inha.accountID,
			requirement: req(1042, inha.recordID, "UF_CRM_TRANSCRIPT", "inha-transcript"),
			label:       "Дүнгийн хуулбар",
			key:         "seed/docs/inha-transcript.pdf",
			filename:    "Bold_Transcript_2026.pdf",
			contentType: "application/pdf",
			ageHours:    9,
			data: buildSamplePDF("Official Academic Transcript", []string{
				"Student: Bold Bat (D4 Language Program)",
				"Target School: Inha University",
				"GPA: 3.7 / 4.0",
				"Document Type: Academic Transcript (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000003",
			studentID:   gachon.accountID,
			requirement: req(1042, gachon.recordID, "UF_CRM_BANK", "gachon-bank"),
			label:       "Банкны тодорхойлолт",
			key:         "seed/docs/gachon-bank.pdf",
			filename:    "Saran_Bank_Statement.pdf",
			contentType: "application/pdf",
			ageHours:    14,
			data: buildSamplePDF("Bank Balance Certificate", []string{
				"Account Holder: Saran Ganbat (D4 Language Program)",
				"Target School: Gachon University",
				"Verified Balance: USD 12,500.00",
				"Status: Issued within 30 days (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000004",
			studentID:   gachon.accountID,
			requirement: req(1042, gachon.recordID, "UF_CRM_PASSPORT", "gachon-passport"),
			label:       "Гадаад паспорт",
			key:         "seed/docs/gachon-passport.png",
			filename:    "Saran_Passport_Page.png",
			contentType: "image/png",
			ageHours:    18,
			data:        buildSamplePNG(color.RGBA{18, 92, 84, 255}, color.RGBA{214, 244, 238, 255}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000005",
			studentID:   korea.accountID,
			requirement: req(2, korea.recordID, "UF_CRM_APPFORM", "korea-appform"),
			label:       "Элсэлтийн өргөдөл",
			key:         "seed/docs/korea-application.pdf",
			filename:    "Enkhjin_KoreaUni_Application.pdf",
			contentType: "application/pdf",
			ageHours:    22,
			data: buildSamplePDF("University Admission Application", []string{
				"Applicant: Enkhjin Dorj (D2 Mongolia)",
				"School: Korea University",
				"Program: Computer Science (Spring 2027)",
				"Document Type: Admission Form (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000006",
			studentID:   korea.accountID,
			requirement: req(2, korea.recordID, "UF_CRM_TOPIK", "korea-topik"),
			label:       "TOPIK гэрчилгээ",
			key:         "seed/docs/korea-topik.pdf",
			filename:    "Enkhjin_TOPIK_Level4.pdf",
			contentType: "application/pdf",
			ageHours:    28,
			data: buildSamplePDF("TOPIK Score Report", []string{
				"Candidate: Enkhjin Dorj",
				"Test Level: TOPIK II - Grade 4",
				"Total Score: 168 / 300",
				"Validity: Valid (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000007",
			studentID:   hongik.accountID,
			requirement: req(2, hongik.recordID, "UF_CRM_BANK", "hongik-bank"),
			label:       "Банкны тодорхойлолт",
			key:         "seed/docs/hongik-bank.pdf",
			filename:    "Tuguldur_Bank_Cert.pdf",
			contentType: "application/pdf",
			ageHours:    34,
			data: buildSamplePDF("Financial Proof Certificate", []string{
				"Student: Tuguldur Erdene (D2 Mongolia)",
				"School: Hongik University",
				"Verified Balance: USD 20,000.00",
				"Document Type: Bank Certificate (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000008",
			studentID:   hongik.accountID,
			requirement: req(2, hongik.recordID, "UF_CRM_BIRTH", "hongik-birth"),
			label:       "Төрсний гэрчилгээ",
			key:         "seed/docs/hongik-birth.png",
			filename:    "Tuguldur_Birth_Cert.png",
			contentType: "image/png",
			ageHours:    42,
			data:        buildSamplePNG(color.RGBA{138, 78, 22, 255}, color.RGBA{252, 236, 214, 255}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000009",
			studentID:   hanyang.accountID,
			requirement: req(2, hanyang.recordID, "UF_CRM_TRANSCRIPT", "hanyang-transcript"),
			label:       "Дүнгийн хуулбар",
			key:         "seed/docs/hanyang-transcript.pdf",
			filename:    "Khulan_Hanyang_Transcript.pdf",
			contentType: "application/pdf",
			ageHours:    48,
			data: buildSamplePDF("Hanyang University Transfer Transcript", []string{
				"Student: Khulan Oyun (D2 Korea)",
				"School: Hanyang University",
				"Cumulative GPA: 3.9 / 4.5",
				"Document Type: Transcript (Demo Seed)",
			}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000010",
			studentID:   hanyang.accountID,
			requirement: req(2, hanyang.recordID, "UF_CRM_PASSPORT", "hanyang-passport"),
			label:       "Гадаад паспорт",
			key:         "seed/docs/hanyang-passport.png",
			filename:    "Khulan_Passport_Scan.png",
			contentType: "image/png",
			ageHours:    56,
			data:        buildSamplePNG(color.RGBA{76, 48, 128, 255}, color.RGBA{234, 226, 250, 255}),
		},
		{
			id:          "82000000-0000-4000-8000-000000000011",
			studentID:   academy.accountID,
			requirement: "seed:academy-topik",
			label:       "TOPIK гэрчилгээ",
			key:         "seed/docs/academy-topik.pdf",
			filename:    "Temuulen_TOPIK_Placement.pdf",
			contentType: "application/pdf",
			ageHours:    60,
			data: buildSamplePDF("Academy Placement Result", []string{
				"Student: Temuulen (Academy / Surgalt)",
				"Recommended Level: 1B Evening",
				"Notes: Sample upload for surgalt teacher visibility test",
			}),
		},
	}

	for _, doc := range docs {
		if err := putBlob(ctx, d, doc.key, doc.contentType, doc.data); err != nil {
			return fmt.Errorf("seed student doc blob %s: %w", doc.key, err)
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_documents
				(id, student_id, requirement, label, object_key, filename, content_type, size_bytes, status, created_at, uploaded_at)
			values
				($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, 'uploaded',
				 now() - make_interval(hours => $9), now() - make_interval(hours => $9))
			on conflict do nothing`,
			doc.id, doc.studentID, doc.requirement, doc.label, doc.key, doc.filename, doc.contentType, int64(len(doc.data)), doc.ageHours); err != nil {
			return fmt.Errorf("seed student doc %s: %w", doc.id, err)
		}
	}
	return nil
}

func seedStudentContracts(ctx context.Context, d *deps.Deps, students map[string]docStudent, academy docStudent) error {
	inha := students["demo.d4.inha@example.com"]
	korea := students["demo.d2mn.korea@example.com"]
	hanyang := students["demo.d2kr.hanyang@example.com"]

	type contractSpec struct {
		id              string
		studentID       string
		signerName      string
		title           string
		templateVersion string
		dealID          *int64
		trainingClassID *string
		pdfKey          string
		lines           []string
	}

	classID := seedTrainingClass1BEve
	contracts := []contractSpec{
		{
			id:              "83000000-0000-4000-8000-000000000001",
			studentID:       inha.accountID,
			signerName:      "Бат Болд",
			title:           "D4 хэлний бэлтгэлийн үйлчилгээний гэрээ",
			templateVersion: "demo-2026-12",
			dealID:          inha.dealID,
			pdfKey:          "seed/contracts/inha-d4-signed.pdf",
			lines: []string{
				"Contract Type: D4 Language Program Service Agreement",
				"Student: Bold Bat",
				"School: Inha University",
				"Status: Signed (Demo Seed)",
			},
		},
		{
			id:              "83000000-0000-4000-8000-000000000002",
			studentID:       korea.accountID,
			signerName:      "Дорж Энхжин",
			title:           "D2 их сургуулийн зуучлалын гэрээ",
			templateVersion: "demo-2026-12",
			dealID:          korea.dealID,
			pdfKey:          "seed/contracts/korea-d2-signed.pdf",
			lines: []string{
				"Contract Type: D2 University Consulting Agreement",
				"Student: Enkhjin Dorj",
				"School: Korea University",
				"Status: Signed (Demo Seed)",
			},
		},
		{
			id:              "83000000-0000-4000-8000-000000000003",
			studentID:       hanyang.accountID,
			signerName:      "Оюун Хулан",
			title:           "Солонгос дахь сургуулийн гэрээ (D2)",
			templateVersion: "demo-2026-12",
			dealID:          hanyang.dealID,
			pdfKey:          "seed/contracts/hanyang-d2-signed.pdf",
			lines: []string{
				"Contract Type: D2 Korea Transfer Agreement",
				"Student: Khulan Oyun",
				"School: Hanyang University",
				"Status: Signed (Demo Seed)",
			},
		},
		{
			id:              "83000000-0000-4000-8000-000000000004",
			studentID:       academy.accountID,
			signerName:      "test Тэмүүлэн",
			title:           "Солонгос хэлний 1B ангийн сургалтын гэрээ",
			templateVersion: "demo-training-2026-12",
			dealID:          academy.dealID,
			trainingClassID: &classID,
			pdfKey:          "seed/contracts/academy-1b-signed.pdf",
			lines: []string{
				"Contract Type: Korean Training 1B Agreement",
				"Student: Temuulen (Academy)",
				"Class: 1B Evening",
				"Status: Signed (Demo Seed)",
			},
		},
	}

	const sigSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 60"><path d="M12 42 Q 48 12, 82 36 T 156 30 T 206 38" fill="none" stroke="#06284b" stroke-width="3" stroke-linecap="round"/></svg>`

	for _, c := range contracts {
		bodyJSON, err := json.Marshal([]map[string]any{
			{
				"heading":    "1. Ерөнхий нөхцөл",
				"paragraphs": []string{"Энэхүү гэрээ нь туршилтын орчинд автоматаар үүсгэсэн жишээ баримт бичиг болно."},
			},
		})
		if err != nil {
			return err
		}
		bodyHash := sha256Hex(bodyJSON)
		pdf := buildSamplePDF("Signed Contract Copy", c.lines)
		pdfHash := sha256Hex(pdf)

		if err := putBlob(ctx, d, c.pdfKey, "application/pdf", pdf); err != nil {
			return fmt.Errorf("seed contract blob %s: %w", c.pdfKey, err)
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_contracts
				(id, student_id, template_version, title, body, body_sha256, signer_name, signature_svg,
				 signed_at, bitrix_deal_id, training_class_id, signed_pdf_key, signed_pdf_sha256, signed_pdf_at)
			values
				($1::uuid, $2::uuid, $3, $4, $5::jsonb, $6, $7, $8,
				 now() - interval '6 hours', $9, $10::uuid, $11, $12, now() - interval '5 hours')
			on conflict do nothing`,
			c.id, c.studentID, c.templateVersion, c.title, string(bodyJSON), bodyHash, c.signerName, sigSVG,
			c.dealID, c.trainingClassID, c.pdfKey, pdfHash); err != nil {
			return fmt.Errorf("seed contract %s: %w", c.id, err)
		}
	}
	return nil
}

func seedAdminFiles(ctx context.Context, d *deps.Deps, dashID, teacherID string, students map[string]docStudent, academy docStudent) error {
	inha := students["demo.d4.inha@example.com"]
	korea := students["demo.d2mn.korea@example.com"]
	hongik := students["demo.d2mn.hongik@example.com"]

	sharedFolderID, err := ensureFolder(ctx, d, "81000000-0000-4000-8000-000000000001", dashID, "Сурагчдын материалууд")
	if err != nil {
		return err
	}
	privateFolderID, err := ensureFolder(ctx, d, "81000000-0000-4000-8000-000000000002", dashID, "Миний тэмдэглэл")
	if err != nil {
		return err
	}
	teacherFolderID, err := ensureFolder(ctx, d, "81000000-0000-4000-8000-000000000003", teacherID, "Сургалтын материал")
	if err != nil {
		return err
	}

	shares := []struct {
		nodeID     string
		targetKind string
		targetID   string
		access     string
		grantedBy  string
	}{
		{sharedFolderID, "all", "*", "view", dashID},
		{teacherFolderID, "team", "surgalt", "edit", teacherID},
	}
	for _, s := range shares {
		if s.nodeID == "" {
			continue
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.fs_shares (node_id, target_kind, target_id, access, granted_by)
			values ($1::uuid, $2, $3, $4, $5::uuid)
			on conflict do nothing`,
			s.nodeID, s.targetKind, s.targetID, s.access, s.grantedBy); err != nil {
			return fmt.Errorf("seed fs_shares %s: %w", s.nodeID, err)
		}
	}

	type fsFileSpec struct {
		id          string
		parentID    string
		ownerID     string
		name        string
		key         string
		contentType string
		data        []byte
		studentID   *string
		contactID   *int64
		schoolKey   *string
		schoolName  *string
		stageID     *string
	}
	strPtr := func(s string) *string { return &s }

	files := []fsFileSpec{
		{
			id:          "81000000-0000-4000-8000-000000000004",
			parentID:    sharedFolderID,
			ownerID:     dashID,
			name:        "Inha-admission-checklist.csv",
			key:         "seed/files/inha-admission-checklist.csv",
			contentType: "text/csv",
			data: []byte(
				"Document,Required,Status,Notes\n" +
					"Passport scan,Yes,Received,Valid until 2031\n" +
					"High school transcript,Yes,Received,Apostilled\n" +
					"Bank certificate,Yes,Pending,Minimum USD 10000\n" +
					"Study plan,Yes,In review,Draft v2\n",
			),
			studentID:  strPtr(inha.accountID),
			contactID:  inha.contactID,
			schoolKey:  strPtr("inha-university"),
			schoolName: strPtr("Inha University"),
			stageID:    strPtr("DT1042_19:PREPARATION"),
		},
		{
			id:          "81000000-0000-4000-8000-000000000005",
			parentID:    sharedFolderID,
			ownerID:     dashID,
			name:        "Korea-uni-interview-notes.md",
			key:         "seed/files/korea-uni-interview-notes.md",
			contentType: "text/markdown",
			data: []byte(
				"# Korea University Interview Notes\n\n" +
					"- **Student:** Enkhjin Dorj (D2 Mongolia)\n" +
					"- **Program:** Computer Science\n" +
					"- **TOPIK:** II Level 4 (168 pts)\n\n" +
					"## Strengths\n" +
					"1. Clear study plan and portfolio.\n" +
					"2. Confident Korean introduction.\n",
			),
			studentID:  strPtr(korea.accountID),
			contactID:  korea.contactID,
			schoolKey:  strPtr("korea-university"),
			schoolName: strPtr("Korea University"),
			stageID:    strPtr("C7:EXECUTING"),
		},
		{
			id:          "81000000-0000-4000-8000-000000000006",
			parentID:    sharedFolderID,
			ownerID:     dashID,
			name:        "Hongik-tuition-estimate.pdf",
			key:         "seed/files/hongik-tuition-estimate.pdf",
			contentType: "application/pdf",
			data: buildSamplePDF("Hongik University Tuition Estimate", []string{
				"Student: Tuguldur Erdene (D2 Mongolia)",
				"Tuition (1 semester): KRW 4,650,000",
				"Application Fee: KRW 150,000",
				"Dormitory Deposit: KRW 1,200,000",
			}),
			studentID:  strPtr(hongik.accountID),
			contactID:  hongik.contactID,
			schoolKey:  strPtr("hongik-university"),
			schoolName: strPtr("Hongik University"),
			stageID:    strPtr("C7:PREPAYMENT_INVOICE"),
		},
		{
			id:          "81000000-0000-4000-8000-000000000007",
			parentID:    sharedFolderID,
			ownerID:     dashID,
			name:        "Team-onboarding-SOP.md",
			key:         "seed/files/team-onboarding-sop.md",
			contentType: "text/markdown",
			data: []byte(
				"# Staff File System Onboarding\n\n" +
					"1. Create a folder per semester or cohort.\n" +
					"2. Tag student-related files so they appear in **Student files**.\n" +
					"3. Share folders with your team instead of uploading duplicates.\n",
			),
		},
		{
			id:          "81000000-0000-4000-8000-000000000008",
			parentID:    privateFolderID,
			ownerID:     dashID,
			name:        "Visa-review-notes.txt",
			key:         "seed/files/visa-review-notes.txt",
			contentType: "text/plain",
			data: []byte(
				"Private consultant checklist:\n" +
					"- Verify bank statement issue date (< 30 days)\n" +
					"- Confirm apostille stamp on transcripts\n" +
					"- Double-check passport expiry (> 12 months)\n",
			),
		},
		{
			id:          "81000000-0000-4000-8000-000000000009",
			parentID:    teacherFolderID,
			ownerID:     teacherID,
			name:        "TOPIK-1B-syllabus.pdf",
			key:         "seed/files/topik-1b-syllabus.pdf",
			contentType: "application/pdf",
			data: buildSamplePDF("Korean Language 1B Syllabus", []string{
				"Class: 1B Evening (Mon - Wed 18:30)",
				"Textbook: Seoul National University Korean 1B",
				"Weeks 1-4: Grammar & Listening Basics",
				"Weeks 5-8: Practice Exams & Speaking",
			}),
			studentID:  strPtr(academy.accountID),
			contactID:  academy.contactID,
			schoolKey:  strPtr("gachon-university"),
			schoolName: strPtr("Gachon University"),
		},
		{
			id:          "81000000-0000-4000-8000-000000000010",
			parentID:    teacherFolderID,
			ownerID:     teacherID,
			name:        "Attendance-1B.csv",
			key:         "seed/files/attendance-1b.csv",
			contentType: "text/csv",
			data: []byte(
				"Student,Week1,Week2,Week3,Week4\n" +
					"Temuulen,Present,Present,Late,Present\n" +
					"Nomin,Present,Present,Present,Present\n" +
					"Anujin,Present,Absent,Present,Present\n",
			),
		},
	}

	for _, f := range files {
		if f.parentID == "" {
			continue
		}
		if err := putBlob(ctx, d, f.key, f.contentType, f.data); err != nil {
			return fmt.Errorf("seed fs file blob %s: %w", f.key, err)
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.fs_nodes
				(id, parent_id, kind, owner_id, created_by, name, object_key, content_type, size_bytes,
				 student_id, bitrix_contact_id, school_key, school_name, stage_id)
			values
				($1::uuid, $2::uuid, 'file', $3::uuid, $3::uuid, $4, $5, $6, $7,
				 $8::uuid, $9, $10, $11, $12)
			on conflict do nothing`,
			f.id, f.parentID, f.ownerID, f.name, f.key, f.contentType, int64(len(f.data)),
			f.studentID, f.contactID, f.schoolKey, f.schoolName, f.stageID); err != nil {
			return fmt.Errorf("seed fs file %s: %w", f.name, err)
		}
	}
	return nil
}

func ensureFolder(ctx context.Context, d *deps.Deps, id, ownerID, name string) (string, error) {
	if _, err := d.DB.Exec(ctx, `
		insert into app.fs_nodes (id, parent_id, kind, owner_id, created_by, name)
		values ($1::uuid, null, 'folder', $2::uuid, $2::uuid, $3)
		on conflict do nothing`, id, ownerID, name); err != nil {
		return "", fmt.Errorf("seed folder %s: %w", name, err)
	}
	var liveID string
	if err := d.DB.QueryRow(ctx, `
		select id::text from app.fs_nodes
		where owner_id = $1::uuid and parent_id is null and lower(name) = lower($2) and deleted_at is null
		limit 1`, ownerID, name).Scan(&liveID); err == nil {
		return liveID, nil
	}
	if _, err := d.DB.Exec(ctx, `
		update app.fs_nodes set deleted_at = null
		where id = $1::uuid and deleted_at is not null
			and not exists (
				select 1 from app.fs_nodes sib
				where sib.owner_id = $2::uuid and sib.parent_id is null and lower(sib.name) = lower($3) and sib.deleted_at is null
			)`, id, ownerID, name); err != nil {
		return "", fmt.Errorf("restore folder %s: %w", name, err)
	}
	err := d.DB.QueryRow(ctx, `
		select id::text from app.fs_nodes
		where owner_id = $1::uuid and parent_id is null and lower(name) = lower($2) and deleted_at is null
		limit 1`, ownerID, name).Scan(&liveID)
	if db.IsNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("lookup folder %s: %w", name, err)
	}
	return liveID, nil
}

func putBlob(ctx context.Context, d *deps.Deps, key, contentType string, data []byte) error {
	if !storage.Configured(d.Storage) {
		return nil
	}
	return d.Storage.Put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func pdfEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' || c == '(' || c == ')' {
			b.WriteByte('\\')
		}
		if c >= 32 && c <= 126 {
			b.WriteByte(c)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// buildSamplePDF constructs a minimal valid single-page PDF 1.4 using ASCII Helvetica text.
func buildSamplePDF(title string, lines []string) []byte {
	var stream strings.Builder
	stream.WriteString("BT\n/F1 18 Tf\n54 736 Td\n(")
	stream.WriteString(pdfEscape(title))
	stream.WriteString(") Tj\n/F1 12 Tf\n0 -32 Td\n")
	for _, line := range lines {
		stream.WriteString("(")
		stream.WriteString(pdfEscape(line))
		stream.WriteString(") Tj\n0 -20 Td\n")
	}
	stream.WriteString("ET\n")
	content := stream.String()

	objs := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>\nendobj\n",
		"4 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
		fmt.Sprintf("5 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(content), content),
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, obj := range objs {
		offsets[i+1] = buf.Len()
		buf.WriteString(obj)
	}
	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefOffset)
	return buf.Bytes()
}

// buildSamplePNG renders a small 480x300 card image suitable for image preview testing.
func buildSamplePNG(bg, accent color.RGBA) []byte {
	const w, h = 480, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			switch {
			case x < 24 || x >= w-24 || y < 24 || y >= h-24:
				img.SetRGBA(x, y, accent)
			case y >= 64 && y < 102 && x >= 48 && x < w-48:
				img.SetRGBA(x, y, accent)
			case x >= 48 && x < 168 && y >= 130 && y < 250:
				img.SetRGBA(x, y, accent)
			case x >= 196 && x < w-48 && (y >= 140 && y < 158 || y >= 176 && y < 194 || y >= 212 && y < 230):
				img.SetRGBA(x, y, accent)
			default:
				img.SetRGBA(x, y, bg)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

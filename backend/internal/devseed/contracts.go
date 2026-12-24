package devseed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// demoSignature is a drawn signature as the app's pad sends it (moves and lines), so the signed copy shows it.
const demoSignature = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 60" width="220" height="60"><path d="M12 42 L30 22 L48 16 L66 28 L82 36 L104 38 L128 24 L156 30 L180 36 L206 38" fill="none" stroke="#0B1F4D" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`

// signedContract is a contract a demo student has signed already.
type signedContract struct {
	id, studentID, signer string
	dealID                *int64
	classID               *string
	party                 contracts.Party
	pdfKey                string // the signed copy; "" for none
	paidReported          bool   // the student pressed «Төлбөр төлсөн»
	ago                   time.Duration
}

// seedSignedContract keeps the contract as if the student had read and signed it in the app: the company's own text
// (contracts.Render). A row an earlier seed made with a placeholder text gets the real one; anything else is left alone.
func seedSignedContract(ctx context.Context, d *deps.Deps, c signedContract) error {
	at := time.Now().Add(-c.ago)
	doc, err := contracts.Render(c.party, at)
	if err != nil {
		return err
	}
	version := contracts.TemplateVersion
	if c.classID != nil {
		version = contracts.TrainingTemplateVersion
	}
	body, err := json.Marshal(doc.Sections)
	if err != nil {
		return err
	}
	var key, sum *string
	var builtAt *time.Time
	if c.pdfKey != "" {
		pdf, err := contracts.BuildSignedPDF(ctx, contracts.Final{ContractID: c.id, Title: doc.Title, Version: version, Hash: doc.Hash(),
			DealID: c.dealID, Sections: doc.Sections, BuiltAt: at,
			Student: contracts.Signer{Role: "student", Name: c.signer, SVG: demoSignature, SignedAt: at, AccountID: c.studentID, Hash: doc.Hash()}}, nil)
		if err != nil {
			return err
		}
		if err := putBlob(ctx, d, c.pdfKey, "application/pdf", pdf); err != nil {
			return fmt.Errorf("seed contract blob %s: %w", c.pdfKey, err)
		}
		h := sha256Hex(pdf)
		key, sum, builtAt = &c.pdfKey, &h, &at
	}
	var reported *time.Time
	if c.paidReported {
		t := at.Add(c.ago / 2)
		reported = &t
	}
	if _, err := d.DB.Exec(ctx, `update app.student_contracts set template_version = $2, title = $3, body = $4, body_sha256 = $5,
			signature_svg = $6, signed_pdf_key = $7, signed_pdf_sha256 = $8, signed_pdf_at = $9
		where id = $1 and template_version = any('{demo-2026-12,demo-training-2026-12,draft-2026-12-training}')`,
		c.id, version, doc.Title, body, doc.Hash(), demoSignature, key, sum, builtAt); err != nil {
		return fmt.Errorf("seed contract %s: %w", c.id, err)
	}
	if _, err := d.DB.Exec(ctx, `insert into app.student_contracts
			(id, student_id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, bitrix_deal_id,
			 training_class_id, signed_pdf_key, signed_pdf_sha256, signed_pdf_at, payment_reported_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		on conflict do nothing`, c.id, c.studentID, version, doc.Title, body, doc.Hash(), c.signer, demoSignature, at, c.dealID,
		c.classID, key, sum, builtAt, reported); err != nil {
		return fmt.Errorf("seed contract %s: %w", c.id, err)
	}
	return nil
}

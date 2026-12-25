package contracts

// Building the signed copy (signedpdf.go) in the background: job contract.finalize, queued in the same transaction
// as each signature, the student's (contracts.go) and a guardian's (guardian.go). Each build is stored under a new
// key, numbered by how many signatures it carries, so the student-only copy stays after the guardian's is made.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type finalizeJob struct {
	ContractID string `json:"contractId"`
	// Fill: a contract the app set itself (a class's, or a demo or test student's), to make its Word file into a PDF.
	Fill *wordFill `json:"fill,omitempty"`
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindContractFinalize, func(ctx context.Context, p json.RawMessage) error {
		var in finalizeJob
		if err := json.Unmarshal(p, &in); err != nil {
			return err
		}
		return m.finalize(ctx, in.ContractID, in.Fill)
	})
}

var errNoOriginal = errors.New("signed contract: the PDF the student signed isn't kept, and Bitrix24 no longer has it")

// finalize builds and stores the signed copy of one contract row as it is now. Safe to run twice: a copy already
// stored for the same signatures is left as it is.
func (m *Module) finalize(ctx context.Context, contractID string, fill *wordFill) error {
	if !storage.Configured(m.d.Storage) {
		slog.WarnContext(ctx, "contract: no storage, signed copy not built", "contract", contractID)
		return nil
	}
	var (
		f         = Final{ContractID: contractID, BuiltAt: m.now()}
		studentID string
		body      []byte
		pdfKey    *string
		doneKey   *string
		birth     *time.Time
	)
	err := m.d.DB.QueryRow(ctx, `select c.student_id, c.template_version, c.title, c.body, c.body_sha256, c.signer_name,
			c.signature_svg, c.signed_at, coalesce(c.ip, ''), coalesce(c.user_agent, ''), c.bitrix_deal_id, c.pdf_key,
			c.signed_pdf_key, s.birth_date, coalesce(a.phone, a.email, '')
		from app.student_contracts c
		join app.students s on s.account_id = c.student_id
		join app.accounts a on a.id = c.student_id
		where c.id = $1`, contractID).
		Scan(&studentID, &f.Version, &f.Title, &body, &f.Hash, &f.Student.Name, &f.Student.SVG, &f.Student.SignedAt,
			&f.Student.IP, &f.Student.UserAgent, &f.DealID, &pdfKey, &doneKey, &birth, &f.Student.Contact)
	if db.IsNoRows(err) {
		return nil // gone (account purged): nothing to build
	}
	if err != nil {
		return err
	}
	f.Student.Role, f.Student.AccountID, f.Student.Hash = "student", studentID, f.Hash
	// Whether a guardian has to co-sign goes by the student's age when they signed.
	f.GuardianRequired = minor(birth, f.Student.SignedAt)
	if err := json.Unmarshal(body, &f.Sections); err != nil {
		return err
	}

	g := Signer{Role: "guardian"}
	err = m.d.DB.QueryRow(ctx, `select g.guardian_id, g.relation, g.signer_name, g.signature_svg, g.signed_at,
			coalesce(g.ip, ''), coalesce(g.user_agent, ''), g.body_sha256, coalesce(a.phone, a.email, '')
		from app.guardian_contract_signatures g join app.accounts a on a.id = g.guardian_id
		where g.contract_id = $1`, contractID).
		Scan(&g.AccountID, &g.Relation, &g.Name, &g.SVG, &g.SignedAt, &g.IP, &g.UserAgent, &g.Hash, &g.Contact)
	switch {
	case err == nil:
		f.Guardian = &g
	case !db.IsNoRows(err):
		return err
	}
	guardians := 0
	if f.Guardian != nil {
		guardians = 1
	}

	key := fmt.Sprintf("contracts/%s/%s-signed-%d.pdf", studentID, contractID, 1+guardians)
	if doneKey != nil && *doneKey == key {
		return nil
	}

	var original []byte
	if isBitrix(f.Version) {
		if original, err = m.originalPDF(ctx, studentID, contractID, f.Hash, pdfKey); err != nil {
			return err
		}
	} else if original, err = m.ownPDF(ctx, studentID, contractID, f.Title, pdfKey, fill.signed(body)); err != nil {
		return err
	}
	out, err := BuildSignedPDF(ctx, f, original)
	if err != nil {
		return err
	}
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(out), int64(len(out)), "application/pdf"); err != nil {
		return err
	}
	sum := sha256.Sum256(out)
	// Recorded only if the signatures are still the ones it was built from: a build for the student alone that
	// finishes after the guardian's must not replace it.
	_, err = m.d.DB.Exec(ctx, `update app.student_contracts set signed_pdf_key = $2, signed_pdf_sha256 = $3, signed_pdf_at = now()
		where id = $1 and $4 = (select count(*) from app.guardian_contract_signatures where contract_id = $1)`,
		contractID, key, hex.EncodeToString(sum[:]), guardians)
	return err
}

// ownPDF is a contract the app set itself as its Word file's PDF, made at the student's signature and kept for the
// parent's. nil = its text is set as pages instead (textPages): the class draft has no Word file, or no converter here.
func (m *Module) ownPDF(ctx context.Context, studentID, contractID, title string, pdfKey *string, fill *wordFill) ([]byte, error) {
	if pdfKey != nil && *pdfKey != "" {
		return m.d.Storage.Get(ctx, *pdfKey, maxPDF)
	}
	if fill == nil || m.d.ToPDF == nil {
		return nil, nil
	}
	pdf, ok, err := contractdoc.PDF(ctx, m.d.ToPDF, fill.Template, title, fill.Values)
	if err != nil || !ok {
		return nil, err
	}
	key := fmt.Sprintf("contracts/%s/%s.pdf", studentID, contractID)
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
		return nil, err
	}
	_, err = m.d.DB.Exec(ctx, `update app.student_contracts set pdf_key = $2 where id = $1`, contractID, key)
	return pdf, err
}

// originalPDF is the PDF the student signed: the copy kept in storage, else (if keeping it failed) the deal's
// contract as we have it now, as long as it is still the same PDF; that one is kept now.
func (m *Module) originalPDF(ctx context.Context, studentID, contractID, hash string, pdfKey *string) ([]byte, error) {
	if pdfKey != nil && *pdfKey != "" {
		pdf, err := m.d.Storage.Get(ctx, *pdfKey, maxPDF)
		if err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(pdf); hex.EncodeToString(sum[:]) != hash {
			return nil, fmt.Errorf("signed contract: the kept PDF %s doesn't match the signed hash", *pdfKey)
		}
		return pdf, nil
	}
	s, err := m.student(ctx, studentID)
	if err != nil {
		return nil, err
	}
	_, doc, err := m.offer(ctx, s, nil, false, true)
	if err != nil {
		return nil, err
	}
	if doc == nil || doc.Hash != hash {
		return nil, errNoOriginal
	}
	m.keepPDF(ctx, studentID, contractID, doc)
	if doc.PDF == nil { // our stored copy: not downloaded this time
		return m.d.Storage.Get(ctx, doc.Key, maxPDF)
	}
	return doc.PDF, nil
}

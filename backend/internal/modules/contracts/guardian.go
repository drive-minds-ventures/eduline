package contracts

// The guardian's side of the contract (Module 2 × contracts; written by Murun). A guardian with an active link
// reads the child's contract and, once the child has signed, co-signs the same copy (contract §8: students
// under 18 need a parent's signature). Read-only otherwise: a guardian never signs for the child.
//
// When staff void the child's contract (adminVoid), the co-signature row is not deleted: voiding is an update,
// so the row stays with the voided copy as its record. Lookups go through live, so the parent sees the
// contract as waiting for the child again and co-signs the next signed copy afresh.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

func (m *Module) guardianRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindGuardian))
		r.Get("/guardian/children/{studentID}/contract", httpx.H(m.guardianGet))
		r.Post("/guardian/children/{studentID}/contract/sign", httpx.H(m.guardianSign))
	})
}

type guardianSignatureOut struct {
	SignerName string    `json:"signerName"`
	Relation   string    `json:"relation"`
	SignedAt   time.Time `json:"signedAt"`
}

// guardianStateOut: waiting_child (the child hasn't signed; the text shows once they have, when the contract
// is ready) · ready (the child signed, the guardian can co-sign) · signed (both signed).
type guardianStateOut struct {
	Status            string                `json:"status"`
	ClassID           *string               `json:"classId,omitempty"`
	GuardianRequired  bool                  `json:"guardianRequired"`
	Contract          *contractOut          `json:"contract"`
	StudentSignature  *signatureOut         `json:"studentSignature"`
	GuardianSignature *guardianSignatureOut `json:"guardianSignature"`
	SignedDocumentURL string                `json:"signedDocumentUrl,omitempty"` // the signed copy as one PDF, once built
}

// relation returns the caller's active link to the student ("" = not their child).
func (m *Module) relation(ctx context.Context, guardianID, studentID string) (string, error) {
	var rel string
	err := m.d.DB.QueryRow(ctx, `select relation from app.guardian_links
		where guardian_id = $1 and student_id = $2 and status = 'active'`, guardianID, studentID).Scan(&rel)
	if db.IsNoRows(err) || isBadUUID(err) {
		return "", nil
	}
	return rel, err
}

// guardianSignature returns the co-signature on a contract row, if any.
func (m *Module) guardianSignature(ctx context.Context, contractID string) (*guardianSignatureOut, error) {
	var g guardianSignatureOut
	err := m.d.DB.QueryRow(ctx, `select signer_name, relation, signed_at from app.guardian_contract_signatures
		where contract_id = $1`, contractID).Scan(&g.SignerName, &g.Relation, &g.SignedAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// guardianState builds what the guardian sees. ok=false: not the caller's child (answer 404, as for anyone).
func (m *Module) guardianState(ctx context.Context, guardianID, studentID, explicitClassID, rawScope string) (out guardianStateOut, contractID, relation string, ok bool, err error) {
	scope, err := parseContractScope(rawScope)
	if err != nil {
		return out, "", "", true, err
	}
	relation, err = m.relation(ctx, guardianID, studentID)
	if err != nil || relation == "" {
		return out, "", "", false, err
	}
	s, err := m.student(ctx, studentID)
	if err != nil {
		return out, "", "", false, err
	}
	classID, isTraining, available, err := m.resolveScope(ctx, s, explicitClassID, scope)
	if err != nil {
		return out, "", relation, true, err
	}
	out = guardianStateOut{Status: "waiting_child", ClassID: classID, GuardianRequired: minor(s.party.BirthDate, m.now())}
	if !available {
		if scope == "" && strings.TrimSpace(explicitClassID) == "" {
			return m.guardianTrainingFallback(ctx, s, out, relation)
		}
		return out, "", relation, true, nil
	}
	if isTraining && classID == nil {
		if scope == "" {
			return m.guardianTrainingFallback(ctx, s, out, relation)
		}
		return out, "", relation, true, nil
	}
	done, _, err := m.current(ctx, s, classID)
	if err != nil {
		return out, "", relation, true, err
	}
	if done == nil {
		if !isTraining && scope == "" && strings.TrimSpace(explicitClassID) == "" {
			return m.guardianTrainingFallback(ctx, s, out, relation)
		}
		return out, "", relation, true, nil
	}
	contractID = done.ID
	out.Contract = m.signedOut(studentID, done)
	out.StudentSignature = &signatureOut{SignerName: done.SignerName, SignedAt: done.SignedAt}
	out.SignedDocumentURL = m.signedLink(studentID, done)
	if out.GuardianSignature, err = m.guardianSignature(ctx, contractID); err != nil {
		return out, contractID, relation, true, err
	}
	// Whether the co-signature is needed goes by the child's age when they signed.
	out.GuardianRequired = minor(s.party.BirthDate, done.SignedAt)
	out.Status = "ready"
	if out.GuardianSignature != nil {
		out.Status = "signed"
	}
	if !isTraining && scope == "" && strings.TrimSpace(explicitClassID) == "" && (out.Status != "ready" || !out.GuardianRequired) {
		if trOut, trCID, _, trOK, trErr := m.guardianTrainingFallback(ctx, s, out, relation); trErr != nil {
			return out, contractID, relation, true, trErr
		} else if trOK && trOut.Status == "ready" && trOut.GuardianRequired {
			return trOut, trCID, relation, true, nil
		}
	}
	return out, contractID, relation, true, nil
}

// guardianTrainingFallback surfaces a pending-guardian training contract when a higher/language minor
// enrolled in a training class and has no deal contract waiting for the parent's co-signature.
func (m *Module) guardianTrainingFallback(ctx context.Context, s student, base guardianStateOut, relation string) (out guardianStateOut, contractID, rel string, ok bool, err error) {
	if m.training == nil || s.party.Group == "academy" {
		return base, "", relation, true, nil
	}
	trClassID, err := m.training.ResolveContractClass(ctx, s.id, "")
	if err != nil || trClassID == nil {
		return base, "", relation, true, err
	}
	trDone, err := m.live(ctx, s.id, trClassID, nil)
	if err != nil || trDone == nil {
		return base, "", relation, true, err
	}
	if !minor(s.party.BirthDate, trDone.SignedAt) {
		return base, "", relation, true, nil
	}
	trContractID := trDone.ID
	gSig, err := m.guardianSignature(ctx, trContractID)
	if err != nil || gSig != nil {
		return base, "", relation, true, err
	}
	return guardianStateOut{
		Status:            "ready",
		ClassID:           trClassID,
		GuardianRequired:  true,
		Contract:          m.signedOut(s.id, trDone),
		StudentSignature:  &signatureOut{SignerName: trDone.SignerName, SignedAt: trDone.SignedAt},
		SignedDocumentURL: m.signedLink(s.id, trDone),
	}, trContractID, relation, true, nil
}

// GET /v1/guardian/children/{studentID}/contract
func (m *Module) guardianGet(w http.ResponseWriter, r *http.Request) error {
	out, _, _, ok, err := m.guardianState(r.Context(), auth.MustFrom(r.Context()).AccountID, chi.URLParam(r, "studentID"), r.URL.Query().Get("classId"), r.URL.Query().Get("scope"))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	return httpx.OK(w, out)
}

// POST /v1/guardian/children/{studentID}/contract/sign {version, hash, signerName, agreed, signature}: the same
// body as the child's signing, checked against the copy the child signed.
func (m *Module) guardianSign(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID := chi.URLParam(r, "studentID")
	var in signIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	explicitClassID, err := mergeContractParam(r.URL.Query().Get("classId"), in.ClassID, "classId")
	if err != nil {
		return err
	}
	scope, err := mergeContractParam(r.URL.Query().Get("scope"), in.Scope, "scope")
	if err != nil {
		return err
	}
	out, contractID, relation, ok, err := m.guardianState(r.Context(), p.AccountID, studentID, explicitClassID, scope)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.ErrNotFound
	}
	switch out.Status {
	case "waiting_child":
		return httpx.NewError(http.StatusUnprocessableEntity, "child_not_signed", "Your child hasn't signed the contract yet.")
	case "signed":
		return httpx.NewError(http.StatusConflict, "already_signed", "This contract is already co-signed.")
	}
	// Contract §8 asks for a parent's signature only when the child was under 18 when they signed (follow-up to
	// PR 68: the app hides the button for an adult child, and the server refuses the request too).
	if !out.GuardianRequired {
		return httpx.NewError(http.StatusUnprocessableEntity, "guardian_not_required", "Your child is 18 or over, so the contract doesn't need your signature.")
	}
	if in.Version != out.Contract.Version || in.Hash != out.Contract.Hash {
		return httpx.NewError(http.StatusConflict, "contract_changed", "The contract was updated. Read it again before signing.")
	}
	var deal *int64
	var signer string
	if err := m.d.DB.QueryRow(r.Context(), `select bitrix_deal_id, signer_name from app.student_contracts where id = $1`, contractID).
		Scan(&deal, &signer); err != nil {
		return err
	}
	tellStaff := func(pgx.Tx, string) error { return nil }
	if deal != nil {
		tellStaff = m.signedTodo(r.Context(), *deal, signer, true)
	}
	var id string
	var signedAt time.Time
	// The insert re-checks that the copy is still live, locking it so a void can't land in between: staff may
	// void it after guardianState read it, and a co-signature belongs on the copy the child signs next.
	err = pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if out.ClassID != nil && m.training != nil {
			if err := m.training.LockForSigning(r.Context(), tx, studentID, *out.ClassID, false); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(r.Context(), `insert into app.guardian_contract_signatures
			(contract_id, guardian_id, relation, signer_name, signature_svg, body_sha256, ip, user_agent)
			select c.id, $2, $3, $4, $5, $6, $7, $8 from app.student_contracts c
			where c.id = $1 and c.voided_at is null for share
			returning id, signed_at`,
			contractID, p.AccountID, relation, in.SignerName, in.svg(), out.Contract.Hash, httpx.IP(r), r.UserAgent()).
			Scan(&id, &signedAt); err != nil {
			return err
		}
		if out.ClassID != nil && m.training != nil {
			if err := m.training.OnContractCompleted(r.Context(), tx, studentID, *out.ClassID, signedAt, p.AccountID); err != nil {
				return err
			}
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "contract.guardian_sign", id, map[string]any{"contract": contractID, "hash": out.Contract.Hash, "classId": out.ClassID}); err != nil {
			return err
		}
		if err := m.notifyChild(r.Context(), tx, studentID, relation, out.ClassID); err != nil {
			return err
		}
		if err := tellStaff(tx, contractID); err != nil {
			return err
		}
		// The signed copy is built again with the guardian's signature; until then it is the student's alone.
		return jobs.EnqueueTx(r.Context(), tx, jobs.KindContractFinalize, finalizeJob{ContractID: contractID})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "already_signed", "This contract is already co-signed.")
	}
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusConflict, "contract_changed", "The contract was updated. Read it again before signing.")
	}
	if err != nil {
		return err
	}
	out.Status = "signed"
	out.GuardianSignature = &guardianSignatureOut{SignerName: in.SignerName, Relation: relation, SignedAt: signedAt}
	return httpx.OK(w, out)
}

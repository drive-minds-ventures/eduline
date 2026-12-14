package contracts

// The guardian's side of the contract (Module 2 × contracts; written by Murun). A guardian with an active link
// reads the child's contract and, once the child has signed, co-signs the same copy (contract §8: students
// under 18 need a parent's signature). Read-only otherwise: a guardian never signs for the child.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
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
	GuardianRequired  bool                  `json:"guardianRequired"`
	Contract          *contractOut          `json:"contract"`
	StudentSignature  *signatureOut         `json:"studentSignature"`
	GuardianSignature *guardianSignatureOut `json:"guardianSignature"`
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

// liveID is the id of the live (not voided) signed row, which the co-signature points at.
func (m *Module) liveID(ctx context.Context, studentID string) (string, error) {
	var id string
	err := m.d.DB.QueryRow(ctx, `select id from app.student_contracts where student_id = $1 and voided_at is null`, studentID).Scan(&id)
	if db.IsNoRows(err) {
		return "", nil
	}
	return id, err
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
func (m *Module) guardianState(ctx context.Context, guardianID, studentID string) (out guardianStateOut, contractID, relation string, ok bool, err error) {
	relation, err = m.relation(ctx, guardianID, studentID)
	if err != nil || relation == "" {
		return out, "", "", false, err
	}
	s, err := m.student(ctx, studentID)
	if err != nil {
		return out, "", "", false, err
	}
	out = guardianStateOut{Status: "waiting_child", GuardianRequired: minor(s.party.BirthDate, m.now())}
	done, err := m.live(ctx, studentID)
	if err != nil || done == nil {
		return out, "", relation, true, err
	}
	if contractID, err = m.liveID(ctx, studentID); err != nil {
		return out, "", relation, true, err
	}
	out.Contract = &contractOut{Version: done.Version, Draft: isDraft(done.Version), Hash: done.Hash, Title: done.Title, Sections: done.Sections}
	out.StudentSignature = &signatureOut{SignerName: done.SignerName, SignedAt: done.SignedAt}
	if out.GuardianSignature, err = m.guardianSignature(ctx, contractID); err != nil {
		return out, contractID, relation, true, err
	}
	out.Status = "ready"
	if out.GuardianSignature != nil {
		out.Status = "signed"
	}
	return out, contractID, relation, true, nil
}

// GET /v1/guardian/children/{studentID}/contract
func (m *Module) guardianGet(w http.ResponseWriter, r *http.Request) error {
	out, _, _, ok, err := m.guardianState(r.Context(), auth.MustFrom(r.Context()).AccountID, chi.URLParam(r, "studentID"))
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
	var in signIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	out, contractID, relation, ok, err := m.guardianState(r.Context(), p.AccountID, chi.URLParam(r, "studentID"))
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
	if in.Version != out.Contract.Version || in.Hash != out.Contract.Hash {
		return httpx.NewError(http.StatusConflict, "contract_changed", "The contract was updated. Read it again before signing.")
	}
	var id string
	var signedAt time.Time
	err = m.d.DB.QueryRow(r.Context(), `insert into app.guardian_contract_signatures
		(contract_id, guardian_id, relation, signer_name, signature_svg, body_sha256, ip, user_agent)
		values ($1, $2, $3, $4, $5, $6, $7, $8) returning id, signed_at`,
		contractID, p.AccountID, relation, in.SignerName, in.svg(), out.Contract.Hash, r.RemoteAddr, r.UserAgent()).
		Scan(&id, &signedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "already_signed", "This contract is already co-signed.")
	}
	if err != nil {
		return err
	}
	_ = audit.Log(r.Context(), m.d.DB, p.AccountID, "contract.guardian_sign", id, map[string]any{"contract": contractID, "hash": out.Contract.Hash})
	out.Status = "signed"
	out.GuardianSignature = &guardianSignatureOut{SignerName: in.SignerName, Relation: relation, SignedAt: signedAt}
	return httpx.OK(w, out)
}

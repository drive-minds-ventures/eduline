// Package contracts — the contract the student reads and signs in the app (journey step 5 "Гэрээ ба төлбөр",
// Bitrix24 stage 4.1 ГЭРЭЭ). The text is a draft in template.go; a signature keeps a snapshot of what was
// signed, the typed name and the drawn signature (app.student_contracts). Owner: Bel.
//
// Bitrix24: read only. The deal's contract fields (UF_CRM_1795160647816 …621745 …668496 …679776) are owned by
// eduline-forms (dictionary §9), so signing here writes none of them; see the TODO in sign().
package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// contractStages: the deal stages where the contract is out (4.1 ГЭРЭЭ) or already behind (4.2 fee, WON).
// From docs/bitrix-architecture/stages.csv. C3 (academy courses) has no contract stage yet.
var contractStages = map[string]bool{
	"C5:PREPARATION": true, "C5:PREPAYMENT_INVOICE": true, "C5:WON": true, // ХЭЛНИЙ БЭЛТГЭЛ (D-4)
	"C7:PREPAYMENT_INVOICE": true, "C7:EXECUTING": true, "C7:WON": true, // ҮНДСЭН АНГИ (mn)
	"C9:EXECUTING": true, "C9:PREPAYMENT_INVOICE": true, "C9:WON": true, // ҮНДСЭН АНГИ (kr)
}

type Module struct {
	d   *deps.Deps
	now func() time.Time
}

func New(d *deps.Deps) *Module { return &Module{d: d, now: time.Now} }

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/contract", httpx.H(m.get))
		r.Post("/contract/sign", httpx.H(m.sign))
	})
	m.guardianRoutes(r) // guardian.go: a parent reads and co-signs
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/students/{id}/contract", httpx.H(m.adminGet))
	r.With(auth.RequireStaff(auth.RoleEditor)).Post("/students/{id}/contract/void", httpx.H(m.adminVoid))
}

/* ───────────── read ───────────── */

type contractOut struct {
	Version  string    `json:"version"`
	Draft    bool      `json:"draft"`
	Hash     string    `json:"hash"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

type signatureOut struct {
	SignerName string    `json:"signerName"`
	SignedAt   time.Time `json:"signedAt"`
}

type stateOut struct {
	// not_ready: the consultant hasn't reached the contract stage · ready: sign it · signed: done.
	Status           string        `json:"status"`
	GuardianRequired bool          `json:"guardianRequired"`
	Contract         *contractOut  `json:"contract"`
	Signature        *signatureOut `json:"signature"`
	// GuardianSignature: a parent's co-signature on the signed copy (guardian.go), if any.
	GuardianSignature *guardianSignatureOut `json:"guardianSignature"`
}

type student struct {
	party     Party
	contactID *int64
	dealID    *int64
	demoStep  *int
}

func (m *Module) student(ctx context.Context, id string) (student, error) {
	var s student
	var group *string
	err := m.d.DB.QueryRow(ctx, `select first_name, last_name, birth_date, group_id, apply_from, bitrix_contact_id, bitrix_deal_id, demo_journey_step
		from app.students where account_id = $1`, id).
		Scan(&s.party.FirstName, &s.party.LastName, &s.party.BirthDate, &group, &s.party.ApplyFrom, &s.contactID, &s.dealID, &s.demoStep)
	if group != nil {
		s.party.Group = *group
	}
	return s, err
}

// minor: under 18 today. A guardian co-signs (contract §8) once the child has signed: guardian.go.
func minor(birth *time.Time, now time.Time) bool {
	return birth != nil && birth.AddDate(18, 0, 0).After(now)
}

// ready: the student's deal is at the contract stage or past it. Without Bitrix24 (local dev, tests) the
// contract is always open, so the screen can be tried; so it is for a seed-demo test account at step 5
// that has no deal (migration 00011).
func (m *Module) ready(ctx context.Context, s student) (bool, error) {
	if !m.d.Bitrix.Configured() {
		return true, nil
	}
	if s.dealID == nil && s.demoStep != nil && *s.demoStep >= 5 {
		return true, nil
	}
	if s.dealID == nil || s.contactID == nil {
		return false, nil
	}
	var deal map[string]any
	if err := m.d.Bitrix.Read(ctx, "crm.deal.get", map[string]any{"id": *s.dealID}, &deal); err != nil {
		return false, err
	}
	if fmt.Sprint(deal["CONTACT_ID"]) != strconv.FormatInt(*s.contactID, 10) {
		return false, nil
	}
	return contractStages[fmt.Sprint(deal["STAGE_ID"])], nil
}

type signed struct {
	Version, Title, SignerName, SignatureSVG, Hash string
	Sections                                       []Section
	SignedAt                                       time.Time
}

func (m *Module) live(ctx context.Context, studentID string) (*signed, error) {
	var s signed
	var body []byte
	err := m.d.DB.QueryRow(ctx, `select template_version, title, body, body_sha256, signer_name, signature_svg, signed_at
		from app.student_contracts where student_id = $1 and voided_at is null`, studentID).
		Scan(&s.Version, &s.Title, &body, &s.Hash, &s.SignerName, &s.SignatureSVG, &s.SignedAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &s.Sections); err != nil {
		return nil, err
	}
	return &s, nil
}

func isDraft(version string) bool { return strings.HasPrefix(version, "draft") }

// GET /v1/contract
func (m *Module) get(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	s, err := m.student(r.Context(), p.AccountID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	now := m.now()
	out := stateOut{Status: "not_ready", GuardianRequired: minor(s.party.BirthDate, now)}

	done, err := m.live(r.Context(), p.AccountID)
	if err != nil {
		return err
	}
	if done != nil {
		out.Status = "signed"
		out.Contract = &contractOut{Version: done.Version, Draft: isDraft(done.Version), Hash: done.Hash, Title: done.Title, Sections: done.Sections}
		out.Signature = &signatureOut{SignerName: done.SignerName, SignedAt: done.SignedAt}
		if id, err := m.liveID(r.Context(), p.AccountID); err != nil {
			return err
		} else if out.GuardianSignature, err = m.guardianSignature(r.Context(), id); err != nil {
			return err
		}
		return httpx.OK(w, out)
	}

	ok, err := m.ready(r.Context(), s)
	if err != nil {
		slog.ErrorContext(r.Context(), "contract: bitrix deal", "deal", s.dealID, "err", err)
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	if ok {
		doc := Render(s.party, now)
		out.Status = "ready"
		out.Contract = &contractOut{Version: TemplateVersion, Draft: Draft, Hash: doc.Hash(), Title: doc.Title, Sections: doc.Sections}
	}
	return httpx.OK(w, out)
}

/* ───────────── sign ───────────── */

// The pad sends one SVG path: absolute moves and lines only, e.g. "M10 20 L12.5 21 L14 23 M40 8 L41 9".
var pathRe = regexp.MustCompile(`^[ML0-9., \-]+$`)

const maxPath = 60_000

type signIn struct {
	Version    string `json:"version"`
	Hash       string `json:"hash"`
	SignerName string `json:"signerName"`
	Agreed     bool   `json:"agreed"`
	Signature  struct {
		Path   string `json:"path"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"signature"`
}

func (in *signIn) validate() error {
	in.SignerName = strings.Join(strings.Fields(in.SignerName), " ")
	if n := utf8.RuneCountInString(in.SignerName); n < 3 || n > 120 {
		return httpx.BadRequest("signerName: type your full name (3–120 characters)")
	}
	if !in.Agreed {
		return httpx.BadRequest("agreed must be true")
	}
	sig := in.Signature
	if sig.Width < 50 || sig.Width > 2000 || sig.Height < 50 || sig.Height > 2000 {
		return httpx.BadRequest("signature: width and height 50–2000")
	}
	if len(sig.Path) < 8 || len(sig.Path) > maxPath || !pathRe.MatchString(sig.Path) || !strings.HasPrefix(sig.Path, "M") {
		return httpx.BadRequest("signature: draw your signature")
	}
	return nil
}

func (in signIn) svg() string {
	s := in.Signature
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">`+
		`<path d="%s" fill="none" stroke="#0B1F4D" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`,
		s.Width, s.Height, s.Width, s.Height, s.Path)
}

// POST /v1/contract/sign {version, hash, signerName, agreed, signature:{path,width,height}}
func (m *Module) sign(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in signIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	s, err := m.student(r.Context(), p.AccountID)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if done, err := m.live(r.Context(), p.AccountID); err != nil {
		return err
	} else if done != nil {
		return httpx.NewError(http.StatusConflict, "already_signed", "You have already signed this contract.")
	}
	ok, err := m.ready(r.Context(), s)
	if err != nil {
		slog.ErrorContext(r.Context(), "contract: bitrix deal", "deal", s.dealID, "err", err)
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	if !ok {
		return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
	}
	// The text must be the one the student read: same version, same words (the date and name are in it, so a
	// contract opened yesterday needs a reload).
	doc := Render(s.party, m.now())
	if in.Version != TemplateVersion || in.Hash != doc.Hash() {
		return httpx.NewError(http.StatusConflict, "contract_changed", "The contract was updated. Read it again before signing.")
	}
	body, _ := json.Marshal(doc.Sections)
	var id string
	var signedAt time.Time
	err = m.d.DB.QueryRow(r.Context(), `insert into app.student_contracts
		(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, ip, user_agent, bitrix_deal_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) returning id, signed_at`,
		p.AccountID, TemplateVersion, doc.Title, body, doc.Hash(), in.SignerName, in.svg(), r.RemoteAddr, r.UserAgent(), s.dealID).
		Scan(&id, &signedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "already_signed", "You have already signed this contract.")
	}
	if err != nil {
		return err
	}
	_ = audit.Log(r.Context(), m.d.DB, p.AccountID, "contract.sign", id, map[string]any{"version": TemplateVersion, "hash": doc.Hash()})
	// TODO(Bel): tell the consultant. Planned: a timeline comment on the deal (crm.timeline.comment.add) with a
	// link to the signed copy in the staff dashboard. Don't write UF_CRM_1795160621745 (Гэрээ баталгаажсан):
	// eduline-forms owns it and trigger 149 moves a C9 deal to 4.2 on it — agree with the team first.
	return httpx.OK(w, stateOut{
		Status:           "signed",
		GuardianRequired: minor(s.party.BirthDate, m.now()),
		Contract:         &contractOut{Version: TemplateVersion, Draft: Draft, Hash: doc.Hash(), Title: doc.Title, Sections: doc.Sections},
		Signature:        &signatureOut{SignerName: in.SignerName, SignedAt: signedAt},
	})
}

/* ───────────── staff ───────────── */

// GET /admin/v1/students/{id}/contract: the live signed copy, with the signature SVG.
func (m *Module) adminGet(w http.ResponseWriter, r *http.Request) error {
	done, err := m.live(r.Context(), chi.URLParam(r, "id"))
	if err != nil && isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if done == nil {
		return httpx.ErrNotFound
	}
	var guardian map[string]any
	var gName, gRelation, gSVG string
	var gAt time.Time
	err = m.d.DB.QueryRow(r.Context(), `select g.signer_name, g.relation, g.signature_svg, g.signed_at
		from app.guardian_contract_signatures g join app.student_contracts c on c.id = g.contract_id
		where c.student_id = $1 and c.voided_at is null`, chi.URLParam(r, "id")).Scan(&gName, &gRelation, &gSVG, &gAt)
	if err == nil {
		guardian = map[string]any{"signerName": gName, "relation": gRelation, "signedAt": gAt, "signatureSvg": gSVG}
	} else if !db.IsNoRows(err) {
		return err
	}
	return httpx.OK(w, map[string]any{
		"version": done.Version, "draft": isDraft(done.Version), "hash": done.Hash, "title": done.Title, "sections": done.Sections,
		"signerName": done.SignerName, "signedAt": done.SignedAt, "signatureSvg": done.SignatureSVG,
		"guardianSignature": guardian,
	})
}

// POST /admin/v1/students/{id}/contract/void: staff cancel the signature so the student signs again
// (wrong details, new version). The row is kept, and so is a parent's co-signature on it: it stays with the
// voided copy, and the next copy the student signs needs a new one (guardian.go).
func (m *Module) adminVoid(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID := chi.URLParam(r, "id")
	var id string
	err := m.d.DB.QueryRow(r.Context(), `update app.student_contracts set voided_at = now(), voided_by = $2
		where student_id = $1 and voided_at is null returning id`, studentID, p.AccountID).Scan(&id)
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	_ = audit.Log(r.Context(), m.d.DB, p.AccountID, "contract.void", id, map[string]any{"student": studentID})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func isBadUUID(err error) bool {
	return err != nil && strings.Contains(err.Error(), "invalid input syntax for type uuid")
}

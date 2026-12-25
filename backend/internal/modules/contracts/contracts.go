// Package contracts — the contract the student reads and signs in the app (journey step 5 "Гэрээ ба төлбөр",
// Bitrix24 stage 4.1 ГЭРЭЭ). A demo or test student's is set by template.go; a signature keeps a snapshot of what was
// signed, the typed name and the drawn signature (app.student_contracts). Owner: Bel.
//
// Bitrix24: read only here. What a signature changes on the deal is written by the crm module (crm/confirm_signed.go).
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/chat"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// TrainingHook bridges optional Module 9 training enrollment state into contracts without creating an import cycle.
type TrainingHook interface {
	ResolveContractClass(ctx context.Context, studentID, explicitClassID string) (*string, error)
	TrainingOffer(ctx context.Context, studentID, classID string) (*TrainingTerms, error)
	PaymentDue(ctx context.Context, studentID, classID string) (bool, error)
	LockForSigning(ctx context.Context, tx pgx.Tx, studentID, classID string, requireOpen bool) error
	OnContractCompleted(ctx context.Context, tx pgx.Tx, studentID, classID string, signedAt time.Time, actorID string) error
	OnContractVoided(ctx context.Context, tx pgx.Tx, studentID, classID string) error
}

type Module struct {
	d        *deps.Deps
	crm      bitrix.Reader // our copy of the CRM where it can answer, else Bitrix24
	now      func() time.Time
	training TrainingHook
	chat     *chat.Module // where "I've paid" reaches the consultant (payment.go)
	notify   Notifier     // pushes around the guardian's co-signature (notify.go); nil sends none
	staff    Staff        // the deal's consultant and who may open a student (crm.Module)
}

// Staff is the staff side of a contract.
type Staff interface {
	StaffTodos
	StaffDetails
	// ReadsStudent: may this person open the student (crm/student_access.go)?
	ReadsStudent(r *http.Request, studentID string) (bool, error)
}

// StaffTodos tells staff that a deal's contract is signed by everyone who must, and takes it back when it is voided.
// ContractSigned reads the deal first and returns the step to run in the signature's transaction.
type StaffTodos interface {
	ContractSigned(ctx context.Context, dealID int64, signer string, withParent bool) func(tx pgx.Tx, contractID string) error
	ContractVoided(ctx context.Context, tx pgx.Tx, contractID, by string) error
}

// StaffDetails: what a training contract prints that only the student or the CRM knows (crm/training_details.go).
type StaffDetails interface {
	TrainingDetails(ctx context.Context, studentID string) (crm.TrainingDetails, error)
	SaveTrainingDetails(ctx context.Context, studentID, registrationNo, parentPhone string) error
}

// New: notify sends the pushes around the guardian's co-signature (notify.go); nil (tests, tools) sends none.
func New(d *deps.Deps, crm bitrix.Reader, training TrainingHook, notify Notifier, chatMod *chat.Module, staff Staff) *Module {
	return &Module{d: d, crm: crm, now: time.Now, training: training, notify: notify, chat: chatMod, staff: staff}
}

func (m *Module) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/contract", httpx.H(m.get))
		r.Post("/contract/sign", httpx.H(m.sign))
		r.Post("/contract/payment-reported", httpx.H(m.paymentReported))
		r.Put("/contract/training-details", httpx.H(m.putTrainingDetails)) // training.go
	})
	m.guardianRoutes(r) // guardian.go: a parent reads and co-signs
}

func (m *Module) AdminRoutes(r chi.Router) {
	one := crm.GuardStudent(m.staff.ReadsStudent)
	r.With(one).Get("/students/{id}/contract", httpx.H(m.adminGet))
	r.With(auth.RequireStaff(auth.RoleEditor, auth.RoleConsultant), one).Post("/students/{id}/contract/void", httpx.H(m.adminVoid))
}

/* ───────────── read ───────────── */

type contractOut struct {
	Version  string    `json:"version"`
	Draft    bool      `json:"draft"`
	Hash     string    `json:"hash"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
	// DocumentURL: the contract is the document Bitrix24 generated (a PDF behind this public page) and Sections
	// is empty. The app opens it; Hash is the PDF's.
	DocumentURL string `json:"documentUrl,omitempty"`
	// PartyName: the student's name as the contract prints it, so the app can warn when they type another one.
	PartyName string              `json:"partyName,omitempty"`
	fill      *wordFill           // the app's own contract's
	details   *trainingDetailsOut // a real student's class contract's
	fee       *int                // and the monthly fee it names
}

type signatureOut struct {
	SignerName string    `json:"signerName"`
	SignedAt   time.Time `json:"signedAt"`
}

type stateOut struct {
	// not_ready: the consultant hasn't reached the contract stage · ready: sign it · pending_guardian: signed by a
	// student under 18, waiting for a parent's co-signature (guardian.go) · signed: done.
	Status string `json:"status"`
	// Needs: what the student must do before they can sign (the under-18 rule, MU-1). birth_date: the contract
	// depends on their age and we don't know it · guardian: under 18 with no parent or guardian invited yet, so
	// nobody could co-sign · training_details: the class contract still needs TrainingDetails (only for an app that
	// asks with ?details=1). Absent when they can sign, and once they have.
	Needs string `json:"needs,omitempty"`
	// TrainingDetails: the register number and parent's phone the class contract prints, to fill in or correct before
	// signing (PUT /contract/training-details).
	TrainingDetails  *trainingDetailsOut `json:"trainingDetails,omitempty"`
	ClassID          *string             `json:"classId,omitempty"`
	GuardianRequired bool                `json:"guardianRequired"`
	Contract         *contractOut        `json:"contract"`
	Signature        *signatureOut       `json:"signature"`
	// GuardianSignature: a parent's co-signature on the signed copy (guardian.go), if any.
	GuardianSignature *guardianSignatureOut `json:"guardianSignature"`
	// SignedDocumentURL: the signed copy as one PDF (the contract, a signature page, an audit page), once built
	// (final.go). Like documentUrl, a path on this API that works for an hour.
	SignedDocumentURL string `json:"signedDocumentUrl,omitempty"`
	// Confirmed: the contract is valid: everyone has signed it, paid or not.
	Confirmed bool `json:"confirmed,omitempty"`
	// Payment: where to transfer the fee, once everyone has signed and until staff confirm it (payment.go).
	InvoiceRef string      `json:"invoiceRef,omitempty"`
	Payment    *paymentOut `json:"payment,omitempty"`
}

type student struct {
	id        string
	party     Party
	contactID *int64
	dealID    *int64
	demoStep  *int
	// asksDetails: the app this student is on can ask for the class contract's missing details (?details=1).
	asksDetails bool
}

// demoDraft: a seed-demo account at step 5 signs the contract the app sets itself: without a deal, or on a course, whose deals
// have no contract stage.
func (s student) demoDraft() bool {
	return s.demoStep != nil && *s.demoStep >= 5 && (s.dealID == nil || s.party.Group == "academy")
}

func (m *Module) student(ctx context.Context, id string) (student, error) {
	s := student{id: id}
	var group *string
	err := m.d.DB.QueryRow(ctx, `select first_name, last_name, birth_date, group_id, apply_from, bitrix_contact_id, bitrix_deal_id, demo_journey_step
		from app.students where account_id = $1`, id).
		Scan(&s.party.FirstName, &s.party.LastName, &s.party.BirthDate, &group, &s.party.ApplyFrom, &s.contactID, &s.dealID, &s.demoStep)
	if group != nil {
		s.party.Group = *group
	}
	return s, err
}

// minor: under 18 at that moment. A guardian co-signs (contract §8) once the child has signed: guardian.go. For a
// signed contract the moment is when the child signed, so turning 18 afterwards doesn't change what it needs.
func minor(birth *time.Time, at time.Time) bool {
	return birth != nil && birth.AddDate(18, 0, 0).After(at)
}

// needs: what stands between the student and signing (stateOut.Needs): their birth date, or, under 18, a parent or
// guardian invited in the app (invited is enough: they co-sign after accepting). A seed-demo account signing the
// app's own contract is let through: it has no real age.
func (m *Module) needs(ctx context.Context, s student, now time.Time) (string, error) {
	if s.demoDraft() {
		return "", nil
	}
	if s.party.BirthDate == nil {
		return "birth_date", nil
	}
	if !minor(s.party.BirthDate, now) {
		return "", nil
	}
	var linked bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.guardian_links where student_id = $1 and status <> 'revoked')`,
		s.id).Scan(&linked); err != nil {
		return "", err
	}
	if !linked {
		return "guardian", nil
	}
	return "", nil
}

// signedStatus: a contract a minor signed counts as signed once a guardian has co-signed it.
func signedStatus(guardianRequired, guardianSigned bool) string {
	if guardianRequired && !guardianSigned {
		return "pending_guardian"
	}
	return "signed"
}

func parseContractScope(raw string) (string, error) {
	scope := strings.TrimSpace(raw)
	if scope != "" && scope != "training" && scope != "deal" {
		return "", httpx.BadRequest("scope must be training or deal")
	}
	return scope, nil
}

func mergeContractParam(qVal, bodyVal, name string) (string, error) {
	qVal, bodyVal = strings.TrimSpace(qVal), strings.TrimSpace(bodyVal)
	if qVal != "" && bodyVal != "" && qVal != bodyVal {
		return "", httpx.BadRequest(name + " in query and body must match")
	}
	if qVal != "" {
		return qVal, nil
	}
	return bodyVal, nil
}

// resolveScope maps (explicitClassID, scope) to (classID, isTraining, available).
// When available is false (e.g. scope=deal on an academy-only student), callers must not fall back to a deal or draft.
func (m *Module) resolveScope(ctx context.Context, s student, explicitClassID, rawScope string) (classID *string, isTraining, available bool, err error) {
	scope, err := parseContractScope(rawScope)
	if err != nil {
		return nil, false, false, err
	}
	explicitClassID = strings.TrimSpace(explicitClassID)
	if explicitClassID != "" {
		if scope == "deal" {
			return nil, false, false, httpx.BadRequest("classId cannot be used with scope=deal")
		}
		if m.training == nil {
			return nil, true, false, httpx.ErrNotFound
		}
		cid, err := m.training.ResolveContractClass(ctx, s.id, explicitClassID)
		return cid, true, cid != nil, err
	}
	if scope == "training" {
		if m.training == nil {
			return nil, true, false, nil
		}
		cid, err := m.training.ResolveContractClass(ctx, s.id, "")
		if err != nil {
			return nil, true, false, err
		}
		return cid, true, cid != nil, nil
	}
	if scope == "deal" {
		var allowed bool
		if err := m.d.DB.QueryRow(ctx, `
			select exists (select 1 from app.student_programs
				where student_id = $1 and group_id in ('language', 'higher') and status = 'active')
			or exists (select 1 from app.student_contracts
				where student_id = $1 and training_class_id is null and voided_at is null)`, s.id).Scan(&allowed); err != nil {
			return nil, false, false, err
		}
		if !allowed {
			return nil, false, false, nil
		}
		return nil, false, true, nil
	}
	if s.party.Group == "academy" {
		if m.training == nil {
			if s.demoDraft() {
				return nil, false, true, nil
			}
			return nil, true, false, nil
		}
		cid, err := m.training.ResolveContractClass(ctx, s.id, "")
		if err != nil {
			return nil, true, false, err
		}
		if cid == nil && s.demoDraft() {
			return nil, false, true, nil
		}
		return cid, true, cid != nil, nil
	}
	return nil, false, true, nil
}

// offer: the contract the student can sign now, or nil while there is none. For training enrollments it renders
// the class's contract itself (training.go). For study-abroad deals it exists once
// the student's deal is at the contract stage or past it, and it is the PDF Bitrix24 generated for the deal
// (bitrixdoc.go). Without Bitrix24 (local dev, tests), and for a seed-demo test account at step 5 that has no
// deal (migration 00011), it is the company's contract with made-up values where we know none (template.go), so the screen can be tried. fresh
// re-reads the PDF instead of using the copy fetched in the last few minutes.
func (m *Module) offer(ctx context.Context, s student, classID *string, isTraining, fresh bool) (*contractOut, *bitrixDoc, error) {
	if isTraining {
		if classID == nil || m.training == nil {
			return nil, nil, nil
		}
		terms, err := m.training.TrainingOffer(ctx, s.id, *classID)
		if err != nil || terms == nil {
			return nil, nil, err
		}
		party := s.party
		party.Training = terms
		if s.demoStep != nil {
			return ownContract(TrainingTemplateVersion, party, m.now())
		}
		// The company's contract with nothing made up in it, on the demo portal too.
		c, err := m.trainingContract(ctx, s, party)
		if err == nil && c == nil && m.testStudent(s) {
			return ownContract(TrainingTemplateVersion, party, m.now())
		}
		return c, nil, err
	}
	if !m.d.Bitrix.Configured() && m.d.Config.IsProd() && s.demoStep == nil {
		return nil, nil, nil // a real student never gets made-up values
	}
	if !m.d.Bitrix.Configured() || s.demoDraft() {
		return ownContract(TemplateVersion, s.party, m.now())
	}
	deal, category, err := m.contractDeal(ctx, s)
	if err != nil || deal == nil {
		return nil, nil, err
	}
	// At the contract stage, the contract is the one Bitrix24 generated; until the robot has made it there is
	// nothing to sign. The student opens it through our own short-lived link (doclink.go).
	doc, err := m.document(ctx, *s.dealID, strconv.Itoa(category), fresh)
	if err != nil {
		return nil, nil, err
	}
	if doc == nil {
		return nil, nil, nil
	}
	return &contractOut{Version: doc.version(), Hash: doc.Hash, Title: doc.Title, Sections: []Section{}, DocumentURL: m.docLink(s.id, doc.Hash),
		PartyName: m.contactName(ctx, *s.contactID)}, doc, nil
}

// testStudent: one whose contract may have made-up values in it. Never a real student's.
func (m *Module) testStudent(s student) bool {
	return s.demoStep != nil || m.d.Config.BitrixDemo || (!m.d.Bitrix.Configured() && !m.d.Config.IsProd())
}

// ownContract is the company's contract set by the app itself (template.go).
func ownContract(version string, p Party, now time.Time) (*contractOut, *bitrixDoc, error) {
	doc, fill, err := render(p, now.In(ulaanbaatar))
	if err != nil {
		return nil, nil, err
	}
	return &contractOut{Version: version, Hash: doc.Hash(), Title: doc.Title, Sections: doc.Sections, PartyName: p.knownName(), fill: fill}, nil, nil
}

// contactName is the name a deal's contract prints: its contact's. "" when it can't be read: the app then warns of nothing.
func (m *Module) contactName(ctx context.Context, id int64) string {
	var c struct {
		LastName string `json:"LAST_NAME"`
		Name     string `json:"NAME"`
	}
	if err := m.crm.Read(ctx, "crm.contact.get", map[string]any{"id": id}, &c); err != nil {
		slog.WarnContext(ctx, "contract: the name on it not read", "err", err)
		return ""
	}
	return strings.Join(strings.Fields(c.LastName+" "+c.Name), " ")
}

type signed struct {
	ID, Version, Title, SignerName, SignatureSVG, Hash string
	Sections                                           []Section
	SignedAt                                           time.Time
	PDFKey                                             string // the signed PDF in storage, if kept
	SignedKey                                          string // the signed copy with signature and audit pages, once built
}

func isBitrix(version string) bool { return strings.HasPrefix(version, "bitrix-") }

// signedOut is a signed copy as the app shows it; a Bitrix24 PDF gets a fresh link (doclink.go).
func (m *Module) signedOut(studentID string, s *signed) *contractOut {
	c := &contractOut{Version: s.Version, Draft: isDraft(s.Version), Hash: s.Hash, Title: s.Title, Sections: s.Sections}
	if isBitrix(s.Version) {
		c.DocumentURL = m.docLink(studentID, s.Hash)
	}
	return c
}

func scanSigned(row pgx.Row) (*signed, error) {
	var s signed
	var body []byte
	var pdfKey, signedKey *string
	err := row.Scan(&s.ID, &s.Version, &s.Title, &body, &s.Hash, &s.SignerName, &s.SignatureSVG, &s.SignedAt, &pdfKey, &signedKey)
	if pdfKey != nil {
		s.PDFKey = *pdfKey
	}
	if signedKey != nil {
		s.SignedKey = *signedKey
	}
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

// live is the student's signed contract: a class's, or that of the deal they are on now. A student who applies again has
// one per deal; forDeal nil is any of them, the newest first.
func (m *Module) live(ctx context.Context, studentID string, classID *string, forDeal *int64) (*signed, error) {
	const cols = `select id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, pdf_key, signed_pdf_key
		from app.student_contracts `
	if classID == nil {
		return scanSigned(m.d.DB.QueryRow(ctx, cols+`where student_id = $1 and training_class_id is null and voided_at is null
			and ($2::bigint is null or bitrix_deal_id is null or bitrix_deal_id = $2) order by signed_at desc limit 1`, studentID, forDeal))
	}
	return scanSigned(m.d.DB.QueryRow(ctx, cols+`where student_id = $1 and training_class_id = $2 and voided_at is null`, studentID, *classID))
}

// current is the signed contract to show: that of the deal the student is on now, else the newest of an earlier deal.
func (m *Module) current(ctx context.Context, s student, classID *string) (done *signed, earlier bool, err error) {
	if done, err = m.live(ctx, s.id, classID, s.dealID); err != nil || done != nil || classID != nil || s.dealID == nil {
		return done, false, err
	}
	done, err = m.live(ctx, s.id, nil, nil)
	return done, done != nil, err
}

// askedDeal: ?dealId= on the staff routes, for the contract of one of the student's deals; without it the deal they are
// on now.
func askedDeal(r *http.Request, now *int64) (*int64, error) {
	v := r.URL.Query().Get("dealId")
	if v == "" {
		return now, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil, httpx.BadRequest("dealId")
	}
	return &id, nil
}

func (m *Module) liveByHash(ctx context.Context, studentID, hash string) (*signed, error) {
	return scanSigned(m.d.DB.QueryRow(ctx, `select id, template_version, title, body, body_sha256, signer_name, signature_svg, signed_at, pdf_key, signed_pdf_key
		from app.student_contracts where student_id = $1 and body_sha256 = $2 and voided_at is null
		order by signed_at desc limit 1`, studentID, hash))
}

func isDraft(version string) bool { return strings.HasPrefix(version, "draft") }

// GET /v1/contract
func (m *Module) get(w http.ResponseWriter, r *http.Request) error {
	out, _, err := m.state(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// state is the signed-in student's contract for ?classId= and ?scope=, and the id of its signed copy ("" = unsigned).
func (m *Module) state(r *http.Request) (out stateOut, contractID string, err error) {
	p := auth.MustFrom(r.Context())
	s, err := m.student(r.Context(), p.AccountID)
	if db.IsNoRows(err) {
		return out, "", httpx.ErrNotFound
	}
	if err != nil {
		return out, "", err
	}
	s.asksDetails = r.URL.Query().Get("details") == "1"
	classID, isTraining, available, err := m.resolveScope(r.Context(), s, r.URL.Query().Get("classId"), r.URL.Query().Get("scope"))
	if err != nil {
		return out, "", err
	}
	now := m.now()
	out = stateOut{Status: "not_ready", ClassID: classID, GuardianRequired: minor(s.party.BirthDate, now)}
	if out.Needs, err = m.needs(r.Context(), s, now); err != nil {
		return out, "", err
	}
	if !available || (isTraining && classID == nil) {
		return out, "", nil
	}

	done, earlier, err := m.current(r.Context(), s, classID)
	if err != nil {
		return out, "", err
	}
	if earlier { // they applied again: the first deal's contract shows until the new one is there to sign
		if next, _, err := m.offer(r.Context(), s, classID, isTraining, false); err == nil && next != nil {
			done = nil
		}
	}
	if done != nil {
		out.Contract = m.signedOut(p.AccountID, done)
		out.Signature = &signatureOut{SignerName: done.SignerName, SignedAt: done.SignedAt}
		out.SignedDocumentURL = m.signedLink(p.AccountID, done)
		if out.GuardianSignature, err = m.guardianSignature(r.Context(), done.ID); err != nil {
			return out, "", err
		}
		out.GuardianRequired = minor(s.party.BirthDate, done.SignedAt)
		out.Status = signedStatus(out.GuardianRequired, out.GuardianSignature != nil)
		if out.Status == "signed" && earlier {
			out.Confirmed = true
		} else if out.Status == "signed" {
			var pay *paymentOut
			if pay, out.Confirmed, err = m.payment(r.Context(), s, classID, done.ID); err != nil {
				return out, "", err
			}
			if m.d.Config.BitrixDemo && m.d.Config.QPay.Mode == "mock" || m.d.Config.QPay.Mode == "bank" {
				err = m.d.DB.QueryRow(r.Context(), `select coalesce((select reference from app.qpay_invoices
 where mode=$4 and student_id=$1 and journey->>'Entity'='2' and
 (($2::text is not null and journey->>'Class'=$2) or ($2 is null and journey->>'Deal'=$3::bigint::text and journey->>'Class'=''))
 order by created_at desc limit 1),'')`, s.id, classID, s.dealID, m.d.Config.QPay.Mode).Scan(&out.InvoiceRef)
				if err != nil || out.InvoiceRef != "" {
					return out, done.ID, err
				}
			}
			out.Payment = pay
		}
		return out, done.ID, nil
	}

	offer, _, err := m.offer(r.Context(), s, classID, isTraining, false)
	if err != nil {
		if isTraining {
			return out, "", err
		}
		slog.ErrorContext(r.Context(), "contract: bitrix deal", "deal", s.dealID, "err", err)
		return out, "", httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	if offer != nil {
		out.Status = "ready"
		out.Contract = offer
		if out.TrainingDetails = offer.details; offer.missingDetails() && out.Needs == "" {
			out.Needs = "training_details"
		}
	}
	return out, "", nil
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
	ClassID    string `json:"classId,omitempty"`
	Scope      string `json:"scope,omitempty"`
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
	explicitClassID, err := mergeContractParam(r.URL.Query().Get("classId"), in.ClassID, "classId")
	if err != nil {
		return err
	}
	scope, err := mergeContractParam(r.URL.Query().Get("scope"), in.Scope, "scope")
	if err != nil {
		return err
	}
	classID, isTraining, available, err := m.resolveScope(r.Context(), s, explicitClassID, scope)
	if err != nil {
		return err
	}
	if !available || (isTraining && classID == nil) {
		return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
	}
	if done, err := m.live(r.Context(), p.AccountID, classID, s.dealID); err != nil {
		return err
	} else if done != nil {
		return httpx.NewError(http.StatusConflict, "already_signed", "You have already signed this contract.")
	}
	switch needs, err := m.needs(r.Context(), s, m.now()); {
	case err != nil:
		return err
	case needs == "birth_date":
		return httpx.NewError(http.StatusConflict, "birth_date_required", "Гэрээнд гарын үсэг зурахын өмнө төрсөн огноогоо оруулна уу.")
	case needs == "guardian":
		return httpx.NewError(http.StatusConflict, "guardian_required",
			"18 нас хүрээгүй тул эхлээд эцэг, эх эсвэл асран хамгаалагчаа Eduline аппад урина уу. Тэд гэрээг тань хамт баталгаажуулна.")
	}
	// What the student signs must be what they read: same version, same hash. The app's own has the date and name
	// in it, so one opened yesterday needs a reload; a Bitrix24 PDF is read again now, so a contract staff
	// regenerated since needs reading again (while Bitrix24 is down, the copy we hold counts: bitrixdoc.go).
	s.asksDetails = in.Version == TrainingTemplateVersion // the draft an older app showed is offered again as that
	offer, doc, err := m.offer(r.Context(), s, classID, isTraining, true)
	if err != nil {
		if isTraining {
			return err
		}
		slog.ErrorContext(r.Context(), "contract: bitrix deal", "deal", s.dealID, "err", err)
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	if offer == nil {
		return httpx.NewError(http.StatusUnprocessableEntity, "not_ready", "Your contract isn't ready yet.")
	}
	if offer.missingDetails() {
		return httpx.NewError(http.StatusConflict, "training_details_required", "Гэрээнд гарын үсэг зурахын өмнө регистрийн дугаар, эцэг эхийн утсаа оруулна уу.")
	}
	if in.Version != offer.Version || in.Hash != offer.Hash {
		return httpx.NewError(http.StatusConflict, "contract_changed", "The contract was updated. Read it again before signing.")
	}
	body, _ := json.Marshal(offer.Sections)
	var docURL *string // the document's own public link in Bitrix24, if it has one, for staff
	if doc != nil && doc.URL != "" {
		docURL = &doc.URL
	}
	var dealID *int64
	if !isTraining {
		dealID = s.dealID
	}
	tellStaff := func(pgx.Tx, string) error { return nil }
	if dealID != nil && !minor(s.party.BirthDate, m.now()) { // under 18: when the parent has signed too (guardian.go)
		tellStaff = m.signedTodo(r.Context(), *dealID, in.SignerName, false)
	}
	var id string
	var signedAt time.Time
	// The signature and its audit row are one record: both are written, or neither.
	err = pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if classID != nil && m.training != nil {
			if err := m.training.LockForSigning(r.Context(), tx, p.AccountID, *classID, true); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(r.Context(), `insert into app.student_contracts
			(student_id, template_version, title, body, body_sha256, signer_name, signature_svg, ip, user_agent, bitrix_deal_id, document_url, training_class_id, fee_amount)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) returning id, signed_at`,
			p.AccountID, offer.Version, offer.Title, body, offer.Hash, in.SignerName, in.svg(), httpx.IP(r), r.UserAgent(), dealID, docURL, classID, offer.fee).
			Scan(&id, &signedAt); err != nil {
			return err
		}
		if classID != nil && !minor(s.party.BirthDate, signedAt) && m.training != nil {
			if err := m.training.OnContractCompleted(r.Context(), tx, p.AccountID, *classID, signedAt, p.AccountID); err != nil {
				return err
			}
		}
		if err := audit.Log(r.Context(), tx, p.AccountID, "contract.sign", id, map[string]any{"version": offer.Version, "hash": offer.Hash, "classId": classID}); err != nil {
			return err
		}
		if minor(s.party.BirthDate, signedAt) {
			if err := m.notifyGuardians(r.Context(), tx, p.AccountID, s.party.FirstName, classID); err != nil {
				return err
			}
		}
		if err := tellStaff(tx, id); err != nil {
			return err
		}
		return jobs.EnqueueTx(r.Context(), tx, jobs.KindContractFinalize, finalizeJob{ContractID: id, Fill: offer.fill.queued()})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "already_signed", "You have already signed this contract.")
	}
	if err != nil {
		return err
	}
	if doc != nil {
		m.keepPDF(r.Context(), p.AccountID, id, doc)
	}
	// Staff hear of it from their to-do (signedTodo). In Seoul (C9) it also counts as the confirmation the e-mailed link asks
	// for, so the deal goes on to 4.2 (crm/confirm_signed.go).
	guardianRequired := minor(s.party.BirthDate, signedAt)
	return httpx.OK(w, stateOut{
		Status:           signedStatus(guardianRequired, false),
		ClassID:          classID,
		GuardianRequired: guardianRequired,
		Contract:         offer,
		Signature:        &signatureOut{SignerName: in.SignerName, SignedAt: signedAt},
	})
}

// signedTodo is the step that tells the deal's consultant the contract is signed, for the signature's transaction.
func (m *Module) signedTodo(ctx context.Context, deal int64, signer string, withParent bool) func(tx pgx.Tx, contractID string) error {
	if m.staff == nil {
		return func(pgx.Tx, string) error { return nil }
	}
	return m.staff.ContractSigned(ctx, deal, signer, withParent)
}

/* ───────────── staff ───────────── */

// GET /admin/v1/students/{id}/contract: the live signed copy, with the signature SVG.
func (m *Module) adminGet(w http.ResponseWriter, r *http.Request) error {
	studentID := chi.URLParam(r, "id")
	st, err := m.student(r.Context(), studentID)
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	classID, isTraining, available, err := m.resolveScope(r.Context(), st, r.URL.Query().Get("classId"), r.URL.Query().Get("scope"))
	if err != nil {
		return err
	}
	if !available || (isTraining && classID == nil) {
		return httpx.ErrNotFound
	}
	if st.dealID, err = askedDeal(r, st.dealID); err != nil {
		return err
	}
	done, _, err := m.current(r.Context(), st, classID)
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
		from app.guardian_contract_signatures g
		where g.contract_id = $1`, done.ID).Scan(&gName, &gRelation, &gSVG, &gAt)
	if err == nil {
		guardian = map[string]any{"signerName": gName, "relation": gRelation, "signedAt": gAt, "signatureSvg": gSVG}
	} else if !db.IsNoRows(err) {
		return err
	}
	required := minor(st.party.BirthDate, done.SignedAt)
	res := map[string]any{
		"status": signedStatus(required, guardian != nil), "guardianRequired": required,
		"version": done.Version, "draft": isDraft(done.Version), "hash": done.Hash, "title": done.Title, "sections": done.Sections,
		"documentUrl":       m.signedOut(studentID, done).DocumentURL,
		"signedDocumentUrl": m.signedLink(studentID, done),
		"signerName":        done.SignerName, "signedAt": done.SignedAt, "signatureSvg": done.SignatureSVG,
		"guardianSignature": guardian,
	}
	if classID != nil {
		res["classId"] = *classID
	}
	return httpx.OK(w, res)
}

// POST /admin/v1/students/{id}/contract/void: staff cancel the signature so the student signs again
// (wrong details, new version). The row is kept, and so is a parent's co-signature on it: it stays with the
// voided copy, and the next copy the student signs needs a new one (guardian.go).
func (m *Module) adminVoid(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID := chi.URLParam(r, "id")
	st, err := m.student(r.Context(), studentID)
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	classID, isTraining, available, err := m.resolveScope(r.Context(), st, r.URL.Query().Get("classId"), r.URL.Query().Get("scope"))
	if err != nil {
		return err
	}
	if p.StaffRole == auth.RoleConsultant {
		if !isTraining {
			return httpx.ErrForbidden
		}
		var canVoidTraining bool
		if err := m.d.DB.QueryRow(r.Context(), `
			select exists (
				select 1 from app.staff_members
				where account_id = $1 and active = true
				  and (dashboard_role = 'admin' or (dashboard_role = 'manager' and 'surgalt' = any(teams)))
			)`, p.AccountID).Scan(&canVoidTraining); err != nil {
			return err
		}
		if !canVoidTraining {
			return httpx.ErrForbidden
		}
	}
	if !available || (isTraining && classID == nil) {
		return httpx.ErrNotFound
	}
	if st.dealID, err = askedDeal(r, st.dealID); err != nil {
		return err
	}
	done, _, err := m.current(r.Context(), st, classID)
	if err != nil {
		return err
	}
	if done == nil {
		return httpx.ErrNotFound
	}
	err = pgx.BeginFunc(r.Context(), m.d.DB, func(tx pgx.Tx) error {
		if classID != nil && m.training != nil {
			if err := m.training.LockForSigning(r.Context(), tx, studentID, *classID, false); err != nil {
				return err
			}
		}
		var id string
		if classID == nil {
			err = tx.QueryRow(r.Context(), `update app.student_contracts set voided_at = now(), voided_by = $2
				where student_id = $1 and id = $3 and training_class_id is null and voided_at is null returning id`, studentID, p.AccountID, done.ID).Scan(&id)
		} else {
			err = tx.QueryRow(r.Context(), `update app.student_contracts set voided_at = now(), voided_by = $2
				where student_id = $1 and training_class_id = $3 and voided_at is null returning id`, studentID, p.AccountID, *classID).Scan(&id)
		}
		if err != nil {
			return err
		}
		if classID != nil && m.training != nil {
			if err := m.training.OnContractVoided(r.Context(), tx, studentID, *classID); err != nil {
				return err
			}
		}
		if m.staff != nil {
			if err := m.staff.ContractVoided(r.Context(), tx, id, p.AccountID); err != nil {
				return err
			}
		}
		return audit.Log(r.Context(), tx, p.AccountID, "contract.void", id, map[string]any{"student": studentID, "classId": classID})
	})
	if db.IsNoRows(err) || isBadUUID(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func isBadUUID(err error) bool {
	return err != nil && strings.Contains(err.Error(), "invalid input syntax for type uuid")
}

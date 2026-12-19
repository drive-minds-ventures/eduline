package contracts

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// The student (or their parent, or staff) reads a Bitrix24 contract as a PDF the app opens in the in-app
// browser, which can't send our bearer token. So the API hands out a link that is its own key:
// /v1/contract/document/<token>, where the token names one student and the SHA-256 of one PDF, expires after an
// hour, and is signed with a key derived from AUTH_JWT_SECRET. The link serves exactly that PDF or nothing.

const docLinkTTL = time.Hour

type docClaims struct {
	Student string `json:"s"`
	Hash    string `json:"h"`
	Exp     int64  `json:"e"`
	// Kind: "" the contract as read · "signed" the signed copy with signature and audit pages (final.go).
	Kind string `json:"k,omitempty"`
}

func (m *Module) docKey() []byte {
	k := sha256.Sum256([]byte("eduline contract document link\x00" + m.d.Config.JWTSecret))
	return k[:]
}

func (m *Module) mac(b []byte) []byte {
	mac := hmac.New(sha256.New, m.docKey())
	mac.Write(b)
	return mac.Sum(nil)
}

// docLink is the path (on this API) that serves the PDF with this hash from this student's contract.
func (m *Module) docLink(studentID, hash string) string {
	return m.link(docClaims{Student: studentID, Hash: hash})
}

// signedLink is the path that serves the signed copy of this contract; "" until it is built.
func (m *Module) signedLink(studentID string, s *signed) string {
	if s.SignedKey == "" {
		return ""
	}
	return m.link(docClaims{Student: studentID, Hash: s.Hash, Kind: "signed"})
}

func (m *Module) link(c docClaims) string {
	c.Exp = m.now().Add(docLinkTTL).Unix()
	b, _ := json.Marshal(c)
	enc := base64.RawURLEncoding
	return "/v1/contract/document/" + enc.EncodeToString(b) + "." + enc.EncodeToString(m.mac(b))
}

func (m *Module) readDocLink(token string) (docClaims, bool) {
	var c docClaims
	payload, sig, ok := strings.Cut(token, ".")
	if !ok {
		return c, false
	}
	enc := base64.RawURLEncoding
	b, err1 := enc.DecodeString(payload)
	got, err2 := enc.DecodeString(sig)
	if err1 != nil || err2 != nil || !hmac.Equal(got, m.mac(b)) {
		return c, false
	}
	if json.Unmarshal(b, &c) != nil || c.Student == "" || c.Hash == "" || m.now().Unix() > c.Exp {
		return c, false
	}
	return c, true
}

// PublicRoutes: the link is the credential, so this sits outside the token middleware.
func (m *Module) PublicRoutes(r chi.Router) {
	r.Get("/contract/document/{token}", httpx.H(m.serveDocument))
	r.Get("/contract/file/{token}", httpx.H(m.serveAppFile))
}

// GET /v1/contract/file/{token}: a contract our app made (crm/contract_doc.go). The token is the random secret the
// deal's UF_CRM_CONTRACT_PDF_URL carries, for the robots' e-mails and eduline-forms, as Bitrix24's public document
// link did. It names that one PDF, which never changes; a newer contract gets a new link.
func (m *Module) serveAppFile(w http.ResponseWriter, r *http.Request) error {
	token := chi.URLParam(r, "token")
	if len(token) < 30 || len(token) > 64 {
		return httpx.ErrNotFound
	}
	var key string
	err := m.d.DB.QueryRow(r.Context(), `select pdf_key from app.contract_app_documents where token = $1`, token).Scan(&key)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	url, err := m.d.Storage.PresignGet(r.Context(), key, 5*time.Minute)
	if err != nil {
		return err
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

// GET /v1/contract/document/{token}: the PDF the token names. The signed copy kept in storage if the student
// signed it, otherwise the deal's contract as we keep it (bitrixdoc.go), as long as it is still the same PDF; 410
// once it changed.
func (m *Module) serveDocument(w http.ResponseWriter, r *http.Request) error {
	c, ok := m.readDocLink(chi.URLParam(r, "token"))
	if !ok {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	if c.Kind == "signed" {
		done, err := m.live(ctx, c.Student)
		if err != nil {
			return err
		}
		if done == nil || done.Hash != c.Hash || done.SignedKey == "" {
			return httpx.ErrNotFound
		}
		url, err := m.d.Storage.PresignGet(ctx, done.SignedKey, 5*time.Minute)
		if err != nil {
			return err
		}
		http.Redirect(w, r, url, http.StatusFound)
		return nil
	}
	if done, err := m.live(ctx, c.Student); err != nil {
		return err
	} else if done != nil && done.Hash == c.Hash && done.PDFKey != "" {
		url, err := m.d.Storage.PresignGet(ctx, done.PDFKey, 5*time.Minute)
		if err != nil {
			return err
		}
		http.Redirect(w, r, url, http.StatusFound)
		return nil
	}
	s, err := m.student(ctx, c.Student)
	if err != nil {
		return httpx.ErrNotFound
	}
	_, doc, err := m.offer(ctx, s, false)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	if doc == nil || doc.Hash != c.Hash {
		return httpx.NewError(http.StatusGone, "contract_changed", "This contract was replaced. Open it again from the app.")
	}
	if doc.Key == "" { // keeping it in storage failed just now
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	url, err := m.d.Storage.PresignGet(ctx, doc.Key, 5*time.Minute)
	if err != nil {
		return err
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

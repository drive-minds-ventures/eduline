package contracts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// The contract Bitrix24 made for the deal. At stage 4.1 a robot generates it from the pipeline's template
// (docs/bitrix-architecture/automation-robots.csv, "Create document"); staff may generate it again, so the newest
// one counts. The PDF is read with the webhook once and kept in our storage (app.contract_bitrix_documents), and
// the app reads it from there. The public link is the one Bitrix24 gives a document once someone shares it:
// eduline-forms does for every Seoul (C9) contract. Read only: nothing here writes to Bitrix24.
var contractTemplates = map[string][]string{
	"9": {"53"},       // ҮНДСЭН АНГИ (kr), Seoul
	"7": {"61"},       // ҮНДСЭН АНГИ (mn)
	"5": {"55", "25"}, // ХЭЛНИЙ БЭЛТГЭЛ; 25 is an older, switched-off robot's template
}

const maxPDF = 20 << 20

// docRecheck: how long a stored contract is served before Bitrix24 is asked whether staff generated a newer one.
const docRecheck = 10 * time.Minute

// bitrixDoc is one generated contract as the student sees it: its public link and the PDF behind it, whose hash
// the student signs.
type bitrixDoc struct {
	ID    string // the document's id in Bitrix24
	Title string // e.g. "Сөүл салбарын гэрээ - Шууд батлах 2026/1305"
	URL   string // public link; empty while the document isn't shared
	Hash  string // hex SHA-256 of the PDF
	Key   string // the PDF in our storage; empty only when keeping it failed, and then PDF holds it
	PDF   []byte // only when it was just downloaded
}

func (d *bitrixDoc) version() string { return "bitrix-" + d.ID }

// askTimeout: how long Bitrix24 gets to say which document is the newest when we hold one already.
const askTimeout = 10 * time.Second

// errDown: Bitrix24 is down, and nothing it said before that shows a newer document than the stored one.
var errDown = errors.New("contract document: Bitrix24 is down")

var errBadLink = errors.New("contract document: link off the portal")

type storedDoc struct {
	bitrixDoc
	updated string // Bitrix24's updateTime when it was stored; empty once Bitrix24 showed a newer document (superseded)
	checked time.Time
	stored  time.Time
}

// appDoc is a contract our app made from the template's text.
type appDoc struct {
	bitrixDoc
	made time.Time
}

func (m *Module) appDocument(ctx context.Context, dealID int64, templates []string) (*appDoc, error) {
	var d appDoc
	var id int64
	var token string
	err := m.d.DB.QueryRow(ctx, `select id, title, token, pdf_key, pdf_sha256, made_at from app.contract_app_documents
		where deal_id = $1 and template_id = any($2) order by id desc limit 1`, dealID, templates).
		Scan(&id, &d.Title, &token, &d.Key, &d.Hash, &d.made)
	if db.IsNoRows(err) {
		return nil, nil
	}
	d.ID = "app-" + strconv.FormatInt(id, 10)
	d.URL = m.d.Config.PublicURL + "/v1/contract/file/" + token
	return &d, err
}

type docMeta struct {
	ID            string `json:"id"`
	TemplateID    string `json:"templateId"`
	Title         string `json:"title"`
	UpdateTime    string `json:"updateTime"`
	PublicURL     string `json:"publicUrl"`
	PDFURLMachine string `json:"pdfUrlMachine"`
}

// document returns the newest contract Bitrix24 generated for the deal, or nil when there is none yet. It is the
// stored copy while that was checked in the last docRecheck, or when Bitrix24 can't be reached. fresh (signing)
// always asks Bitrix24 which document is the newest; its PDF is downloaded only if we don't have it. While Bitrix24 is
// down the stored copy can be signed too: it is the PDF the student read (sign compares the hash) and it is kept. A
// newer document that Bitrix24 told us of but we couldn't fetch still stops the signature, also in a later outage
// (superseded).
func (m *Module) document(ctx context.Context, dealID int64, category string, fresh bool) (*bitrixDoc, error) {
	templates := contractTemplates[category]
	if len(templates) == 0 {
		return nil, nil
	}
	stored, err := m.storedDocument(ctx, dealID, templates)
	if err != nil {
		return nil, err
	}
	// A contract our app made (crm/contract_doc.go, CRM_CONTRACTS) counts unless Bitrix24 made one after it.
	if app, err := m.appDocument(ctx, dealID, templates); err != nil {
		return nil, err
	} else if app != nil && (stored == nil || !app.made.Before(stored.stored)) {
		return &app.bitrixDoc, nil
	}
	if !fresh && stored != nil && stored.updated != "" && m.now().Sub(stored.checked) < docRecheck {
		return &stored.bitrixDoc, nil
	}
	doc, err := m.bitrixDocument(ctx, dealID, templates, stored)
	if err != nil && stored != nil && (!fresh || (errors.Is(err, errDown) && stored.updated != "")) {
		slog.WarnContext(ctx, "contract: Bitrix24 not reached, serving the stored copy", "deal", dealID, "err", err)
		return &stored.bitrixDoc, nil
	}
	return doc, err
}

func (m *Module) storedDocument(ctx context.Context, dealID int64, templates []string) (*storedDoc, error) {
	var d storedDoc
	var id int64
	err := m.d.DB.QueryRow(ctx, `select id, title, coalesce(public_url, ''), bitrix_updated, pdf_key, pdf_sha256, checked_at, stored_at
		from app.contract_bitrix_documents where deal_id = $1 and template_id = any($2) order by id desc limit 1`, dealID, templates).
		Scan(&id, &d.Title, &d.URL, &d.updated, &d.Key, &d.Hash, &d.checked, &d.stored)
	if db.IsNoRows(err) {
		return nil, nil
	}
	d.ID = strconv.FormatInt(id, 10)
	return &d, err
}

// bitrixDocument asks Bitrix24 for the deal's newest contract and keeps its PDF, unless stored is that one already.
func (m *Module) bitrixDocument(ctx context.Context, dealID int64, templates []string, stored *storedDoc) (*bitrixDoc, error) {
	var list struct {
		Documents []docMeta `json:"documents"`
	}
	params := map[string]any{"filter": map[string]any{"entityTypeId": 2, "entityId": dealID}, "order": map[string]any{"id": "desc"}}
	ask := ctx
	if stored != nil {
		var cancel context.CancelFunc
		ask, cancel = context.WithTimeout(ctx, askTimeout)
		defer cancel()
	}
	// failed marks an error as errDown when Bitrix24 itself is down and we hold a copy to fall back on.
	failed := func(err error) error {
		if stored != nil && ctx.Err() == nil && (bitrix.Unreachable(err) || errors.Is(ask.Err(), context.DeadlineExceeded)) {
			return fmt.Errorf("%w: %w", errDown, err)
		}
		return err
	}
	if err := m.d.Bitrix.Call(ask, "crm.documentgenerator.document.list", params, &list); err != nil {
		return nil, failed(err)
	}
	var newest *docMeta
	for i, d := range list.Documents {
		if slices.Contains(templates, d.TemplateID) && (newest == nil || atoi(d.ID) > atoi(newest.ID)) {
			newest = &list.Documents[i]
		}
	}
	if newest == nil {
		return nil, nil
	}
	newer := func(d *docMeta) bool {
		return stored != nil && (d.ID != stored.ID || (d.UpdateTime != "" && d.UpdateTime != stored.updated))
	}
	if newer(newest) {
		if err := m.superseded(ctx, stored); err != nil {
			return nil, err
		}
	}
	// The list doesn't always carry publicUrl and the PDF link; the document itself does.
	var got struct {
		Document docMeta `json:"document"`
	}
	if err := m.d.Bitrix.Call(ask, "crm.documentgenerator.document.get", map[string]any{"id": newest.ID}, &got); err != nil {
		if newer(newest) {
			return nil, err // there is a newer one than ours
		}
		return nil, failed(err)
	}
	meta := got.Document
	id, err := strconv.ParseInt(meta.ID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("contract document: id %q", meta.ID)
	}
	if stored != nil && stored.ID == meta.ID && stored.updated == meta.UpdateTime {
		// The same PDF: only the title and the public link may have changed (staff may share it later).
		_, err := m.d.DB.Exec(ctx, `update app.contract_bitrix_documents set title = $2, public_url = nullif($3, ''), checked_at = now(),
			bitrix_updated = $4 where id = $1`, id, meta.Title, meta.PublicURL, meta.UpdateTime)
		doc := stored.bitrixDoc
		doc.Title, doc.URL = meta.Title, meta.PublicURL
		return &doc, err
	}

	if newer(&meta) {
		if err := m.superseded(ctx, stored); err != nil {
			return nil, err
		}
	}
	pdf, err := m.fetchPDF(ctx, meta.PDFURLMachine)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(pdf)
	doc := &bitrixDoc{ID: meta.ID, Title: meta.Title, URL: meta.PublicURL, Hash: hex.EncodeToString(sum[:]), PDF: pdf}
	key := fmt.Sprintf("contracts/bitrix/%d/%s-%s.pdf", dealID, meta.ID, doc.Hash[:16])
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
		slog.ErrorContext(ctx, "contract: keep the Bitrix24 PDF", "deal", dealID, "document", meta.ID, "err", err)
		return doc, nil // served from memory this time; the next read tries again
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.contract_bitrix_documents
			(id, deal_id, template_id, title, public_url, bitrix_updated, pdf_key, pdf_sha256)
		values ($1, $2, $3, $4, nullif($5, ''), $6, $7, $8)
		on conflict (id) do update set title = excluded.title, public_url = excluded.public_url, bitrix_updated = excluded.bitrix_updated,
			pdf_key = excluded.pdf_key, pdf_sha256 = excluded.pdf_sha256, stored_at = now(), checked_at = now()`,
		id, dealID, meta.TemplateID, meta.Title, meta.PublicURL, meta.UpdateTime, key, doc.Hash); err != nil {
		return nil, err
	}
	doc.Key = key
	return doc, nil
}

// superseded remembers that Bitrix24 showed a newer document than the stored one, so the stored one can't be signed
// if Bitrix24 goes down before we have the newer PDF. Storing a document again puts its updateTime back.
func (m *Module) superseded(ctx context.Context, stored *storedDoc) error {
	_, err := m.d.DB.Exec(ctx, `update app.contract_bitrix_documents set bitrix_updated = '' where id = $1`, atoi(stored.ID))
	return err
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// fetchPDF downloads a document's PDF. The URL holds the webhook's secret: it never leaves the server, not even
// in an error.
func (m *Module) fetchPDF(ctx context.Context, pdfURL string) ([]byte, error) {
	portal, err := url.Parse(m.d.Bitrix.PortalURL())
	if err != nil || portal.Host == "" {
		return nil, errBadLink
	}
	u, err := url.Parse(pdfURL)
	if err != nil || u.Host != portal.Host || u.Scheme != portal.Scheme {
		return nil, errBadLink
	}
	client := &http.Client{
		Timeout:   20 * time.Second,
		Transport: m.d.Bitrix.Transport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Host != portal.Host {
				return errBadLink
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errBadLink
	}
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errBadLink) {
			return nil, errBadLink
		}
		return nil, fmt.Errorf("contract document: network error")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("contract document: status %d", res.StatusCode)
	}
	pdf, err := io.ReadAll(io.LimitReader(res.Body, maxPDF+1))
	if err != nil {
		return nil, fmt.Errorf("contract document: read failed")
	}
	if len(pdf) > maxPDF || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		// Bitrix24 answers with JSON while it is still converting a new document to PDF.
		return nil, fmt.Errorf("contract document: not a PDF (%d bytes)", len(pdf))
	}
	return pdf, nil
}

// keepPDF stores the PDF the student signed, so the signed copy survives staff regenerating the document in
// Bitrix24. The hash in the signature row already pins it; a failed upload is logged and the signature stands.
func (m *Module) keepPDF(ctx context.Context, studentID, contractID string, doc *bitrixDoc) {
	key := doc.Key // already in storage, and never removed from there
	if key == "" {
		key = fmt.Sprintf("contracts/%s/%s.pdf", studentID, contractID)
		if err := m.d.Storage.Put(ctx, key, bytes.NewReader(doc.PDF), int64(len(doc.PDF)), "application/pdf"); err != nil {
			slog.ErrorContext(ctx, "contract: keep signed PDF", "contract", contractID, "err", err)
			return
		}
	}
	if _, err := m.d.DB.Exec(ctx, `update app.student_contracts set pdf_key = $2 where id = $1`, contractID, key); err != nil {
		slog.ErrorContext(ctx, "contract: record signed PDF", "contract", contractID, "err", err)
	}
}

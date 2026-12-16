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
	"sync"
	"time"
)

// The contract Bitrix24 made for the deal. At stage 4.1 a robot generates it from the pipeline's template
// (docs/bitrix-architecture/automation-robots.csv, "Create document"); staff may generate it again, so the newest
// one counts. The PDF is read with the webhook. The student opens the document's public link, which Bitrix24
// gives a document once someone shares it: eduline-forms does for every Seoul (C9) contract. Read only: nothing
// here writes to Bitrix24.
var contractTemplates = map[string][]string{
	"9": {"53"},       // ҮНДСЭН АНГИ (kr), Seoul
	"7": {"61"},       // ҮНДСЭН АНГИ (mn)
	"5": {"55", "25"}, // ХЭЛНИЙ БЭЛТГЭЛ; 25 is an older, switched-off robot's template
}

const maxPDF = 20 << 20

// bitrixDoc is one generated contract as the student sees it: its public link (the app opens it) and the PDF
// behind it, whose hash the student signs.
type bitrixDoc struct {
	ID    string // the document's id in Bitrix24
	Title string // e.g. "Сөүл салбарын гэрээ - Шууд батлах 2026/1305"
	URL   string // public link; empty while the document isn't shared
	Hash  string // hex SHA-256 of the PDF
	PDF   []byte
}

func (d *bitrixDoc) version() string { return "bitrix-" + d.ID }

var errBadLink = errors.New("contract document: link off the portal")

type docCache struct {
	mu   sync.Mutex
	byID map[string]docEntry // document id + update time
}

type docEntry struct {
	at   time.Time
	pdf  []byte
	hash string
}

// docTTL: a PDF is cached under its document id and update time, which change whenever staff regenerate it, so
// the cache never serves a stale PDF; the TTL only bounds memory. Bitrix24 can take 15 s to serve a PDF.
const docTTL = 24 * time.Hour

type docMeta struct {
	ID            string `json:"id"`
	TemplateID    string `json:"templateId"`
	Title         string `json:"title"`
	UpdateTime    string `json:"updateTime"`
	PublicURL     string `json:"publicUrl"`
	PDFURLMachine string `json:"pdfUrlMachine"`
}

// document returns the newest contract Bitrix24 generated for the deal, or nil when there is none yet.
// fresh re-reads the deal's documents from Bitrix24 instead of the client's short cache (signing checks the
// contract as it is now); a PDF already downloaded for the same document id and update time is reused.
func (m *Module) document(ctx context.Context, dealID int64, category string, fresh bool) (*bitrixDoc, error) {
	templates := contractTemplates[category]
	if len(templates) == 0 {
		return nil, nil
	}
	var list struct {
		Documents []docMeta `json:"documents"`
	}
	params := map[string]any{"filter": map[string]any{"entityTypeId": 2, "entityId": dealID}, "order": map[string]any{"id": "desc"}}
	read := m.d.Bitrix.Read
	if fresh {
		read = m.d.Bitrix.Call
	}
	if err := read(ctx, "crm.documentgenerator.document.list", params, &list); err != nil {
		return nil, err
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
	// The list doesn't always carry publicUrl and the PDF link; the document itself does.
	var got struct {
		Document docMeta `json:"document"`
	}
	if err := read(ctx, "crm.documentgenerator.document.get", map[string]any{"id": newest.ID}, &got); err != nil {
		return nil, err
	}
	meta := got.Document

	// Only the PDF is cached: the title and the public link come from Bitrix24 each time (staff may share it later).
	doc := &bitrixDoc{ID: meta.ID, Title: meta.Title, URL: meta.PublicURL}
	key := meta.ID + "@" + meta.UpdateTime
	m.docs.mu.Lock()
	e, ok := m.docs.byID[key]
	m.docs.mu.Unlock()
	if ok && time.Since(e.at) < docTTL {
		doc.PDF, doc.Hash = e.pdf, e.hash
		return doc, nil
	}
	pdf, err := m.fetchPDF(ctx, meta.PDFURLMachine)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(pdf)
	doc.PDF, doc.Hash = pdf, hex.EncodeToString(sum[:])
	m.docs.mu.Lock()
	if m.docs.byID == nil {
		m.docs.byID = map[string]docEntry{}
	}
	m.docs.byID[key] = docEntry{at: time.Now(), pdf: pdf, hash: doc.Hash}
	m.docs.mu.Unlock()
	return doc, nil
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
		Timeout: 20 * time.Second,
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
	key := fmt.Sprintf("contracts/%s/%s.pdf", studentID, contractID)
	if err := m.d.Storage.Put(ctx, key, bytes.NewReader(doc.PDF), int64(len(doc.PDF)), "application/pdf"); err != nil {
		slog.ErrorContext(ctx, "contract: keep signed PDF", "contract", contractID, "err", err)
		return
	}
	if _, err := m.d.DB.Exec(ctx, `update app.student_contracts set pdf_key = $2 where id = $1`, contractID, key); err != nil {
		slog.ErrorContext(ctx, "contract: record signed PDF", "contract", contractID, "err", err)
	}
}

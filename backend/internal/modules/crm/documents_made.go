package crm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Documents the robots make (x.Document): a Bitrix24 document template filled in from the item and its contact, set
// as a PDF, kept in storage and listed in app.crm_documents. Staff open them from the card, and a robot can put the
// link in a to-do. The templates are ours: data/documents/<id>-<name>.docx (the files Cyberio uploaded), or, for one
// we don't have a file for, read from Bitrix24 once and kept in app.contract_templates.

//go:embed data/documents/*.docx
var documentFiles embed.FS

// robotDocuments: every Bitrix24 document template a robot here makes, read into our database at start (a template
// with no file here is read from Bitrix24 then, once).
var robotDocuments = []string{"21", "33", "35"}

// embeddedTemplate: the template's paragraphs from data/documents, when we have its file.
func embeddedTemplate(id string) ([]contractdoc.Para, bool, error) {
	names, err := documentFiles.ReadDir("data/documents")
	if err != nil {
		return nil, false, err
	}
	for _, n := range names {
		if strings.HasPrefix(n.Name(), id+"-") {
			raw, err := documentFiles.ReadFile(path.Join("data/documents", n.Name()))
			if err != nil {
				return nil, false, err
			}
			paras, err := contractdoc.Parse(raw)
			return paras, err == nil, err
		}
	}
	return nil, false, nil
}

// madeDocument is one document a robot made.
type madeDocument struct {
	ID           int64     `json:"id"`
	EntityTypeID int       `json:"entityTypeId"`
	ItemID       int64     `json:"itemId"`
	TemplateID   string    `json:"templateId"`
	Title        string    `json:"title"`
	MadeAt       time.Time `json:"madeAt"`
}

// documentLink: where staff open a made document (the dashboard's session opens it).
func (m *Module) documentLink(id int64) string {
	return fmt.Sprintf("%s/admin/v1/crm/documents/%d/pdf", strings.TrimRight(m.d.Config.PublicURL, "/"), id)
}

// itemDocValues fills a template's placeholders as Bitrix24's document generator does for an item: its fields
// ({UfCrm9123} = UF_CRM_9_123, lists by name), its contact's ({Contact…}), the date and the responsible person.
func (m *Module) itemDocValues(ctx context.Context, p *Portal, et int, it item, contact map[string]any, at time.Time) map[string]string {
	v := map[string]string{
		"Id":           jsString(it["id"]),
		"Title":        str(it["title"]),
		"DateCreate":   at.In(ulaanbaatar).Format("2006.01.02"),
		"DateCreate~Y": at.In(ulaanbaatar).Format("2006"),
		"CreatedTime":  printDocDate(str(it["createdTime"])),
		"AssignedName": m.userName(ctx, num(it["assignedById"])),
	}
	m.addItemFields(ctx, p, et, it, v)
	if contact != nil {
		addParty(v, "Contact", contact)
	}
	return v
}

// addItemFields adds a record's own fields as {UfCrm…} placeholders (UF_CRM_9_123 → UfCrm9123).
func (m *Module) addItemFields(ctx context.Context, p *Portal, et int, it item, v map[string]string) {
	for code, val := range it {
		if !strings.HasPrefix(code, "UF_CRM_") {
			continue
		}
		key := "UfCrm" + strings.ReplaceAll(strings.TrimPrefix(code, "UF_CRM_"), "_", "")
		if _, set := v[key]; set {
			continue
		}
		switch d := p.Fields[strconv.Itoa(et)][code]; {
		case d != nil && d.Type == "date":
			v[key] = printDocDate(listString(val))
		case d != nil && d.Type == "employee":
			v[key] = jsString(first(val))
			v[key+"Name"] = m.userName(ctx, num(first(val)))
		default:
			v[key] = m.printableIn(ctx, p, et, code, val)
		}
	}
}

// document is the robots' "make a document" step: the PDF kept and listed with the step's row, in one transaction.
// The step's note is the document's id, so later steps can link to it.
func (r *bpRun) document(n bpNode) error {
	paras, err := r.m.templateText(r.ctx, n.Key)
	if err != nil {
		return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
	}
	if r.e.Preview {
		return r.mark(r.m.d.DB, n, "would", nil, "document "+n.Name)
	}
	contact, err := r.loadContact()
	if err != nil {
		return err
	}
	if id := num(r.e.Item["contactId"]); id > 0 && contact != nil {
		r.m.withNever(r.ctx, id, contact)
	}
	if r.portal == nil {
		r.portal = r.m.portalNow(r.ctx, false).Portal
	}
	at := time.Now()
	title := n.Name
	pdf, err := contractdoc.Render(title, contractdoc.Fill(paras, r.m.itemDocValues(r.ctx, r.portal, r.e.ET, r.e.Item, contact, at)), at)
	if err != nil {
		return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
	}
	sum := sha256.Sum256(pdf)
	hash := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("documents/%d/%d/%s-%s.pdf", r.e.ET, r.e.ID, n.Key, hash[:16])
	if err := r.m.d.Storage.Put(r.ctx, key, bytes.NewReader(pdf), int64(len(pdf)), "application/pdf"); err != nil {
		return fmt.Errorf("document: keep the PDF: %w", err)
	}
	return pgx.BeginFunc(r.ctx, r.m.d.DB, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(r.ctx, `insert into app.crm_documents (entity_type_id, item_id, contact_id, template_id, title, pdf_key, pdf_sha256, made_by)
			values ($1, $2, nullif($3, 0), $4, $5, $6, $7, $8) returning id`, r.e.ET, r.e.ID, num(r.e.Item["contactId"]), n.Key, title, key, hash,
			"robot:"+r.key(n)).Scan(&id); err != nil {
			return err
		}
		return r.mark(tx, n, "done", nil, strconv.FormatInt(id, 10))
	})
}

// GET /admin/v1/crm/record/{et}/{id}/made-documents → the documents robots made for this record and, for a deal,
// for its student's other items, newest first.
func (m *Module) madeDocuments(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.pageItem(ctx, et, id)
	if err != nil {
		return err
	}
	if !CanRead(personaFrom(ctx), ref) {
		return errCantOpen
	}
	contact := num(it["contactId"])
	rows, err := m.d.DB.Query(ctx, `select id, entity_type_id, item_id, template_id, title, made_at from app.crm_documents
		where (entity_type_id = $1 and item_id = $2) or ($3 > 0 and contact_id = $3) order by made_at desc, id desc limit 100`, et, id, contact)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (madeDocument, error) {
		var d madeDocument
		err := row.Scan(&d.ID, &d.EntityTypeID, &d.ItemID, &d.TemplateID, &d.Title, &d.MadeAt)
		return d, err
	})
	if err != nil {
		return err
	}
	if list == nil {
		list = []madeDocument{}
	}
	return httpx.OK(w, map[string]any{"items": list})
}

// GET /admin/v1/crm/documents/{docID}/pdf → the document itself (a link a to-do can hold): for whoever may open its
// record.
func (m *Module) madeDocumentPDF(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var et int
	var item int64
	var key, title string
	err := m.d.DB.QueryRow(ctx, `select entity_type_id, item_id, pdf_key, title from app.crm_documents where id::text = $1`,
		chi.URLParam(r, "docID")).Scan(&et, &item, &key, &title)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	_, ref, err := m.pageItem(ctx, et, item)
	if err != nil {
		return err
	}
	if !CanRead(personaFrom(ctx), ref) {
		return errCantOpen
	}
	url, err := m.d.Storage.PresignGet(ctx, key, 5*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be opened right now.")
	}
	m.logAction(ctx, "document.open", et, item, LogData{Title: title})
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

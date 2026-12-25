package crm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var childTypes = []int{spSurgalt, spD4, spD2MN, spD2KR, spClasses, spAlumni, spRefund}

// TimelineType is the ENTITY_TYPE of a record's timeline comments.
func TimelineType(et int) string {
	switch et {
	case 2:
		return "deal"
	case 3:
		return "contact"
	}
	return fmt.Sprintf("dynamic_%d", et)
}

func (p *Portal) entityTitle(et int) string {
	switch et {
	case 2:
		return "Deals"
	case 31:
		return "Нэхэмжлэх"
	}
	var t struct {
		Title string `json:"title"`
	}
	if raw, ok := p.Types[strconv.Itoa(et)]; ok && json.Unmarshal(raw, &t) == nil && t.Title != "" {
		return t.Title
	}
	return fmt.Sprintf("#%d", et)
}

func (p *Portal) card(key string) any {
	var cards map[string]any
	if json.Unmarshal(p.Cards, &cards) == nil {
		if c, ok := cards[key]; ok {
			return c
		}
	}
	return []any{}
}

// bitrixErr turns a Bitrix24 failure into an answer: not found stays 404, anything else is 502.
func bitrixErr(err error) error {
	var apiErr *bitrix.APIError
	if errors.As(err, &apiErr) && (apiErr.Status == http.StatusNotFound || apiErr.Code == "NOT_FOUND") {
		return httpx.ErrNotFound
	}
	return bitrixUnavailable(err)
}

// Record is one record as the record card shows it.
type Record struct {
	EntityTypeID int                 `json:"entityTypeId"`
	ID           int64               `json:"id"`
	Title        any                 `json:"title"`
	StageID      string              `json:"stageId"`
	CategoryID   int                 `json:"categoryId"`
	AssignedByID *int64              `json:"assignedById"`
	CreatedTime  any                 `json:"createdTime"`
	UpdatedTime  any                 `json:"updatedTime"`
	MovedTime    any                 `json:"movedTime"`
	Comments     []comment           `json:"comments"`
	Unsent       []UnsentChange      `json:"unsent"` // saved here, not in Bitrix24 yet or refused by it
	TypeTitle    string              `json:"typeTitle"`
	Values       map[string]any      `json:"values"`
	Hidden       []string            `json:"hidden"`
	Contact      *recordContact      `json:"contact"`
	Parent       *related            `json:"parent"`
	Children     []child             `json:"children"`
	Siblings     []related           `json:"siblings"`
	Chat         *chatLink           `json:"chat"`
	Required     map[string][]string `json:"required"`
	// HiddenMissing: by stage, the names of required fields that are empty and that this person may not see (process.go).
	HiddenMissing map[string][]string `json:"hiddenMissing"`
	Card          any                 `json:"card"`
	CanEdit       bool                `json:"canEdit"`
	// SyncedAt: when our copy last read this record from Bitrix24; nil when the card came from Bitrix24 itself.
	SyncedAt *time.Time `json:"syncedAt"`
	// ResultWaits: refused, and the student hasn't been told by a person yet (result_talks.go).
	ResultWaits bool `json:"resultWaits"`
	// BitrixID: Bitrix24's number for the record, for "Open in Bitrix24". It differs from Id for a record made in our
	// app (CRM_OWN_IDS), and is nil while Bitrix24 hasn't made it yet.
	BitrixID *int64   `json:"bitrixId"`
	IsTest   bool     `json:"isTest"`
	Log      []logRow `json:"log"`
	// Activity: what the student did in the app (activity.go), newest first.
	Activity []activityRow `json:"activity"`
	contact  int64
}

type comment struct {
	ID       int64  `json:"id"`
	At       any    `json:"at"`
	AuthorID *int64 `json:"authorId"`
	Text     string `json:"text"`
}

type recordContact struct {
	ID     int64          `json:"id"`
	Name   string         `json:"name"`
	Phones []string       `json:"phones"`
	Emails []string       `json:"emails"`
	Values map[string]any `json:"values"`
}

type related struct {
	EntityTypeID int    `json:"entityTypeId"`
	ID           int64  `json:"id"`
	Title        any    `json:"title"`
	StageID      string `json:"stageId"`
	CategoryID   *int   `json:"categoryId,omitempty"`
	CanRead      bool   `json:"canRead"`
}

type child struct {
	EntityTypeID int    `json:"entityTypeId"`
	ID           int64  `json:"id"`
	Title        any    `json:"title"`
	StageID      string `json:"stageId"`
	CategoryID   int    `json:"categoryId"`
	AssignedByID *int64 `json:"assignedById"`
	UpdatedTime  any    `json:"updatedTime"`
	MovedTime    any    `json:"movedTime"`
	TypeTitle    string `json:"typeTitle"`
	CanEdit      bool   `json:"canEdit"`
}

func movedOr(it item) any {
	if v := it["movedTime"]; v != nil && v != "" {
		return v
	}
	return it["updatedTime"]
}

func (m *Module) getRecord(ctx context.Context, portal *Portal, p Persona, et int, id int64) (*Record, error) {
	var got struct {
		Item item `json:"item"`
	}
	raw, err := m.copy.CallFull(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"})
	if err != nil {
		return nil, bitrixErr(err)
	}
	got.Item = decodeItem(raw.Result, "item")
	it := got.Item
	if it == nil {
		return nil, httpx.ErrNotFound
	}
	ref := refOf(et, it)
	if !CanRead(p, ref) {
		return nil, httpx.NewError(http.StatusForbidden, "forbidden", "You can’t open this record.")
	}
	if m.copy.Copied(ctx, [][2]int{{et, ref.CategoryID}}) {
		ctx = bitrix.Briefly(ctx) // our copy has the student; only the open-channel chat link is Bitrix24's
	}
	hidden := HiddenFor(portal, p, et)
	contactHidden := HiddenFor(portal, p, 3)

	cmds := map[string]bitrix.Cmd{}
	contactID := num(it["contactId"])
	var parentID int64
	if et != 2 {
		if parentID, err = m.itemDealID(ctx, et, it); err != nil {
			logWarn(ctx, "crm: the item's deal", err)
		}
	}
	if contactID != 0 {
		cmds["contact"] = bitrix.Cmd{Method: "crm.contact.get", Params: map[string]any{"id": contactID}}
	}
	if parentID != 0 {
		cmds["parent"] = bitrix.Cmd{Method: "crm.item.get", Params: map[string]any{"entityTypeId": 2, "id": parentID, "useOriginalUfNames": "Y"}}
	}
	// The student's smart-process items share the deal's contact (student_link.go).
	childSelect := []string{"id", "title", "stageId", "categoryId", "assignedById", "updatedTime", "movedTime", "parentId2"}
	if et == 2 && contactID != 0 {
		for _, t := range childTypes {
			cmds[fmt.Sprintf("ch%d", t)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
				"entityTypeId": t, "filter": map[string]any{"contactId": contactID}, "select": append(slices.Clone(childSelect), whereFields[t]...), "useOriginalUfNames": "Y"}}
		}
	}
	// The same student's other items in this smart process (1. Сургууль, 2. Виз…), for the journey strip.
	if et != 2 && contactID != 0 {
		cmds["siblings"] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{
			"entityTypeId": et, "filter": map[string]any{"contactId": contactID}, "select": append(slices.Clone(childSelect), whereFields[et]...), "useOriginalUfNames": "Y"}}
	}
	// The open-channel chat with the student lives on the deal.
	dealID := parentID
	if et == 2 {
		dealID = id
	}
	if dealID != 0 {
		cmds["chat"] = bitrix.Cmd{Method: "imopenlines.crm.chat.getLastId", Params: map[string]any{"CRM_ENTITY_TYPE": "DEAL", "CRM_ENTITY": dealID}}
	}
	cmds["comments"] = bitrix.Cmd{Method: "crm.timeline.comment.list", Params: map[string]any{
		"filter": map[string]any{"ENTITY_ID": id, "ENTITY_TYPE": TimelineType(et)}, "select": []string{"ID", "CREATED", "AUTHOR_ID", "COMMENT"},
		"order": map[string]string{"CREATED": "DESC"}}}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		// Our copy holds the student; what only Bitrix24 has (the open-channel chat) is left out until it answers.
		if !m.copy.Holds(ctx, et) {
			return nil, bitrixUnavailable(err)
		}
		logWarn(ctx, "crm: card opened without Bitrix24", err)
	}

	rec := &Record{contact: contactID, EntityTypeID: et, ID: id, Title: it["title"], StageID: str(it["stageId"]), CategoryID: ref.CategoryID,
		AssignedByID: ref.AssignedByID, CreatedTime: it["createdTime"], UpdatedTime: it["updatedTime"], MovedTime: movedOr(it),
		Comments: []comment{}, TypeTitle: portal.entityTitle(et), Values: map[string]any{}, Hidden: []string{}, Children: []child{},
		Siblings: []related{}, Required: map[string][]string{}, HiddenMissing: map[string][]string{}, Card: portal.card(fmt.Sprintf("%d:%d", et, ref.CategoryID)), CanEdit: CanEdit(p, ref)}

	if et == 2 {
		next, err := nextDeals(ctx, m.d.DB, []int64{id})
		if err != nil {
			return nil, err
		}
		for _, t := range childTypes {
			for _, ch := range decodeItems(res.Results[fmt.Sprintf("ch%d", t)], "items") {
				if !ofDeal(ch, id) || (t == spa() && next[id] != 0 && num(ch["parentId2"]) == 0) { // the later deal's (newContract)
					continue
				}
				r := refOf(t, ch)
				if CanRead(p, r) {
					rec.Children = append(rec.Children, child{EntityTypeID: t, ID: num(ch["id"]), Title: ch["title"], StageID: r.StageID,
						CategoryID: r.CategoryID, AssignedByID: r.AssignedByID, UpdatedTime: ch["updatedTime"], MovedTime: movedOr(ch),
						TypeTitle: portal.entityTitle(t), CanEdit: CanEdit(p, r)})
				}
			}
		}
	}
	for _, x := range decodeItems(res.Results["siblings"], "items") {
		if num(x["id"]) == id || !ofDeal(x, parentID) {
			continue
		}
		r := refOf(et, x)
		cat := r.CategoryID
		rec.Siblings = append(rec.Siblings, related{EntityTypeID: et, ID: num(x["id"]), Title: x["title"], StageID: r.StageID, CategoryID: &cat, CanRead: CanRead(p, r)})
	}
	var parentTitle any
	if pi := decodeItem(res.Results["parent"], "item"); pi != nil {
		parentTitle = pi["title"]
		rec.Parent = &related{EntityTypeID: 2, ID: num(pi["id"]), Title: pi["title"], StageID: str(pi["stageId"]), CanRead: CanRead(p, refOf(2, pi))}
	}
	c := decodeItem(res.Results["contact"], "")
	base := strings.TrimRight(m.d.Config.BitrixPortalURL, "/")
	var chatID int64
	if raw := res.Results["chat"]; len(raw) > 0 {
		chatID = num(strings.Trim(string(raw), `"`))
	}
	if chatID != 0 {
		rec.Chat = &chatLink{fmt.Sprintf("%s/online/?IM_DIALOG=chat%d", base, chatID)}
	} else if c != nil {
		var imol []string
		for _, v := range allValues(c["IM"]) {
			if strings.HasPrefix(v, "imol|") {
				imol = append(imol, v)
			}
		}
		if len(imol) > 0 {
			rec.Chat = &chatLink{base + "/online/?IM_DIALOG=" + uriEscape(imol[len(imol)-1])}
		}
	}
	if c != nil {
		rc := &recordContact{ID: num(c["ID"]), Name: joinNonEmpty(str(c["LAST_NAME"]), str(c["NAME"]), str(c["SECOND_NAME"])),
			Phones: allValues(c["PHONE"]), Emails: allValues(c["EMAIL"]), Values: map[string]any{}}
		for k, v := range c {
			if strings.HasPrefix(k, "UF_") && !contactHidden[k] && !bitrix.Never(bitrix.EntityContact, k) {
				rc.Values[k] = v
			}
		}
		rec.Contact = rc
	}
	if pipe := portal.PipelineOf(et, ref.CategoryID); pipe != nil {
		for _, s := range pipe.Stages {
			req := slices.DeleteFunc(portal.RequiredAt(et, ref.CategoryID, s.ID), func(code string) bool { return hidden[code] })
			if req == nil {
				req = []string{}
			}
			rec.Required[s.ID] = req
		}
	}
	if rec.CanEdit {
		contract := ""
		if et == 2 {
			if contract, err = m.contractStageOf(ctx, portal, ref.CategoryID); err != nil {
				return nil, err
			}
		}
		rec.HiddenMissing = hiddenGaps(portal, et, it, contract, hidden)
	}
	for code := range portal.Fields[strconv.Itoa(et)] {
		if !hidden[code] {
			rec.Values[code] = it[code]
		}
	}
	if err := m.showLogins(ctx, portal, et, []loginsOf{{id, contactID, rec.Values}}); err != nil {
		return nil, err
	}
	// File fields: their files by name and id, never Bitrix24's links (they hold a token).
	if err := m.fileFieldViews(ctx, portal, et, id, rec.Values); err != nil {
		return nil, err
	}
	for code, key := range systemFields {
		rec.Values[code] = it[key]
	}
	for code := range hidden {
		rec.Hidden = append(rec.Hidden, code)
	}
	slices.Sort(rec.Hidden)
	for i, x := range decodeItems(res.Results["comments"], "") {
		if i == 30 {
			break
		}
		rec.Comments = append(rec.Comments, comment{ID: num(x["ID"]), At: x["CREATED"], AuthorID: nullable(num(x["AUTHOR_ID"])), Text: str(x["COMMENT"])})
	}
	for _, t := range []any{it["title"], parentTitle} {
		if strings.HasPrefix(str(t), "[ТЕСТ]") {
			rec.IsTest = true
		}
	}
	return rec, nil
}

// uriEscape is JavaScript's encodeURIComponent.
func uriEscape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

/* ───────────── routes ───────────── */

// GET /admin/v1/crm/records: a list across the persona's pipelines (see ListQuery for the query).
func (m *Module) records(w http.ResponseWriter, r *http.Request) error {
	portal := m.portalNow(r.Context(), false).Portal
	res, err := m.listRecords(r.Context(), portal, personaFrom(r.Context()), listQueryFrom(r.URL.Query()))
	if err != nil {
		return bitrixUnavailable(err)
	}
	if r.URL.Query().Get("reviews") == "1" && canWriteApp(actualFrom(r.Context())) {
		w.Header().Set("Cache-Control", "no-store")
		if err := m.addReviewCounts(r.Context(), res.Rows); err != nil {
			return err
		}
	}
	if r.URL.Query().Get("accounts") == "1" {
		var err error
		if res.Rows, err = m.withAccounts(r.Context(), res.Rows); err != nil {
			return err
		}
	}
	return httpx.OK(w, res)
}

// withAccounts says which rows' students have an app account, so a screen built on app accounts can also show the
// students who have none. It returns copies: a list answer may be a kept one that other requests read.
func (m *Module) withAccounts(ctx context.Context, rows []*Row) ([]*Row, error) {
	ids := []int64{}
	for _, row := range rows {
		if row.ContactID != nil && *row.ContactID > 0 {
			ids = append(ids, *row.ContactID)
		}
	}
	found, err := m.d.DB.Query(ctx, `select s.bitrix_contact_id, s.account_id::text
		from app.students s join app.accounts a on a.id = s.account_id
		where a.deleted_at is null and s.deleted_at is null and s.bitrix_contact_id = any($1::bigint[])`, ids)
	if err != nil {
		return nil, err
	}
	defer found.Close()
	accounts := map[int64]string{}
	for found.Next() {
		var contact int64
		var account string
		if err := found.Scan(&contact, &account); err != nil {
			return nil, err
		}
		accounts[contact] = account
	}
	if err := found.Err(); err != nil {
		return nil, err
	}
	out := make([]*Row, len(rows))
	for i, row := range rows {
		c := *row
		if c.ContactID != nil {
			c.AccountID = accounts[*c.ContactID]
		}
		out[i] = &c
	}
	return out, nil
}

// Only enrich records already filtered for this persona. Never expose counts on read-only rows.
func (m *Module) addReviewCounts(ctx context.Context, rows []*Row) error {
	byContact := map[int64][]*Row{}
	var ids []int64
	for _, row := range rows {
		if !row.CanEdit || row.ContactID == nil || *row.ContactID <= 0 {
			continue
		}
		id := *row.ContactID
		if len(byContact[id]) == 0 {
			ids = append(ids, id)
		}
		byContact[id] = append(byContact[id], row)
	}
	if len(ids) == 0 {
		return nil
	}
	result, err := m.d.DB.Query(ctx, `select s.bitrix_contact_id,c.review_count from app.document_review_counts c
 join app.students s on s.account_id=c.student_id join app.accounts a on a.id=s.account_id
 where a.deleted_at is null and s.bitrix_contact_id=any($1::bigint[])`, ids)
	if err != nil {
		return err
	}
	defer result.Close()
	for result.Next() {
		var id int64
		var count int
		if err := result.Scan(&id, &count); err != nil {
			return err
		}
		for _, row := range byContact[id] {
			row.ReviewCount = count
		}
	}
	return result.Err()
}

// GET /admin/v1/crm/record/{et}/{id}: one record with its student, parent, children, comments and log.
func (m *Module) record(w http.ResponseWriter, r *http.Request) error {
	et, err1 := strconv.Atoi(chi.URLParam(r, "et"))
	id, err2 := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err1 != nil || err2 != nil || et <= 0 || id <= 0 {
		return httpx.BadRequest("et and id must be numbers")
	}
	portal := m.portalNow(r.Context(), false).Portal
	rec, err := m.getRecord(r.Context(), portal, personaFrom(r.Context()), et, id)
	if err != nil {
		return err
	}
	if err := m.addUnsent(r.Context(), portal, personaFrom(r.Context()), rec); err != nil {
		return err
	}
	if rec.Log, err = m.readLog(r.Context(), portal, personaFrom(r.Context()), audit.Filter{Target: RecordTarget(et, id), Limit: 50}); err != nil {
		return err
	}
	if rec.Activity, err = m.contactActivity(r.Context(), rec.contact); err != nil {
		return err
	}
	if rec.ResultWaits, err = m.resultWaits(r.Context(), et, id, rec.StageID, str(rec.MovedTime)); err != nil {
		return err
	}
	if m.copy.Copied(r.Context(), [][2]int{{et, rec.CategoryID}}) {
		rec.SyncedAt = m.copy.SyncedAt(r.Context(), et, id)
	}
	if b := m.copy.BitrixID(r.Context(), et, id); b != 0 {
		rec.BitrixID = &b
	}
	return httpx.OK(w, rec)
}

// POST /admin/v1/crm/record/{et}/{id}/pull → the card: read this student from Bitrix24 into our copy now (the
// record, its contact and the contact's other deals and items), then answer as GET does. Changes made in Bitrix24
// itself otherwise show within seconds (its events) or 15 minutes (the regular check).
func (m *Module) pullRecord(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	_, ref, err := m.pageItem(r.Context(), et, id)
	if err != nil {
		return err
	}
	if !CanRead(personaFrom(r.Context()), ref) {
		return errCantOpen
	}
	if err := m.copy.Pull(r.Context(), et, id); err != nil {
		return bitrixUnavailable(err)
	}
	return m.record(w, r)
}

type chatLink struct {
	URL string `json:"url"`
}

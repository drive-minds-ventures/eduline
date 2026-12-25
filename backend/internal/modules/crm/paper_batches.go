package crm

// Papers go to Korea in one parcel: Ulaanbaatar picks the students whose papers are ready, sends them to the Seoul office
// together, Seoul marks the parcel received and sends each university its own students' papers (Cyberio, row 38).
// Sending one moves the cards on as before: D2 Mongolia by "Материал илгээсэн" and its date (trigger 115), D2 Korea's
// "1. МОНГОЛ" card to МАТЕРИАЛ ИЛГЭЭСЭН. D4 papers aren't here: foreign relations sends those (CP-011).

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

const (
	f1046Posted    = "UF_CRM_11_1792008430332" // Материал илгээсэн эсэх
	f1046PostedOn  = "UF_CRM_11_1792008453819" // its date
	f1046PostedYes = "2475"
	mnOnlineStage  = "DT1046_25:UC_67QD00" // 1.2.2: checked and applied online; the papers may leave
	mnPostedStage  = "DT1046_25:UC_D3WEKG"
)

// f1050Schools: a D2 Korea card's school, by the slot it came from.
var f1050Schools = []string{"UF_CRM_13_1786430297", "UF_CRM_13_1786430324", "UF_CRM_13_1786430340", "UF_CRM_13_1786430379", "UF_CRM_13_1786430399"}

// sendsPapers: the documents team, and the D2 Mongolia consultants whose students' papers these are.
func sendsPapers(p Persona) bool {
	return EditsAll(p) || slices.Contains(p.Teams, "docs") || slices.Contains(p.Teams, "d2mn")
}

// receivesPapers: the Seoul office.
func receivesPapers(p Persona) bool { return EditsAll(p) || slices.Contains(p.Teams, "d2kr") }

type postAddress struct{ School, Korean, Address, Phone string }

// postAddressOf is where a card's papers finally go: the school's own address (Сургуулийн мэдээлэл), as it is today. When
// that is blank, the one robot 1.0 copied onto the D2 Mongolia card.
func (m *Module) postAddressOf(ctx context.Context, p *Portal, all []*schoolinfo.Info, et int, it item) postAddress {
	names := m.schoolNames(ctx, p, et, it)
	a := postAddress{School: strings.Join(names, ", ")}
	if len(names) == 1 {
		if s := schoolinfo.Find(all, 0, names[0]); s != nil && s.Address().Address != "" {
			v := s.Address()
			a.Korean, a.Address, a.Phone = v.Office, v.Address, v.Phone
			return a
		}
	}
	if et == spD2MN {
		a.Korean, a.Address, a.Phone = strings.TrimSpace(str(it[f1046SchoolKorean])), strings.TrimSpace(str(it[f1046SchoolAddress])), strings.TrimSpace(str(it[f1046SchoolPhone]))
		if a.School == "" {
			a.School = strings.TrimSpace(str(it[f1046SchoolName]))
		}
	}
	if a.School == "" {
		a.School = "Сургууль сонгоогүй"
	}
	return a
}

type paperItem struct {
	EntityTypeID int     `json:"entityTypeId" db:"entity_type_id"`
	ItemID       int64   `json:"itemId" db:"item_id"`
	ContactID    *int64  `json:"contactId" db:"contact_id"`
	Student      string  `json:"student" db:"student"`
	School       string  `json:"school" db:"school"`
	SchoolKorean string  `json:"schoolKorean" db:"school_korean"`
	Address      string  `json:"address" db:"address"`
	Phone        string  `json:"phone" db:"phone"`
	ForwardedOn  *string `json:"forwardedOn" db:"forwarded_on"`
	ForwardNote  string  `json:"forwardNote" db:"forward_note"`
	Translation  string  `json:"translation" db:"-"`
	Ready        bool    `json:"ready" db:"-"`
}

type paperBatch struct {
	ID         string      `json:"id" db:"id"`
	Carrier    string      `json:"carrier" db:"carrier"`
	Tracking   string      `json:"tracking" db:"tracking"`
	SentOn     string      `json:"sentOn" db:"sent_on"`
	Note       string      `json:"note" db:"note"`
	SentBy     string      `json:"sentBy" db:"sent_by"`
	ReceivedOn *string     `json:"receivedOn" db:"received_on"`
	ReceivedBy string      `json:"receivedBy" db:"received_by"`
	Items      []paperItem `json:"items" db:"-"`
}

const paperBatchSQL = `select b.id::text, b.carrier, b.tracking, b.sent_on::text, b.note, coalesce(c.display_name, '') as sent_by,
	b.received_on::text, coalesce(v.display_name, '') as received_by
	from app.paper_batches b left join app.staff_members c on c.account_id = b.created_by left join app.staff_members v on v.account_id = b.received_by `

const paperItemCols = `entity_type_id, item_id, contact_id, student, school, school_korean, address, phone, forwarded_on::text, forward_note`

// openPapers: the cards whose papers have not left yet, with whether they are ready.
func (m *Module) openPapers(ctx context.Context) ([]paperItem, map[itemKey]item, error) {
	p := m.portalNow(ctx, false).Portal
	byKey := map[itemKey]item{}
	var rows []*Row
	for _, q := range []struct {
		et, category int
		stages       []string
		sel          []string
	}{
		{spD2MN, 25, []string{mnOnlineStage}, append([]string{f1046OtherSchool, f1046SchoolName, f1046SchoolKorean, f1046SchoolAddress, f1046SchoolPhone, f1046Posted, f1046PostedOn}, f1046Choice[:]...)},
		{spD2KR, 33, mnStages[:4], append([]string{rules.KR.OtherName}, f1050Schools...)},
	} {
		items, err := m.listItems(ctx, q.et, map[string]any{"categoryId": q.category, "@stageId": q.stages}, append(append(slices.Clone(baseSelect), "parentId2"), q.sel...), nil, 1000)
		if err != nil {
			return nil, nil, bitrixUnavailable(err)
		}
		for _, it := range items {
			id := num(it["id"])
			byKey[itemKey{q.et, id}] = it
			rows = append(rows, &Row{EntityTypeID: q.et, ID: id, StageID: str(it["stageId"]), ContactID: nullable(num(it["contactId"])), ParentID2: nullable(num(it["parentId2"]))})
		}
	}
	if err := m.attachDeals(ctx, rows); err != nil {
		return nil, nil, bitrixUnavailable(err)
	}
	if err := m.attachContacts(ctx, rows, nil); err != nil {
		return nil, nil, bitrixUnavailable(err)
	}
	deals := make([]int64, 0, len(rows))
	for _, r := range rows {
		deals = append(deals, r.DealID)
	}
	own, err := ownValues(ctx, m.d.DB, deals)
	if err != nil {
		return nil, nil, err
	}
	gone := map[itemKey]bool{}
	sent, err := m.d.DB.Query(ctx, `select entity_type_id, item_id from app.paper_batch_items`)
	if err != nil {
		return nil, nil, err
	}
	var k itemKey
	if _, err := pgx.ForEachRow(sent, []any{&k.et, &k.id}, func() error { gone[k] = true; return nil }); err != nil {
		return nil, nil, err
	}
	schools, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		return nil, nil, err
	}
	out := []paperItem{}
	for _, r := range rows {
		key := itemKey{r.EntityTypeID, r.ID}
		if gone[key] {
			continue
		}
		it := byKey[key]
		a := m.postAddressOf(ctx, p, schools, r.EntityTypeID, it)
		x := paperItem{EntityTypeID: r.EntityTypeID, ItemID: r.ID, ContactID: r.ContactID, Student: str(it["title"]), School: a.School, SchoolKorean: a.Korean, Address: a.Address, Phone: a.Phone}
		if r.Contact != nil && r.Contact.Name != "" {
			x.Student = r.Contact.Name
		}
		if o := own[r.DealID]; o[ownTranslate] != "" {
			if x.Translation = o[ownTrStatus]; x.Translation == "" {
				x.Translation = "waiting"
			}
		}
		// Not handed over for translation: the card's own stage says whether the papers are ready.
		x.Ready = x.Translation == "ready" || x.Translation == "sent" || (x.Translation == "" && (r.EntityTypeID == spD2MN || r.StageID == trStages["ready"]))
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b paperItem) int { return strings.Compare(a.School+"\x00"+a.Student, b.School+"\x00"+b.Student) })
	return out, byKey, nil
}

// GET /admin/v1/crm/paper-batches: ready to send (for who sends), and the parcels: on the way, received but not all sent
// on, and those finished in the last 60 days.
func (m *Module) paperBatches(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	if !sendsPapers(p) && !receivesPapers(p) {
		return httpx.ErrForbidden
	}
	open := []paperItem{}
	var err error
	if sendsPapers(p) {
		if open, _, err = m.openPapers(ctx); err != nil {
			return err
		}
	}
	rows, err := m.d.DB.Query(ctx, paperBatchSQL+`where b.sent_on > current_date - 60 or b.received_on is null
		or exists (select 1 from app.paper_batch_items i where i.batch_id = b.id and i.forwarded_on is null) order by b.sent_on desc, b.created_at desc`)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByNameLax[paperBatch])
	if err != nil {
		return err
	}
	at := map[string]int{}
	ids := make([]string, len(list))
	for i := range list {
		at[list[i].ID], ids[i], list[i].Items = i, list[i].ID, []paperItem{}
	}
	rows, err = m.d.DB.Query(ctx, `select batch_id::text, `+paperItemCols+` from app.paper_batch_items where batch_id = any($1::uuid[]) order by school, student`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var batch string
		var x paperItem
		if err := rows.Scan(&batch, &x.EntityTypeID, &x.ItemID, &x.ContactID, &x.Student, &x.School, &x.SchoolKorean, &x.Address, &x.Phone, &x.ForwardedOn, &x.ForwardNote); err != nil {
			return err
		}
		list[at[batch]].Items = append(list[at[batch]].Items, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"open": open, "batches": list, "canSend": sendsPapers(p), "canReceive": receivesPapers(p)})
}

// POST /admin/v1/crm/paper-batches  {items: [{entityTypeId, itemId}], carrier, tracking, sentOn, note}
func (m *Module) sendPaperBatch(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !sendsPapers(personaFrom(ctx)) {
		return httpx.ErrForbidden
	}
	var in struct {
		Items []struct {
			EntityTypeID int   `json:"entityTypeId"`
			ItemID       int64 `json:"itemId"`
		} `json:"items"`
		Carrier  string `json:"carrier"`
		Tracking string `json:"tracking"`
		SentOn   string `json:"sentOn"`
		Note     string `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.SentOn == "" {
		in.SentOn = today()
	}
	if len(in.Items) == 0 || len(in.Items) > 200 || !isDate(in.SentOn) {
		return httpx.BadRequest("items or sentOn is not right")
	}
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	open, records, err := m.openPapers(ctx)
	if err != nil {
		return err
	}
	picked := []paperItem{}
	for _, x := range in.Items {
		i := slices.IndexFunc(open, func(o paperItem) bool { return o.EntityTypeID == x.EntityTypeID && o.ItemID == x.ItemID })
		if i < 0 {
			return httpx.NewError(http.StatusConflict, "changed", "Жагсаалт өөрчлөгдсөн байна. Хуудсаа шинэчлээд дахин сонгоно уу.")
		}
		if !slices.ContainsFunc(picked, func(o paperItem) bool { return o.EntityTypeID == x.EntityTypeID && o.ItemID == x.ItemID }) {
			picked = append(picked, open[i])
		}
	}
	id := uuid.NewString()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.paper_batches (id, carrier, tracking, sent_on, note, created_by) values ($1, $2, $3, $4::text::date, $5, nullif($6, '')::uuid)`,
			id, textIn(in.Carrier, 60), textIn(in.Tracking, 80), in.SentOn, textIn(in.Note, 500), actualFrom(ctx).AccountID); err != nil {
			return err
		}
		for _, x := range picked {
			if _, err := tx.Exec(ctx, `insert into app.paper_batch_items (batch_id, entity_type_id, item_id, contact_id, student, school, school_korean, address, phone)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, x.EntityTypeID, x.ItemID, x.ContactID, x.Student, x.School, x.SchoolKorean, x.Address, x.Phone); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "papers.send", "papers:"+id, map[string]any{"students": len(picked), "tracking": in.Tracking})
	})
	if uniqueViolation(err) {
		return httpx.NewError(http.StatusConflict, "changed", "Эдгээрийн зарим нь аль хэдийн илгээмжид орсон байна. Хуудсаа шинэчилнэ үү.")
	}
	if err != nil {
		return err
	}
	// The parcel is on its way whatever Bitrix24 says: a card that couldn't be moved on is named, so staff move it by hand.
	p := m.portalNow(ctx, false).Portal
	failed := []string{}
	for _, x := range picked {
		it := records[itemKey{x.EntityTypeID, x.ItemID}]
		fields := map[string]any{"stageId": trStages["sent"]}
		if x.EntityTypeID == spD2MN {
			fields = map[string]any{f1046Posted: f1046PostedYes, f1046PostedOn: in.SentOn, "stageId": mnPostedStage}
		}
		if !m.systemUpdate(ctx, p, x.EntityTypeID, it, fields, "материал Сөүл рүү илгээв") {
			failed = append(failed, x.Student)
		}
		m.translationReached(ctx, x.EntityTypeID, it, "sent")
	}
	m.bumpOwn()
	return httpx.OK(w, map[string]any{"ok": true, "id": id, "notMoved": failed})
}

// POST /admin/v1/crm/paper-batches/{sid}/received  {date}: the Seoul office has the parcel; "" takes it back.
func (m *Module) receivePaperBatch(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Date string `json:"date"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	return m.batchStep(w, r, in.Date, "papers.received", func(ctx context.Context, tx pgx.Tx, id, by string) (int64, error) {
		tag, err := tx.Exec(ctx, `update app.paper_batches b set received_on = nullif($2, '')::date, received_by = case when $2 <> '' then nullif($3, '')::uuid end
			where id = $1 and ($2 <> '' or not exists (select 1 from app.paper_batch_items i where i.batch_id = b.id and i.forwarded_on is not null))`, id, in.Date, by)
		return tag.RowsAffected(), err
	})
}

// POST /admin/v1/crm/paper-batches/{sid}/forward  {school, date, note?}: that university's papers went on; "" takes it back.
func (m *Module) forwardPapers(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		School string `json:"school"`
		Date   string `json:"date"`
		Note   string `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	return m.batchStep(w, r, in.Date, "papers.forward", func(ctx context.Context, tx pgx.Tx, id, by string) (int64, error) {
		tag, err := tx.Exec(ctx, `update app.paper_batch_items i set forwarded_on = nullif($3, '')::date, forwarded_by = case when $3 <> '' then nullif($4, '')::uuid end, forward_note = $5
			from app.paper_batches b where b.id = i.batch_id and b.id = $1 and b.received_on is not null and i.school = $2`, id, in.School, in.Date, by, textIn(in.Note, 200))
		return tag.RowsAffected(), err
	})
}

func (m *Module) batchStep(w http.ResponseWriter, r *http.Request, date, action string, step func(ctx context.Context, tx pgx.Tx, id, by string) (int64, error)) error {
	ctx, id := r.Context(), chi.URLParam(r, "sid")
	if !receivesPapers(personaFrom(ctx)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "Үүнийг Сөүлийн салбар тэмдэглэнэ.")
	}
	if uuid.Validate(id) != nil {
		return httpx.ErrNotFound
	}
	if date != "" && !isDate(date) {
		return httpx.NewError(http.StatusBadRequest, "bad_value", "Огноогоо шалгана уу.")
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		by := actualFrom(ctx).AccountID
		n, err := step(ctx, tx, id, by)
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.NewError(http.StatusConflict, "changed", "Илгээмжийн төлөв өөрчлөгдсөн байна. Хуудсаа шинэчилнэ үү.")
		}
		return audit.Log(ctx, tx, by, action, "papers:"+id, map[string]any{"date": date})
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

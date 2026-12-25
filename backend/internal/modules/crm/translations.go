package crm

// Translation: one status per student, the five of the Seoul team's sheet (met, waiting, doing, ready, sent), kept in the
// deal's own columns (OWN_TRANSLATE, OWN_TR_STATUS, OWN_TR_NOTE; shared/ownFields.ts). The documents team's page and
// the sheet's Орчуулга tab both read and write exactly these, so they always agree.
//
// The Bitrix24 stage says where the application is, not the translation. The two meet in D2 Korea's "1. МОНГОЛ"
// pipeline (1050/33), whose stages are the documents team's own: a new status takes the student's cards there forward
// (trStages), and a card moved forward in the dashboard takes the status along. Neither ever goes back by itself.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	ownTranslate = "OWN_TRANSLATE"
	ownTrStatus  = "OWN_TR_STATUS"
	ownTrNote    = "OWN_TR_NOTE"
)

var trStatuses = []string{"met", "waiting", "doing", "ready", "sent"}

// mnStages: pipeline 33 in order, and the status each stage says.
var mnStages = []string{"DT1050_33:NEW", "DT1050_33:UC_0E6F5U", "DT1050_33:UC_T0Q802", "DT1050_33:UC_XU3GY2", "DT1050_33:SUCCESS"}

// trStages: status → the stage it brings a 1050/33 card to. БҮРЭН БОЛСОН: every paper is in, so it can be translated.
var trStages = map[string]string{"doing": "DT1050_33:UC_T0Q802", "ready": "DT1050_33:UC_XU3GY2", "sent": "DT1050_33:SUCCESS"}

// paperStages: where a student's papers are gathered, for "Хараахан өгөөгүй".
var paperStages = []struct {
	et, category int
	stages       []string
}{
	{spD2MN, 25, []string{"DT1046_25:UC_DGBEVJ"}},
	{spD2MN, 31, []string{"DT1046_31:NEW"}},
	{spD4, 19, []string{"DT1042_19:UC_RSS1BZ"}},
	{spD4, 21, []string{"DT1042_21:NEW"}},
	{spD2KR, 33, []string{"DT1050_33:NEW", "DT1050_33:UC_0E6F5U"}},
}

var translatedPipelines = []int{5, 7, 9}

func doesTranslations(p Persona) bool { return EditsAll(p) || slices.Contains(p.Teams, "docs") }

type translationRow struct {
	DealID     int64      `json:"dealId"`
	CategoryID int        `json:"categoryId"`
	Student    string     `json:"student"`
	ContactID  int64      `json:"contactId"`
	AssignedBy *int64     `json:"assignedById"`
	Status     string     `json:"status"`
	Note       string     `json:"note"`
	Since      *time.Time `json:"since"`
	CanEdit    bool       `json:"canEdit"`
	// Opens is the card this person may open for the student: the deal, or one of the cards their papers are for.
	Opens *recordKey `json:"opens"`
}

type recordKey struct {
	EntityTypeID int   `json:"entityTypeId"`
	ID           int64 `json:"id"`
}

// GET /admin/v1/crm/translations: the students handed over for translation, by status; and, for the documents team, those
// gathering papers whom nobody handed over yet. A consultant sees their own students.
func (m *Module) translations(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	all := doesTranslations(p)
	rows, err := m.d.DB.Query(ctx, `select t.deal_id, coalesce(s.value, 'waiting'), coalesce(n.value, ''), coalesce(s.updated_at, t.updated_at)
		from app.crm_own_values t
		left join app.crm_own_values s on s.deal_id = t.deal_id and s.field = $2
		left join app.crm_own_values n on n.deal_id = t.deal_id and n.field = $3
		where t.field = $1 and (coalesce(s.value, '') <> 'sent' or s.updated_at > now() - interval '60 days')
		order by 4`, ownTranslate, ownTrStatus, ownTrNote)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (translationRow, error) {
		var x translationRow
		return x, row.Scan(&x.DealID, &x.Status, &x.Note, &x.Since)
	})
	if err != nil {
		return err
	}
	ids := make([]int64, len(list))
	for i, x := range list {
		ids[i] = x.DealID
	}
	deals, err := m.dealsByID(ctx, ids, []string{"contactId"})
	if err != nil {
		return bitrixUnavailable(err)
	}
	given := []translationRow{}
	for _, x := range list {
		d := deals[x.DealID]
		ref := refOf(2, d)
		if d == nil || !slices.Contains(translatedPipelines, ref.CategoryID) || (!all && !CanRead(p, ref)) {
			continue
		}
		x.CategoryID, x.ContactID, x.AssignedBy, x.CanEdit = ref.CategoryID, num(d["contactId"]), ref.AssignedByID, all || CanEdit(p, ref)
		if CanRead(p, ref) {
			x.Opens = &recordKey{2, x.DealID}
		}
		given = append(given, x)
	}
	waiting := []translationRow{}
	if all {
		if waiting, err = m.notHandedOver(ctx, ids); err != nil {
			return err
		}
	}
	for _, l := range [][]translationRow{given, waiting} {
		contacts := make([]int64, len(l))
		for i, x := range l {
			contacts[i] = x.ContactID
		}
		names, err := m.contactNames(ctx, contacts)
		if err != nil {
			return err
		}
		for i := range l {
			l[i].Student = names[l[i].ContactID]
		}
	}
	if err := m.cardsToOpen(ctx, p, given); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": given, "notGiven": waiting})
}

// cardsToOpen gives a card to those whose deal this person can't open (the documents team).
func (m *Module) cardsToOpen(ctx context.Context, p Persona, list []translationRow) error {
	want := map[int64][]int{}
	var contacts []int64
	for i, x := range list {
		if x.Opens == nil && x.ContactID != 0 {
			want[x.ContactID] = append(want[x.ContactID], i)
			contacts = append(contacts, x.ContactID)
		}
	}
	spaOf := map[int]int{5: spD4, 7: spD2MN, 9: spD2KR}
	for i := 0; i < len(contacts); i += 50 {
		for _, et := range []int{spD2KR, spD2MN, spD4} {
			cards, err := m.listItems(ctx, et, map[string]any{"@contactId": contacts[i:min(i+50, len(contacts))]}, slices.Clone(baseSelect), nil, 1000)
			if err != nil {
				return bitrixUnavailable(err)
			}
			for _, c := range cards {
				if !CanRead(p, refOf(et, c)) {
					continue
				}
				for _, n := range want[num(c["contactId"])] {
					if list[n].Opens == nil && spaOf[list[n].CategoryID] == et {
						list[n].Opens = &recordKey{et, num(c["id"])}
					}
				}
			}
		}
	}
	return nil
}

func (m *Module) notHandedOver(ctx context.Context, given []int64) ([]translationRow, error) {
	out := []translationRow{}
	var rows []*Row
	for _, s := range paperStages {
		items, err := m.listItems(ctx, s.et, map[string]any{"categoryId": s.category, "@stageId": s.stages}, []string{"id", "contactId", "parentId2", "assignedById", "movedTime"}, nil, 1000)
		if err != nil {
			return nil, bitrixUnavailable(err)
		}
		for _, it := range items {
			rows = append(rows, &Row{EntityTypeID: s.et, ID: num(it["id"]), ContactID: nullable(num(it["contactId"])), ParentID2: nullable(num(it["parentId2"])),
				AssignedByID: nullable(num(it["assignedById"])), MovedTime: it["movedTime"]})
		}
	}
	if err := m.attachDeals(ctx, rows); err != nil {
		return nil, bitrixUnavailable(err)
	}
	category := map[int]int{spD2MN: 7, spD4: 5, spD2KR: 9}
	seen := slices.Clone(given)
	for _, r := range rows {
		if r.DealID == 0 || r.ContactID == nil || slices.Contains(seen, r.DealID) {
			continue
		}
		seen = append(seen, r.DealID)
		x := translationRow{DealID: r.DealID, CategoryID: category[r.EntityTypeID], ContactID: *r.ContactID, AssignedBy: r.AssignedByID, CanEdit: true, Opens: &recordKey{r.EntityTypeID, r.ID}}
		if t, err := time.Parse(time.RFC3339, str(r.MovedTime)); err == nil {
			x.Since = &t
		}
		out = append(out, x)
	}
	return out, nil
}

// PATCH /admin/v1/crm/translations/{id}  {status?, note?}: a deal's translation. status "" takes the student off the list.
func (m *Module) patchTranslation(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Status *string `json:"status"`
		Note   *string `json:"note"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	if in.Status != nil && *in.Status != "" && !slices.Contains(trStatuses, *in.Status) {
		return httpx.NewError(http.StatusBadRequest, "bad_value", "Орчуулгын төлөв буруу байна.")
	}
	ctx := r.Context()
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return err
	}
	if p := personaFrom(ctx); !doesTranslations(p) && !CanEdit(p, ref) {
		return errCantEdit
	}
	if !slices.Contains(translatedPipelines, ref.CategoryID) {
		return httpx.BadRequest("this deal has no papers to translate")
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.setTranslation(ctx, tx, it, in.Status, in.Note, false) }); err != nil {
		return err
	}
	m.bumpOwn()
	moved := true
	if in.Status != nil && ref.CategoryID == 9 {
		moved = m.moveMongoliaCards(ctx, it, *in.Status)
	}
	return httpx.OK(w, map[string]any{"ok": true, "stagesMoved": moved})
}

func (m *Module) bumpOwn() {
	for _, et := range []int{2, spD4, spD2MN, spD2KR} {
		m.Bump(et)
	}
}

// setTranslation writes the deal's status and note, and logs them. forward: only when that is further than it is now.
func (m *Module) setTranslation(ctx context.Context, tx pgx.Tx, deal item, status, note *string, forward bool) error {
	id := num(deal["id"])
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('crm-own'), hashtext($1))`, strconv.FormatInt(id, 10)); err != nil {
		return err
	}
	all, err := ownValues(ctx, tx, []int64{id})
	if err != nil {
		return err
	}
	now := all[id]
	if forward && status != nil && now[ownTranslate] != "" && slices.Index(trStatuses, *status) <= slices.Index(trStatuses, now[ownTrStatus]) {
		return nil
	}
	next := map[string]string{}
	if status != nil {
		next[ownTranslate], next[ownTrStatus] = "Y", *status
		if *status == "" {
			next[ownTranslate] = ""
		}
	}
	if note != nil {
		next[ownTrNote] = textIn(*note, 500)
	}
	var changes []Change
	for _, code := range sortedKeys(next) {
		if now[code] == next[code] {
			continue
		}
		f := ownFieldOf(code)
		changes = append(changes, Change{Code: code, Label: f.Label, Before: f.shown(now[code]), After: f.shown(next[code])})
		if err := setOwn(ctx, tx, id, code, next[code], actualFrom(ctx).AccountID); err != nil {
			return err
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return m.logTx(ctx, tx, "update", 2, id, LogData{Title: str(deal["title"]), Via: "person", Changes: changes})
}

// moveMongoliaCards takes the student's open 1050/33 cards forward to the status's stage; false when one couldn't be.
func (m *Module) moveMongoliaCards(ctx context.Context, deal item, status string) bool {
	to := trStages[status]
	if to == "" || !m.d.Bitrix.WriteEnabled() {
		return true
	}
	cards, err := m.contactItems(ctx, m.own(ctx, spD2KR), spD2KR, num(deal["contactId"]), num(deal["id"]), map[string]any{"categoryId": 33}, slices.Clone(baseSelect), 50)
	if err != nil {
		logWarn(ctx, "crm: translation cards not read", err)
		return false
	}
	p, ok := m.portalNow(ctx, false).Portal, true
	for _, c := range cards {
		if at := slices.Index(mnStages, str(c["stageId"])); at >= 0 && at < slices.Index(mnStages, to) {
			ok = m.systemUpdate(ctx, p, spD2KR, c, map[string]any{"stageId": to}, "орчуулгын төлөв") && ok
		}
	}
	m.Bump(spD2KR)
	return ok
}

// translationFollows: a 1050/33 card moved in the dashboard takes the student's translation status along.
func (m *Module) translationFollows(ctx context.Context, et int, it item, stageID string) {
	if et == spD2MN && stageID == mnPostedStage {
		m.translationReached(ctx, et, it, "sent")
	}
	if et != spD2KR {
		return
	}
	for status, stage := range trStages {
		if stage == stageID {
			m.translationReached(ctx, et, it, status)
		}
	}
}

func (m *Module) translationReached(ctx context.Context, et int, it item, status string) {
	dealID, err := m.itemDealID(ctx, et, it)
	if err != nil || dealID == 0 {
		return
	}
	deal := item{"id": dealID, "title": str(it["title"])}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.setTranslation(ctx, tx, deal, &status, nil, true) }); err != nil {
		logWarn(ctx, "crm: translation status not moved along", err)
		return
	}
	m.bumpOwn()
}

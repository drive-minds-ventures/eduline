package crm

// Reads for the Seoul (D2 Korea) student card: what the dashboard keeps beside a
// record (app.crm_extras), each university's own steps (app.crm_school_prefs), and the home screen's
// follow-ups. The moves themselves come in phase 3.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

const d1Time = "2006-01-02 15:04:05" // the Worker's (D1) time format, which the web app parses

// GET /admin/v1/crm/flow/extras/{et}/{id}: the dashboard's notes on a record (exam, materials, admissions, later).
func (m *Module) extras(w http.ResponseWriter, r *http.Request) error {
	et, err1 := strconv.Atoi(chi.URLParam(r, "et"))
	id, err2 := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err1 != nil || err2 != nil {
		return httpx.BadRequest("et and id must be numbers")
	}
	ctx := r.Context()
	p := personaFrom(ctx)
	res, err := m.copy.CallFull(ctx, "crm.item.get", map[string]any{"entityTypeId": et, "id": id, "useOriginalUfNames": "Y"})
	if err != nil {
		return bitrixErr(err)
	}
	it := decodeItem(res.Result, "item")
	if it == nil {
		return httpx.ErrNotFound
	}
	if !CanRead(p, refOf(et, it)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "You can’t open this record.")
	}
	rows, err := m.d.DB.Query(ctx, `select key, value, updated_by, updated_at from app.crm_extras where entity_type_id = $1 and item_id = $2`, et, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := map[string]any{}
	allowed := SensitiveGroupsFor(p)
	for rows.Next() {
		var key, by string
		var raw []byte
		var at time.Time
		if err := rows.Scan(&key, &raw, &by, &at); err != nil {
			return err
		}
		var v map[string]any
		if json.Unmarshal(raw, &v) != nil || v == nil {
			continue // not an object: skip, as the Worker did with a broken row
		}
		if key == "admissions" {
			if err := m.withSealedAdmissions(ctx, et, id, v); err != nil {
				return err
			}
			clean := map[string]any{}
			for k, s := range cleanAdmissions(v, allowed) {
				clean[k] = s
			}
			v = clean
		}
		v["_by"], v["_at"] = by, at.UTC().Format(d1Time)
		out[key] = v
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if et == 2 {
		signed, err := m.appContract(ctx, id)
		if err != nil {
			return err
		}
		if signed != nil {
			out["appContract"] = signed
		}
	}
	return httpx.OK(w, out)
}

// GET /admin/v1/crm/flow/school/{key}?program=717: a university's steps for the programme (from its page,
// app.school_info; infoId is that page), and its extra materials.
func (m *Module) schoolPrefs(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	key := cut(chi.URLParam(r, "key"), 120)
	var materials []byte
	var by *string
	var at *time.Time
	err := m.d.DB.QueryRow(ctx, `select materials, updated_by, updated_at from app.crm_school_prefs where school_key = $1`, key).
		Scan(&materials, &by, &at)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	var mats json.RawMessage = []byte("[]")
	if len(materials) > 0 && materials[0] == '[' {
		mats = materials
	}
	var atStr *string
	if at != nil {
		s := at.UTC().Format(d1Time)
		atStr = &s
	}
	portal := m.portalNow(ctx, false).Portal
	program, _ := strconv.Atoi(r.URL.Query().Get("program"))
	id := key + "|" + programDegree[program]
	prefs, err := m.stepPrefs(ctx, portal, []string{id})
	if err != nil {
		return err
	}
	all, err := schoolinfo.Load(ctx, m.d.DB)
	if err != nil {
		return err
	}
	var infoID *string
	if s := m.schoolOfKey(ctx, portal, all, key); s != nil {
		infoID = &s.ID
	}
	custom := !slices.Equal(prefs[id].Order, schoolinfo.DefaultOrder) || len(prefs[id].Skip) > 0
	return httpx.OK(w, map[string]any{"steps": prefs[id], "custom": custom, "infoId": infoID, "materials": mats, "by": by, "at": atStr})
}

// followRow is a Seoul deal on the home screen's follow-up lists.
type followRow struct {
	Row
	Date    *string `json:"date,omitempty"`
	Reason  any     `json:"reason,omitempty"`
	Kind    string  `json:"kind,omitempty"`
	Schools int     `json:"schools,omitempty"`
}

// GET /admin/v1/crm/flow/kr/followups: Seoul students who need a decision, and the contact-later list with dates.
func (m *Module) krFollowups(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	empty := map[string]any{"decisions": []any{}, "later": []any{}}
	cat := krCat()
	if v := r.URL.Query().Get("pipeline"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return httpx.BadRequest("pipeline must be a number")
		}
		cat = n
	}
	stages, ok := laterOf(cat)
	if !ok {
		return httpx.BadRequest("pipeline has no contact-later list")
	}
	var scope *Scope
	for _, s := range ScopesFor(p) {
		if s.EntityTypeID == -1 || (s.EntityTypeID == 2 && s.CategoryID == cat) {
			scope = &s
			break
		}
	}
	if scope == nil {
		return httpx.OK(w, empty)
	}
	own := map[string]any{}
	if scope.Own {
		if p.BitrixUserID == nil {
			return httpx.OK(w, empty)
		}
		own["assignedById"] = *p.BitrixUserID
	}
	with := func(f map[string]any) map[string]any {
		for k, v := range own {
			f[k] = v
		}
		return f
	}
	portal := m.portalNow(ctx, false).Portal
	defs := portal.Fields["2"]
	var extra []string
	for _, c := range []string{rules.KR.RecontactDate, rules.KR.RecontactReason} {
		if defs[c] != nil {
			extra = append(extra, c)
		}
	}
	row := func(d item) followRow {
		ref := refOf(2, d)
		vals := map[string]any{}
		for _, c := range extra {
			vals[c] = d[c]
		}
		return followRow{Row: Row{Key: fmt.Sprintf("2:%d", num(d["id"])), EntityTypeID: 2, ID: num(d["id"]), Title: d["title"], StageID: ref.StageID,
			CategoryID: ref.CategoryID, AssignedByID: ref.AssignedByID, UpdatedTime: d["updatedTime"], MovedTime: d["movedTime"], CreatedTime: d["createdTime"],
			ContactID: nullable(num(d["contactId"])), CanEdit: CanEdit(p, ref), Values: vals}}
	}

	// ЭРГЭН ХОЛБОГДОХ: the date and reason from the deal, or the dashboard's note for students moved there before the fields existed.
	lat, err := m.listItems(ctx, 2, with(map[string]any{"categoryId": cat, "stageId": stages.later}), append(slices.Clone(baseSelect), extra...),
		map[string]string{"movedTime": "DESC"}, 300)
	if err != nil {
		return bitrixUnavailable(err)
	}
	ids := make([]int64, 0, len(lat))
	for _, d := range lat {
		ids = append(ids, num(d["id"]))
	}
	notes := map[int64]struct {
		Date   string `json:"date"`
		Reason any    `json:"reason"`
	}{}
	if len(ids) > 0 {
		rows, err := m.d.DB.Query(ctx, `select item_id, value from app.crm_extras where entity_type_id = 2 and key = 'later' and item_id = any($1)`, ids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var raw []byte
			if rows.Scan(&id, &raw) == nil {
				n := notes[id]
				_ = json.Unmarshal(raw, &n)
				notes[id] = n
			}
		}
		rows.Close()
	}
	later := []*followRow{}
	for _, d := range lat {
		if !CanRead(p, refOf(2, d)) {
			continue
		}
		n := notes[num(d["id"])]
		fr := row(d)
		date := jsString(d[rules.KR.RecontactDate])
		if date == "" {
			date = n.Date
		}
		if len(date) > 10 {
			date = date[:10]
		}
		if date != "" {
			fr.Date = &date
		}
		fr.Reason = d[rules.KR.RecontactReason]
		if isBlank(fr.Reason) {
			fr.Reason = n.Reason
		}
		if isBlank(fr.Reason) {
			fr.Reason = nil
		}
		later = append(later, &fr)
	}
	slices.SortStableFunc(later, func(a, b *followRow) int {
		da, db := "9999", "9999"
		if a.Date != nil {
			da = *a.Date
		}
		if b.Date != nil {
			db = *b.Date
		}
		return strings.Compare(da, db)
	})

	if cat != krCat() { // only Seoul's schools answer one by one
		all := make([]*Row, len(later))
		for i, x := range later {
			all[i] = &x.Row
		}
		if err := m.attachContacts(ctx, all, nil); err != nil {
			return bitrixUnavailable(err)
		}
		return httpx.OK(w, map[string]any{"decisions": []any{}, "later": later})
	}

	// Needs a decision: confirmed deals whose Seoul applications all ended with no school chosen.
	it := rules.KR.Item
	spa, krPipe := rules.KR.SPA["ET"], rules.KR.SPA["KR"]
	// The student's items and deal share the contact (student_link.go).
	ended, err := m.listItems(ctx, spa, map[string]any{"categoryId": krPipe, "@stageId": []string{it["REJECTED"], it["NOT_CHOSEN"]}}, []string{"id", "contactId"}, nil, 2000)
	if err != nil {
		return bitrixUnavailable(err)
	}
	var contactIDs []int64
	for _, x := range ended {
		if id := num(x["contactId"]); id != 0 && !slices.Contains(contactIDs, id) {
			contactIDs = append(contactIDs, id)
		}
	}
	decisions := []*followRow{}
	for i := 0; i < len(contactIDs); i += 50 {
		part := contactIDs[i:min(i+50, len(contactIDs))]
		ds, err := m.listItems(ctx, 2, with(map[string]any{"@contactId": part, "stageId": rules.KR.Deal["WON"]}), baseSelect, nil, 500)
		if err != nil {
			return bitrixUnavailable(err)
		}
		ks, err := m.listItems(ctx, spa, map[string]any{"categoryId": krPipe, "@contactId": part}, []string{"id", "contactId", "parentId2", "categoryId", "stageId"}, nil, 2000)
		if err != nil {
			return bitrixUnavailable(err)
		}
		var dealIDs []int64
		for _, d := range ds {
			dealIDs = append(dealIDs, num(d["id"]))
		}
		next, err := nextDeals(ctx, m.d.DB, dealIDs)
		if err != nil {
			return err
		}
		for _, d := range ds {
			if !CanRead(p, refOf(2, d)) || next[num(d["id"])] != 0 { // applied again already, under another deal
				continue
			}
			var mine []krItem
			for _, k := range ks {
				if num(k["contactId"]) == num(d["contactId"]) && ofDeal(k, num(d["id"])) {
					mine = append(mine, krItem{CategoryID: int(num(k["categoryId"])), StageID: str(k["stageId"])})
				}
			}
			if kind := needsDecision(mine); kind != "" {
				fr := row(d)
				fr.Kind = kind
				for _, k := range mine {
					if k.StageID != it["SWAPPED"] && k.StageID != it["CANCELLED"] {
						fr.Schools++
					}
				}
				decisions = append(decisions, &fr)
			}
		}
	}
	all := make([]*Row, 0, len(later)+len(decisions))
	for _, x := range later {
		all = append(all, &x.Row)
	}
	for _, x := range decisions {
		all = append(all, &x.Row)
	}
	if err := m.attachContacts(ctx, all, nil); err != nil {
		return bitrixUnavailable(err)
	}
	return httpx.OK(w, map[string]any{"decisions": decisions, "later": later})
}

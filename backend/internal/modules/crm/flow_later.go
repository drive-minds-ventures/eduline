package crm

import (
	"context"
	"net/http"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── contact later and revive ───────────── */

// recontactFields: the two ЭРГЭН ХОЛБОГДОХ fields, when the portal has them.
func recontactFields(p *Portal, reason string, date string) map[string]any {
	defs := p.Fields["2"]
	out := map[string]any{}
	if defs[rules.KR.RecontactReason] != nil {
		out[rules.KR.RecontactReason] = reason
	}
	if defs[rules.KR.RecontactDate] != nil {
		out[rules.KR.RecontactDate] = date
	}
	return out
}

// laterPipeline: a deal pipeline's stages around "not now".
type laterPipeline struct {
	later, failed, possible, consult string
	// notifies: a robot at the stage waits for the date and tells the owner, so a changed date needs the deal to enter again.
	notifies bool
}

// laterOf: every consultant pipeline works the same way (Cyberio, row 43). false for a pipeline without such a list.
func laterOf(category int) (laterPipeline, bool) {
	switch category {
	case krCat():
		return laterPipeline{krDealStage("LATER"), krDealStage("FAILED"), krDealStage("POSSIBLE"), krDealStage("CONSULT"), true}, true
	case 7: // ЭРГЭЭД ХОЛБОГДОХ
		return laterPipeline{"C7:UC_V03C74", "C7:UC_1AJE9D", "C7:UC_5TDJ46", "C7:PREPARATION", false}, true
	case 5: // ДАРАА БҮРТГЭХ БОЛОМЖТОЙ
		return laterPipeline{"C5:LOSE", "C5:UC_41CK1S", "C5:UC_ACIQ3T", "C5:UC_8O3XVR", true}, true
	}
	return laterPipeline{}, false
}

// laterDeal is a consultant's deal this person may change, and its pipeline's stages.
func (m *Module) laterDeal(ctx context.Context, id int64) (item, laterPipeline, error) {
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return nil, laterPipeline{}, err
	}
	l, ok := laterOf(ref.CategoryID)
	if !ok {
		return nil, l, httpx.NewError(http.StatusBadRequest, "bad_deal", "This deal has no contact-later list.")
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return nil, l, errCantEdit
	}
	return it, l, nil
}

// toLater moves the deal to ЭРГЭН ХОЛБОГДОХ. A deal already there goes out and back in, because the robot that
// notifies the owner sets its wait when the deal enters the stage.
func (m *Module) toLater(ctx context.Context, p *Portal, deal item, fields map[string]any) error {
	id := num(deal["id"])
	l, _ := laterOf(int(num(deal["categoryId"])))
	if str(deal["stageId"]) == l.later {
		if !l.notifies {
			_, err := m.writeRecord(ctx, p, 2, id, fields, "", ours)
			return err
		}
		if _, err := m.writeRecord(ctx, p, 2, id, fields, l.failed, ours); err != nil {
			return err
		}
		_, err := m.writeRecord(ctx, p, 2, id, nil, l.later, ours)
		return err
	}
	_, err := m.writeRecord(ctx, p, 2, id, fields, l.later, ours)
	return err
}

func withFields(base map[string]any, more map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// POST /admin/v1/crm/flow/deal/{id}/later  {reason, date?, fields?}: "not now". The date shows on the consultant's home
// page; in Seoul and D4 Bitrix24 also notifies the owner at 09:00 (it reads the two deal fields).
func (m *Module) later(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, _, err := m.laterDeal(ctx, id)
	if err != nil {
		return err
	}
	var in struct {
		Reason string         `json:"reason"`
		Date   string         `json:"date"`
		Fields map[string]any `json:"fields"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	reason := textIn(in.Reason, 1000)
	if reason == "" {
		return httpx.NewError(http.StatusBadRequest, "reason_needed", "Write why the student can’t go ahead now.")
	}
	date := ""
	if isDate(in.Date) {
		date = in.Date
	}
	portal := m.portalNow(ctx, false).Portal
	if err := m.toLater(ctx, portal, it, withFields(in.Fields, recontactFields(portal, reason, date))); err != nil {
		return err
	}
	if err := m.putExtra(ctx, 2, id, "later", map[string]any{"reason": reason, "date": nilIfEmpty(date)}); err != nil {
		return err
	}
	text := actualFrom(ctx).Name + ": эргэн холбогдох"
	if date != "" {
		text += " (" + date + ")"
	}
	m.timelineComment(ctx, 2, id, text+". "+reason, "")
	return httpx.OK(w, map[string]bool{"ok": true})
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// POST /admin/v1/crm/flow/deal/{id}/revive  {to?: "consult"}: the student is ready again. Back to 3 Бүртгэх
// боломжтой (or to the consultation), the date cleared.
func (m *Module) revive(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, l, err := m.laterDeal(ctx, id)
	if err != nil {
		return err
	}
	if st := str(it["stageId"]); st != l.later && st != l.failed {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a student on the contact-later list can be revived.")
	}
	var in struct {
		goOn
		To string `json:"to"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	to := l.possible
	if in.To == "consult" {
		to = l.consult
	}
	portal := m.portalNow(ctx, false).Portal
	fields := map[string]any{}
	if portal.Fields["2"][rules.KR.RecontactDate] != nil {
		fields[rules.KR.RecontactDate] = ""
	}
	if _, err := m.writeRecord(ctx, portal, 2, id, fields, to, in.ours()); err != nil {
		return err
	}
	ex, err := m.readExtras(ctx, 2, id)
	if err != nil {
		return err
	}
	if ex["later"] != nil {
		next := stripMeta(ex["later"])
		next["revivedAt"] = today()
		if err := m.putExtra(ctx, 2, id, "later", next); err != nil {
			return err
		}
	}
	where := "«Зөвлөгөө»"
	if to == l.possible {
		where = "«Бүртгэх боломжтой»"
	}
	m.timelineComment(ctx, 2, id, actualFrom(ctx).Name+": эргэн холбогдсон, "+where+" руу буцаав.", "")
	return httpx.OK(w, map[string]any{"ok": true, "stageId": to})
}

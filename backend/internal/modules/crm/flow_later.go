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

// toLater moves the deal to ЭРГЭН ХОЛБОГДОХ. A deal already there goes out and back in, because the robot that
// notifies the owner sets its wait when the deal enters the stage.
func (m *Module) toLater(ctx context.Context, p *Portal, deal item, fields map[string]any) error {
	id := num(deal["id"])
	if str(deal["stageId"]) == krDealStage("LATER") {
		if _, err := m.writeRecord(ctx, p, 2, id, fields, krDealStage("FAILED"), writeOpts{}); err != nil {
			return err
		}
		_, err := m.writeRecord(ctx, p, 2, id, nil, krDealStage("LATER"), writeOpts{})
		return err
	}
	_, err := m.writeRecord(ctx, p, 2, id, fields, krDealStage("LATER"), writeOpts{})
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

// POST /admin/v1/crm/flow/deal/{id}/later  {reason, date?, fields?}: "not now". Bitrix24 notifies the owner at
// 09:00 on the date (it reads the two deal fields).
func (m *Module) later(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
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
	m.timelineComment(ctx, 2, id, text+" — "+reason, "")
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
	it, ref, err := m.krDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(personaFrom(ctx), ref) {
		return errCantEdit
	}
	if st := str(it["stageId"]); st != krDealStage("LATER") && st != krDealStage("FAILED") {
		return httpx.NewError(http.StatusBadRequest, "bad_stage", "Only a student on the contact-later list can be revived.")
	}
	var in struct {
		To string `json:"to"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	to := krDealStage("POSSIBLE")
	if in.To == "consult" {
		to = krDealStage("CONSULT")
	}
	portal := m.portalNow(ctx, false).Portal
	fields := map[string]any{}
	if portal.Fields["2"][rules.KR.RecontactDate] != nil {
		fields[rules.KR.RecontactDate] = ""
	}
	if _, err := m.writeRecord(ctx, portal, 2, id, fields, to, writeOpts{}); err != nil {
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
	if to == krDealStage("POSSIBLE") {
		where = "«Бүртгэх боломжтой»"
	}
	m.timelineComment(ctx, 2, id, actualFrom(ctx).Name+": эргэн холбогдсон, "+where+" руу буцаав.", "")
	return httpx.OK(w, map[string]any{"ok": true, "stageId": to})
}

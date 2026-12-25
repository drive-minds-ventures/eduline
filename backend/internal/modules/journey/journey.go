// Package journey — Module 5: the 5-step journey, live application status, per-school applications,
// and the Bitrix stage-change event handler. Owner: Bel.
package journey

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// Notifier is implemented by modules/notifications (kept as an interface to avoid an import cycle).
type Notifier interface {
	Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

type Module struct {
	d      *deps.Deps
	notify Notifier
	talks  Results
	crm    bitrix.Reader // our copy of the CRM where it can answer, else Bitrix24
}

// Results is crm.Activity: a refusal is told by a person (crm/result_talks.go).
type Results interface {
	ResultStage(ctx context.Context, et int, id int64, stageID string, moved *time.Time) (opened bool, err error)
}

func New(d *deps.Deps, n Notifier, crm bitrix.Reader, talks Results) *Module {
	return &Module{d: d, notify: n, crm: crm, talks: talks}
}

func (m *Module) Routes(r chi.Router) {
	r.Get("/journey", httpx.NotImplemented("Bel")) // 5 steps for the student's group + current step
	r.Get("/application-status", httpx.H(m.getStatus))
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/bitrix/pipelines/{categoryID}/stages", httpx.H(m.adminStages))
}

func (m *Module) RegisterJobs(q *jobs.Queue) { q.Handle(jobs.KindBitrixEvent, m.onBitrixEvent) }

/* ───────────── Application status (ported from the former `student-status` edge function) ───────────── */

func (m *Module) getStatus(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	studentID := p.AccountID
	// Guardians read their child's status through modules/guardians, which calls Status directly.
	if p.Kind != auth.KindStudent {
		return httpx.ErrForbidden
	}
	res, err := m.Status(r.Context(), studentID)
	if err != nil {
		slog.ErrorContext(r.Context(), "application status", "err", err)
		return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", "")
	}
	return httpx.OK(w, res)
}

// Status is the student's live deal status. Callers must have checked access to studentID.
func (m *Module) Status(ctx context.Context, studentID string) (map[string]any, error) {
	var contactID, dealID *int64
	var checking bool
	err := m.d.DB.QueryRow(ctx, `select bitrix_contact_id, bitrix_deal_id, bitrix_contact_id is null and match_contact_id is not null
		from app.students where account_id = $1`, studentID).Scan(&contactID, &dealID, &checking)
	if err == nil && checking { // the phone is on another card: staff say first whether it is the same person
		return map[string]any{"linked": false, "checkingDetails": true}, nil
	}
	if db.IsNoRows(err) || (err == nil && (dealID == nil || contactID == nil)) || !m.d.Bitrix.Configured() {
		return map[string]any{"linked": false}, nil
	}
	if err != nil {
		return nil, err
	}

	deal, err := bitrix.ReadDeal(ctx, m.crm, *dealID)
	if err != nil {
		return nil, err
	}
	// Defense in depth: the deal must still belong to this student's contact.
	if fmt.Sprint(deal["contactId"]) != strconv.FormatInt(*contactID, 10) {
		return map[string]any{"linked": false}, nil
	}
	category, _ := strconv.Atoi(fmt.Sprint(deal["categoryId"]))
	stageID := fmt.Sprint(deal["stageId"])
	m.rememberStage(ctx, *dealID, stageID, bxTime(deal["movedTime"]))

	all, err := bitrix.DealStagesFrom(ctx, m.crm, category)
	if err != nil {
		return nil, err
	}
	current := bitrix.Stage{ID: stageID, Name: stageID, Semantics: "process"}
	for _, s := range all {
		if s.ID == stageID {
			current = s
		}
	}
	stages, err := stagemap.For(ctx, m.d.DB, category, stagemap.In(all))
	if err != nil {
		return nil, err
	}
	road, index := bitrix.Road(all, current.ID)
	path := make([]map[string]string, len(road))
	for i, s := range road {
		path[i] = map[string]string{"id": s.ID, "name": s.Name}
	}
	pipelineName := bitrix.PipelineNames[category]
	if pipelineName == "" {
		pipelineName = fmt.Sprintf("Pipeline %d", category)
	}
	dealOut := bitrix.Filter(bitrix.EntityDeal, deal, bitrix.AudienceStudent)
	// Before the consultation stage nobody is working on the deal yet: the app asks the student to contact a
	// consultant instead of showing the stage, and there is no consultant to show.
	waiting := bitrix.BeforeConsultation(stages.Consult, road, index)
	var consultant map[string]any
	if !waiting {
		consultant = m.consultant(ctx, deal)
	}
	out := map[string]any{
		"id":                   *dealID,
		"pipeline":             map[string]any{"id": category, "name": pipelineName},
		"stage":                map[string]any{"id": current.ID, "name": current.Name, "semantics": current.Semantics, "color": current.Color, "index": index, "total": len(path)},
		"stages":               path,
		"updatedAt":            dealOut["updatedTime"],
		"consultant":           consultant,
		"waitingForConsultant": waiting,
		"contractOpen":         bitrix.ContractOpen(stages.Contract, all, current.ID),
	}
	if step := paymentStep(stageID, deal); step != "" {
		out["paymentStep"] = step
	}
	return map[string]any{"linked": true, "deal": out}, nil
}

// A stage prompts a statement check. It never authorizes a charge or exposes the staff-only deal value.
func paymentStep(stage string, deal map[string]any) string {
	if v, err := strconv.ParseFloat(fmt.Sprint(deal["opportunity"]), 64); err == nil && v <= 0 {
		return ""
	}
	switch stage {
	case "C3:UC_OQQN2T":
		return "training"
	case "C9:PREPAYMENT_INVOICE":
		if paid := fmt.Sprint(deal["ufCrm_1789181770267"]); paid != "" && paid != "<nil>" && paid != "false" {
			return ""
		}
		return "registration"
	case "C5:PREPAYMENT_INVOICE", "C7:EXECUTING":
		return "registration"
	}
	return ""
}

// consultant: "Хариуцсан зөвлөх" if set, else the deal's responsible person, but never the webhook's own user
// (deals created through the API get it as responsible; it is not a person).
func (m *Module) consultant(ctx context.Context, deal map[string]any) map[string]any {
	id := strings.TrimSpace(fmt.Sprint(deal[bitrix.FieldDealConsultant]))
	if id == "" || id == "<nil>" || id == "0" {
		id = strings.TrimSpace(fmt.Sprint(deal["assignedById"]))
	}
	if id == "" || id == "<nil>" || id == "0" || id == m.d.Bitrix.WebhookUserID() {
		return nil
	}
	var users []struct {
		Name     string `json:"NAME"`
		LastName string `json:"LAST_NAME"`
		Position string `json:"WORK_POSITION"`
		Photo    string `json:"PERSONAL_PHOTO"`
	}
	if err := m.crm.Read(ctx, "user.get", map[string]any{"ID": id}, &users); err != nil || len(users) == 0 {
		return nil // webhook may lack the `user` scope
	}
	u := users[0]
	name := strings.TrimSpace(u.Name + " " + u.LastName)
	if name == "" {
		name = "Eduline зөвлөх"
	}
	return map[string]any{"name": name, "position": nilIfEmpty(u.Position), "photoUrl": nilIfEmpty(u.Photo)}
}

func (m *Module) adminStages(w http.ResponseWriter, r *http.Request) error {
	cat, err := strconv.Atoi(chi.URLParam(r, "categoryID"))
	if err != nil {
		return httpx.BadRequest("categoryID")
	}
	s, err := bitrix.DealStagesFrom(r.Context(), m.crm, cat)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

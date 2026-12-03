// Package journey — Module 5: the 5-step journey, live application status, per-school applications,
// and the Bitrix stage-change event handler. Owner: Bel.
package journey

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// Notifier is implemented by modules/notifications (kept as an interface to avoid an import cycle).
type Notifier interface {
	Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error
}

type Module struct {
	d      *deps.Deps
	notify Notifier
}

func New(d *deps.Deps, n Notifier) *Module { return &Module{d: d, notify: n} }

func (m *Module) Routes(r chi.Router) {
	r.Get("/journey", httpx.NotImplemented("Bel")) // 5 steps for the student's group + current step from stage_maps
	r.Get("/application-status", httpx.H(m.getStatus))
	r.Get("/applications", httpx.NotImplemented("Bel")) // per-school SPA items (1042/1046/1050 → parentId1056)
}

func (m *Module) AdminRoutes(r chi.Router) {
	r.Get("/groups/{groupID}/stage-map", httpx.NotImplemented("Bel"))
	r.Put("/groups/{groupID}/stage-map", httpx.NotImplemented("Bel"))
	r.Get("/bitrix/pipelines/{categoryID}/stages", httpx.H(m.adminStages)) // helper for the stage-map editor
}

func (m *Module) RegisterJobs(q *jobs.Queue) { q.Handle(jobs.KindBitrixEvent, m.onBitrixEvent) }

/* ───────────── Application status (ported from the former `student-status` edge function) ───────────── */

type stage struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Semantics string  `json:"semantics,omitempty"` // process | success | failure
	Color     *string `json:"color,omitempty"`
}

type bxStatus struct {
	StatusID string `json:"STATUS_ID"`
	Name     string `json:"NAME"`
	Color    string `json:"COLOR"`
	Extra    struct {
		Semantics *string `json:"SEMANTICS"`
		Color     string  `json:"COLOR"`
	} `json:"EXTRA"`
}

func (s bxStatus) toStage() stage {
	sem := "process"
	if v := s.Extra.Semantics; v != nil {
		switch *v {
		case "S", "success":
			sem = "success"
		case "F", "failure", "apology":
			sem = "failure"
		}
	}
	color := s.Extra.Color
	if color == "" {
		color = s.Color
	}
	st := stage{ID: s.StatusID, Name: s.Name, Semantics: sem}
	if color != "" {
		st.Color = &color
	}
	return st
}

func (m *Module) stages(ctx context.Context, category int) ([]stage, error) {
	entity := "DEAL_STAGE"
	if category != 0 {
		entity = fmt.Sprintf("DEAL_STAGE_%d", category)
	}
	var list []bxStatus
	if err := m.d.Bitrix.Read(ctx, "crm.status.list", map[string]any{
		"order": map[string]string{"SORT": "ASC"}, "filter": map[string]string{"ENTITY_ID": entity},
	}, &list); err != nil {
		return nil, err
	}
	out := make([]stage, len(list))
	for i, s := range list {
		out[i] = s.toStage()
	}
	return out, nil
}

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
	err := m.d.DB.QueryRow(ctx, `select bitrix_contact_id, bitrix_deal_id from app.students where account_id = $1`, studentID).
		Scan(&contactID, &dealID)
	if db.IsNoRows(err) || (err == nil && (dealID == nil || contactID == nil)) || !m.d.Bitrix.Configured() {
		return map[string]any{"linked": false}, nil
	}
	if err != nil {
		return nil, err
	}

	var deal map[string]any
	if err := m.d.Bitrix.Read(ctx, "crm.deal.get", map[string]any{"id": *dealID}, &deal); err != nil {
		return nil, err
	}
	// Defense in depth: the deal must still belong to this student's contact.
	if fmt.Sprint(deal["CONTACT_ID"]) != strconv.FormatInt(*contactID, 10) {
		return map[string]any{"linked": false}, nil
	}
	category, _ := strconv.Atoi(fmt.Sprint(deal["CATEGORY_ID"]))
	stageID := fmt.Sprint(deal["STAGE_ID"])

	all, err := m.stages(ctx, category)
	if err != nil {
		return nil, err
	}
	current := stage{ID: stageID, Name: stageID, Semantics: "process"}
	for _, s := range all {
		if s.ID == stageID {
			current = s
		}
	}
	path := []stage{}
	index := -1
	for _, s := range all {
		if s.Semantics == "failure" || (bitrix.SideStages[s.ID] && s.ID != current.ID) {
			continue
		}
		if s.ID == current.ID {
			index = len(path)
		}
		path = append(path, stage{ID: s.ID, Name: s.Name})
	}
	pipelineName := bitrix.PipelineNames[category]
	if pipelineName == "" {
		pipelineName = fmt.Sprintf("Pipeline %d", category)
	}
	dealOut := bitrix.Filter(bitrix.EntityDeal, deal, bitrix.AudienceStudent)
	return map[string]any{
		"linked": true,
		"deal": map[string]any{
			"id":         *dealID,
			"pipeline":   map[string]any{"id": category, "name": pipelineName},
			"stage":      map[string]any{"id": current.ID, "name": current.Name, "semantics": current.Semantics, "color": current.Color, "index": index, "total": len(path)},
			"stages":     path,
			"updatedAt":  dealOut["DATE_MODIFY"],
			"consultant": m.consultant(ctx, deal),
		},
	}, nil
}

func (m *Module) consultant(ctx context.Context, deal map[string]any) map[string]any {
	id := strings.TrimSpace(fmt.Sprint(deal[bitrix.FieldDealConsultant]))
	if id == "" || id == "<nil>" {
		id = fmt.Sprint(deal["ASSIGNED_BY_ID"])
	}
	if id == "" || id == "<nil>" {
		return nil
	}
	var users []struct {
		Name     string `json:"NAME"`
		LastName string `json:"LAST_NAME"`
		Position string `json:"WORK_POSITION"`
		Photo    string `json:"PERSONAL_PHOTO"`
	}
	if err := m.d.Bitrix.Read(ctx, "user.get", map[string]any{"ID": id}, &users); err != nil || len(users) == 0 {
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
	s, err := m.stages(r.Context(), cat)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}

/* ───────────── Bitrix events → cache + notifications ───────────── */

func (m *Module) onBitrixEvent(ctx context.Context, payload json.RawMessage) error {
	var ev bitrix.Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		return err
	}
	m.d.Bitrix.Invalidate(strconv.FormatInt(ev.ID, 10))

	switch ev.Event {
	case "ONCRMDEALUPDATE", "ONCRMDEALADD":
		var studentID string
		err := m.d.DB.QueryRow(ctx, `select account_id from app.students where bitrix_deal_id = $1`, ev.ID).Scan(&studentID)
		if db.IsNoRows(err) {
			return nil // not an app student
		}
		if err != nil {
			return err
		}
		// TODO(Bel): compare with the last seen stage (store it on app.students) and only notify on a real
		// stage change; map the stage to a journey step via app.stage_maps; set contract_signed_at on WON.
		return m.notify.Notify(ctx, studentID, "bitrix", "Таны өргөдлийн явц шинэчлэгдлээ", "",
			map[string]any{"route": "/journey"})
	case "ONCRMDYNAMICITEMUPDATE", "ONCRMDYNAMICITEMADD":
		// TODO(Bel): SPA items (1042/1046/1050) → per-school application status changes.
	}
	return nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

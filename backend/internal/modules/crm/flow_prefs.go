package crm

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

/* ───────────── per university: extra materials ───────────── */

func canWorkOnItems(p Persona) bool {
	if EditsAll(p) {
		return true
	}
	for _, s := range ScopesFor(p) {
		if s.Access == "edit" && (s.EntityTypeID == -1 || (s.EntityTypeID == spa() && (s.CategoryID == rules.KR.SPA["KR"] || s.CategoryID == rules.KR.SPA["MN"]))) {
			return true
		}
	}
	return false
}

// PUT /admin/v1/crm/flow/school/{key}  {materials}. The steps are changed on the school's page (modules/schools).
func (m *Module) putSchoolPrefs(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if !canWorkOnItems(personaFrom(ctx)) {
		return httpx.NewError(http.StatusForbidden, "forbidden", "You can’t change university settings.")
	}
	key := cut(chi.URLParam(r, "key"), 120)
	if key == "" {
		return httpx.NewError(http.StatusBadRequest, "bad_key", "No university.")
	}
	var in struct {
		Materials json.RawMessage `json:"materials"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	var curMats []byte
	err := m.d.DB.QueryRow(ctx, `select materials from app.crm_school_prefs where school_key = $1`, key).Scan(&curMats)
	exists := err == nil
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	mats := curMats
	if in.Materials != nil {
		var list []map[string]any
		_ = json.Unmarshal(in.Materials, &list) // not a list: no materials
		clean := []map[string]string{}
		for i, x := range list {
			if i >= 30 {
				break
			}
			id := cut(notIDRe.ReplaceAllString(jsString(x["id"]), ""), 40)
			label := utf16Cut(strings.TrimFunc(jsString(x["label"]), isJSSpace), 200)
			if id != "" && label != "" {
				clean = append(clean, map[string]string{"id": id, "label": label})
			}
		}
		mats, _ = json.Marshal(clean)
	}
	a := actualFrom(ctx)
	by := a.Name
	if by == "" {
		by = a.Email
	}
	if _, err := m.d.DB.Exec(ctx, `insert into app.crm_school_prefs (school_key, materials, updated_by) values ($1, $2, $3)
		on conflict (school_key) do update set materials = excluded.materials, updated_by = excluded.updated_by, updated_at = now()`,
		key, nullJSON(mats), by); err != nil {
		return err
	}
	var before any
	if exists {
		before = map[string]any{"materials": rawOrNil(curMats)}
	}
	m.logAction(ctx, "school.prefs", 0, 0, LogData{Title: key, Via: "person", Changes: []Change{{Code: "SCHOOL", Label: "Сургуулийн тохиргоо",
		Before: before, After: map[string]any{"materials": rawOrNil(mats)}}}})
	return httpx.OK(w, map[string]bool{"ok": true})
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return b
}

func rawOrNil(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return json.RawMessage(b)
}

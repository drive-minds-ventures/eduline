package crm

// The live portal: the export snapshot refreshed with Bitrix24's own stage names and field options.
// Kept in memory for 10 minutes (1 minute when the refresh failed);
// Admin → Health can force a refresh.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// LivePortal is what GET /portal answers.
type LivePortal struct {
	*Portal
	Live     bool     `json:"live"`
	Warnings []string `json:"warnings"`
}

type portalCache struct {
	mu      sync.Mutex
	value   *LivePortal
	expires time.Time
}

// flexInt reads a number Bitrix24 sends as either "10" or 10.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil //nolint:nilerr // not a number: treat as unset
	}
	*f = flexInt(n)
	return nil
}

// portalNow returns the cached portal, refreshing it when stale (or when force is set).
func (m *Module) portalNow(ctx context.Context, force bool) *LivePortal {
	c := m.portal
	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && c.value != nil && time.Now().Before(c.expires) {
		return c.value
	}
	v := m.loadPortal(ctx)
	if err := m.namePackages(ctx, v.Portal); err != nil {
		logWarn(ctx, "crm: price packages not named", err)
	}
	ttl := time.Minute
	if v.Live {
		ttl = 10 * time.Minute
	}
	c.value, c.expires = v, time.Now().Add(ttl)
	return v
}

// StageEntityID is the status list (crm.status.list ENTITY_ID) that holds a pipeline's stages.
func StageEntityID(et, cat int) string {
	if et == 2 {
		if cat == 0 {
			return "DEAL_STAGE"
		}
		return fmt.Sprintf("DEAL_STAGE_%d", cat)
	}
	return fmt.Sprintf("DYNAMIC_%d_STAGE_%d", et, cat)
}

func (m *Module) loadPortal(ctx context.Context) *LivePortal {
	p := Snapshot()
	out := &LivePortal{Portal: p, Warnings: []string{}}
	if !m.d.Bitrix.Configured() {
		out.Warnings = append(out.Warnings, "BITRIX_WEBHOOK_URL is not set: using the export snapshot only.")
		return out
	}
	cmds := map[string]bitrix.Cmd{}
	for _, pipe := range p.Pipelines {
		cmds[fmt.Sprintf("s_%d_%d", pipe.EntityTypeID, pipe.CategoryID)] = bitrix.Cmd{Method: "crm.status.list", Params: map[string]any{"filter": map[string]any{"ENTITY_ID": StageEntityID(pipe.EntityTypeID, pipe.CategoryID)}, "order": map[string]any{"SORT": "ASC"}}}
	}
	typeSet := map[int]bool{2: true, 3: true}
	for _, pipe := range p.Pipelines {
		typeSet[pipe.EntityTypeID] = true
	}
	types := make([]int, 0, len(typeSet))
	for et := range typeSet {
		types = append(types, et)
	}
	sort.Ints(types)
	for _, et := range types {
		cmds[fmt.Sprintf("f_%d", et)] = bitrix.Cmd{Method: "crm.item.fields", Params: map[string]any{"entityTypeId": et, "useOriginalUfNames": "Y"}}
	}
	res, err := m.copy.Batch(ctx, cmds)
	if err != nil {
		out.Warnings = append(out.Warnings, "Live refresh failed, using the export snapshot: "+err.Error())
		return out
	}
	for i := range p.Pipelines {
		pipe := &p.Pipelines[i]
		var rows []struct {
			StatusID  string  `json:"STATUS_ID"`
			Name      string  `json:"NAME"`
			Sort      flexInt `json:"SORT"`
			Color     string  `json:"COLOR"`
			Semantics string  `json:"SEMANTICS"`
		}
		_ = json.Unmarshal(res.Results[fmt.Sprintf("s_%d_%d", pipe.EntityTypeID, pipe.CategoryID)], &rows)
		if len(rows) == 0 {
			out.Warnings = append(out.Warnings, "No live stages for "+pipe.Name)
			continue
		}
		stages := make([]Stage, 0, len(rows))
		for _, s := range rows {
			st := Stage{ID: s.StatusID, Name: s.Name, Sort: int(s.Sort), Semantics: "process"}
			if s.Color != "" {
				color := s.Color
				st.Color = &color
			}
			switch s.Semantics {
			case "S":
				st.Semantics = "success"
			case "F":
				st.Semantics = "failure"
			}
			stages = append(stages, st)
		}
		sort.SliceStable(stages, func(a, b int) bool { return stages[a].Sort < stages[b].Sort })
		pipe.Stages = stages
	}
	for _, et := range types {
		key := fmt.Sprintf("f_%d", et)
		var body struct {
			Fields map[string]liveField `json:"fields"`
		}
		_ = json.Unmarshal(res.Results[key], &body)
		if body.Fields == nil {
			w := fmt.Sprintf("No live fields for type %d", et)
			if e := res.Errors[key]; e != "" {
				w += ": " + e
			}
			out.Warnings = append(out.Warnings, w)
			continue
		}
		ets := strconv.Itoa(et)
		if p.Fields == nil {
			p.Fields = map[string]map[string]*FieldDef{}
		}
		if p.Fields[ets] == nil {
			p.Fields[ets] = map[string]*FieldDef{}
		}
		defs := p.Fields[ets]
		for k, d := range body.Fields {
			code := d.UpperName
			if code == "" {
				code = k
			}
			if !strings.HasPrefix(code, "UF_") {
				continue
			}
			prev := defs[code]
			if prev == nil {
				prev = &FieldDef{}
			}
			def := *prev
			def.Label = firstNonEmpty(d.FormLabel, d.ListLabel, ifNot(d.Title, code), prev.Label, code)
			if d.Type == "crm_status" || prev.Type == "" {
				def.Type = d.Type
			}
			def.Multiple, def.Mandatory = d.IsMultiple, d.IsRequired
			ro := d.IsReadOnly
			def.Readonly = &ro
			if len(d.Items) > 0 {
				def.Items = make([]Item, len(d.Items))
				for i, it := range d.Items {
					def.Items[i] = Item{ID: strings.Trim(string(it.ID), `"`), Value: it.Value}
				}
			}
			if d.Settings.IblockID != 0 {
				def.IblockID = int(d.Settings.IblockID)
			}
			defs[code] = &def
		}
	}
	p.plainNames()
	out.Live = true
	return out
}

type liveField struct {
	UpperName  string `json:"upperName"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	FormLabel  string `json:"formLabel"`
	ListLabel  string `json:"listLabel"`
	IsMultiple bool   `json:"isMultiple"`
	IsRequired bool   `json:"isRequired"`
	IsReadOnly bool   `json:"isReadOnly"`
	Items      []struct {
		ID    json.RawMessage `json:"ID"`
		Value string          `json:"VALUE"`
	} `json:"items"`
	Settings struct {
		IblockID flexInt `json:"IBLOCK_ID"`
	} `json:"settings"`
}

// UnmarshalJSON tolerates settings sent as [] (Bitrix24's empty map).
func (f *liveField) UnmarshalJSON(b []byte) error {
	type plain liveField
	var raw struct {
		plain
		Settings json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*f = liveField(raw.plain)
	if len(raw.Settings) > 0 && raw.Settings[0] == '{' {
		_ = json.Unmarshal(raw.Settings, &f.Settings)
	}
	return nil
}

func ifNot(s, not string) string {
	if s == not {
		return ""
	}
	return s
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

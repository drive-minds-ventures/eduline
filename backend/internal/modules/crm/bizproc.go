package crm

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

// The robot engine, part 2: Bitrix24's robots as they are on the portal, run by our app pipeline by pipeline.
//
// docs/bitrix-architecture/tools/robots_from_export.py turns the portal's robot templates (one per stage) into
// data/robots/bizproc/<entity type>-<category>-<name>.json (README.md there says which is which): each stage's tree of steps (conditions, parallel lines, pauses,
// and the actions: set fields, move, e-mail, new item, staff to-do, responsible person). A stage whose robots do
// something the engine doesn't (a Bitrix24 document, a copy of the deal, a webhook…), or whose contract, invoice or
// school items another switch makes, "stays": Bitrix24 keeps running it.
//
// Each pipeline has a switch (app.crm_rule_pipelines, Settings → Automation): off, preview (work out and write down
// what the robots would do, change nothing) or on (do it; Cyberio switches that pipeline's robots off on the portal
// the same day). CRM_RULES is the engine's own switch: empty runs nothing, test only previews, and a pipeline can be
// switched on only with all (otherwise its students would be left with no robots once the portal's are off). A record
// stays with whoever had its pipeline when it entered the stage: switching later neither hands it over nor stops it,
// except that preview never changes anything.
//
// Like a robot, a stage's tree runs once each time a record enters the stage, and what is left of it is dropped when
// the record moves on. Every step reached is written to app.crm_bizproc_steps, an action in the same transaction as
// its change, so a run that stops halfway goes on where it stopped and never does a step twice. A pause waits until
// its time; the run comes back to it on a later sweep.

//go:embed data/robots/bizproc/*.json
var bizprocFiles embed.FS

// bpNode is one step of a robot tree (see robots_from_export.py).
type bpNode struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
	// seq, par, branch: the steps inside. if: its branches.
	Do       []bpNode `json:"do"`
	Branches []bpNode `json:"branches"`
	// branch: groups (any) of conditions (all); nil: the "otherwise" branch.
	When *[][]emailCond `json:"when"`
	// set, create: field → value (text with {=…}, or a formula). create: the new item's type.
	Fields       map[string]any `json:"fields"`
	EntityTypeID int            `json:"entityTypeId"`
	// move: the stage (and, for a move to another pipeline, its category). copy: the copy's stage and category.
	Stage    string `json:"stage"`
	Category int    `json:"category"`
	// copy: the copy's title.
	Name string `json:"name"`
	// read, update: the other items (groups (any) of conditions (all) on their fields), or update's one item.
	Filter [][]emailCond `json:"filter"`
	ItemID string        `json:"itemId"`
	// read: the fields later steps read as {=<this step's id>:FIELD}.
	Read []string `json:"read"`
	// observers: add or remove.
	Action string `json:"action"`
	// email: its key in data/emails/robots.json.
	Key string `json:"key"`
	// wait: a length ("3d") or a time (a formula).
	After string `json:"after"`
	Until string `json:"until"`
	// todo, responsible: who (Bitrix24 user ids or {=Document:ASSIGNED_BY_ID}), what and by when.
	To   any    `json:"to"`
	Text string `json:"text"`
	Due  string `json:"due"`
}

type bpTemplate struct {
	// code: the stage's robots in Go (robots_code.go), instead of a tree.
	code  *codeStage
	ID    int      `json:"id"`
	Stage string   `json:"stage"`
	Tree  []bpNode `json:"tree"`
	Stays []string `json:"stays"`
}

type bpPipeline struct {
	Pipeline     string       `json:"pipeline"`
	EntityTypeID int          `json:"entityTypeId"`
	CategoryID   int          `json:"categoryId"`
	Name         string       `json:"name"`
	Templates    []bpTemplate `json:"templates"`
}

var bizprocPipelines = sync.OnceValue(func() []bpPipeline {
	names, err := bizprocFiles.ReadDir("data/robots/bizproc")
	if err != nil {
		panic(err)
	}
	var out []bpPipeline
	for _, n := range names {
		raw, err := bizprocFiles.ReadFile("data/robots/bizproc/" + n.Name())
		if err != nil {
			panic(err)
		}
		var p bpPipeline
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&p); err != nil {
			panic(fmt.Sprintf("crm: data/robots/bizproc/%s: %v", n.Name(), err))
		}
		out = append(out, p)
	}
	for _, c := range codePipelines {
		p := bpPipeline{Pipeline: fmt.Sprintf("%d-%d", c.EntityTypeID, c.CategoryID), EntityTypeID: c.EntityTypeID,
			CategoryID: c.CategoryID, Name: c.Name}
		for i := range c.Stages {
			p.Templates = append(p.Templates, bpTemplate{ID: c.Stages[i].Template, Stage: c.Stages[i].Stage, code: &c.Stages[i]})
		}
		for _, st := range c.Stays {
			p.Templates = append(p.Templates, bpTemplate{ID: st.Template, Stage: st.Stage, Stays: []string{st.Why}})
		}
		slices.SortFunc(p.Templates, func(a, b bpTemplate) int { return a.ID - b.ID })
		if slices.ContainsFunc(out, func(x bpPipeline) bool { return x.Pipeline == p.Pipeline }) {
			panic("crm: pipeline " + p.Pipeline + " is both code and a converted file")
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b bpPipeline) int { return strings.Compare(a.Pipeline, b.Pipeline) })
	return out
})

// pipelineKey: "<entity type>-<category>", as the files are named (before their name).
func pipelineKey(et int, stage string) string {
	cat := 0
	if et == 2 {
		if c, _, ok := strings.Cut(stage, ":"); ok && strings.HasPrefix(c, "C") {
			cat, _ = strconv.Atoi(c[1:])
		}
	} else if pre, _, ok := strings.Cut(stage, ":"); ok {
		if _, c, ok := strings.Cut(pre, "_"); ok {
			cat, _ = strconv.Atoi(c)
		}
	}
	return fmt.Sprintf("%d-%d", et, cat)
}

// bpTemplateAt: the runnable robot tree of a stage (nil: none, or it stays with Bitrix24).
func bpTemplateAt(et int, stage string) *bpTemplate {
	key := pipelineKey(et, stage)
	for _, p := range bizprocPipelines() {
		if p.Pipeline != key {
			continue
		}
		for i, t := range p.Templates {
			if t.Stage == stage && len(t.Stays) == 0 {
				return &p.Templates[i]
			}
		}
	}
	return nil
}

// pipelineSwitch is one pipeline's switch.
type pipelineSwitch struct {
	Mode  string
	Since time.Time
}

func (m *Module) pipelineSwitches(ctx context.Context) (map[string]pipelineSwitch, error) {
	rows, err := m.d.DB.Query(ctx, `select pipeline, mode, since from app.crm_rule_pipelines`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]pipelineSwitch{}
	for rows.Next() {
		var k string
		var s pipelineSwitch
		if err := rows.Scan(&k, &s.Mode, &s.Since); err != nil {
			return nil, err
		}
		out[k] = s
	}
	return out, rows.Err()
}

// bizprocRuns: our app runs (not only previews) this stage's robots for this record now.
func (m *Module) bizprocRuns(ctx context.Context, et int, _ item, stage string) bool {
	if m.d.Config.CRMRules != "all" || bpTemplateAt(et, stage) == nil {
		return false
	}
	var mode string
	if err := m.d.DB.QueryRow(ctx, `select mode from app.crm_rule_pipelines where pipeline = $1`, pipelineKey(et, stage)).Scan(&mode); err != nil || mode != "on" {
		return false
	}
	return true
}

// runBizproc finds new entries into stages of switched-on pipelines and runs their robot trees.
func (m *Module) runBizproc(ctx context.Context) error {
	switches, err := m.pipelineSwitches(ctx)
	if err != nil {
		return err
	}
	ets := map[int]bool{}
	for _, p := range bizprocPipelines() {
		if s := switches[p.Pipeline]; s.Mode == "preview" || s.Mode == "on" {
			ets[p.EntityTypeID] = true
		}
	}
	var errs []error
	for _, et := range slices.Sorted(mapsKeys(ets)) {
		if !m.copy.Holds(ctx, et) {
			continue // our copy is behind: what's due waits until it has caught up
		}
		err := m.noteEntries(ctx, et, func(e ruleEntered) (bool, bool) {
			s := switches[pipelineKey(et, e.stage)]
			if (s.Mode != "preview" && s.Mode != "on") || !enteredAfter(e.at, s.Since) || bpTemplateAt(et, e.stage) == nil {
				return false, false
			}
			return true, s.Mode == "preview" || m.d.Config.CRMRules != "all"
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		entries, err := m.ruleEntries(ctx, et)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			s := switches[pipelineKey(et, e.Stage)]
			if s.Mode == "off" || s.Mode == "" || !enteredAfter(e.Entered, s.Since) {
				// Switched off since (Bitrix24's robots are back), or entered under an earlier setting: a record
				// stays with whoever had it when it entered its stage.
				continue
			}
			// Preview means preview, also for a record that entered while the pipeline was on.
			e.Preview = e.Preview || s.Mode != "on" || m.d.Config.CRMRules != "all"
			t := bpTemplateAt(et, e.Stage)
			if t == nil {
				continue
			}
			if err := m.runTemplate(ctx, e, t, time.Now()); err != nil {
				slog.WarnContext(ctx, "crm: robot tree not run", "et", e.ET, "id", e.ID, "stage", e.Stage, "err", err)
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func mapsKeys[K comparable, V any](m map[K]V) func(func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// bpStep is a step's row in app.crm_bizproc_steps.
type bpStep struct {
	Status string
	Due    *time.Time
	Note   string
}

// bpRun is one entry's run through its stage's tree.
type bpRun struct {
	m       *Module
	ctx     context.Context
	e       ruleEntry
	t       *bpTemplate
	now     time.Time
	steps   map[string]bpStep
	contact map[string]any
	reads   map[string]map[string]any // read steps' results, by step id
	portal  *Portal
	moved   bool
}

func (m *Module) runTemplate(ctx context.Context, e ruleEntry, t *bpTemplate, now time.Time) error {
	r := &bpRun{m: m, ctx: ctx, e: e, t: t, now: now, steps: map[string]bpStep{}}
	rows, err := m.d.DB.Query(ctx, `select step, status, due_at, note from app.crm_bizproc_steps where entry_id = $1`, e.EntryID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var s bpStep
		if err := rows.Scan(&k, &s.Status, &s.Due, &s.Note); err != nil {
			rows.Close()
			return err
		}
		r.steps[k] = s
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if t.code != nil {
		return m.runCode(r, t.code)
	}
	_, err = r.seq(t.Tree)
	return err
}

func (r *bpRun) key(n bpNode) string { return fmt.Sprintf("%d:%s", r.t.ID, n.ID) }

// mark writes a step's row; errRuleRan when another run wrote it first.
func (r *bpRun) mark(q ruleExec, n bpNode, status string, due *time.Time, note string) error {
	tag, err := q.Exec(r.ctx, `insert into app.crm_bizproc_steps (entry_id, step, entity_type_id, item_id, template_id, status, due_at, note)
		values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict do nothing`, r.e.EntryID, r.key(n), r.e.ET, r.e.ID, r.t.ID, status, due, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		// Another run got there first: go on the way it did (the branch it took, the pause it set).
		var s bpStep
		if err := r.m.d.DB.QueryRow(r.ctx, `select status, due_at, note from app.crm_bizproc_steps where entry_id = $1 and step = $2`,
			r.e.EntryID, r.key(n)).Scan(&s.Status, &s.Due, &s.Note); err == nil {
			r.steps[r.key(n)] = s
		}
		return errRuleRan
	}
	r.steps[r.key(n)] = bpStep{Status: status, Due: due, Note: note}
	return nil
}

// seq runs steps in order; false when one waits.
func (r *bpRun) seq(nodes []bpNode) (bool, error) {
	for _, n := range nodes {
		ok, err := r.node(n)
		if err != nil || !ok || r.moved {
			return ok, err
		}
	}
	return true, nil
}

func (r *bpRun) node(n bpNode) (bool, error) {
	switch n.Type {
	case "seq", "branch":
		return r.seq(n.Do)
	case "par":
		all := true
		for _, line := range n.Do {
			ok, err := r.node(line)
			if err != nil {
				return false, err
			}
			if r.moved {
				return true, nil
			}
			all = all && ok
		}
		return all, nil
	case "if":
		return r.cond(n)
	case "wait":
		return r.wait(n)
	}
	if _, ok := r.steps[r.key(n)]; ok {
		return true, nil
	}
	err := r.act(n)
	if errors.Is(err, errRuleRan) {
		return true, nil
	}
	return err == nil, err
}

// cond takes the first branch whose conditions hold, once: the branch taken is kept, so the run goes on the same way
// after a pause.
func (r *bpRun) cond(n bpNode) (bool, error) {
	s, seen := r.steps[r.key(n)]
	if !seen {
		s.Note = "-"
		for _, b := range n.Branches {
			if b.When == nil || r.holds(*b.When) {
				s.Note = b.ID
				break
			}
		}
		if err := r.mark(r.m.d.DB, n, "done", nil, s.Note); err != nil && !errors.Is(err, errRuleRan) {
			return false, err
		}
		s = r.steps[r.key(n)]
	}
	for _, b := range n.Branches {
		if b.ID == s.Note {
			return r.seq(b.Do)
		}
	}
	return true, nil
}

// holds: one group's conditions all hold (the record as our copy has it now).
func (r *bpRun) holds(groups [][]emailCond) bool {
	for _, g := range groups {
		all := true
		for _, c := range g {
			v := docField(r.e.Item, c.Field)
			if strings.Contains(c.Value, "{=") {
				if got, err := bpValue(c.Value, r.ref); err == nil {
					c.Value = bpText(got)
				}
			}
			all = all && emailCond{Field: "v", Op: c.Op, Value: c.Value}.holds(item{"v": v})
		}
		if all {
			return true
		}
	}
	return len(groups) == 0
}

// wait is a pause: its time is worked out when the run reaches it, and the run goes on once it has come.
func (r *bpRun) wait(n bpNode) (bool, error) {
	s, seen := r.steps[r.key(n)]
	if !seen {
		due, note := r.waitUntil(n)
		status := "waiting"
		if !due.After(r.now) {
			status = "done"
		}
		if err := r.mark(r.m.d.DB, n, status, &due, note); err != nil && !errors.Is(err, errRuleRan) {
			return false, err
		}
		s = r.steps[r.key(n)]
	}
	if s.Status == "done" {
		return true, nil
	}
	if s.Due != nil && !s.Due.After(r.now) {
		if _, err := r.m.d.DB.Exec(r.ctx, `update app.crm_bizproc_steps set status = 'done', at = now()
			where entry_id = $1 and step = $2`, r.e.EntryID, r.key(n)); err != nil {
			return false, err
		}
		r.steps[r.key(n)] = bpStep{Status: "done", Due: s.Due}
		return true, nil
	}
	return false, nil
}

// waitUntil: when a pause ends. A time that can't be worked out (an empty date field) doesn't wait, as in Bitrix24.
func (r *bpRun) waitUntil(n bpNode) (time.Time, string) {
	if n.Until != "" {
		v, err := bpValue(n.Until, r.ref)
		if err != nil {
			return r.now, "no time (" + err.Error() + "): went on"
		}
		if t, ok := bpTime(v); ok {
			return t, ""
		}
		return r.now, "no time: went on"
	}
	days, d, err := bpInterval(n.After)
	if err != nil {
		return r.now, err.Error() + ": went on"
	}
	return r.now.AddDate(0, 0, days).Add(d), ""
}

// act does one action (or, in preview, writes down what it would do).
func (r *bpRun) act(n bpNode) error {
	switch n.Type {
	case "read":
		return r.read(n)
	case "update":
		return r.update(n)
	}
	change, note, err := r.plan(n)
	if err != nil {
		return r.mark(r.m.d.DB, n, "failed", nil, err.Error())
	}
	if r.e.Preview {
		if n.Type == "move" {
			r.moved = true
		}
		return r.mark(r.m.d.DB, n, "would", nil, note)
	}
	switch n.Type {
	case "email":
		return pgx.BeginFunc(r.ctx, r.m.d.DB, func(tx pgx.Tx) error {
			if err := r.mark(tx, n, "done", nil, note); err != nil {
				return err
			}
			return jobs.EnqueueTx(r.ctx, tx, KindCRMEmail, emailJob{MoveID: r.e.EntryID, Key: n.Key, ET: r.e.ET, DealID: r.e.ID})
		})
	case "todo":
		users, text, due := change[".users"].([]int64), str(change[".text"]), change[".due"]
		return pgx.BeginFunc(r.ctx, r.m.d.DB, func(tx pgx.Tx) error {
			if err := r.mark(tx, n, "done", nil, note); err != nil {
				return err
			}
			for _, u := range users {
				if _, err := tx.Exec(r.ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, due_at, source)
					values ($1, $2, $3, $4, $5, $6, $7)`, u, r.e.ET, r.e.ID, str(r.e.Item["title"]), text, due, "robot:"+r.key(n)); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if len(change) == 0 {
		return r.mark(r.m.d.DB, n, "skipped", nil, note)
	}
	return r.save(n, change, note)
}

// plan works out an action: the record's changed fields (or, for a to-do, who and what), and a line saying what it
// does.
func (r *bpRun) plan(n bpNode) (map[string]any, string, error) {
	switch n.Type {
	case "set":
		out := map[string]any{}
		for _, code := range sortedKeys(n.Fields) {
			v, err := bpValue(n.Fields[code], r.ref)
			if err != nil {
				return nil, "", fmt.Errorf("%s: %w", code, err)
			}
			out[writeCode(code)] = bpFieldFor(code, v)
		}
		return out, "set " + describe(out), nil
	case "move":
		if n.Category != 0 {
			return map[string]any{"stageId": n.Stage, "categoryId": n.Category}, fmt.Sprintf("move → pipeline %d, %s", n.Category, n.Stage), nil
		}
		return map[string]any{"stageId": n.Stage}, "move → " + n.Stage, nil
	case "copy":
		fields := r.copyFields()
		title, err := bpValue(n.Name, r.ref)
		if err != nil {
			return nil, "", fmt.Errorf("title: %w", err)
		}
		fields["title"], fields["categoryId"], fields["stageId"] = bpText(title), n.Category, n.Stage
		if n.To != nil {
			users, err := r.users(n.To)
			if err != nil {
				return nil, "", fmt.Errorf("responsible: %w", err)
			}
			if len(users) > 0 {
				fields["assignedById"] = users[0]
			}
		}
		spec := map[string]any{"entityTypeId": r.e.ET, "fields": fields}
		return map[string]any{FieldNewItem: spec}, fmt.Sprintf("copy %q → pipeline %d, %s", fields["title"], n.Category, n.Stage), nil
	case "observers":
		users, err := r.users(n.To)
		if err != nil {
			return nil, "", err
		}
		var now []int64
		if l, ok := r.e.Item["observers"].([]any); ok {
			for _, x := range l {
				if id := num(x); id > 0 {
					now = append(now, id)
				}
			}
		}
		out := []any{}
		for _, id := range now {
			if n.Action != "remove" || !slices.Contains(users, id) {
				out = append(out, id)
			}
		}
		if n.Action != "remove" {
			for _, id := range users {
				if !slices.Contains(now, id) {
					out = append(out, id)
				}
			}
		}
		if len(out) == len(now) {
			return nil, "observers: nothing to change", nil
		}
		return map[string]any{"observers": out}, fmt.Sprintf("observers %s %v", n.Action, users), nil
	case "responsible":
		users, err := r.users(n.To)
		if err != nil {
			return nil, "", fmt.Errorf("no responsible person: %w", err)
		}
		if len(users) == 0 {
			return nil, "", errors.New("no responsible person")
		}
		return map[string]any{"assignedById": users[0]}, fmt.Sprintf("responsible → %d", users[0]), nil
	case "email":
		if robotEmailByKey(n.Key) == nil {
			return nil, "", fmt.Errorf("e-mail %s isn't in data/emails/robots.json", n.Key)
		}
		return nil, "e-mail " + n.Key, nil
	case "create":
		fields := map[string]any{}
		for _, code := range sortedKeys(n.Fields) {
			v, err := bpValue(n.Fields[code], r.ref)
			if err != nil {
				return nil, "", fmt.Errorf("%s: %w", code, err)
			}
			if v = bpFieldFor(code, v); !bxEmpty(v) {
				fields[writeCode(code)] = v
			}
		}
		spec := map[string]any{"entityTypeId": n.EntityTypeID, "fields": fields}
		return map[string]any{FieldNewItem: spec}, fmt.Sprintf("new %d item %q", n.EntityTypeID, str(fields["title"])), nil
	case "todo":
		users, err := r.users(n.To)
		if err != nil {
			return nil, "", fmt.Errorf("nobody to ask: %w", err)
		}
		if len(users) == 0 {
			return nil, "", errors.New("nobody to ask")
		}
		text, err := bpValue(n.Text, r.ref)
		if err != nil {
			return nil, "", err
		}
		var due *time.Time
		if n.Due != "" {
			if v, err := bpValue(n.Due, r.ref); err == nil {
				if t, ok := bpTime(v); ok {
					due = &t
				}
			}
		}
		clean := strings.TrimSpace(bbCode.ReplaceAllString(bpText(text), ""))
		return map[string]any{".users": users, ".text": clean, ".due": due}, fmt.Sprintf("to-do for %v: %s", users, clip(clean, 120)), nil
	}
	return nil, "", fmt.Errorf("the engine doesn't do %q steps", n.Type)
}

// save makes the record's change: in our copy first, then Bitrix24 through app.crm_unsent, with the step's row in the
// same transaction.
func (r *bpRun) save(n bpNode, fields map[string]any, note string) error {
	changes := []Change{}
	for _, k := range sortedKeys(fields) {
		changes = append(changes, Change{Code: k, Label: k, Before: r.e.Item[k], After: fields[k]})
	}
	d := LogData{Title: str(r.e.Item["title"]), Changes: changes, Via: "webhook"}
	action := "robot:" + r.key(n)
	saved, err := r.m.copy.Save(r.ctx, []Unsent{{EntityTypeID: r.e.ET, ItemID: r.e.ID, ContactID: num(r.e.Item["contactId"]), Fields: fields,
		Via: "webhook", Action: action, Log: d, IfStage: r.e.Stage}}, func(tx pgx.Tx) error {
		if err := r.mark(tx, n, "done", nil, note); err != nil {
			return err
		}
		return r.m.logTx(r.ctx, tx, action, r.e.ET, r.e.ID, d)
	})
	if errors.Is(err, ErrLeftStage) {
		// Moved by someone else since this sweep read it: like Bitrix24, the stage's robots stop here.
		r.moved = true
		return r.mark(r.m.d.DB, n, "skipped", nil, "left the stage")
	}
	if err != nil {
		return err
	}
	if !saved {
		return r.mark(r.m.d.DB, n, "failed", nil, "not in our copy")
	}
	r.m.Bump(r.e.ET)
	for k, v := range fields {
		if k != FieldNewItem {
			r.e.Item[k] = v
		}
	}
	if _, ok := fields["stageId"]; ok {
		r.moved = true
	}
	return nil
}

// ref reads {=Document:…} and {=System:…} for the record being run.
func (r *bpRun) ref(object, path string, printable bool) (any, error) {
	switch object {
	case "System":
		switch path {
		case "Now", "NowLocal":
			return r.now, nil
		case "Date":
			t := r.now.In(ruleZone)
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, ruleZone), nil
		}
	case "Document":
		if c, ok := strings.CutPrefix(path, "CONTACT."); ok {
			contact, err := r.loadContact()
			if err != nil {
				return nil, err
			}
			if p, ok := strings.CutSuffix(c, "_PRINTABLE"); ok {
				c = p
			}
			if c == "PHONE_WORK" || c == "PHONE" {
				return firstPhone(contact), nil
			}
			return contact[c], nil
		}
		if c, ok := strings.CutSuffix(path, "_PRINTABLE"); ok {
			path, printable = c, true
		}
		switch path {
		case "URL":
			return fmt.Sprintf("%s/admin/r/%d/%d", strings.TrimRight(r.m.d.Config.PublicURL, "/"), r.e.ET, r.e.ID), nil
		case "ASSIGNED_BY":
			path = "ASSIGNED_BY_ID"
		}
		v := docField(r.e.Item, path)
		if !printable {
			return v, nil
		}
		if path == "ASSIGNED_BY_ID" {
			return r.m.staffUser(r.ctx, num(first(v))).Name, nil
		}
		if path == "CONTACT_ID" {
			// Bitrix24 prints the contact's name.
			contact, err := r.loadContact()
			if err != nil {
				return nil, err
			}
			return strings.TrimSpace(bpText(contact["NAME"]) + " " + bpText(contact["LAST_NAME"])), nil
		}
		if r.portal == nil {
			r.portal = r.m.portalNow(r.ctx, false).Portal
		}
		return r.m.printableIn(r.ctx, r.portal, r.e.ET, path, v), nil
	}
	if got, ok := r.readResult(object); ok {
		// A read step's result ({=<its id>:FIELD}).
		return got[path], nil
	}
	return nil, fmt.Errorf("the engine doesn't read {=%s:%s}", object, path)
}

func (r *bpRun) loadContact() (map[string]any, error) {
	if r.contact != nil {
		return r.contact, nil
	}
	r.contact = map[string]any{}
	if id := num(r.e.Item["contactId"]); id > 0 {
		if err := r.m.copy.Call(r.ctx, "crm.contact.get", map[string]any{"id": id}, &r.contact); err != nil {
			return nil, err
		}
	}
	return r.contact, nil
}

// users: Bitrix24 user ids from a robot's "who" ("user_11", {=Document:ASSIGNED_BY_ID}, a list of them).
func (r *bpRun) users(v any) ([]int64, error) {
	if v == "head" {
		return r.head(), nil
	}
	got, err := bpValue(v, r.ref)
	if err != nil {
		return nil, err
	}
	var out []int64
	var walk func(any)
	walk = func(x any) {
		if l, ok := x.([]any); ok {
			for _, e := range l {
				walk(e)
			}
			return
		}
		s := strings.TrimPrefix(strings.TrimSpace(bpText(x)), "user_")
		if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	walk(got)
	return out, nil
}

// docField: a record's field by the code robots use (UF_… as it is, ASSIGNED_BY_ID as assignedById).
func docField(it item, code string) any {
	if strings.HasPrefix(code, "UF_") {
		return it[code]
	}
	switch code {
	case "ID":
		return it["id"]
	case "OPPORTUNITY_ACCOUNT":
		return it["opportunity"]
	}
	return it[camelCode(code)]
}

// writeCode: the name our copy and crm.item.update use for a field robots name (UF_… as it is, TITLE as title).
func writeCode(code string) string {
	if strings.HasPrefix(code, "UF_") {
		return code
	}
	switch code {
	case "CREATED_BY_ID":
		return "createdBy"
	case "MODIFY_BY_ID":
		return "updatedBy"
	}
	return camelCode(code)
}

// bpFieldFor: a worked-out value as the field takes it: people as numbers ("user_47" → 47), lists flat
// ({=Document:CONTACT_IDS} inside a list is a list itself).
func bpFieldFor(code string, v any) any {
	if strings.HasSuffix(code, "_BY_ID") || strings.HasSuffix(code, "_BY") {
		if s, ok := v.(string); ok {
			if id, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "user_"), 10, 64); err == nil {
				return id
			}
		}
	}
	if l, ok := v.([]any); ok {
		var flat []any
		var walk func(any)
		walk = func(x any) {
			if l, ok := x.([]any); ok {
				for _, e := range l {
					walk(e)
				}
				return
			}
			if !bxEmpty(x) {
				flat = append(flat, bpFieldValue(x))
			}
		}
		walk(l)
		return flat
	}
	return bpFieldValue(v)
}

// camelCode: ASSIGNED_BY_ID → assignedById.
func camelCode(code string) string {
	parts := strings.Split(strings.ToLower(code), "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			rs := []rune(parts[i])
			rs[0] = unicode.ToUpper(rs[0])
			parts[i] = string(rs)
		}
	}
	return strings.Join(parts, "")
}

// bpFieldValue: a worked-out value as a field takes it (a time as ISO, in Ulaanbaatar time).
func bpFieldValue(v any) any {
	switch x := v.(type) {
	case time.Time:
		return x.In(ruleZone).Format(time.RFC3339)
	case float64:
		return bpText(x)
	}
	return v
}

func describe(fields map[string]any) string {
	parts := make([]string, 0, len(fields))
	for _, k := range sortedKeys(fields) {
		parts = append(parts, fmt.Sprintf("%s = %s", k, clip(bpText(fields[k]), 60)))
	}
	return strings.Join(parts, ", ")
}

// bbCode: Bitrix24's message markup ([b], [url=…], [/url]); our to-dos are plain text.
var bbCode = regexp.MustCompile(`\[/?(?:b|i|u|s|url|user|color|size|quote|code)(?:=[^\]]*)?\]`)

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

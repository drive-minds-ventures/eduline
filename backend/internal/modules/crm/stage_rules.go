package crm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

// The robot engine: Bitrix24 automation that our app runs itself (CRM_RULES), so the portal's robots can go one
// stage at a time. A rule belongs to a stage, as a robot does: it runs once each time a record enters that stage,
// on entry or at a time worked out from a date field (Bitrix24's settime(dateadd(…))), if its conditions hold then.
// It changes fields, moves the record (saved in our copy first, then sent to Bitrix24 through app.crm_unsent) or
// sends an e-mail. A rule still waiting is dropped when the record moves on, as a paused robot is.
//
// data/robots holds the rules: course.json is the Сургалт (SPA 1038) course, levels 1–6 (wait for the start date,
// the monthly invoice e-mail, unpaid → the next half's inactive stage, paid → the next half or the exam).
//
// Entries are found by comparing each record's stage in our copy with the one in app.crm_rule_entries, every few
// minutes (Bitrix24's own pauses run 10–20 minutes late). A record that was already at its stage when the rules were
// switched on is left to Bitrix24's robots, which are already running for it. For a record we run, the stage is
// written to the record's "…RULES_BY_APP" field at once, and Bitrix24's robots on that stage skip it on the
// condition "RULES_BY_APP is not this stage" (Cyberio adds it: /mnt/project-files/bitrix-sync/).

//go:embed data/robots/*.json data/robots/*.html
var robotFiles embed.FS

// KindStageRules runs the rules that are due. It queues the next run itself.
const KindStageRules = "crm.rules"

const ruleSweepEvery = 5 * time.Minute

// rulesByApp: per entity type, the field that holds the stage where our app runs the robots' rules.
var rulesByApp = map[int]string{spSurgalt: "UF_CRM_7_RULES_BY_APP"}

// ruleZone: the rules' times are Ulaanbaatar time (the robots' settime(…, 18000): the portal's UTC+3 plus 5 hours).
var ruleZone = time.FixedZone("ULAT", 8*3600)

// stageRule is one robot step (data/robots/*.json).
type stageRule struct {
	Key          string `json:"key"`
	EntityTypeID int    `json:"entityTypeId"`
	Stage        string `json:"stage"`
	// When: as robotEmail.When.
	When [][][]emailCond `json:"when,omitempty"`
	// At: when it runs; none = as the record enters the stage.
	At *ruleAt `json:"at,omitempty"`
	// Set: fields to set (list fields by option id). AddDays: date fields moved forward by so many days.
	Set     map[string]any `json:"set,omitempty"`
	AddDays map[string]int `json:"addDays,omitempty"`
	// Move: the stage to move the record to, after Set.
	Move  string     `json:"move,omitempty"`
	Email *ruleEmail `json:"email,omitempty"`
}

// ruleAt: the date in Field, plus Days, at Hour:Minute Ulaanbaatar time.
type ruleAt struct {
	Field  string `json:"field"`
	Days   int    `json:"days"`
	Hour   int    `json:"hour"`
	Minute int    `json:"minute,omitempty"`
}

// ruleEmail: data/robots/<Template>.html, with the course's class lines and payment code.
type ruleEmail struct {
	Template string `json:"template"`
	Subject  string `json:"subject"`
	Current  string `json:"current"` // the class the student is in
	Next     string `json:"next"`    // the class the payment is for; empty: decided after the exam
	Code     string `json:"code"`    // the payment reference's class code
}

var stageRules = sync.OnceValue(func() []stageRule {
	names, err := robotFiles.ReadDir("data/robots")
	if err != nil {
		panic(err)
	}
	var all []stageRule
	for _, n := range names {
		if !strings.HasSuffix(n.Name(), ".json") {
			continue
		}
		raw, err := robotFiles.ReadFile("data/robots/" + n.Name())
		if err != nil {
			panic(err)
		}
		var f struct {
			Rules []stageRule `json:"rules"`
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&f); err != nil {
			panic(fmt.Sprintf("crm: data/robots/%s: %v", n.Name(), err))
		}
		all = append(all, f.Rules...)
	}
	return all
})

// rulesAt: the rules of one stage.
func rulesAt(et int, stage string) []stageRule {
	var out []stageRule
	for _, r := range stageRules() {
		if r.EntityTypeID == et && r.Stage == stage {
			out = append(out, r)
		}
	}
	return out
}

// ruleStages: the stages with rules, per entity type.
func ruleStages() map[int][]string {
	out := map[int][]string{}
	for _, r := range stageRules() {
		if !slices.Contains(out[r.EntityTypeID], r.Stage) {
			out[r.EntityTypeID] = append(out[r.EntityTypeID], r.Stage)
		}
	}
	return out
}

// whenHolds: every block holds; a block holds when one of its groups does, a group when all its conditions do.
func whenHolds(when [][][]emailCond, it item) bool {
	for _, block := range when {
		ok := len(block) == 0
		for _, group := range block {
			all := true
			for _, c := range group {
				all = all && c.holds(it)
			}
			ok = ok || all
		}
		if !ok {
			return false
		}
	}
	return true
}

// dateOf: the calendar date a date field holds ("2026-12-01" or "2026-12-01T00:00:00+03:00"), as staff typed it.
func dateOf(v any) (time.Time, bool) {
	s := listString(v)
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	return t, err == nil
}

// due: when the rule runs for a record that entered its stage at entered. ok is false while its date field is empty:
// it waits until someone fills it in.
func (r stageRule) due(entered time.Time, it item) (at time.Time, ok bool) {
	if r.At == nil {
		return entered, true
	}
	d, ok := dateOf(it[r.At.Field])
	if !ok {
		return time.Time{}, false
	}
	return time.Date(d.Year(), d.Month(), d.Day()+r.At.Days, r.At.Hour, r.At.Minute, 0, 0, ruleZone), true
}

// ruleEntry: a record's current entry into a stage with rules, which our app runs.
type ruleEntry struct {
	ET      int
	ID      int64
	Stage   string
	EntryID string
	Entered time.Time
	Item    item
	Ran     []string
	// Preview: work out what the robots would do, change nothing (bizproc.go).
	Preview bool
	// Passed: the record entered this stage and left it between two sweeps. Its robots run once, as Bitrix24 runs them
	// on entry, but its pauses and moves are dropped: the record is elsewhere now.
	Passed bool
	// Anywhere: not a stage's robots but a workflow on the record's change (robots_on_change.go): its changes are
	// saved at whatever stage the record is.
	Anywhere bool
}

// startRules queues the first run when CRM_RULES is on.
func (m *Module) startRules(q *jobs.Queue) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m.queueRules(ctx, q, time.Now())
}

// queueRules queues the next run of the rules unless one is waiting (a run in progress has attempts > 0).
func (m *Module) queueRules(ctx context.Context, q *jobs.Queue, at time.Time) {
	if m.d.Config.CRMRules == "" {
		return
	}
	var waiting bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.jobs where kind = $1 and done_at is null and failed_at is null and attempts = 0)`,
		KindStageRules).Scan(&waiting); err != nil || waiting {
		return
	}
	if err := q.EnqueueAt(ctx, KindStageRules, struct{}{}, at); err != nil {
		slog.WarnContext(ctx, "crm: rules not queued", "err", err)
	}
}

// lockSweep takes the rules' session lock on its own connection; false when another sweep holds it.
func (m *Module) lockSweep(ctx context.Context) (func(), bool) {
	conn, err := m.d.DB.Acquire(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crm: rules: no connection", "err", err)
		return nil, false
	}
	var got bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock(hashtext('crm-rules'))`).Scan(&got); err != nil || !got {
		conn.Release()
		return nil, false
	}
	return func() {
		bg := context.WithoutCancel(ctx)
		if _, err := conn.Exec(bg, `select pg_advisory_unlock(hashtext('crm-rules'))`); err != nil {
			_ = conn.Conn().Close(bg) // a connection that may still hold the lock isn't given back
		}
		conn.Release()
	}, true
}

// runRules finds new entries and runs the rules that are due. A rule that fails for now (Bitrix24 or the mail
// provider can't be reached) is tried again on the next run; the others go on.
func (m *Module) runRules(ctx context.Context) error {
	mode := m.d.Config.CRMRules
	if mode == "" {
		return nil
	}
	since, err := m.rulesSince(ctx, mode)
	if err != nil {
		return err
	}
	var errs []error
	for et := range ruleStages() {
		if !m.copy.Holds(ctx, et) {
			// Our copy is behind: what's due waits until it has caught up.
			continue
		}
		if err := m.noteEntries(ctx, et, m.courseEntry(ctx, et, since, mode), nil); err != nil {
			errs = append(errs, err)
			continue
		}
		entries, err := m.ruleEntries(ctx, et)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, e := range entries {
			if err := m.runEntry(ctx, e, time.Now()); err != nil {
				slog.WarnContext(ctx, "crm: rule not run", "et", e.ET, "id", e.ID, "stage", e.Stage, "err", err)
				errs = append(errs, err)
			}
		}
	}
	if err := m.runBizproc(ctx); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		slog.WarnContext(ctx, "crm: rules: some not run, trying again next time", "count", len(errs))
	}
	return nil
}

// rulesSince: since when the rules have run in this mode. Switching CRM_RULES on, or from test to all, starts anew:
// records already at their stage then are left to Bitrix24's robots.
func (m *Module) rulesSince(ctx context.Context, mode string) (time.Time, error) {
	var since time.Time
	err := m.d.DB.QueryRow(ctx, `insert into app.crm_rule_state (mode) values ($1)
		on conflict (id) do update set mode = excluded.mode, since = now() where app.crm_rule_state.mode <> excluded.mode
		returning since`, mode).Scan(&since)
	if db.IsNoRows(err) {
		err = m.d.DB.QueryRow(ctx, `select since from app.crm_rule_state`).Scan(&since)
	}
	return since, err
}

// ruleEntered: a record that has just entered a stage.
type ruleEntered struct {
	id    int64
	stage string
	entry string
	at    time.Time
}

// noteEntries gives every record that entered a stage since the last sweep a new entry. It goes through the
// records' stage moves (noteMoves); a record with none (it hasn't moved since they are kept) is compared with the
// stage last seen. decide says whether our app runs an entry, and whether only as a preview; passed (nil: none) runs
// the robots of a stage a record entered and left between two sweeps.
func (m *Module) noteEntries(ctx context.Context, et int, decide func(ruleEntered) (ours, preview bool), passed func(ruleEntry) error) error {
	moveErr := m.noteMoves(ctx, et, decide, passed)
	rows, err := m.d.DB.Query(ctx, `insert into app.crm_rule_entries (entity_type_id, item_id, stage_id, entry_id, entered_at)
		select r.entity_type_id, r.id, r.fields->>'stageId', gen_random_uuid(),
			case when r.fields->>'movedTime' ~ '^\d{4}-\d{2}-\d{2}T' then (r.fields->>'movedTime')::timestamptz else r.updated_at end
		from app.crm_records r where r.entity_type_id = $1 and r.deleted_at is null and r.fields->>'stageId' <> ''
			and not exists (select 1 from app.crm_stage_moves m where m.entity_type_id = r.entity_type_id and m.item_id = r.id)
		on conflict (entity_type_id, item_id) do update set stage_id = excluded.stage_id, entry_id = excluded.entry_id,
			entered_at = excluded.entered_at, ours = false, preview = false
		where app.crm_rule_entries.stage_id <> excluded.stage_id
		returning item_id, stage_id, entry_id::text, entered_at`, et)
	if err != nil {
		return err
	}
	var news []ruleEntered
	for rows.Next() {
		var e ruleEntered
		if err := rows.Scan(&e.id, &e.stage, &e.entry, &e.at); err != nil {
			rows.Close()
			return err
		}
		news = append(news, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, e := range news {
		if err := m.claimEntry(ctx, et, e, decide); err != nil {
			return err
		}
	}
	return moveErr
}

// claimEntry marks an entry ours (and maybe a preview) when decide says so.
func (m *Module) claimEntry(ctx context.Context, et int, e ruleEntered, decide func(ruleEntered) (ours, preview bool)) error {
	ours, preview := decide(e)
	if !ours {
		return nil
	}
	_, err := m.d.DB.Exec(ctx, `update app.crm_rule_entries set ours = true, preview = $4
		where entity_type_id = $1 and item_id = $2 and entry_id = $3`, et, e.id, e.entry, preview)
	return err
}

// passedFor: how long after it a stage a record passed through still gets its robots. Bitrix24 runs them on entry;
// moves older than this were held up (our copy behind, the engine off) and are only noted.
const passedFor = 24 * time.Hour

// moveEntryID: the entry made from a stage move. The same move always makes the same entry, so a sweep that stopped
// halfway and runs again finds the steps it did and does none twice.
func moveEntryID(moveID int64) string {
	h := sha256.Sum256(fmt.Appendf(nil, "crm-stage-move-%d", moveID))
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

type stageMove struct {
	id    int64
	item  int64
	stage string
	at    time.Time
}

// noteMoves goes through the stage moves (app.crm_stage_moves) not noted yet, record by record and in order. The
// stage a record is at now becomes its entry; each stage it entered and left meanwhile runs through passed, as
// Bitrix24 ran that stage's robots when the record came in. A record whose passed stage fails (a lookup our copy
// can't answer yet) keeps its moves for the next sweep, logged; the others go on. Moves older than 30 days that are
// noted are deleted, except each record's last (a new move is compared with it).
func (m *Module) noteMoves(ctx context.Context, et int, decide func(ruleEntered) (ours, preview bool), passed func(ruleEntry) error) error {
	rows, err := m.d.DB.Query(ctx, `select m.id, m.item_id, m.stage_id, m.at, coalesce(e.stage_id, '')
		from app.crm_stage_moves m
		left join app.crm_rule_entries e on e.entity_type_id = m.entity_type_id and e.item_id = m.item_id
		where m.entity_type_id = $1 and m.id > coalesce(e.move_id, 0)
		order by m.item_id, m.id`, et)
	if err != nil {
		return err
	}
	byItem := map[int64][]stageMove{}
	was := map[int64]string{}
	var items []int64
	for rows.Next() {
		var mv stageMove
		var seen string
		if err := rows.Scan(&mv.id, &mv.item, &mv.stage, &mv.at, &seen); err != nil {
			rows.Close()
			return err
		}
		if _, ok := byItem[mv.item]; !ok {
			items = append(items, mv.item)
			was[mv.item] = seen
		}
		byItem[mv.item] = append(byItem[mv.item], mv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range items {
		if err := m.noteItemMoves(ctx, et, id, was[id], byItem[id], decide, passed); err != nil {
			// Only this record waits: its moves stay for the next sweep, the others' entries run now.
			slog.WarnContext(ctx, "crm: stage moves not noted, trying again next sweep", "et", et, "id", id, "err", err)
		}
	}
	_, err = m.d.DB.Exec(ctx, `delete from app.crm_stage_moves m using app.crm_rule_entries e
		where m.entity_type_id = $1 and e.entity_type_id = m.entity_type_id and e.item_id = m.item_id and m.id <= e.move_id
			and m.at < now() - interval '30 days'
			and exists (select 1 from app.crm_stage_moves n where n.entity_type_id = m.entity_type_id and n.item_id = m.item_id and n.id > m.id)`, et)
	return err
}

func (m *Module) noteItemMoves(ctx context.Context, et int, id int64, was string, moves []stageMove, decide func(ruleEntered) (ours, preview bool), passed func(ruleEntry) error) error {
	// The stages entered, in order: a move to the stage the record was already at (written twice) is none.
	var entered []stageMove
	for _, mv := range moves {
		if mv.stage != was {
			entered = append(entered, mv)
			was = mv.stage
		}
	}
	last := moves[len(moves)-1].id
	if len(entered) == 0 {
		_, err := m.d.DB.Exec(ctx, `update app.crm_rule_entries set move_id = $3 where entity_type_id = $1 and item_id = $2`, et, id, last)
		return err
	}
	var it item
	for _, mv := range entered[:len(entered)-1] {
		e := ruleEntered{id: id, stage: mv.stage, entry: moveEntryID(mv.id), at: mv.at}
		ours, preview := decide(e)
		if !ours || passed == nil || time.Since(mv.at) > passedFor {
			continue
		}
		if it == nil {
			var raw []byte
			err := m.d.DB.QueryRow(ctx, `select fields from app.crm_records where entity_type_id = $1 and id = $2 and deleted_at is null`, et, id).Scan(&raw)
			if db.IsNoRows(err) {
				break // deleted since: no robots, the moves are only noted
			}
			if err != nil {
				return err
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&it); err != nil {
				return err
			}
		}
		// The record as it is now: Bitrix24 read it as it entered, which we no longer have.
		if err := passed(ruleEntry{ET: et, ID: id, Stage: mv.stage, EntryID: e.entry, Entered: mv.at, Item: it, Preview: preview, Passed: true}); err != nil {
			return fmt.Errorf("passed stage %s: %w", mv.stage, err)
		}
	}
	now := entered[len(entered)-1]
	e := ruleEntered{id: id, stage: now.stage, entry: moveEntryID(now.id), at: now.at}
	if _, err := m.d.DB.Exec(ctx, `insert into app.crm_rule_entries (entity_type_id, item_id, stage_id, entry_id, entered_at, move_id)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (entity_type_id, item_id) do update set stage_id = excluded.stage_id, entry_id = excluded.entry_id,
			entered_at = excluded.entered_at, move_id = excluded.move_id, ours = false, preview = false`,
		et, id, now.stage, e.entry, now.at, last); err != nil {
		return err
	}
	return m.claimEntry(ctx, et, e, decide)
}

// courseEntry: the course rules (CRM_RULES) run an entry after the switch-on into a stage with rules (in test mode, a
// test student's).
func (m *Module) courseEntry(ctx context.Context, et int, since time.Time, mode string) func(ruleEntered) (bool, bool) {
	return func(e ruleEntered) (bool, bool) {
		if !enteredAfter(e.at, since) || len(rulesAt(et, e.stage)) == 0 {
			return false, false
		}
		if mode == "test" {
			it, _, err := m.pageItem(ctx, et, e.id)
			if err != nil || !m.isTestStudent(ctx, it) {
				return false, false
			}
		}
		return true, false
	}
}

// ruleEntries: the entries our app runs whose record is still at that stage, with the record and the rules run.
func (m *Module) ruleEntries(ctx context.Context, et int) ([]ruleEntry, error) {
	rows, err := m.d.DB.Query(ctx, `select e.item_id, e.stage_id, e.entry_id::text, e.entered_at, e.preview, r.fields,
			coalesce((select array_agg(x.rule_key) from app.crm_rule_runs x where x.entry_id = e.entry_id), '{}')
		from app.crm_rule_entries e
		join app.crm_records r on r.entity_type_id = e.entity_type_id and r.id = e.item_id and r.deleted_at is null
		where e.entity_type_id = $1 and e.ours and r.fields->>'stageId' = e.stage_id
		order by e.item_id`, et)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ruleEntry
	for rows.Next() {
		e := ruleEntry{ET: et}
		var raw []byte
		if err := rows.Scan(&e.ID, &e.Stage, &e.EntryID, &e.Entered, &e.Preview, &raw, &e.Ran); err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&e.Item); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// errRuleRan: another run did this rule first.
var errRuleRan = errors.New("crm: rule already ran")

// runEntry claims the entry from Bitrix24's robots, then runs its rules that are due, earliest first. It stops
// after a move: the record is at another stage, whose rules run as a new entry.
func (m *Module) runEntry(ctx context.Context, e ruleEntry, now time.Time) error {
	if f := rulesByApp[e.ET]; f != "" && !slices.Contains(e.Ran, "claim") {
		claim := stageRule{Key: "claim", Set: map[string]any{f: e.Stage}}
		if str(e.Item[f]) == e.Stage {
			claim.Set = nil
		}
		if err := m.ruleChange(ctx, e, claim); err != nil {
			return err
		}
	}
	type dueRule struct {
		r  stageRule
		at time.Time
	}
	var due []dueRule
	for _, r := range rulesAt(e.ET, e.Stage) {
		if slices.Contains(e.Ran, r.Key) {
			continue
		}
		if at, ok := r.due(e.Entered, e.Item); ok && !at.After(now) {
			due = append(due, dueRule{r, at})
		}
	}
	slices.SortStableFunc(due, func(a, b dueRule) int { return a.at.Compare(b.at) })
	for _, d := range due {
		r := d.r
		if !whenHolds(r.When, e.Item) {
			if err := m.markRule(ctx, m.d.DB, e, r.Key, "skipped", ""); err != nil && !errors.Is(err, errRuleRan) {
				return err
			}
			continue
		}
		var err error
		if r.Email != nil {
			err = m.ruleEmail(ctx, e, r)
		} else {
			err = m.ruleChange(ctx, e, r)
		}
		if errors.Is(err, errRuleRan) {
			continue
		}
		if err != nil {
			return err
		}
		if r.Move != "" {
			return nil
		}
	}
	return nil
}

type ruleExec interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// markRule writes the rule's run row; errRuleRan when it was there already.
func (m *Module) markRule(ctx context.Context, q ruleExec, e ruleEntry, key, status, note string) error {
	tag, err := q.Exec(ctx, `insert into app.crm_rule_runs (entry_id, rule_key, entity_type_id, item_id, status, note)
		values ($1, $2, $3, $4, $5, $6) on conflict do nothing`, e.EntryID, key, e.ET, e.ID, status, note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errRuleRan
	}
	return nil
}

// ruleChange sets the rule's fields and moves the record, in our copy first, with its run row in the same
// transaction. e.Item is updated to match, for the rules after it.
func (m *Module) ruleChange(ctx context.Context, e ruleEntry, r stageRule) error {
	fields := map[string]any{}
	for k, v := range r.Set {
		fields[k] = v
	}
	for k, n := range r.AddDays {
		d, ok := dateOf(e.Item[k])
		if !ok {
			return m.markRule(ctx, m.d.DB, e, r.Key, "failed", "empty date field "+k)
		}
		fields[k] = d.AddDate(0, 0, n).Format("2006-01-02")
	}
	if r.Move != "" {
		fields["stageId"] = r.Move
	}
	if len(fields) == 0 {
		return m.markRule(ctx, m.d.DB, e, r.Key, "done", "")
	}
	changes := []Change{}
	for _, k := range sortedKeys(fields) {
		changes = append(changes, Change{Code: k, Label: k, Before: e.Item[k], After: fields[k]})
	}
	d := LogData{Title: str(e.Item["title"]), Changes: changes, Via: "webhook"}
	action := "rule:" + r.Key
	saved, err := m.copy.Save(ctx, []Unsent{{EntityTypeID: e.ET, ItemID: e.ID, ContactID: num(e.Item["contactId"]), Fields: fields,
		Via: "webhook", Action: action, Log: d, IfStage: e.Stage}}, func(tx pgx.Tx) error {
		if err := m.markRule(ctx, tx, e, r.Key, "done", ""); err != nil {
			return err
		}
		return m.logTx(ctx, tx, action, e.ET, e.ID, d)
	})
	if errors.Is(err, ErrLeftStage) {
		return m.markRule(ctx, m.d.DB, e, r.Key, "skipped", "left the stage")
	}
	if err != nil {
		return err
	}
	if !saved {
		return m.markRule(ctx, m.d.DB, e, r.Key, "failed", "not in our copy")
	}
	m.Bump(e.ET)
	for k, v := range fields {
		e.Item[k] = v
	}
	return nil
}

// ruleEmail sends the rule's e-mail to the student (the record's contact). Safe to run twice: Resend's idempotency
// key covers the moment between sending and writing the run row.
func (m *Module) ruleEmail(ctx context.Context, e ruleEntry, r stageRule) error {
	var contact map[string]any
	if cid := num(e.Item["contactId"]); cid > 0 {
		if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": cid}, &contact); err != nil {
			return err
		}
	}
	subject := strings.TrimSpace(r.Email.Subject)
	to := firstEmail(contact)
	if to == "" {
		m.timelineComment(ctx, e.ET, e.ID, "Eduline: имэйл илгээгээгүй, харилцагчид имэйл хаяг алга: "+subject, "")
		return m.markRule(ctx, m.d.DB, e, r.Key, "failed", "no e-mail address")
	}
	body, err := robotFiles.ReadFile("data/robots/" + r.Email.Template + ".html")
	if err != nil {
		return err
	}
	htmlBody := fillCourseEmail(string(body), r.Email, e.Item, contact)
	assigned := m.staffUser(ctx, num(e.Item["assignedById"]))
	err = m.d.Mail.Send(ctx, mail.Message{
		To: to, Subject: r.Email.Subject, HTML: htmlBody, Text: htmlToText(htmlBody), ReplyTo: assigned.Email,
		IdempotencyKey: "crm-rule/" + e.EntryID + "/" + r.Key,
	})
	var me *mail.Error
	if errors.As(err, &me) && !me.Retry() {
		m.timelineComment(ctx, e.ET, e.ID, "Eduline: имэйл илгээж чадсангүй ("+me.Message+"): "+subject, "")
		return m.markRule(ctx, m.d.DB, e, r.Key, "failed", "refused: "+me.Message)
	}
	if err != nil {
		return err
	}
	if err := m.markRule(ctx, m.d.DB, e, r.Key, "done", to); err != nil {
		return err
	}
	m.timelineComment(ctx, e.ET, e.ID, fmt.Sprintf("Eduline: имэйл илгээлээ → %s: %s", to, subject), "")
	return nil
}

// fCourseStart: the course item's Хичээл эхлэх хугацаа, the date the current half starts.
const fCourseStart = "UF_CRM_7_1788609383"

// fillCourseEmail fills the course invoice: the class lines, the last day to pay (the half's start + 28 days) and the
// payment reference (the student's name and phone, and the class code). Values are HTML-escaped.
func fillCourseEmail(body string, e *ruleEmail, it item, contact map[string]any) string {
	next := "Шалгалтын дараа суралцах анги тодорхой болно"
	if e.Next != "" {
		next = "Дараагийн төлбөрөөр суралцах анги : " + e.Next
	}
	due := ""
	if d, ok := dateOf(it[fCourseStart]); ok {
		due = d.AddDate(0, 0, 28).Format("02.01.2006")
	}
	return strings.NewReplacer(
		"{{current}}", html.EscapeString(e.Current),
		"{{next}}", html.EscapeString(next),
		"{{due}}", due,
		"{{name}}", html.EscapeString(strings.TrimSpace(str(contact["NAME"]))),
		"{{phone}}", html.EscapeString(firstPhone(contact)),
		"{{code}}", html.EscapeString(e.Code),
	).Replace(body)
}

func firstPhone(contact map[string]any) string {
	list, _ := contact["PHONE"].([]any)
	for _, x := range list {
		if p, _ := x.(map[string]any); p != nil {
			if v := strings.TrimSpace(str(p["VALUE"])); v != "" {
				return v
			}
		}
	}
	return ""
}

// enteredAfter: whether a record entered its stage after the rules were switched on. movedTime has whole seconds, so
// one that entered in the very second they were switched on may have entered before: it is left to the robots.
func enteredAfter(at, since time.Time) bool {
	if at.Nanosecond() == 0 {
		return at.After(since.Truncate(time.Second))
	}
	return at.After(since)
}

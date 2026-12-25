package crm

// Pipeline robots written as Go code, one file per pipeline (robots_<pipeline>.go). A stage's robots are one
// function that reads the record and calls the actions below. Each action has a name of its own and is done once per
// entry into the stage (written to app.crm_bizproc_steps with the change), so a function can simply run again after
// a crash or on the next sweep. As in Bitrix24, conditions count when the robots reach them: the run when the record
// enters the stage, or when a pause ends. A field filled in later doesn't fire an action late. In preview the actions
// are written down and nothing changes. Once one action moves the record, the rest are skipped.
//
// To change what a robot does, edit its function or the tables beside it; to add a pipeline, add a file with an
// init() that appends it to codePipelines. Settings → Automation lists them and has each pipeline's switch.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/schoolinfo"
)

// codePipeline: one pipeline's robots in code.
type codePipeline struct {
	EntityTypeID int
	CategoryID   int
	Name         string
	// Stages: stage id → its robots. Template: the Bitrix24 robot template it replaces (for the log and Bitrix24's
	// side of the switch-over).
	Stages []codeStage
	// Stays: stages whose robots keep running in Bitrix24, and why (shown in Settings → Automation).
	Stays []codeStay
}

type codeStay struct {
	Stage    string
	Template int
	Why      string
}

type codeStage struct {
	Stage    string
	Template int
	Run      func(*robot) error
}

// bpCheck runs a stage's robots without doing anything, for the tests: every action and pause goes to act, and the
// values Is is asked about are noted so the test can try each branch.
type bpCheck struct {
	act   func(bpNode)
	ref   func(object, path string, printable bool) (any, error)
	asked map[string][]int
	// school is what School answers.
	school *schoolinfo.Info
}

// codePipelines: every pipeline whose robots are code; each robots_<pipeline>.go adds its own in init().
var codePipelines []codePipeline

// robot is one entry's run of a stage's robots.
type robot struct {
	r *bpRun
}

// Text: a field as text (a list's first value; an option as its id).
func (x *robot) Text(code string) string {
	return strings.TrimSpace(bpText(first(docField(x.r.e.Item, code))))
}

// Is: the field holds one of these values (option ids).
func (x *robot) Is(code string, values ...int) bool {
	if x.r.check != nil {
		x.r.check.asked[code] = append(x.r.check.asked[code], values...)
	}
	v := x.Text(code)
	for _, want := range values {
		if v == strconv.Itoa(want) {
			return true
		}
	}
	return false
}

// Empty: the field has no value.
func (x *robot) Empty(code string) bool { return bxEmpty(docField(x.r.e.Item, code)) }

// Printed: a field as Bitrix24 prints it (an option's name, a person's name).
func (x *robot) Printed(code string) string {
	if x.r.check != nil {
		return bpText(docField(x.r.e.Item, code))
	}
	v, err := x.r.ref("Document", code, true)
	if err != nil {
		return ""
	}
	return bpText(v)
}

// Value: a field's own value, for copying it to another field.
func (x *robot) Value(code string) any { return docField(x.r.e.Item, code) }

// do runs one named action once.
func (x *robot) do(name string, n bpNode) error {
	if x.r.moved {
		return nil
	}
	n.ID = name
	if x.r.check != nil {
		x.r.check.act(n)
		return nil
	}
	if _, ok := x.r.steps[x.r.key(n)]; ok || !x.r.live {
		return nil
	}
	if err := x.r.act(n); err != nil && !errors.Is(err, errRuleRan) {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Set changes the record's fields (codes as robots name them: UF_… or TITLE).
func (x *robot) Set(name string, fields map[string]any) error {
	return x.do(name, bpNode{Type: "set", Fields: fields})
}

// Email sends one of the robots' e-mails (its key in data/emails/robots.json).
func (x *robot) Email(name, key string) error { return x.do(name, bpNode{Type: "email", Key: key}) }

// Move moves the record to a stage; the stage's other actions are then skipped.
func (x *robot) Move(name, stage string) error { return x.do(name, bpNode{Type: "move", Stage: stage}) }

// Todo gives the responsible person a to-do on their home page, due in workDays working days (0: no date).
func (x *robot) Todo(name, text string, workDays int) error {
	n := bpNode{Type: "todo", To: "{=Document:ASSIGNED_BY_ID}", Text: text}
	if workDays > 0 {
		n.Due = fmt.Sprintf(`=workdateadd({=System:Now}, "%dd")`, workDays)
	}
	return x.do(name, n)
}

// Create makes a new item of another type (fields by their robot codes, values as they are).
func (x *robot) Create(name string, et int, fields map[string]any) error {
	return x.do(name, bpNode{Type: "create", EntityTypeID: et, Fields: fields})
}

// TodoFor gives people a to-do: to is "user_47", a list of them, "{=Document:ASSIGNED_BY_ID}" or "head" (the
// responsible person's head); due is a formula or a field ("" = none).
func (x *robot) TodoFor(name string, to any, text, due string) error {
	return x.do(name, bpNode{Type: "todo", To: to, Text: text, Due: due})
}

// Responsible makes someone the responsible person ("user_47", or a field such as "{=Document:UF_CRM_…}").
func (x *robot) Responsible(name string, to any) error {
	return x.do(name, bpNode{Type: "responsible", To: to})
}

// MoveTo moves the record to a stage of another pipeline of its type.
func (x *robot) MoveTo(name string, category int, stage string) error {
	return x.do(name, bpNode{Type: "move", Category: category, Stage: stage})
}

// Copy copies the record into another pipeline of its type (title may hold {=Document:…}; to: its responsible
// person, nil = the same).
func (x *robot) Copy(name, title string, category int, stage string, to any) error {
	return x.do(name, bpNode{Type: "copy", Name: title, Category: category, Stage: stage, To: to})
}

// AddObservers adds people as observers.
func (x *robot) AddObservers(name string, to any) error {
	return x.do(name, bpNode{Type: "observers", To: to, Action: "add"})
}

// Read finds the first item of another type that matches (values may hold {=Document:…}) and returns the fields
// asked for ("…_PRINTABLE" for an option's name); empty when none matches. Done once per entry: later sweeps get the
// same answer.
func (x *robot) Read(name string, et int, filter [][]emailCond, fields ...string) (map[string]any, error) {
	if err := x.do(name, bpNode{Type: "read", EntityTypeID: et, Filter: filter, Read: fields}); err != nil {
		return nil, err
	}
	got, _ := x.r.readResult(name)
	if got == nil {
		got = map[string]any{}
	}
	return got, nil
}

// Document makes a document from one of our templates (contractdoc/templates, or one read from Bitrix24 once) filled in
// from the record and its contact, and returns the link staff open it by ("" in preview or before it is made).
func (x *robot) Document(name, template, title string) (string, error) {
	if err := x.do(name, bpNode{Type: "document", Key: template, Name: title}); err != nil {
		return "", err
	}
	s, ok := x.r.steps[x.r.key(bpNode{ID: name})]
	if !ok || s.Status != "done" {
		return "", nil
	}
	if id, err := strconv.ParseInt(s.Note, 10, 64); err == nil {
		return x.r.m.documentLink(id), nil
	}
	return "", nil
}

// FormLink makes the deal's personal link to a registration form (forms.go) and saves it on the deal
// (UF_CRM_1795011715), as Bitrix24's robots did by calling eduline-forms.
func (x *robot) FormLink(name, form string) error {
	return x.do(name, bpNode{Type: "formlink", Key: form})
}

// Update changes items of another type that match.
func (x *robot) Update(name string, et int, filter [][]emailCond, fields map[string]any) error {
	return x.do(name, bpNode{Type: "update", EntityTypeID: et, Filter: filter, Fields: fields})
}

// Wait pauses this line of robots: false until the time has come (after: "3d", "2h", "1m"). Write the steps after
// it inside `if ok { … }`, so other lines go on meanwhile.
func (x *robot) Wait(name, after string) (bool, error) {
	if x.r.moved {
		return false, nil
	}
	if x.r.check != nil {
		x.r.check.act(bpNode{ID: name, Type: "wait", After: after})
		return true, nil
	}
	return x.r.wait(bpNode{ID: name, Type: "wait", After: after})
}

// WaitUntil pauses until a time: a formula ("=dateadd(...)") or a field ("{=Document:UF_…}"). One that can't be
// worked out (an empty date) doesn't wait, as in Bitrix24.
func (x *robot) WaitUntil(name, until string) (bool, error) {
	if x.r.moved {
		return false, nil
	}
	if x.r.check != nil {
		x.r.check.act(bpNode{ID: name, Type: "wait", Until: until})
		return true, nil
	}
	return x.r.wait(bpNode{ID: name, Type: "wait", Until: until})
}

// Eval works out a robot value: a formula ("=dateadd({=Document:UF_…}, \"3d\")"), or text with {=Document:…}.
func (x *robot) Eval(expr string) (any, error) {
	if x.r.check != nil {
		return bpValue(expr, x.r.check.ref)
	}
	return bpValue(expr, x.r.ref)
}

// Moved: a step has moved the record (the stage's other steps are skipped).
func (x *robot) Moved() bool { return x.r.moved }

// AnyIs: any of these fields holds one of the values (e.g. a school in any of the five choice fields).
func (x *robot) AnyIs(codes []string, values ...int) bool {
	for _, c := range codes {
		if x.Is(c, values...) {
			return true
		}
	}
	return false
}

// eq is a filter condition for Read and Update: the other item's field equals value (may hold {=Document:…}).
func eq(field, value string) emailCond { return emailCond{Field: field, Op: "=", Value: value} }

// runCode runs a stage's robots for one entry. The first run that goes through without an error is written down
// (".entered"); after it only a pause that comes due lets the steps after it act.
func (m *Module) runCode(r *bpRun, s *codeStage) error {
	entered := bpNode{ID: ".entered"}
	_, seen := r.steps[r.key(entered)]
	r.live = !seen
	if err := s.Run(&robot{r: r}); err != nil {
		return err
	}
	if !seen {
		if err := r.mark(r.m.d.DB, entered, "entered", nil, ""); err != nil && !errors.Is(err, errRuleRan) {
			return err
		}
	}
	for _, k := range r.dueWaits {
		if _, err := r.m.d.DB.Exec(r.ctx, `update app.crm_bizproc_steps set status = 'done', at = now()
			where entry_id = $1 and step = $2`, r.e.EntryID, k); err != nil {
			return err
		}
		s := r.steps[k]
		s.Status = "done"
		r.steps[k] = s
	}
	return nil
}

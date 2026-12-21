package crm

// Pipeline robots written as Go code (robots_<pipeline>.go), in place of the robot trees converted from Bitrix24
// (data/robots/bizproc). A stage's robots are one function that reads the record and calls the actions below. Each
// action has a name of its own and is done once per entry into the stage (written to app.crm_bizproc_steps with the
// change, as the converted trees are), so a function can simply run again after a crash or on the next sweep. In
// preview the actions are written down and nothing changes. Once one action moves the record, the rest are skipped,
// as in Bitrix24.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// codePipeline: one pipeline's robots in code.
type codePipeline struct {
	EntityTypeID int
	CategoryID   int
	Name         string
	// Stages: stage id → its robots. Template: the Bitrix24 robot template it replaces (for the log and Bitrix24's
	// side of the switch-over).
	Stages []codeStage
}

type codeStage struct {
	Stage    string
	Template int
	Run      func(*robot) error
}

// codePipelines: every pipeline whose robots are code. Their stages are left out of the converted files.
var codePipelines = []codePipeline{d2mnVisa}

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
	if _, ok := x.r.steps[x.r.key(n)]; ok {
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

// runCode runs a code stage for one entry.
func (m *Module) runCode(r *bpRun, s *codeStage) error {
	return s.Run(&robot{r: r})
}

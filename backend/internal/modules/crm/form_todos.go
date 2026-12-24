package crm

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// A form a student sends is a to-do of their deal's consultant (staff_todos.go) until someone approves it or sends it
// back, and a line in the bell and the card's history (activity.go).

func formTodoSource(student, key string) string { return "form:" + student + ":" + key }

// formTodo: the step that tells staff, run in the form's transaction.
func (m *Module) formTodo(ctx context.Context, student string, f advisorForm) func(pgx.Tx) error {
	wanted := int64(0)
	if f.contract != nil {
		wanted = f.contract.deal
	}
	deal := m.dealOf(ctx, student, wanted)
	return func(tx pgx.Tx) error {
		if err := addActivity(ctx, tx, student, actForm, deal, activityData{Title: f.Title}); err != nil {
			return err
		}
		return putTodo(ctx, tx, deal, "Анкет ирлээ, шалгана уу: "+f.Title, formTodoSource(student, f.Key))
	}
}

// formTodoDone ticks the to-do off when the form is approved or sent back.
func formTodoDone(ctx context.Context, tx pgx.Tx, student, key, by string) error {
	return todoDoneBySource(ctx, tx, formTodoSource(student, key), by)
}

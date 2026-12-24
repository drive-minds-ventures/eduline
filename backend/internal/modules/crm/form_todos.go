package crm

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// A form a student sends is a to-do of their deal's consultant (app.staff_todos, the "today" list on the dashboard's
// home page) until someone approves it or sends it back.

func formTodoSource(student, key string) string { return "form:" + student + ":" + key }

// formTodo: the step that adds the to-do, run in the form's transaction. nil when the student has no deal or nobody
// is on it, or it can't be read: that never stops the student from sending the form.
func (m *Module) formTodo(ctx context.Context, student string, f advisorForm) func(pgx.Tx) error {
	var contact, main int64
	if err := m.d.DB.QueryRow(ctx, `select coalesce(bitrix_contact_id, 0), coalesce(bitrix_deal_id, 0) from app.students
		where account_id = $1`, student).Scan(&contact, &main); err != nil || contact == 0 {
		return nil
	}
	if f.contract != nil {
		main = f.contract.deal
	}
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contact, 0, nil, []string{"id", "title", "assignedById"}, 50)
	if err != nil {
		logWarn(ctx, "crm: a sent form's consultant not read", err)
		return nil
	}
	if len(deals) == 0 {
		return nil
	}
	i := slices.IndexFunc(deals, func(d item) bool { return num(d["id"]) == main })
	if i < 0 { // no deal is linked: the newest
		i = 0
		for n := range deals {
			if num(deals[n]["id"]) > num(deals[i]["id"]) {
				i = n
			}
		}
	}
	deal := deals[i]
	who := num(deal["assignedById"])
	if who == 0 {
		return nil
	}
	return func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source)
			select $1, 2, $2, $3, $4, $5 where not exists (select 1 from app.staff_todos where source = $5 and done_at is null)`,
			who, num(deal["id"]), str(deal["title"]), "Анкет ирлээ, шалгана уу: "+f.Title, formTodoSource(student, f.Key))
		return err
	}
}

// formTodoDone ticks the to-do off when the form is approved or sent back.
func formTodoDone(ctx context.Context, tx pgx.Tx, student, key, by string) error {
	_, err := tx.Exec(ctx, `update app.staff_todos set done_at = now(), done_by = $2 where source = $1 and done_at is null`,
		formTodoSource(student, key), by)
	return err
}

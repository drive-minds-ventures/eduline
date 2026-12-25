package crm

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// To-dos the app itself gives staff (app.staff_todos, the list on the dashboard's home page, with a pop-up while it is
// open): a form arrived (form_todos.go), a contract was signed (below), universities chosen, papers sent, a meeting booked
// (activity.go), a student e-mail that could not be sent (emails.go). source names what it is about; everyone who
// got the same one is done when one of them is.

const signedTodo = "signed:"

// emailTodo: a student e-mail that never went out (emailGivenUp).
const emailTodo = "email:"

// todoFor: who hears about a deal. The person responsible for it (the one their chat messages go to); when there is
// none, or they can't sign in to the dashboard, the managers of the deal's team; without any, the admins. When none of
// them can sign in either, it waits for the responsible one. Empty only when there is nobody at all.
func (m *Module) todoFor(ctx context.Context, responsible int64, category int) ([]int64, error) {
	teams := []string{}
	for _, t := range rules.Teams {
		for _, s := range t.Scopes {
			if s.EntityTypeID == 2 && s.CategoryID == category && t.Kind == "consultant" {
				teams = append(teams, t.ID)
			}
		}
	}
	rows, err := m.d.DB.Query(ctx, `
		with people as (
			select coalesce(s.bitrix_user_id, t.bitrix_user_id) as id, s.role = 'admin' or s.dashboard_role = 'admin' as admin,
			       s.dashboard_role = 'manager' and s.teams && $2::text[] as manager
			from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where s.active
		), ranked as (
			select id, case when id = $1 then 1 when manager then 2 when admin then 3 end as place from people where id > 0
		)
		select distinct id from ranked where place = (select min(place) from ranked) order by id`, responsible, teams)
	if err != nil {
		return nil, err
	}
	who, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err == nil && len(who) == 0 && responsible > 0 {
		who = []int64{responsible}
	}
	return who, err
}

// addTodo gives each of them the to-do, once while it is open.
func addTodo(ctx context.Context, tx pgx.Tx, who []int64, deal int64, title, text, source string) error {
	_, err := tx.Exec(ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source)
		select who, 2, $2, $3, $4, $5 from unnest($1::bigint[]) as who
		where not exists (select 1 from app.staff_todos where source = $5 and done_at is null)`, who, deal, title, text, source)
	return err
}

// putTodo gives the deal's people the to-do, or puts the new text on the one that is open. When someone else hears
// about the deal by now (another person is responsible for it), the open one moves to them; it keeps the time it was first given.
func putTodo(ctx context.Context, tx pgx.Tx, deal studentDeal, text, source string) error {
	tag, err := tx.Exec(ctx, `update app.staff_todos set text = $2 where source = $1 and done_at is null`, source, text)
	if err != nil || deal.id == 0 || len(deal.who) == 0 {
		return err
	}
	if tag.RowsAffected() == 0 {
		return addTodo(ctx, tx, deal.who, deal.id, deal.title, text, source)
	}
	if _, err := tx.Exec(ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source, created_at)
		select who, 2, $2, $3, $4, $5, (select min(created_at) from app.staff_todos where source = $5 and done_at is null)
		from unnest($1::bigint[]) as who
		where not exists (select 1 from app.staff_todos where source = $5 and done_at is null and bitrix_user_id = who)`,
		deal.who, deal.id, deal.title, text, source); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `delete from app.staff_todos where source = $1 and done_at is null and bitrix_user_id <> all($2::bigint[])`, source, deal.who)
	return err
}

// ContractSigned: the step that tells staff a contract is signed by everyone who must, run in the signature's
// transaction. The to-do waits until the deal leaves the contract stage (closeSignedTodos). When the deal can't be
// read it goes to whoever hears about a deal nobody is on: a signature is never lost, and never fails for this.
func (m *Module) ContractSigned(ctx context.Context, dealID int64, signer string, withParent bool) func(tx pgx.Tx, contractID string) error {
	title, category, responsible := signer, 0, int64(0)
	deal, ref, readErr := m.pageItem(ctx, 2, dealID)
	if err := readErr; err != nil {
		logWarn(ctx, "crm: a signed contract's consultant not read", err)
	} else {
		title, category, responsible = str(deal["title"]), ref.CategoryID, num(deal["assignedById"])
	}
	who, err := m.todoFor(ctx, responsible, category)
	if err != nil {
		logWarn(ctx, "crm: a signed contract's consultant not found", err)
	}
	text := "Гэрээгээ аппаар зурлаа"
	if withParent {
		text = "Сурагч, эцэг эх хоёулаа гэрээгээ аппаар зурлаа"
	}
	if category == bitrix.PipelineDegreeKR {
		text += ". Хураамж төлөх шат руу өөрөө шилжинэ." // confirm_signed.go
	} else {
		text += ". Шалгаад дараагийн шат руу шилжүүлнэ үү."
	}
	return func(tx pgx.Tx, contractID string) error {
		var student string
		if err := tx.QueryRow(ctx, `select student_id::text from app.student_contracts where id = $1`, contractID).Scan(&student); err != nil {
			return err
		}
		if category == bitrix.PipelineDegreeKR || readErr != nil { // not read: the job looks again
			if err := jobs.EnqueueTx(ctx, tx, KindContractSigned, contractSignedJob{ContractID: contractID}); err != nil {
				return err
			}
		}
		deal := studentDeal{id: dealID, title: title, who: who}
		if err := addActivity(ctx, tx, student, actSigned, deal, activityData{WithParent: withParent}); err != nil {
			return err
		}
		return putTodo(ctx, tx, deal, text, signedTodo+contractID)
	}
}

// ContractVoided takes the to-do back: there is no signature to act on.
func (m *Module) ContractVoided(ctx context.Context, tx pgx.Tx, contractID, by string) error {
	return todoDoneBySource(ctx, tx, signedTodo+contractID, by)
}

func todoDoneBySource(ctx context.Context, tx pgx.Tx, source, by string) error {
	_, err := tx.Exec(ctx, `update app.staff_todos set done_at = now(), done_by = $2 where source = $1 and done_at is null`, source, by)
	return err
}

// CloseSignedTodos ticks off a deal's signed-contract to-do once the deal is at another stage than its contract one,
// however it was moved: the dashboard (writes.go) and Bitrix24's events (journey/events.go) both call it. A signature
// newer than the move stays: Bitrix24 may not know yet that the deal is at its contract stage.
func CloseSignedTodos(ctx context.Context, tx pgx.Tx, deal int64, stageID string, moved time.Time, by string) error {
	if at, err := stagemap.IsContract(ctx, tx, stageID); err != nil || at {
		return err
	}
	_, err := tx.Exec(ctx, `update app.staff_todos set done_at = now(), done_by = $2
		where entity_type_id = 2 and item_id = $1 and source like $3 and created_at <= $4 and done_at is null`, deal, by, signedTodo+"%", moved)
	return err
}

// appContract: the deal's contract as signed in the app, for its card; nil when it isn't. pending_guardian: a student
// under 18 signed and a parent hasn't yet. studentId opens the signed PDF (GET /admin/v1/students/{id}/contract).
// contractName: the name on the contract, only when the student typed another one.
func (m *Module) appContract(ctx context.Context, deal int64) (map[string]any, error) {
	var status, student, signer string
	var at time.Time
	err := m.d.DB.QueryRow(ctx, `select case when g.id is null and s.birth_date + interval '18 years' > (c.signed_at at time zone 'UTC')
			then 'pending_guardian' else 'signed' end, coalesce(g.signed_at, c.signed_at), c.student_id::text, c.signer_name
		from app.student_contracts c join app.students s on s.account_id = c.student_id
		left join app.guardian_contract_signatures g on g.contract_id = c.id
		where c.bitrix_deal_id = $1 and c.training_class_id is null and c.voided_at is null
		order by c.signed_at desc limit 1`, deal).Scan(&status, &at, &student, &signer)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{"status": status, "at": at, "studentId": student, "signerName": signer}
	if name := m.dealContactName(ctx, deal); name != "" && !sameName(name, signer) {
		out["contractName"] = name
	}
	return out, nil
}

// ownSource: a to-do of the app's own, given to everyone it concerns, against one of a robot's.
func ownSource(source string) bool {
	return slices.ContainsFunc([]string{signedTodo, emailTodo, "form:", choicesTodo, papersTodo, meetingTodo, matchTodo, talkTodo}, func(p string) bool { return strings.HasPrefix(source, p) })
}

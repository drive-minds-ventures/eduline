package crm

// Where the money of a deal's fee is, in two clearly different steps (Cyberio, 25 Dec 2026):
//
//	said      the student pressed "I paid" in the app, or their consultant pressed "the student says they paid"
//	confirmed accounting or a manager found the transfer (flow_fee.go feePaid, or the move to БАТАЛГААЖСАН)
//
// Beside them, "deferred": the consultant went on before the student paid, with a note. The team's managers and the
// accountants of that side hear of it and the deal keeps an "unpaid" mark. All of it is the deal's "fee" note
// (app.crm_extras); Bitrix24 has no field for it.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// feeStages: where a deal waits for its registration fee, and where it goes once it is paid.
var feeStages = map[int]struct{ Fee, Won string }{
	5: {"C5:PREPAYMENT_INVOICE", "C5:WON"},
	7: {"C7:EXECUTING", "C7:WON"},
	9: {"C9:PREPAYMENT_INVOICE", "C9:WON"},
}

// FeeState is a deal's fee note.
type FeeState struct {
	Deferred bool    `json:"deferred"`
	Note     string  `json:"note"`
	Due      string  `json:"due"`
	Since    string  `json:"since"`
	Amount   float64 `json:"amount"`
	PaidAt   string  `json:"paidAt"`
	// The student, or the consultant for them, says the money is sent.
	SaidAt  *time.Time `json:"saidAt"`
	SaidBy  string     `json:"saidBy"`  // a member of staff, "" for the student
	SaidVia string     `json:"saidVia"` // app | staff
	// Credit was paid under the contract this one replaces (a school changed before applying): the new one owes less.
	Credit float64 `json:"credit"`
}

// FeeStates reads the fee notes of these deals; a deal without one is left out.
func FeeStates(ctx context.Context, q rowQuerier, deals []int64) (map[int64]FeeState, error) {
	rows, err := q.Query(ctx, `select item_id, value from app.crm_extras where entity_type_id = 2 and key = 'fee' and item_id = any($1)`, deals)
	if err != nil {
		return nil, err
	}
	out := map[int64]FeeState{}
	var id int64
	var raw []byte
	_, err = pgx.ForEachRow(rows, []any{&id, &raw}, func() error {
		var f FeeState
		if json.Unmarshal(raw, &f) == nil {
			out[id] = f
		}
		return nil
	})
	return out, err
}

// setFee changes some keys of a deal's fee note and keeps the others; nil takes a key away.
func setFee(ctx context.Context, q execer, deal int64, by string, change map[string]any) error {
	raw, err := json.Marshal(change)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into app.crm_extras (entity_type_id, item_id, key, value, updated_by) values (2, $1, 'fee', jsonb_strip_nulls($2::jsonb), $3)
		on conflict (entity_type_id, item_id, key) do update set value = jsonb_strip_nulls(app.crm_extras.value || $2::jsonb), updated_by = excluded.updated_by, updated_at = now()`,
		deal, raw, by)
	return err
}

// StudentSaysPaid puts the deal in the accountants' list as "said paid", from the app's "I paid" button.
func StudentSaysPaid(ctx context.Context, tx pgx.Tx, deal int64) error {
	return setFee(ctx, tx, deal, "", map[string]any{"saidAt": time.Now().UTC(), "saidBy": nil, "saidVia": "app"})
}

// feeDeal is a deal with a registration fee, for the actions of flow_fee.go.
func (m *Module) feeDeal(ctx context.Context, id int64) (item, RecordRef, error) {
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return nil, ref, err
	}
	if _, ok := feeStages[ref.CategoryID]; !ok {
		return nil, ref, httpx.NewError(http.StatusBadRequest, "bad_deal", "Энэ бүртгэлд хураамж байхгүй.")
	}
	return it, ref, nil
}

// POST /admin/v1/crm/flow/deal/{id}/fee-said  {said, note?}: the consultant says the student paid (a student without the
// app); or, said false, it was a mistake or accounting didn't find the transfer. Nothing is confirmed by it.
func (m *Module) feeSaid(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Said bool   `json:"said"`
		Note string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	persona, a := personaFrom(ctx), actualFrom(ctx)
	it, ref, err := m.feeDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(persona, ref) && (in.Said || !CanConfirmFee(persona) || !CanRead(persona, ref)) {
		return errCantEdit
	}
	states, err := FeeStates(ctx, m.d.DB, []int64{id})
	if err != nil {
		return err
	}
	at, fee := feeStages[ref.CategoryID], states[id]
	if stage := str(it["stageId"]); stage != at.Fee && (stage != at.Won || !fee.Deferred) {
		return httpx.NewError(http.StatusConflict, "bad_stage", "Энэ сурагч хураамж хүлээж буй шатанд алга.")
	}
	note := textIn(in.Note, 500)
	change := map[string]any{"saidAt": time.Now().UTC(), "saidBy": a.Name, "saidVia": "staff"}
	text := a.Name + ": сурагч хураамжаа төлсөн гэж мэдэгдсэн. Нягтлан шалгаж баталгаажуулна."
	if !in.Said {
		change = map[string]any{"saidAt": nil, "saidBy": nil, "saidVia": nil}
		text = a.Name + ": «төлсөн гэсэн» тэмдэглэгээг арилгав."
		if note != "" {
			text += " " + note
		}
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := setFee(ctx, tx, id, a.Name, change); err != nil {
			return err
		}
		if in.Said {
			if err := endTodos(ctx, tx, feeMissingTodo+strconv.FormatInt(id, 10), a.Email); err != nil {
				return err
			}
		} else {
			// The student can say it again in the app.
			if _, err := tx.Exec(ctx, `update app.student_contracts set payment_reported_at = null
				where bitrix_deal_id = $1 and training_class_id is null and voided_at is null`, id); err != nil {
				return err
			}
			if owner := num(it["assignedById"]); fee.SaidAt != nil && (persona.BitrixUserID == nil || *persona.BitrixUserID != owner) {
				who, err := m.todoFor(ctx, owner, ref.CategoryID)
				if err != nil {
					return err
				}
				msg := "Төлсөн гэсэн хураамж дансанд олдсонгүй. Сурагчаас баримтыг нь асууна уу."
				if note != "" {
					msg += "\n" + note
				}
				if err := addTodo(ctx, tx, who, id, str(it["title"]), msg, feeMissingTodo+strconv.FormatInt(id, 10)); err != nil {
					return err
				}
			}
		}
		return audit.Log(ctx, tx, a.AccountID, "crm.fee.said", fmt.Sprintf("deal:%d", id), map[string]any{"said": in.Said, "note": note})
	})
	if err != nil {
		return err
	}
	m.timelineComment(ctx, 2, id, text, "")
	m.Bump(2)
	return httpx.OK(w, map[string]bool{"ok": true})
}

const (
	unpaidTodo     = "unpaid:"      // the team's managers, and apart from them the accountants
	feeMissingTodo = "fee_missing:" // accounting didn't find the money the student says they sent
)

func endTodos(ctx context.Context, tx pgx.Tx, source, by string) error {
	_, err := tx.Exec(ctx, `update app.staff_todos set done_at = now(), done_by = $2 where source like $1 || '%' and done_at is null`, source, by)
	return err
}

// tellUnpaid: a consultant went on before the student paid. The team's managers and that side's accountants each hear
// of it once; the person who did it doesn't.
func (m *Module) tellUnpaid(ctx context.Context, tx pgx.Tx, deal item, category int, text string) error {
	accounting := "acc_mn"
	if category == krCat() {
		accounting = "acc_kr"
	}
	var me int64
	if p := personaFrom(ctx); p.BitrixUserID != nil {
		me = *p.BitrixUserID
	}
	rows, err := tx.Query(ctx, `
		select distinct id, accountant from (
			select coalesce(s.bitrix_user_id, t.bitrix_user_id) as id,
			       s.teams && array[$1] or s.dashboard_role = 'accountant' and not s.teams && array['acc_mn', 'acc_kr'] as accountant,
			       s.dashboard_role = 'manager' and s.teams && array[$2] as manager
			from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id
			where s.active) x
		where id > 0 and id <> $3 and (accountant or manager) order by id`, accounting, contractPipelines[category], me)
	if err != nil {
		return err
	}
	groups := map[bool][]int64{}
	var id int64
	var acc bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &acc}, func() error {
		if !slices.Contains(groups[acc], id) {
			groups[acc] = append(groups[acc], id)
		}
		return nil
	}); err != nil {
		return err
	}
	for acc, who := range groups {
		source := fmt.Sprintf("%s%d:managers", unpaidTodo, num(deal["id"]))
		if acc {
			source = fmt.Sprintf("%s%d:accounting", unpaidTodo, num(deal["id"]))
		}
		if err := addTodo(ctx, tx, who, num(deal["id"]), str(deal["title"]), text, source); err != nil {
			return err
		}
	}
	return nil
}

// settleFee: the money is in. The unpaid mark and everything waiting for it end.
func (m *Module) settleFee(ctx context.Context, deal int64, day, by, email string) error {
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.crm_extras set value = (value - 'credit') || jsonb_build_object('deferred', false, 'paidAt', $2::text, 'paidBy', $3::text),
			updated_by = $3, updated_at = now() where entity_type_id = 2 and item_id = $1 and key = 'fee'`, deal, day, by)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		for _, s := range []string{unpaidTodo + strconv.FormatInt(deal, 10) + ":", feeMissingTodo + strconv.FormatInt(deal, 10)} {
			if err := endTodos(ctx, tx, s, email); err != nil {
				return err
			}
		}
		return nil
	})
}

// feeOnList is a deal's fee on a list: whose turn it is and why.
type feeOnList struct {
	SaidAt   *time.Time `json:"saidAt,omitempty"`
	SaidBy   string     `json:"saidBy,omitempty"` // "" = the student, in the app
	Deferred bool       `json:"deferred,omitempty"`
	Due      string     `json:"due,omitempty"`
	Note     string     `json:"note,omitempty"`
	Credit   float64    `json:"credit,omitempty"`
}

// attachFees puts the fee's state on the deals of a list that wait for one.
func (m *Module) attachFees(ctx context.Context, rows []*Row) error {
	byID := map[int64]*Row{}
	var ids []int64
	for _, r := range rows {
		if at, ok := feeStages[r.CategoryID]; ok && r.EntityTypeID == 2 && (r.StageID == at.Fee || r.StageID == at.Won) {
			byID[r.ID] = r
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	states, err := FeeStates(ctx, m.d.DB, ids)
	if err != nil {
		return err
	}
	for id, f := range states {
		r := byID[id]
		if r.StageID == feeStages[r.CategoryID].Won && !f.Deferred {
			continue
		}
		r.Fee = &feeOnList{SaidAt: f.SaidAt, SaidBy: f.SaidBy, Deferred: f.Deferred, Due: f.Due, Note: f.Note, Credit: f.Credit}
	}
	return nil
}

// GET /admin/v1/crm/flow/unpaid: the students who went on before paying, whom this person may open. Oldest first.
func (m *Module) unpaidDeals(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	rows, err := m.d.DB.Query(ctx, `select item_id from app.crm_extras where entity_type_id = 2 and key = 'fee' and value->>'deferred' = 'true'
		order by value->>'since', item_id limit 500`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	out := []*Row{}
	persona := personaFrom(ctx)
	for start := 0; start < len(ids); start += 50 {
		chunk := ids[start:min(start+50, len(ids))]
		items, err := m.listItems(ctx, 2, map[string]any{"@id": chunk}, append(slices.Clone(baseSelect), "opportunity", "currencyId"), map[string]string{"id": "ASC"}, 50)
		if err != nil {
			return bitrixUnavailable(err)
		}
		slices.SortFunc(items, func(a, b item) int { return slices.Index(chunk, num(a["id"])) - slices.Index(chunk, num(b["id"])) })
		for _, d := range items {
			ref := refOf(2, d)
			at, ok := feeStages[ref.CategoryID]
			if !ok || ref.StageID != at.Won || !CanRead(persona, ref) {
				continue
			}
			out = append(out, &Row{Key: fmt.Sprintf("2:%d", num(d["id"])), EntityTypeID: 2, ID: num(d["id"]), Title: d["title"], StageID: ref.StageID,
				CategoryID: ref.CategoryID, AssignedByID: ref.AssignedByID, MovedTime: d["movedTime"], ContactID: nullable(num(d["contactId"])),
				Opportunity: d["opportunity"], CurrencyID: str(d["currencyId"]), CanEdit: CanEdit(persona, ref)})
		}
	}
	if err := m.attachFees(ctx, out); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"rows": out})
}

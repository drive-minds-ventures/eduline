package crm

// A refund's amount (SPA 1080 "Буцаах дүн"): the person picks the case, the dashboard works the amount out from the
// contract's rule (refund_rules.go) and shows how, and they take it or type another one with a reason. The working is
// kept in app.refund_workings; the amount goes to Bitrix24 as before.

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/approvers"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	f1080PaidAmount   = "UF_CRM_23_PAID_AMOUNT"
	f1080Currency     = "UF_CRM_23_CURRENCY"
	f1080RefundAmount = "UF_CRM_23_REFUND_AMOUNT"
	refundMNT         = 2925
	refundKRW         = 2927
)

var errRefundAmount = httpx.NewError(http.StatusUnprocessableEntity, "refund_amount",
	"Буцаах дүнг картын \"Хэдийг буцаах вэ\" хэсэгт бодож оруулна. Өөр дүн бол шалтгаанаа бичнэ.")

// refundApproved: from "4. Нягтлан буцаах" on the amount is agreed.
var refundApproved = []string{"DT1080_71:UC_ACCOUNT", "DT1080_71:SUCCESS", "DT1080_71:FAIL", "DT1080_71:UC_NOREFUND"}

type refundOut struct {
	Program   string        `json:"program"` // the deal's programme, "" when the refund has no deal
	Rules     []RefundRule  `json:"rules"`   // that programme's cases, or all of them
	Answers   RefundAnswers `json:"answers"` // what we know already
	SignedOn  string        `json:"signedOn"`
	PaidOn    string        `json:"paidOn"`
	Currency  string        `json:"currency"`
	Saved     *refundSaved  `json:"saved"`
	Approvers []string      `json:"approvers"` // who approves it now, by name
	Vat       float64       `json:"vatPct"`
	IncomeTax float64       `json:"incomeTaxPct"`
	CanEdit   bool          `json:"canEdit"`
}

type refundSaved struct {
	Rule      RefundRule    `json:"rule"`
	Answers   RefundAnswers `json:"answers"`
	Working   RefundWorking `json:"working"`
	Suggested float64       `json:"suggested"`
	Amount    float64       `json:"amount"`
	Reason    string        `json:"reason"`
	By        string        `json:"by"`
	At        time.Time     `json:"at"`
}

func amountOf(v any) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(strings.Split(jsString(v), "|")[0]), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return f
}

// refundItem reads the refund and says whether the caller may set its amount.
func (m *Module) refundItem(r *http.Request) (item, RecordRef, bool, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, RecordRef{}, false, httpx.ErrNotFound
	}
	it, ref, err := m.pageItem(r.Context(), spRefund, id)
	if err != nil {
		return nil, ref, false, err
	}
	p := personaFrom(r.Context())
	if !CanRead(p, ref) {
		return nil, ref, false, errCantOpen
	}
	can := CanEdit(p, ref) && ref.StageID != "DT1080_71:SUCCESS"
	if slices.Contains(refundApproved, ref.StageID) && !EditsAll(p) {
		can = false // the approver agreed to this amount
	}
	return it, ref, can, nil
}

func refundCurrency(it item, program string) string {
	switch str(first(it[f1080Currency])) {
	case strconv.Itoa(refundMNT):
		return "MNT"
	case strconv.Itoa(refundKRW):
		return "KRW"
	}
	if program == "d2kr" {
		return "KRW"
	}
	return "MNT"
}

// refundDeal: the programme and the days the refund's contract was signed and paid, "" where unknown. A deal can have a
// registration and a mediation payment: the one of the refund's amount counts, else the only day there is.
func (m *Module) refundDeal(ctx context.Context, it item) (program, signed, paid string, err error) {
	deal := num(it["parentId2"])
	if deal == 0 {
		return "", "", "", nil
	}
	if _, ref, err := m.pageItem(ctx, 2, deal); err == nil {
		program = programOfPipeline[ref.CategoryID]
	}
	err = m.d.DB.QueryRow(ctx, `select
		coalesce((select to_char(signed_at at time zone $2, 'YYYY-MM-DD') from app.fin_contracts where bitrix_deal_id = $1), ''),
		coalesce((select to_char(coalesce(max(paid_on) filter (where amount = $3::float8::numeric), case when min(paid_on) = max(paid_on) then min(paid_on) end), 'YYYY-MM-DD')
			from app.fin_payments where bitrix_deal_id = $1 and kind = 'fee' and direction = 'in' and voided_at is null), '')`,
		deal, finance.Zone(refundBranch(program)).String(), amountOf(it[f1080PaidAmount])).Scan(&signed, &paid)
	return program, signed, paid, err
}

// refundAsked: the day the refund was opened, where the contract is. Bitrix24 writes its times in Moscow's.
func refundAsked(created, program string) string {
	at, err := time.Parse(time.RFC3339, created)
	if err != nil {
		return ""
	}
	return at.In(finance.Zone(refundBranch(program))).Format(time.DateOnly)
}

// refundBranch: whose books and days a programme's contract goes by.
func refundBranch(program string) string {
	if program == "d2kr" {
		return "kr"
	}
	return "mn"
}

// GET /admin/v1/crm/refunds/{id}: the cases that may apply, what is known already, and the last working.
func (m *Module) refund(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	it, ref, can, err := m.refundItem(r)
	if err != nil {
		return err
	}
	out, err := m.refundView(ctx, it, ref, can)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) refundView(ctx context.Context, it item, ref RecordRef, can bool) (*refundOut, error) {
	out := &refundOut{CanEdit: can, Rules: []RefundRule{}, Approvers: []string{}}
	var err error
	if out.Program, out.SignedOn, out.PaidOn, err = m.refundDeal(ctx, it); err != nil {
		return nil, err
	}
	all, err := refundRules.Get(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if out.Program == "" || x.Program == out.Program {
			out.Rules = append(out.Rules, x)
		}
	}
	if out.Vat, err = finance.VAT.Get(ctx, m.d.DB); err != nil {
		return nil, err
	}
	if out.IncomeTax, err = refundIncomeTax.Get(ctx, m.d.DB); err != nil {
		return nil, err
	}
	out.Currency = refundCurrency(it, out.Program)
	out.Answers = RefundAnswers{Paid: amountOf(it[f1080PaidAmount])}
	out.Answers.AskedOn = refundAsked(str(it["createdTime"]), out.Program)
	branch := "mn"
	if slices.Contains(optionIDs(ref.Values[f1080RefundType]), strconv.Itoa(refundSeoulFee)) {
		branch = "kr"
	}
	who, err := approvers.Load(ctx, m.d.DB)
	if err != nil {
		return nil, err
	}
	for _, id := range who.For(branch) {
		var name string
		err := m.d.DB.QueryRow(ctx, `select coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1))
			from app.staff_members s join app.accounts a on a.id = s.account_id
			where s.active and coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = s.account_id)) = $1 limit 1`, id).Scan(&name)
		if err == nil && name != "" {
			out.Approvers = append(out.Approvers, name)
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	var s refundSaved
	var rule, answers, working []byte
	err = m.d.DB.QueryRow(ctx, `select w.rule, w.answers, w.working, w.suggested::float8, w.amount::float8, w.reason, w.worked_at,
		coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1), '')
		from app.refund_workings w left join app.accounts a on a.id = w.worked_by left join app.staff_members s on s.account_id = w.worked_by
		where w.item_id = $1`, num(it["id"])).Scan(&rule, &answers, &working, &s.Suggested, &s.Amount, &s.Reason, &s.At, &s.By)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := errors.Join(json.Unmarshal(rule, &s.Rule), json.Unmarshal(answers, &s.Answers), json.Unmarshal(working, &s.Working)); err != nil {
		return nil, err
	}
	out.Saved = &s
	return out, nil
}

type refundIn struct {
	RuleID  string        `json:"ruleId"`
	Answers RefundAnswers `json:"answers"`
	Amount  *float64      `json:"amount"` // another amount than the suggested one
	Reason  string        `json:"reason"`
}

// work reads the body's case and answers and works the amount out with the rules as they are now.
func (m *Module) work(r *http.Request) (refundIn, RefundRule, RefundWorking, error) {
	var in refundIn
	if err := httpx.Decode(r, &in); err != nil {
		return in, RefundRule{}, RefundWorking{}, err
	}
	ctx := r.Context()
	all, err := refundRules.Get(ctx, m.d.DB)
	if err != nil {
		return in, RefundRule{}, RefundWorking{}, err
	}
	i := slices.IndexFunc(all, func(x RefundRule) bool { return x.ID == in.RuleID })
	if i < 0 {
		return in, RefundRule{}, RefundWorking{}, httpx.NewError(http.StatusBadRequest, "no_case", "Аль тохиолдол болохыг сонгоно уу.")
	}
	vat, err := finance.VAT.Get(ctx, m.d.DB)
	if err != nil {
		return in, RefundRule{}, RefundWorking{}, err
	}
	tax, err := refundIncomeTax.Get(ctx, m.d.DB)
	if err != nil {
		return in, RefundRule{}, RefundWorking{}, err
	}
	return in, all[i], workRefund(all[i], in.Answers, vat, tax), nil
}

// POST /admin/v1/crm/refunds/{id}/work-out: what the rule gives for these answers. Saves nothing.
func (m *Module) refundWorkOut(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := m.refundItem(r); err != nil {
		return err
	}
	_, _, res, err := m.work(r)
	if err != nil {
		return err
	}
	return httpx.OK(w, res)
}

// PUT /admin/v1/crm/refunds/{id}: go by the suggested amount, or by another one with a reason.
func (m *Module) putRefund(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	it, ref, can, err := m.refundItem(r)
	if err != nil {
		return err
	}
	if !can {
		return httpx.NewError(http.StatusForbidden, "refund_settled", "Энэ буцаалтын дүн батлагдсан. Өөрчлөх бол менежертээ хэлнэ үү.")
	}
	in, rule, res, err := m.work(r)
	if err != nil {
		return err
	}
	if len(res.Missing) > 0 {
		return httpx.NewError(http.StatusUnprocessableEntity, "missing_answers", "Асуултад бүгдэд нь хариулна уу.").With("missing", res.Missing)
	}
	amount, reason := res.Amount, strings.TrimSpace(utf16Cut(in.Reason, 500))
	if in.Amount != nil {
		amount = math.Round(*in.Amount)
	}
	if amount < 0 || amount > math.Max(in.Answers.Paid, 0) {
		return httpx.NewError(http.StatusBadRequest, "too_much", "Буцаах дүн төлсөн дүнгээс их байж болохгүй.")
	}
	if amount == res.Amount {
		reason = ""
	} else if reason == "" {
		return httpx.NewError(http.StatusUnprocessableEntity, "reason_needed", "Өөр дүн буцаах бол шалтгаанаа бичнэ үү.")
	}
	program, _, _, err := m.refundDeal(ctx, it)
	if err != nil {
		return err
	}
	currency, option := refundCurrency(it, program), refundMNT
	if currency == "KRW" {
		option = refundKRW
	}
	fields := map[string]any{f1080RefundAmount: amount, f1080PaidAmount: in.Answers.Paid, f1080Currency: strconv.Itoa(option)}
	id := num(it["id"])
	if _, err := m.writeRecord(ctx, m.portalNow(ctx, false).Portal, spRefund, id, fields, "", writeOpts{saveFirst: true, refund: true, fromStage: ref.StageID, reason: reason}); err != nil {
		return err
	}
	ruleJSON, err1 := json.Marshal(rule)
	answersJSON, err2 := json.Marshal(in.Answers)
	workingJSON, err3 := json.Marshal(res)
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	a := actualFrom(ctx)
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into app.refund_workings (item_id, rule, answers, working, suggested, amount, currency, reason, worked_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			on conflict (item_id) do update set rule = excluded.rule, answers = excluded.answers, working = excluded.working, suggested = excluded.suggested,
			  amount = excluded.amount, currency = excluded.currency, reason = excluded.reason, worked_by = excluded.worked_by, worked_at = now()`,
			id, ruleJSON, answersJSON, workingJSON, res.Amount, amount, currency, reason, a.AccountID); err != nil {
			return err
		}
		return m.logTx(ctx, tx, "refund.amount", spRefund, id, LogData{Title: str(it["title"]), Reason: reason,
			Changes: []Change{{Code: f1080RefundAmount, Label: "Буцаах дүн (" + rule.Name.MN + ")", Before: it[f1080RefundAmount], After: amount}}})
	})
	if err != nil {
		return err
	}
	it[f1080RefundAmount] = amount
	it[f1080PaidAmount] = in.Answers.Paid
	it[f1080Currency] = strconv.Itoa(option)
	out, err := m.refundView(ctx, it, ref, can)
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

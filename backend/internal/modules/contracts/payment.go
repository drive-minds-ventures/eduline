package contracts

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/payaccount"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/paynote"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// paymentOut: where to transfer the fee while there is no online payment (QPay). Staff match the transfer by its
// reference and confirm it: "paid" on the class roster, or the deal's move to БАТАЛГААЖСАН.
type paymentOut struct {
	BankName      string `json:"bankName"`
	AccountNumber string `json:"accountNumber"`
	AccountName   string `json:"accountName"`
	// Note is what to write in the transfer: the contract's number and the student's name. Reference is the same, for the
	// app builds that show only that (1.4 and older); the name alone while the number isn't known.
	Reference string  `json:"reference"`
	Note      string  `json:"note,omitempty"`
	Currency  string  `json:"currency"`         // MNT | KRW, the account's
	Amount    float64 `json:"amount,omitempty"` // left out when we don't know it (a class without a fee)
	// ReportedAt: the student said they transferred it. It changes nothing by itself: staff look for the transfer.
	ReportedAt *time.Time `json:"reportedAt,omitempty"`
}

// payment: the transfer a fully signed contract still waits for, nil when nothing is owed or the programme has no account
// (app.payment_accounts). confirmed: the contract is valid, which it is once everyone signed it in the app, paid or not
// (Cyberio, 25 Dec 2026); false when the deal was cancelled or went back for another contract.
func (m *Module) payment(ctx context.Context, s student, classID *string, contractID string) (pay *paymentOut, confirmed bool, err error) {
	out := &paymentOut{}
	dealID, made := s.dealID, ""
	category := bitrix.DealPipeline(s.party.Group, s.party.ApplyFrom)
	if classID != nil {
		category = bitrix.DealPipeline("academy", "")
		due, err := m.training.PaymentDue(ctx, s.id, *classID)
		if err != nil || !due {
			return nil, err == nil, err
		}
		if dealID, made, err = m.trainingFee(ctx, s, out); err != nil {
			return nil, false, err
		}
	} else if m.d.Bitrix.Configured() && !s.demoDraft() {
		deal, pipeline, err := m.contractDeal(ctx, s)
		if err != nil {
			// The signed copy is ours: it still opens while Bitrix24 is down.
			slog.ErrorContext(ctx, "contract: payment", "deal", s.dealID, "err", err)
			return nil, true, nil
		}
		if deal == nil {
			return nil, false, nil
		}
		fees, err := crm.FeeStates(ctx, m.d.DB, []int64{*s.dealID})
		if err != nil {
			return nil, true, err
		}
		fee := fees[*s.dealID]
		amount, _ := strconv.ParseFloat(fmt.Sprint(deal["opportunity"]), 64)
		amount -= fee.Credit // paid under the contract this one replaces
		won := strings.HasSuffix(fmt.Sprint(deal["stageId"]), ":WON")
		if won && !fee.Deferred || amount <= 0 {
			return nil, true, nil
		}
		out.ReportedAt = fee.SaidAt
		out.Amount, out.Currency, category = amount, currencyOf(deal), pipeline
		made, _ = deal["createdTime"].(string)
	}
	acc, err := payaccount.For(ctx, m.d.DB, category)
	if err == nil && acc != nil && classID != nil && out.Currency != "" && out.Currency != acc.Currency {
		out.Amount, out.Currency = 0, "" // the training centre's account shows without the amount
	}
	// A fee in another currency than the programme's account can't be sent to it: the student asks their consultant.
	if err != nil || acc == nil || (out.Currency != "" && out.Currency != acc.Currency) {
		return nil, err == nil, err
	}
	out.BankName, out.AccountNumber, out.AccountName, out.Currency = acc.Bank, acc.Number, acc.Holder, acc.Currency
	said := out.ReportedAt
	var fee *int // the first month's, as the class contract they signed names it
	err = m.d.DB.QueryRow(ctx, `select payment_reported_at, fee_amount from app.student_contracts where id = $1`, contractID).Scan(&out.ReportedAt, &fee)
	if out.ReportedAt == nil {
		out.ReportedAt = said // their consultant said it for them
	}
	if fee != nil {
		out.Amount = float64(*fee)
	}
	if err != nil {
		return out, false, err
	}
	if fee != nil && *fee == 0 { // a 100% discount: nothing to transfer
		return nil, true, nil
	}
	if out.Reference, err = paynote.Name(ctx, m.d.DB, s.id); err != nil {
		return nil, false, err
	}
	defer func() {
		if out.Note != "" {
			out.Reference = out.Note
		}
	}()
	if classID != nil && fee != nil { // the company's class contract has a number of its own (training.go), not the deal's
		var number string
		if err := m.d.DB.QueryRow(ctx, `select to_char(c.signed_at at time zone 'Asia/Ulaanbaatar', 'YYYY') || '/СТ-' || e.contract_no
			from app.student_contracts c join app.enrollments e on e.student_id = c.student_id and e.class_id = c.training_class_id
			where c.id = $1`, contractID).Scan(&number); err != nil {
			return nil, false, err
		}
		out.Note, err = paynote.With(ctx, m.d.DB, s.id, number)
		return out, true, err
	}
	if dealID == nil || made == "" {
		return out, true, nil
	}
	out.Note, err = paynote.For(ctx, m.d.DB, s.id, *dealID, made)
	return out, true, err
}

// currencyOf is a deal's currency, "" when it has none: its amount is then in the programme's own.
func currencyOf(deal map[string]any) string {
	c, _ := deal["currencyId"].(string)
	return c
}

// trainingFee fills in what the student's training centre deal says they owe: its amount, else the price of its class
// type. It returns the deal and when it was made, for the contract's number; nil when there is none to read, and the
// amount is then left out.
func (m *Module) trainingFee(ctx context.Context, s student, out *paymentOut) (*int64, string, error) {
	deal, err := m.trainingDeal(ctx, s)
	if err != nil {
		slog.ErrorContext(ctx, "contract: training payment", "student", s.id, "err", err)
		return nil, "", nil
	}
	if deal == nil {
		return nil, "", nil
	}
	if out.Amount, out.Currency, err = m.dealFee(ctx, deal); err != nil {
		return nil, "", err
	}
	id, _ := strconv.ParseInt(fmt.Sprint(deal["id"]), 10, 64)
	made, _ := deal["createdTime"].(string)
	return &id, made, nil
}

// dealFee is a training centre deal's amount, else the price of its class type.
func (m *Module) dealFee(ctx context.Context, deal map[string]any) (float64, string, error) {
	if amount, _ := strconv.ParseFloat(fmt.Sprint(deal["opportunity"]), 64); amount > 0 {
		return amount, currencyOf(deal), nil
	}
	return crm.DealFee(ctx, m.d.DB, bitrix.DealPipeline("academy", ""), deal)
}

// trainingDeal is the student's training centre deal, nil when they have none.
func (m *Module) trainingDeal(ctx context.Context, s student) (map[string]any, error) {
	if !m.d.Bitrix.Configured() || s.contactID == nil {
		return nil, nil
	}
	var id *int64
	if err := m.d.DB.QueryRow(ctx, `select coalesce(
		(select bitrix_deal_id from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active' limit 1),
		(select bitrix_deal_id from app.students where account_id = $1 and group_id = 'academy'))`, s.id).Scan(&id); err != nil || id == nil {
		return nil, err
	}
	deal, err := bitrix.ReadDeal(ctx, m.crm, *id)
	if err != nil {
		return nil, fmt.Errorf("training deal %d: %w", *id, err)
	}
	if fmt.Sprint(deal["contactId"]) != strconv.FormatInt(*s.contactID, 10) || fmt.Sprint(deal["categoryId"]) != strconv.Itoa(bitrix.DealPipeline("academy", "")) {
		return nil, nil
	}
	return deal, nil
}

// POST /v1/contract/payment-reported?classId=&scope=: the student says they made the transfer. The consultant hears
// of it as a message from the student in their chat (unread count, alert); confirming the payment stays with staff.
func (m *Module) paymentReported(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := auth.MustFrom(ctx)
	out, contractID, err := m.state(r)
	if err != nil {
		return err
	}
	if out.Payment == nil {
		return httpx.NewError(http.StatusConflict, "nothing_due", "There is no payment to report on this contract.")
	}
	if out.Payment.ReportedAt != nil {
		return httpx.OK(w, out)
	}
	conv, err := m.paymentChat(ctx, p.AccountID, out.ClassID != nil)
	if err != nil {
		return err
	}
	body := "Төлбөрөө шилжүүллээ"
	if out.Payment.Amount > 0 {
		body += fmt.Sprintf(": %.0f %s", out.Payment.Amount, out.Payment.Currency)
	}
	body += ". Гүйлгээний утга: " + out.Payment.Reference + ". Шалгаж баталгаажуулна уу."
	// The message first, with the contract as its key: if saving the time fails, a retry doesn't send it twice. A
	// student who says it again after accounting didn't find the money sends a new one.
	key, said := "payment-"+contractID, 0
	if err := m.d.DB.QueryRow(ctx, `select count(*) from app.audit_log where action = 'contract.payment_reported' and target = $1`, contractID).Scan(&said); err != nil {
		return err
	}
	if said > 0 {
		key += fmt.Sprintf("-%d", said+1)
	}
	if _, err := m.chat.Send(ctx, conv, p.AccountID, body, key); err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		// The accountants' list shows it as "said paid"; a class contract's payment is confirmed on the class roster.
		if out.ClassID == nil {
			var deal *int64
			if err := tx.QueryRow(ctx, `select bitrix_deal_id from app.student_contracts where id = $1`, contractID).Scan(&deal); err != nil {
				return err
			}
			if deal != nil {
				if err := crm.StudentSaysPaid(ctx, tx, *deal); err != nil {
					return err
				}
			}
		}
		if err := tx.QueryRow(ctx, `update app.student_contracts set payment_reported_at = coalesce(payment_reported_at, now())
			where id = $1 returning payment_reported_at`, contractID).Scan(&out.Payment.ReportedAt); err != nil {
			return err
		}
		return audit.Log(ctx, tx, p.AccountID, "contract.payment_reported", contractID, map[string]any{"classId": out.ClassID})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// paymentChat: the conversation of the program the contract is for (a student in two programs has two consultants),
// else their main one.
func (m *Module) paymentChat(ctx context.Context, studentID string, training bool) (string, error) {
	var program string
	err := m.d.DB.QueryRow(ctx, `select group_id from app.student_programs
		where student_id = $1 and status = 'active' and (group_id = 'academy') = $2 limit 1`, studentID, training).Scan(&program)
	if err != nil && !db.IsNoRows(err) {
		return "", err
	}
	return m.chat.ConversationFor(ctx, studentID, program)
}

// contractDeal: the student's own deal and its pipeline, once it is at the contract stage or past it; nil before that.
func (m *Module) contractDeal(ctx context.Context, s student) (map[string]any, int, error) {
	if s.dealID == nil || s.contactID == nil {
		return nil, 0, nil
	}
	// Our copy of the CRM is the record signing goes by: a move made on the dashboard is there before Bitrix24 has
	// it, and Bitrix24's own changes arrive within seconds. Where the copy is off or stale it asks Bitrix24 itself.
	deal, err := bitrix.ReadDeal(ctx, m.crm, *s.dealID)
	if err != nil {
		return nil, 0, err
	}
	if fmt.Sprint(deal["contactId"]) != strconv.FormatInt(*s.contactID, 10) {
		return nil, 0, nil
	}
	// Open at the contract stage or past it (bitrix.ContractOpen): staff sometimes move a deal past 4.1.
	category, _ := strconv.Atoi(fmt.Sprint(deal["categoryId"]))
	stages, err := bitrix.DealStagesFrom(ctx, m.crm, category)
	if err != nil {
		return nil, 0, err
	}
	at, err := stagemap.For(ctx, m.d.DB, category, stagemap.In(stages))
	if err != nil {
		return nil, 0, err
	}
	if !bitrix.ContractOpen(at.Contract, stages, fmt.Sprint(deal["stageId"])) {
		return nil, 0, nil
	}
	return deal, category, nil
}

package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix/demo"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/agencyprice"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/payaccount"
)

type bankCRM interface {
	BankFees(context.Context, int64, int64) ([]bitrix.Fee, error)
	ApplyBankFee(context.Context, bitrix.Fee, string, string) error
}

const bankJob = "finance.bank.advance"
const advanceJob = "finance.demo.advance"

type TrainingActivation interface {
	OnContractCompleted(context.Context, pgx.Tx, string, string, time.Time, string) error
	// OnClassInvoicePaid: an invoice was confirmed. It does nothing unless it was for a training class.
	OnClassInvoicePaid(ctx context.Context, tx pgx.Tx, invoiceID string, at time.Time) error
	// OnClassInvoiceVoided: a payment in the books was voided. The same: only a training class's invoice matters.
	OnClassInvoiceVoided(ctx context.Context, tx pgx.Tx, ledger int64) error
}

func demoPortal(d *deps.Deps) *demo.Portal {
	c := d.Config
	if !c.BitrixDemo || c.QPay.Mode != "mock" || (c.Env != "dev" && c.Env != "test") {
		return nil
	}
	p, _ := d.Bitrix.Transport().(*demo.Portal)
	return p
}

func (m *Module) refreshPayments(w http.ResponseWriter, r *http.Request) error {
	student := auth.MustFrom(r.Context()).AccountID
	if err := m.syncStudentFees(r.Context(), student); err != nil {
		return err
	}
	return m.studentInvoices(w, r)
}

func (m *Module) syncStudentFees(ctx context.Context, student string) error {
	if p := demoPortal(m.d); p != nil || m.d.Config.QPay.Mode == "bank" {
		err := m.inTx(ctx, func(tx pgx.Tx) error {
			due, err := eligible(ctx, tx, p, student, m.feed)
			if err != nil {
				return err
			}
			for _, f := range due {
				if err := ensureInvoice(ctx, tx, student, "", f, m.d.Config.QPay); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func eligible(ctx context.Context, tx pgx.Tx, p *demo.Portal, student string, feed ContractFeed) ([]bitrix.Fee, error) {
	var contact int64
	var deals []int64
	err := tx.QueryRow(ctx, `select bitrix_contact_id,array(
 select s.bitrix_deal_id where s.bitrix_deal_id>0
 union select bitrix_deal_id from app.student_programs where student_id=s.account_id and status='active' and bitrix_deal_id>0)
 from app.students s where account_id=$1 and bitrix_contact_id>0 for update`, student).Scan(&contact, &deals)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []bitrix.Fee
	for _, deal := range deals {
		var fees []bitrix.Fee
		if p != nil {
			prices, err := agencyprice.For(ctx, tx, deal)
			if err != nil {
				return nil, err
			}
			note, err := feeNote(ctx, tx, deal)
			if err != nil {
				return nil, err
			}
			fees = p.Fees(deal, contact, prices, note)
		} else {
			crm, ok := feed.(bankCRM)
			if !ok {
				return nil, errors.New("bank CRM unavailable")
			}
			fees, err = crm.BankFees(ctx, deal, contact)
			if err != nil {
				return nil, err
			}
		}
		due, err := eligibleDeal(ctx, tx, fees, student)
		if err != nil {
			return nil, err
		}
		all = append(all, due...)
	}
	return all, nil
}

// feeNote is the deal's fee note (crm/fee_state.go), empty without one.
func feeNote(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, deal int64) (note bitrix.FeeNote, err error) {
	err = q.QueryRow(ctx, `select value from app.crm_extras where entity_type_id = 2 and item_id = $1 and key = 'fee'`, deal).Scan(&note)
	if errors.Is(err, pgx.ErrNoRows) {
		return note, nil
	}
	return note, err
}

func eligibleDeal(ctx context.Context, tx pgx.Tx, due []bitrix.Fee, student string) ([]bitrix.Fee, error) {
	var err error
	for i, f := range due {
		switch f.Stage {
		case "C5:PREPAYMENT_INVOICE", "C7:EXECUTING":
			var ok bool
			// The finalized deal holds the total: the price less its own discount or the deal's, whichever is larger
			// (crm/contract_fee.go). Contracts made before 25 Dec 2026 took D4's from the deal and Mongolia's from the
			// price. One made before the price changed keeps the price it was made with (app.contract_price_changes).
			err = tx.QueryRow(ctx, `select exists(select 1 from (
  select price,discount from app.contract_prices where category_id=$1 and fee_type::text=$2
  union select price,discount from app.contract_price_changes where category_id=$1 and fee_type::text=$2) p
 cross join lateral (select coalesce(nullif($4,'')::numeric,0) as deal) d
 where $3 in (round(p.price*(100-greatest(p.discount,d.deal))/100,2), p.price*(100-case when $1::int=5 then d.deal else p.discount end)/100))`, f.Category, f.Option, f.Amount, f.Discount).Scan(&ok)
			if err != nil || !ok {
				return nil, err
			}
		case "C3:UC_OQQN2T":
			err = tx.QueryRow(ctx, `select min(class_id::text) from app.enrollments where student_id=$1 and status='pending'
 and contract_signed_at is not null and paid_at is null having count(*)=1`, student).Scan(&due[i].Class)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
		}
	}
	return due, nil
}

// A stale QR cannot settle after the owner, amount, contract or stage changes.
func (m *Module) prepareProgress(ctx context.Context, tx pgx.Tx, id string, at time.Time) (*int64, error) {
	var f *bitrix.Fee
	var student string
	err := tx.QueryRow(ctx, `select journey,student_id::text from app.qpay_invoices where id=$1`, id).Scan(&f, &student)
	if err != nil || f == nil {
		return nil, err
	}
	p := demoPortal(m.d)
	if p == nil && m.d.Config.QPay.Mode != "bank" {
		return nil, httpx.ErrNotFound
	}
	due, err := eligible(ctx, tx, p, student, m.feed)
	if err != nil {
		return nil, err
	}
	if f.Category == 9 && p != nil && p.AwaitingContract(f.Deal) {
		return nil, conflict("contract_pending", "Confirm the contract before recording the bank receipt")
	}
	if !slices.ContainsFunc(due, func(x bitrix.Fee) bool { return bitrix.SameFee(*f, x) }) {
		return nil, conflict("stale_fee", "fee has changed")
	}
	if f.Class != "" {
		// Follow training's student -> class -> enrollment lock order.
		if _, err = tx.Exec(ctx, `select id from app.course_classes where id=$1 for update`, f.Class); err != nil {
			return nil, err
		}
		var signed time.Time
		err = tx.QueryRow(ctx, `update app.enrollments set paid_at=$3 where student_id=$1 and class_id=$2 and status='pending' and paid_at is null and contract_signed_at is not null returning contract_signed_at`, student, f.Class, at).Scan(&signed)
		if err != nil {
			return nil, err
		}
		if err = m.training.OnContractCompleted(ctx, tx, student, f.Class, signed, student); err != nil {
			return nil, err
		}
		var active bool
		if err = tx.QueryRow(ctx, `select status='active' from app.enrollments where student_id=$1 and class_id=$2`, student, f.Class).Scan(&active); err != nil {
			return nil, err
		}
		if !active {
			return nil, conflict("class_unavailable", "class cannot be activated")
		}
	}
	job := advanceJob
	if m.d.Config.QPay.Mode == "bank" {
		job = bankJob
	}
	return &f.Deal, jobs.EnqueueTx(ctx, tx, job, id)
}

func (m *Module) advance(ctx context.Context, raw json.RawMessage) error {
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return err
	}
	p := demoPortal(m.d)
	if p == nil {
		return errors.New("demo portal unavailable")
	}
	var f bitrix.Fee
	var paid time.Time
	err := m.d.DB.QueryRow(ctx, `select i.journey,i.paid_at from app.qpay_invoices i join app.students s on s.account_id=i.student_id
 where i.id=$1 and i.mode='mock' and i.paid_at is not null and i.journey->>'Contact'=s.bitrix_contact_id::text and (i.journey->>'Deal'=s.bitrix_deal_id::text or exists(select 1 from app.student_programs sp
 where sp.student_id=s.account_id and sp.status='active' and sp.bitrix_deal_id::text=i.journey->>'Deal'))`, id).Scan(&f, &paid)
	if err != nil {
		return err
	}
	branch := "mn"
	if f.Category == 9 {
		branch = "kr"
	}
	prices, err := agencyprice.For(ctx, m.d.DB, f.Deal)
	if err != nil {
		return err
	}
	note, err := feeNote(ctx, m.d.DB, f.Deal)
	if err != nil {
		return err
	}
	day := paid.In(Zone(branch)).Format(time.DateOnly)
	if err = p.ApplyFee(f, day, prices, note); err != nil {
		return err
	}
	m.d.Bitrix.Invalidate("")
	if s, ok := m.feed.(interface {
		SettleFee(ctx context.Context, deal int64, day string) error
	}); ok && f.Entity == 2 {
		return s.SettleFee(ctx, f.Deal, day)
	}
	return nil
}

func (m *Module) registerFeeSync() {
	m.d.Jobs.Handle(bankJob, m.advanceBank)
	for kind, mode := range map[string]string{jobs.KindDemoFeeSync: "mock", jobs.KindBankFeeSync: "bank"} {
		m.d.Jobs.Handle(kind, func(ctx context.Context, raw json.RawMessage) error {
			var student string
			if err := json.Unmarshal(raw, &student); err != nil {
				return err
			}
			if m.d.Config.QPay.Mode != mode {
				return errors.New("billing mode inactive")
			}
			return m.syncStudentFees(ctx, student)
		})
	}
}

// bankTransfer is a deal pipeline's account (app.payment_accounts), nil when it has none in that currency.
func bankTransfer(ctx context.Context, tx pgx.Tx, category int, currency string) (*config.Transfer, error) {
	acc, err := payaccount.For(ctx, tx, category)
	if err != nil || acc == nil || acc.Currency != currency {
		return nil, err
	}
	return &config.Transfer{Bank: acc.Bank, Beneficiary: acc.Holder, Account: acc.Number}, nil
}

func ensureInvoice(ctx context.Context, tx pgx.Tx, student, actor string, f bitrix.Fee, q config.QPay) error {
	issuer := actor
	if issuer == "" {
		issuer = student
	}
	source := fmt.Sprintf("%d/%d/%d", f.Entity, f.Item, f.Contact)
	if f.Entity == 2 {
		// An invoice still unpaid follows the deal's contract: its amount can change before the money comes.
		tag, err := tx.Exec(ctx, `update app.qpay_invoices set journey=$4::jsonb, amount=$5
 where mode=$1 and student_id=$2 and journey->>'Entity'='2' and journey->>'Deal'=$3::bigint::text and paid_at is null`, q.Mode, student, f.Deal, f, f.Amount)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
		note, err := feeNote(ctx, tx, f.Deal)
		if err != nil {
			return err
		}
		if note.Credit > 0 { // the difference after changing schools, beside the first contract's paid invoice
			source += fmt.Sprintf("/%.0f/%d", note.Credit, f.Amount)
		}
	} else {
		// The agency fee is one per contract, while its record is copied from the school to the visa. An invoice that is
		// still unpaid follows the record and the package staff chose.
		tag, err := tx.Exec(ctx, `update app.qpay_invoices set journey=case when paid_at is null then $5::jsonb else journey end,
 amount=case when paid_at is null then $6 else amount end
 where mode=$1 and student_id=$2 and journey->>'Entity'=$3::int::text and journey->>'Deal'=$4::bigint::text`, q.Mode, student, f.Entity, f.Deal, f, f.Amount)
		if err != nil || tag.RowsAffected() > 0 {
			return err
		}
	}
	ref := "AUTO-" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(source)).String()
	id := uuid.NewString()
	currency := "MNT"
	var transfer *config.Transfer
	if f.Category == 9 {
		currency = "KRW"
		transfer = &config.Transfer{Bank: "Туршилтын банк", Beneficiary: "Eduline DEMO", Account: "DEMO-KRW-ONLY"}
	}
	if q.Mode == "bank" {
		var err error
		if transfer, err = bankTransfer(ctx, tx, f.Category, currency); err != nil {
			return err
		}
		if transfer == nil {
			return errors.New("missing bank destination")
		}
	}
	res, err := tx.Exec(ctx, `insert into app.qpay_invoices(id,mode,student_id,issued_by,reference,amount,description,provider_id,callback_key,qr,links,journey,currency,transfer)
 values($1,$12,$2,$11,$3,$4,$5,$6,$7,'','[]',$8,$9,$10) on conflict(mode,reference) do nothing`, id, student, ref, f.Amount, f.Label, q.Mode+"-"+id, uuid.NewString(), f, currency, transfer, issuer, q.Mode)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 1 {
		// Only the winning insert sends a notification, including on a retry after it was read.
		if _, err := tx.Exec(ctx, `insert into app.notifications(account_id,source,title,body,data,push_status)
    values ($1,'admin','Төлбөрийн нэхэмжлэх',$2,jsonb_build_object('route','/payments','invoiceId',$3::text),'skipped')`,
			student, fmt.Sprintf("%s · %d %s", f.Label, f.Amount, currency), id); err != nil {
			return err
		}

		if err = audit.Log(ctx, tx, actor, "finance.journey.issue", "qpay:"+id, map[string]any{"reference": ref, "amount": f.Amount}); err != nil {
			return err
		}
	}
	return nil
}

// MockFeeStage limits the send hook to the local portal and chargeable journeys.
func MockFeeStage(d *deps.Deps, et int, stage string) bool {
	if stage == "" || demoPortal(d) == nil {
		return false
	}
	switch et {
	case 2:
		switch stage {
		case "C3:UC_OQQN2T", "C5:PREPARATION", "C5:PREPAYMENT_INVOICE", "C7:PREPAYMENT_INVOICE", "C7:EXECUTING", "C9:EXECUTING", "C9:PREPAYMENT_INVOICE":
			return true
		}
	case 1042:
		return stage == "DT1042_21:PREPARATION"
	case 1046:
		return stage == "DT1046_25:UC_1NFBPZ" || stage == "DT1046_31:PREPARATION"
	}
	return false
}

// IssueStageFee runs after the demo CRM accepts the stage move. It only bills the
// student linked to this exact record. Student refresh can recover a missed sync.
func IssueStageFee(ctx context.Context, d *deps.Deps, actor string, et int, item, contact int64) error {
	p := demoPortal(d)
	if p == nil || contact <= 0 {
		return nil
	}
	return pgx.BeginFunc(ctx, d.DB, func(tx pgx.Tx) error {
		var student string
		err := tx.QueryRow(ctx, `select s.account_id::text from app.students s join app.accounts a on a.id=s.account_id
 where s.bitrix_contact_id=$1 and a.deleted_at is null and ($2::int<>2 or s.bitrix_deal_id=$3 or exists(select 1 from app.student_programs sp
 where sp.student_id=s.account_id and sp.status='active' and sp.bitrix_deal_id=$3)) for update of s`, contact, et, item).Scan(&student)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		due, err := eligible(ctx, tx, p, student, nil)
		if err != nil {
			return err
		}
		for _, f := range due {
			if f.Entity == et && f.Item == item {
				return ensureInvoice(ctx, tx, student, actor, f, d.Config.QPay)
			}
		}
		return nil
	})
}

func (m *Module) advanceBank(ctx context.Context, raw json.RawMessage) error {
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return err
	}
	crm, ok := m.feed.(bankCRM)
	if !ok || m.d.Config.QPay.Mode != "bank" {
		return errors.New("bank billing inactive")
	}
	var f bitrix.Fee
	var day, actor string
	var done bool
	err := m.d.DB.QueryRow(ctx, `select i.journey,i.progressed_at is not null,p.created_by::text,
 to_char(i.paid_at at time zone (case when i.currency='KRW' then 'Asia/Seoul' else 'Asia/Ulaanbaatar' end),'YYYY-MM-DD')
 from app.qpay_invoices i join app.fin_payments p on p.id=i.ledger_id join app.students s on s.account_id=i.student_id
 where i.id=$1 and i.mode='bank' and i.journey is not null and p.voided_at is null and p.method='bank'
 and i.journey->>'Contact'=s.bitrix_contact_id::text and (i.journey->>'Deal'=s.bitrix_deal_id::text or exists(select 1 from app.student_programs sp where sp.student_id=s.account_id and sp.status='active' and sp.bitrix_deal_id::text=i.journey->>'Deal'))`, id).Scan(&f, &done, &actor, &day)
	if err != nil || done {
		return err
	}
	if err = crm.ApplyBankFee(ctx, f, day, actor); err != nil {
		return err
	}
	return m.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.qpay_invoices set progressed_at=now() where id=$1 and progressed_at is null`, id)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return audit.Log(ctx, tx, actor, "finance.bank.advance", "invoice:"+id, map[string]any{"deal": f.Deal})
	})
}

// A retry never creates cash. Serialize enqueue requests on the invoice.
func (m *Module) retryProgress(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := accessFrom(ctx)
	if m.d.Config.QPay.Mode != "bank" {
		return httpx.ErrNotFound
	}
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		var branch, id string
		err := tx.QueryRow(ctx, `select p.branch,i.id::text from app.qpay_invoices i join app.fin_payments p on p.id=i.ledger_id where i.id::text=$1 and i.mode='bank' and p.voided_at is null and i.journey is not null and i.progressed_at is null for update of i`, chi.URLParam(r, "id")).Scan(&branch, &id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if !a.keepsBooks(branch) {
			return httpx.ErrForbidden
		}
		var running bool
		if err = tx.QueryRow(ctx, `select exists(select 1 from app.jobs where kind=$1 and payload=to_jsonb($2::text) and done_at is null and failed_at is null)`, bankJob, id).Scan(&running); err != nil || running {
			return err
		}
		if err = jobs.EnqueueTx(ctx, tx, bankJob, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.bank.retry", "invoice:"+id, nil)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

package finance

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/paynote"
)

type invoice struct {
	ProgressPending bool    `json:"progressPending,omitempty"`
	ContractPending bool    `json:"contractPending,omitempty"`
	DueOn           string  `json:"dueOn,omitempty"`
	Overdue         bool    `json:"overdue,omitempty"`
	LedgerID        *int64  `json:"ledgerId,omitempty"`
	DealID          *int64  `json:"dealId,omitempty"`
	BookedOn        *string `json:"bookedOn,omitempty"`
	Voided          bool    `json:"voided,omitempty"`
	MockReceipt     string  `json:"mockReceipt,omitempty"`

	Currency    string           `json:"currency"`
	Transfer    *config.Transfer `json:"transfer,omitempty"`
	ID          string           `json:"id"`
	Reference   string           `json:"reference"`
	Description string           `json:"description"`
	Amount      int64            `json:"amount"`
	Created     time.Time        `json:"createdAt"`
	Paid        *time.Time       `json:"paidAt"`
	Payment     *string          `json:"paymentId"`
	Email       string           `json:"email,omitempty"`
	QR          string           `json:"qr,omitempty"`
	Links       []bank           `json:"links,omitempty"`
}

func (m *Module) studentInvoices(w http.ResponseWriter, r *http.Request) error {
	return m.invoices(w, r, auth.MustFrom(r.Context()).AccountID)
}

func (m *Module) staffInvoices(w http.ResponseWriter, r *http.Request) error {
	if a := accessFrom(r.Context()); !a.keepsBooks("mn") && !a.keepsBooks("kr") && !a.Director {
		return httpx.ErrForbidden
	}
	return m.invoices(w, r, "")
}

func (m *Module) invoices(w http.ResponseWriter, r *http.Request, owner string) error {
	mode := m.d.Config.QPay.Mode
	if mode == "" {
		mode = "off"
	}
	a := accessFrom(r.Context())
	rows, err := m.d.DB.Query(r.Context(), `select i.mode='bank' and i.journey is not null and i.paid_at is not null and i.progressed_at is null and p.voided_at is null,i.currency,i.id::text,reference,description,amount,i.created_at,paid_at,provider_payment,i.transfer,
 case when $2='' then i.ledger_id end,
 (i.journey->>'Deal')::bigint,
 case when $2='' then to_char(p.paid_on,'YYYY-MM-DD') end,
 p.voided_at is not null,
 case when $2='' then coalesce(a.email,'') else '' end,
 case when not $3 and $2<>'' and paid_at is null and transfer is null then case when i.mode='mock' then callback_key::text else qr end else '' end,
 case when not $3 and $2<>'' and paid_at is null then links else '[]'::jsonb end,
 coalesce((select fields->>'createdTime' from app.crm_records where entity_type_id=2 and id=(i.journey->>'Deal')::bigint),'')
 from app.qpay_invoices i join app.accounts a on a.id=i.student_id left join lateral (select paid_on,voided_at from app.fin_payments where id=i.ledger_id) p on true
 where mode=$1 and (($2='' and ((i.currency='MNT' and $4) or (i.currency='KRW' and $5))) or (i.student_id::text=$2 and not `+classSettledSQL+`))
 order by (paid_at is null) desc,coalesce(paid_at,i.created_at) desc`, mode, owner, r.URL.Query().Get("summary") == "1", a.keepsBooks("mn") || a.Director, a.keepsBooks("kr") || a.Director)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []invoice{}
	type dealOf struct {
		id   int64
		made string
	}
	deals := map[int]dealOf{} // by place in out: bank transfers for a contract, whose note has its number
	for rows.Next() {
		var v invoice
		var made string
		if err := rows.Scan(&v.ProgressPending, &v.Currency, &v.ID, &v.Reference, &v.Description, &v.Amount, &v.Created, &v.Paid, &v.Payment, &v.Transfer, &v.LedgerID, &v.DealID, &v.BookedOn, &v.Voided, &v.Email, &v.QR, &v.Links, &made); err != nil {
			return err
		}
		if mode == "mock" && v.Currency == "KRW" && v.Paid == nil && v.DealID != nil {
			p := demoPortal(m.d)
			v.ContractPending = p == nil || p.AwaitingContract(*v.DealID)
		}
		if owner != "" {
			if v.DealID != nil && v.Transfer != nil && mode == "bank" {
				deals[len(out)] = dealOf{*v.DealID, made}
			}
			v.DealID = nil
		}
		if mode == "mock" && v.QR != "" {
			v.QR, err = mockQR(m.d.Config.QPay.MockAddr, v.QR)
			if err != nil {
				return err
			}
		}
		// A test-only window for exercising overdue filters. No live deadline or penalty.
		if mode == "mock" && v.Paid == nil {
			loc := Zone("mn")
			if mode == "mock" && v.Currency == "KRW" {
				loc = Zone("kr")
			}
			v.DueOn = v.Created.In(loc).AddDate(0, 0, 7).Format(time.DateOnly)
			v.Overdue = m.now().In(loc).Format(time.DateOnly) > v.DueOn
		}
		if mode == "mock" && v.Currency == "MNT" && v.Paid != nil && !v.Voided {
			v.MockReceipt = "DEMO-" + v.ID
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// The app shows an invoice's reference as what to write in the transfer.
	for i, d := range deals {
		note, err := paynote.For(r.Context(), m.d.DB, owner, d.id, d.made)
		if err != nil {
			return err
		}
		if note != "" {
			out[i].Reference = note
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	var proofs []transferProof
	if (mode == "bank" || mode == "mock") && r.URL.Query().Get("summary") != "1" && (owner != "" || a.keepsBooks("kr")) {
		proofs, err = m.proofs(r.Context(), owner)
		if err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"proofs": proofs, "mode": mode, "invoices": out, "transferEnabled": mode == "bank" || m.d.Config.QPay.Transfer != nil})
}

var refPattern = regexp.MustCompile(`^[A-Z0-9_-]{1,48}$`)
var gatewayError = httpx.NewError(502, "qpay_unavailable", "QPay verification unavailable")

func (m *Module) issue(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.keepsBooks("mn") {
		return httpx.ErrForbidden
	}
	q := m.d.Config.QPay
	if q.Mode == "" || q.Mode == "off" {
		return httpx.ErrNotFound
	}
	var in struct {
		Method, Email, Reference, Description string
		Amount                                int64
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if q.Mode == "bank" && in.Method != "bank" {
		return httpx.BadRequest("bank transfer required")
	}
	if in.Method != "qpay" && in.Method != "" && (in.Method != "bank" || (q.Mode != "bank" && q.Transfer == nil)) {
		return httpx.BadRequest("unsupported payment method")
	}
	in.Reference = strings.ToUpper(strings.TrimSpace(in.Reference))
	in.Description = strings.TrimSpace(in.Description)
	in.Email = strings.TrimSpace(in.Email)
	if strings.HasPrefix(in.Reference, "AUTO-") || in.Amount < 1 || in.Amount > 999999999999 || !refPattern.MatchString(in.Reference) ||
		in.Description == "" || len([]rune(in.Description)) > 150 || in.Email == "" {
		return httpx.BadRequest("invalid invoice details")
	}
	ctx := r.Context()
	var student string
	if err := m.d.DB.QueryRow(ctx, `select min(id::text) from app.accounts
 where kind='student' and deleted_at is null and lower(email)=lower($1) having count(*)=1`, in.Email).Scan(&student); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.BadRequest("one active student account required")
		}
		return err
	}
	id, key := uuid.NewString(), uuid.NewString()
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		transfer := q.Transfer
		if q.Mode == "bank" {
			var group, applyFrom string
			err := tx.QueryRow(ctx, `select coalesce(group_id, ''), coalesce(apply_from, '') from app.students where account_id = $1`, student).Scan(&group, &applyFrom)
			if err != nil {
				return err
			}
			if transfer, err = bankTransfer(ctx, tx, bitrix.DealPipeline(group, applyFrom), "MNT"); err != nil {
				return err
			}
			if transfer == nil {
				return httpx.BadRequest("the student's programme has no MNT account")
			}
		}
		// Reserve the business reference before contacting QPay. Concurrent retries wait here.
		result, err := tx.Exec(ctx, `insert into app.qpay_invoices(id,mode,student_id,issued_by,reference,amount,description,provider_id,callback_key,qr,links,transfer)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9,'','[]',case when $10 then $11::jsonb end) on conflict(mode,reference) do nothing`,
			id, q.Mode, student, a.AccountID, in.Reference, in.Amount, in.Description, id, key, in.Method == "bank", transfer)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 0 {
			return httpx.NewError(409, "duplicate_reference", "invoice already exists")
		}
		if in.Method == "bank" {
			if _, err = tx.Exec(ctx, `insert into app.notifications(account_id,source,title,body,data,push_status)
 values($1,'admin','Төлбөрийн нэхэмжлэх',$2,jsonb_build_object('route','/payments','invoiceId',$3::text),'skipped')`, student, in.Description, id); err != nil {
				return err
			}
			return audit.Log(ctx, tx, a.AccountID, "finance.bank.issue", "invoice:"+id, map[string]any{"amount": in.Amount, "reference": in.Reference})
		}
		payment, err := provider(q).create(ctx, id, key, in.Amount)
		if err != nil {
			return gatewayError
		}
		if _, err = tx.Exec(ctx, `update app.qpay_invoices set provider_id=$2,qr=$3,links=$4 where id=$1`, id, payment.ID, payment.QR, payment.Links); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.qpay.issue", "qpay:"+id, map[string]any{"amount": in.Amount, "mode": q.Mode, "reference": in.Reference})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, 201, map[string]string{"id": id})
}

func (m *Module) simulate(w http.ResponseWriter, r *http.Request) error {
	if m.d.Config.QPay.Mode != "mock" || (m.d.Config.Env != "dev" && m.d.Config.Env != "test") {
		return httpx.ErrNotFound
	}
	return m.confirm(w, r, chi.URLParam(r, "id"), auth.MustFrom(r.Context()).AccountID)
}

// QPayCallback only triggers a server-side lookup. Never use a caller's payment status.
func (m *Module) QPayCallback(w http.ResponseWriter, r *http.Request) error {
	mode := m.d.Config.QPay.Mode
	if mode != "live" && mode != "sandbox" {
		return httpx.ErrNotFound
	}
	return m.confirm(w, r, chi.URLParam(r, "key"), "")
}

func (m *Module) confirm(w http.ResponseWriter, r *http.Request, key, owner string) error {
	if err := m.settle(r, key, owner); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"paid": true})
}

func (m *Module) settle(r *http.Request, key, owner string) error {
	ctx := r.Context()
	q := m.d.Config.QPay
	if _, err := uuid.Parse(key); err != nil {
		return httpx.ErrNotFound
	}
	return m.inTx(ctx, func(tx pgx.Tx) error {
		var id, providerID, issuer, description, ref string
		var amount int64
		var paid bool
		err := tx.QueryRow(ctx, `select id::text,provider_id,issued_by::text,description,reference,amount,paid_at is not null
 from app.qpay_invoices where currency='MNT' and transfer is null and mode=$1 and (($3='' and callback_key::text=$2) or (student_id::text=$3 and id::text=$2)) for update`,
			q.Mode, key, owner).Scan(&id, &providerID, &issuer, &description, &ref, &amount, &paid)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil || paid {
			return err
		}
		var result checkResult
		if q.Mode == "mock" {
			result = checkResult{Count: 1, Rows: []receipt{{
				ID: json.Number(strconv.FormatInt(m.now().UnixNano(), 10)), Status: "PAID",
				Amount: json.Number(strconv.FormatInt(amount, 10)), Currency: "MNT",
				Date: m.now().Format(time.RFC3339),
			}}}
		} else {
			result, err = provider(q).check(ctx, providerID)
			if err != nil {
				return gatewayError
			}
		}
		payment, at, err := result.verified(amount)
		if err != nil {
			return err
		}
		if q.Mode != "live" {
			if q.Mode == "mock" {
				payment = "mock-" + payment
			}
			description = "[" + strings.ToUpper(q.Mode) + "] " + description
		}
		deal, err := m.prepareProgress(ctx, tx, id, at)
		if err != nil {
			return err
		}
		ledger, err := recordPayment(r, tx, issuer, paymentIn{BitrixDealID: deal,
			Branch: "mn", Direction: "in", Kind: "fee", Amount: float64(amount),
			Currency: "MNT", Method: "qpay", PaidOn: at.In(Zone("mn")).Format(time.DateOnly),
			Description: description, Reference: payment, Note: ref,
		}, nil, nil)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `update app.qpay_invoices set provider_payment=$2,paid_at=$3,ledger_id=$4,qr='',links='[]' where id=$1`,
			id, payment, at, ledger); err != nil {
			return err
		}
		if err := m.training.OnClassInvoicePaid(ctx, tx, id, at); err != nil {
			return err
		}
		if err := notifySettlement(r, tx, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, owner, "finance.qpay.settle", "qpay:"+id, map[string]any{"ledger": ledger, "mode": q.Mode})
	})
}

func (result checkResult) verified(amount int64) (string, time.Time, error) {
	if result.Count != 1 || len(result.Rows) != 1 {
		return "", time.Time{}, gatewayError
	}
	p := result.Rows[0]
	at, err := time.Parse(time.RFC3339, p.Date)
	whole, fraction, _ := strings.Cut(p.Amount.String(), ".")
	if err != nil || p.ID.String() == "" || p.Status != "PAID" || p.Currency != "MNT" || whole != strconv.FormatInt(amount, 10) || strings.Trim(fraction, "0") != "" {
		return "", time.Time{}, gatewayError
	}
	return p.ID.String(), at, nil
}

// bankReceipt accepts only a statement entry matched by the responsible branch.
func (m *Module) bankReceipt(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.keepsBooks("mn") && !a.keepsBooks("kr") {
		return httpx.ErrForbidden
	}
	var in struct {
		Transaction, PaidOn string
		Amount              int64
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Transaction = strings.ToUpper(strings.TrimSpace(in.Transaction))
	if !refPattern.MatchString(in.Transaction) {
		return httpx.BadRequest("invalid statement date or transaction")
	}
	ctx := r.Context()
	id := chi.URLParam(r, "id")
	mode := m.d.Config.QPay.Mode
	payment := "bank-" + in.Transaction
	conflict := httpx.NewError(409, "duplicate_deposit", "deposit already allocated")
	err := m.inTx(ctx, func(tx pgx.Tx) error {
		var description, ref, previous, currency, providerID string
		var hasQR bool
		var amount int64
		var created time.Time
		var paid *time.Time
		err := tx.QueryRow(ctx, `select currency,description,reference,amount,created_at,paid_at,coalesce(provider_payment,''),provider_id,transfer is null from app.qpay_invoices
 where mode=$1 and id::text=$2 for update`, mode, id).Scan(&currency, &description, &ref, &amount, &created, &paid, &previous, &providerID, &hasQR)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		branch := "mn"
		if currency == "KRW" {
			branch = "kr"
		}
		if !a.keepsBooks(branch) {
			return httpx.ErrForbidden
		}
		at, err := time.ParseInLocation(time.DateOnly, in.PaidOn, Zone(branch))
		if err != nil || at.After(m.now()) {
			return httpx.BadRequest("invalid deposit date")
		}
		if amount != in.Amount || in.PaidOn < created.In(Zone(branch)).Format(time.DateOnly) {
			return httpx.BadRequest("deposit does not match invoice")
		}
		if paid != nil {
			if previous == payment && paid.Equal(at) {
				return nil
			}
			return conflict
		}
		// A QR can still be open on a phone. Serialize both settlement paths
		// and require an explicit empty provider result before bank matching.
		if hasQR && mode != "mock" {
			result, err := provider(m.d.Config.QPay).check(ctx, providerID)
			if err != nil || result.Count < 0 || result.Rows == nil {
				return gatewayError
			}
			if result.Count != 0 || len(result.Rows) != 0 {
				return httpx.NewError(409, "qpay_activity", "Review existing QPay activity before matching a bank deposit")
			}
		}
		if mode != "live" && mode != "bank" {
			description = "[" + strings.ToUpper(mode) + "] " + description
		}
		deal, err := m.prepareProgress(ctx, tx, id, at)
		if err != nil {
			return err
		}
		ledger, err := recordPayment(r, tx, a.AccountID, paymentIn{BitrixDealID: deal, Branch: branch, Direction: "in", Kind: "fee", Amount: float64(amount), Currency: currency, Method: "bank", PaidOn: in.PaidOn, Description: description, Reference: payment, Note: ref}, nil, nil)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `update app.qpay_invoices set provider_payment=$2,paid_at=$3,ledger_id=$4,qr='',links='[]' where id=$1`, id, payment, at, ledger); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return conflict
			}
			return err
		}
		if err := m.training.OnClassInvoicePaid(ctx, tx, id, at); err != nil {
			return err
		}
		if err := notifySettlement(r, tx, id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, a.AccountID, "finance.bank.confirm", "invoice:"+id, map[string]any{"ledger": ledger, "mode": mode})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"paid": true})
}

// Called under the invoice lock only on the unpaid to paid transition.
func notifySettlement(r *http.Request, tx pgx.Tx, id string) error {
	_, err := tx.Exec(r.Context(), `insert into app.notifications(account_id,source,title,body,data,push_status)
 select student_id,'app','Төлбөр баталгаажлаа',description||' · '||amount||' '||currency,
 jsonb_build_object('route','/payments','invoiceId',id),'skipped'
 from app.qpay_invoices where id=$1 and mode in ('mock','bank')`, id)
	if err != nil {
		return err
	}
	// Use the conversation's own deal to avoid alerting a student's other program.
	_, err = tx.Exec(r.Context(), `insert into app.notifications(account_id,source,title,body,data,push_status)
 select c.consultant_id,'chat','Төлбөр баталгаажлаа',case when i.mode='mock' then 'Туршилт · ' else '' end||i.description||' · '||i.amount||' '||i.currency,
 jsonb_build_object('conversationId',c.id,'invoiceId',i.id),'skipped'
 from app.qpay_invoices i join app.students s on s.account_id=i.student_id
 join app.conversations c on c.student_id=s.account_id
 where i.id=$1 and i.mode in ('mock','bank') and c.consultant_id is not null
 and (i.journey->>'Deal')::bigint=coalesce(
 (select sp.bitrix_deal_id from app.student_programs sp where sp.student_id=s.account_id and sp.group_id=c.program and sp.status='active'),
 c.routing_deal_id,case when c.program=coalesce(s.group_id,'') then s.bitrix_deal_id end)`, id)
	return err
}

// Changing the method retires the previous QR. Only one method can settle an invoice.
func (m *Module) mockMethod(w http.ResponseWriter, r *http.Request) error {
	q := m.d.Config.QPay
	if q.Mode != "mock" || q.Transfer == nil {
		return httpx.ErrNotFound
	}
	var in struct{ Method string }
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Method != "bank" && in.Method != "qpay" {
		return httpx.BadRequest("invalid method")
	}
	student, id := auth.MustFrom(r.Context()).AccountID, chi.URLParam(r, "id")
	err := m.inTx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `update app.qpay_invoices set transfer=case when $3 then $4::jsonb else null end,
 callback_key=case when (transfer is not null)=$3 then callback_key else gen_random_uuid() end
 where mode='mock' and student_id=$1 and id::text=$2 and currency='MNT' and journey is not null and paid_at is null`, student, id, in.Method == "bank", q.Transfer)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(r.Context(), tx, student, "finance.mock.method", "invoice:"+id, in)
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, in)
}

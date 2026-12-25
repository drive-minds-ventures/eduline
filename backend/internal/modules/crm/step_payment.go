package crm

// How to pay a "pay" step after the contract (spa_steps.go). Two kinds:
//
//   - Eduline's own agency fee: the amount follows from the fee type on the record (bitrix.AgencyDue), the account is
//     the programme's (app.payment_accounts), the one the contract prints.
//   - The school's tuition or dormitory fee: only the school's invoice says how much and where to, so the app shows
//     the deadline and takes the receipt.
//
// The student sends the receipt as a line of their document box (PayStage.ReceiptLine, modules/documents). When staff
// accept the file it goes into the record's own receipt field, whose Bitrix24 trigger moves the student on.

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/payaccount"
)

var errNoStorage = httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be saved right now. Try again.")

const (
	payEduline = "eduline"
	paySchool  = "school"
)

// ReceiptCode is the receipt line of a step whose record has no receipt field in Bitrix24.
const ReceiptCode = "RECEIPT"

// PayStage is a stage at which the student pays.
type PayStage struct {
	To           string   // payEduline | paySchool
	Receipt      string   // the record's receipt file field, or ReceiptCode
	ReceiptLabel string   // the line in the document box
	Deadlines    []string // date fields, the first filled one counts
	Category     int      // payEduline: the deal pipeline whose account takes it
}

var payStages = map[string]PayStage{
	"DT1042_19:UC_SA20MK": {To: paySchool, Receipt: "UF_CRM_9_1787827741481", ReceiptLabel: "Сургалтын төлбөр төлсөн баримт",
		Deadlines: []string{"UF_CRM_9_1789396642927"}},
	"DT1042_19:UC_C8L9ZE": {To: paySchool, Receipt: "UF_CRM_9_DORM_RECEIPT", ReceiptLabel: "Дотуур байрны төлбөр төлсөн баримт",
		Deadlines: []string{"UF_CRM_9_DORM_DEADLINE", "UF_CRM_9_1789396658065"}},
	"DT1042_21:PREPARATION": {To: payEduline, Receipt: ReceiptCode, ReceiptLabel: "Зуучлалын төлбөр төлсөн баримт", Category: bitrix.PipelineLanguage},
	"DT1046_25:UC_N5RWDO":   {To: paySchool, Receipt: "UF_CRM_11_1792013666372", ReceiptLabel: "Сургалтын төлбөр төлсөн баримт"},
	"DT1046_31:PREPARATION": {To: payEduline, Receipt: ReceiptCode, ReceiptLabel: "Зуучлалын төлбөр төлсөн баримт", Category: bitrix.PipelineDegreeMN},
	"DT1050_35:NEW":         {To: paySchool, Receipt: ReceiptCode, ReceiptLabel: "Сургалтын төлбөр төлсөн баримт"},
}

// Invoiced: Eduline's fees come as invoices in the app (QPAY_MODE bank, or mock on the demo portal), which say how to
// pay and take the proof themselves.
func Invoiced(c config.Config) bool {
	return c.BitrixDemo && c.QPay.Mode == "mock" || c.QPay.Mode == "bank"
}

// AgencyFields: the fields bitrix.AgencyDue reads, by smart process.
func AgencyFields(et int) []string {
	switch et {
	case bitrix.SPADegreeMN:
		return []string{"UF_CRM_11_1792017834774", "UF_CRM_11_1792015603677", "UF_CRM_11_1792015589588"}
	case bitrix.SPALanguage:
		return []string{"UF_CRM_9_1790883872247", "UF_CRM_9_1787908663068"}
	}
	return nil
}

// payFields: what stepPaymentOf reads from a record.
func payFields(et int) []string {
	out := AgencyFields(et)
	for stage, s := range payStages {
		if strings.HasPrefix(stage, fmt.Sprintf("DT%d_", et)) {
			out = append(out, s.Deadlines...)
		}
	}
	return out
}

// receiptFields: the receipt fields of a smart process's payments.
func receiptFields(et int) []string {
	var out []string
	for _, stage := range slices.Sorted(maps.Keys(payStages)) {
		if s := payStages[stage]; s.Receipt != ReceiptCode && strings.HasPrefix(stage, fmt.Sprintf("DT%d_", et)) {
			out = append(out, s.Receipt)
		}
	}
	return out
}

// paidDates: the payment deadlines of a record that need no reminder, because the receipt is on the record or the
// student has sent it and staff are checking it.
func (m *Module) paidDates(ctx context.Context, studentID string, et int, id int64, it item) (map[string]bool, error) {
	out := map[string]bool{}
	for stage, s := range payStages {
		if len(s.Deadlines) == 0 || !strings.HasPrefix(stage, fmt.Sprintf("DT%d_", et)) {
			continue
		}
		paid := !bxEmpty(it[s.Receipt])
		if !paid {
			if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.student_documents
				where student_id = $1 and requirement = $2 and status = 'uploaded' and deleted_at is null)`, studentID, s.ReceiptLine(et, id)).Scan(&paid); err != nil {
				return nil, err
			}
		}
		for _, d := range s.Deadlines {
			out[d] = paid
		}
	}
	return out, nil
}

// ReceiptGroup is the document box's receipt line of a record.
type ReceiptGroup struct {
	Stage string // the stage it belongs to
	PayStage
	Due bool // the student pays at it now
}

// Receipts: the receipt lines a record at this stage has, for every pay step of its pipeline. Due is false for a step
// that isn't now, and for an agency fee that is free, paid, not chosen by staff yet, or invoiced.
func Receipts(c config.Config, stage string, fields map[string]any) []ReceiptGroup {
	pipeline, _, _ := strings.Cut(stage, ":")
	var out []ReceiptGroup
	for _, id := range slices.Sorted(maps.Keys(payStages)) {
		if !strings.HasPrefix(id, pipeline+":") {
			continue
		}
		s := payStages[id]
		due := id == stage
		if due && s.To == payEduline {
			_, amount := bitrix.AgencyDue(stage, fields)
			due = amount > 0 && !Invoiced(c)
		}
		out = append(out, ReceiptGroup{Stage: id, PayStage: s, Due: due})
	}
	return out
}

// Ours: the money comes to Eduline.
func (s PayStage) Ours() bool { return s.To == payEduline }

// ReceiptLine is the id of the step's line in the document box.
func (s PayStage) ReceiptLine(et int, id int64) string {
	return fmt.Sprintf("%d:%d:%s", et, id, s.Receipt)
}

// stepPayment is a "pay" step as the app shows it.
type stepPayment struct {
	To            string `json:"to"`
	Amount        int64  `json:"amount,omitempty"`
	Currency      string `json:"currency,omitempty"`
	BankName      string `json:"bankName,omitempty"`
	AccountNumber string `json:"accountNumber,omitempty"`
	AccountName   string `json:"accountName,omitempty"`
	Note          string `json:"note,omitempty"`
	Deadline      string `json:"deadline,omitempty"`
	Receipt       string `json:"receipt"`
	category      int
}

func stepPaymentOf(stage string, id int64, it item) *stepPayment {
	s, ok := payStages[stage]
	if !ok {
		return nil
	}
	et, _, _ := strings.Cut(strings.TrimPrefix(stage, "DT"), "_")
	n, _ := strconv.Atoi(et)
	p := &stepPayment{To: s.To, Receipt: s.ReceiptLine(n, id), category: s.Category}
	if s.To == payEduline {
		_, p.Amount = bitrix.AgencyDue(stage, it)
	}
	seen := bitrix.Filter(bitrix.EntitySPA, it, bitrix.AudienceStudent)
	for _, code := range s.Deadlines {
		if d := dateValue.FindStringSubmatch(str(first(seen[code]))); d != nil {
			p.Deadline = d[1]
			break
		}
	}
	return p
}

// finishPayments adds the account and the note to Eduline's own fees. Where invoices are made for them (QPAY_MODE bank,
// or mock on the demo portal) the invoice says all that, so the step leaves it out.
func (m *Module) finishPayments(ctx context.Context, studentID string, dealID *int64, found spaFound) error {
	for i := range found.items {
		p := found.items[i].payment
		if p == nil || p.To != payEduline {
			continue
		}
		if Invoiced(m.d.Config) {
			found.items[i].payment = nil
			continue
		}
		acc, err := payaccount.For(ctx, m.d.DB, p.category)
		if err != nil {
			return err
		}
		if acc == nil || acc.Currency != "MNT" { // the agency fees are in tögrög
			continue
		}
		p.Currency, p.BankName, p.AccountNumber, p.AccountName = acc.Currency, acc.Bank, acc.Number, acc.Holder
		if dealID == nil {
			continue
		}
		if p.Note, err = PaymentNote(ctx, m.d.DB, studentID, *dealID, found.dealMade); err != nil {
			return err
		}
	}
	return nil
}

// PaymentNote is what to write in the transfer's description: "bat@example.com 2026/12345 Бат Болд". The account's e-mail
// comes first, because accounting matches transfers by it and banks cut long descriptions; then what the contract asks
// for, the year and the contract's number and the student's name. created is the deal's createdTime. "" when the number isn't known.
func PaymentNote(ctx context.Context, q *pgxpool.Pool, studentID string, dealID int64, created string) (string, error) {
	rows, err := q.Query(ctx, contractCodesSQL, []int64{dealID})
	if err != nil {
		return "", err
	}
	var number string
	for rows.Next() {
		var id, onBitrix int64
		var code, docNo, year, madeYear string
		var oursNewer bool
		if err := rows.Scan(&id, &code, &oursNewer, &onBitrix, &docNo, &year, &madeYear); err != nil {
			rows.Close()
			return "", err
		}
		if code != "" && oursNewer {
			number = madeYear + "/" + code
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if number == "" {
		if !dateValue.MatchString(created) {
			return "", nil
		}
		// A deal our app made has another number in Bitrix24, whose contract prints it; none until Bitrix24 has the deal.
		var onBitrix *int64
		if err := q.QueryRow(ctx, `select case when exists (select 1 from app.crm_ids where entity_type_id = 2 and own_id = $1)
			then (select bitrix_id from app.crm_ids where entity_type_id = 2 and own_id = $1) else $1::bigint end`, dealID).Scan(&onBitrix); err != nil {
			return "", err
		}
		if onBitrix == nil {
			return "", nil
		}
		number = fmt.Sprintf("%s/%d", created[:4], *onBitrix)
	}
	return NoteWith(ctx, q, studentID, number)
}

// NoteWith is the PaymentNote of a contract whose number the caller knows.
func NoteWith(ctx context.Context, q *pgxpool.Pool, studentID, number string) (string, error) {
	var email, name string
	if err := q.QueryRow(ctx, `select coalesce(a.email, a.phone, ''), concat_ws(' ', nullif(trim(s.last_name), ''), nullif(trim(s.first_name), ''))
		from app.students s join app.accounts a on a.id = s.account_id where s.account_id = $1`, studentID).Scan(&email, &name); err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSpace(email+" "+number) + " " + name), nil
}

// DealFee is the price table's fee for a deal (app.contract_prices), 0 when the deal doesn't say which price or has a
// discount the table doesn't know.
func DealFee(ctx context.Context, q *pgxpool.Pool, category int, deal map[string]any) (amount float64, currency string, err error) {
	if d, _ := strconv.ParseFloat(jsString(deal[fDiscount]), 64); d > 0 {
		return 0, "", nil
	}
	rules, err := priceRules(ctx, q, category)
	if err != nil {
		return 0, "", err
	}
	fee := feeFor(category, deal, rules)
	for _, r := range fee.Rows {
		amount += r.amount()
	}
	return amount, fee.Currency, nil
}

/* ───────────── the Korean number ───────────── */

// appNotice is something the student should know that is not a step of their journey.
type appNotice struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// numberFeeStages: a Korean number is being connected and its fee isn't paid. Filling the fee in marks it paid
// (triggers 163, 151), so there is no amount to show before that.
var numberFeeStages = map[string]bool{"DT1042_47:NEW": true, "DT1046_37:NEW": true}

var numberFeeNotice = appNotice{Key: "kr_number_fee", Title: "Солонгос дугаарын төлбөр",
	Text: "Солонгос утасны дугаар холбох төлбөр төлөгдөөгүй байна. Дүн, төлөх аргыг зөвлөхөөсөө асуугаарай."}

/* ───────────── the receipt ───────────── */

var recordLine = regexp.MustCompile(`^(\d+):(\d+):(UF_[A-Z0-9_]+)$`)

// receiptToRecord puts a receipt staff are accepting into the record's receipt field, as if they had uploaded it there.
// Any other paper, and a record this person may not change or that has its receipt, are left alone.
func (m *Module) receiptToRecord(ctx context.Context, studentID string, contact int64, docID string) error {
	var requirement, key, filename string
	err := m.d.DB.QueryRow(ctx, `select requirement, object_key, filename from app.student_documents
		where id::text = $1 and student_id = $2 and status = 'uploaded' and deleted_at is null`, docID, studentID).Scan(&requirement, &key, &filename)
	if db.IsNoRows(err) {
		return nil // the caller answers for a file that isn't there
	}
	if err != nil {
		return err
	}
	line := recordLine.FindStringSubmatch(requirement)
	if line == nil {
		return nil
	}
	et, _ := strconv.Atoi(line[1])
	id, _ := strconv.ParseInt(line[2], 10, 64)
	field := line[3]
	isReceipt := false
	for stage, s := range payStages {
		isReceipt = isReceipt || s.Receipt == field && strings.HasPrefix(stage, "DT"+line[1]+"_")
	}
	if !isReceipt {
		return nil
	}
	it, ref, err := m.ownItem(ctx, et, id)
	if err != nil {
		return err
	}
	if num(it["contactId"]) != contact || !CanEdit(personaFrom(ctx), ref) || !isEmpty(first(it[field]), "") {
		return nil
	}
	data, err := m.d.Storage.Get(ctx, key, maxCRMFile)
	if err != nil {
		slog.WarnContext(ctx, "crm: receipt unreadable", "document", docID, "err", err)
		return errNoStorage
	}
	_, _, err = m.putRecordFile(ctx, m.portalNow(ctx, false).Portal, et, id, field, cleanFileName(filename), http.DetectContentType(data), data)
	return err
}

package crm

// A student's agency fee (зуучлалын төлбөр) as the app shows it. The contracts ask for it earlier than the visa step
// that used to: bitrix/agency.go says when and how much, agencyprice by which day. The student may be in the middle of
// something else by then (the visa's papers, the school's tuition), so it takes the step over only when the step asks
// nothing of them; otherwise it shows beside it as a notice. The day to pay by is in their key dates either way, which
// is what app builds up to 1.4 show.

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/agencyprice"
)

// AgencyFee is what a student owes, on the one record that carries it.
type AgencyFee struct {
	EntityTypeID int
	ItemID       int64
	Option       string
	Amount       int64
	Deadline     string   // YYYY-MM-DD, "" when it isn't known
	receipts     []string // the receipt lines of all the contract's records: the fee moves from the school's to the visa's
}

// agencyFeeOf: records are the student's items of one smart process, by id. nil when nothing is due.
func agencyFeeOf(ctx context.Context, q *pgxpool.Pool, et int, dealID *int64, dealMade any, records map[int64]map[string]any) (*AgencyFee, error) {
	var deal int64
	if dealID != nil {
		deal = *dealID
	}
	mine := bitrix.AgencyMine(records, deal, dealMade)
	if len(mine) == 0 {
		return nil, nil
	}
	prices, err := agencyprice.For(ctx, q, deal)
	if err != nil {
		return nil, err
	}
	lead := bitrix.AgencyLead(mine, prices)
	if lead == 0 {
		return nil, nil
	}
	f := &AgencyFee{EntityTypeID: et, ItemID: lead}
	f.Option, f.Amount = bitrix.AgencyDue(str(mine[lead]["stageId"]), mine[lead], prices)
	for id := range mine {
		f.receipts = append(f.receipts, agencyPay[et].ReceiptLine(et, id))
	}
	f.Deadline, err = agencyprice.Deadline(ctx, q, et, slices.Collect(maps.Keys(mine)))
	return f, err
}

type batcher interface {
	Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error)
}

// AgencyFees are what this contact's records say is due, by the record that carries it.
func AgencyFees(ctx context.Context, q *pgxpool.Pool, bx batcher, contactID int64, dealID *int64) ([]AgencyFee, error) {
	cmds := map[string]bitrix.Cmd{}
	for _, et := range []int{bitrix.SPALanguage, bitrix.SPADegreeMN} {
		cmds[fmt.Sprint(et)] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": et,
			"filter": map[string]any{"contactId": contactID}, "select": append([]string{"id", "stageId", "contactId", "parentId2", "createdTime"}, AgencyFields(et)...), "useOriginalUfNames": "Y"}}
	}
	if dealID != nil {
		cmds["deal"] = bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2,
			"filter": map[string]any{"@id": []int64{*dealID}, "contactId": contactID}, "select": []string{"id", "createdTime"}, "useOriginalUfNames": "Y"}}
	}
	res, err := bx.Batch(ctx, cmds)
	if err != nil {
		return nil, err
	}
	var made any
	if deals := decodeItems(res.Results["deal"], "items"); len(deals) > 0 {
		made = deals[0]["createdTime"]
	}
	var out []AgencyFee
	for _, et := range []int{bitrix.SPALanguage, bitrix.SPADegreeMN} {
		if msg := res.Errors[fmt.Sprint(et)]; msg != "" {
			slog.ErrorContext(ctx, "crm: agency fee", "entityTypeId", et, "contact", contactID, "err", msg)
			continue
		}
		records := map[int64]map[string]any{}
		for _, it := range decodeItems(res.Results[fmt.Sprint(et)], "items") {
			if num(it["contactId"]) == contactID {
				records[num(it["id"])] = it
			}
		}
		f, err := agencyFeeOf(ctx, q, et, dealID, made, records)
		if err != nil {
			return nil, err
		}
		if f != nil {
			out = append(out, *f)
		}
	}
	return out, nil
}

const agencyStep = "Зуучлалын төлбөр төлөх"

// showAgencyFee puts the fee on the item that carries it.
func showAgencyFee(it *spaItem, f *AgencyFee) {
	s := agencyPay[it.et]
	it.payment = &stepPayment{To: payEduline, Receipt: s.ReceiptLine(it.et, it.id), Amount: f.Amount, Deadline: f.Deadline, category: s.Category}
	if it.place.Action == pay && payStages[it.stage].To == payEduline {
		return // the visa's own payment stage says so itself
	}
	if it.place.Action != "" || it.place.WaitingOn == WaitYou {
		it.payment.beside = true
		return
	}
	label := agencyStep
	if it.place.Outcome == OutcomeAccepted {
		label = it.place.Label + ": зуучлалын төлбөр төлөх"
	}
	it.place.SPAStep = you(label, pay)
}

// agencyNotice is the fee beside a step that is about something else.
func agencyNotice(p stepPayment, invoiced bool) appNotice {
	text := "Дүн: " + thousands(p.Amount) + "₮."
	if p.Deadline != "" {
		text += " Төлөх хугацаа: " + strings.ReplaceAll(p.Deadline, "-", ".") + "."
	}
	switch {
	case invoiced:
		text += " Нэхэмжлэх нь Төлбөр хэсэгт байна."
	case p.AccountNumber != "":
		text += fmt.Sprintf(" Данс: %s %s, %s.", p.BankName, p.AccountNumber, p.AccountName)
		if p.Note != "" {
			text += " Гүйлгээний утга: " + p.Note + "."
		}
	default:
		text += " Дансаа зөвлөхөөсөө асуугаарай."
	}
	return appNotice{Key: "agency_fee", Title: agencyStep, Text: text}
}

func thousands(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// agencyKeyDates: the last day to pay it, among the student's key dates.
func (m *Module) agencyKeyDates(ctx context.Context, studentID string, contactID int64, dealID *int64, now time.Time) ([]keyDate, error) {
	fees, err := AgencyFees(ctx, m.d.DB, m.copy, contactID, dealID)
	if err != nil {
		return nil, err
	}
	today, _ := time.Parse(time.DateOnly, now.Format(time.DateOnly))
	var out []keyDate
	for _, f := range fees {
		day, err := time.Parse(time.DateOnly, f.Deadline)
		if err != nil {
			continue
		}
		var sent bool // the receipt is in, and staff are checking it: shown, but not reminded of
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.student_documents
			where student_id = $1 and requirement = any($2) and status = 'uploaded' and deleted_at is null)`, studentID, f.receipts).Scan(&sent); err != nil {
			return nil, err
		}
		out = append(out, keyDate{paid: sent, Kind: "payment", Label: agencyStep + " (" + thousands(f.Amount) + "₮)", Date: f.Deadline, Days: int(day.Sub(today).Hours() / 24), Deadline: true})
	}
	return out, nil
}

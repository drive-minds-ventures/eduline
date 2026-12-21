package crm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Smart invoices (entity type 31), step 5 of the sync plan. Bitrix24's robots make one when a record reaches these
// stages, each guarded by its own "invoice made" flag, which the robot sets right after:
//
//	555  C3:UC_OQQN2T           ТӨЛБӨР НЭХЭМЖЛЭХ (academy)      "Create using source" from the deal; UF_CRM_AUTO_INVOICE_RAN != stage
//	263  C5:PREPAYMENT_INVOICE  4.2 ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ (D4)   the same, only when the fee was added (UF_CRM_1795349329275 = Y)
//	351  C7:EXECUTING           4.2 ХУРААМЖ ТӨЛӨХ (D2 MN)      the same
//	479  1042 DT1042_21:PREPARATION  2.3 ЗУУЧЛАЛЫН ХӨЛС         "Create CRM item" (contact and company only); UF_CRM_9_MEDIATION_INV_RAN != Y
//
// (Read from the 17 Dec export; the conditions are the robots' IfElseBranch "mixedcondition".) With CRM_INVOICES on, a
// dashboard move to one of those stages makes the invoice here and sends the move with the flag set, so the robot
// skips it. Bitrix24 needs no change for this. "Create using source" links the invoice to the deal and copies the
// deal's contact, company, responsible person and product rows; we do the same, with the rows the deal has in Bitrix24
// when the invoice is sent (the fee rows go before it on the same queue). Robot 479's product rows on the 1042 item
// stay with the robot: they have no guard and are replaced on every run.

// fInvoiceRan: the deal's "invoice made" flag robots 263, 351 and 555 check (the stage it was made at).
const fInvoiceRan = "UF_CRM_AUTO_INVOICE_RAN"

// fMediationInvoiceRan: robot 479's flag on the 1042 item ("Y").
const fMediationInvoiceRan = "UF_CRM_9_MEDIATION_INV_RAN"

// Smart invoices go to the invoice pipeline's first stage, as robot 479 puts them (ТӨЛБӨР БАТАЛГААЖУУЛАХ ХҮСЭЛТ).
const (
	invoiceCategory = 11
	invoiceStage    = "DT31_11:N"
)

// invoiceStages: per entity type, the stages whose robot makes an invoice.
var invoiceStages = map[int][]string{
	2:    {"C3:UC_OQQN2T", "C5:PREPAYMENT_INVOICE", "C7:EXECUTING"},
	1042: {"DT1042_21:PREPARATION"},
}

// invoiceStage: a move to this stage is one where a robot makes a smart invoice.
func invoiceStageOf(et int, stageID string) bool {
	for _, s := range invoiceStages[et] {
		if s == stageID {
			return true
		}
	}
	return false
}

// invoiceFlag is the flag and value the move carries so the robot skips its invoice.
func invoiceFlag(et int, stageID string) (string, any) {
	if et == 1042 {
		return fMediationInvoiceRan, "Y"
	}
	return fInvoiceRan, stageID
}

// needsInvoice: the robot would make an invoice on this move of the record (after's values are the record as the move
// leaves it). It doesn't when it already made one (its flag), or for a C5 deal whose fee wasn't added.
func needsInvoice(et int, after item, stageID string) bool {
	if !invoiceStageOf(et, stageID) {
		return false
	}
	flag, value := invoiceFlag(et, stageID)
	if jsString(after[flag]) == fmt.Sprint(value) {
		return false
	}
	if stageID == "C5:PREPAYMENT_INVOICE" && !yes(after[fFeeAddedD4]) {
		return false
	}
	return true
}

// yes reads a Bitrix24 yes/no field: "Y", "1", 1 or true.
func yes(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		s := strings.TrimSpace(strings.ToUpper(x))
		return s == "Y" || s == "1" || s == "TRUE"
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	}
	return false
}

// makesInvoice: this move is one where we make the smart invoice, not the robot. At C3 robot 555's one flag also skips
// its product rows, contract document and e-mail, so the invoice is ours there only when those are ours too.
func (m *Module) makesInvoice(ctx context.Context, et int, it, after item, stageID string, madeContract, sendsEmails bool) bool {
	if str(it["stageId"]) == stageID || !needsInvoice(et, after, stageID) {
		return false
	}
	if et == 2 && stageID == "C3:UC_OQQN2T" && !(madeContract && sendsEmails) {
		return false
	}
	switch m.d.Config.CRMInvoices {
	case "all":
		return true
	case "test":
		return m.isTestStudent(ctx, it)
	}
	return false
}

// InvoiceRowsFrom, in a FieldNewItem spec: the record whose product rows the new invoice gets once it is made
// ({"ownerType": "D", "ownerId": deal}), as "Create using source" copies them.
const InvoiceRowsFrom = "copyRowsFrom"

// invoiceSpec is the invoice to make for this move, as a FieldNewItem value.
func invoiceSpec(et int, id int64, rec item) map[string]any {
	f := map[string]any{
		"categoryId": invoiceCategory,
		"stageId":    invoiceStage,
		"opened":     "Y",
		"contactId":  rec["contactId"],
		"companyId":  rec["companyId"],
	}
	spec := map[string]any{"entityTypeId": 31, "fields": f}
	if et == 2 {
		f["parentId2"] = id
		f["assignedById"] = rec["assignedById"]
		if c := str(rec["currencyId"]); c != "" {
			f["currencyId"] = c
		}
		spec[InvoiceRowsFrom] = map[string]any{"ownerType": "D", "ownerId": id}
	}
	return spec
}

// invoiceChange is the invoice as a change to send before the move (template: the move's change).
func invoiceChange(et int, id int64, rec item, template Unsent) Unsent {
	c := template
	c.Fields = map[string]any{FieldNewItem: invoiceSpec(et, id, rec)}
	c.Action = "invoice"
	c.Comment = ""
	c.Log = LogData{Title: str(rec["title"]), Changes: []Change{{Code: "NEW_ITEM", Label: "Нэхэмжлэх", After: str(rec["title"])}}, Via: template.Via}
	return c
}

// Caller makes a Bitrix24 call as someone (token "" = the webhook).
type Caller interface {
	CallAs(ctx context.Context, token, method string, params, out any) error
}

// rowFields: what a copied product row keeps (Bitrix24's answer has ids and owner fields the new owner can't take).
var rowFields = []string{"productId", "productName", "price", "priceExclusive", "priceNetto", "priceBrutto", "quantity",
	"discountTypeId", "discountRate", "discountSum", "taxRate", "taxIncluded", "measureCode", "measureName", "sort"}

// CopyProductRows gives a new invoice the product rows of the record it was made from (spec[InvoiceRowsFrom]), as
// Bitrix24's "Create using source" does. Rows replace what the invoice has, so doing it twice is harmless.
func CopyProductRows(ctx context.Context, bx Caller, token string, spec map[string]any, invoiceID int64) error {
	from, _ := spec[InvoiceRowsFrom].(map[string]any)
	if from == nil || invoiceID <= 0 {
		return nil
	}
	var got struct {
		ProductRows []map[string]any `json:"productRows"`
	}
	if err := bx.CallAs(ctx, token, "crm.item.productrow.list", map[string]any{
		"filter": map[string]any{"=ownerType": from["ownerType"], "=ownerId": from["ownerId"]}}, &got); err != nil {
		return err
	}
	if len(got.ProductRows) == 0 {
		return nil
	}
	rows := make([]map[string]any, 0, len(got.ProductRows))
	for _, r := range got.ProductRows {
		row := map[string]any{}
		for _, k := range rowFields {
			if v, ok := r[k]; ok && v != nil {
				row[k] = v
			}
		}
		rows = append(rows, row)
	}
	return bx.CallAs(ctx, token, "crm.item.productrow.set", map[string]any{"ownerType": "SI", "ownerId": invoiceID, "productRows": rows}, nil)
}

// makeInvoice makes the invoice now, straight in Bitrix24 (a move that isn't saved here first).
func (m *Module) makeInvoice(ctx context.Context, token string, et int, id int64, rec item) error {
	spec := invoiceSpec(et, id, rec)
	// A try a moment ago may have made it and then failed (the move refused, an answer lost): use that one.
	var found struct {
		Items []item `json:"items"`
	}
	fields, _ := spec["fields"].(map[string]any)
	if err := m.d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 31, "useOriginalUfNames": "Y",
		"select": []string{"id", "createdTime", "parentId2"}, "filter": map[string]any{
			"categoryId": invoiceCategory, "contactId": fields["contactId"], ">createdTime": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)},
	}, &found); err != nil {
		return err
	}
	for _, it := range found.Items {
		if num(it["parentId2"]) == num(fields["parentId2"]) {
			return nil // made already; the flag goes with the move
		}
	}
	var out struct {
		Item item `json:"item"`
	}
	if err := m.copy.CallAs(ctx, token, "crm.item.add", map[string]any{"entityTypeId": 31, "fields": spec["fields"], "useOriginalUfNames": "Y"}, &out); err != nil {
		return err
	}
	invoiceID := num(out.Item["id"])
	m.logAction(ctx, "invoice", 31, invoiceID, LogData{Title: str(rec["title"]), Changes: []Change{{Code: "SOURCE", Label: "Үүссэн", After: fmt.Sprintf("%d/%d", et, id)}}})
	m.Bump(31)
	if err := CopyProductRows(ctx, m.copy, token, spec, invoiceID); err != nil {
		// The invoice is there: the flag still goes with the move so the robot doesn't make a second one. Staff add
		// the rows by hand.
		logWarn(ctx, "crm: invoice product rows not copied", err)
	}
	return nil
}

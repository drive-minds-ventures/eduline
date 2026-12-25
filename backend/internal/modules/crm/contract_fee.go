package crm

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// Step 5 of the sync plan, the contract: at stage 4.1 Bitrix24's robots 349 (C7) and 413 (C9) put the registration
// fee on the deal as product rows, write the contract's school names and generate the contract. With CRM_CONTRACTS on,
// the dashboard does that itself before the move reaches Bitrix24 (plan: https://claude.ai/artifact/WXCyfwaH95MWdgiaDMezJQ).
// The fee comes from app.contract_prices (migration 00042), which portal admins keep.
//
// The academy (C3, СУРГАЛТ) is the same step at ТӨЛБӨР НЭХЭМЖЛЭХ: robot 555 puts the chosen class's monthly fee on
// the deal, generates the contract (template 63) and e-mails it. Its smart invoice stays the robot's.

// contractStages: the deal stage at which our app makes the contract in a robot's place (4.1 ГЭРЭЭ). The robot, the
// e-mails and the confirmation link hang on these stages, so they don't follow Settings → Stages; where a contract opens
// and what it needs first do (contractStageOf).
var contractStages = map[int]string{3: "C3:UC_OQQN2T", 5: "C5:PREPARATION", 7: "C7:PREPAYMENT_INVOICE", 9: "C9:EXECUTING"}

// contractStageOf: the pipeline's contract stage as the app goes by it (platform/stagemap), "" when it has none. The
// academy's, where nothing opens in the app, is always its invoice stage.
func (m *Module) contractStageOf(ctx context.Context, p *Portal, category int) (string, error) {
	if category == bitrix.PipelineCourse {
		return contractStages[category], nil
	}
	pipe := p.PipelineOf(2, category)
	if pipe == nil {
		return "", nil
	}
	at, err := stagemap.For(ctx, m.d.DB, category, func(id string) bool { return pipe.stage(id) != nil })
	return at.Contract, err
}

// contractStageID: stageID is a deal pipeline's contract stage.
func contractStageID(stageID string) bool {
	for _, s := range contractStages {
		if s == stageID {
			return true
		}
	}
	return false
}

// Deal fields the contract step reads and writes.
const (
	fProgram      = "UF_CRM_1785657202"    // Элсэн орох хөтөлбөр (717 Бакалавр, 719 Магистр, 723 Коллеж…)
	fFeeTypeMN    = "UF_CRM_1789377157591" // Д2 - Бүртгэлийн хураамжийн төрөл (C7)
	fFeeTypeKR    = "UF_CRM_1795152318460" // Бүртгэлийн хураамжийн төрөл KR (C9)
	fDiscount     = "UF_CRM_1795152770637" // Хөнгөлөлт % (Урамшуулал)
	fContractText = "UF_CRM_1795359989"    // Гэрээний сургуулиуд
	fFeeTypeD4    = "UF_CRM_1787840057199" // Бүртгэлийн хураамжийн төрөл (C5, ХЭЛНИЙ БЭЛТГЭЛ)
	fFeeAddedD4   = "UF_CRM_1795349329275" // Хураамж нэмэгдсэн (C5): robot 263 at 4.2 sends the deal back without it
	fClassType    = "UF_CRM_1791775656"    // Элсэж буй ангийн төрөл (C3, СУРГАЛТ): an element of list 69
)

// The KR fee type robot 413 sets from the amount and the discount.
const (
	feeTypePaid     = 2751 // Төлбөртэй
	feeTypeFree     = 2753 // Үнэгүй
	feeTypeDiscount = 2755 // Урамшуулал
)

// otherSchool: each slot list's "Бусад" option; the contract then names the school typed in the slot's name field.
var otherSchool = [5]string{"217", "1441", "335", "393", "451"}

// contractStage: a move of a deal to its pipeline's contract stage.
func contractStage(et int, it item, stageID string) bool {
	return et == 2 && stageID != "" && contractStages[int(num(it["categoryId"]))] == stageID
}

// makesContract: this move is one where the dashboard makes the contract, not the robot.
func (m *Module) makesContract(ctx context.Context, et int, it item, stageID string) bool {
	if !contractStage(et, it, stageID) || str(it["stageId"]) == stageID {
		return false
	}
	switch m.d.Config.CRMContracts {
	case "all":
		return true
	case "test":
		return m.isTestStudent(ctx, it)
	}
	return false
}

// priceRule is one row of app.contract_prices.
type priceRule struct {
	ID        int64
	Program   string
	SchoolIDs []int32
	FeeType   *int32
	ProductID int
	Price     float64
	Discount  float64
}

// feeRow is one product row on the deal.
type feeRow struct {
	ProductID int     `json:"productId"`
	Price     float64 `json:"price"`
	Discount  float64 `json:"discountRate"` // %
	School    string  `json:"-"`            // the chosen school it is for (C9)
}

func (r feeRow) amount() float64 { return math.Round(r.Price*(1-r.Discount/100)*100) / 100 }

// contractFee is what the contract step puts on the deal.
type contractFee struct {
	Rows     []feeRow
	Currency string
	Fields   map[string]any // written with the move
}

// priceRules are a pipeline's prices, a program's own price before the "any program" one: feeFor takes the first that fits.
func priceRules(ctx context.Context, q *pgxpool.Pool, category int) ([]priceRule, error) {
	rows, err := q.Query(ctx, `select id, program, school_ids, fee_type, product_id, price::float8, discount::float8
		from app.contract_prices where category_id = $1 order by program = '*', id`, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []priceRule
	for rows.Next() {
		var r priceRule
		if err := rows.Scan(&r.ID, &r.Program, &r.SchoolIDs, &r.FeeType, &r.ProductID, &r.Price, &r.Discount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// planContractFee works out the fee and the contract's school names for the deal as it will be at 4.1.
func (m *Module) planContractFee(ctx context.Context, p *Portal, deal item) (contractFee, error) {
	cat := int(num(deal["categoryId"]))
	rules, err := priceRules(ctx, m.d.DB, cat)
	if err != nil {
		return contractFee{}, err
	}
	fee := feeFor(cat, deal, rules)
	if cat == 7 || cat == 9 { // the language course's and the academy's contracts name no school
		fee.Fields[fContractText] = m.contractSchools(ctx, p, deal)
	}
	return fee, nil
}

// feeTypeField is the deal field whose option picks a fee-type price row.
var feeTypeField = map[int]string{3: fClassType, 5: fFeeTypeD4, 7: fFeeTypeMN}

// feeFor is robots 261, 349 and 413's fee, from the price table.
//   - C3: one row for the deal's class type (robot 555: the class's fee for a month).
//   - C5, C7: one row for the deal's fee type. C5's paid row takes the deal's discount %, and the deal gets robot
//     261's "fee added" flag.
//   - C9: one row per chosen school (slot order) that has a price for the deal's program. The first paid school costs
//     its price, every later paid school half. The deal's discount % applies to every row. The KR fee type follows
//     from the result.
func feeFor(cat int, deal item, rules []priceRule) contractFee {
	fee := contractFee{Fields: map[string]any{}}
	switch cat {
	case 3, 5, 7:
		fee.Currency = "MNT"
		t := jsString(first(deal[feeTypeField[cat]]))
		for _, r := range rules {
			if r.FeeType != nil && strconv.Itoa(int(*r.FeeType)) == t {
				row := feeRow{ProductID: r.ProductID, Price: r.Price, Discount: r.Discount}
				// Robot 261 takes the deal's own discount % (Урамшуулал) for the paid fee.
				if d, _ := strconv.ParseFloat(jsString(deal[fDiscount]), 64); cat == 5 && r.Price > 0 && d > 0 {
					row.Discount = d
				}
				fee.Rows = append(fee.Rows, row)
				break
			}
		}
		if cat == 5 {
			fee.Fields[fFeeAddedD4] = 1 // a yes/no field: Bitrix24 takes 1 (Cyberio, 19 Dec)
		}
	case 9:
		fee.Currency = "KRW"
		program := jsString(first(deal[fProgram]))
		discount, _ := strconv.ParseFloat(jsString(deal[fDiscount]), 64)
		used := map[int64]bool{}
		paid := 0
		for n, s := range wonSlots {
			school := jsString(first(deal[s.school]))
			if bxEmpty(school) || (n == 1 && school == noSecondSchool) {
				continue
			}
			id, err := strconv.ParseInt(school, 10, 32)
			if err != nil {
				continue
			}
			for _, r := range rules {
				if (r.Program != "*" && r.Program != program) || !slices.Contains(r.SchoolIDs, int32(id)) {
					continue
				}
				if used[r.ID] {
					break // the school is chosen twice: it pays once, not its "any program" price too
				}
				used[r.ID] = true
				row := feeRow{ProductID: r.ProductID, Price: r.Price, Discount: discount, School: school}
				if r.Price > 0 {
					if paid > 0 {
						row.Price = r.Price / 2
					}
					paid++
				}
				fee.Rows = append(fee.Rows, row)
				break
			}
		}
		total := 0.0
		for _, r := range fee.Rows {
			total += r.amount()
		}
		switch {
		case discount > 0:
			fee.Fields[fFeeTypeKR] = feeTypeDiscount
		case total > 0:
			fee.Fields[fFeeTypeKR] = feeTypePaid
		default:
			fee.Fields[fFeeTypeKR] = feeTypeFree
		}
	}
	return fee
}

// contractSchools is the contract's list of schools (robot 349 and 413's "Сонгосон сургууль гэрээ текст"): each
// chosen school's name, or the name typed for "Бусад"; "A болон B" for two, "A, B, C" for more.
func (m *Module) contractSchools(ctx context.Context, p *Portal, deal item) string {
	var names []string
	for n, s := range wonSlots {
		v := jsString(first(deal[s.school]))
		if bxEmpty(v) || (n == 1 && v == noSecondSchool) {
			continue
		}
		var name string
		if v == otherSchool[n] {
			name = strings.TrimSpace(jsString(deal[s.other]))
		} else {
			name = m.printable(ctx, p, s.school, v)
		}
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 2 {
		return names[0] + " болон " + names[1]
	}
	return strings.Join(names, ", ")
}

// FieldProductRows carries a deal's product rows in a change saved here first: crmsync sends them with
// crm.item.productrow.set, before the change after it.
const FieldProductRows = "productRows"

// productRows are the fee's rows as Bitrix24 takes them. A row's price is what the student pays, after the discount,
// with the list price as priceNetto and the discount as both a rate and a sum, as the robots' rows have them (e.g.
// 385000 / 770000 / 50% / 385000). Bitrix24 refuses a 100% discount without the sum.
func (f contractFee) productRows() []map[string]any {
	rows := make([]map[string]any, len(f.Rows))
	for i, r := range f.Rows {
		pays := r.amount()
		rows[i] = map[string]any{"price": pays, "priceExclusive": pays, "priceNetto": r.Price,
			"quantity": 1, "discountTypeId": 2, "discountRate": r.Discount, "discountSum": math.Round((r.Price-pays)*100) / 100}
		if r.ProductID > 0 {
			rows[i]["productId"] = r.ProductID
		} else {
			// Robot 555's last class has no product: Bitrix24 takes a row by name instead.
			rows[i]["productName"] = "Сургалтын төлбөр"
		}
	}
	return rows
}

// putContractFee replaces the deal's product rows with the fee's (robots: "Хуучин бүтээгдэхүүний мөрийг устгах",
// then one "Add product row" each). Bitrix24 works out the deal's amount from them.
func (m *Module) putContractFee(ctx context.Context, token string, dealID int64, fee contractFee) error {
	return m.copy.CallAs(ctx, token, "crm.item.productrow.set", map[string]any{"ownerType": "D", "ownerId": dealID, "productRows": fee.productRows()}, nil)
}

// prepareContract does our part of the contract step, before the move to 4.1 is saved: the fee and the contract PDF,
// with the fields that go with the move (fee type, school names, "made by app", the PDF's link) added to fields.
// Nothing of it waits on Bitrix24.
func (m *Module) prepareContract(ctx context.Context, p *Portal, deal item, fields map[string]any) (contractFee, error) {
	fee, err := m.planContractFee(ctx, p, deal)
	if err != nil {
		return fee, err
	}
	link, err := m.makeContractPDF(ctx, p, merged(deal, fee.Fields), fee, actualFrom(ctx).Email)
	if err != nil {
		return fee, err
	}
	fields["currencyId"] = fee.Currency
	for k, v := range fee.Fields {
		fields[k] = v
	}
	fields[fContractByApp], fields[fContractURL] = "Y", link
	return fee, nil
}

// priceMockSend mirrors the fee robots when the local portal has no contract PDF generator.
// Price only on submit, never when an option is edited on the previous stage.
func (m *Module) priceMockSend(ctx context.Context, before item, fields map[string]any, stage string, prepared *contractFee) error {
	if stage == "C3:UC_OQQN2T" {
		// An empty demo product list must not erase the finalized CRM invoice.
		deal := merged(before, fields)
		amount := deal["opportunity"]
		currency := str(deal["currencyId"])
		if prepared != nil && len(prepared.Rows) > 0 {
			amount, currency = prepared.total(), prepared.Currency
		}
		total, err := strconv.ParseFloat(str(amount), 64)
		if err != nil || total < 1 || total > 999999999999 || math.Trunc(total) != total || (currency != "" && currency != "MNT") {
			return httpx.BadRequest("Сургалтын нэхэмжлэхийн эцсийн дүнг төгрөгөөр оруулна уу.")
		}
		fields["opportunity"] = int64(total)
		fields["currencyId"] = "MNT"
		fields["UF_CRM_AUTO_INVOICE_RAN"] = stage
		return nil
	}
	cat := int(num(before["categoryId"]))
	if cat == 9 && !contractStage(2, before, stage) && str(before["stageId"]) == contractStages[9] {
		// Keep the finalized Seoul total, including an authorized accounting adjustment.
		return nil
	}
	if prepared == nil {
		rules, err := priceRules(ctx, m.d.DB, cat)
		if err != nil {
			return err
		}
		fee := feeFor(cat, merged(before, fields), rules)
		prepared = &fee
	}
	fields["currencyId"] = prepared.Currency
	fields["opportunity"] = prepared.total()
	for k, v := range prepared.Fields {
		fields[k] = v
	}
	if prepared.total() > 0 && contractStage(2, before, stage) {
		// The demo has no Bitrix automation. Robots 261/349 move a sent contract to 4.2.
		// Seoul still requires student confirmation, so leave its stage unchanged.
		switch cat {
		case 5:
			fields["stageId"] = "C5:PREPAYMENT_INVOICE"
		case 7:
			fields["stageId"] = "C7:EXECUTING"
		case 9:
			fields["UF_CRM_AUTO_INVOICE_RAN"] = stage
		}
	}
	return nil
}

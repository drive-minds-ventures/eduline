package finance

import "github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"

// VAT is the VAT inside a Mongolian price. Refunds (crm/refund_rules.go) and the income report go by it.
var VAT = orgset.Number(orgset.Def{Key: "refunds.vat_pct", Group: "refunds", Unit: "%", Max: 50, Managers: true,
	Label: orgset.Text{MN: "НӨАТ", EN: "VAT", KO: "부가가치세"},
	Hint: orgset.Text{MN: "Нягтлангаар баталгаажуулаагүй. Үнэд багтсан тул 10% бол дүнгийн 1/11 нь НӨАТ.",
		EN: "Not confirmed by an accountant. It is inside the price: at 10%, one eleventh of the amount."}}, 10)

package crm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/stagemap"
)

// A Seoul (C9) contract signed in the app is confirmed: the student read it, agreed and signed, which is what the button
// behind the e-mailed link asks for (confirm.go). Under 18 it counts once the parent has signed too. "Гэрээ баталгаажсан
// эсэх" becomes Тийм as it does from the link, and trigger 149 moves the deal to 4.2. The link stays for a student who
// doesn't use the app, and says "already confirmed" after this.

// KindContractSigned is queued with the signature that completes a contract (ContractSigned).
const KindContractSigned = "crm.contract.signed"

type contractSignedJob struct {
	ContractID string `json:"contractId"`
}

// confirmSigned is the KindContractSigned job. Safe to run twice: a confirmed deal, or one no longer at 4.1, is left as it is.
// Цуцалсан at 4.1 is an earlier contract's: declining moves the deal back to 3, and a move back to 4.1 made
// in Bitrix24 doesn't clear the answer.
func (m *Module) confirmSigned(ctx context.Context, payload json.RawMessage) error {
	var in contractSignedJob
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	var dealID int64
	var signedAt time.Time
	var parent bool
	err := m.d.DB.QueryRow(ctx, `select coalesce(c.bitrix_deal_id, 0), coalesce(g.signed_at, c.signed_at), g.id is not null
		from app.student_contracts c left join app.guardian_contract_signatures g on g.contract_id = c.id
		where c.id = $1 and c.voided_at is null and c.training_class_id is null`, in.ContractID).Scan(&dealID, &signedAt, &parent)
	if db.IsNoRows(err) || (err == nil && dealID == 0) {
		return nil // voided since, or the account is gone
	}
	if err != nil {
		return err
	}
	deal, err := m.confirmDeal(ctx, dealID)
	if err != nil {
		return err
	}
	if deal == nil || num(deal[fConfirmStatus]) == confirmYes {
		return nil
	}
	if at, err := stagemap.IsContract(ctx, m.d.DB, str(deal["stageId"])); err != nil || !at || int(num(deal["categoryId"])) != bitrix.PipelineDegreeKR {
		return err
	}
	who := "Оюутан"
	if parent {
		who = "Оюутан, эцэг эх хоёулаа"
	}
	note := "✅ " + who + " гэрээгээ Eduline аппаар уншиж, гарын үсэг зурж баталгаажууллаа: " +
		signedAt.In(confirmZone).Format("2006-01-02 15:04") + " (Asia/Seoul)."
	return m.tellBitrix(ctx, deal, map[string]any{fConfirmStatus: confirmYes, fConfirmedAt: signedAt.In(confirmZone).Format(time.DateOnly)}, note, "contract.confirmed")
}

// dealContactName is the student's name as the deal's contract prints it, "" when it can't be read.
func (m *Module) dealContactName(ctx context.Context, dealID int64) string {
	deal, _, err := m.pageItem(ctx, 2, dealID)
	if err != nil || num(deal["contactId"]) == 0 {
		return ""
	}
	contact, _, err := m.formContact(ctx, num(deal["contactId"]))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(str(contact["LAST_NAME"])+" "+str(contact["NAME"])), " ")
}

// sameName: the same words in any order and case ("Бат Болд", "болд БАТ"). The app checks a typed name the same way
// (features/contract/name.ts).
func sameName(a, b string) bool {
	words := func(s string) []string {
		w := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" \t\n.,-", r) })
		slices.Sort(w)
		return w
	}
	return slices.Equal(words(a), words(b))
}

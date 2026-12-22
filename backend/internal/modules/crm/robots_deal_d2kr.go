package crm

// Deals, C9 ҮНДСЭН АНГИ (kr): D2 degree sales via Seoul (D2 Korea team), priced in won. The contract stage (contract,
// product rows, a document, webhooks) and won (CRM_WON_ITEMS) stay with Bitrix24.

import (
	"slices"
	"strconv"
)

// C9 deal fields and their options.
const (
	fC9Confirmed = "UF_CRM_1795160621745" // Гэрээ баталгаажсан эсэх
	c9ConfirmYes = 2757                   // Гэрээ баталгаажсан: Тийм
)

// c9Won: every C9 stage that runs here first prices the deal in won.
func c9Won(x *robot) error { return x.Set("currency-krw", map[string]any{fDealCurrency: "KRW"}) }

// dealFree: the deal's amount is 0 (an empty amount isn't).
func dealFree(x *robot) bool {
	v, err := strconv.ParseFloat(x.Text("OPPORTUNITY"), 64)
	return err == nil && v == 0
}

func init() { codePipelines = append(codePipelines, dealD2KR) }

// seoulDesk: the Seoul consultants who keep the students they bring in at 1.1 (anyone else's go to user 47).
var seoulDesk = []int64{1233, 15241, 1231, 43, 45}

var dealD2KR = codePipeline{EntityTypeID: 2, CategoryID: 9, Name: "ҮНДСЭН АНГИ (kr)", Stages: []codeStage{
	// 1.1. ШИНЭ БҮРТГЭЛ: a student not brought in by the Seoul desk goes to user 47; in won; a student who came from
	// Facebook chat gets their personal link to the Сөүл form (once).
	{Stage: "C9:NEW", Template: 407, Run: func(x *robot) error {
		if !slices.Contains(seoulDesk, num(x.Value("ASSIGNED_BY_ID"))) {
			if err := x.Responsible("seoul-intake", []any{"user_47"}); err != nil {
				return err
			}
		}
		if err := x.Set("currency-krw", map[string]any{fDealCurrency: "KRW"}); err != nil {
			return err
		}
		if x.Text("SOURCE_ID") == "1|FACEBOOK" && x.Empty(fFormLink) {
			return x.FormLink("seoul-link", "seoul")
		}
		return nil
	}},
	// 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ: in won.
	{Stage: "C9:PREPARATION", Template: 409, Run: c9Won},
	// 4.2. ХУРААМЖ ТӨЛӨХ: in won; nothing to pay goes straight to БАТАЛГААЖСАН.
	{Stage: "C9:PREPAYMENT_INVOICE", Template: 411, Run: func(x *robot) error {
		if err := c9Won(x); err != nil {
			return err
		}
		if dealFree(x) {
			return x.Move("free", "C9:WON")
		}
		return nil
	}},
	// ЭРГЭН ХОЛБОГДОХ: on the date to contact the student again, a to-do; a to-do when no date is set.
	{Stage: "C9:LOSE", Template: 417, Run: func(x *robot) error {
		if err := dealRecontactDue(x); err != nil {
			return err
		}
		return dealRecontactUnset(x, "ЭРГЭН ХОЛБОГДОХ")
	}},
	// 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД: in won.
	{Stage: "C9:UC_GUHVWY", Template: 597, Run: c9Won},
	// 3. БҮРТГЭХ БОЛОМЖТОЙ: in won; after a week a to-do (3 working days) to contact the student; a week after that, at
	// noon Seoul time, an e-mail unless the contract is confirmed.
	{Stage: "C9:UC_2V8BP4", Template: 603, Run: func(x *robot) error {
		if err := c9Won(x); err != nil {
			return err
		}
		// Bitrix24 counts these pauses in the responsible person's working days; ours are calendar days.
		if ok, err := x.Wait("one-week", "7d"); err != nil || !ok {
			return err
		}
		if err := x.Todo("contact-student", "Бүртгэх боломжтой оюутантай эргэн холбогдох\n{=Document:CONTACT.NAME} "+
			"{=Document:CONTACT.LAST_NAME} оюутан таньтай уулзан, бүртгэх боломжтой төлөвт орсноос хойш 7 хоног өнгөрсөн "+
			"байна. \nОюутантай холбогдож гэрээ байгуулах эсэхийг тодруулна уу? \n\n{=Document:URL} ", 3); err != nil {
			return err
		}
		if ok, err := x.WaitUntil("two-weeks-noon", `=settime(dateadd({=System:Now},"7d"), 12, 0, 21600)`); err != nil || !ok {
			return err
		}
		if x.Is(fC9Confirmed, c9ConfirmYes) {
			return nil
		}
		return x.Email("not-confirmed-email", "deal-603-0")
	}},
}, Stays: []codeStay{
	{Stage: "C9:EXECUTING", Template: 413, Why: "CRM_CONTRACTS makes its contract, fee rows and confirmation link; " +
		"adds product rows; an e-mail not in crm/data/emails/robots.json (deal-413-0); calls a webhook; makes a Bitrix24 " +
		"document; removes product rows"},
	{Stage: "C9:WON", Template: 415, Why: "CRM_WON_ITEMS makes its school items"},
}}

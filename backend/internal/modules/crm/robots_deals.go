package crm

// Deals (entity type 2): what the deal pipelines' robots share, and the two small pipelines: Default (Bitrix24's own
// English demo robots) and C1 CUSTOMER CENTER. The others are robots_deal_<pipeline>.go.

import (
	"fmt"
	"slices"
)

// Deal fields the robots of several pipelines use.
const (
	fDealConsultant      = "UF_CRM_1785660288"     // Хариуцсан зөвлөх (employee)
	fDealRecontactDate   = "UF_CRM_RECONTACT_DATE" // Эргэн холбогдох огноо
	fDealCurrency        = "CURRENCY_ID"
	fDealSource          = "SOURCE_ID"
	dealToResponsible    = "{=Document:ASSIGNED_BY_ID}"
	dealToConsultant     = "{=Document:" + fDealConsultant + "}"
	dealTitle            = "{=Document:TITLE}"
	dealHead             = "head" // the responsible person's head
	dealRecontactMissing = "шатанд орсон ч эргэн холбогдох огноо бөглөөгүй байна: [url={=Document:URL}]{=Document:TITLE}[/url]. " +
		"\"Эргэн холбогдох огноо\", \"Эргэн холбогдох шалтгаан\" талбарыг бөглөөд, сануулга авахын тулд хэлцлийг өөр шат руу " +
		"шилжүүлээд буцааж оруулна уу."
)

// dealRecontactUnset: a to-do when a deal enters a "contact again later" stage with no date to do it on. stage: the
// stage's name as the to-do says it.
func dealRecontactUnset(x *robot, stage string) error {
	if !x.Empty(fDealRecontactDate) {
		return nil
	}
	return x.Todo("no-recontact-date", stage+" "+dealRecontactMissing, 0)
}

// dealRecontactDue: on the date to contact the student again (9:00 Ulaanbaatar), a to-do to do it. No date: nothing.
func dealRecontactDue(x *robot) error {
	ok, err := x.WaitUntil("until-recontact-date", "=settime({=Document:"+fDealRecontactDate+"}, 9, 0, 21600)")
	if err != nil || !ok || x.Empty(fDealRecontactDate) {
		return err
	}
	return x.Todo("recontact-now", "Эргэн холбогдох өдөр боллоо: [url={=Document:URL}]{=Document:TITLE}[/url]. "+
		"Шалтгаан: {=Document:UF_CRM_RECONTACT_REASON}. Оюутантай холбогдож, үргэлжлүүлэх бол 3. БҮРТГЭХ БОЛОМЖТОЙ шат руу шилжүүлнэ үү.", 0)
}

// dealReminder: one of the demo robots' to-dos, after a pause or not. dealRemind runs lines of them: in a line each
// waits for the one before it, and a line that waits doesn't hold up the next.
type dealReminder struct {
	name     string
	after    string // a pause before it ("2d"; "" = none)
	to, text string
	due      string // a formula ("" = no date)
}

func dealRemind(x *robot, lines ...[]dealReminder) error {
	for _, line := range lines {
		for _, r := range line {
			if r.after != "" {
				ok, err := x.Wait(r.name+"-pause", r.after)
				if err != nil {
					return err
				}
				if !ok {
					break
				}
			}
			if err := x.TodoFor(r.name, r.to, r.text, r.due); err != nil {
				return err
			}
		}
	}
	return nil
}

// The demo robots' texts.
const (
	demoWorking = "Congratulations! You're working hard on the deal {=Document:ID} {=Document:TITLE}\n\nRemember: your goal " +
		"is to bring the deal to a success. Advance the deal forward across the funnel by completing planned activities and " +
		"updating the deal stages."
	demoStuck = "Attention! The deal {=Document:ID} {=Document:TITLE} has already been %s days into stage " +
		"{=Document:STAGE_ID_PRINTABLE} \n\nResponsible person has been notified accordingly, however no action was taken.\n\n" +
		"Responsible person: {=Document:ASSIGNED_BY_PRINTABLE}"
	demoCallDue = `=dateadd({=System:Date},"12h")`
)

func demoStuckText(days string) string { return fmt.Sprintf(demoStuck, days) }

func init() { codePipelines = append(codePipelines, dealDefault, dealCustomerCenter) }

// dealDefault: the Default pipeline, unused: Bitrix24's own English demo robots (templates 1–11).
var dealDefault = codePipeline{EntityTypeID: 2, CategoryID: 0, Name: "Default pipeline", Stages: []codeStage{
	// New: a call goes to CUSTOMER CENTER; else a welcome note, another a day later, and the head after 3 days.
	{Stage: "NEW", Template: 1, Run: func(x *robot) error {
		if x.Text(fDealSource) == "CALL" {
			if err := x.MoveTo("call-to-customer-center", 1, "C1:NEW"); err != nil {
				return err
			}
		}
		return dealRemind(x, []dealReminder{
			{name: "new-deal", to: dealToResponsible, text: "New deal created: {=Document:ID} {=Document:TITLE}\n\nRead facts about " +
				"the new deal: ordered items; deadline; scheduled start date and other important information.\n\nPlan your " +
				"activities accordingly to make the deal a success."},
			{name: "working-on-it", after: "1d", to: dealToResponsible, text: "Congratulations! You're now working on the deal " +
				"{=Document:ID} {=Document:TITLE}\n\nRemember: your goal is to bring the deal to a success. Advance the deal " +
				"forward across the funnel by completing planned activities and updating the deal stages."},
		}, []dealReminder{{name: "head-3-days", after: "3d", to: dealHead, text: demoStuckText("three")}})
	}},
	// Deal lost: the head hears of it.
	{Stage: "LOSE", Template: 3, Run: func(x *robot) error {
		return x.TodoFor("head-lost", dealHead, "The deal {=Document:ID} {=Document:TITLE} for {=Document:OPPORTUNITY_ACCOUNT} "+
			"has failed.\n\nResponsible person: {=Document:ASSIGNED_BY_PRINTABLE}", "")
	}},
	// Create papers: a note, a nudge after 2 days, the head after 3.
	{Stage: "PREPARATION", Template: 5, Run: func(x *robot) error {
		return dealRemind(x, []dealReminder{{name: "working", to: dealToResponsible, text: demoWorking}},
			[]dealReminder{{name: "nudge-2-days", after: "2d", to: dealToResponsible, text: "Remember that you have to move the " +
				"deal forward to make it success.\n\nThe deal {=Document:ID} {=Document:TITLE} has been two days into stage " +
				"{=Document:STAGE_ID_PRINTABLE}. You'd better complete this stage and move on."}},
			[]dealReminder{{name: "head-3-days", after: "3d", to: dealHead, text: demoStuckText("three")}})
	}},
	// Invoice: a note; after 2 days a call about the invoice, 3 days after that the head.
	{Stage: "PREPAYMENT_INVOICE", Template: 7, Run: func(x *robot) error {
		return dealRemind(x, []dealReminder{{name: "invoice-or-move-on", to: dealToResponsible, text: "Congratulations! You're " +
			"working hard on the deal {=Document:ID} {=Document:TITLE}.\n\nAt this stage you need to pick one of the possible " +
			"scenarios:\n\nIf the deal requires payment in advance, create and send an invoice to the client.\n\nIf no payment " +
			"in advance is needed, move the deal to the next stage."}},
			[]dealReminder{
				{name: "call-invoice", after: "2d", to: dealToResponsible, text: "Call: Remind about invoice\n", due: demoCallDue},
				{name: "head-5-days", after: "3d", to: dealHead, text: demoStuckText("five")},
			})
	}},
	// In progress: a note, the head after 4 days.
	{Stage: "EXECUTING", Template: 9, Run: func(x *robot) error {
		return dealRemind(x, []dealReminder{{name: "working", to: dealToResponsible, text: demoWorking}},
			[]dealReminder{{name: "head-4-days", after: "4d", to: dealHead, text: demoStuckText("four")}})
	}},
	// Final invoice: a note; after 2 days a call to remind the client to pay, a day later "move it to won".
	{Stage: "FINAL_INVOICE", Template: 11, Run: func(x *robot) error {
		return dealRemind(x, []dealReminder{{name: "get-paid", to: dealToResponsible, text: "Congratulations! You're working hard " +
			"on the deal {=Document:ID} {=Document:TITLE} \n\nYou now have to receive payment to complete the deal.\n\nCreate and " +
			"send an invoice to the client."}},
			[]dealReminder{
				{name: "call-invoice", after: "2d", to: dealToResponsible, text: "Call: Remind about invoice\nRemind the client to pay " +
					"an invoice for the deal {=Document:ID} {=Document:TITLE}.\n\nIf the invoice has already been paid, mark it as " +
					"paid and complete the deal.", due: demoCallDue},
				{name: "finish", after: "1d", to: dealToResponsible, text: "Congratulations! You're working hard on the deal " +
					"{=Document:ID} {=Document:TITLE}\n\nAll activities done, the invoice paid? Move the deal to the final stage to " +
					"mark it success."},
			})
	}},
}}

// dealChatSources: where a chat comes from (Facebook, Instagram, a repeat sale): ШИНЭ ДУУДЛАГА sends those deals on to
// ШИНЭ ЧАТ.
var dealChatSources = []string{"1|FACEBOOK", "1|FACEBOOKCOMMENTS", "REPEAT_SALE", "3|FACEBOOK", "3|FBINSTAGRAMDIRECT", "5|FACEBOOK"}

// dealCustomerCenter: C1 CUSTOMER CENTER, where every inquiry starts; its last stages hand the deal to a team's
// pipeline as a copy.
var dealCustomerCenter = codePipeline{EntityTypeID: 2, CategoryID: 1, Name: "CUSTOMER CENTER", Stages: []codeStage{
	// ШИНЭ ДУУДЛАГА: chats go to ШИНЭ ЧАТ.
	{Stage: "C1:NEW", Template: 235, Run: func(x *robot) error {
		if slices.Contains(dealChatSources, x.Text(fDealSource)) {
			return x.Move("chat", "C1:PREPARATION")
		}
		return nil
	}},
	// KR ШИЛЖҮҮЛЭХ: a copy in C9 ҮНДСЭН АНГИ (kr), 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ.
	{Stage: "C1:UC_VYB9IX", Template: 463, Run: func(x *robot) error {
		return x.Copy("copy-to-d2-kr", dealTitle, 9, "C9:PREPARATION", nil)
	}},
	// D4: a copy in C5 ХЭЛНИЙ БЭЛТГЭЛ, 1.1. ШИНЭ БҮРТГЭЛ.
	{Stage: "C1:UC_Z57UA5", Template: 635, Run: func(x *robot) error {
		return x.Copy("copy-to-d4", dealTitle, 5, "C5:NEW", nil)
	}},
	// D2: a copy in C7 ҮНДСЭН АНГИ (mn), 1.1 ШИНЭ БҮРТГЭЛ.
	{Stage: "C1:UC_FIUPZ1", Template: 637, Run: func(x *robot) error {
		return x.Copy("copy-to-d2-mn", dealTitle, 7, "C7:NEW", nil)
	}},
}, Stays: []codeStay{
	{Stage: "C1:PREPARATION", Template: 237, Why: "calls a webhook"},
}}

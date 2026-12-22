package crm

// Deals, C5 ХЭЛНИЙ БЭЛТГЭЛ: D4 language-course sales (D4 Mongolia team). The contract, invoice and won stages stay
// with Bitrix24 (they make documents and product rows) and the CRM_CONTRACTS / CRM_INVOICES / CRM_WON_ITEMS switches.

func init() { codePipelines = append(codePipelines, dealD4) }

var dealD4 = codePipeline{EntityTypeID: 2, CategoryID: 5, Name: "ХЭЛНИЙ БЭЛТГЭЛ", Stages: []codeStage{
	// ДАРАА БҮРТГЭХ БОЛОМЖТОЙ: a to-do when no date to contact again is set; on that date, a to-do to do it.
	{Stage: "C5:LOSE", Template: 267, Run: func(x *robot) error {
		if err := dealRecontactUnset(x, "ДАРАА БҮРТГЭХ"); err != nil {
			return err
		}
		return dealRecontactDue(x)
	}},
	// 3. БҮРТГЭХ БОЛОМЖТОЙ: after 2 weeks, a to-do (due in 3 days) to contact the student.
	{Stage: "C5:UC_ACIQ3T", Template: 327, Run: func(x *robot) error {
		if ok, err := x.Wait("two-weeks", "14d"); err != nil || !ok {
			return err
		}
		return x.TodoFor("contact-student", dealToResponsible, "Бүртгэх боломжтой оюутантай холбогдох\n{=Document:CONTACT.NAME} "+
			"{=Document:CONTACT.LAST_NAME} оюутан бүртгүүлэх боломжтой гэж тэмдэглэгдсэн байгаа тул тухайн оюутантай холбогдож, "+
			"бүртгэл хийлгэх эсэхийг лавлан тодруулна уу? \n\n{=Document:URL}", `=dateadd({=System:Now},"3d")`)
	}},
	// 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ АВАХ: the consultant becomes responsible; the consultation e-mail.
	{Stage: "C5:UC_8O3XVR", Template: 495, Run: func(x *robot) error {
		if err := x.Responsible("consultant", dealToConsultant); err != nil {
			return err
		}
		return x.Email("consultation-email", "deal-495-0")
	}},
	// ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ: the responsible person watches it; a copy in C7 ҮНДСЭН АНГИ (mn), 1.1 ШИНЭ БҮРТГЭЛ.
	{Stage: "C5:UC_EZBU1X", Template: 595, Run: func(x *robot) error {
		if err := x.AddObservers("observe", dealToResponsible); err != nil {
			return err
		}
		return x.Copy("copy-to-d2-mn", dealTitle, 7, "C7:NEW", nil)
	}},
}, Stays: []codeStay{
	{Stage: "C5:PREPARATION", Template: 261, Why: "CRM_CONTRACTS makes its contract and fee rows; adds product rows; " +
		"makes a Bitrix24 document; removes product rows"},
	{Stage: "C5:PREPAYMENT_INVOICE", Template: 263, Why: "CRM_INVOICES makes its invoice; converts the deal (smart invoice)"},
	{Stage: "C5:WON", Template: 265, Why: "CRM_WON_ITEMS makes its course item"},
}}

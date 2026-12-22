package crm

// D4 language students, "5. СОЛОНГОС ДУГААР" (SPA 1042 Хэлний бэлтгэл, pipeline 47): the student's Korean phone
// number (KT team). Replaces Bitrix24 robot templates 703 and 705.

// SPA 1042 field.
const d4pKRNumber = "UF_CRM_9_KR_NUMBER" // Солонгос дугаар

func init() { codePipelines = append(codePipelines, d4Phone) }

var d4Phone = codePipeline{EntityTypeID: 1042, CategoryID: 47, Name: "5. СОЛОНГОС ДУГААР", Stages: []codeStage{
	// 5.1. ШИНЭ ДУГААР: a to-do to connect the SIM card and fill in the number (flight date and number in the text).
	{Stage: "DT1042_47:NEW", Template: 703, Run: func(x *robot) error {
		return x.Todo("connect-number", "Солонгос дугаар: [url={=Document:URL}]{=Document:TITLE}[/url] — оюутан Солонгос "+
			"дугаар авахыг хүссэн. Нислэг: {=Document:UF_CRM_9_1788082672} ({=Document:UF_CRM_9_1788082690}). SIM карт "+
			"холбож, \"Солонгос дугаар\", \"Оператор\", \"Холболтын төлбөр\", \"Холбосон огноо\"-г бөглөнө үү. Дугаар болон "+
			"төлбөр бөглөгдөхөд ТӨЛСӨН шат руу автоматаар шилжинэ.", 0)
	}},
	// ТӨЛСӨН: the "number connected" e-mail once the number is in.
	{Stage: "DT1042_47:SUCCESS", Template: 705, Run: func(x *robot) error {
		if x.Empty(d4pKRNumber) {
			return nil
		}
		return x.Email("connected-email", "1042-705-0")
	}},
}}

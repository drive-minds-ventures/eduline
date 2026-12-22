package crm

// D2 Mongolia students, "3. СОЛОНГОС ДУГААР" (SPA 1046 Үндсэн анги (mn), pipeline 37): a Korean phone number (KT
// team). Replaces Bitrix24 robot template 717.

func init() { codePipelines = append(codePipelines, d2mnPhone) }

var d2mnPhone = codePipeline{EntityTypeID: 1046, CategoryID: 37, Name: "3. СОЛОНГОС ДУГААР", Stages: []codeStage{
	// ШИНЭ ДУГААР: a to-do for the responsible person to connect the SIM card.
	{Stage: "DT1046_37:NEW", Template: 717, Run: func(x *robot) error {
		return x.Todo("connect-number", "Солонгос дугаар: [{=Document:ID}] {=Document:TITLE} — оюутан Солонгос дугаар "+
			"авахыг хүссэн. SIM карт холбож, дугаар, оператор, төлбөр, огноог бөглөнө үү.", 0)
	}},
}}

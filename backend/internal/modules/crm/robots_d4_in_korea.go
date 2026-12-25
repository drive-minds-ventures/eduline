package crm

// D4 language students, "4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД" (SPA 1042 Хэлний бэлтгэл, pipeline 43): students studying in
// Korea, term by term. Replaces Bitrix24 robot templates 517 and 519. Template 539, which made a degree deal for everyone
// who reached term 2, is gone: a student moves to a degree after any term, when they decide (flow_to_d2.go).

// Their options.
const (
	depositHeld   = 2185 // БАРЬЦААТ БАТАЛГААНЫ ГЭРЭЭ: Барьцаанд байгаа
	studentActive = 2177 // ОЮУТНЫ СТАТУС: ✅ ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА
)

func init() { codePipelines = append(codePipelines, d4InKorea) }

var d4InKorea = codePipeline{EntityTypeID: 1042, CategoryID: 43, Name: "4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД", Stages: []codeStage{
	// 1-р улирал: the deposit contract held when there is a property contract; the student active.
	{Stage: "DT1042_43:NEW", Template: 517, Run: func(x *robot) error {
		if x.Is(f1042PropertyDeal, propertyYes) {
			if err := x.Set("deposit-held", map[string]any{f1042Deposit: depositHeld}); err != nil {
				return err
			}
		}
		return x.Set("active", map[string]any{f1042StudentStatus: studentActive})
	}},
	// Анхаарах шаардлагатай: a to-do for the responsible person to contact the student.
	{Stage: "DT1042_43:UC_95DQXS", Template: 519, Run: func(x *robot) error {
		return x.Todo("attention-todo", "Анхаарах шаардлагатай оюутан: [url={=Document:URL}]{=Document:TITLE}[/url]. "+
			"Оюутантай холбогдож нөхцөл байдлыг тодруулна уу. Асуудал шийдэгдвэл картыг тухайн улирлын шат руу буцааж, "+
			"\"ОЮУТНЫ СТАТУС\"-ыг шинэчилнэ үү.", 0)
	}},
}}

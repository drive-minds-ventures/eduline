package crm

// D4 language students, "4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД" (SPA 1042 Хэлний бэлтгэл, pipeline 43): students studying in
// Korea, term by term. Replaces Bitrix24 robot templates 517, 519 and 539.

// Their options.
const (
	depositHeld   = 2185 // БАРЬЦААТ БАТАЛГААНЫ ГЭРЭЭ: Барьцаанд байгаа
	studentActive = 2177 // ОЮУТНЫ СТАТУС: ✅ ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА
)

// d4DegreeDeal: the deal made in ҮНДСЭН АНГИ (kr) at 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД, so the D2 Korea team can
// offer the student a degree. Deal fields by their codes; values may read the student's record.
var d4DegreeDeal = map[string]any{
	"TITLE":          "{=Document:CONTACT_ID > printable} - Эдүлайн оюутан",
	"ASSIGNED_BY_ID": "user_47", // Bitrix24 user 47 gets every such deal
	"CREATED_BY_ID":  "user_11", // shown as made by Bitrix24 user 11
	"CATEGORY_ID":    9,
	"STAGE_ID":       "C9:UC_GUHVWY",
	"COMMENTS": "Оюутны одоогийн статус : {=Document:UF_CRM_9_1790892467346_PRINTABLE}\n\n" +
		"Хэлний бэлтгэлийн түвшин : {=Document:UF_CRM_9_1790892350930_PRINTABLE}",
	"CONTACT_ID":        "{=Document:CONTACT_ID}",
	"CONTACT_IDS":       []any{"{=Document:CONTACT_IDS}"},
	"COMPANY_ID":        "{=Document:COMPANY_ID}",
	"UF_CRM_1792221807": "{=Document:" + f1042School + "}", // Эдүлайн - Хэлний бэлтгэлийн сургууль
	"UF_CRM_1779886499": 101,                               // Мэдээллийн эх сурвалж: Зуучлал зөвлөх (D2, D4)
	"UF_CRM_1782214266": 791,                               // Хаанаас бүртгүүлж байгаагаа сонгох: Солонгос-оос
	"UF_CRM_1785635263": 1503,                              // Бүртгүүлж байсан эсэх: Бүртгэлтэй
	// Сурч буй сургуулийн нэр (text). Bitrix24 did write the school's list element id here, not its name.
	"UF_CRM_1785635679": "{=Document:" + f1042School + "}",
	"UF_CRM_1785138229": 1037, // Хаанаас бүртгүүлж байгаа вэ?: Солонгос-оос
	// Хэлний бэлтгэлийн одоо сурч буй лэвэл. Bitrix24 did copy the SPA's level option id (2163…2175), which isn't
	// one of this list's options (217…229).
	"UF_CRM_1779951119": "{=Document:" + f1042Level + "}",
	"UF_CRM_1779951164": 1833, // Анх ирэхдээ зуучлуулсан компани: Эдүлайн
}

func init() { codePipelines = append(codePipelines, d4InKorea) }

var d4InKorea = codePipeline{EntityTypeID: 1042, CategoryID: 43, Name: "4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД", Stages: []codeStage{
	// 1-р улирал: the deposit contract held when there is a property contract; the student active.
	{Stage: "DT1042_43:NEW", Template: 517, Run: func(x *robot) error {
		if firstHolds(x, "property-done?", x.Is(f1042PropertyDeal, propertyYes)) {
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
	// 2-р улирал: a degree deal for the D2 Korea team.
	{Stage: "DT1042_43:UC_B2PLD6", Template: 539, Run: func(x *robot) error {
		return x.Create("degree-deal", 2, d4DegreeDeal)
	}},
}}

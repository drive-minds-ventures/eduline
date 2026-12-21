package crm

// D2 students via Seoul (SPA 1050 Үндсэн анги (kr)), "1. МОНГОЛ" (pipeline 33: the Mongolia side of each
// application) and "3. СОНГОСОН СУРГУУЛЬ" (pipeline 35: the school the student chose). The fields and schools are in
// robots_d2kr_korea.go. Replaces Bitrix24 robot templates 453 and 605 (33), 613, 617 and 619 (35).

import "fmt"

func init() { codePipelines = append(codePipelines, d2krMongolia, d2krChosen) }

var d2krMongolia = codePipeline{EntityTypeID: 1050, CategoryID: 33, Name: "1. МОНГОЛ", Stages: []codeStage{
	// МАТЕРИАЛ ИЛГЭЭСЭН: a task for Seoul to receive the documents, and the date they were sent on the student's
	// 2. СОЛОНГОС item for each school they chose.
	{Stage: "DT1050_33:SUCCESS", Template: 453, Run: func(x *robot) error {
		if err := x.TodoFor("receive-documents", "user_1233", "{=Document:TITLE} - Материал хүлээн авах\n",
			`=dateadd({=System:Now},"5d")`); err != nil {
			return err
		}
		for i, code := range f1050Choices {
			if x.Empty(code) {
				continue
			}
			err := x.Update(fmt.Sprintf("documents-sent-%d", i+1), 1050, [][]emailCond{{
				eq("CATEGORY_ID", "27"), eq("CONTACT_ID", "{=Document:CONTACT_ID}"), eq(code, "{=Document:"+code+"}"),
			}}, map[string]any{f1050DocsMN: "{=System:Date}"})
			if err != nil {
				return err
			}
		}
		return nil
	}},
	// МАТЕРИАЛ БҮРДҮҮЛЭЛТ: the documents go to user 53.
	{Stage: "DT1050_33:NEW", Template: 605, Run: func(x *robot) error {
		return x.Responsible("documents-manager", []any{"user_53"})
	}},
}}

var d2krChosen = codePipeline{EntityTypeID: 1050, CategoryID: 35, Name: "3. СОНГОСОН СУРГУУЛЬ", Stages: []codeStage{
	// 3.1. ТӨЛБӨР ТӨЛӨХ: the tuition e-mail.
	{Stage: "DT1050_35:NEW", Template: 613, Run: func(x *robot) error {
		return x.Email("tuition-email", "1050-613-0")
	}},
	// 3.2. ВИЗ АНГИЛАЛ ӨӨРЧЛӨХ: the e-mail on changing the visa class.
	{Stage: "DT1050_35:CLIENT", Template: 617, Run: func(x *robot) error {
		return x.Email("visa-class-email", "1050-617-0")
	}},
	// АМЖИЛТТАЙ: the student in ЭДҮЛАЙН ОЮУТНУУД (SPA 1068) under their degree.
	{Stage: "DT1050_35:SUCCESS", Template: 619, Run: func(x *robot) error {
		for _, d := range []struct {
			name     string
			programs []int
			category int // ЭДҮЛАЙН ОЮУТНУУД pipeline
		}{
			{"bachelor", programBachelor, 63}, {"master", programMaster, 65},
			{"doctor", programDoctor, 67}, {"college", programCollege, 61},
		} {
			if !x.Is(f1050Program, d.programs...) {
				continue
			}
			err := x.Create(d.name+"-alumni-item", 1068, map[string]any{
				"TITLE": "{=Document:" + f1050Chosen + "_PRINTABLE} - {=Document:" + f1050Year + "} {=Document:" + f1050Season +
					"} - {=Document:CONTACT_ID}",
				"ASSIGNED_BY_ID": "{=Document:ASSIGNED_BY_ID}", "OPENED": "Y",
				"COMPANY_ID": "{=Document:COMPANY_ID}", "CONTACT_ID": "{=Document:CONTACT_ID}",
				"CONTACT_IDS": []any{"{=Document:CONTACT_IDS}"},
				"CATEGORY_ID": d.category, "STAGE_ID": fmt.Sprintf("DT1068_%d:NEW", d.category),
				"UF_CRM_19_1792215449": 2647,                                        // Харъяалагдах салбар: Сөүл салбар
				"UF_CRM_19_1792215608": "{=Document:" + f1050Chosen + "_PRINTABLE}", // Суралцаж буй их сургууль
				"UF_CRM_19_1792215662": "{=Document:" + f1050Major + "}",            // Суралцаж буй мэргэжил
				"UF_CRM_19_1792215697": "{=Document:MOVED_TIME}",                    // Виз гарсан өдөр
				"UF_CRM_19_1792217812": "{=Document:" + f1050Year + "}",             // Элсэн орсон он
				"UF_CRM_19_1792217838": "{=Document:" + f1050Season + "}",           // Элсэн орсон улирал
			})
			if err != nil {
				return err
			}
		}
		return nil
	}},
}}

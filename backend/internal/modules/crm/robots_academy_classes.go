package crm

// Academy classes (SPA 1062 СУРГАЛТЫН АНГИ, pipeline 59): seat counts and whether a class takes students. Replaces
// Bitrix24 robot templates 653, 655 and 663.

import "strconv"

// SPA 1062 fields.
const (
	f1062Seats      = "UF_CRM_17_1791222923" // Боломжит суудлын тоо
	f1062Enrolled   = "UF_CRM_17_1791222955" // Бүртгүүлсэн сурагчийн тоо
	f1062SeatsLeft  = "UF_CRM_17_1791222978" // Үлдсэн суудлын тоо
	f1062Enrolling  = "UF_CRM_17_1791223027" // Элсэлт авч байгаа эсэх
	f1062OnWebsite  = "UF_CRM_17_1791223185" // Сайт дээр харуулах эсэх
	enrollingOpen   = 2259                   // Элсэлт явагдаж байна
	enrollingFull   = 2263                   // Элсэлт дүүрсэн
	onWebsiteYes    = 2269                   // Сайт дээр харуулах: Тийм
	onWebsiteNo     = 2271                   // Сайт дээр харуулах: Үгүй
	stageEnrolling  = "DT1062_59:UC_EX0C6B"  // Элсэлт явагдаж байна
	stageClassReady = "DT1062_59:NEW"        // Бэлтгэл
)

func init() { codePipelines = append(codePipelines, academyClasses) }

var academyClasses = codePipeline{EntityTypeID: 1062, CategoryID: 59, Name: "Default pipeline", Stages: []codeStage{
	// Бэлтгэл: once a student has signed up, on to Элсэлт явагдаж байна.
	{Stage: stageClassReady, Template: 653, Run: func(x *robot) error {
		if n, _ := strconv.ParseFloat(x.Text(f1062Enrolled), 64); n > 0 {
			return x.Move("enrolling", stageEnrolling)
		}
		return nil
	}},
	// Дүүрсэн: full, and off the website.
	{Stage: "DT1062_59:PREPARATION", Template: 655, Run: func(x *robot) error {
		return x.Set("full", map[string]any{f1062Enrolling: enrollingFull, f1062OnWebsite: onWebsiteNo})
	}},
	// Элсэлт явагдаж байна: the seats left, then open and on the website.
	{Stage: stageEnrolling, Template: 663, Run: func(x *robot) error {
		if err := x.Set("seats-left", map[string]any{
			f1062SeatsLeft: "={=Document:" + f1062Seats + "}-{=Document:" + f1062Enrolled + "}"}); err != nil {
			return err
		}
		return x.Set("open", map[string]any{f1062Enrolling: enrollingOpen, f1062OnWebsite: onWebsiteYes})
	}},
}}

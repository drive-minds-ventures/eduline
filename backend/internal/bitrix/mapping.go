package bitrix

// Portal constants. Source of truth: docs/bitrix-architecture/ (stages.csv, portal-schema.json);
// the app-facing view is docs/BITRIX24_FIELDS.md. Anything staff may want to change without a
// deploy (which stage starts the consultation or opens the contract, group → pipeline) lives in the database
// (app.stage_maps, app.groups); these are the fixed facts of the portal and the stage defaults.

// Deal pipelines (CATEGORY_ID).
const (
	PipelineCustomerCenter = 1
	PipelineCourse         = 3 // Сургалт
	PipelineLanguage       = 5 // Хэлний бэлтгэл (D4)
	PipelineDegreeMN       = 7 // Үндсэн анги, applying from Mongolia
	PipelineDegreeKR       = 9 // Үндсэн анги, applying from Korea
)

var PipelineNames = map[int]string{
	PipelineCustomerCenter: "Customer center",
	PipelineCourse:         "Сургалт",
	PipelineLanguage:       "Хэлний бэлтгэл",
	PipelineDegreeMN:       "Үндсэн анги (Монголоос)",
	PipelineDegreeKR:       "Үндсэн анги (Солонгосоос)",
}

// Smart-process (SPA) entityTypeIds: paperwork after signing, joined to the student via contactId.
const (
	SPACourse        = 1038 // Сургалт (levels 1–6)
	SPALanguage      = 1042 // Хэлний бэлтгэл paperwork
	SPADegreeMN      = 1046 // Үндсэн анги (mn) paperwork
	SPADegreeKR      = 1050 // Үндсэн анги (kr) paperwork
	SPAUniversities  = 1056 // admissions calendar, one item per school & intake
	SPACourseClasses = 1062
	SPAAlumni        = 1068
)

// SPAForPipeline: which SPA item takes over once the deal is WON.
var SPAForPipeline = map[int]int{
	PipelineCourse:   SPACourse,
	PipelineLanguage: SPALanguage,
	PipelineDegreeMN: SPADegreeMN,
	PipelineDegreeKR: SPADegreeKR,
}

// DealPipeline picks the pipeline for an app group (+ where a degree student applies from).
func DealPipeline(group, applyFrom string) int {
	switch group {
	case "academy":
		return PipelineCourse
	case "language":
		return PipelineLanguage
	}
	if applyFrom == "kr" {
		return PipelineDegreeKR
	}
	return PipelineDegreeMN
}

// SideStages most students skip; hidden from the road unless the deal is in one. By STATUS_ID.
var SideStages = map[string]bool{
	"C7:UC_CRYD6T": true, // 1.2 EDULINE- СУРАГЧ
	"C5:UC_QRD8L1": true, // 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ
}

// DefaultConsultStage and DefaultContractStage hold until an admin picks another stage in the dashboard (Settings →
// Stages). Don't read them directly: platform/stagemap gives the stage in use.

// DefaultConsultStage is the stage where a consultant starts working with the student ("2. Зөвлөгөө"). Before it
// the deal is a new registration nobody has picked up yet, so the app shows "contact a consultant" instead
// of the stage card. Academy (C3) has no consultation stage: its card starts at the invoice.
var DefaultConsultStage = map[int]string{
	PipelineCourse:   "C3:UC_OQQN2T", // ТӨЛБӨР НЭХЭМЖЛЭХ
	PipelineLanguage: "C5:UC_8O3XVR", // 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ АВАХ
	PipelineDegreeMN: "C7:PREPARATION",
	PipelineDegreeKR: "C9:PREPARATION",
}

// DefaultContractStage is each pipeline's "4.1 Гэрээ" stage, where the contract is generated. In the degree pipelines
// robots 349 (C7) and 413 (C9) price the contract and write it from the deal's five school slots there, so the
// app's school choices are written to the slots only before it (crm/school_choices.go). Academy (C3) has none.
var DefaultContractStage = map[int]string{
	PipelineLanguage: "C5:PREPARATION", // 4.1. ГЭРЭЭНИЙ ШАТ
	PipelineDegreeMN: "C7:PREPAYMENT_INVOICE",
	PipelineDegreeKR: "C9:EXECUTING",
}

// Consultant user field on deals (Хариуцсан зөвлөх); falls back to ASSIGNED_BY_ID.
const FieldDealConsultant = "UF_CRM_1785660288"

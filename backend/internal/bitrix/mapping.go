package bitrix

// Portal constants. Source of truth: docs/bitrix-architecture/ (stages.csv, portal-schema.json);
// the app-facing view is frontend/docs/BITRIX24_FIELDS.md. Anything staff may want to change without a
// deploy (stage → journey step, group → pipeline) lives in the database (app.stage_maps, app.groups);
// these are the fixed facts of the portal.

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

// Consultant user field on deals (Хариуцсан зөвлөх); falls back to ASSIGNED_BY_ID.
const FieldDealConsultant = "UF_CRM_1785660288"

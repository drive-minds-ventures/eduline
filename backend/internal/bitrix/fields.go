package bitrix

// Field allowlist ("App use" column of docs/BITRIX24_FIELDS.md).
// Every Bitrix record that leaves this API goes through Filter. Unknown fields are dropped (deny by default).
// Check every field you add against docs/bitrix-architecture/fields.csv (code, type, sensitive_heuristic).
// TODO(Myangaa): fill the full map from docs/bitrix-architecture/portal-schema.json — only a seed is here.

type Use int

const (
	UseNever   Use = iota // sensitive: not even staff endpoints return it (passport, national ID…)
	UseStaff              // staff dashboard only
	UseRobot              // set by automation; students may read
	UseShow               // students may read
	UseCollect            // students may read and write
)

type Audience int

const (
	AudienceStudent Audience = iota // student or guardian
	AudienceStaff
)

type Entity string

const (
	EntityContact Entity = "contact"
	EntityDeal    Entity = "deal"
	EntitySPA     Entity = "spa"
)

var allowlist = map[Entity]map[string]Use{
	EntityContact: {
		"ID": UseShow, "NAME": UseCollect, "LAST_NAME": UseCollect, "PHONE": UseCollect, "EMAIL": UseCollect,
		"ADDRESS":           UseCollect,
		"UF_CRM_1788076462": UseCollect, // Нэр /крилл/
		"UF_CRM_1788076480": UseCollect, // Овог /крилл/
		"UF_CRM_1788404690": UseCollect, // Хүйс
		"UF_CRM_1779882699": UseCollect, // last school
		"UF_CRM_1779882709": UseCollect, // last school GPA
		"UF_CRM_1788611335": UseShow,    // course level finished
		"IM":                UseStaff,
		"UF_CRM_1779882720": UseNever, // Регистрийн дугаар
		"UF_CRM_1779882735": UseNever, // passport number
	},
	EntityDeal: {
		"ID": UseShow, "CATEGORY_ID": UseShow, "STAGE_ID": UseShow, "DATE_MODIFY": UseShow,
		"ASSIGNED_BY_ID":    UseStaff,
		"COMMENTS":          UseStaff,
		"OPPORTUNITY":       UseStaff,
		"UF_CRM_1785636873": UseCollect, // employment status
		"UF_CRM_1782214436": UseCollect, // last graduation year
		"UF_CRM_1785636985": UseCollect, // GPA
		FieldDealConsultant: UseShow,
		// The same fields as crm.item.get (and our copy) names them.
		"id": UseShow, "categoryId": UseShow, "stageId": UseShow, "updatedTime": UseShow,
		"assignedById": UseStaff, "opportunity": UseStaff, "comments": UseStaff,
		"UF_CRM_1791265298": UseShow, // Хичээл эхлэх өдөр (a key date)
	},
	EntitySPA: {
		"id": UseShow, "stageId": UseShow, "categoryId": UseShow, "updatedTime": UseShow, "parentId1056": UseShow,
		// The student's key dates (GET /v1/key-dates; apps/admin/shared/dates.ts). D4 Хэлний бэлтгэл (1042):
		"UF_CRM_9_1789392201838": UseShow, // Материал бүрдүүлэлтийн хугацаа
		"UF_CRM_9_1789392220019": UseShow, // Онлайн бүртгэлийн хугацаа
		"UF_CRM_9_1788164093316": UseShow, // Ярилцлагын шатны хуваарь
		"UF_CRM_9_1789392244584": UseShow, // Ярилцлага авах өдөр
		"UF_CRM_9_1789396642927": UseShow, // Сургалтын төлбөр төлөх хугацаа
		"UF_CRM_9_1789396658065": UseShow, // Дотуур байрны төлбөр төлөх хугацаа
		"UF_CRM_9_DORM_DEADLINE": UseShow, // Дотуур байрны төлбөр төлөх хугацаа (robot)
		"UF_CRM_9_1789396770522": UseShow, // LEVEL TEST авах өдөр
		"UF_CRM_9_LEVEL_TEST_AT": UseShow, // Түвшин тогтоох шалгалтын өдөр
		"UF_CRM_9_1789396677148": UseShow, // Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа
		"UF_CRM_9_1788082672":    UseShow, // Нислэгийн өдөр цаг
		"UF_CRM_9_1789396743932": UseShow, // Хилээр нэвтрэх өдөр
		"UF_CRM_9_1789396708088": UseShow, // Дотуур байранд орох өдөр
		"UF_CRM_9_1789396756712": UseShow, // Хичээл эхлэх өдөр
		// D2 Үндсэн анги mn (1046)
		"UF_CRM_11_1786948853":   UseShow, // Шуудан сургууль дээр очсон байх хугацаа
		"UF_CRM_11_INTERVIEW_AT": UseShow, // Ярилцлагын огноо, цаг
		// Сургалт (1038), Сургалтын анги (1062)
		"UF_CRM_7_1788609383":  UseShow, // Хичээл эхлэх хугацаа
		"UF_CRM_17_1791222477": UseShow, // Анги: хичээл эхлэх өдөр
	},
}

// Filter keeps only the fields the audience may see.
func Filter(e Entity, rec map[string]any, a Audience) map[string]any {
	rules := allowlist[e]
	out := make(map[string]any, len(rec))
	for k, v := range rec {
		use, ok := rules[k]
		if !ok || use == UseNever {
			continue
		}
		if a == AudienceStudent && use == UseStaff {
			continue
		}
		out[k] = v
	}
	return out
}

// Writable reports whether a student may write this field (Collect only).
func Writable(e Entity, field string) bool { return allowlist[e][field] == UseCollect }

// Never reports a field no endpoint may return, not even to staff (passport, national ID…).
func Never(e Entity, field string) bool {
	use, ok := allowlist[e][field]
	return ok && use == UseNever
}

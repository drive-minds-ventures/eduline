package crm

// Deals, C3 СУРГАЛТ: Сургалт (academy) course sales. Only ШИНЭ ЭЛСЭЛТ runs here (template 249): it copies the chosen
// class's details from СУРГАЛТЫН АНГИ (SPA 1062) onto the deal and turns them into the deal's lists. Won (contract,
// course items) and invoicing stay with Bitrix24 and the CRM_WON_ITEMS / CRM_CONTRACTS / CRM_INVOICES switches.

// C3 deal fields.
const (
	fC3ClassCode   = "UF_CRM_1791257294968" // Сонгосон сургалтын анги (the class's code)
	fC3TypeText    = "UF_CRM_1791265134"    // КОД Сургалтын төрөл
	fC3LevelText   = "UF_CRM_1791265158"    // КОД Суралцах түвшин
	fC3DaysText    = "UF_CRM_1791265189"    // КОД Хичээллэх өдөр
	fC3TimeText    = "UF_CRM_1791265217"    // КОД Хичээллэх цаг
	fC3BranchText  = "UF_CRM_1791265239"    // КОД Хичээллэх салбар
	fC3StartDate   = "UF_CRM_1791265298"    // Хичээл эхлэх өдөр
	fC3ClassType   = "UF_CRM_1791775656"    // Элсэж буй ангийн төрөл - Auto (Bitrix24 list 69)
	fC3Level       = "UF_CRM_1781515601"    // Тохирсон түвшин
	fC3ClassTime   = "UF_CRM_1791776987"    // Сургалтын цаг (Bitrix24 list 57)
	fC3Teacher     = "UF_CRM_1782108767"    // Сургагч багш
	fC3ClassBranch = "UF_CRM_1791776373"    // Хичээллэх салбар - Auto (Bitrix24 list 71)
)

// SPA 1062 СУРГАЛТЫН АНГИ fields.
const (
	f1062Code    = "UF_CRM_17_1791221970" // Ангийн код
	f1062Type    = "UF_CRM_17_1791221996" // Сургалтын төрөл
	f1062Level   = "UF_CRM_17_1791222185" // Суралцах түвшин
	f1062Days    = "UF_CRM_17_1791222294" // Хичээллэх өдөр
	f1062Time    = "UF_CRM_17_1791222366" // Хичээллэх цаг
	f1062Teacher = "UF_CRM_17_1791222445" // Анги даасан багш
	f1062Start   = "UF_CRM_17_1791222477" // Хичээл эхлэх өдөр
	f1062Branch  = "UF_CRM_17_1791222503" // Хичээллэх салбар
	f1062Fee     = "UF_CRM_17_1791223004" // Сарын төлбөр
)

// c3Copied: the class's fields copied onto the deal (the lists as their names).
var c3Copied = []struct{ deal, class string }{
	{fC3TypeText, f1062Type + "_PRINTABLE"},
	{fC3LevelText, f1062Level + "_PRINTABLE"},
	{fC3DaysText, f1062Days + "_PRINTABLE"},
	{fC3TimeText, f1062Time + "_PRINTABLE"},
	{fC3BranchText, f1062Branch + "_PRINTABLE"},
	{fC3StartDate, f1062Start},
}

// c3Option: a class detail's name as SPA 1062 prints it → the deal's option for it.
type c3Option struct {
	name   string
	option int
}

// c3Lists: each copied name and the deal list it fills, in the robots' order.
var c3Lists = []struct {
	action, text, list string
	options            []c3Option
}{
	{"class-type", fC3TypeText, fC3ClassType, []c3Option{
		{"Үндсэн элсэлт - 7 хоногийн 5 өдөр", 1201},
		{"Үндсэн элсэлт - 7 хоногийн 3 өдөр", 1203},
		{"Эртэч анги - Өглөөний хөтөлбөр", 1209},
		{"Weekend анги - Амралтын өдрийн хөтөлбөр", 1207},
		{"Онлайн анги", 1205},
		{"6+6 хөтөлбөр - Монголд 6 сар, Солонгост 6 сар", 1211},
	}},
	// Тохирсон түвшин: 691 1-A … 707 5 (TOPIK). The names are Cyrillic А and В, as SPA 1062 has them.
	{"level", fC3LevelText, fC3Level, []c3Option{
		{"1А", 691}, {"1В", 693}, {"2А", 695}, {"2В", 697}, {"3А", 699}, {"3В", 701}, {"4А", 703}, {"4В", 705}, {"5А", 707},
	}},
	{"class-time", fC3TimeText, fC3ClassTime, []c3Option{
		{"10:00 - 12:00", 687}, {"13:00 - 15:00", 689}, {"16:00 - 18:00", 691}, {"18:00 - 20:00", 693}, {"14:00 - 16:00", 695},
	}},
	{"branch", fC3BranchText, fC3ClassBranch, []c3Option{
		{"Салбар 1 : Урт цагааны зүүн талд, Дельта төвийн 2 давхарт", 1213},
		{"Салбар 2 : Гранд плазагийн зүүн танд, Эрхи төвийн 8 давхарт 803, 806 тоот", 1215},
	}},
}

// c3List fills one deal list from the name copied onto the deal (as the deal has it now: in preview, nothing was
// copied).
func c3List(x *robot, i int) error {
	l := c3Lists[i]
	for _, o := range l.options {
		if x.Text(l.text) == o.name {
			return x.Set(l.action, map[string]any{l.list: o.option})
		}
	}
	return nil
}

func init() { codePipelines = append(codePipelines, dealAcademy) }

var dealAcademy = codePipeline{EntityTypeID: 2, CategoryID: 3, Name: "СУРГАЛТ", Stages: []codeStage{
	// ШИНЭ ЭЛСЭЛТ: the class (by its code) from SPA 1062: its details onto the deal, then the deal's lists, the
	// teacher (between the time and the branch, as the robots do it).
	{Stage: "C3:NEW", Template: 249, Run: func(x *robot) error {
		class, err := x.Read("class", 1062, [][]emailCond{{eq(f1062Code, "{=Document:"+fC3ClassCode+"}")}},
			f1062Code, f1062Type+"_PRINTABLE", f1062Level+"_PRINTABLE", f1062Days+"_PRINTABLE", f1062Time+"_PRINTABLE",
			f1062Teacher, f1062Start, f1062Branch+"_PRINTABLE", f1062Fee)
		if err != nil {
			return err
		}
		copied := map[string]any{}
		for _, c := range c3Copied {
			copied[c.deal] = class[c.class]
		}
		if err := x.Set("copy-class", copied); err != nil {
			return err
		}
		for i := range 3 { // class type, level, time
			if err := c3List(x, i); err != nil {
				return err
			}
		}
		if err := x.Set("teacher", map[string]any{fC3Teacher: class[f1062Teacher]}); err != nil {
			return err
		}
		return c3List(x, 3) // branch
	}},
}, Stays: []codeStay{
	{Stage: "C3:WON", Template: 255, Why: "CRM_WON_ITEMS makes its course items"},
	{Stage: "C3:UC_OQQN2T", Template: 555, Why: "CRM_CONTRACTS and CRM_INVOICES make its contract, fee rows and invoice; " +
		"adds product rows; converts the deal (smart invoice); makes a Bitrix24 document"},
}}

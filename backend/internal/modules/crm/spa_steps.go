package crm

// What a student sees of the smart processes that follow them after the contract (docs/bitrix-architecture
// stages.csv): each pipeline is a milestone, each stage a plain-language step. Staff stage names never reach the
// app. GET /v1/applications (applications.go) and the push on a stage move (modules/journey) both read this table.

import (
	"fmt"
	"slices"
	"strings"
)

// Who the student is waiting on at a step.
const (
	WaitYou  = "you"  // the student has something to do
	WaitUs   = "us"   // Eduline is working on it
	WaitThem = "them" // the school or the embassy
)

// How a step ends an application, if it does.
const (
	OutcomeAccepted  = "accepted"   // the school said yes (the application goes on)
	OutcomeChosen    = "chosen"     // the school the student goes to
	OutcomeDone      = "done"       // the milestone is finished
	OutcomeNotChosen = "not_chosen" // the student went with another school
	OutcomeRejected  = "rejected"   // the school or the embassy said no
	OutcomeStopped   = "stopped"    // the student stopped
)

// SPAStep is one stage as the student sees it.
type SPAStep struct {
	Label     string
	WaitingOn string // WaitYou | WaitUs | WaitThem; "" once it ended
	Action    string // "documents" | "pay" | ""
	Outcome   string // "" while it is under way
	// Quiet: the app shows the step, but moving there sends no push. For Eduline's own work, staff flags, and an end
	// the student decided on. A push is for something to do, an answer, or news the student can't know otherwise.
	Quiet bool
	// News: a step under way that brings good news (the visa was granted): its push says so.
	News bool
}

// SPAMilestone is one pipeline of a smart process. Steps are in the order students go through them; Ends are
// the closing stages (success and failure).
type SPAMilestone struct {
	Key, Title string
	Categories []int // 1050's school milestone runs two pipelines side by side (Mongolia's papers, the application)
	Steps      []spaStage
	Ends       []spaStage
}

type spaStage struct {
	ID string // the stage id without "DT<et>_<cat>:"
	SPAStep
}

// SPAProcess is one smart process: the student's milestones after the contract.
type SPAProcess struct {
	EntityTypeID int
	Title        string
	Milestones   []SPAMilestone
	PerSchool    bool // one application per university (else one track, e.g. Сургалт)
}

func you(label, action string) SPAStep {
	return SPAStep{Label: label, WaitingOn: WaitYou, Action: action}
}
func us(label string) SPAStep   { return SPAStep{Label: label, WaitingOn: WaitUs} }
func them(label string) SPAStep { return SPAStep{Label: label, WaitingOn: WaitThem} }
func end(label, outcome string) SPAStep {
	return SPAStep{Label: label, Outcome: outcome}
}
func st(id string, s SPAStep) spaStage { return spaStage{ID: id, SPAStep: s} }

// quiet marks a step that sends no push (SPAStep.Quiet).
func quiet(s SPAStep) SPAStep {
	s.Quiet = true
	return s
}

// news marks a step that brings good news (SPAStep.News).
func news(s SPAStep) SPAStep {
	s.News = true
	return s
}

const (
	docs = "documents"
	pay  = "pay"
)

// SPAProcesses: D4 Хэлний бэлтгэл (1042), D2 Mongolia (1046), D2 Seoul (1050), Сургалт (1038). Pipelines left out
// (Солонгос дугаар: a phone bill) are not shown and send no push.
var SPAProcesses = []SPAProcess{
	{EntityTypeID: 1042, Title: "Хэлний бэлтгэл", PerSchool: true, Milestones: []SPAMilestone{
		{Key: "school", Title: "Сургууль", Categories: []int{19}, Steps: []spaStage{
			st("NEW", quiet(us("Бүртгэл эхэлсэн"))),
			st("UC_RSS1BZ", you("Бичиг баримт бүрдүүлэх", docs)),
			st("PREPARATION", quiet(us("Сургуульд онлайн бүртгүүлж байна"))),
			st("CLIENT", you("Ярилцлагад орох", "")),
			st("UC_T9JOE9", them("Сургуулийн хариу хүлээж байна")),
			st("UC_4C7R12", SPAStep{Label: "Сургуульд тэнцлээ", WaitingOn: WaitUs, Outcome: OutcomeAccepted}),
			st("UC_SA20MK", you("Сургалтын төлбөр төлөх", pay)),
			// The property pledge is made on paper at the office: the app never mentions it.
			st("UC_JJ0W19", quiet(us("Дотуур байрны бүртгэлд бэлдэж байна"))),
			st("UC_IVPHZN", quiet(us("Дотуур байрны бүртгэлд бэлдэж байна"))),
			st("UC_0CK6X6", quiet(us("Дотуур байранд бүртгүүлж байна"))),
			st("UC_0NQF10", you("Түвшин тогтоох шалгалт өгөх", "")),
			st("UC_C8L9ZE", you("Дотуур байрны төлбөр төлөх", pay)),
		}, Ends: []spaStage{
			st("SUCCESS", end("Сургуульд элсэлээ", OutcomeChosen)),
			st("UC_NNSZ2P", end("Сургуульд тэнцээгүй", OutcomeRejected)),
			st("UC_ZEAZOL", end("Элсэлт хойшилсон", OutcomeStopped)),
			st("FAIL", quiet(end("Явахаа больсон", OutcomeStopped))),
		}},
		{Key: "visa", Title: "Виз", Categories: []int{21}, Steps: []spaStage{
			st("NEW", you("Визийн бичиг баримт бүрдүүлэх", docs)),
			st("UC_41LF8J", quiet(us("Визийн материал бэлтгэж байна"))),
			st("CLIENT", quiet(us("Визийн материал бэлтгэж байна"))),
			st("PREPARATION", you("Зуучлалын хөлс төлөх", pay)),
			st("UC_DKSYXZ", them("Виз мэдүүлсэн, хариу хүлээж байна")),
			// The visa is out by then: Bitrix24's own e-mail at this stage says so (robots_d4_visa.go).
			st("UC_PPYECO", news(us("Виз гарлаа, онгоцны тийз захиалж байна"))),
		}, Ends: []spaStage{
			st("SUCCESS", end("Виз гарлаа", OutcomeDone)),
			st("FAIL", end("Виз гараагүй", OutcomeRejected)),
			st("UC_8LXOR3", quiet(end("Гэрээ цуцалсан", OutcomeStopped))),
		}},
		{Key: "travel", Title: "Солонгос явах", Categories: []int{41}, Steps: []spaStage{
			st("PREPARATION", us("Нислэгийн өдөр товлогдлоо")),
			st("UC_605N4R", you("Хилээр гарах зөвлөгөө авах", "")),
			st("CLIENT", quiet(us("Солонгос сим карт холбож байна"))),
			st("NEW", us("Онгоцны буудлаас тосох")),
		}, Ends: []spaStage{
			st("SUCCESS", end("Солонгост очлоо", OutcomeDone)),
			st("FAIL", quiet(end("Явахаа больсон", OutcomeStopped))),
		}},
		{Key: "korea", Title: "Солонгост", Categories: []int{43}, Steps: []spaStage{
			st("NEW", quiet(us("1-р улирал"))), st("UC_B2PLD6", quiet(us("2-р улирал"))), st("UC_NO8FO5", quiet(us("3-р улирал"))),
			st("UC_75D61X", quiet(us("4-р улирал"))), st("UC_F7CJBG", quiet(us("5-р улирал"))), st("UC_HV72R8", quiet(us("6-р улирал"))),
			st("UC_5XGBMF", quiet(us("7-р улирал"))), st("UC_ZRMNIE", quiet(us("8-р улирал"))),
			st("UC_95DQXS", quiet(us("Суралцаж байна"))), // staff's own flag: the student only sees that they are studying
		}, Ends: []spaStage{
			st("SUCCESS", quiet(end("Хөтөлбөр амжилттай дууслаа", OutcomeDone))),
			st("FAIL", quiet(end("Монголд буцсан", OutcomeStopped))),
			st("UC_11GMBR", quiet(end("Хөтөлбөр дууссан", OutcomeStopped))),
		}},
	}},
	{EntityTypeID: 1046, Title: "Их сургууль", PerSchool: true, Milestones: []SPAMilestone{
		{Key: "school", Title: "Сургууль", Categories: []int{25}, Steps: []spaStage{
			st("NEW", quiet(us("Бүртгэл эхэлсэн"))),
			st("UC_DGBEVJ", you("Бичиг баримт бүрдүүлэх", docs)),
			st("PREPARATION", you("Онлайн бүртгэлийн мэдээлэл өгөх", docs)),
			st("UC_67QD00", quiet(us("Сургуульд онлайн бүртгүүлж байна"))),
			st("UC_D3WEKG", them("Материал шуудангаар илгээсэн")),
			st("CLIENT", you("Ярилцлагад орох", "")),
			st("UC_EP0QW9", them("Сургуулийн хариу хүлээж байна")),
			st("UC_1NFBPZ", SPAStep{Label: "Сургуульд тэнцлээ", WaitingOn: WaitUs, Outcome: OutcomeAccepted}),
			st("UC_N5RWDO", you("Сургалтын төлбөр төлөх", pay)),
			st("UC_BKCXGD", quiet(us("Дотуур байрны бүртгэлд бэлдэж байна"))),
			st("UC_3V444Z", quiet(us("Дотуур байранд бүртгүүлж байна"))),
		}, Ends: []spaStage{
			st("SUCCESS", end("Энэ сургуульд суралцана", OutcomeChosen)),
			st("UC_4RXEOX", quiet(end("Өөр сургууль сонгосон", OutcomeNotChosen))),
			st("FAIL", end("Сургуульд тэнцээгүй", OutcomeRejected)),
		}},
		{Key: "visa", Title: "Виз", Categories: []int{31}, Steps: []spaStage{
			st("NEW", you("Визийн бичиг баримт бүрдүүлэх", docs)),
			st("UC_N7DNTQ", them("Виз мэдүүлсэн, хариу хүлээж байна")),
			st("PREPARATION", news(you("Виз гарлаа: зуучлалын төлбөр төлөх", pay))),
			st("UC_1U747V", us("Онгоцны тийз, хилээр гарах зөвлөгөө")),
		}, Ends: []spaStage{
			st("SUCCESS", end("Виз гарлаа", OutcomeDone)),
			st("FAIL", end("Виз гараагүй", OutcomeRejected)),
		}},
	}},
	{EntityTypeID: 1050, Title: "Их сургууль", PerSchool: true, Milestones: []SPAMilestone{
		// Mongolia's papers (33) and the application in Korea (27) run side by side, one of each per school.
		{Key: "school", Title: "Сургууль", Categories: []int{27, 33}, Steps: []spaStage{
			st("DT1050_33:NEW", you("Монголоос бичиг баримт бүрдүүлэх", docs)),
			st("DT1050_33:UC_0E6F5U", you("Монголоос ирэх бичиг баримт дутуу байна", docs)),
			st("DT1050_33:UC_T0Q802", us("Монголын бичиг баримт бүрэн болсон")),
			st("DT1050_33:UC_XU3GY2", quiet(us("Монголын бичиг баримт Солонгос руу илгээхэд бэлэн"))),
			st("NEW", you("Бичиг баримт бүрдүүлэх", docs)),
			st("UC_LCDFHV", you("Онлайн бүртгэлийн мэдээлэл өгөх", docs)),
			st("PREPARATION", quiet(us("Сургуульд онлайн бүртгүүлж байна"))),
			st("CLIENT", you("Ярилцлагад орох", "")),
			st("UC_O5ALGL", you("Шалгалт өгөх", "")),
			st("UC_658QFR", them("Сургуулийн хариу хүлээж байна")),
			st("UC_ME3XE2", SPAStep{Label: "Сургуульд тэнцлээ", WaitingOn: WaitUs, Outcome: OutcomeAccepted}),
		}, Ends: []spaStage{
			st("DT1050_33:SUCCESS", end("Монголын бичиг баримтыг Солонгос руу илгээсэн", OutcomeDone)),
			st("DT1050_33:FAIL", quiet(end("Явахаа больсон", OutcomeStopped))),
			st("SUCCESS", end("Энэ сургуульд суралцана", OutcomeChosen)),
			st("UC_OW1CBD", quiet(end("Өөр сургууль сонгосон", OutcomeNotChosen))),
			st("UC_OLUV5K", quiet(end("Өөр сургууль сонгосон", OutcomeNotChosen))),
			st("FAIL", end("Сургуульд тэнцээгүй", OutcomeRejected)),
			st("UC_9RTVKX", quiet(end("Гэрээ цуцалсан", OutcomeStopped))),
		}},
		{Key: "enroll", Title: "Төлбөр ба виз", Categories: []int{35}, Steps: []spaStage{
			st("NEW", you("Сургалтын төлбөр төлөх", pay)),
			st("CLIENT", them("Визийн ангилал өөрчилж байна")),
		}, Ends: []spaStage{
			st("SUCCESS", end("Элсэлт баталгаажлаа", OutcomeDone)),
			st("FAIL", end("Элсэлт цуцлагдсан", OutcomeStopped)),
		}},
	}},
	{EntityTypeID: 1038, Title: "Сургалт", Milestones: trainingLevels()},
}

// trainingLevels: Сургалт's six level pipelines, each A then B then the exam. A level that is passed moves on to
// the next level's pipeline (the same item).
func trainingLevels() []SPAMilestone {
	cats := []int{15, 29, 49, 51, 53, 55}
	// Each level's own stage ids: A waiting, A, B waiting, B, exam.
	ids := [][5]string{
		{"NEW", "PREPARATION", "CLIENT", "UC_CRC79P", "UC_4N0719"},
		{"NEW", "PREPARATION", "CLIENT", "UC_0UIEOA", "UC_M3UG4Z"},
		{"NEW", "PREPARATION", "CLIENT", "UC_SXEF2R", "UC_16O5PO"},
		{"NEW", "PREPARATION", "CLIENT", "UC_29SLL2", "UC_RPMVKQ"},
		{"NEW", "PREPARATION", "CLIENT", "UC_THTGLD", "UC_Q9ILE8"},
		{"NEW", "PREPARATION", "CLIENT", "UC_TOD1DX", "UC_EMTMM4"},
	}
	out := make([]SPAMilestone, len(cats))
	for i, cat := range cats {
		n := i + 1
		out[i] = SPAMilestone{Key: fmt.Sprintf("level%d", n), Title: fmt.Sprintf("%d-р түвшин", n), Categories: []int{cat},
			Steps: []spaStage{
				st(ids[i][0], quiet(us(fmt.Sprintf("%dA анги эхлэхийг хүлээж байна", n)))),
				st(ids[i][1], quiet(us(fmt.Sprintf("%dA ангид суралцаж байна", n)))),
				st(ids[i][2], quiet(us(fmt.Sprintf("%dB анги эхлэхийг хүлээж байна", n)))),
				st(ids[i][3], quiet(us(fmt.Sprintf("%dB ангид суралцаж байна", n)))),
				st(ids[i][4], you("Түвшний шалгалт өгөх", "")),
			}, Ends: []spaStage{
				st("SUCCESS", end(fmt.Sprintf("%d-р түвшин төгссөн", n), OutcomeDone)),
				st("FAIL", quiet(end("Сургалтаас гарсан", OutcomeStopped))),
			}}
	}
	return out
}

// SPAProcessOf: the process for an entity type, or nil.
func SPAProcessOf(et int) *SPAProcess {
	for i := range SPAProcesses {
		if SPAProcesses[i].EntityTypeID == et {
			return &SPAProcesses[i]
		}
	}
	return nil
}

// SPAPlace is where a stage sits: its milestone, and its position among the milestone's steps (-1 for an end).
type SPAPlace struct {
	Milestone int
	Index     int
	Total     int
	Main      bool // in the milestone's first pipeline (1050: the application, not Mongolia's papers)
	SPAStep
}

// SPAStepOf finds a stage ("DT1042_19:UC_RSS1BZ"); false for stages the student doesn't see.
func SPAStepOf(stageID string) (SPAPlace, bool) {
	var et, cat int
	prefix, short, ok := strings.Cut(stageID, ":")
	if !ok {
		return SPAPlace{}, false
	}
	if _, err := fmt.Sscanf(prefix, "DT%d_%d", &et, &cat); err != nil {
		return SPAPlace{}, false
	}
	p := SPAProcessOf(et)
	if p == nil {
		return SPAPlace{}, false
	}
	for mi, ms := range p.Milestones {
		if !slices.Contains(ms.Categories, cat) {
			continue
		}
		// A stage written in full belongs to that pipeline only; a short one to the milestone's first pipeline.
		match := func(s spaStage) bool {
			if strings.Contains(s.ID, ":") {
				return s.ID == stageID
			}
			return s.ID == short && cat == ms.Categories[0]
		}
		for i, s := range ms.Steps {
			if match(s) {
				return SPAPlace{Milestone: mi, Index: i, Total: len(ms.Steps), Main: cat == ms.Categories[0], SPAStep: s.SPAStep}, true
			}
		}
		for _, s := range ms.Ends {
			if match(s) {
				return SPAPlace{Milestone: mi, Index: -1, Total: len(ms.Steps), Main: cat == ms.Categories[0], SPAStep: s.SPAStep}, true
			}
		}
	}
	return SPAPlace{}, false
}

package crm

// After how many days in a stage a student counts as late, or a queue's student as waiting long (Settings → Rules →
// Days). One number for all, and a number of its own for the stages that need one; 0 = never, for stages where people
// are meant to stay. The dashboard shows it (apps/admin/web/stageDays.ts).

import (
	"errors"
	"regexp"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

type stageDays struct {
	Days   int            `json:"days"`
	Stages map[string]int `json:"stages"`
}

func (s stageDays) of(stage string) int {
	if n, ok := s.Stages[stage]; ok {
		return n
	}
	return s.Days
}

// backlogStages: students sit here for months and nobody has to act: those studying at the academy (as a class and as
// possible applicants) and those studying in Korea, semester by semester.
var backlogStages = []string{
	"C5:UC_QRD8L1", "C7:UC_CRYD6T", "C9:UC_GUHVWY",
	"DT1038_15:NEW", "DT1038_15:PREPARATION", "DT1038_15:CLIENT", "DT1038_15:UC_CRC79P",
	"DT1038_29:NEW", "DT1038_29:PREPARATION", "DT1038_29:CLIENT", "DT1038_29:UC_0UIEOA",
	"DT1038_49:NEW", "DT1038_49:PREPARATION", "DT1038_49:CLIENT", "DT1038_49:UC_SXEF2R",
	"DT1038_51:NEW", "DT1038_51:PREPARATION", "DT1038_51:CLIENT", "DT1038_51:UC_29SLL2",
	"DT1038_53:NEW", "DT1038_53:PREPARATION", "DT1038_53:CLIENT", "DT1038_53:UC_THTGLD",
	"DT1038_55:NEW", "DT1038_55:PREPARATION", "DT1038_55:CLIENT", "DT1038_55:UC_TOD1DX",
	"DT1042_43:NEW", "DT1042_43:UC_B2PLD6", "DT1042_43:UC_NO8FO5", "DT1042_43:UC_75D61X",
	"DT1042_43:UC_F7CJBG", "DT1042_43:UC_HV72R8", "DT1042_43:UC_5XGBMF", "DT1042_43:UC_ZRMNIE",
}

var stageIDShape = regexp.MustCompile(`^(C\d+|DT\d+_\d+):[A-Z0-9_]+$`)

var stageDaysSetting = orgset.Table(orgset.Def{Key: "times.stage_days", Group: "times",
	Label: orgset.Text{MN: "Хэд хоноход хоцорсон гэж тооцох вэ", EN: "When a student counts as late", KO: "지연으로 보는 기준일"},
	Hint: orgset.Text{
		MN: "Нэг үе шатанд ингэж олон хоновол шар, долоо хоногоор давбал улаанаар гарна.",
		EN: "After this many days in one stage they turn yellow, a week later red."},
}, "stage_days", func() stageDays {
	d := stageDays{Days: 7, Stages: map[string]int{}}
	for _, s := range backlogStages {
		d.Stages[s] = 0
	}
	return d
}(), func(v stageDays) error {
	if v.Days < 1 || v.Days > 365 {
		return errors.New("1–365 хоног байна.") //nolint:staticcheck // shown to the person as it is
	}
	for s, n := range v.Stages {
		if !stageIDShape.MatchString(s) || n < 0 || n > 365 {
			return errors.New("0–365 хоног байна.") //nolint:staticcheck // shown to the person as it is
		}
	}
	return nil
})

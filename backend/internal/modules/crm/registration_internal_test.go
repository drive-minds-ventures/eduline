package crm

import (
	"reflect"
	"testing"
	"time"
)

func TestRegistrationDates(t *testing.T) {
	now := time.Date(2027, 1, 10, 10, 0, 0, 0, ulaanbaatar)
	reg := map[string]string{"applicationNo": "A-17", "appliedAt": "2027-01-05", "interviewAt": "2027-01-15T10:30", "examAt": "2027-01-08"}
	for _, c := range []struct {
		name, stage string
		reg         map[string]string
		want        []appDetail
	}{
		{"the interview's day and time", "DT1050_27:CLIENT", reg, []appDetail{
			{"Бүртгэлийн дугаар", "A-17"}, {"Бүртгэл илгээсэн", "1-р сарын 5"}, {"Ярилцлага", "1-р сарын 15, 10:30"}}},
		{"no interview date yet", "DT1050_27:CLIENT", nil, []appDetail{{"Ярилцлага", "өдрийг зөвлөх тань удахгүй оруулна"}}},
		{"no exam date yet", "DT1050_27:UC_O5ALGL", nil, []appDetail{{"Шалгалт", "өдрийг зөвлөх тань удахгүй оруулна"}}},
		{"D2 Mongolia's interview", "DT1046_25:CLIENT", nil, []appDetail{{"Ярилцлага", "өдрийг зөвлөх тань удахгүй оруулна"}}},
		{"a failed application", "DT1050_27:FAIL", reg, []appDetail{}},
		{"property pledge", "DT1042_21:UC_41LF8J", nil, []appDetail{{"Гэрээ", propertyHow}}},
		{"another pipeline", "DT1042_19:CLIENT", reg, []appDetail{}},
	} {
		if got := stepDetails(Snapshot(), c.stage, c.reg, now); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}

	school := "Инха"
	got := registrationKeyDates(Snapshot(), "DT1050_27:CLIENT", &school, reg, now)
	if len(got) != 1 || got[0].Date != "2027-01-15" || deref(got[0].Time) != "10:30" || got[0].Days != 5 || deref(got[0].School) != school {
		t.Errorf("key dates: %+v", got) // the exam is over
	}
	if got := registrationKeyDates(Snapshot(), "DT1050_27:FAIL", &school, reg, now); len(got) != 0 {
		t.Errorf("a failed application: %+v", got)
	}
}

// The stages these rules name are on the portal.
func TestRegistrationStagesExist(t *testing.T) {
	stages := append([]string{}, propertyStages...)
	for _, d := range registrationDates {
		stages = append(stages, d.stages...)
	}
	for _, id := range stages {
		if Snapshot().StageOf(id) == nil {
			t.Errorf("no stage %s", id)
		}
	}
}

package crm

import (
	"slices"
	"testing"
)

// Every stage of a shown pipeline has a step for the student, every step is a real stage, and the outcome
// matches Bitrix24's semantics (a success or failure stage ends the milestone; a process stage doesn't).
func TestSPAStepsCoverThePortal(t *testing.T) {
	p := Snapshot()
	for _, proc := range SPAProcesses {
		for _, ms := range proc.Milestones {
			n := 0
			for _, cat := range ms.Categories {
				pipe := p.PipelineOf(proc.EntityTypeID, cat)
				if pipe == nil {
					t.Fatalf("%d:%d is not on the portal", proc.EntityTypeID, cat)
				}
				for _, s := range pipe.Stages {
					n++
					place, ok := SPAStepOf(s.ID)
					if !ok {
						t.Errorf("%s (%s) has no step", s.ID, s.Name)
						continue
					}
					if ended := place.Index < 0; ended != (s.Semantics != "process") {
						t.Errorf("%s (%s, %s): ended=%v", s.ID, s.Name, s.Semantics, ended)
					}
					if place.Index >= 0 && place.Outcome != "" && place.Outcome != OutcomeAccepted {
						t.Errorf("%s: a step under way can only be accepted, got %q", s.ID, place.Outcome)
					}
				}
			}
			if want := len(ms.Steps) + len(ms.Ends); n != want {
				t.Errorf("%d %s: %d stages on the portal, %d in the table", proc.EntityTypeID, ms.Key, n, want)
			}
		}
	}
	if _, ok := SPAStepOf("DT1042_47:NEW"); ok {
		t.Error("the phone pipeline is not shown")
	}
}

func TestBuildTracks(t *testing.T) {
	s := func(v string) *string { return &v }
	at := func(stage string) SPAPlace {
		p, ok := SPAStepOf(stage)
		if !ok {
			t.Fatalf("no step for %s", stage)
		}
		return p
	}
	it := func(et int, id int64, stage, school, moved string) spaItem {
		var sc *string
		if school != "" {
			sc = s(school)
		}
		return spaItem{et: et, id: id, stage: stage, movedAt: moved, school: sc, place: at(stage)}
	}

	// D2 Seoul: each school has Mongolia's papers (33) and the application (27). Ёнсэй needs papers fixed while its
	// application waits on the school; Корё went with another school; Сөүл was chosen and moved on to 35.
	tracks := buildTracks([]spaItem{
		it(1050, 1, "DT1050_33:UC_0E6F5U", "Ёнсэй", "2026-12-01"),
		it(1050, 2, "DT1050_27:UC_658QFR", "Ёнсэй", "2026-12-02"),
		it(1050, 3, "DT1050_27:UC_OW1CBD", "Корё", "2026-12-03"),
		it(1050, 4, "DT1050_33:SUCCESS", "Сөүл", "2026-11-01"),
		it(1050, 5, "DT1050_27:SUCCESS", "Сөүл", "2026-12-04"),
		it(1050, 6, "DT1050_35:NEW", "Сөүл", "2026-12-05"),
	})
	if len(tracks) != 1 || tracks[0].Process != 1050 {
		t.Fatalf("tracks: %+v", tracks)
	}
	tr := tracks[0]
	if tr.Current != 1 || tr.Finished {
		t.Errorf("current %d finished %v", tr.Current, tr.Finished)
	}
	names := []string{}
	for _, a := range tr.Applications {
		names = append(names, deref(a.School))
	}
	if !slices.Equal(names, []string{"Ёнсэй", "Сөүл", "Корё"}) {
		t.Fatalf("order: %v", names)
	}
	yonsei, seoul, korea := tr.Applications[0], tr.Applications[1], tr.Applications[2]
	if yonsei.Key != "1050:1" || deref(yonsei.Action) != "documents" || len(yonsei.Items) != 2 {
		// both under way: what the student must do (fix the papers) wins over waiting on the school
		t.Errorf("Ёнсэй: %+v", yonsei)
	}
	if seoul.Key != "1050:6" || seoul.Milestone != 1 || deref(seoul.Action) != "pay" {
		t.Errorf("Сөүл: %+v", seoul)
	}
	if deref(korea.Outcome) != OutcomeNotChosen {
		t.Errorf("Корё: %+v", korea)
	}

	// The school said no while Mongolia's papers are still open: the student sees the answer, not "your turn".
	tracks = buildTracks([]spaItem{it(1050, 1, "DT1050_33:UC_0E6F5U", "Ёнсэй", "2026-12-05"), it(1050, 2, "DT1050_27:FAIL", "Ёнсэй", "2026-12-04")})
	if a := tracks[0].Applications[0]; deref(a.Outcome) != OutcomeRejected || a.WaitingOn != nil || len(a.Items) != 2 {
		t.Errorf("rejected with papers open: %+v", a)
	}

	// Сургалт: one track, one application, finished when the last level is done.
	tracks = buildTracks([]spaItem{it(1038, 7, "DT1038_55:SUCCESS", "", "")})
	if len(tracks) != 1 || len(tracks[0].Applications) != 1 || !tracks[0].Finished || tracks[0].Current != 5 {
		t.Fatalf("training: %+v", tracks)
	}
}

// The test accounts past the contract: every fixture stage is a real step, and each profile gets one track.
func TestDemoApplications(t *testing.T) {
	for key, items := range demoApplications {
		for _, d := range items {
			if _, ok := SPAStepOf(d.stage); !ok {
				t.Errorf("%s: %s has no step", key, d.stage)
			}
		}
	}
	for _, c := range [][2]string{{"academy", "mn"}, {"language", "mn"}, {"higher", "mn"}, {"higher", "kr"}} {
		if tr := buildTracks(demoSPAItems(c[0], c[1])); len(tr) != 1 || len(tr[0].Applications) == 0 {
			t.Errorf("%v: %+v", c, tr)
		}
	}
	kr := buildTracks(demoSPAItems("higher", "kr"))[0]
	if kr.Process != 1050 || kr.Current != 1 || len(kr.Applications) != 2 {
		t.Errorf("Seoul: %+v", kr)
	}
}

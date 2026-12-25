package crm

// What the student reads at each step, and whose turn it is, as the company set it (Settings → Rules, "messages.steps").
// spa_steps.go has the defaults; everything that tells a student about a step goes by StepsNow, the app's list of
// applications and the alert on a move alike.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

// StepWords are a changed step: "" keeps the default.
type StepWords struct {
	Label     string `json:"label"`
	WaitingOn string `json:"waitingOn"` // WaitYou | WaitUs | WaitThem
}

var stepsSetting = orgset.Table(orgset.Def{Key: "messages.steps", Group: "messages",
	Label: orgset.Text{MN: "Сурагчид апп дээрээ юу уншдаг вэ", EN: "What students read at each step", KO: "단계별 학생 앱 문구"},
	Hint: orgset.Text{MN: "Алхам бүрийн үг, хэний ээлж болохыг эндээс өөрчилнө. «Сурагчийн ээлж» болговол шилжихэд нь мэдэгдэл очно.",
		EN: "Change the words of a step and whose turn it is. A step that is the student's turn sends them an alert when they reach it.",
		KO: "단계별 문구와 누구의 차례인지 바꿉니다. 학생 차례인 단계는 도달 시 알림이 갑니다."}},
	"studentSteps", map[string]StepWords{}, func(v map[string]StepWords) error {
		for id, w := range v {
			place, ok := SPAStepOf(id)
			if !ok {
				return errors.New("Ийм алхам алга: " + id) //nolint:staticcheck // shown to the person as it is
			}
			if n := utf8.RuneCountInString(strings.TrimSpace(w.Label)); w.Label != "" && (n < 2 || n > 80) {
				return errors.New("Алхмын үг 2–80 тэмдэгт байна.") //nolint:staticcheck // shown to the person as it is
			}
			switch w.WaitingOn {
			case "":
			case WaitYou, WaitUs, WaitThem:
				if place.Index < 0 {
					return errors.New("Дууссан алхамд хэний ээлж гэж байхгүй.") //nolint:staticcheck // shown to the person as it is
				}
			default:
				return errors.New("Хэний ээлж болохыг сонгоно уу.") //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})

// Steps answers like SPAStepOf, with the company's changes on top.
type Steps struct{ changed map[string]StepWords }

type settingReader interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func StepsNow(ctx context.Context, q settingReader) (Steps, error) {
	v, err := stepsSetting.Get(ctx, q)
	return Steps{changed: v}, err
}

func (s Steps) Of(stageID string) (SPAPlace, bool) {
	p, ok := SPAStepOf(stageID)
	w, changed := s.changed[stageID]
	if !ok || !changed {
		return p, ok
	}
	if l := strings.TrimSpace(w.Label); l != "" {
		p.Label = l
	}
	if w.WaitingOn != "" && w.WaitingOn != p.WaitingOn {
		p.WaitingOn = w.WaitingOn
		if w.WaitingOn == WaitYou {
			p.Quiet = false // now there is something for the student to do
		}
	}
	return p, true
}

type stepRow struct {
	StageID   string `json:"stageId"`
	Staff     string `json:"staffName"` // the stage's name in Bitrix24
	Label     string `json:"label"`
	WaitingOn string `json:"waitingOn"`
	Ended     bool   `json:"ended"`
	Alert     bool   `json:"alert"` // an alert goes out when the student gets here
}

type stepGroup struct {
	Process   int       `json:"process"`
	Title     string    `json:"title"`
	Milestone string    `json:"milestone"`
	Steps     []stepRow `json:"steps"`
}

// GET /admin/v1/crm/student-steps: every step a student can be shown after the contract, with its default words; what
// the company changed is the setting itself.
func (m *Module) studentSteps(w http.ResponseWriter, r *http.Request) error {
	portal := m.portalNow(r.Context(), false).Portal
	groups := []stepGroup{}
	for _, p := range SPAProcesses {
		title := p.Title
		switch p.EntityTypeID {
		case spD2MN:
			title += " (Монголоос)"
		case 1050:
			title += " (Солонгосоос)"
		}
		for _, ms := range p.Milestones {
			g := stepGroup{Process: p.EntityTypeID, Title: title, Milestone: ms.Title}
			add := func(list []spaStage, ended bool) {
				for _, s := range list {
					id := s.fullID(p.EntityTypeID, ms.Categories[0])
					row := stepRow{StageID: id, Label: s.Label, WaitingOn: s.WaitingOn, Ended: ended, Alert: !s.Quiet}
					if st := portal.StageOf(id); st != nil {
						row.Staff = st.Name
					}
					g.Steps = append(g.Steps, row)
				}
			}
			add(ms.Steps, false)
			add(ms.Ends, true)
			groups = append(groups, g)
		}
	}
	return httpx.OK(w, map[string]any{"groups": groups})
}

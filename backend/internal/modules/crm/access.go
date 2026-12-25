package crm

// Who sees which sensitive data, as admins set it (Settings → Rules → Access). The defaults are what each team needs
// for its job (apps/admin/shared/teams.ts). Admins, managers of the consultant teams and directors see all of it
// whatever the table says (EditsAll): they must be able to do anyone's work.

import (
	"errors"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

var sensitiveSetting orgset.Setting[map[string][]string]

// declareAccess runs once the teams are read (rules.go init): the defaults come from them.
func declareAccess() {
	fallback := map[string][]string{}
	for _, t := range rules.Teams {
		fallback[t.ID] = append([]string{}, t.Sensitive...)
	}
	sensitiveSetting = orgset.Table(orgset.Def{Key: "access.sensitive", Group: "access",
		Label: orgset.Text{MN: "Хувийн мэдээллийг аль баг харах", EN: "Which team sees personal data", KO: "팀별 개인정보 열람"},
		Hint: orgset.Text{
			MN: "Паспорт, данс, нууц үг, цагаачлал, хөрөнгийн мэдээллийг зөвхөн ажилд нь хэрэгтэй баг харна. Админ, зөвлөх багийн менежер, удирдлага үргэлж бүгдийг харна.",
			EN: "Only the teams that need it see passport, bank, password, immigration and property data. Admins, managers of consultant teams and directors always see all of it."},
	}, "sensitive_matrix", fallback, func(v map[string][]string) error {
		for team, groups := range v {
			if TeamByID(team) == nil {
				return errors.New("Ийм баг алга: " + team) //nolint:staticcheck // shown to the person as it is
			}
			for i, g := range groups {
				if !slices.Contains(allGroups, g) || slices.Contains(groups[:i], g) {
					return errors.New("Мэдээллийн төрөл буруу байна.") //nolint:staticcheck // shown to the person as it is
				}
			}
		}
		return nil
	})
}

// groupsOf is what the person sees by the table; a team it leaves out goes by its default.
func groupsOf(matrix map[string][]string, p Persona) []string {
	p.Sensitive = nil
	if EditsAll(p) {
		return slices.Clone(allGroups)
	}
	out := []string{}
	for _, id := range p.Teams {
		groups, ok := matrix[id]
		if t := teamByID[id]; !ok && t != nil {
			groups = t.Sensitive
		}
		for _, g := range groups {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
	}
	return out
}

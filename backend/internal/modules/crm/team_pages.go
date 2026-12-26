package crm

// Which team has which page on its menu, as admins and directors set it (Settings → Rules → Access). The pages here are
// the ones not every team needs; the rest of the menu follows from the team's work (apps/admin/web/pages.tsx).
//
// A tick shows the page in that team's workspace and gives nobody data they lack: what a page reads is checked where it
// is read, and a page lists only the teams the server answers. The one tick that is access is "customers": who may work
// the customer centre's lists (CustomerSides).

import (
	"errors"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
)

const (
	pageKT        = "kt"
	pageCustomers = "customers"

	forAll      = "all"      // everyone in the team
	forManagers = "managers" // only its managers
)

// teamPages is page → team → forAll, forManagers or "" (not on its menu).
type teamPages map[string]map[string]string

// ownPage: the page a team's work is. It can't be taken from them, or they would open an empty workspace.
var ownPage = map[string]string{pageKT: "kt", pageCustomers: "cc"}

// defaultPages lists every page and the teams that may have it. KT is only the KT agent's (accounting may open the
// bills, but has no line for them unless ticked); the customer centre's list is also the D2 Korea manager's, who
// works Seoul's.
var defaultPages = teamPages{
	pageKT: {"kt": forAll, "acc_mn": "", "acc_kr": ""},
	pageCustomers: {"cc": forAll, "d2kr": forManagers, "d2mn": "", "d4mn": "", "surgalt": "", "acc_mn": "", "acc_kr": "",
		"docs": "", "fr": "", "deposit": "", "mgmt": ""},
	"shipping":     {"docs": forAll, "d2mn": forAll, "d2kr": forAll},
	"arrivals":     {"d2mn": forAll, "d4mn": forAll, "d2kr": forAll, "fr": forAll, "mgmt": forAll},
	"universities": {"d2mn": forAll, "d2kr": forAll, "mgmt": forAll, "acc_mn": forAll, "acc_kr": forAll},
	"files": {"cc": forAll, "d2mn": forAll, "d2kr": forAll, "d4mn": forAll, "surgalt": forAll, "acc_mn": forAll, "acc_kr": forAll,
		"docs": forAll, "fr": forAll, "deposit": forAll, "mgmt": forAll, "kt": forAll},
	"training": {"surgalt": forAll},
}

var pageOrder = []string{pageCustomers, pageKT, "shipping", "arrivals", "universities", "files", "training"}

var pagesSetting = orgset.Table(orgset.Def{Key: "access.pages", Group: "access", Managers: true, Team: "mgmt",
	Label: orgset.Text{MN: "Аль баг аль цэсийг харах", EN: "Which team sees which page", KO: "팀별 메뉴"},
	Hint: orgset.Text{
		MN: "Баг бүрийн цэсэнд юу гарахыг эндээс сонгоно. Админ бусад багийн хуудсыг дээд хайлтаар, эсвэл тэр багийн орон зайд шилжээд нээнэ.",
		EN: "Choose what is on each team’s menu. Admins open another team’s page from the search at the top, or by switching to that team’s workspace.",
		KO: "팀별 메뉴에 표시할 페이지를 정합니다. 관리자는 상단 검색이나 해당 팀 작업 공간에서 다른 팀의 페이지를 열 수 있습니다."},
}, "team_pages", defaultPages, checkPages)

func checkPages(v teamPages) error {
	for page, teams := range v {
		known, ok := defaultPages[page]
		if !ok {
			return errors.New("Ийм хуудас алга: " + page) //nolint:staticcheck // shown to the person as it is
		}
		for team, who := range teams {
			if _, ok := known[team]; !ok {
				return errors.New("Энэ багт энэ хуудсыг өгөх боломжгүй.") //nolint:staticcheck // shown to the person as it is
			}
			if !slices.Contains([]string{"", forAll, forManagers}, who) || (ownPage[page] == team && who != forAll) {
				return errors.New("Багийн өөрийн үндсэн хуудсыг хааж болохгүй.") //nolint:staticcheck // shown to the person as it is
			}
		}
	}
	return nil
}

// whoSees is the setting's word on a page for a team; what it leaves out goes by the default.
func (v teamPages) whoSees(page, team string) string {
	if who, ok := v[page][team]; ok {
		return who
	}
	return defaultPages[page][team]
}

// pageFor: is the page on this person's menu in that team's workspace? An admin sees what the team sees.
func pageFor(p Persona, page, team string) bool {
	switch p.Pages.whoSees(page, team) {
	case forAll:
		return true
	case forManagers:
		return IsManager(p)
	}
	return false
}

// menuOf lists, per workspace the person has, the pages of the table on its menu. Someone an admin gave a customer centre
// list by name (Settings → Staff) has it in their own workspaces when no team of theirs does.
func menuOf(p Persona, teams []teamOut) map[string][]string {
	out := map[string][]string{}
	customers := false
	for _, t := range teams {
		out[t.ID] = []string{}
		for _, page := range pageOrder {
			if pageFor(p, page, t.ID) && (page != pageCustomers || len(CustomerSides(p)) > 0) {
				out[t.ID] = append(out[t.ID], page)
				customers = customers || page == pageCustomers
			}
		}
	}
	if p.Role != RoleAdmin && !customers && len(CustomerSides(p)) > 0 {
		for _, t := range teams {
			out[t.ID] = append(out[t.ID], pageCustomers)
		}
	}
	return out
}

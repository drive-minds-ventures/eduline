package crm

// KT's own person (KTOutsider) is not Eduline's staff. Of the staff API they reach only what the KT workspace is made of
// (outsiderPaths); every other route answers 403, a route added later too until it is listed here. The routes listed
// still check who may read what, as for anyone.

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

var outsiderPaths = regexp.MustCompile(`^/admin/v1/(` + strings.Join([]string{
	`me`,
	`kt(/.*)?`,
	// The students who asked for KT (KTStudents); not their contract or parents.
	`students(/[^/]+)?`,
	// Their queue of number requests: the two KT pipelines (perms.go), with the fields of outsiderFields.
	`crm/(me|portal|users|list-options/[^/]+|records|search|mywork|views(/[^/]+)?|unsent(/[^/]+(/retry)?)?|bitrix/disconnect)`,
	`crm/record/[^/]+/[^/]+(/(pull|contact|stage|note|file/.+))?`,
	`crm/app/(access|record/[^/]+/[^/]+)`, // whether the student uses the app; not the chat with their consultant
	// What waits for them: their own bell, to-dos, tasks and the KT chat's alerts.
	`crm/(activity(/seen)?|todos(/.*)?)`, `chat/alerts`, `tasks(/.*)?`,
	// Writing to Eduline's people, and files given to them by name.
	`team-chat/.*`, `files(/(recipients|upload|folders|nodes/.+))?`,
	`search`,   // finds only the students who asked for KT (modules/search)
	`settings`, // office hours only (modules/settings)
	`change-requests`,
}, "|") + `)$`)

// OutsiderGate stops KT's own people at every route outside outsiderPaths. It goes by who is signed in, so an admin
// viewing the dashboard as KT is not stopped.
func OutsiderGate(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return guard(func(r *http.Request) (bool, error) {
		if outsiderPaths.MatchString(strings.TrimSuffix(r.URL.Path, "/")) {
			return true, nil
		}
		who := auth.MustFrom(r.Context())
		if who.StaffRole == auth.RoleAdmin {
			return true, nil
		}
		var p Persona
		err := pool.QueryRow(r.Context(), `select dashboard_role, teams from app.staff_members where account_id = $1`, who.AccountID).Scan(&p.Role, &p.Teams)
		if db.IsNoRows(err) {
			return false, nil
		}
		return !KTOutsider(p), err
	})
}

// outsiderFields: what KT's person sees of a student's item in their pipelines, besides the system fields: the number,
// and what tells who the student is, where they study and when they fly. The item is a copy of the student's whole file
// (family, bank, visa, Eduline's fees), which is not KT's.
var outsiderFields = map[int][]string{
	spD4: {ktSimField, ktFlightField, "UF_CRM_9_1788082690" /* flight number */, "UF_CRM_9_1787655637" /* school */, "UF_CRM_9_1787546589", /* programme */
		"UF_CRM_9_KR_NUMBER", "UF_CRM_9_KR_CARRIER", "UF_CRM_9_KR_NUM_FEE", "UF_CRM_9_KR_NUM_DATE"},
	spD2MN: {ktWantField, "UF_CRM_11_1785406270" /* school */, "UF_CRM_11_1788612375", /* programme */
		"UF_CRM_11_KR_NUMBER", "UF_CRM_11_KR_CARRIER", "UF_CRM_11_KR_NUM_FEE", "UF_CRM_11_KR_NUM_DATE"},
}

func hiddenFromOutsider(et int, code string) bool {
	return et != 3 && strings.HasPrefix(code, "UF_") && !slices.Contains(outsiderFields[et], code)
}

// portalForOutsider is the portal's description with only the fields KT's person sees, so no screen offers the others.
func portalForOutsider(p Portal, who Persona) Portal {
	fields := make(map[string]map[string]*FieldDef, len(p.Fields))
	for et, defs := range p.Fields {
		id, _ := strconv.Atoi(et)
		hidden := HiddenFor(&p, who, id)
		fields[et] = map[string]*FieldDef{}
		for code, d := range defs {
			if !hidden[code] {
				fields[et][code] = d
			}
		}
	}
	p.Fields = fields
	return p
}

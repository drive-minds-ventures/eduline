package crmsync_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// Lists answered from our copy keep to the person's own students too, whoever they ask for.
func TestCopyListsOnlyOwnStudents(t *testing.T) {
	s := openSaver(t, "all")
	owners := get[[]int64](t, s.env, `select array(select distinct (fields->>'assignedById')::bigint from app.crm_records
		where entity_type_id = 2 and (fields->>'categoryId')::int = 7 and coalesce(fields->>'assignedById', '0') <> '0' order by 1)`)
	if len(owners) < 2 {
		t.Fatalf("the demo has one consultant: %v", owners)
	}
	id, _ := s.SeedStaff(t, auth.RoleConsultant)
	s.Exec(t, `update app.staff_members set dashboard_role = 'staff', teams = '{d2mn}', bitrix_user_id = $2 where account_id = $1`, id, owners[0])
	tok := s.Token(t, id)
	for _, q := range []string{"", fmt.Sprintf("&assignedTo=%d", owners[1])} {
		w := s.Do(t, "GET", "/admin/v1/crm/records?team=d2mn&active=0"+q, tok, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), fmt.Sprintf(`"assignedById":%d`, owners[0])) {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
		for _, o := range owners[1:] {
			if strings.Contains(w.Body.String(), fmt.Sprintf(`"assignedById":%d,`, o)) {
				t.Fatalf("%s: a consultant lists %d's students", q, o)
			}
		}
	}
}

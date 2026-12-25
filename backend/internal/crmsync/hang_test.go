package crmsync_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
)

// hangs is Bitrix24 taking a request and never answering.
type hangs struct{}

func (hangs) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// A hanging Bitrix24 holds the student's card and a consultant's chat list for BriefWait (4 seconds, half a one here), not for four tries of 20
// seconds each, and both still show what our copy has.
func TestStaffPagesDoNotWaitForAHangingBitrix(t *testing.T) {
	p := openPair(t, func(o *bitrix.Options) { o.BriefWait = 500 * time.Millisecond })
	deal := get[int64](t, p.env, `select min(id) from app.crm_records where entity_type_id = 2 and deleted_at is null
		and fields->>'categoryId' in ('3', '5', '7', '9') and coalesce(fields->>'contactId', '0') <> '0'
		and coalesce(fields->>'assignedById', '0') <> '0'`)
	field := func(name string) int64 {
		return get[int64](t, p.env, `select (fields->>$2)::bigint from app.crm_records where entity_type_id = 2 and id = $1`, deal, name)
	}
	owner, contact := field("assignedById"), field("contactId")

	student, _ := p.SeedStudent(t, "test", "hang")
	p.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1`, contact)
	p.Exec(t, `update app.students set bitrix_deal_id = $2, bitrix_contact_id = $3, group_id = 'higher' where account_id = $1`, student, deal, contact)
	if w := p.Do(t, "POST", "/v1/chat/messages", p.Token(t, student), map[string]string{"body": "Сайн байна уу"}); w.Code != 201 {
		t.Fatalf("student's message: %d %s", w.Code, w.Body)
	}
	p.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, owner)
	consultant, _ := p.SeedStaff(t, auth.RoleConsultant)
	p.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, consultant, owner)

	for _, x := range []struct{ name, path, token, shows string }{
		{"card", fmt.Sprintf("/admin/v1/crm/record/2/%d", deal), p.staff(t, "admin", 1), fmt.Sprintf(`"contact":{"id":%d`, contact)},
		{"chat list", "/admin/v1/chat/conversations?studentId=" + student, p.Token(t, consultant), student},
	} {
		p.portal.portal = hangs{}
		p.portal.requests()
		start := time.Now()
		w := p.Do(t, "GET", x.path, x.token, nil)
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s took %s", x.name, took.Round(time.Second))
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), x.shows) {
			t.Errorf("%s: %d, %q not in %.400s", x.name, w.Code, x.shows, w.Body)
		}
		if p.portal.requests() == 0 {
			t.Errorf("%s asked Bitrix24 nothing: the test shows nothing", x.name)
		}
	}
}

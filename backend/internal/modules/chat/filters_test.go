package chat_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

type inboxItem struct {
	ID, StudentID, StudentName string
	Unread                     int
	Context                    *struct {
		Phase, StageID, StageName string
		SchoolID, SchoolName      *string
		Picked                    *bool
		DealID                    *int64
	}
}

type inboxPage struct {
	Items            []inboxItem
	NextCursor       *string
	FiltersAvailable bool
}

type named struct {
	ID, Name, Phase, Program string
	Count                    int
}

type filterCounts struct {
	Available                 bool
	Total, Unread             int
	Phases, Picked            map[string]int
	Stages, Schools, Programs []named
}

func readInbox(t *testing.T, env *testutil.Env, tok, query string) inboxPage {
	t.Helper()
	r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations?"+query, tok, nil)
	var p inboxPage
	if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &p) != nil {
		t.Fatalf("inbox %s: %d %s", query, r.Code, r.Body)
	}
	return p
}

func readFilters(t *testing.T, env *testutil.Env, tok string) filterCounts {
	t.Helper()
	r := env.Do(t, http.MethodGet, "/admin/v1/chat/filters", tok, nil)
	var f filterCounts
	if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &f) != nil {
		t.Fatalf("filters: %d %s", r.Code, r.Body)
	}
	return f
}

// copied opens a server whose copy of the CRM is on and filled from the demo portal.
func copied(t *testing.T) *testutil.Env {
	t.Helper()
	env := testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.CRMMirror, c.BitrixAppToken = true, "app-token" })
	if done, err := crmsync.New(env.Deps).Run(context.Background(), time.Minute); err != nil || !done {
		t.Fatalf("copy of the CRM: done %v, err %v", done, err)
	}
	return env
}

type crmRow struct {
	et, id, deal, category int
	stage                  string
	schools                []string
}

// chatStudent is a student with a chat and their records in our copy. n keeps the ids of one test apart from another's.
func chatStudent(t *testing.T, env *testutil.Env, n int64, name, program string, owner int64, rows ...crmRow) string {
	t.Helper()
	student, _ := env.SeedStudent(t, name, "Filter")
	contact, deal := 800_000_000+n, int64(0)
	env.Exec(t, `update app.students set bitrix_contact_id = null, bitrix_deal_id = null where bitrix_contact_id = $1`, contact)
	env.Exec(t, `delete from app.crm_application_facets where contact_id = $1`, contact)
	for _, r := range rows {
		id, parent := n*100+800_000_000+int64(r.id), (*int64)(nil)
		if r.et == 2 {
			deal = id
			env.Exec(t, `insert into app.crm_records (entity_type_id, id, fields, updated_at) values (2, $1, $2, now())
				on conflict (entity_type_id, id) do update set fields = excluded.fields, deleted_at = null`,
				id, map[string]any{"id": id, "contactId": contact, "assignedById": owner, "categoryId": r.category, "stageId": r.stage})
		} else if r.deal != 0 {
			p := n*100 + 800_000_000 + int64(r.deal)
			parent = &p
		}
		schools := r.schools
		if schools == nil {
			schools = []string{}
		}
		env.Exec(t, `insert into app.crm_application_facets (entity_type_id, record_id, contact_id, parent_deal_id, category_id, stage_id, assigned_by_id, school_keys, school_names)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $8) on conflict (entity_type_id, record_id) do update set contact_id = excluded.contact_id,
			parent_deal_id = excluded.parent_deal_id, stage_id = excluded.stage_id, school_keys = excluded.school_keys, school_names = excluded.school_names`,
			r.et, id, contact, parent, r.category, r.stage, owner, schools)
	}
	env.Exec(t, `update app.students set group_id = $2, bitrix_contact_id = $3, bitrix_deal_id = nullif($4::bigint, 0) where account_id = $1`, student, program, contact, deal)
	env.Exec(t, `delete from app.student_programs where student_id = $1`, student)
	// Straight into the tables: a message sent through the API leaves a notification job for the other tests to run.
	env.Exec(t, `with c as (insert into app.conversations (student_id, program, last_message_at) values ($1, $2, clock_timestamp()) returning id)
		insert into app.messages (conversation_id, sender_id, body) select id, $1, 'Сайн байна уу' from c`, student, program)
	return student
}

func seedOwner(t *testing.T, env *testutil.Env, bitrixID int64) string {
	t.Helper()
	id, _ := env.SeedStaff(t, auth.RoleConsultant)
	env.Exec(t, `update app.staff_members set bitrix_user_id = null where bitrix_user_id = $1`, bitrixID)
	env.Exec(t, `update app.staff_members set bitrix_user_id = $2 where account_id = $1`, id, bitrixID)
	env.Exec(t, `update app.crm_records set fields = jsonb_set(fields, '{assignedById}', '1') where entity_type_id = 2 and fields->>'assignedById' = $1::text`, fmt.Sprint(bitrixID))
	return env.Token(t, id)
}

func names(p inboxPage) string {
	out := []string{}
	for _, c := range p.Items {
		out = append(out, strings.TrimPrefix(c.StudentName, "Filter "))
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func TestInboxJourneyFilters(t *testing.T) {
	env := copied(t)
	const owner = 880_001
	tok := seedOwner(t, env, owner)
	other := seedOwner(t, env, owner+1)

	// D2 Korea: before the contract, none picked; picked in the deal; picked in the app only; declined in the app.
	chatStudent(t, env, 1, "KrNone", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:PREPARATION"})
	chatStudent(t, env, 2, "KrDeal", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:EXECUTING", schools: []string{"tst-a", "tst-b"}})
	inApp := chatStudent(t, env, 3, "KrApp", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:NEW"})
	declined := chatStudent(t, env, 4, "KrDeclined", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:NEW"})
	env.Exec(t, `insert into app.schools (slug, name, city) values ('tst-app', 'App School', 'Seoul') on conflict (slug) do nothing`)
	for s, status := range map[string]string{inApp: "pending", declined: "declined"} {
		env.Exec(t, `insert into app.student_school_choices (student_id, rank, school_id, status) select $1, 1, id, $2 from app.schools where slug = 'tst-app'`, s, status)
	}
	// After the contract: two universities at different stages, and one refused that no longer counts as where they are.
	chatStudent(t, env, 5, "KrAfter", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:WON", schools: []string{"tst-old"}},
		crmRow{et: 1050, id: 2, deal: 1, category: 27, stage: "DT1050_27:CLIENT", schools: []string{"tst-a"}},
		crmRow{et: 1050, id: 3, category: 27, stage: "DT1050_27:PREPARATION", schools: []string{"tst-b"}},
		crmRow{et: 1050, id: 4, category: 27, stage: "DT1050_27:FAIL", schools: []string{"tst-c"}},
		// Another deal's application, and another program's: neither is this chat's.
		crmRow{et: 1050, id: 5, deal: 99, category: 27, stage: "DT1050_27:NEW", schools: []string{"tst-x"}},
		crmRow{et: 1042, id: 6, category: 43, stage: "DT1042_43:NEW", schools: []string{"tst-x"}})
	// D2 Mongolia with the visa done and a Korean number being ordered, D4 with every application closed, the academy.
	chatStudent(t, env, 6, "MnVisa", "higher", owner, crmRow{et: 2, id: 1, category: 7, stage: "C7:WON"},
		crmRow{et: 1046, id: 2, category: 31, stage: "DT1046_31:NEW", schools: []string{"tst-a"}}, crmRow{et: 1046, id: 3, category: 37, stage: "DT1046_37:NEW"})
	chatStudent(t, env, 7, "D4Done", "language", owner, crmRow{et: 2, id: 1, category: 5, stage: "C5:WON", schools: []string{"tst-klc"}},
		crmRow{et: 1042, id: 2, category: 19, stage: "DT1042_19:SUCCESS"}, crmRow{et: 1042, id: 3, category: 21, stage: "DT1042_21:FAIL"})
	chatStudent(t, env, 8, "Academy", "academy", owner, crmRow{et: 2, id: 1, category: 3, stage: "C3:NEW"})
	// Signed and paid, the applications not made yet.
	chatStudent(t, env, 10, "KrWon", "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:WON", schools: []string{"tst-won"}})
	// Someone else's student, at the same stages and university.
	chatStudent(t, env, 9, "Other", "higher", owner+1, crmRow{et: 2, id: 1, category: 9, stage: "C9:PREPARATION", schools: []string{"tst-a"}})

	for query, want := range map[string]string{
		"":                                        "Academy D4Done KrAfter KrApp KrDeal KrDeclined KrNone KrWon MnVisa",
		"phase=deal":                              "Academy KrApp KrDeal KrDeclined KrNone",
		"phase=spa":                               "D4Done KrAfter KrWon MnVisa",
		"picked=no":                               "KrDeclined KrNone",
		"picked=yes":                              "D4Done KrAfter KrApp KrDeal KrWon MnVisa",
		"picked=yes&phase=deal":                   "KrApp KrDeal",
		"school=tst-a":                            "KrAfter KrDeal MnVisa",
		"school=tst-b":                            "KrAfter KrDeal",
		"school=tst-c":                            "KrAfter", // refused, but they did apply
		"school=tst-old":                          "",        // changed after the contract
		"school=tst-x":                            "",
		"school=tst-app":                          "KrApp",
		"school=tst-klc":                          "D4Done", // the application has none: the deal's
		"stage=C9:PREPARATION":                    "KrNone",
		"stage=DT1050_27:FAIL":                    "",
		"stage=DT1042_21:FAIL":                    "D4Done", // nothing open: the furthest one
		"stage=DT1050_27:CLIENT":                  "KrAfter",
		"stage=DT1050_27:CLIENT&school=tst-a":     "KrAfter",
		"stage=DT1050_27:CLIENT&school=tst-b":     "", // tst-b is at another stage
		"stage=C9:NEW&stage=DT1046_31:NEW":        "KrApp KrDeclined MnVisa",
		"stage=DT1046_37:NEW":                     "MnVisa",
		"program=language":                        "D4Done",
		"program=higher&phase=spa":                "KrAfter KrWon MnVisa",
		"unread=1&q=" + url.QueryEscape("krde"):   "KrDeal KrDeclined",
		"picked=yes&q=" + url.QueryEscape("krde"): "KrDeal",
		"picked=no&q=" + url.QueryEscape("сайн байна"): "KrDeclined KrNone",
		"stage=" + url.QueryEscape("no such' stage\""): "",
	} {
		p := readInbox(t, env, tok, query+"&limit=100")
		if got := names(p); got != want || !p.FiltersAvailable {
			t.Errorf("?%s: %q (available %v), want %q", query, got, p.FiltersAvailable, want)
		}
	}
	if got := names(readInbox(t, env, other, "picked=yes&school=tst-a")); got != "Other" {
		t.Errorf("the other consultant: %q", got)
	}
	for _, q := range []string{"phase=x", "picked=x", "program=kt", "program=x", "cursor=x", "cursor=1_x", "cursor=z_" + inApp} {
		if r := env.Do(t, http.MethodGet, "/admin/v1/chat/conversations?"+q, tok, nil); r.Code != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", q, r.Code)
		}
	}

	// What a chat says about its student.
	for name, want := range map[string]string{
		"KrNone":     "deal|C9:PREPARATION|-|false",
		"KrDeal":     "deal|C9:EXECUTING|tst-a|true",
		"KrApp":      "deal|C9:NEW|tst-app|true",
		"KrDeclined": "deal|C9:NEW|-|false",
		"KrAfter":    "spa|DT1050_27:CLIENT|tst-a|true",
		"MnVisa":     "spa|DT1046_31:NEW|tst-a|true",
		"D4Done":     "spa|DT1042_21:FAIL|tst-klc|true",
		"KrWon":      "spa|C9:WON|tst-won|true",
		"Academy":    "deal|C3:NEW|-|-",
	} {
		c := readInbox(t, env, tok, "q="+name).Items[0].Context
		school, picked := "-", "-"
		if c.SchoolID != nil {
			school = *c.SchoolID
		}
		if c.Picked != nil {
			picked = fmt.Sprint(*c.Picked)
		}
		if got := strings.Join([]string{c.Phase, c.StageID, school, picked}, "|"); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
		if c.StageName == "" || c.StageName == c.StageID || c.DealID == nil {
			t.Errorf("%s: stage name %q, deal %v", name, c.StageName, c.DealID)
		}
	}

	// The counts are of this person's chats, and each is what choosing it lists.
	f := readFilters(t, env, tok)
	if !f.Available || f.Total != 9 || f.Unread != 9 || f.Phases["deal"] != 5 || f.Phases["spa"] != 4 || f.Picked["yes"] != 6 || f.Picked["no"] != 2 {
		t.Fatalf("filters: %+v", f)
	}
	for _, s := range f.Stages {
		if got := len(readInbox(t, env, tok, "limit=100&stage="+url.QueryEscape(s.ID)+"&phase="+s.Phase+"&program="+s.Program).Items); got != s.Count || s.Name == s.ID {
			t.Errorf("stage %+v lists %d", s, got)
		}
	}
	for _, s := range f.Schools {
		if got := len(readInbox(t, env, tok, "limit=100&school="+url.QueryEscape(s.ID)).Items); got != s.Count {
			t.Errorf("school %+v lists %d", s, got)
		}
	}
	order := []string{}
	for _, s := range f.Stages {
		order = append(order, s.ID)
	}
	if want := "C3:NEW DT1042_21:FAIL C9:NEW C9:PREPARATION C9:EXECUTING C9:WON DT1046_31:NEW DT1046_37:NEW DT1050_27:PREPARATION DT1050_27:CLIENT"; strings.Join(order, " ") != want {
		t.Errorf("stages in order: %v", order)
	}
	if len(f.Programs) != 3 || f.Programs[0].ID != "academy" || f.Programs[2].Count != 7 {
		t.Errorf("programs: %+v", f.Programs)
	}
}

// Pages follow on from each other under filters, also when a chat gets a message or is read in between.
func TestInboxPagesWithFilters(t *testing.T) {
	env := copied(t)
	const owner = 880_011
	tok := seedOwner(t, env, owner)
	want, all := []string{}, map[string]string{}
	for i := range 7 {
		name, schools := fmt.Sprintf("Page%d", i), []string{"tst-page"}
		if i%3 == 2 {
			schools = nil
		} else {
			want = append([]string{name}, want...)
		}
		all[name] = chatStudent(t, env, int64(20+i), name, "higher", owner, crmRow{et: 2, id: 1, category: 9, stage: "C9:EXECUTING", schools: schools})
	}
	const query = "picked=yes&school=tst-page&stage=C9:EXECUTING&unread=1&q=page&limit=2"
	got, cursor := []string{}, ""
	for page := 0; page < 10; page++ {
		p := readInbox(t, env, tok, query+"&cursor="+url.QueryEscape(cursor))
		for _, c := range p.Items {
			got = append(got, strings.TrimPrefix(c.StudentName, "Filter "))
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
		if page == 0 { // the last chat of the page moves to the top, and the one before it is read
			env.Exec(t, `update app.conversations set last_message_at = now() where id = $1`, p.Items[1].ID)
			env.Do(t, http.MethodGet, "/admin/v1/chat/conversations/"+p.Items[0].ID+"/messages", tok, nil)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("pages: %v, want %v", got, want)
	}
	// A cursor from before places had a time.
	first := readInbox(t, env, tok, "limit=3")
	if next := readInbox(t, env, tok, "limit=10&cursor="+first.Items[2].ID); len(next.Items) != 4 {
		t.Fatalf("after a bare id: %d chats, want 4", len(next.Items))
	}
}

// Without our copy of the CRM the chats are listed as before, and the answer says the filters are off.
func TestInboxWithoutCopy(t *testing.T) {
	env := testutil.Open(t)
	staff, _ := env.SeedStaff(t, auth.RoleConsultant)
	student, _ := env.SeedStudent(t, "NoCopy", "Filter")
	env.Exec(t, `insert into app.conversations (student_id, consultant_id, last_message_at) values ($1, $2, now())`, student, staff)
	env.Exec(t, `insert into app.conversations (student_id, program, consultant_id, last_message_at) values ($1, 'kt', $2, now())`, student, staff)
	tok := env.Token(t, staff)
	p := readInbox(t, env, tok, "stage=C9:NEW&picked=yes&school=x&phase=spa")
	if len(p.Items) != 1 || p.FiltersAvailable || p.Items[0].Context != nil {
		t.Fatalf("without the copy: %+v", p)
	}
	if f := readFilters(t, env, tok); f.Available || f.Total != 1 || len(f.Stages)+len(f.Schools) != 0 {
		t.Fatalf("filters without the copy: %+v", f)
	}
}

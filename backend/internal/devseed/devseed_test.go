package devseed_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/devseed"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

// The seeds write raw SQL against tables other code owns: a migration that breaks them fails here, not on someone's
// `make seed`. They must also be safe to re-run (serve runs Demo on every start with SEED_DEMO=true).
func TestSeedsRunTwiceAndSignIn(t *testing.T) {
	env := testutil.Open(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := devseed.Demo(ctx, env.Deps); err != nil {
			t.Fatalf("Demo run %d: %v", i+1, err)
		}
		if err := devseed.TestStudents(ctx, env.Deps); err != nil {
			t.Fatalf("TestStudents run %d: %v", i+1, err)
		}
	}
	// The student app's demo picker (apps/student/src/data/mock/users.ts) signs in with these.
	for _, email := range []string{"test.academy@example.com", "test.language@example.com", "test.higher@example.com", "test.academy.3@example.com"} {
		rec := env.Do(t, "POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "demo1234"})
		if rec.Code != http.StatusOK {
			t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body.String())
		}
	}
	// Higher-education step accounts have chosen a university from step 3 on, once (the seed ran twice).
	for email, want := range map[string]int{"test.university-mn.2@example.com": 0, "test.university-mn.3@example.com": 2, "test.university-kr.5@example.com": 2} {
		var n int
		if err := env.Deps.DB.QueryRow(ctx, `select count(*) from app.student_school_choices c
			join app.accounts a on a.id = c.student_id where a.email = $1`, email).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s: %d school choices, want %d", email, n, want)
		}
	}
	// The KT section has something to show on the accounts past the contract, once.
	for email, want := range map[string]string{"test.university-mn.6@example.com": "sim_handed", "test.language.6@example.com": "visit_booked",
		"test.university-kr.6@example.com": "requested"} {
		var statuses []string
		if err := env.Deps.DB.QueryRow(ctx, `select array_agg(k.status) from app.kt_deals k
			join app.accounts a on a.id = k.student_id where a.email = $1`, email).Scan(&statuses); err != nil {
			t.Fatal(err)
		}
		if len(statuses) != 1 || statuses[0] != want {
			t.Errorf("%s: KT deals %v, want one %s", email, statuses, want)
		}
	}
	// The student with a number sees this month's bill and where to pay it; the one without a deal may ask.
	tok := func(email string) string {
		var id string
		if err := env.Deps.DB.QueryRow(ctx, `select id from app.accounts where email = $1`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return env.Token(t, id)
	}
	var home struct {
		Bill    *struct{ State string }   `json:"bill"`
		Earlier []any                     `json:"earlier"`
		PayTo   *struct{ Bank string }    `json:"payTo"`
		Plans   []any                     `json:"plans"`
		Request struct{ CanRequest bool } `json:"request"`
	}
	rec := env.Do(t, "GET", "/v1/kt", tok("test.university-mn.6@example.com"), nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &home); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/kt: %d %v %s", rec.Code, err, rec.Body.String())
	}
	if home.Bill == nil || home.Bill.State != "due" || len(home.Earlier) != 1 || home.PayTo == nil || len(home.Plans) != 3 {
		t.Errorf("KT home of the student with a number: %s", rec.Body.String())
	}
	rec = env.Do(t, "GET", "/v1/kt", tok("test.academy.6@example.com"), nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &home); err != nil || !home.Request.CanRequest {
		t.Errorf("the student past the contract can't ask for a number: %d %s", rec.Code, rec.Body.String())
	}
}

// On the demo portal the demo students' deals are titled [ТЕСТ], once however often the seed runs.
func TestDemoDealsAreMarked(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	ctx := t.Context()
	for i := 0; i < 2; i++ {
		if err := devseed.Demo(ctx, env.Deps); err != nil {
			t.Fatalf("Demo run %d: %v", i+1, err)
		}
	}
	for _, email := range []string{"test.academy@example.com", "test.language@example.com", "test.higher@example.com"} {
		var deal int64
		if err := env.Deps.DB.QueryRow(ctx, `select s.bitrix_deal_id from app.students s
			join app.accounts a on a.id = s.account_id where a.email = $1`, email).Scan(&deal); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Item struct {
				Title string `json:"title"`
			} `json:"item"`
		}
		if err := env.Deps.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": deal}, &got); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(got.Item.Title, "[ТЕСТ] ") || strings.Count(got.Item.Title, "[ТЕСТ]") != 1 {
			t.Errorf("%s: deal title %q", email, got.Item.Title)
		}
	}
}

// On the demo portal each step account is a student there at the same stage, the same one however often the seed runs,
// and a move staff make shows in the app. Off the demo portal the link goes: that id would be a real person's.
func TestStageAccountsFollowTheDemoPortal(t *testing.T) {
	env := testutil.Open(t, testutil.WithBitrixDemo())
	ctx := t.Context()
	links := map[string]int64{}
	for i := 0; i < 2; i++ {
		if err := devseed.Demo(ctx, env.Deps); err != nil {
			t.Fatalf("Demo run %d: %v", i+1, err)
		}
		for _, slug := range []string{"academy", "language", "university-mn", "university-kr"} {
			for step := 2; step <= 6; step++ {
				email := fmt.Sprintf("test.%s.%d@example.com", slug, step)
				var deal int64
				if err := env.Deps.DB.QueryRow(ctx, `select s.bitrix_deal_id from app.students s
					join app.accounts a on a.id = s.account_id where a.email = $1`, email).Scan(&deal); err != nil {
					t.Fatalf("%s: %v", email, err)
				}
				if i > 0 && links[email] != deal {
					t.Errorf("%s: deal %d, then %d", email, links[email], deal)
				}
				links[email] = deal
			}
		}
	}
	type item struct {
		ID        int64  `json:"id"`
		ContactID int64  `json:"contactId"`
		StageID   string `json:"stageId"`
		Title     string `json:"title"`
	}
	get := func(email string) item {
		var got struct {
			Item item `json:"item"`
		}
		if err := env.Deps.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": links[email]}, &got); err != nil {
			t.Fatal(err)
		}
		return got.Item
	}
	for email, stage := range map[string]string{"test.university-mn.2@example.com": "C7:PREPARATION",
		"test.language.5@example.com": "C5:PREPARATION", "test.university-kr.6@example.com": "C9:WON"} {
		if got := get(email); got.StageID != stage || !strings.HasPrefix(got.Title, "[ТЕСТ] ") || strings.Count(got.Title, "[ТЕСТ]") != 1 {
			t.Errorf("%s: %+v, want stage %s", email, got, stage)
		}
	}
	as := func(email, path string) string {
		var id string
		if err := env.Deps.DB.QueryRow(ctx, `select id from app.accounts where email = $1`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		rec := env.Do(t, "GET", path, env.Token(t, id), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", email, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	for _, slug := range []string{"academy", "language", "university-mn", "university-kr"} {
		if got := as("test."+slug+".5@example.com", "/v1/contract"); strings.Contains(got, "not_ready") {
			t.Errorf("%s.5 has no contract to sign: %s", slug, got)
		}
	}

	const mn6 = "test.university-mn.6@example.com"
	var page struct {
		Items []item `json:"items"`
	}
	if err := env.Deps.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 1046,
		"filter": map[string]any{"contactId": get(mn6).ContactID, "stageId": "DT1046_25:UC_1NFBPZ"}}, &page); err != nil || len(page.Items) == 0 {
		t.Fatalf("no accepted application on the portal: %v", err)
	}
	if got := as(mn6, "/v1/applications"); !strings.Contains(got, "Сургуульд тэнцлээ") {
		t.Errorf("before the move: %s", got)
	}
	if err := env.Deps.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": 1046, "id": page.Items[0].ID,
		"fields": map[string]any{"stageId": "DT1046_25:SUCCESS"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := as(mn6, "/v1/applications"); !strings.Contains(got, "Энэ сургуульд суралцана") {
		t.Errorf("after the move: %s", got)
	}

	// Their parent sees the same applications.
	env.Exec(t, `insert into app.guardian_links (guardian_id, student_id, relation, full_name, phone, status)
		select g.id, s.id, 'mother', 'test Ээж', '+976 99000006', 'active' from app.accounts g, app.accounts s
		where g.email = 'test.guardian@example.com' and s.email = $1`, mn6)
	var child string
	if err := env.Deps.DB.QueryRow(ctx, `select id from app.accounts where email = $1`, mn6).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if got, want := as("test.guardian@example.com", "/v1/guardian/children/"+child+"/applications"), as(mn6, "/v1/applications"); got != want {
		t.Errorf("the parent sees %s, the child %s", got, want)
	}

	// A link from other demo data (here, a student at another stage) is replaced, not kept.
	env.Exec(t, `update app.students set bitrix_contact_id = 1099999, bitrix_deal_id = 1099999
		where account_id = (select id from app.accounts where email = 'test.university-mn.2@example.com')`)
	if err := devseed.Demo(ctx, env.Deps); err != nil {
		t.Fatal(err)
	}
	var relinked int64
	if err := env.Deps.DB.QueryRow(ctx, `select s.bitrix_deal_id from app.students s join app.accounts a on a.id = s.account_id
		where a.email = 'test.university-mn.2@example.com'`).Scan(&relinked); err != nil || relinked == 1099999 {
		t.Errorf("a stale link stayed: %d %v", relinked, err)
	}

	env.Deps.Config.BitrixDemo = false
	if err := devseed.TestStudents(ctx, env.Deps); err != nil {
		t.Fatal(err)
	}
	var linked int
	if err := env.Deps.DB.QueryRow(ctx, `select count(*) from app.students s join app.accounts a on a.id = s.account_id
		where a.email = any($1) and (s.bitrix_contact_id is not null or s.bitrix_deal_id is not null)`,
		slices.Collect(maps.Keys(links))).Scan(&linked); err != nil || linked != 0 {
		t.Errorf("%d step accounts still linked off the demo portal (%v)", linked, err)
	}
}

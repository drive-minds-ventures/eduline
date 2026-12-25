package calendar_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

func TestBookingFlow(t *testing.T) {
	env := testutil.Open(t)
	consultant, _ := env.SeedStaff(t, auth.RoleConsultant)
	alice, _ := env.SeedStudent(t, "Alice", "Owner")
	bob, _ := env.SeedStudent(t, "Bob", "Other")
	for _, s := range []string{alice, bob} {
		env.Exec(t, `insert into app.conversations (student_id, consultant_id) values ($1, $2)`, s, consultant)
	}
	staffTok, aliceTok, bobTok := env.Token(t, consultant), env.Token(t, alice), env.Token(t, bob)

	// Open all day for the booking window, so the test passes on a weekend too
	ub, _ := time.LoadLocation("Asia/Ulaanbaatar")
	today := time.Now().In(ub)
	every := []map[string]any{}
	for d := 0; d <= 15; d++ {
		every = append(every, map[string]any{"date": today.AddDate(0, 0, d).Format(time.DateOnly), "startMin": 0, "endMin": 1440})
	}
	if rec := env.Do(t, "PUT", "/admin/v1/calendar/hours", staffTok, map[string]any{"days": every}); rec.Code != http.StatusNoContent {
		t.Fatalf("put hours: %d %s", rec.Code, rec.Body)
	}

	var slots struct {
		Consultant *struct{ ID string }
		Slots      []time.Time
	}
	rec := env.Do(t, "GET", "/v1/meetings/slots", aliceTok, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &slots); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("slots: %d %s", rec.Code, rec.Body)
	}
	if slots.Consultant == nil || slots.Consultant.ID != consultant || len(slots.Slots) == 0 {
		t.Fatalf("slots: want alice's consultant and free times, got %s", rec.Body)
	}
	at := slots.Slots[0]

	if rec := env.Do(t, "POST", "/v1/meetings", aliceTok, map[string]any{"startsAt": at}); rec.Code != http.StatusCreated {
		t.Fatalf("alice books: %d %s", rec.Code, rec.Body)
	}
	if rec := env.Do(t, "POST", "/v1/meetings", aliceTok, map[string]any{"startsAt": slots.Slots[1]}); rec.Code != http.StatusConflict {
		t.Errorf("alice books a second meeting: got %d, want 409", rec.Code)
	}
	if rec := env.Do(t, "POST", "/v1/meetings", bobTok, map[string]any{"startsAt": at}); rec.Code != http.StatusConflict {
		t.Errorf("bob books alice's time: got %d, want 409", rec.Code)
	}
	if rec := env.Do(t, "POST", "/v1/meetings", bobTok, map[string]any{"startsAt": at.Add(time.Minute)}); rec.Code != http.StatusConflict {
		t.Errorf("bob books a time that isn't a slot: got %d, want 409", rec.Code)
	}

	var mine struct {
		CanBook  bool
		Meetings []struct {
			ID       string
			StartsAt time.Time
		}
	}
	rec = env.Do(t, "GET", "/v1/meetings", aliceTok, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &mine)
	if !mine.CanBook || len(mine.Meetings) != 1 || !mine.Meetings[0].StartsAt.Equal(at) {
		t.Fatalf("alice's meetings: %s", rec.Body)
	}
	id := mine.Meetings[0].ID
	loner, _ := env.SeedStudent(t, "No", "Consultant")
	if rec := env.Do(t, "GET", "/v1/meetings", env.Token(t, loner), nil); !strings.Contains(rec.Body.String(), `"canBook":false`) {
		t.Errorf("a student with nobody to book with: %s", rec.Body)
	}
	if rec := env.Do(t, "DELETE", "/v1/meetings/"+id, bobTok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("bob cancels alice's meeting: got %d, want 404", rec.Code)
	}

	var cal struct {
		Events []struct{ Student *struct{ Name string } }
	}
	rec = env.Do(t, "GET", "/admin/v1/calendar/events", staffTok, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &cal)
	if len(cal.Events) != 1 || cal.Events[0].Student == nil || cal.Events[0].Student.Name != "Alice Owner" {
		t.Fatalf("consultant's calendar: %s", rec.Body)
	}
	if rec := env.Do(t, "POST", "/admin/v1/calendar/events", staffTok, map[string]any{"kind": "busy", "startsAt": at, "endsAt": at.Add(time.Hour)}); rec.Code != http.StatusConflict {
		t.Errorf("busy block over a meeting: got %d, want 409", rec.Code)
	}
	if rec := env.Do(t, "POST", "/admin/v1/calendar/events", staffTok, map[string]any{"kind": "note", "title": "Visa day", "startsAt": at, "endsAt": at.Add(time.Hour)}); rec.Code != http.StatusCreated {
		t.Errorf("note over a meeting: got %d, want 201", rec.Code)
	}

	if rec := env.Do(t, "DELETE", "/admin/v1/calendar/events/"+id, staffTok, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("consultant cancels: %d %s", rec.Code, rec.Body)
	}
	var told int
	if err := env.Pool.QueryRow(t.Context(), `select count(*) from app.notifications where account_id = $1 and data->>'route' = '/meetings'`, alice).Scan(&told); err != nil || told != 1 {
		t.Errorf("alice was told %d times (err %v), want 1", told, err)
	}
	if rec := env.Do(t, "POST", "/v1/meetings", bobTok, map[string]any{"startsAt": at}); rec.Code != http.StatusCreated {
		t.Errorf("bob books the freed time: got %d %s", rec.Code, rec.Body)
	}

	// The consultant's place fills bob's meeting booked without one, and alice's next booking takes it
	link := "https://meet.google.com/abc-defg-hij"
	if rec := env.Do(t, "PUT", "/admin/v1/calendar/hours", staffTok, map[string]any{"days": every[:1], "meetingLocation": " " + link + " "}); rec.Code != http.StatusNoContent {
		t.Fatalf("put meeting location: %d %s", rec.Code, rec.Body)
	}
	where := func(tok string) string {
		var got struct{ Meetings []struct{ Location string } }
		rec := env.Do(t, "GET", "/v1/meetings", tok, nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Meetings) != 1 {
			t.Fatalf("meetings: %d %s", rec.Code, rec.Body)
		}
		return got.Meetings[0].Location
	}
	if got := where(bobTok); got != link {
		t.Errorf("bob's earlier meeting: location %q, want %q", got, link)
	}
	if rec := env.Do(t, "POST", "/v1/meetings", aliceTok, map[string]any{"startsAt": slots.Slots[1]}); rec.Code != http.StatusCreated {
		t.Fatalf("alice books again: %d %s", rec.Code, rec.Body)
	}
	if got := where(aliceTok); got != link {
		t.Errorf("alice's new meeting: location %q, want %q", got, link)
	}
	var hours struct{ MeetingLocation string }
	rec = env.Do(t, "GET", "/admin/v1/calendar/hours?from="+today.Format(time.DateOnly), staffTok, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &hours); err != nil || hours.MeetingLocation != link {
		t.Errorf("hours: %s", rec.Body)
	}
}

// Taking one Thursday off changes that date only: the next Thursday keeps the default 09:00–17:00.
func TestHoursChangeOneDate(t *testing.T) {
	env := testutil.Open(t)
	staff, _ := env.SeedStaff(t, auth.RoleConsultant)
	tok := env.Token(t, staff)
	if rec := env.Do(t, "PUT", "/admin/v1/calendar/hours", tok, map[string]any{"days": []map[string]any{{"date": "2027-01-07", "startMin": 0, "endMin": 0}}}); rec.Code != http.StatusNoContent {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	var got struct {
		Days []struct {
			Date             string
			StartMin, EndMin int
			Changed          bool
		}
	}
	rec := env.Do(t, "GET", "/admin/v1/calendar/hours?from=2027-01-04&days=14", tok, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Days) != 14 {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	thu, nextThu, sat := got.Days[3], got.Days[10], got.Days[5]
	if thu.Date != "2027-01-07" || thu.EndMin != 0 || !thu.Changed {
		t.Errorf("7 Jan should be off and marked changed: %+v", thu)
	}
	if nextThu.StartMin != 9*60 || nextThu.EndMin != 17*60 || nextThu.Changed {
		t.Errorf("14 Jan should keep the default: %+v", nextThu)
	}
	if sat.EndMin != 0 || sat.Changed {
		t.Errorf("Saturday is off by default: %+v", sat)
	}
	// Setting it back to the default removes the change
	env.Do(t, "PUT", "/admin/v1/calendar/hours", tok, map[string]any{"days": []map[string]any{{"date": "2027-01-07", "startMin": 540, "endMin": 1020}}})
	rec = env.Do(t, "GET", "/admin/v1/calendar/hours?from=2027-01-07&days=1", tok, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Days[0].Changed {
		t.Errorf("7 Jan should be back to the default: %s", rec.Body)
	}
}

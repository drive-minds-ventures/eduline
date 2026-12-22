package crm_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/testutil"
)

const prefsPath = "/admin/v1/crm/prefs"

func TestStaffPrefs(t *testing.T) {
	e := open(t)
	_, _, a := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	_, _, b := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	get := func(tok string) string {
		out := decode[map[string]json.RawMessage](t, e.do(t, "GET", prefsPath, tok, nil), 200)
		return string(out["prefs"])
	}
	if got := get(a); got != "{}" {
		t.Fatalf("before saving: %s", got)
	}
	decode[any](t, e.do(t, "PATCH", prefsPath, a, map[string]any{"look": map[string]any{"theme": "ocean"}, "nav": map[string]any{"size": "wide"}}), 200)
	// Another tab saves another area: the first stays; null clears one.
	decode[any](t, e.do(t, "PATCH", prefsPath, a, map[string]any{"home": map[string]any{"scene": "steppe"}, "nav": nil}), 200)
	got := decode[struct {
		Prefs map[string]map[string]string `json:"prefs"`
	}](t, e.do(t, "GET", prefsPath, a, nil), 200).Prefs
	if len(got) != 2 || got["look"]["theme"] != "ocean" || got["home"]["scene"] != "steppe" {
		t.Fatalf("after two saves: %v", got)
	}
	if other := get(b); other != "{}" {
		t.Fatalf("someone else sees them: %s", other)
	}
	decode[any](t, e.do(t, "PATCH", prefsPath, a, map[string]any{"role": map[string]any{"admin": true}}), 400)
	decode[any](t, e.do(t, "PATCH", prefsPath, a, map[string]any{"data": map[string]any{"x": strings.Repeat("a", 210_000)}}), 400)
	decode[any](t, e.do(t, "PATCH", prefsPath, b, map[string]any{"data": map[string]any{"x": strings.Repeat("a", 210_000)}}), 400)
}

func (e env) photo(t *testing.T, tok, kind string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("kind", kind)
	fw, _ := mw.CreateFormFile("file", "x")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", prefsPath+"/photos", &buf)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return rec
}

func TestStaffPhotosAndFaces(t *testing.T) {
	e := open(t)
	aID, _, a := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	_, _, b := e.staff(t, auth.RoleConsultant, "staff", "d4mn")
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
	add := func(kind string) string {
		return decode[struct {
			ID string `json:"id"`
		}](t, e.photo(t, a, kind, png), 200).ID
	}
	bg, av := add("background"), add("avatar")
	status := func(method, tok, id string) int { return e.do(t, method, prefsPath+"/photos/"+id, tok, nil).Code }
	if status("GET", a, bg) != 200 || status("GET", b, bg) != 404 || status("GET", b, av) != 200 {
		t.Fatal("a background is only its owner's, an avatar everyone's")
	}
	if status("DELETE", b, av) != 404 || status("DELETE", a, bg) != 200 || status("GET", a, bg) != 404 {
		t.Fatal("only the owner deletes a picture")
	}
	if c := e.photo(t, a, "avatar", []byte("<svg onload=alert(1)>")).Code; c != http.StatusUnsupportedMediaType {
		t.Fatalf("not a picture: %d", c)
	}
	for range 11 {
		add("background")
	}
	if c := e.photo(t, a, "background", png).Code; c != 400 {
		t.Fatalf("the 13th picture: %d", c)
	}

	type face struct {
		AccountID string                        `json:"accountId"`
		Avatar    *struct{ Kind, Value string } `json:"avatar"`
		Mood      *struct{ Emoji, Text string } `json:"mood"`
	}
	mine := func() face {
		for _, f := range decode[[]face](t, e.do(t, "GET", "/admin/v1/crm/faces", b, nil), 200) {
			if f.AccountID == aID {
				return f
			}
		}
		t.Fatal("not in the list")
		return face{}
	}
	save := func(until string) {
		decode[any](t, e.do(t, "PATCH", prefsPath, a, map[string]any{"me": map[string]any{
			"avatar": map[string]any{"kind": "photo", "value": av}, "mood": map[string]any{"emoji": "🍜", "text": "lunch", "until": until}}}), 200)
	}
	save("2999-01-01T00:00:00Z")
	if f := mine(); f.Avatar == nil || f.Avatar.Value != av || f.Mood == nil || f.Mood.Text != "lunch" {
		t.Fatalf("face: %+v", f)
	}
	save("2020-01-01T00:00:00Z")
	if f := mine(); f.Mood != nil {
		t.Fatalf("an old status still shows: %+v", f.Mood)
	}
}

func TestLooks(t *testing.T) {
	e := open(t)
	const path = "/admin/v1/crm/looks"
	// The test database is kept between runs, and a team has one starting look.
	if _, err := e.Pool.Exec(t.Context(), `delete from app.staff_looks where team in ('d2mn', 'd4mn')`); err != nil {
		t.Fatal(err)
	}
	_, _, a := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	bID, _, b := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	_, _, c := e.staff(t, auth.RoleConsultant, "staff", "d4mn")
	_, _, boss := e.staff(t, auth.RoleConsultant, "manager", "d2mn")
	look := map[string]any{"look": map[string]any{"theme": "forest"}}
	type out struct {
		ID, Name string
		Team     *string
	}
	list := func(tok string) []out { return decode[[]out](t, e.do(t, "GET", path, tok, nil), 200) }

	decode[any](t, e.do(t, "POST", path, a, map[string]any{"name": "Forest", "look": look, "to": bID}), 200)
	got := list(b)
	if len(got) != 1 || got[0].Name != "Forest" || len(list(c)) != 0 {
		t.Fatalf("sent to one person: %+v", got)
	}
	// Private areas never travel in a look.
	decode[any](t, e.do(t, "POST", path, a, map[string]any{"name": "x", "look": map[string]any{"data": map[string]any{"notes": "secret"}}, "to": bID}), 400)
	if code := e.do(t, "DELETE", path+"/"+got[0].ID, c, nil).Code; code != 403 {
		t.Fatalf("a stranger deletes it: %d", code)
	}
	decode[any](t, e.do(t, "DELETE", path+"/"+got[0].ID, b, nil), 200)

	team := func(tok, id string) int {
		return e.do(t, "POST", path, tok, map[string]any{"name": "Team", "look": look, "team": id}).Code
	}
	if team(a, "d2mn") != 403 || team(boss, "d4mn") != 403 || team(boss, "d2mn") != 200 || team(boss, "d2mn") != 200 {
		t.Fatal("only the team's manager sets its starting look")
	}
	if got := list(a); len(got) != 1 || got[0].Team == nil || *got[0].Team != "d2mn" {
		t.Fatalf("team look: %+v", got)
	}
}

func TestWeather(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = w.Write([]byte(`{"properties":{"timeseries":[{"data":{"instant":{"details":{"air_temperature":-12.5}},"next_1_hours":{"summary":{"symbol_code":"lightsnow"}}}}]}}`))
	}))
	defer srv.Close()
	e := env{Env: testutil.Open(t, testutil.WithBitrixDemo(), func(c *config.Config) { c.WeatherURL = srv.URL })}
	_, _, tok := e.staff(t, auth.RoleConsultant, "staff", "d2mn")
	for range 2 {
		out := decode[struct {
			Kind  string
			TempC *float64
		}](t, e.do(t, "GET", "/admin/v1/crm/weather?city=ulaanbaatar", tok, nil), 200)
		if out.Kind != "snow" || out.TempC == nil || *out.TempC != -12.5 {
			t.Fatalf("weather: %+v", out)
		}
	}
	if hits != 1 {
		t.Fatalf("asked the service %d times, want 1 (kept for half an hour)", hits)
	}
	if c := e.do(t, "GET", "/admin/v1/crm/weather?city=paris", tok, nil).Code; c != 400 {
		t.Fatalf("another city: %d", c)
	}
}

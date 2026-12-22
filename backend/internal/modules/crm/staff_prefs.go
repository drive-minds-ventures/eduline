package crm

// Each person's own dashboard ("Make it yours"): their settings, pictures, the looks they send each other, and what
// colleagues see of them (avatar and status). What the settings mean is the web app's business (apps/admin/web/prefs);
// here they are one JSON object per person, saved one area at a time so two open tabs don't undo each other.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	maxPrefs       = 200_000
	maxLook        = 40_000
	maxStaffPhoto  = 3 << 20
	maxStaffPhotos = 12
	maxLooksToOne  = 30
)

// prefAreas are the top-level keys of a person's settings. A look carries only the first three: never the private
// ones (stars, notes, drafts are in data).
var prefAreas = []string{"look", "home", "nav", "data", "alerts", "fun", "me"}
var lookAreas = prefAreas[:3]

func (m *Module) staffPrefsRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Get("/prefs", httpx.H(m.getPrefs))
	r.With(write).Patch("/prefs", httpx.H(m.patchPrefs))
	r.With(write).Post("/prefs/photos", httpx.H(m.addStaffPhoto))
	r.Get("/prefs/photos/{id}", httpx.H(m.staffPhoto))
	r.With(write).Delete("/prefs/photos/{id}", httpx.H(m.deleteStaffPhoto))
	r.Get("/faces", httpx.H(m.faces))
	r.Get("/looks", httpx.H(m.looks))
	r.With(write).Post("/looks", httpx.H(m.sendLook))
	r.With(write).Delete("/looks/{id}", httpx.H(m.deleteLook))
	r.Get("/weather", httpx.H(m.weather))
}

// areasOnly keeps the known keys of a settings object. A null stays: it clears that area.
func areasOnly(in map[string]json.RawMessage, allowed []string) (map[string]json.RawMessage, error) {
	for k := range in {
		if !slices.Contains(allowed, k) {
			return nil, httpx.NewError(http.StatusBadRequest, "bad_area", "Unknown settings: "+cut(k, 40))
		}
	}
	return in, nil
}

// GET /admin/v1/crm/prefs: my settings. Always the signed-in person's own, also while viewing as someone else.
func (m *Module) getPrefs(w http.ResponseWriter, r *http.Request) error {
	raw := json.RawMessage("{}")
	err := m.d.DB.QueryRow(r.Context(), `select prefs from app.staff_prefs where account_id = $1`, actualFrom(r.Context()).AccountID).Scan(&raw)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	return httpx.OK(w, map[string]any{"prefs": raw})
}

// PATCH /admin/v1/crm/prefs {look?, home?, …}: each area sent replaces that area; null clears it.
func (m *Module) patchPrefs(w http.ResponseWriter, r *http.Request) error {
	var in map[string]json.RawMessage
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in, err := areasOnly(in, prefAreas)
	if err != nil {
		return err
	}
	patch, err := json.Marshal(in)
	if err != nil {
		return err
	}
	tag, err := m.d.DB.Exec(r.Context(), `insert into app.staff_prefs as p (account_id, prefs)
		select $1, x.v from (select coalesce(jsonb_object_agg(key, value) filter (where value <> 'null'::jsonb), '{}'::jsonb) v from jsonb_each($2::jsonb)) x
		where octet_length($2::text) <= $3
		on conflict (account_id) do update set updated_at = now(), prefs = (
			select coalesce(jsonb_object_agg(key, value) filter (where value <> 'null'::jsonb), '{}'::jsonb) from jsonb_each(p.prefs || $2::jsonb))
		where octet_length((p.prefs || $2::jsonb)::text) <= $3`, actualFrom(r.Context()).AccountID, string(patch), maxPrefs)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NewError(http.StatusBadRequest, "too_big", "Your settings are too big to save. Remove some notes or tags.")
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── pictures ───────────── */

// POST /admin/v1/crm/prefs/photos (multipart: file, kind = background | avatar)
func (m *Module) addStaffPhoto(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxStaffPhoto+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "The picture is over 3 MB.")
		}
		return httpx.BadRequest("expected a multipart file")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	kind := r.FormValue("kind")
	if kind != "background" && kind != "avatar" {
		return httpx.BadRequest("kind is background or avatar")
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxStaffPhoto+1))
	if err != nil {
		return err
	}
	if len(data) > maxStaffPhoto {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "The picture is over 3 MB.")
	}
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" {
		return httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_file", "Use a JPG, PNG or WebP picture.")
	}
	var id string
	err = m.d.DB.QueryRow(r.Context(), `insert into app.staff_photos (account_id, kind, content_type, data)
		select $1, $2, $3, $4 where (select count(*) from app.staff_photos where account_id = $1) < $5
		returning id::text`, actualFrom(r.Context()).AccountID, kind, ct, data, maxStaffPhotos).Scan(&id)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusBadRequest, "too_many", "You have 12 pictures already. Delete one first.")
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "id": id})
}

// GET /admin/v1/crm/prefs/photos/{id}: my own pictures, and anyone's avatar.
func (m *Module) staffPhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	var ct string
	var data []byte
	err = m.d.DB.QueryRow(r.Context(), `select content_type, data from app.staff_photos where id = $1 and (account_id = $2 or kind = 'avatar')`,
		id, actualFrom(r.Context()).AccountID).Scan(&ct, &data)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=604800, immutable") // a picture never changes; a new one has a new id
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	return nil
}

// DELETE /admin/v1/crm/prefs/photos/{id}: my own.
func (m *Module) deleteStaffPhoto(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	tag, err := m.d.DB.Exec(r.Context(), `delete from app.staff_photos where id = $1 and account_id = $2`, id, actualFrom(r.Context()).AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── what colleagues see ───────────── */

type face struct {
	AccountID    string  `json:"accountId"`
	Name         string  `json:"name"`
	BitrixUserID *int64  `json:"bitrixUserId"`
	Avatar       *avatar `json:"avatar"`
	Mood         *mood   `json:"mood"`
}

// avatar: a photo (its id), an emoji or one of the app's drawn faces, with a ring colour.
type avatar struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	Ring  string `json:"ring,omitempty"`
}

type mood struct {
	Emoji string `json:"emoji"`
	Text  string `json:"text"`
	Until string `json:"until,omitempty"` // RFC 3339; gone after that
}

// GET /admin/v1/crm/faces: every active staff member's name, avatar and status.
func (m *Module) faces(w http.ResponseWriter, r *http.Request) error {
	rows, err := m.d.DB.Query(r.Context(), `select s.account_id::text, coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)),
		s.bitrix_user_id, coalesce(p.prefs->'me', '{}'::jsonb)
		from app.staff_members s join app.accounts a on a.id = s.account_id left join app.staff_prefs p on p.account_id = s.account_id
		where s.active order by 2`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []face{}
	for rows.Next() {
		var f face
		var raw []byte
		if err := rows.Scan(&f.AccountID, &f.Name, &f.BitrixUserID, &raw); err != nil {
			return err
		}
		var me struct {
			Avatar *avatar `json:"avatar"`
			Mood   *mood   `json:"mood"`
		}
		if json.Unmarshal(raw, &me) == nil { // someone's odd settings never hide the others
			if a := me.Avatar; a != nil && slices.Contains([]string{"photo", "emoji", "face"}, a.Kind) {
				f.Avatar = &avatar{Kind: a.Kind, Value: cut(a.Value, 40), Ring: cut(a.Ring, 20)}
			}
			if o := me.Mood; o != nil && (o.Emoji != "" || o.Text != "") {
				until, err := time.Parse(time.RFC3339, o.Until)
				if o.Until == "" || (err == nil && until.After(time.Now())) {
					f.Mood = &mood{Emoji: cut(o.Emoji, 16), Text: cut(o.Text, 60), Until: o.Until}
				}
			}
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

/* ───────────── looks sent to a colleague, and a team's starting look ───────────── */

type lookOut struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	FromName string          `json:"fromName"`
	Team     *string         `json:"team"`
	Look     json.RawMessage `json:"look"`
	Mine     bool            `json:"mine"` // I sent it
}

// setsTeamLook: that team's manager, or an admin. The person's own role, not who they are viewing as.
func setsTeamLook(a Actual, team string) bool {
	return a.IsAdmin() || (a.Role == RoleManager && slices.Contains(a.Teams, team))
}

// GET /admin/v1/crm/looks: looks sent to me, and the starting looks of my teams (an admin: of every team).
func (m *Module) looks(w http.ResponseWriter, r *http.Request) error {
	a := actualFrom(r.Context())
	teams := a.Teams
	if teams == nil {
		teams = []string{}
	}
	rows, err := m.d.DB.Query(r.Context(), `select l.id::text, l.name, coalesce(nullif(s.display_name, ''), ''), l.team, l.look, l.from_id = $1
		from app.staff_looks l left join app.staff_members s on s.account_id = l.from_id
		where l.to_id = $1 or l.team = any($2) or (l.team is not null and $3) order by l.created_at desc`, a.AccountID, teams, a.IsAdmin())
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []lookOut{}
	for rows.Next() {
		var l lookOut
		if err := rows.Scan(&l.ID, &l.Name, &l.FromName, &l.Team, &l.Look, &l.Mine); err != nil {
			return err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

// POST /admin/v1/crm/looks {name, look, to} or {name, look, team}. A team has one starting look: a new one replaces it.
func (m *Module) sendLook(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := actualFrom(ctx)
	var in struct {
		Name string                     `json:"name"`
		Look map[string]json.RawMessage `json:"look"`
		To   string                     `json:"to"`
		Team string                     `json:"team"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if (in.To == "") == (in.Team == "") {
		return httpx.BadRequest("send it to one person or one team")
	}
	look, err := areasOnly(in.Look, lookAreas)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(look)
	if err != nil {
		return err
	}
	if len(look) == 0 || len(raw) > maxLook {
		return httpx.NewError(http.StatusBadRequest, "bad_look", "This look is empty or too big to send.")
	}
	name := cut(strings.TrimSpace(in.Name), 60)
	if name == "" {
		return httpx.NewError(http.StatusBadRequest, "name", "Give the look a name.")
	}
	var id string
	if in.Team != "" {
		if !setsTeamLook(a, in.Team) {
			return httpx.ErrForbidden
		}
		if len(cleanTeams([]string{in.Team}, "")) == 0 {
			return httpx.BadRequest("no such team")
		}
		err = m.d.DB.QueryRow(ctx, `insert into app.staff_looks (from_id, team, name, look) values ($1, $2, $3, $4)
			on conflict (team) where team is not null do update set from_id = excluded.from_id, name = excluded.name, look = excluded.look, created_at = now()
			returning id::text`, a.AccountID, in.Team, name, string(raw)).Scan(&id)
	} else {
		to, perr := uuid.Parse(in.To)
		if perr != nil {
			return httpx.BadRequest("no such person")
		}
		err = m.d.DB.QueryRow(ctx, `insert into app.staff_looks (from_id, to_id, name, look)
			select $1, s.account_id, $3, $4 from app.staff_members s where s.account_id = $2 and s.active
			and (select count(*) from app.staff_looks where to_id = $2) < $5 returning id::text`, a.AccountID, to, name, string(raw), maxLooksToOne).Scan(&id)
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusBadRequest, "not_sent", "They can’t get another look right now.")
		}
	}
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"ok": true, "id": id})
}

// DELETE /admin/v1/crm/looks/{id}: one sent to me or by me, or my team's starting look.
func (m *Module) deleteLook(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := actualFrom(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return httpx.ErrNotFound
	}
	var mine bool
	var team *string
	err = m.d.DB.QueryRow(ctx, `select from_id = $2 or coalesce(to_id = $2, false), team from app.staff_looks where id = $1`, id, a.AccountID).Scan(&mine, &team)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if allowed := mine && team == nil || team != nil && setsTeamLook(a, *team); !allowed {
		return httpx.ErrForbidden
	}
	if _, err := m.d.DB.Exec(ctx, `delete from app.staff_looks where id = $1`, id); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── the weather in the home picture ───────────── */

type weatherOut struct {
	Kind  string   `json:"kind"` // clear, cloudy, rain, snow, fog, or "" when the service doesn't answer
	TempC *float64 `json:"tempC"`
}

var weatherCities = map[string][2]float64{"seoul": {37.5665, 126.9780}, "ulaanbaatar": {47.9077, 106.8832}}

// weatherKind reads MET Norway's symbol ("lightrainshowers_day", "partlycloudy_night").
func weatherKind(symbol string) string {
	switch {
	case symbol == "":
		return ""
	case strings.Contains(symbol, "snow"), strings.Contains(symbol, "sleet"):
		return "snow"
	case strings.Contains(symbol, "rain"):
		return "rain"
	case strings.Contains(symbol, "fog"):
		return "fog"
	case strings.HasPrefix(symbol, "clearsky"), strings.HasPrefix(symbol, "fair"):
		return "clear"
	}
	return "cloudy"
}

// GET /admin/v1/crm/weather?city=seoul|ulaanbaatar: the weather now, from MET Norway (api.met.no, free with credit).
// Only the city's coordinates are sent, never anything about the person, and at most twice an hour. When the service
// doesn't answer the picture just has no weather, so that is an answer too, not an error.
func (m *Module) weather(w http.ResponseWriter, r *http.Request) error {
	city := r.URL.Query().Get("city")
	at, ok := weatherCities[city]
	if !ok {
		return httpx.BadRequest("city is seoul or ulaanbaatar")
	}
	if v, ok := m.cache.get("weather:" + city); ok {
		return httpx.OK(w, v)
	}
	out, err := fetchWeather(r.Context(), m.d.Config.WeatherURL, at)
	ttl := 30 * time.Minute
	if err != nil {
		logWarn(r.Context(), "crm: weather", err)
		ttl = 5 * time.Minute
	}
	m.cache.put("weather:"+city, out, ttl)
	return httpx.OK(w, out)
}

func fetchWeather(ctx context.Context, base string, at [2]float64) (weatherOut, error) {
	if base == "" {
		return weatherOut{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', 4, 64) }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?lat="+num(at[0])+"&lon="+num(at[1]), nil)
	if err != nil {
		return weatherOut{}, err
	}
	req.Header.Set("User-Agent", "staff-dashboard/1.0")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return weatherOut{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return weatherOut{}, errors.New("weather service: " + res.Status)
	}
	var body struct {
		Properties struct {
			Timeseries []struct {
				Data struct {
					Instant struct {
						Details struct {
							Temp *float64 `json:"air_temperature"`
						} `json:"details"`
					} `json:"instant"`
					Next struct {
						Summary struct {
							Symbol string `json:"symbol_code"`
						} `json:"summary"`
					} `json:"next_1_hours"`
				} `json:"data"`
			} `json:"timeseries"`
		} `json:"properties"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&body); err != nil {
		return weatherOut{}, err
	}
	if len(body.Properties.Timeseries) == 0 {
		return weatherOut{}, errors.New("weather service: no forecast")
	}
	now := body.Properties.Timeseries[0].Data
	return weatherOut{Kind: weatherKind(now.Next.Summary.Symbol), TempC: now.Instant.Details.Temp}, nil
}

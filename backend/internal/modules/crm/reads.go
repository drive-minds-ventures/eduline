package crm

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// ttlCache keeps slow-changing Bitrix24 reads (staff list, list options) in memory.
type ttlCache struct {
	mu sync.Mutex
	m  map[string]ttlEntry
}

type ttlEntry struct {
	v       any
	expires time.Time
}

func newTTLCache() *ttlCache { return &ttlCache{m: map[string]ttlEntry{}} }

func (c *ttlCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.v, true
}

func (c *ttlCache) put(key string, v any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key] = ttlEntry{v: v, expires: time.Now().Add(ttl)}
}

func (c *ttlCache) drop(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, key)
}

// bitrixUnavailable blames Bitrix24, unless the error came from our own database.
func bitrixUnavailable(err error) error {
	var query *pgconn.PgError
	var connect *pgconn.ConnectError
	if errors.As(err, &query) || errors.As(err, &connect) {
		return err
	}
	return httpx.NewError(http.StatusBadGateway, "bitrix_unavailable", err.Error())
}

/* ───────────── /me ───────────── */

type teamOut struct {
	ID   string `json:"id"`
	Name L10n   `json:"name"`
	Kind string `json:"kind"`
	Note string `json:"note,omitempty"`
}

// GET /admin/v1/crm/me: who the dashboard acts for, the person behind it, their teams and the setup.
func (m *Module) me(w http.ResponseWriter, r *http.Request) error {
	a, p := actualFrom(r.Context()), personaFrom(r.Context())
	var connected bool
	if err := m.d.DB.QueryRow(r.Context(), `select exists(select 1 from app.crm_bitrix_tokens where account_id = $1)`, a.AccountID).Scan(&connected); err != nil {
		return err
	}
	teams := []teamOut{}
	for _, t := range Teams() {
		if (p.Role == RoleAdmin && len(p.Teams) == 0) || p.Overview || slices.Contains(p.Teams, t.ID) {
			teams = append(teams, teamOut{ID: t.ID, Name: t.Name, Kind: t.Kind, Note: t.Note})
		}
	}
	// A director with the overview starts on their own approvals; the other teams come after.
	slices.SortStableFunc(teams, func(a, b teamOut) int {
		if !p.Overview || (a.ID == "mgmt") == (b.ID == "mgmt") {
			return 0
		}
		if a.ID == "mgmt" {
			return -1
		}
		return 1
	})
	return httpx.OK(w, map[string]any{
		"customerSides": CustomerSides(p),
		"menu":          menuOf(p, teams),
		"persona":       p,
		"actual":        map[string]any{"email": a.Email, "name": a.Name, "role": a.Role, "appRole": a.AppRole, "isOwner": false, "lang": a.Lang},
		"bitrix":        map[string]any{"connected": connected, "userId": a.BitrixUserID, "oauthReady": m.d.BitrixOAuth != nil},
		"teams":         teams,
		"config": map[string]any{
			"portalUrl": m.d.Config.BitrixPortalURL,
			"writeMode": "user-preferred",
			"demo":      m.d.Config.BitrixDemo,
			"access":    true,
			"social":    m.d.Config.SocialOn(), // Facebook and Instagram chats in the customer centre
		},
	})
}

/* ───────────── /portal ───────────── */

// GET /admin/v1/crm/portal: pipelines, stages and fields. Only admins see why a live refresh failed.
func (m *Module) getPortal(w http.ResponseWriter, r *http.Request) error {
	p := m.portalNow(r.Context(), false)
	if actualFrom(r.Context()).IsAdmin() {
		return httpx.OK(w, p)
	}
	out := *p
	out.Warnings = []string{}
	if who := personaFrom(r.Context()); KTOutsider(who) {
		trimmed := portalForOutsider(*p.Portal, who)
		out.Portal = &trimmed
	}
	return httpx.OK(w, out)
}

// POST /admin/v1/crm/admin/refresh-portal
func (m *Module) refreshPortal(w http.ResponseWriter, r *http.Request) error {
	if err := m.copy.RefreshReference(r.Context()); err != nil {
		logWarn(r.Context(), "crm: reference data not refreshed", err)
	}
	p := m.portalNow(r.Context(), true)
	m.cache.drop("users")
	return httpx.OK(w, map[string]any{"live": p.Live, "warnings": p.Warnings})
}

/* ───────────── /users ───────────── */

// User is a Bitrix24 employee (who a record can be assigned to).
type User struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Active bool   `json:"active"`
}

// GET /admin/v1/crm/users: active Bitrix24 employees, kept for an hour.
func (m *Module) users(w http.ResponseWriter, r *http.Request) error {
	list, err := m.bitrixUsers(r.Context())
	if err != nil {
		return bitrixUnavailable(err)
	}
	if KTOutsider(personaFrom(r.Context())) { // names only: whose student it is
		list = slices.Clone(list)
		for i := range list {
			list[i].Email = ""
		}
	}
	return httpx.OK(w, list)
}

func (m *Module) bitrixUsers(ctx context.Context) ([]User, error) {
	if v, ok := m.cache.get("users"); ok {
		return v.([]User), nil
	}
	out := []User{}
	for start := 0; start < 1000; start += 50 {
		var page []struct {
			ID       flexInt `json:"ID"`
			Name     string  `json:"NAME"`
			LastName string  `json:"LAST_NAME"`
			Email    string  `json:"EMAIL"`
			Active   *bool   `json:"ACTIVE"`
		}
		if err := m.copy.Call(ctx, "user.get", map[string]any{
			"FILTER": map[string]any{"ACTIVE": true, "USER_TYPE": "employee"}, "start": start}, &page); err != nil {
			return nil, err
		}
		for _, u := range page {
			name := strings.TrimSpace(strings.Join(slices.DeleteFunc([]string{u.Name, u.LastName}, func(s string) bool { return s == "" }), " "))
			if name == "" {
				name = u.Email
			}
			out = append(out, User{ID: int64(u.ID), Name: name, Email: strings.ToLower(u.Email), Active: u.Active == nil || *u.Active})
		}
		if len(page) < 50 {
			break
		}
	}
	m.cache.put("users", out, time.Hour)
	return out, nil
}

/* ───────────── /list-options ───────────── */

type Option struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// GET /admin/v1/crm/list-options/{iblockID}: the options of a field that points at a Bitrix24 list
// (schools, programs, years…), sorted by name and kept for an hour.
func (m *Module) listOptionsRoute(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.Atoi(chi.URLParam(r, "iblockID"))
	if err != nil || id <= 0 {
		return httpx.BadRequest("iblockID must be a number")
	}
	list, err := m.listOptions(r.Context(), id)
	if err != nil {
		return bitrixUnavailable(err)
	}
	return httpx.OK(w, list)
}

func (m *Module) listOptions(ctx context.Context, iblockID int) ([]Option, error) {
	key := "iblock:" + strconv.Itoa(iblockID)
	if v, ok := m.cache.get(key); ok {
		return v.([]Option), nil
	}
	out := []Option{}
	for start := 0; start < 2000; start += 50 {
		var page []struct {
			ID   flexInt `json:"ID"`
			Name string  `json:"NAME"`
		}
		if err := m.copy.Call(ctx, "lists.element.get", map[string]any{
			"IBLOCK_TYPE_ID": "lists", "IBLOCK_ID": iblockID, "start": start}, &page); err != nil {
			return nil, err
		}
		for _, x := range page {
			out = append(out, Option{ID: strconv.Itoa(int(x.ID)), Value: x.Name})
		}
		if len(page) < 50 {
			break
		}
	}
	col := collate.New(language.Und)
	slices.SortStableFunc(out, func(a, b Option) int { return col.CompareString(a.Value, b.Value) })
	m.cache.put(key, out, time.Hour)
	return out, nil
}

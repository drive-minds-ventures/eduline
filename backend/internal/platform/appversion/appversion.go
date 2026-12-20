// Package appversion reads which build of the phone app is calling and can tell a build that is too old to
// update. The server serves several app builds at once: see "Old app versions" in AGENTS.md.
//
// The app sends X-App-Version (1.3.0), X-App-Platform (ios, android, web) and, after an over-the-air update,
// X-App-Update on every request. A request without them comes from something else (the dashboard, a browser
// opening a link) or from a build made before the app sent them; it is never refused.
package appversion

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	HeaderVersion  = "X-App-Version"
	HeaderPlatform = "X-App-Platform"
	HeaderUpdate   = "X-App-Update"
)

// Info is the calling app build. The zero value means the request didn't say.
type Info struct {
	Version  string // "1.3.0"
	Platform string // ios | android | web
	Update   string // the over-the-air update's id, if the build runs one
}

func (i Info) Known() bool { return i.Version != "" }

var (
	versionRe = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){0,3}$`)
	updateRe  = regexp.MustCompile(`^[0-9a-fA-F-]{1,64}$`)
)

func validPlatform(p string) bool { return p == "ios" || p == "android" || p == "web" }

// Parse reads the headers. Anything malformed counts as not sent: a header never makes a request fail.
func Parse(r *http.Request) Info {
	v := strings.TrimSpace(r.Header.Get(HeaderVersion))
	p := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderPlatform)))
	if !versionRe.MatchString(v) || !validPlatform(p) {
		return Info{}
	}
	u := strings.TrimSpace(r.Header.Get(HeaderUpdate))
	if !updateRe.MatchString(u) {
		u = ""
	}
	return Info{Version: v, Platform: p, Update: u}
}

// Compare orders two versions number by number: "1.10" is after "1.9", and "1.2" equals "1.2.0".
func Compare(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Platform is what the server knows about one store.
type Platform struct {
	Min      string // builds below this are refused (426 update_required); empty = none are
	Latest   string // the newest build in the store; builds below it are told an update exists; empty = unknown
	StoreURL string // where to get it
}

// Policy is the per-platform settings. The web app is deployed with the server, so it has none.
type Policy map[string]Platform

// Status is what GET /v1/app/version answers, and what a refused request carries.
type Status struct {
	UpdateRequired  bool    `json:"updateRequired"`
	UpdateAvailable bool    `json:"updateAvailable"`
	MinVersion      *string `json:"minVersion"`
	LatestVersion   *string `json:"latestVersion"`
	StoreURL        *string `json:"storeUrl"`
}

func (p Policy) Status(i Info) Status {
	pl := p[i.Platform]
	s := Status{MinVersion: nilIfEmpty(pl.Min), LatestVersion: nilIfEmpty(pl.Latest), StoreURL: nilIfEmpty(pl.StoreURL)}
	if !i.Known() {
		return s
	}
	s.UpdateRequired = pl.Min != "" && Compare(i.Version, pl.Min) < 0
	s.UpdateAvailable = s.UpdateRequired || (pl.Latest != "" && Compare(i.Version, pl.Latest) < 0)
	return s
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type ctxKey struct{}

// From is the calling app build, as the middleware read it.
func From(ctx context.Context) Info {
	i, _ := ctx.Value(ctxKey{}).(Info)
	return i
}

// With returns ctx carrying i (the middleware does this; tests may too).
func With(ctx context.Context, i Info) context.Context { return context.WithValue(ctx, ctxKey{}, i) }

// Middleware puts the calling build in the request's context, counts it (observe may be nil) and refuses a
// build below the platform's minimum with 426 update_required. The answer carries the store link, so the app can
// show "update" with a button. statusPath (GET /v1/app/version) always answers: it is how a refused app asks why.
func Middleware(policy Policy, statusPath string, observe func(platform, version string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			info := Parse(r)
			if observe != nil {
				observe(info.Platform, info.Version)
			}
			if st := policy.Status(info); st.UpdateRequired && r.URL.Path != statusPath {
				e := httpx.NewError(http.StatusUpgradeRequired, "update_required", "this version of the app is no longer supported").
					With("minVersion", st.MinVersion).With("storeUrl", st.StoreURL)
				httpx.WriteError(w, r, e)
				return
			}
			next.ServeHTTP(w, r.WithContext(With(r.Context(), info)))
		})
	}
}

// Handler answers GET /v1/app/version for the calling build.
func Handler(policy Policy) http.HandlerFunc {
	return httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.OK(w, policy.Status(Parse(r)))
	})
}

// Labels bounds the version label of a metric: a caller can put anything in a header, and every new value is a
// new time series. The first max distinct versions are kept; later ones count as "other".
type Labels struct {
	mu   sync.Mutex
	seen map[string]bool
	max  int
}

func NewLabels(maxVersions int) *Labels { return &Labels{seen: map[string]bool{}, max: maxVersions} }

// For returns the (platform, version) labels for a request: "none" for both when it didn't say.
func (l *Labels) For(platform, version string) (string, string) {
	if version == "" {
		return "none", "none"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.seen[version] {
		if len(l.seen) >= l.max {
			return platform, "other"
		}
		l.seen[version] = true
	}
	return platform, version
}

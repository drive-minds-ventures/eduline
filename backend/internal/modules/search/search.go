// Package search is the dashboard's one search box (GET /admin/v1/search): students, the academy's students, app
// users, tasks and files in one answer. Each module finds its own by the rules of its own list, so nobody finds what
// they couldn't open: this package only asks them all at once. Pages, settings, help, universities, classes and
// colleagues are short lists the dashboard has already; it searches those itself (apps/admin/web/searchCatalog.ts).
package search

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/staff"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/tasks"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/training"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type Module struct {
	d        *deps.Deps
	crm      *crm.Module
	training *training.Module
	staff    *staff.Module
	tasks    *tasks.Module
	files    *files.Module
}

func New(d *deps.Deps, c *crm.Module, t *training.Module, s *staff.Module, k *tasks.Module, f *files.Module) *Module {
	return &Module{d: d, crm: c, training: t, staff: s, tasks: k, files: f}
}

func (m *Module) Routes(chi.Router) {}

func (m *Module) AdminRoutes(r chi.Router) { r.Get("/search", httpx.H(m.search)) }

const (
	perGroup = 5
	maxGroup = 50
	maxTyped = 100 // letters
)

// Group is what was found of one kind, the best first; more says there are others.
type Group[T any] struct {
	Items []T  `json:"items"`
	More  bool `json:"more"`
}

// Found is the answer. Failed names the kinds that couldn't be searched just now: the others still stand.
type Found struct {
	Students Group[crm.FoundStudent]   `json:"students"`
	Academy  Group[training.Found]     `json:"academy"`
	Accounts Group[staff.FoundAccount] `json:"accounts"`
	Tasks    Group[tasks.Found]        `json:"tasks"`
	Files    Group[files.FoundFile]    `json:"files"`
	Failed   []string                  `json:"failed"`
}

var kinds = []string{"students", "academy", "accounts", "tasks", "files"}

// GET /admin/v1/search?q=&kind=&limit=: a few of each kind, or up to 50 of one.
func (m *Module) search(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > maxTyped || strings.ContainsRune(q, 0) {
		return httpx.BadRequest("q is too long")
	}
	kind := r.URL.Query().Get("kind")
	if kind != "" && !slices.Contains(kinds, kind) {
		return httpx.BadRequest("kind must be one of " + strings.Join(kinds, ", "))
	}
	limit := perGroup
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxGroup {
			return httpx.BadRequest("limit must be between 1 and 50")
		}
		limit = n
	}
	out := Found{Failed: []string{}}
	out.Students.Items, out.Academy.Items, out.Accounts.Items = []crm.FoundStudent{}, []training.Found{}, []staff.FoundAccount{}
	out.Tasks.Items, out.Files.Items = []tasks.Found{}, []files.FoundFile{}
	if utf8.RuneCountInString(q) < 2 {
		return httpx.OK(w, out)
	}
	_, p, err := crm.LoadPersona(r.Context(), m.d.DB, r)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := func(name string) {
		mu.Lock()
		defer mu.Unlock()
		out.Failed = append(out.Failed, name)
	}
	ask := func(name string, do func() error) {
		if kind != "" && kind != name {
			return
		}
		wg.Go(func() {
			defer func() { // outside the request's own goroutine nothing else catches one
				if x := recover(); x != nil {
					slog.ErrorContext(r.Context(), "search: panic", "kind", name, "panic", x)
					failed(name)
				}
			}()
			if err := do(); err != nil && r.Context().Err() == nil {
				slog.WarnContext(r.Context(), "search: a kind could not be searched", "kind", name, "err", err)
				failed(name)
			}
		})
	}
	ask("students", func() error { return fill(&out.Students)(m.crm.FindStudents(r.Context(), p, q, limit)) })
	ask("academy", func() error { return fill(&out.Academy)(m.training.Find(r, q, limit)) })
	ask("accounts", func() error { return fill(&out.Accounts)(m.staff.FindAccounts(r, q, limit)) })
	ask("tasks", func() error { return fill(&out.Tasks)(m.tasks.Find(r, q, limit)) })
	ask("files", func() error { return fill(&out.Files)(m.files.Find(r, q, limit)) })
	wg.Wait()
	// Someone whose card was found doesn't show again as an app user
	out.Accounts.Items = slices.DeleteFunc(out.Accounts.Items, func(a staff.FoundAccount) bool {
		return a.ContactID != nil && slices.ContainsFunc(out.Students.Items, func(s crm.FoundStudent) bool { return s.Key == "c"+strconv.FormatInt(*a.ContactID, 10) })
	})
	slices.Sort(out.Failed)
	return httpx.OK(w, out)
}

func fill[T any](g *Group[T]) func([]T, bool, error) error {
	return func(items []T, more bool, err error) error {
		if err == nil {
			g.Items, g.More = items, more
		}
		return err
	}
}

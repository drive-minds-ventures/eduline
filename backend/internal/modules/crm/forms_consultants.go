package crm

// Consultants' own form links (eduline-forms' /admin and src/consultants.js): /v1/forms/<form>/<code>.<tag>. A new
// deal from one is assigned to that consultant. The roster is app.form_consultants, managed in the dashboard
// (Settings → Form links, dashboard admins), with the people Bitrix24 has.
//
//   - leaves: switch them off (don't delete). Their links still work for students, but a new deal goes to the usual
//     responsible person, with a note on the deal.
//   - a link leaks: a new link (rotate). The old ones no longer assign anybody.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var (
	reConsultantRef  = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{1,39})\.([0-9a-f]{16})$`)
	reConsultantCode = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
)

type formConsultant struct {
	Code   string            `json:"code"`
	Name   string            `json:"name"`
	UserID int64             `json:"userId"`
	Forms  []string          `json:"forms"`
	Active bool              `json:"active"`
	Links  map[string]string `json:"links"` // form → link
	tag    string
}

// consultantFor checks a consultant link: the consultant, or why it doesn't assign (malformed, unknown, bad_tag,
// wrong_form, inactive; inactive comes with the consultant, for the note).
func (m *Module) consultantFor(ctx context.Context, slug, ref string) (*formConsultant, string, error) {
	match := reConsultantRef.FindStringSubmatch(ref)
	if match == nil {
		return nil, "malformed", nil
	}
	c, err := m.consultant(ctx, match[1])
	if err != nil || c == nil {
		return nil, "unknown", err
	}
	if subtle.ConstantTimeCompare([]byte(match[2]), []byte(c.tag)) != 1 {
		return nil, "bad_tag", nil
	}
	if !slices.Contains(c.Forms, slug) {
		return nil, "wrong_form", nil
	}
	if !c.Active {
		return c, "inactive", nil
	}
	return c, "", nil
}

func (m *Module) consultant(ctx context.Context, code string) (*formConsultant, error) {
	var c formConsultant
	err := m.d.DB.QueryRow(ctx, `select code, name, bitrix_user_id, forms, active, tag from app.form_consultants where code = $1`, code).
		Scan(&c.Code, &c.Name, &c.UserID, &c.Forms, &c.Active, &c.tag)
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &c, err
}

func (m *Module) consultantLinks(c *formConsultant) {
	c.Links = map[string]string{}
	for _, f := range c.Forms {
		c.Links[f] = m.d.Config.PublicURL + formsPath + f + "/" + c.Code + "." + c.tag
	}
}

func newConsultantTag() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// consultantCode: a link code from a name, Mongolian Cyrillic in Latin letters ("Ундрах" → "undrakh"), not taken.
func consultantCode(name string, taken func(string) bool) string {
	tr := map[rune]string{'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo", 'ж': "j", 'з': "z", 'и': "i", 'й': "i",
		'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'ө': "u", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ү': "u", 'ф': "f",
		'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sh", 'ъ': "", 'ы': "i", 'ь': "i", 'э': "e", 'ю': "yu", 'я': "ya"}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		s, ok := tr[r]
		if !ok {
			s = string(r)
		}
		for _, c := range s {
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
				if dash && b.Len() > 0 {
					b.WriteByte('-')
				}
				b.WriteRune(c)
				dash = false
			} else {
				dash = true
			}
		}
	}
	base := b.String()
	if len(base) > 30 {
		base = strings.TrimRight(base[:30], "-")
	}
	switch {
	case base == "":
		base = "consultant"
	case len(base) < 2:
		base += "-x"
	}
	code := base
	for n := 2; taken(code); n++ {
		code = base + "-" + strconv.Itoa(n)
	}
	return code
}

// ---- Settings → Form links (dashboard admins) ----

type formLinksOut struct {
	Enabled     bool              `json:"enabled"` // FORMS_ENABLED: until then the links open nothing
	Forms       []formInfo        `json:"forms"`
	Consultants []formConsultant  `json:"consultants"`
	General     map[string]string `json:"general"` // form → its general link
}

type formInfo struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// GET /admin/v1/crm/form-links
func (m *Module) formLinks(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	out := formLinksOut{Enabled: m.d.Config.FormsEnabled, Forms: []formInfo{}, Consultants: []formConsultant{}, General: map[string]string{}}
	for _, slug := range formSlugs {
		out.Forms = append(out.Forms, formInfo{Slug: slug, Title: regForms[slug].schema(formEnv{}, time.Now()).Title})
		out.General[slug] = m.d.Config.PublicURL + formsPath + slug
	}
	rows, err := m.d.DB.Query(ctx, `select code, name, bitrix_user_id, forms, active, tag from app.form_consultants order by active desc, name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c formConsultant
		if err := rows.Scan(&c.Code, &c.Name, &c.UserID, &c.Forms, &c.Active, &c.tag); err != nil {
			return err
		}
		m.consultantLinks(&c)
		out.Consultants = append(out.Consultants, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return httpx.OK(w, out)
}

type consultantIn struct {
	UserID *int64    `json:"userId"`
	Name   *string   `json:"name"`
	Forms  *[]string `json:"forms"`
	Active *bool     `json:"active"`
	Rotate bool      `json:"rotate"`
}

func checkConsultantForms(forms []string) error {
	if len(forms) == 0 {
		return httpx.BadRequest("choose at least one form")
	}
	for _, f := range forms {
		if regForms[f] == nil {
			return httpx.BadRequest("unknown form " + f)
		}
	}
	return nil
}

// POST /admin/v1/crm/form-links {userId, forms, name?}: a consultant from Bitrix24's people.
func (m *Module) addFormConsultant(w http.ResponseWriter, r *http.Request) error {
	var in consultantIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.UserID == nil || *in.UserID <= 0 {
		return httpx.BadRequest("userId is required")
	}
	forms := []string{}
	if in.Forms != nil {
		forms = *in.Forms
	}
	if err := checkConsultantForms(forms); err != nil {
		return err
	}
	ctx := r.Context()
	users, err := m.bitrixUsers(ctx)
	if err != nil {
		return bitrixUnavailable(err)
	}
	i := slices.IndexFunc(users, func(u User) bool { return u.ID == *in.UserID })
	if i < 0 {
		return httpx.BadRequest("no such person in Bitrix24")
	}
	name := users[i].Name
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		name = strings.TrimSpace(*in.Name)
	}
	tag, err := newConsultantTag()
	if err != nil {
		return err
	}
	who := actualFrom(ctx)
	var c formConsultant
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from app.form_consultants where bitrix_user_id = $1)`, *in.UserID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return httpx.NewError(http.StatusConflict, "consultant_exists", "This person already has form links.")
		}
		var codes []string
		if err := tx.QueryRow(ctx, `select coalesce(array_agg(code), '{}') from app.form_consultants`).Scan(&codes); err != nil {
			return err
		}
		code := consultantCode(name, func(s string) bool { return slices.Contains(codes, s) })
		if err := tx.QueryRow(ctx, `insert into app.form_consultants (code, name, bitrix_user_id, forms, tag) values ($1, $2, $3, $4, $5)
			returning code, name, bitrix_user_id, forms, active, tag`, code, name, *in.UserID, forms, tag).
			Scan(&c.Code, &c.Name, &c.UserID, &c.Forms, &c.Active, &c.tag); err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "form_links.add", "form_consultant:"+code, map[string]any{"name": name, "userId": *in.UserID, "forms": forms})
	})
	if err != nil {
		return err
	}
	m.consultantLinks(&c)
	return httpx.JSON(w, http.StatusCreated, c)
}

// PATCH /admin/v1/crm/form-links/{code} {forms?, active?, name?, rotate?}
func (m *Module) patchFormConsultant(w http.ResponseWriter, r *http.Request) error {
	code := chi.URLParam(r, "code")
	if !reConsultantCode.MatchString(code) {
		return httpx.ErrNotFound
	}
	var in consultantIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Forms != nil {
		if err := checkConsultantForms(*in.Forms); err != nil {
			return err
		}
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return httpx.BadRequest("name can't be empty")
	}
	ctx := r.Context()
	tag := ""
	if in.Rotate {
		var err error
		if tag, err = newConsultantTag(); err != nil {
			return err
		}
	}
	var name *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		name = &n
	}
	who := actualFrom(ctx)
	var c formConsultant
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `update app.form_consultants set forms = coalesce($2, forms), active = coalesce($3, active),
				name = coalesce($4, name), tag = coalesce(nullif($5, ''), tag), updated_at = now()
			where code = $1 returning code, name, bitrix_user_id, forms, active, tag`, code, in.Forms, in.Active, name, tag).
			Scan(&c.Code, &c.Name, &c.UserID, &c.Forms, &c.Active, &c.tag)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, who.AccountID, "form_links.change", "form_consultant:"+code,
			map[string]any{"forms": in.Forms, "active": in.Active, "name": name, "rotated": in.Rotate})
	})
	if err != nil {
		return err
	}
	m.consultantLinks(&c)
	return httpx.OK(w, c)
}

// DELETE /admin/v1/crm/form-links/{code}: for a mistake; someone who leaves is switched off instead.
func (m *Module) deleteFormConsultant(w http.ResponseWriter, r *http.Request) error {
	code := chi.URLParam(r, "code")
	ctx := r.Context()
	who := actualFrom(ctx)
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from app.form_consultants where code = $1`, code)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return audit.Log(ctx, tx, who.AccountID, "form_links.delete", "form_consultant:"+code, nil)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

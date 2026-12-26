package crm

// "New student" on the dashboard's Students page: staff add a student who called or walked in. The contact and deal
// are saved in our database first, with our own numbers, and Bitrix24 gets them after (crmsync Create), so it works
// while Bitrix24 is down.
//
//   GET  /admin/v1/crm/students/new   the programmes this person may add to, and who may be the consultant
//   POST /admin/v1/crm/students       add one: 201 with the deal, or 200 with who already has the phone or e-mail
//
// A phone or e-mail that is already a contact's is never saved again silently: the answer lists those people, and the
// person either adds the programme to one of them (contactId) or says it is someone else (separate: a family shares a
// phone). Someone with an open deal in that programme gets no second one.

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type programmeDeal struct {
	Category int
	Team     string
}

// programmeDeals: the deal pipelines a student is added to, one per programme (academy, language course, degree from
// Mongolia, degree via Seoul), and the consultant team of each.
var programmeDeals = []programmeDeal{{3, "surgalt"}, {5, "d4mn"}, {7, "d2mn"}, {9, "d2kr"}}

const newStudentName = 80 // letters in a first or last name

func (m *Module) newStudentRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Get("/students/new", httpx.H(m.newStudentOptions))
	r.With(write).Post("/students", httpx.H(m.addStudent))
}

type newStudentPerson struct {
	ID   int64  `json:"id"` // Bitrix24 user
	Name string `json:"name"`
}

type newStudentProgramme struct {
	CategoryID  int                `json:"categoryId"`
	Consultants []newStudentPerson `json:"consultants"`
}

// newStudentProgrammes: where the person may add a student, with whom it may be given to. Consultants keep the
// students they add; managers and admins may give one to anyone on the programme's team.
func (m *Module) newStudentProgrammes(ctx context.Context) ([]newStudentProgramme, error) {
	p := personaFrom(ctx)
	out := []newStudentProgramme{}
	for _, d := range programmeDeals {
		ref := RecordRef{EntityTypeID: 2, CategoryID: d.Category, StageID: firstStage(d.Category), AssignedByID: p.BitrixUserID}
		if !CanEdit(p, ref) {
			continue
		}
		x := newStudentProgramme{CategoryID: d.Category, Consultants: []newStudentPerson{}}
		if p.BitrixUserID != nil {
			x.Consultants = append(x.Consultants, newStudentPerson{*p.BitrixUserID, p.Name})
		}
		if IsManager(p) {
			team, err := m.teamPeople(ctx, d.Team)
			if err != nil {
				return nil, err
			}
			for _, t := range team {
				if i := slices.IndexFunc(x.Consultants, func(c newStudentPerson) bool { return c.ID == t.ID }); i >= 0 {
					x.Consultants[i].Name = t.Name // viewing as someone: their name, not the admin's
				} else {
					x.Consultants = append(x.Consultants, t)
				}
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func firstStage(category int) string { return "C" + strconv.Itoa(category) + ":NEW" }

// teamPeople: the dashboard's own staff list, so it answers without Bitrix24.
func (m *Module) teamPeople(ctx context.Context, team string) ([]newStudentPerson, error) {
	rows, err := m.d.DB.Query(ctx, `
		select id, name from (
			select coalesce(s.bitrix_user_id, (select t.bitrix_user_id from app.crm_bitrix_tokens t where t.account_id = a.id)) as id,
			       coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)) as name
			from app.staff_members s join app.accounts a on a.id = s.account_id
			where s.active and $1 = any(s.teams)) x
		where id is not null order by name, id`, team)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p newStudentPerson, err error) {
		return p, r.Scan(&p.ID, &p.Name)
	})
}

// GET /admin/v1/crm/students/new
func (m *Module) newStudentOptions(w http.ResponseWriter, r *http.Request) error {
	list, err := m.newStudentProgrammes(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"programmes": list})
}

type newStudentIn struct {
	CategoryID   int    `json:"categoryId"`
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	PhoneCountry string `json:"phoneCountry"` // 976 | 82 | other
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	AssignedByID int64  `json:"assignedById"`
	ContactID    int64  `json:"contactId"` // add the programme to this person (one of the matches)
	Separate     bool   `json:"separate"`  // not one of the matches: someone else with the same phone

	deal map[string]any // more of the new deal's fields (the customer centre's first contact, customers.go)
	// From a chat on a page (customers_social.go): the phone may not be known yet; known = ContactID is their card for
	// sure, without a phone to find it by; made runs with the deal's own transaction.
	noPhone, known bool
	made           func(tx pgx.Tx, contactID, dealID int64) error
}

// studentMatch is a person who already has the phone or e-mail.
type studentMatch struct {
	ContactID int64 `json:"contactId"`
	// Name is empty when the person may not open any of the student's records; SameName still says if it is the one typed.
	Name       string           `json:"name"`
	SameName   bool             `json:"sameName"`
	Programmes []matchProgramme `json:"programmes"`
}

type matchProgramme struct {
	CategoryID int    `json:"categoryId"`
	Open       bool   `json:"open"`
	Consultant string `json:"consultant"`
	DealID     *int64 `json:"dealId"` // when the person may open it
}

var (
	errNewStudentName  = httpx.NewError(http.StatusBadRequest, "bad_name", "Enter the student’s name.")
	errNewStudentScope = httpx.NewError(http.StatusForbidden, "programme_forbidden", "You can’t add students to this programme.")
	errNewStudentOwner = httpx.NewError(http.StatusBadRequest, "bad_consultant", "Choose a consultant from this programme’s team.")
	errNewStudentCopy  = httpx.NewError(http.StatusServiceUnavailable, "copy_not_ready", "The student list is still being prepared. Try again in a few minutes.")
	errNewStudentBusy  = httpx.NewError(http.StatusConflict, "already_adding", "Someone is adding a student with this phone right now. Try again in a moment.")
	errNewStudentMatch = httpx.NewError(http.StatusConflict, "match_changed", "This student could not be found again. Check the phone and try once more.")
	errNewStudentOpen  = httpx.NewError(http.StatusConflict, "already_open", "This student is already registered in this programme.")
)

// POST /admin/v1/crm/students
func (m *Module) addStudent(w http.ResponseWriter, r *http.Request) error {
	var in newStudentIn
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	programmes, err := m.newStudentProgrammes(r.Context())
	if err != nil {
		return err
	}
	id, matches, err := m.addPerson(r.Context(), in, programmes)
	return newStudentAnswer(w, id, matches, err)
}

func newStudentAnswer(w http.ResponseWriter, id int64, matches []studentMatch, err error) error {
	if err != nil {
		return err
	}
	if id == 0 {
		return httpx.OK(w, map[string]any{"created": false, "matches": matches})
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"created": true, "entityTypeId": 2, "id": id})
}

// addPerson makes the contact and deal in one of these programmes, or answers who already has the phone or e-mail (id 0).
func (m *Module) addPerson(ctx context.Context, in newStudentIn, programmes []newStudentProgramme) (id int64, matches []studentMatch, err error) {
	first, last := cleanName(in.FirstName), cleanName(in.LastName)
	if first == "" || len([]rune(first)) > newStudentName || len([]rune(last)) > newStudentName {
		return 0, nil, errNewStudentName
	}
	phone, msg := formPhone{}, ""
	if !in.noPhone {
		phone, msg = normalizePhone(in.PhoneCountry, in.Phone)
	}
	if msg != "" {
		return 0, nil, httpx.NewError(http.StatusBadRequest, "bad_phone", msg)
	}
	email := ""
	if strings.TrimSpace(in.Email) != "" {
		if email, msg = normalizeEmail(in.Email); msg != "" {
			return 0, nil, httpx.NewError(http.StatusBadRequest, "bad_email", msg)
		}
	}
	i := slices.IndexFunc(programmes, func(p newStudentProgramme) bool { return p.CategoryID == in.CategoryID })
	if i < 0 {
		return 0, nil, errNewStudentScope
	}
	if !slices.ContainsFunc(programmes[i].Consultants, func(c newStudentPerson) bool { return c.ID == in.AssignedByID }) {
		return 0, nil, errNewStudentOwner
	}
	if m.copy == nil || !m.copy.Holds(ctx, 2) || !m.copy.Holds(ctx, contactType) {
		return 0, nil, errNewStudentCopy
	}

	// One at a time per phone: a double press or two people at once would otherwise both find nobody.
	err = pgx.BeginFunc(ctx, m.d.DB, func(lock pgx.Tx) error {
		var got bool
		if err := lock.QueryRow(ctx, `select pg_try_advisory_xact_lock(hashtextextended('crm.new_student:' || $1, 0))`, phone.E164).Scan(&got); err != nil {
			return err
		}
		if !got {
			return errNewStudentBusy
		}
		ids, asked, err := m.formMatches(ctx, phone, email)
		if err != nil {
			return err
		}
		switch {
		case in.ContactID != 0:
			if !in.known && !slices.Contains(ids, in.ContactID) {
				return errNewStudentMatch
			}
			open, err := m.formOpenDeal(ctx, m.portalNow(ctx, false).Portal, in.ContactID, in.CategoryID)
			if err != nil {
				return err
			}
			if open != nil {
				return errNewStudentOpen
			}
		case len(ids) > 0 && !in.Separate:
			matches, err = m.studentMatches(ctx, ids, first, last)
			return err
		}
		id, err = m.makeStudent(ctx, in, first, last, phone, email, asked)
		return err
	})
	return id, matches, err
}

func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

func (m *Module) makeStudent(ctx context.Context, in newStudentIn, first, last string, phone formPhone, email string, asked bool) (int64, error) {
	const action = "student.create"
	name := strings.TrimSpace(last + " " + first)
	// Through the webhook, not in the person's name: their Bitrix24 sign-in may not be answering, and may not be
	// allowed to make contacts. Our log has who did it.
	who := Unsent{Via: "webhook", Action: action, AccountID: actualFrom(ctx).AccountID}
	contactID := in.ContactID
	if contactID == 0 {
		fields := map[string]any{"NAME": first, "ASSIGNED_BY_ID": in.AssignedByID, "SOURCE_DESCRIPTION": "Eduline dashboard"}
		if phone.E164 != "" {
			fields["PHONE"] = []any{map[string]any{"VALUE": phone.E164, "VALUE_TYPE": "MOBILE"}}
		}
		find := map[string]any{"NAME": first}
		if last != "" {
			fields["LAST_NAME"], find["LAST_NAME"] = last, last
		}
		if email != "" {
			fields["EMAIL"] = []any{map[string]any{"VALUE": email, "VALUE_TYPE": "HOME"}}
		}
		c := who
		c.Log = LogData{Title: name, Via: c.Via}
		var err error
		if contactID, err = m.copy.Create(ctx, contactType, fields, find, c, func(tx pgx.Tx, id int64) error {
			return m.logTx(ctx, tx, action, contactType, id, c.Log)
		}); err != nil {
			return 0, err
		}
	}
	title := name
	if strings.HasSuffix(email, testDomain) {
		title = testPrefix + " " + title
	}
	fields := map[string]any{"title": title, "categoryId": in.CategoryID, "stageId": firstStage(in.CategoryID),
		"contactId": contactID, "assignedById": in.AssignedByID, "sourceDescription": "Eduline dashboard"}
	maps.Copy(fields, in.deal)
	c := who
	c.ContactID, c.Log = contactID, LogData{Title: title, Via: who.Via}
	id, err := m.copy.Create(ctx, 2, fields, map[string]any{"categoryId": in.CategoryID, "contactId": contactID, "title": title}, c,
		func(tx pgx.Tx, id int64) error {
			if in.made != nil {
				if err := in.made(tx, contactID, id); err != nil {
					return err
				}
			}
			return m.logTx(ctx, tx, action, 2, id, c.Log)
		})
	if err != nil {
		return 0, err
	}
	comment := ""
	if in.ContactID != 0 && (phone.E164 != "" || email != "") {
		if err := m.addContactWays(ctx, who, contactID, title, phone, email); err != nil {
			logWarn(ctx, "crm: new student: phone or e-mail not added to the contact", err)
			comment = "Бүртгэхэд оруулсан утас/и-мэйлийг харилцагч дээр нэмж чадсангүй, гараар нэмнэ үү: " + strings.TrimSpace(phone.E164+" "+email)
		}
	} else if !asked {
		comment = "Bitrix24 хариу өгөөгүй тул ижил утас/и-мэйлтэй харилцагч байгаа эсэхийг бүрэн шалгаж чадсангүй. Давхардсан эсэхийг шалгана уу."
	}
	if comment != "" {
		note := who
		note.EntityTypeID, note.ItemID, note.ContactID, note.Log = 2, id, contactID, c.Log
		note.Comment = comment
		if _, err := m.copy.Save(ctx, []Unsent{note}, func(pgx.Tx) error { return nil }); err != nil {
			logWarn(ctx, "crm: new student: note not saved", err) // the student is
		}
	}
	m.Bump(2)
	m.Bump(contactType)
	return id, nil
}

// addContactWays adds a phone or e-mail the contact doesn't have yet (they were found by the other one). What they have
// stays.
func (m *Module) addContactWays(ctx context.Context, who Unsent, contactID int64, title string, phone formPhone, email string) error {
	ctx, cancel := context.WithTimeout(ctx, matchLookup) // only a contact we don't hold waits for Bitrix24
	defer cancel()
	existing, held, err := m.formContact(ctx, contactID)
	if err != nil {
		return err
	}
	if existing == nil {
		return errNewStudentMatch
	}
	fields := map[string]any{}
	if phones, add := withMulti(existing["PHONE"], phone.E164, "MOBILE", phoneMatches(phone)); add {
		fields["PHONE"] = phones
	}
	if email != "" {
		if emails, add := withMulti(existing["EMAIL"], email, "HOME", func(v string) bool { return strings.EqualFold(strings.TrimSpace(v), email) }); add {
			fields["EMAIL"] = emails
		}
	}
	if len(fields) == 0 {
		return nil
	}
	c := who
	c.EntityTypeID, c.ItemID, c.ContactID, c.Fields = contactType, contactID, contactID, fields
	c.Log = LogData{Title: title, Changes: formChanges(existing, fields), Via: who.Via}
	if held {
		if held, err = m.copy.Save(ctx, []Unsent{c}, func(tx pgx.Tx) error { return m.logTx(ctx, tx, c.Action, contactType, contactID, c.Log) }); err != nil || held {
			return err
		}
	}
	// Only Bitrix24 has them (a Customer Center lead): written there.
	if err := m.copy.CallAs(ctx, "", "crm.contact.update", map[string]any{"id": contactID, "fields": fields}, nil); err != nil {
		return err
	}
	m.logAction(ctx, c.Action, contactType, contactID, c.Log)
	return nil
}

// studentMatches describes the people found: their programmes from our copy, and their name only where the person may
// open one of those records.
func (m *Module) studentMatches(ctx context.Context, ids []int64, first, last string) ([]studentMatch, error) {
	p, portal := personaFrom(ctx), m.portalNow(ctx, false).Portal
	names := map[int64]string{}
	if users, err := m.bitrixUsers(ctx); err == nil {
		for _, u := range users {
			names[u.ID] = u.Name
		}
	}
	out := []studentMatch{}
	for _, id := range ids[:min(len(ids), 5)] {
		c, _, err := m.formContact(ctx, id)
		if err != nil {
			logWarn(ctx, "crm: new student: contact not read", err)
		}
		x := studentMatch{ContactID: id, Programmes: []matchProgramme{},
			SameName: strings.EqualFold(cleanName(str(c["NAME"])), first) && (last == "" || strings.EqualFold(cleanName(str(c["LAST_NAME"])), last))}
		deals, err := m.contactDeals(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, d := range deals {
			ref := refOf(2, d)
			if !slices.ContainsFunc(programmeDeals, func(x programmeDeal) bool { return x.Category == ref.CategoryID }) {
				continue
			}
			mp := matchProgramme{CategoryID: ref.CategoryID, Open: formStageOpen(portal, ref.StageID)}
			if ref.AssignedByID != nil {
				mp.Consultant = names[*ref.AssignedByID]
			}
			if CanRead(p, ref) {
				dealID := num(d["id"])
				mp.DealID = &dealID
				x.Name = strings.TrimSpace(str(c["LAST_NAME"]) + " " + str(c["NAME"]))
			}
			x.Programmes = append(x.Programmes, mp)
		}
		out = append(out, x)
	}
	return out, nil
}

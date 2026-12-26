package crm

// People who wrote to Eduline's pages on Facebook or Instagram (modules/social), in the customer centre's lists next
// to Bitrix24's chats. A thread is a customer whose number is the thread's below zero, so picking up, the answers,
// the sides and the ending are the same routes and the same table (app.customer_intakes) as for a Bitrix24 deal.
//
// Nobody twice: a page's people come from Bitrix24's open line or from the page itself, never both. While they come
// from the page, the deals Bitrix24 makes of the same messages are left out of the list (bitrixTwins), but only while
// the page works: someone shown twice is better than someone nobody sees.

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// fLeadSource: Мэдээллийн эх сурвалж, on the deals of the three programmes from Mongolia.
const fLeadSource = "ufCrm_1779886499"

var leadSource = map[string]string{"facebook": "91", "instagram": "93"}

// SocialSource is a Bitrix24 source, for the page's "which chats of Bitrix24 are the same people".
type SocialSource = ccSource

func (m *Module) SocialSources(ctx context.Context) ([]SocialSource, error) {
	return ccSources.Get(ctx, m.d.DB)
}

type customerThread struct {
	ID       int64  `json:"threadId"`
	Channel  string `json:"channel"` // facebook | instagram
	Page     string `json:"page"`
	LastText string `json:"lastText"`
	Unread   bool   `json:"unread"`
	HasCard  bool   `json:"hasCard"` // they were a student of ours before
}

// worksSocial: whose list a page's chat is in. A chat is private words, so it is the side's own people and the managers.
func worksSocial(p Persona, side string) bool {
	return EditsAll(p) || slices.Contains(CustomerSides(p), side)
}

const socialCustomer = `select t.id, t.channel, case when t.channel = 'instagram' and p.ig_name <> '' then p.ig_name else p.name end, t.name,
	t.username, t.last_text, t.last_in_at > coalesce(t.seen_at, '-infinity'), coalesce(t.contact_id, 0), t.waiting_since, t.last_at, p.side
	from app.social_threads t join app.social_pages p on p.id = t.page where t.waiting_since is not null`

func (m *Module) socialCustomers(ctx context.Context, where string, args ...any) ([]*customer, error) {
	rows, err := m.d.DB.Query(ctx, socialCustomer+where, args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*customer, error) {
		c, t := &customer{Kind: "chat"}, &customerThread{}
		var username string
		var unread *bool
		if err := row.Scan(&t.ID, &t.Channel, &t.Page, &c.Name, &username, &t.LastText, &unread, &c.contactID, &c.Since, &c.LastActivity, &c.side); err != nil {
			return nil, err
		}
		t.Unread, t.HasCard = unread != nil && *unread, c.contactID != 0
		if c.Name == "" && username != "" {
			c.Name = "@" + username
		}
		c.ID, c.Channel, c.Social = -t.ID, t.Page, t
		return c, nil
	})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	ids := make([]int64, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	known, err := m.intakes(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if k, ok := known[c.ID]; ok {
			since := c.Since
			c.merge(k, actualFrom(ctx).AccountID)
			c.Since, c.hidden = since, false // waiting_since says it: a finished one has none
		}
	}
	return list, nil
}

// bitrixTwins says which Bitrix24 deals are people a connected page already brings.
func (m *Module) bitrixTwins(ctx context.Context) (func(source string, created time.Time) bool, error) {
	rows, err := m.d.DB.Query(ctx, `select x, direct_since from app.social_pages cross join unnest(bitrix_sources) x where chats_from = 'direct' and status = 'ok'`)
	if err != nil {
		return nil, err
	}
	since := map[string]time.Time{}
	var source string
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&source, &at}, func() error { since[source] = at; return nil })
	return func(source string, created time.Time) bool {
		at, ok := since[source]
		return ok && created.After(at)
	}, err
}

// markTwins: the same name from Bitrix24 and from a page is maybe one person; staff are told, nothing is joined.
func markTwins(list []*customer) {
	name := func(c *customer) string { return strings.ToLower(cleanName(c.Name)) }
	bitrix, direct := map[string]bool{}, map[string]bool{}
	for _, c := range list {
		if n := name(c); n != "" && c.Social != nil {
			direct[n] = true
		} else if n != "" {
			bitrix[n] = true
		}
	}
	for _, c := range list {
		c.Twin = bitrix[name(c)] && direct[name(c)]
	}
}

// socialCustomer is customerDeal for a page's chat.
func (m *Module) socialCustomer(ctx context.Context, p Persona, id int64) (item, *customer, error) {
	list, err := m.socialCustomers(ctx, " and t.id = $1", -id)
	if err != nil {
		return nil, nil, err
	}
	if len(list) == 0 {
		var there bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.customer_intakes where deal_id = $1 and closed_at is not null)`, id).Scan(&there); err != nil {
			return nil, nil, err
		}
		if there {
			return nil, nil, errCustomerDone
		}
		return nil, nil, httpx.ErrNotFound
	}
	if !worksSocial(p, list[0].side) {
		return nil, nil, httpx.ErrNotFound
	}
	return item{"title": list[0].Name}, list[0], nil
}

// customerPerson: who a page's chat is, said when handing them over. Facebook gives a name; the phone is asked for.
type customerPerson struct {
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	PhoneCountry string `json:"phoneCountry"`
	Phone        string `json:"phone"`
	ContactID    int64  `json:"contactId"`
	Separate     bool   `json:"separate"`
}

// finishSocial ends the talk with someone from a page. A consultation makes the student in the team's pipeline as a
// registered caller's does, and the chat goes with them to the consultant: all in one go, or nothing.
func (m *Module) finishSocial(w http.ResponseWriter, r *http.Request, c *customer, in customerEnd, who customerPerson) error {
	ctx := r.Context()
	if in.Outcome == "question" {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.endSocial(ctx, tx, c, in, 0, 0) }); err != nil {
			return err
		}
		return httpx.OK(w, map[string]any{"ok": true, "via": "", "matches": []studentMatch{}})
	}
	teams, err := m.customerTeams(ctx, c.side)
	if err != nil {
		return err
	}
	t := teams[slices.IndexFunc(teams, func(t customerTeam) bool { return t.Team == in.Team })] // checkEnd found it
	deal := map[string]any{"comments": in.words(c.side, actualFrom(ctx).Name),
		"sourceDescription": map[string]string{"facebook": "Facebook", "instagram": "Instagram"}[c.Social.Channel] + ": " + c.Social.Page}
	if portal := m.portalNow(ctx, false).Portal; t.CategoryID != 9 && portal.Fields["2"]["UF_CRM_1779886499"] != nil {
		deal[fLeadSource] = leadSource[c.Social.Channel]
	}
	student := newStudentIn{CategoryID: t.CategoryID, FirstName: who.FirstName, LastName: who.LastName, PhoneCountry: who.PhoneCountry, Phone: who.Phone,
		AssignedByID: in.ConsultantID, ContactID: who.ContactID, Separate: who.Separate, deal: deal, noPhone: strings.TrimSpace(who.Phone) == "",
		made: func(tx pgx.Tx, contact, id int64) error { return m.endSocial(ctx, tx, c, in, contact, id) }}
	if c.contactID != 0 { // back after an earlier visit: the card is theirs
		student.ContactID, student.known = c.contactID, true
	}
	id, matches, err := m.addPerson(ctx, student, []newStudentProgramme{{t.CategoryID, t.Consultants}})
	if err != nil {
		return err
	}
	if id == 0 {
		return httpx.OK(w, map[string]any{"ok": false, "via": "", "matches": matches})
	}
	return httpx.OK(w, map[string]any{"ok": true, "via": "", "matches": []studentMatch{}})
}

func (m *Module) endSocial(ctx context.Context, tx pgx.Tx, c *customer, in customerEnd, contact, deal int64) error {
	if err := saveIntake(ctx, tx, c); err != nil {
		return err
	}
	me := actualFrom(ctx).AccountID
	if _, err := tx.Exec(ctx, setAnswers, c.ID, in.Service, in.Goal, in.ByWhen, in.Note); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update app.customer_intakes set outcome = $2, team = $3, consultant_id = $4, reason = $5, result_deal_id = $6,
		taken_by = coalesce(taken_by, $7), taken_at = coalesce(taken_at, now()), closed_by = $7, closed_at = now() where deal_id = $1`,
		c.ID, in.Outcome, in.Team, nullable(in.ConsultantID), in.Reason, nullable(deal), me); err != nil {
		return err
	}
	// Handed over, the chat is new to the consultant.
	if _, err := tx.Exec(ctx, `update app.social_threads set waiting_since = null, contact_id = coalesce($2, contact_id), deal_id = coalesce($3, deal_id),
		seen_at = case when $3::bigint is null then seen_at end where id = $1`, c.Social.ID, nullable(contact), nullable(deal)); err != nil {
		return err
	}
	return audit.Log(ctx, tx, me, "customer.finish", c.target(),
		map[string]any{"outcome": in.Outcome, "team": in.Team, "consultant": in.ConsultantID, "reason": in.Reason, "deal": deal})
}

var (
	errNotSocial = httpx.NewError(http.StatusBadRequest, "not_a_chat", "Only a Facebook or Instagram chat is linked to a student.")
	errNoOpen    = httpx.NewError(http.StatusConflict, "no_open_programme", "This student has no programme under way there.")
)

// POST /admin/v1/crm/customers/{id}/link {phoneCountry, phone, contactId, categoryId}: they are already someone's
// student (found by the phone, chosen by a person): the chat goes to that consultant, and no second deal is made.
func (m *Module) linkCustomer(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PhoneCountry string `json:"phoneCountry"`
		Phone        string `json:"phone"`
		ContactID    int64  `json:"contactId"`
		CategoryID   int    `json:"categoryId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	_, c, err := m.myCustomer(r)
	if err != nil {
		return err
	}
	if c.Social == nil {
		return errNotSocial
	}
	phone, msg := normalizePhone(in.PhoneCountry, in.Phone)
	if msg != "" {
		return httpx.NewError(http.StatusBadRequest, "bad_phone", msg)
	}
	ids, _, err := m.formMatches(ctx, phone, "")
	if err != nil {
		return err
	}
	i := slices.IndexFunc(programmeDeals, func(d programmeDeal) bool { return d.Category == in.CategoryID })
	if i < 0 || !slices.Contains(ids, in.ContactID) {
		return errNewStudentMatch
	}
	open, err := m.formOpenDeal(ctx, m.portalNow(ctx, false).Portal, in.ContactID, in.CategoryID)
	if err != nil {
		return err
	}
	if open == nil {
		return errNoOpen
	}
	end := customerEnd{customerAnswers: c.Answers, Outcome: "consult", Team: programmeDeals[i].Team, ConsultantID: num(open["assignedById"])}
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		return m.endSocial(ctx, tx, c, end, in.ContactID, num(open["id"]))
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

/* ───────────── for modules/social ───────────── */

// SocialAccess: who may read a page's chat, and who may answer. While the person is the customer centre's, that is the
// people of its side and the managers; once handed over, whoever works the student: their consultant, that team's
// manager and the managers of every student. Others who may look at the student's card (documents, accounting…) don't
// read their private messages. When a student comes back, their consultant from before still reads, and doesn't answer.
func (m *Module) SocialAccess(ctx context.Context, p Persona, side string, centre bool, contactID int64) (read, write bool, err error) {
	if EditsAll(p) || (centre && worksSocial(p, side)) {
		return true, true, nil
	}
	if contactID == 0 {
		return false, false, nil
	}
	sel := append([]string{"id", "categoryId", "stageId", "assignedById"}, whereFields[2]...)
	deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, contactID, 0, outsideCC, sel, 50)
	if err != nil {
		return false, false, bitrixUnavailable(err)
	}
	works := slices.ContainsFunc(deals, func(d item) bool { return worksStudent(p, refOf(2, d)) })
	return works, works && !centre, nil
}

func worksStudent(p Persona, ref RecordRef) bool {
	if !CanEdit(p, ref) {
		return false
	}
	if p.BitrixUserID != nil && ref.AssignedByID != nil && *p.BitrixUserID == *ref.AssignedByID {
		return true
	}
	return slices.ContainsFunc(programmeDeals, func(d programmeDeal) bool {
		return d.Category == ref.CategoryID && slices.Contains(p.Teams, d.Team)
	})
}

// SocialReturns: has the student nothing under way or finished well with us any more? Then a new message is the
// customer centre's again, not their old consultant's.
func (m *Module) SocialReturns(ctx context.Context, contactID int64) (bool, error) {
	deals, err := m.contactDeals(ctx, contactID)
	if err != nil {
		return false, err
	}
	portal := m.portalNow(ctx, false).Portal
	return !slices.ContainsFunc(deals, func(d item) bool {
		stage := str(d["stageId"])
		if s := portal.StageOf(stage); s != nil {
			return s.Semantics != "failure"
		}
		return !strings.HasSuffix(stage, ":LOSE")
	}), nil
}

// PhoneFound is a phone number someone wrote in a chat.
type PhoneFound struct {
	Country string `json:"country"` // 976 | 82
	Phone   string `json:"phone"`   // as typed in a form: without the country
}

var rePhone = regexp.MustCompile(`\+?\d(?:[ .\-]?\d){7,13}`)

// PhonesIn finds the Mongolian and Korean mobile numbers in what someone wrote.
func PhonesIn(texts []string) []PhoneFound {
	out := []PhoneFound{}
	for _, t := range texts {
		for _, raw := range rePhone.FindAllString(t, -1) {
			for _, cc := range []string{"976", "82"} {
				if p, msg := normalizePhone(cc, raw); msg == "" && len(out) < 5 && !slices.Contains(out, PhoneFound{cc, p.National}) {
					out = append(out, PhoneFound{cc, p.National})
				}
			}
		}
	}
	return out
}

// nameSocial puts the card's name and phone on those who have one, from our copy: these rows show without Bitrix24 too.
func (m *Module) nameSocial(ctx context.Context, list []*customer) error {
	for _, c := range list {
		if c.Social == nil || c.contactID == 0 {
			continue
		}
		var name, phone string
		err := m.d.DB.QueryRow(ctx, `select trim(coalesce(fields->>'LAST_NAME', '') || ' ' || coalesce(fields->>'NAME', '')), coalesce(fields->'PHONE'->0->>'VALUE', '')
			from app.crm_records where entity_type_id = 3 and id = $1 and deleted_at is null`, c.contactID).Scan(&name, &phone)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if name != "" {
			c.Name = name
		}
		c.Phone = phone
	}
	return nil
}

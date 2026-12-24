package crm

// Handing a student over between two consultants of one programme, for a student who signed up with the wrong one.
// The one responsible offers the student to a colleague, or a colleague requests them; the other person accepts or
// declines, and no manager is needed. A manager of the team may answer for either, or change the consultant at once.
//
//	GET  /admin/v1/crm/handovers                 what waits for this person, what they asked, and the history
//	GET  /admin/v1/crm/handovers/deal/{id}       for the student's card: who it can go to, and what is open
//	POST /admin/v1/crm/handovers/find            {contact}: who has the student with this phone or e-mail
//	POST /admin/v1/crm/handovers                 offer, request or (managers) direct
//	POST /admin/v1/crm/handovers/{id}/{action}   accept | decline | cancel | seen
//
// Accepting changes the responsible person of the deal, of its smart-process items and (when nothing else of the
// student stays with the old consultant) of the contact, all through our copy like any other change, and moves the open
// to-dos and the app chat. A signed contract's bonus stays with whoever had the student when it was signed.
//
// A consultant can't open a colleague's student, so a request starts from a phone or e-mail they already have, and
// the answer says only which colleague has the student and the first letter of the name.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

const (
	handOffer   = "offer"
	handRequest = "request"
	handDirect  = "direct"

	handoverNote = 500 // letters in a note or an answer
)

var (
	errHandoverPending  = httpx.NewError(http.StatusConflict, "already_pending", "This student already has a handover waiting for an answer.")
	errHandoverOutdated = httpx.NewError(http.StatusConflict, "outdated", "Someone else changed this student’s consultant first.")
	errHandoverAnswered = httpx.NewError(http.StatusConflict, "already_answered", "This was already answered.")
	errHandoverPerson   = httpx.NewError(http.StatusBadRequest, "bad_consultant", "Choose another consultant from this programme’s team.")
	errHandoverContact  = httpx.NewError(http.StatusBadRequest, "bad_contact", "Enter the student’s whole phone number or e-mail.")
	errHandoverNoOwner  = httpx.NewError(http.StatusConflict, "no_owner", "Nobody is responsible for this student. Ask your manager.")
	errHandoverNoUser   = httpx.NewError(http.StatusForbidden, "no_bitrix_user", "Your account isn’t linked to a Bitrix24 user. Ask an admin.")
	errHandoverBusy     = httpx.NewError(http.StatusConflict, "busy", "Someone is answering this right now. Try again in a moment.")
)

func (m *Module) handoverRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Get("/handovers", httpx.H(m.handovers))
	r.Get("/handovers/deal/{id}", httpx.H(m.handoverOptions))
	r.With(write).Post("/handovers/find", httpx.H(m.findHandover))
	r.With(write).Post("/handovers", httpx.H(m.startHandover))
	r.With(write).Post("/handovers/{id}/accept", httpx.H(m.acceptHandover))
	r.With(write).Post("/handovers/{id}/decline", httpx.H(m.declineHandover))
	r.With(write).Post("/handovers/{id}/cancel", httpx.H(m.cancelHandover))
	r.With(write).Post("/handovers/{id}/seen", httpx.H(m.seenHandover))
}

func programmeTeam(category int) string {
	for _, d := range programmeDeals {
		if d.Category == category {
			return d.Team
		}
	}
	return ""
}

func managesProgramme(p Persona, category int) bool {
	return IsAdmin(p) || (p.Role == RoleManager && slices.Contains(p.Teams, programmeTeam(category)))
}

func isUser(p Persona, id int64) bool { return p.BitrixUserID != nil && *p.BitrixUserID == id }

/* ───────────── reading ───────────── */

type handover struct {
	ID         string           `json:"id"`
	Kind       string           `json:"kind"`
	Status     string           `json:"status"`
	DealID     int64            `json:"dealId"`
	CategoryID int              `json:"categoryId"`
	Student    string           `json:"student"` // only its first letter while the reader may not know whose it is
	Phone      string           `json:"phone"`   // for the one who answers an offer: they can't open the card yet
	From       newStudentPerson `json:"from"`
	To         newStudentPerson `json:"to"`
	Note       string           `json:"note"`
	Reply      string           `json:"reply"`
	Signed     bool             `json:"signed"`
	CreatedAt  time.Time        `json:"createdAt"`
	DecidedAt  *time.Time       `json:"decidedAt"`
	DecidedBy  string           `json:"decidedBy"`
	CanOpen    bool             `json:"canOpen"`
	CanAnswer  bool             `json:"canAnswer"`

	createdBy string
	seen      bool
}

// decider is who answers it; asker who waits for the answer.
func (h handover) decider() int64 {
	if h.Kind == handRequest {
		return h.From.ID
	}
	return h.To.ID
}

func (h handover) asker() int64 {
	if h.Kind == handRequest {
		return h.To.ID
	}
	return h.From.ID
}

// reader is who is told how it ended: the one who asked, or the one a manager gave the student to.
func (h handover) reader() int64 {
	if h.Kind == handOffer {
		return h.From.ID
	}
	return h.To.ID
}

func (h handover) canAnswer(p Persona) bool {
	return h.Status == "pending" && (isUser(p, h.decider()) || managesProgramme(p, h.CategoryID))
}

// view hides what the reader may not know: a requester sees the name only once the student is theirs.
func (h handover) view(p Persona) handover {
	owner := h.From.ID
	if h.Status == "accepted" {
		owner = h.To.ID
	}
	h.CanOpen = isUser(p, owner) || managesProgramme(p, h.CategoryID)
	h.CanAnswer = h.canAnswer(p)
	if !h.CanOpen && !isUser(p, h.From.ID) && h.Kind != handOffer {
		h.Student = firstLetter(h.Student)
	}
	return h
}

func firstLetter(name string) string {
	r, n := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if n == 0 {
		return ""
	}
	return string(r) + "…"
}

func (m *Module) handoversWhere(ctx context.Context, where string, limit int, args ...any) ([]handover, error) {
	rows, err := m.d.DB.Query(ctx, `select h.id::text, h.kind, h.status, h.deal_id, h.category_id, h.student_name, h.from_user, h.to_user, h.note, h.reply,
			h.signed, h.created_at, h.decided_at, coalesce(s.display_name, ''), coalesce(h.created_by::text, ''), h.answer_seen_at is not null
		from app.student_handovers h left join app.staff_members s on s.account_id = h.decided_by
		where `+where+` order by coalesce(h.decided_at, h.created_at) desc limit `+strconv.Itoa(limit), args...)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (h handover, err error) {
		return h, r.Scan(&h.ID, &h.Kind, &h.Status, &h.DealID, &h.CategoryID, &h.Student, &h.From.ID, &h.To.ID, &h.Note, &h.Reply,
			&h.Signed, &h.CreatedAt, &h.DecidedAt, &h.DecidedBy, &h.createdBy, &h.seen)
	})
	if err != nil || len(list) == 0 {
		return []handover{}, err
	}
	names := m.staffNames(ctx)
	for i := range list {
		list[i].From.Name, list[i].To.Name = names[list[i].From.ID], names[list[i].To.ID]
	}
	return list, nil
}

// staffNames: the dashboard's own staff list first, so it answers without Bitrix24; its users fill in the rest.
func (m *Module) staffNames(ctx context.Context) map[int64]string {
	names := map[int64]string{}
	if users, err := m.bitrixUsers(ctx); err == nil {
		for _, u := range users {
			names[u.ID] = u.Name
		}
	}
	rows, err := m.d.DB.Query(ctx, `select coalesce(s.bitrix_user_id, t.bitrix_user_id), s.display_name from app.staff_members s
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where coalesce(s.bitrix_user_id, t.bitrix_user_id) is not null and s.display_name <> '' order by s.active`)
	if err != nil {
		logWarn(ctx, "crm: staff names not read", err)
		return names
	}
	own, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p newStudentPerson, err error) { return p, r.Scan(&p.ID, &p.Name) })
	if err != nil {
		logWarn(ctx, "crm: staff names not read", err)
	}
	for _, p := range own {
		names[p.ID] = p.Name
	}
	return names
}

// signsIn: whether this Bitrix24 user has an active dashboard account that could answer.
func (m *Module) signsIn(ctx context.Context, user int64) (ok bool, err error) {
	err = m.d.DB.QueryRow(ctx, `select exists (select 1 from app.staff_members s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.crm_bitrix_tokens t on t.account_id = s.account_id
		where s.active and coalesce(s.bitrix_user_id, t.bitrix_user_id) = $1)`, user).Scan(&ok)
	return ok, err
}

// GET /handovers → {incoming, outgoing, answers, history}. incoming waits for this person (and, for a manager, what
// waits for someone who can't sign in); answers are how those they
// asked for ended, until they have read it, and students a manager gave them.
func (m *Module) handovers(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := personaFrom(ctx)
	out := map[string][]handover{"incoming": {}, "outgoing": {}, "answers": {}, "history": {}}
	me, cats := int64(-1), []int{}
	if p.BitrixUserID != nil {
		me = *p.BitrixUserID
	}
	for _, d := range programmeDeals {
		if managesProgramme(p, d.Category) {
			cats = append(cats, d.Category)
		}
	}
	const seen = `(h.from_user = $1 or h.to_user = $1 or h.category_id = any($2::int[]))`
	pending, err := m.handoversWhere(ctx, `h.status = 'pending' and `+seen, 200, me, cats)
	if err != nil {
		return err
	}
	for _, h := range pending {
		v := h.view(p)
		switch {
		case h.decider() == me:
			if h.Kind == handOffer {
				v.Phone = m.dealPhone(ctx, h.DealID)
			}
			out["incoming"] = append(out["incoming"], v)
		case h.asker() == me:
			out["outgoing"] = append(out["outgoing"], v)
		default: // a manager
			ok, err := m.signsIn(ctx, h.decider())
			if err != nil {
				return err
			}
			if ok {
				out["history"] = append(out["history"], v)
			} else {
				out["incoming"] = append(out["incoming"], v)
			}
		}
	}
	done, err := m.handoversWhere(ctx, `h.status <> 'pending' and `+seen, 100, me, cats)
	if err != nil {
		return err
	}
	for _, h := range done {
		v := h.view(p)
		if h.reader() == me && h.Status != "cancelled" && !h.seen && (h.Kind != handDirect || h.createdBy != actualFrom(ctx).AccountID) {
			out["answers"] = append(out["answers"], v)
		}
		out["history"] = append(out["history"], v)
	}
	return httpx.OK(w, out)
}

// dealPhone: the student's first phone, "" when it can't be read.
func (m *Module) dealPhone(ctx context.Context, deal int64) string {
	it, _, err := m.pageItem(ctx, 2, deal)
	if err != nil {
		return ""
	}
	if phones := allValues(m.contactOf(ctx, num(it["contactId"]))["PHONE"]); len(phones) > 0 {
		return phones[0]
	}
	return ""
}

func (m *Module) contactOf(ctx context.Context, id int64) map[string]any {
	if id == 0 {
		return nil
	}
	var c map[string]any
	if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": id}, &c); err != nil {
		logWarn(ctx, "crm: handover: contact not read", err)
	}
	return c
}

// studentName: the contact's name, else the deal's title.
func (m *Module) studentName(ctx context.Context, deal item) string {
	c := m.contactOf(ctx, num(deal["contactId"]))
	if name := strings.TrimSpace(str(c["LAST_NAME"]) + " " + str(c["NAME"])); name != "" {
		return name
	}
	return str(deal["title"])
}

// contractSigned: the deal is at its pipeline's success stage, which finance counts for the bonus.
func contractSigned(portal *Portal, ref RecordRef) bool {
	s := portal.StageOf(ref.StageID)
	return s != nil && s.Semantics == "success"
}

// handoverDeal reads the deal, and refuses anything but a student's programme.
func (m *Module) handoverDeal(ctx context.Context, id int64) (item, RecordRef, error) {
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return nil, ref, err
	}
	if programmeTeam(ref.CategoryID) == "" {
		return nil, ref, httpx.ErrNotFound
	}
	return it, ref, nil
}

// colleagues: the programme's team without the one responsible.
func (m *Module) colleagues(ctx context.Context, category int, owner *int64) ([]newStudentPerson, error) {
	team, err := m.teamPeople(ctx, programmeTeam(category))
	if err != nil {
		return nil, err
	}
	out := []newStudentPerson{}
	for _, x := range team {
		if (owner == nil || x.ID != *owner) && !slices.ContainsFunc(out, func(y newStudentPerson) bool { return y.ID == x.ID }) {
			out = append(out, x)
		}
	}
	return out, nil
}

// GET /handovers/deal/{id}
func (m *Module) handoverOptions(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	p := personaFrom(ctx)
	_, ref, err := m.handoverDeal(ctx, id)
	if err != nil {
		return err
	}
	if !CanEdit(p, ref) {
		return errCantEdit
	}
	people, err := m.colleagues(ctx, ref.CategoryID, ref.AssignedByID)
	if err != nil {
		return err
	}
	var open *handover
	pending, err := m.handoversWhere(ctx, `h.status = 'pending' and h.deal_id = $1`, 1, id)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		v := pending[0].view(p)
		open = &v
	}
	return httpx.OK(w, map[string]any{"colleagues": people, "direct": managesProgramme(p, ref.CategoryID) || EditsAll(p),
		"signed": contractSigned(m.portalNow(ctx, false).Portal, ref), "pending": open})
}

type handoverMatch struct {
	DealID     int64            `json:"dealId"`
	CategoryID int              `json:"categoryId"`
	Student    string           `json:"student"`
	Consultant newStudentPerson `json:"consultant"`
	Signed     bool             `json:"signed"`
	Pending    bool             `json:"pending"`
	// CanOpen: the person may open the card themselves (their own student, or a manager's team).
	CanOpen bool `json:"canOpen"`
	// CanRequest is false for another team's programme: that is another form, and a manager's decision.
	CanRequest bool `json:"canRequest"`
}

// contactDealsFor: the students' deals, not closed as lost, of whoever has this whole phone number or e-mail.
func (m *Module) contactDealsFor(ctx context.Context, contact string) ([]item, error) {
	var phone formPhone
	var email, msg string
	if strings.Contains(contact, "@") {
		if email, msg = normalizeEmail(contact); msg != "" {
			return nil, errHandoverContact
		}
	} else {
		digits, cc := nonDigits.ReplaceAllString(contact, ""), "other"
		switch {
		case len(digits) == 8 || (strings.HasPrefix(digits, "976") && len(digits) == 11):
			cc = "976"
		case strings.HasPrefix(digits, "01") || strings.HasPrefix(digits, "82") || (strings.HasPrefix(digits, "10") && len(digits) == 10):
			cc = "82"
		}
		if len(digits) < 8 {
			return nil, errHandoverContact
		}
		if phone, msg = normalizePhone(cc, contact); msg != "" {
			return nil, errHandoverContact
		}
	}
	ids, _, err := m.formMatches(ctx, phone, email)
	if err != nil {
		return nil, bitrixUnavailable(err)
	}
	portal := m.portalNow(ctx, false).Portal
	var out []item
	for _, id := range ids[:min(len(ids), 10)] {
		deals, err := m.contactItems(ctx, m.own(ctx, 2), 2, id, 0, outsideCC, []string{"id", "title", "assignedById", "categoryId", "stageId", "contactId"}, 50)
		if err != nil {
			return nil, bitrixUnavailable(err)
		}
		for _, d := range deals {
			ref := refOf(2, d)
			if s := portal.StageOf(ref.StageID); programmeTeam(ref.CategoryID) != "" && (s == nil || s.Semantics != "failure") {
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// POST /handovers/find {contact}
func (m *Module) findHandover(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Contact string `json:"contact"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	p := personaFrom(ctx)
	deals, err := m.contactDealsFor(ctx, strings.TrimSpace(in.Contact))
	if err != nil {
		return err
	}
	ids := []int64{}
	for _, d := range deals {
		ids = append(ids, num(d["id"]))
	}
	rows, err := m.d.DB.Query(ctx, `select deal_id from app.student_handovers where status = 'pending' and deal_id = any($1)`, ids)
	if err != nil {
		return err
	}
	pending, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	names, portal := m.staffNames(ctx), m.portalNow(ctx, false).Portal
	out := []handoverMatch{}
	for _, d := range deals {
		ref := refOf(2, d)
		x := handoverMatch{DealID: num(d["id"]), CategoryID: ref.CategoryID, Student: m.studentName(ctx, d), Signed: contractSigned(portal, ref),
			CanOpen: CanRead(p, ref), Pending: slices.Contains(pending, num(d["id"]))}
		if ref.AssignedByID != nil {
			x.Consultant = newStudentPerson{*ref.AssignedByID, names[*ref.AssignedByID]}
		}
		if !x.CanOpen {
			x.Student = firstLetter(x.Student)
		}
		x.CanRequest = ref.AssignedByID != nil && p.BitrixUserID != nil && !isUser(p, *ref.AssignedByID) && slices.Contains(p.Teams, programmeTeam(ref.CategoryID))
		out = append(out, x)
	}
	return httpx.OK(w, map[string]any{"matches": out})
}

/* ───────────── asking ───────────── */

// POST /handovers {kind, dealId, toUser?, contact?, note?}
func (m *Module) startHandover(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Kind    string `json:"kind"`
		DealID  int64  `json:"dealId"`
		ToUser  int64  `json:"toUser"`
		Contact string `json:"contact"` // request: the phone or e-mail the student was found by
		Note    string `json:"note"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	a, p := actualFrom(ctx), personaFrom(ctx)
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	deal, ref, err := m.handoverDeal(ctx, in.DealID)
	if err != nil {
		return err
	}
	h := handover{Kind: in.Kind, Status: "pending", DealID: in.DealID, CategoryID: ref.CategoryID, Note: cutRunes(strings.TrimSpace(in.Note), handoverNote),
		Signed: contractSigned(m.portalNow(ctx, false).Portal, ref)}
	switch in.Kind {
	case handOffer, handDirect:
		if !CanEdit(p, ref) {
			return errCantEdit
		}
		if in.Kind == handDirect && !managesProgramme(p, ref.CategoryID) && !EditsAll(p) {
			return httpx.ErrForbidden
		}
		people, err := m.colleagues(ctx, ref.CategoryID, ref.AssignedByID)
		if err != nil {
			return err
		}
		known := slices.ContainsFunc(people, func(x newStudentPerson) bool { return x.ID == in.ToUser })
		if !known && in.Kind == handDirect && EditsAll(p) && (ref.AssignedByID == nil || *ref.AssignedByID != in.ToUser) {
			// A manager may give the student to anyone in Bitrix24, also someone of another team or without an account here
			users, err := m.bitrixUsers(ctx)
			if err != nil {
				return bitrixUnavailable(err)
			}
			known = slices.ContainsFunc(users, func(u User) bool { return u.ID == in.ToUser })
		}
		if !known {
			return errHandoverPerson
		}
		h.To.ID = in.ToUser
	case handRequest:
		if p.BitrixUserID == nil {
			return errHandoverNoUser
		}
		if !slices.Contains(p.Teams, programmeTeam(ref.CategoryID)) {
			return httpx.ErrForbidden
		}
		// Deal numbers can be guessed; the student's phone can't.
		deals, err := m.contactDealsFor(ctx, strings.TrimSpace(in.Contact))
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(deals, func(d item) bool { return num(d["id"]) == in.DealID }) {
			return httpx.ErrNotFound
		}
		h.To.ID = *p.BitrixUserID
	default:
		return httpx.BadRequest("kind must be offer, request or direct")
	}
	if ref.AssignedByID == nil {
		return errHandoverNoOwner
	}
	h.From.ID = *ref.AssignedByID
	if h.From.ID == h.To.ID {
		return errHandoverPerson
	}
	h.Student = m.studentName(ctx, deal)
	if in.Kind == handDirect {
		// The manager's change settles whatever was waiting.
		if _, err := m.d.DB.Exec(ctx, `update app.student_handovers set status = 'outdated', decided_at = now(), decided_by = nullif($2, '')::uuid
			where deal_id = $1 and status = 'pending'`, in.DealID, a.AccountID); err != nil {
			return err
		}
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `insert into app.student_handovers (kind, deal_id, category_id, student_name, from_user, to_user, note, signed, created_by)
			values ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, '')::uuid) on conflict (deal_id) where status = 'pending' do nothing returning id::text`,
			h.Kind, h.DealID, h.CategoryID, h.Student, h.From.ID, h.To.ID, h.Note, h.Signed, a.AccountID).Scan(&h.ID)
		if db.IsNoRows(err) {
			return errHandoverPending
		}
		if err != nil || h.Kind == handDirect {
			return err
		}
		return m.logTx(ctx, tx, "handover."+h.Kind, 2, h.DealID, m.handoverLog(ctx, h, deal))
	})
	if err != nil {
		return err
	}
	if in.Kind == handDirect {
		if err := m.transfer(ctx, h); err != nil {
			// Nothing is left waiting for an answer nobody was asked for.
			if _, e := m.d.DB.Exec(ctx, `delete from app.student_handovers where id = $1 and status = 'pending'`, h.ID); e != nil {
				logWarn(ctx, "crm: handover not taken back", e)
			}
			return err
		}
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"id": h.ID})
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func (m *Module) handoverLog(ctx context.Context, h handover, deal item) LogData {
	names := m.staffNames(ctx)
	return LogData{Title: str(deal["title"]), Via: "webhook", Reason: h.Note,
		Changes: []Change{{Code: "HANDOVER", Label: "Хариуцагч", Before: names[h.From.ID], After: names[h.To.ID]}}}
}

/* ───────────── answering ───────────── */

// onHandover loads one that still waits, for one person at a time.
func (m *Module) onHandover(r *http.Request, do func(ctx context.Context, h handover) error) error {
	ctx, id := r.Context(), chi.URLParam(r, "id")
	return pgx.BeginFunc(ctx, m.d.DB, func(lock pgx.Tx) error {
		var got bool
		if err := lock.QueryRow(ctx, `select pg_try_advisory_xact_lock(hashtextextended('crm.handover:' || $1, 0))`, id).Scan(&got); err != nil {
			return err
		}
		if !got {
			return errHandoverBusy
		}
		list, err := m.handoversWhere(ctx, `h.id::text = $1`, 1, id)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return httpx.ErrNotFound
		}
		return do(ctx, list[0])
	})
}

// POST /handovers/{id}/accept
func (m *Module) acceptHandover(w http.ResponseWriter, r *http.Request) error {
	return m.onHandover(r, func(ctx context.Context, h handover) error {
		if err := mayAnswer(ctx, h); err != nil {
			return err
		}
		if err := m.transfer(ctx, h); err != nil {
			return err
		}
		return httpx.OK(w, map[string]any{"ok": true, "dealId": h.DealID})
	})
}

func mayAnswer(ctx context.Context, h handover) error {
	p := personaFrom(ctx)
	if !isUser(p, h.decider()) && !managesProgramme(p, h.CategoryID) {
		return httpx.ErrNotFound // not theirs: not even that it exists
	}
	if h.Status != "pending" {
		return errHandoverAnswered
	}
	return nil
}

// POST /handovers/{id}/decline {reply?}
func (m *Module) declineHandover(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Reply string `json:"reply"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	return m.onHandover(r, func(ctx context.Context, h handover) error {
		if err := mayAnswer(ctx, h); err != nil {
			return err
		}
		return m.closeHandover(ctx, w, h, "declined", cutRunes(strings.TrimSpace(in.Reply), handoverNote))
	})
}

// POST /handovers/{id}/cancel: the one who asked takes it back.
func (m *Module) cancelHandover(w http.ResponseWriter, r *http.Request) error {
	return m.onHandover(r, func(ctx context.Context, h handover) error {
		p := personaFrom(ctx)
		if !isUser(p, h.asker()) && !managesProgramme(p, h.CategoryID) {
			return httpx.ErrNotFound
		}
		if h.Status != "pending" {
			return errHandoverAnswered
		}
		return m.closeHandover(ctx, w, h, "cancelled", "")
	})
}

func (m *Module) closeHandover(ctx context.Context, w http.ResponseWriter, h handover, status, reply string) error {
	if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := m.settleHandover(ctx, tx, h, status, reply); err != nil {
			return err
		}
		d := m.handoverLog(ctx, h, item{"title": h.Student})
		d.Reason = reply
		return m.logTx(ctx, tx, "handover."+status, 2, h.DealID, d)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (m *Module) settleHandover(ctx context.Context, tx pgx.Tx, h handover, status, reply string) error {
	tag, err := tx.Exec(ctx, `update app.student_handovers set status = $2, reply = $3, signed = $4, decided_at = now(), decided_by = nullif($5, '')::uuid
		where id = $1 and status = 'pending'`, h.ID, status, reply, h.Signed, actualFrom(ctx).AccountID)
	if err == nil && tag.RowsAffected() == 0 {
		return errHandoverAnswered
	}
	return err
}

// POST /handovers/{id}/seen: the one who asked read the answer. An admin viewing as them doesn't read it for them.
func (m *Module) seenHandover(w http.ResponseWriter, r *http.Request) error {
	p := personaFrom(r.Context())
	if p.ViewAs == nil && p.BitrixUserID != nil {
		if _, err := m.d.DB.Exec(r.Context(), `update app.student_handovers set answer_seen_at = now() where id::text = $1 and answer_seen_at is null
			and status <> 'pending' and case when kind = 'offer' then from_user else to_user end = $2`, chi.URLParam(r, "id"), *p.BitrixUserID); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

/* ───────────── the change ───────────── */

type ownedItem struct {
	et     int
	id     int64
	title  string
	fields map[string]any
}

// transfer gives the student to h.To. The deal goes last, in one transaction with the answer, so a failure on the way
// leaves the question open and accepting again finishes the rest.
func (m *Module) transfer(ctx context.Context, h handover) error {
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	deal, ref, err := m.handoverDeal(ctx, h.DealID)
	if err != nil {
		return err
	}
	if ref.AssignedByID == nil || *ref.AssignedByID != h.From.ID {
		if err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error { return m.settleHandover(ctx, tx, h, "outdated", "") }); err != nil {
			return err
		}
		return errHandoverOutdated
	}
	h.Signed = contractSigned(m.portalNow(ctx, false).Portal, ref)
	contact := num(deal["contactId"])

	var with []ownedItem
	for _, et := range []int{bitrix.SPAForPipeline[ref.CategoryID], spRefund} {
		items, err := m.contactItems(ctx, m.own(ctx, et), et, contact, h.DealID, nil, []string{"id", "title", "assignedById"}, 50)
		if err != nil {
			return bitrixUnavailable(err)
		}
		for _, x := range items {
			if num(x["assignedById"]) == h.From.ID {
				with = append(with, ownedItem{et, num(x["id"]), str(x["title"]), map[string]any{"assignedById": h.To.ID}})
			}
		}
	}
	// The contact too, so the new consultant can open it in Bitrix24, unless the old one has the student in another
	// programme.
	if contact != 0 && num(m.contactOf(ctx, contact)["ASSIGNED_BY_ID"]) == h.From.ID {
		others, err := m.contactItems(ctx, m.own(ctx, 2), 2, contact, 0, outsideCC, []string{"id", "assignedById"}, 50)
		if err != nil {
			return bitrixUnavailable(err)
		}
		if !slices.ContainsFunc(others, func(d item) bool { return num(d["id"]) != h.DealID && num(d["assignedById"]) == h.From.ID }) {
			with = append(with, ownedItem{contactType, contact, h.Student, map[string]any{"ASSIGNED_BY_ID": h.To.ID}})
		}
	}
	names := m.staffNames(ctx)
	log := func(title string) LogData {
		return LogData{Title: title, Via: "webhook", Reason: h.Note,
			Changes: []Change{{Code: "ASSIGNED_BY_ID", Label: systemLabels["ASSIGNED_BY_ID"], Before: names[h.From.ID], After: names[h.To.ID]}}}
	}
	for _, x := range with {
		if err := m.saveOwner(ctx, x, contact, log(x.title), "", nil); err != nil {
			return err
		}
	}
	fields := map[string]any{"assignedById": h.To.ID}
	// "Хариуцсан зөвлөх" is the name the student sees in the app.
	if num(deal[bitrix.FieldDealConsultant]) == h.From.ID {
		fields[bitrix.FieldDealConsultant] = h.To.ID
	}
	comment := "Сурагчийг шилжүүлэв (dashboard): " + names[h.From.ID] + " → " + names[h.To.ID]
	if err := m.saveOwner(ctx, ownedItem{2, h.DealID, str(deal["title"]), fields}, contact, log(str(deal["title"])), comment, func(tx pgx.Tx) error {
		if err := m.settleHandover(ctx, tx, h, "accepted", ""); err != nil {
			return err
		}
		return moveWork(ctx, tx, h, contact, with)
	}); err != nil {
		return err
	}
	m.Bump(2)
	m.Bump(contactType)
	for _, x := range with {
		m.Bump(x.et)
	}
	return nil
}

// saveOwner changes one record's responsible person: in our database first when our copy has it, else in
// Bitrix24. It goes
// through the webhook, since the person who accepts may not have the right to the record in Bitrix24 yet. then runs in
// the transaction that keeps the change (or, when Bitrix24 has it already, right after).
func (m *Module) saveOwner(ctx context.Context, x ownedItem, contact int64, log LogData, comment string, then func(pgx.Tx) error) error {
	const action = "handover"
	finish := func(tx pgx.Tx) error {
		if then != nil {
			if err := then(tx); err != nil {
				return err
			}
		}
		return m.logTx(ctx, tx, action, x.et, x.id, log)
	}
	if m.copy.Holds(ctx, x.et) {
		c := Unsent{EntityTypeID: x.et, ItemID: x.id, ContactID: contact, Fields: x.fields, AccountID: actualFrom(ctx).AccountID, Via: "webhook", Action: action, Log: log}
		list := []Unsent{c}
		if comment != "" {
			c.Fields, c.Comment = nil, comment
			list = append(list, c)
		}
		if saved, err := m.copy.Save(ctx, list, finish); err != nil || saved {
			return err
		}
	}
	method, params := "crm.item.update", map[string]any{"entityTypeId": x.et, "id": x.id, "fields": x.fields, "useOriginalUfNames": "Y"}
	if x.et == contactType {
		method, params = "crm.contact.update", map[string]any{"id": x.id, "fields": x.fields}
	}
	if err := m.copy.CallAs(ctx, "", method, params, nil); err != nil {
		return bitrixErr(err)
	}
	if err := pgx.BeginFunc(ctx, m.d.DB, finish); err != nil {
		return err
	}
	if comment != "" {
		m.timelineComment(ctx, x.et, x.id, comment, "")
	}
	return nil
}

// moveWork gives the new consultant what the old one still had to do for the student: open to-dos, and the app chat with
// what was read in it, so old messages don't come up as new. The chat's messages follow the deal's responsible person
// (chat/assignment.go); its own consultant is who they go to when the deal can't be read.
func moveWork(ctx context.Context, tx pgx.Tx, h handover, contact int64, with []ownedItem) error {
	ets, ids := []int32{2}, []int64{h.DealID}
	for _, x := range with {
		if x.et != contactType {
			ets, ids = append(ets, int32(x.et)), append(ids, x.id)
		}
	}
	if _, err := tx.Exec(ctx, `update app.staff_todos t set bitrix_user_id = $2 from unnest($3::int[], $4::bigint[]) as x(et, id)
		where t.bitrix_user_id = $1 and t.done_at is null and t.entity_type_id = x.et and t.item_id = x.id
		and not exists (select 1 from app.staff_todos o where o.bitrix_user_id = $2 and o.done_at is null and o.source = t.source and o.source <> ''
			and o.entity_type_id = t.entity_type_id and o.item_id = t.item_id)`,
		h.From.ID, h.To.ID, ets, ids); err != nil {
		return err
	}
	if contact == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		with people as (
			select s.account_id, coalesce(s.bitrix_user_id, t.bitrix_user_id) as id from app.staff_members s
			left join app.crm_bitrix_tokens t on t.account_id = s.account_id where s.active
		), moved as (
			update app.conversations c set consultant_id = (select account_id from people where id = $2 order by account_id limit 1)
			from app.students st
			where st.account_id = c.student_id and st.bitrix_contact_id = $3
			  and c.consultant_id in (select account_id from people where id = $1)
			  and exists (select 1 from people where id = $2)
			  and coalesce((select sp.bitrix_deal_id from app.student_programs sp where sp.student_id = c.student_id and sp.group_id = c.program and sp.status = 'active'),
			      c.routing_deal_id, case when c.program = coalesce(st.group_id, '') then st.bitrix_deal_id end) = $4
			returning c.id, c.consultant_id
		)
		insert into app.conversation_reads (conversation_id, account_id, last_read_id)
		select m.id, m.consultant_id, max(r.last_read_id) from moved m
		join app.conversation_reads r on r.conversation_id = m.id and r.account_id in (select account_id from people where id = $1)
		group by m.id, m.consultant_id
		on conflict (conversation_id, account_id) do update set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`,
		h.From.ID, h.To.ID, contact, h.DealID)
	return err
}

type signedOwner struct {
	deal, user int64
	until      time.Time
}

// signedOwners: who had each of these deals when they were handed over after the contract was signed, oldest first.
func (m *Module) signedOwners(ctx context.Context, deals []int64) ([]signedOwner, error) {
	rows, err := m.d.DB.Query(ctx, `select deal_id, from_user, decided_at from app.student_handovers
		where status = 'accepted' and signed and deal_id = any($1) order by decided_at`, deals)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (o signedOwner, err error) { return o, r.Scan(&o.deal, &o.user, &o.until) })
}

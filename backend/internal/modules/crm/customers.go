package crm

// The customer centre: people who wrote on Facebook, called or walked in, and are not a team's student yet. Two lists,
// Mongolia and Seoul, because different people work them and hand over to different teams (Cyberio, 25 Dec 2026).
//
//   GET  /admin/v1/crm/customers?side=mn|kr       who waits now, longest first
//   GET  /admin/v1/crm/customers/old?side=&q=     chats nothing happened in for customers.old_days
//   GET  /admin/v1/crm/customers/lookup?phone=    does this person exist, and who has them
//   POST /admin/v1/crm/customers                  register a caller or a walk-in, with how it ended
//   POST /admin/v1/crm/customers/{id}/take | release | side
//   PUT  /admin/v1/crm/customers/{id}/answers     the first contact's answers, kept while talking
//   POST /admin/v1/crm/customers/{id}/finish      wants a consultation: to a team and consultant; or only a question
//   POST /admin/v1/crm/customers/{id}/link        a page's chat is of someone who is already a student (customers_social.go)
//
// The chats and calls are deals of Bitrix24's CUSTOMER CENTER pipeline, read live (our copy leaves them out). What
// Bitrix24 has no field for (who picked someone up, the answers) is in app.customer_intakes. A chat becoming old
// changes nothing in Bitrix24.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/orgset"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/workhours"
)

const (
	ccPipeline = 1
	ccCall     = "C1:NEW"            // ШИНЭ ДУУДЛАГА
	ccInformed = "C1:WON"            // МЭДЭЭЛЭЛ ӨГСӨН
	ccFailed   = "C1:LOSE"           // АМЖИЛТГҮЙ
	ccMax      = 2000                // open deals read from Bitrix24, newest first
	fInquiry   = "UF_CRM_1779951654" // Лавлагааны төрөл
)

// ccTransfer: the stage whose robot copies the deal into the team's pipeline, consultant and comment included
// (robots_deals.go). Сургалт has none: its deal is made here.
var ccTransfer = map[string]string{"d2mn": "C1:UC_FIUPZ1", "d4mn": "C1:UC_Z57UA5", "d2kr": "C1:UC_VYB9IX"}

// ccInquiry: the team's option of Лавлагааны төрөл.
var ccInquiry = map[string]string{"d4mn": "279", "d2mn": "281", "surgalt": "283", "d2kr": "285"}

// ccTeams: where each side sends people.
var ccTeams = map[string][]string{workhours.MN: {"d2mn", "d4mn", "surgalt"}, workhours.KR: {"d2kr"}}

// ccServices: what someone may be looking for, by side, with the words their consultant reads.
var ccServices = map[string]map[string]string{
	workhours.MN: {"d2mn": "Солонгосын их сургууль (D2)", "d4mn": "Солонгост хэлний бэлтгэл (D4)", "surgalt": "Монголд солонгос хэлний сургалт", "unsure": "Сайн мэдэхгүй байгаа"},
	workhours.KR: {"college": "Коллеж", "bachelor": "Бакалавр", "master": "Магистр, доктор", "unsure": "Сайн мэдэхгүй байгаа"},
}

var ccGoals = map[string]string{"school": "Тодорхой сургууль, хугацаатай", "any": "Солонгос явбал болно", "other": "Өөр"}

// ccSource says which inbox a Bitrix24 source is and whose it is.
type ccSource struct {
	Source string `json:"source"` // SOURCE_ID
	Name   string `json:"name"`
	Side   string `json:"side"`
}

type ccReason struct {
	Label string `json:"label"`
	Lost  bool   `json:"lost"` // АМЖИЛТГҮЙ in Bitrix24, not МЭДЭЭЛЭЛ ӨГСӨН
}

var (
	ccSources = orgset.Table(orgset.Def{Key: "customers.sources", Group: "customers",
		Label: orgset.Text{MN: "Аль суваг аль талынх вэ", EN: "Which channel belongs to which side", KO: "채널별 담당 지역"},
		Hint: orgset.Text{
			MN: "Энд байхгүй сувгаас ирсэн хүн Монголын жагсаалтад «Суваг тодорхойгүй» гэж гарна.",
			EN: "Someone from a channel that isn't here shows in Mongolia's list, marked “Unknown channel”."},
	}, "customer_sources", []ccSource{
		{"REPEAT_SALE", "Eduline LLC", workhours.MN},
		{"1|FACEBOOKCOMMENTS", "Eduline Language Center", workhours.MN},
		{"1|FACEBOOK", "Eduline SEOUL", workhours.KR},
		{"CALL", "Утас", workhours.MN},
	}, func(v []ccSource) error {
		for i, x := range v {
			if strings.TrimSpace(x.Source) == "" || strings.TrimSpace(x.Name) == "" || len(x.Source) > 100 || len(x.Name) > 200 || ccTeams[x.Side] == nil {
				return errors.New("Суваг бүрт нэр, код, талыг бөглөнө үү.") //nolint:staticcheck // shown to the person as it is
			}
			if slices.ContainsFunc(v[:i], func(y ccSource) bool { return y.Source == x.Source }) {
				return fmt.Errorf("%s хоёр удаа бичигдсэн байна.", x.Source) //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})
	ccReplyMinutes = orgset.Number(orgset.Def{Key: "customers.reply_minutes", Group: "customers", Unit: "minutes", Min: 5, Max: 1440, Managers: true,
		Label: orgset.Text{MN: "Хэдэн минутын дотор хариулах вэ", EN: "Reply within", KO: "응답 제한 시간"},
		Hint:  orgset.Text{MN: "Ажлын цагаар тоолно. Хэтэрвэл улаанаар гарна.", EN: "Counted in office hours. Past it, the person turns red."}}, 60)
	ccOldDays = orgset.Number(orgset.Def{Key: "customers.old_days", Group: "customers", Unit: "days", Min: 1, Max: 90, Managers: true,
		Label: orgset.Text{MN: "Хэдэн хоног чимээгүй бол хуучин чат болох вэ", EN: "A chat is old after", KO: "오래된 채팅 기준"},
		Hint:  orgset.Text{MN: "«Хуучин чат» руу орно. Устахгүй, Bitrix24-д юу ч өөрчлөгдөхгүй.", EN: "It moves to “Old chats”. Nothing is deleted, and nothing changes in Bitrix24."}}, 7)
	ccReasons = orgset.Table(orgset.Def{Key: "customers.reasons", Group: "customers", Managers: true,
		Label: orgset.Text{MN: "Зөвлөгөө авахгүй дууссан шалтгаан", EN: "Why it ended without a consultation", KO: "상담 없이 종료된 사유"},
		Hint:  orgset.Text{MN: "«Зөвхөн асуулт байсан» гэж хаахад эндээс сонгоно.", EN: "The choices when someone only had a question."},
	}, "customer_reasons", []ccReason{{"Мэдээлэл аваад дууссан", false}, {"Бодоод дахин холбогдоно", false}, {"Манай үйлчилгээ биш", false},
		{"Хариу өгөөгүй", true}, {"Андуурсан, реклам", true}}, func(v []ccReason) error {
		if len(v) == 0 || len(v) > 20 {
			return errors.New("1–20 шалтгаан байна.") //nolint:staticcheck // shown to the person as it is
		}
		for i, x := range v {
			if strings.TrimSpace(x.Label) == "" || utf8.RuneCountInString(x.Label) > 80 || slices.ContainsFunc(v[:i], func(y ccReason) bool { return y.Label == x.Label }) {
				return errors.New("Шалтгаан хоосон эсвэл давхардсан байна.") //nolint:staticcheck // shown to the person as it is
			}
		}
		return nil
	})
)

/* ───────────── who works which side ───────────── */

// CustomerSides: the customer centre lists a person has; the first opens by default. An admin who names a list for a
// person (Settings → Staff) decides it. Without that, the teams with the page do (team_pages.go), with Seoul's list for
// D2 Korea and Mongolia's for the rest. Never KT's own people.
func CustomerSides(p Persona) []string {
	seoul := slices.Contains(p.Teams, "d2kr")
	both := []string{workhours.MN, workhours.KR}
	if seoul {
		both = []string{workhours.KR, workhours.MN}
	}
	if p.Role != RoleAdmin {
		listed := (p.CCSide != "" && len(p.Teams) > 0) || slices.ContainsFunc(p.Teams, func(t string) bool { return pageFor(p, pageCustomers, t) })
		if !listed || KTOutsider(p) {
			return []string{}
		}
	}
	switch {
	case p.Role == RoleAdmin && !slices.Contains(p.Teams, "cc") && p.CCSide == "":
		return both
	case p.CCSide == "both":
		return both
	case p.CCSide != "":
		return []string{p.CCSide}
	case p.Role == RoleAdmin:
		return both
	}
	return both[:1]
}

var (
	errNoCustomers   = httpx.NewError(http.StatusForbidden, "forbidden", "The customer centre’s staff and managers work this list.")
	errCustomerTaken = httpx.NewError(http.StatusConflict, "already_taken", "Someone else has just picked this person up.")
	errCustomerDone  = httpx.NewError(http.StatusConflict, "already_done", "This person has already been handed over or closed.")
)

// mayWorkCustomers: the centre's own people on either list, and whoever may edit every student.
func mayWorkCustomers(p Persona) error {
	if len(CustomerSides(p)) == 0 && !EditsAll(p) {
		return errNoCustomers
	}
	return nil
}

func sideOf(r *http.Request) (string, error) {
	side := r.URL.Query().Get("side")
	if side == "" {
		if own := CustomerSides(personaFrom(r.Context())); len(own) > 0 {
			return own[0], nil
		}
		return workhours.MN, nil
	}
	if ccTeams[side] == nil {
		return "", httpx.BadRequest("side must be mn or kr")
	}
	return side, nil
}

func (m *Module) customerRoutes(r chi.Router, write func(http.Handler) http.Handler) {
	r.Route("/customers", func(r chi.Router) {
		r.Get("/", httpx.H(m.customers))
		r.Get("/old", httpx.H(m.oldCustomers))
		r.Get("/options", httpx.H(m.customerOptions))
		r.With(write).Get("/lookup", httpx.H(m.customerLookup))
		r.With(write).Post("/", httpx.H(m.registerCustomer))
		r.With(write).Post("/{id}/take", httpx.H(m.oneAtATime(m.takeCustomer)))
		r.With(write).Post("/{id}/release", httpx.H(m.oneAtATime(m.releaseCustomer)))
		r.With(write).Post("/{id}/side", httpx.H(m.oneAtATime(m.moveCustomerSide)))
		r.With(write).Put("/{id}/answers", httpx.H(m.oneAtATime(m.saveCustomerAnswers)))
		r.With(write).Post("/{id}/finish", httpx.H(m.oneAtATime(m.finishCustomer)))
		r.With(write).Post("/{id}/link", httpx.H(m.oneAtATime(m.linkCustomer)))
	})
}

/* ───────────── the lists ───────────── */

type customerAnswers struct {
	Service string `json:"service"`
	Goal    string `json:"goal"`
	ByWhen  string `json:"byWhen"`
	Note    string `json:"note"`
}

type customer struct {
	ID            int64           `json:"id"` // the CUSTOMER CENTER deal; below zero, a page's chat (customers_social.go)
	Name          string          `json:"name"`
	Phone         string          `json:"phone"`
	Kind          string          `json:"kind"` // call | chat
	Channel       string          `json:"channel"`
	UnknownSource string          `json:"unknownSource"` // the source nobody has said the side of; "" when known
	StageID       string          `json:"stageId"`
	Since         time.Time       `json:"since"`
	LastActivity  time.Time       `json:"lastActivity"`
	WaitedMinutes int             `json:"waitedMinutes"` // in office hours, until someone picked them up
	Late          bool            `json:"late"`
	TakenBy       string          `json:"takenBy"` // "" = nobody yet
	Mine          bool            `json:"mine"`
	TakenAt       *time.Time      `json:"takenAt"`
	Answers       customerAnswers `json:"answers"`
	Social        *customerThread `json:"social"` // from a connected Facebook page or Instagram; null = from Bitrix24
	Twin          bool            `json:"twin"`   // the same name is in the list from both

	contactID int64
	side      string
	taken     string // account id
	hidden    bool   // already finished here; Bitrix24's list is a moment behind
}

type intakeRow struct {
	DealID        int64
	Side          string
	TakenBy, Name *string
	TakenAt       *time.Time
	Answers       customerAnswers
	ClosedAt      *time.Time
	UpdatedAt     time.Time
}

func (m *Module) intakes(ctx context.Context, ids []int64) (map[int64]intakeRow, error) {
	rows, err := m.d.DB.Query(ctx, `select i.deal_id, i.side, i.taken_by::text, coalesce(nullif(s.display_name, ''), a.email), i.taken_at,
			i.service, i.goal, i.by_when, i.note, i.closed_at, i.updated_at
		from app.customer_intakes i left join app.accounts a on a.id = i.taken_by left join app.staff_members s on s.account_id = i.taken_by
		where i.deal_id = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]intakeRow{}
	var x intakeRow
	_, err = pgx.ForEachRow(rows, []any{&x.DealID, &x.Side, &x.TakenBy, &x.Name, &x.TakenAt, &x.Answers.Service, &x.Answers.Goal,
		&x.Answers.ByWhen, &x.Answers.Note, &x.ClosedAt, &x.UpdatedAt}, func() error { out[x.DealID] = x; return nil })
	return out, err
}

type openCustomers struct {
	items     []item
	truncated bool
	partial   bool
}

// openCustomerDeals reads the pipeline's open deals from Bitrix24, kept for a minute (Bump clears it).
func (m *Module) openCustomerDeals(ctx context.Context) (openCustomers, error) {
	key := "customers|" + m.lists.versions([]int{2, contactType})
	if v, ok := m.lists.get(key); ok {
		return v.(openCustomers), nil
	}
	stages := []string{}
	if pipe := m.portalNow(ctx, false).PipelineOf(2, ccPipeline); pipe != nil {
		for _, s := range pipe.Stages {
			if s.Semantics == "process" {
				stages = append(stages, s.ID)
			}
		}
	}
	page := func(start int) bitrix.Cmd {
		return bitrix.Cmd{Method: "crm.item.list", Params: map[string]any{"entityTypeId": 2, "start": start, "order": map[string]string{"updatedTime": "DESC"},
			"filter": map[string]any{"categoryId": ccPipeline, "@stageId": stages}, "useOriginalUfNames": "Y",
			"select": []string{"id", "title", "stageId", "categoryId", "assignedById", "createdTime", "updatedTime", "movedTime", "lastActivityTime", "contactId", "sourceId"}}}
	}
	first, err := m.copy.Batch(ctx, map[string]bitrix.Cmd{"p0": page(0)})
	if err != nil {
		return openCustomers{}, bitrixUnavailable(err)
	}
	if why := first.Errors["p0"]; why != "" {
		return openCustomers{}, bitrixUnavailable(errString(why))
	}
	out := openCustomers{items: decodeItems(first.Results["p0"], "items"), truncated: first.Totals["p0"] > ccMax}
	more := map[string]bitrix.Cmd{}
	for start := 50; start < min(first.Totals["p0"], ccMax); start += 50 {
		more[fmt.Sprintf("p%d", start)] = page(start)
	}
	if len(more) > 0 {
		rest, err := m.copy.Batch(ctx, more)
		if err != nil {
			return openCustomers{}, bitrixUnavailable(err)
		}
		out.partial = len(rest.Errors) > 0
		for _, k := range sortedKeys(rest.Results) {
			out.items = append(out.items, decodeItems(rest.Results[k], "items")...)
		}
	}
	if !out.partial {
		m.lists.put(key, out)
	}
	return out, nil
}

func itemTime(it item, keys ...string) time.Time {
	var last time.Time
	for _, k := range keys {
		if t, err := time.Parse(time.RFC3339, str(it[k])); err == nil && t.After(last) {
			last = t
		}
	}
	return last
}

// customersNow is everyone open on a side; old says whose chat has been quiet for too long.
func (m *Module) customersNow(ctx context.Context, side string, now time.Time) (fresh, old []*customer, res openCustomers, err error) {
	res, err = m.openCustomerDeals(ctx)
	people := []*customer{}
	if worksSocial(personaFrom(ctx), side) {
		direct, socialErr := m.socialCustomers(ctx, "")
		if socialErr != nil {
			return nil, nil, res, socialErr
		}
		if people = append(people, direct...); len(people) > 0 && err != nil { // Bitrix24 is down: the pages' people can still be answered
			logWarn(ctx, "crm: customer centre: only the pages' chats are shown", err)
			err, res.partial = nil, true
		}
	}
	if err != nil {
		return nil, nil, res, err
	}
	twin, err := m.bitrixTwins(ctx)
	if err != nil {
		return nil, nil, res, err
	}
	sources, err := ccSources.Get(ctx, m.d.DB)
	if err != nil {
		return nil, nil, res, err
	}
	reply, err := ccReplyMinutes.Get(ctx, m.d.DB)
	if err != nil {
		return nil, nil, res, err
	}
	days, err := ccOldDays.Get(ctx, m.d.DB)
	if err != nil {
		return nil, nil, res, err
	}
	office, err := workhours.Load(ctx, m.d.DB, side)
	if err != nil {
		return nil, nil, res, err
	}
	ids := make([]int64, len(res.items))
	for i, it := range res.items {
		ids[i] = num(it["id"])
	}
	known, err := m.intakes(ctx, ids)
	if err != nil {
		return nil, nil, res, err
	}
	me, seen := actualFrom(ctx).AccountID, map[int64]bool{}
	for _, it := range res.items {
		c := customerOf(it, sources)
		if c.ID == 0 || seen[c.ID] || num(it["categoryId"]) != ccPipeline {
			continue
		}
		seen[c.ID] = true
		k, ok := known[c.ID]
		if ok {
			c.merge(k, me)
		} else if twin(str(it["sourceId"]), itemTime(it, "createdTime")) {
			continue // their chat is here from the page itself
		}
		people = append(people, c)
	}
	for _, c := range people {
		if c.side != side || c.hidden {
			continue
		}
		until := now
		if c.TakenAt != nil {
			until = *c.TakenAt
		}
		c.WaitedMinutes = int(office.Worked(c.Since, until) / time.Minute)
		c.Late = c.TakenAt == nil && float64(c.WaitedMinutes) > reply
		if now.Sub(c.LastActivity) > time.Duration(days*24)*time.Hour {
			old = append(old, c)
		} else {
			fresh = append(fresh, c)
		}
	}
	return fresh, old, res, m.nameSocial(ctx, append(slices.Clone(fresh), old...))
}

func customerOf(it item, sources []ccSource) *customer {
	source, stage := str(it["sourceId"]), str(it["stageId"])
	c := &customer{ID: num(it["id"]), Name: str(it["title"]), StageID: stage, Kind: "chat", side: workhours.MN, contactID: num(it["contactId"]),
		LastActivity: itemTime(it, "updatedTime", "movedTime", "lastActivityTime", "createdTime"), Since: itemTime(it, "createdTime")}
	if stage == ccCall || source == "CALL" {
		c.Kind = "call"
	}
	// Back in one of the "new" stages: they wait again since then.
	if stage == ccCall || stage == "C1:PREPARATION" {
		c.Since = cmp.Or(itemTime(it, "movedTime"), c.Since)
	}
	i := slices.IndexFunc(sources, func(s ccSource) bool { return s.Source == source })
	switch {
	case i >= 0:
		c.Channel, c.side = sources[i].Name, sources[i].Side
	case source == "" && c.Kind == "call": // the phone line is Mongolia's; Seoul has none
	default:
		c.UnknownSource = cmp.Or(source, "—")
	}
	return c
}

func (c *customer) merge(k intakeRow, me string) {
	if k.ClosedAt != nil {
		// Moved back to a new stage after it was finished: a new visit. Else Bitrix24's answer is from before.
		c.hidden = !c.Since.After(*k.ClosedAt)
		c.side = k.Side
		return
	}
	c.side, c.Answers = k.Side, k.Answers
	if k.UpdatedAt.After(c.LastActivity) {
		c.LastActivity = k.UpdatedAt
	}
	if k.TakenBy != nil && k.TakenAt != nil {
		c.TakenAt, c.Mine, c.taken = k.TakenAt, *k.TakenBy == me, *k.TakenBy
		if k.Name != nil {
			c.TakenBy = *k.Name
		}
	}
}

// nameCustomers puts the contact's own name and phone on the rows; a chat's title is only what Bitrix24 called it.
func (m *Module) nameCustomers(ctx context.Context, list []*customer) error {
	rows := make([]*Row, len(list))
	for i, c := range list {
		if rows[i] = (&Row{}); c.Social == nil {
			rows[i].ContactID = nullable(c.contactID)
		}
	}
	if err := m.attachContacts(ctx, rows, nil); err != nil {
		return bitrixUnavailable(err)
	}
	for i, r := range rows {
		if r.Contact != nil {
			list[i].Phone = r.Contact.Phone
			list[i].Name = cmp.Or(r.Contact.Name, list[i].Name)
		}
	}
	return nil
}

// GET /admin/v1/crm/customers
func (m *Module) customers(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := mayWorkCustomers(personaFrom(ctx)); err != nil {
		return err
	}
	side, err := sideOf(r)
	if err != nil {
		return err
	}
	fresh, old, res, err := m.customersNow(ctx, side, time.Now())
	if err != nil {
		return err
	}
	if err := m.nameCustomers(ctx, fresh); err != nil {
		return err
	}
	markTwins(fresh)
	slices.SortStableFunc(fresh, func(a, b *customer) int { return a.Since.Compare(b.Since) })
	if fresh == nil {
		fresh = []*customer{}
	}
	reply, err := ccReplyMinutes.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	days, err := ccOldDays.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"side": side, "items": fresh, "old": len(old), "oldAfterDays": days, "replyMinutes": reply,
		"truncated": res.truncated, "partial": res.partial})
}

const maxOld = 100

// GET /admin/v1/crm/customers/old?side=&q=: a name or a phone; the most recent first.
func (m *Module) oldCustomers(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := mayWorkCustomers(personaFrom(ctx)); err != nil {
		return err
	}
	side, err := sideOf(r)
	if err != nil {
		return err
	}
	_, old, _, err := m.customersNow(ctx, side, time.Now())
	if err != nil {
		return err
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); utf8.RuneCountInString(q) >= 2 {
		people, err := m.searchContacts(ctx, m.d.Bitrix, q, true)
		if err != nil {
			return bitrixUnavailable(err)
		}
		low := strings.ToLower(q)
		old = slices.DeleteFunc(old, func(c *customer) bool {
			return !strings.Contains(strings.ToLower(c.Name), low) && !slices.Contains(people, c.contactID)
		})
	}
	total := len(old)
	slices.SortStableFunc(old, func(a, b *customer) int { return b.LastActivity.Compare(a.LastActivity) })
	old = append([]*customer{}, old[:min(len(old), maxOld)]...)
	if err := m.nameCustomers(ctx, old); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"items": old, "total": total})
}

type customerTeam struct {
	Team        string             `json:"team"`
	CategoryID  int                `json:"categoryId"`
	Consultants []newStudentPerson `json:"consultants"`
}

func (m *Module) customerTeams(ctx context.Context, side string) ([]customerTeam, error) {
	out := []customerTeam{}
	for _, d := range programmeDeals {
		if !slices.Contains(ccTeams[side], d.Team) {
			continue
		}
		people, err := m.teamPeople(ctx, d.Team)
		if err != nil {
			return nil, err
		}
		out = append(out, customerTeam{Team: d.Team, CategoryID: d.Category, Consultants: append([]newStudentPerson{}, people...)})
	}
	slices.SortFunc(out, func(a, b customerTeam) int {
		return slices.Index(ccTeams[side], a.Team) - slices.Index(ccTeams[side], b.Team)
	})
	return out, nil
}

// GET /admin/v1/crm/customers/options?side=
func (m *Module) customerOptions(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if err := mayWorkCustomers(personaFrom(ctx)); err != nil {
		return err
	}
	side, err := sideOf(r)
	if err != nil {
		return err
	}
	teams, err := m.customerTeams(ctx, side)
	if err != nil {
		return err
	}
	reasons, err := ccReasons.Get(ctx, m.d.DB)
	if err != nil {
		return err
	}
	labels := []string{}
	for _, x := range reasons {
		labels = append(labels, x.Label)
	}
	return httpx.OK(w, map[string]any{"teams": teams, "reasons": labels})
}

// GET /admin/v1/crm/customers/lookup?phoneCountry=&phone=
func (m *Module) customerLookup(w http.ResponseWriter, r *http.Request) error {
	ctx, q := r.Context(), r.URL.Query()
	if err := mayWorkCustomers(personaFrom(ctx)); err != nil {
		return err
	}
	phone, msg := normalizePhone(q.Get("phoneCountry"), q.Get("phone"))
	if msg != "" {
		return httpx.NewError(http.StatusBadRequest, "bad_phone", msg)
	}
	ids, asked, err := m.formMatches(ctx, phone, "")
	if err != nil {
		return err
	}
	matches, err := m.studentMatches(ctx, ids, "", "")
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"matches": matches, "complete": asked})
}

/* ───────────── working on one ───────────── */

// oneAtATime: one change to a person at a time. Two people ending the same talk together would otherwise both find it
// open, and Bitrix24 would make a deal for each; an answer saved during the ending would open it again. The others
// wait, without holding a database connection, and then see what the first one did.
func (m *Module) oneAtATime(change httpx.HandlerFunc) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, until := r.Context(), time.Now().Add(20*time.Second)
		for {
			got := false
			err := pgx.BeginFunc(ctx, m.d.DB, func(lock pgx.Tx) error {
				if err := lock.QueryRow(ctx, `select pg_try_advisory_xact_lock(hashtextextended('crm.customer:' || $1, 0))`, chi.URLParam(r, "id")).Scan(&got); err != nil || !got {
					return err
				}
				return change(w, r)
			})
			if err != nil || got {
				return err
			}
			if time.Now().After(until) {
				return errCustomerTaken
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}

// myCustomer is customerDeal for a change: a colleague who has them must be taken over from first (take with force).
func (m *Module) myCustomer(r *http.Request) (item, *customer, error) {
	it, c, err := m.customerDeal(r)
	if err == nil && c.taken != "" && !c.Mine {
		err = errCustomerTaken
	}
	return it, c, err
}

// customerDeal is the open CUSTOMER CENTER deal of the request, which the person may work.
func (m *Module) customerDeal(r *http.Request) (item, *customer, error) {
	ctx, p := r.Context(), personaFrom(r.Context())
	if err := mayWorkCustomers(p); err != nil {
		return nil, nil, err
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		return nil, nil, httpx.BadRequest("id must be a number")
	}
	if id < 0 {
		return m.socialCustomer(ctx, p, id)
	}
	it, ref, err := m.ownItem(ctx, 2, id)
	if err != nil {
		return nil, nil, err
	}
	if ref.CategoryID != ccPipeline || !CanEdit(p, ref) {
		return nil, nil, httpx.ErrNotFound
	}
	if !formStageOpen(m.portalNow(ctx, false).Portal, ref.StageID) {
		return nil, nil, errCustomerDone
	}
	sources, err := ccSources.Get(ctx, m.d.DB)
	if err != nil {
		return nil, nil, err
	}
	c := customerOf(it, sources)
	known, err := m.intakes(ctx, []int64{id})
	if err != nil {
		return nil, nil, err
	}
	if k, ok := known[id]; ok {
		c.merge(k, actualFrom(ctx).AccountID)
		if c.hidden {
			return nil, nil, errCustomerDone
		}
	}
	return it, c, nil
}

// saveIntake writes what changed about a person, starting over when they come back after an earlier visit ended.
func saveIntake(ctx context.Context, tx pgx.Tx, c *customer) error {
	_, err := tx.Exec(ctx, `insert into app.customer_intakes (deal_id, side, channel, name, waiting_since) values ($1, $2, $3, $4, $5)
		on conflict (deal_id) do update set
		  taken_by = case when app.customer_intakes.closed_at is null then app.customer_intakes.taken_by end,
		  taken_at = case when app.customer_intakes.closed_at is null then app.customer_intakes.taken_at end,
		  waiting_since = case when app.customer_intakes.closed_at is null then app.customer_intakes.waiting_since else excluded.waiting_since end,
		  outcome = '', closed_at = null, closed_by = null`,
		c.ID, c.side, c.Kind, cut(c.Name, 200), c.Since)
	return err
}

func (c *customer) target() string {
	if c.Social != nil {
		return fmt.Sprintf("social:%d", c.Social.ID)
	}
	return fmt.Sprintf("crm:2:%d", c.ID)
}

func (m *Module) customerTx(ctx context.Context, c *customer, action string, data map[string]any, change func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := saveIntake(ctx, tx, c); err != nil {
			return err
		}
		if err := change(tx); err != nil {
			return err
		}
		return audit.Log(ctx, tx, actualFrom(ctx).AccountID, "customer."+action, c.target(), data)
	})
}

// POST …/take {force}: force takes over from a colleague who has them.
func (m *Module) takeCustomer(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Force bool `json:"force"`
	}
	if err := decodeLoose(r, &in); err != nil {
		return err
	}
	_, c, err := m.customerDeal(r)
	if err != nil {
		return err
	}
	me := actualFrom(r.Context()).AccountID
	err = m.customerTx(r.Context(), c, "take", map[string]any{"from": c.TakenBy}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `update app.customer_intakes set taken_by = $2, taken_at = case when taken_by = $2 then taken_at else now() end
			where deal_id = $1 and (taken_by is null or taken_by = $2 or $3)`, c.ID, me, in.Force)
		if err == nil && tag.RowsAffected() == 0 {
			return errCustomerTaken
		}
		return err
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// POST …/release: back to the list for a colleague.
func (m *Module) releaseCustomer(w http.ResponseWriter, r *http.Request) error {
	_, c, err := m.myCustomer(r)
	if err != nil {
		return err
	}
	if err := m.customerTx(r.Context(), c, "release", nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `update app.customer_intakes set taken_by = null, taken_at = null where deal_id = $1`, c.ID)
		return err
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// POST …/side {side}: this one belongs to the other list; nobody has them there yet.
func (m *Module) moveCustomerSide(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Side string `json:"side"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if ccTeams[in.Side] == nil {
		return httpx.BadRequest("side must be mn or kr")
	}
	_, c, err := m.myCustomer(r)
	if err != nil {
		return err
	}
	if err := m.customerTx(r.Context(), c, "side", map[string]any{"from": c.side, "to": in.Side}, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `update app.customer_intakes set side = $2, taken_by = null, taken_at = null, service = '' where deal_id = $1`, c.ID, in.Side)
		return err
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

func (a *customerAnswers) check(side string) error {
	a.ByWhen, a.Note = strings.TrimSpace(a.ByWhen), strings.TrimSpace(a.Note)
	switch {
	case a.Service != "" && ccServices[side][a.Service] == "":
		return httpx.BadRequest("unknown service")
	case a.Goal != "" && ccGoals[a.Goal] == "":
		return httpx.BadRequest("unknown goal")
	case utf8.RuneCountInString(a.ByWhen) > 100 || utf8.RuneCountInString(a.Note) > 2000:
		return httpx.NewError(http.StatusBadRequest, "too_long", "Тэмдэглэл хэт урт байна.")
	}
	return nil
}

// words is what the consultant reads on the deal they get.
func (a customerAnswers) words(side, by string) string {
	var out []string
	add := func(label, v string) {
		if v != "" {
			out = append(out, label+": "+v)
		}
	}
	add("Үйлчилгээ", ccServices[side][a.Service])
	add("Зорилго", ccGoals[a.Goal])
	add("Хэзээ", a.ByWhen)
	add("Тэмдэглэл", a.Note)
	if len(out) == 0 {
		return ""
	}
	return "Анхны холбоо (" + by + "): " + strings.Join(out, "; ")
}

const setAnswers = `update app.customer_intakes set service = $2, goal = $3, by_when = $4, note = $5 where deal_id = $1`

// PUT …/answers
func (m *Module) saveCustomerAnswers(w http.ResponseWriter, r *http.Request) error {
	var in customerAnswers
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	_, c, err := m.myCustomer(r)
	if err != nil {
		return err
	}
	if err := in.check(c.side); err != nil {
		return err
	}
	if err := m.customerTx(r.Context(), c, "answers", nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), setAnswers, c.ID, in.Service, in.Goal, in.ByWhen, in.Note)
		return err
	}); err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

type customerEnd struct {
	customerAnswers
	Outcome      string `json:"outcome"` // consult | question
	Team         string `json:"team"`
	ConsultantID int64  `json:"consultantId"`
	Reason       string `json:"reason"`
}

// check answers the reason's row for a question.
func (m *Module) checkEnd(ctx context.Context, side string, in *customerEnd) (ccReason, error) {
	if err := in.check(side); err != nil {
		return ccReason{}, err
	}
	switch in.Outcome {
	case "consult":
		teams, err := m.customerTeams(ctx, side)
		if err != nil {
			return ccReason{}, err
		}
		i := slices.IndexFunc(teams, func(t customerTeam) bool { return t.Team == in.Team })
		if i < 0 {
			return ccReason{}, httpx.NewError(http.StatusBadRequest, "bad_team", "Аль баг руу явуулахыг сонгоно уу.")
		}
		if !slices.ContainsFunc(teams[i].Consultants, func(x newStudentPerson) bool { return x.ID == in.ConsultantID }) {
			return ccReason{}, errNewStudentOwner
		}
		in.Reason = ""
		return ccReason{}, nil
	case "question":
		reasons, err := ccReasons.Get(ctx, m.d.DB)
		if err != nil {
			return ccReason{}, err
		}
		i := slices.IndexFunc(reasons, func(x ccReason) bool { return x.Label == in.Reason })
		if i < 0 {
			return ccReason{}, httpx.NewError(http.StatusBadRequest, "bad_reason", "Шалтгаанаа сонгоно уу.")
		}
		in.Team, in.ConsultantID = "", 0
		return reasons[i], nil
	}
	return ccReason{}, httpx.BadRequest("outcome must be consult or question")
}

// POST …/finish
func (m *Module) finishCustomer(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		customerEnd
		customerPerson // a page's chat: Bitrix24 knows who the others are
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	in, ctx := body.customerEnd, r.Context()
	it, c, err := m.myCustomer(r)
	if err != nil {
		return err
	}
	reason, err := m.checkEnd(ctx, c.side, &in)
	if err != nil {
		return err
	}
	if c.Social != nil {
		return m.finishSocial(w, r, c, in, body.customerPerson)
	}
	portal := m.portalNow(ctx, false).Portal
	fields := map[string]any{}
	words := in.words(c.side, actualFrom(ctx).Name)
	if in.Reason != "" {
		words = strings.TrimSpace(words + "\nДууссан шалтгаан: " + in.Reason)
	}
	if words != "" {
		fields["COMMENTS"] = strings.TrimSpace(str(it["comments"]) + "\n" + words)
	}
	stage := ccInformed
	if reason.Lost {
		stage = ccFailed
	}
	made := int64(0)
	if in.Outcome == "consult" {
		if portal.Fields["2"][fInquiry] != nil {
			fields[fInquiry] = ccInquiry[in.Team]
		}
		if to := ccTransfer[in.Team]; to != "" {
			// The team pipeline's robot copies the deal as it is now, so the consultant and the answers go with the move.
			stage, fields["ASSIGNED_BY_ID"] = to, in.ConsultantID
		} else if made, err = m.trainingFromCustomer(ctx, it, in, words); err != nil {
			return err
		}
	}
	res, err := m.writeRecord(ctx, portal, 2, c.ID, fields, stage, writeOpts{fromStage: c.StageID, saveFirst: true})
	if err != nil {
		return err
	}
	if err := m.customerTx(ctx, c, "finish", map[string]any{"outcome": in.Outcome, "team": in.Team, "consultant": in.ConsultantID, "reason": in.Reason},
		func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, setAnswers, c.ID, in.Service, in.Goal, in.ByWhen, in.Note); err != nil {
				return err
			}
			me := actualFrom(ctx).AccountID
			_, err := tx.Exec(ctx, `update app.customer_intakes set outcome = $2, team = $3, consultant_id = $4, reason = $5, result_deal_id = $6,
				taken_by = coalesce(taken_by, $7), taken_at = coalesce(taken_at, now()), closed_by = $7, closed_at = now() where deal_id = $1`,
				c.ID, in.Outcome, in.Team, nullable(in.ConsultantID), in.Reason, nullable(made), me)
			return err
		}); err != nil {
		return err
	}
	m.Bump(2)
	return httpx.OK(w, map[string]any{"ok": true, "via": res.Via, "matches": []studentMatch{}})
}

// trainingFromCustomer makes the Сургалт deal: Bitrix24 has no stage that hands a customer to that team. A second try
// after a failure finds the first one's deal.
func (m *Module) trainingFromCustomer(ctx context.Context, it item, in customerEnd, words string) (int64, error) {
	const category = 3
	contact := num(it["contactId"])
	if contact == 0 {
		return 0, httpx.NewError(http.StatusConflict, "no_contact", "Энэ хэлцэлд харилцагч алга. «Шинэ дуудлага» товчоор утас, нэрийг нь бүртгэнэ үү.")
	}
	if m.copy == nil || !m.copy.Holds(ctx, 2) {
		return 0, errNewStudentCopy
	}
	open, err := m.formOpenDeal(ctx, m.portalNow(ctx, false).Portal, contact, category)
	if err != nil {
		return 0, err
	}
	if open != nil {
		return num(open["id"]), nil // already theirs: the customer centre's deal is closed all the same
	}
	who := Unsent{Via: "webhook", Action: "student.create", AccountID: actualFrom(ctx).AccountID, ContactID: contact}
	title := str(it["title"])
	who.Log = LogData{Title: title, Via: who.Via}
	fields := map[string]any{"title": title, "categoryId": category, "stageId": firstStage(category), "contactId": contact,
		"assignedById": in.ConsultantID, "sourceId": it["sourceId"], "sourceDescription": "Eduline dashboard", "comments": words}
	return m.copy.Create(ctx, 2, fields, map[string]any{"categoryId": category, "contactId": contact, "title": title}, who,
		func(tx pgx.Tx, id int64) error { return m.logTx(ctx, tx, who.Action, 2, id, who.Log) })
}

/* ───────────── a caller or a walk-in, by hand ───────────── */

// POST /admin/v1/crm/customers: registered once the talk is over, so nothing is left half done. A consultation makes the
// student in the team's pipeline (as "New student" does, with the same check for people we already have); a question is
// only kept here.
func (m *Module) registerCustomer(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		customerEnd
		Side         string `json:"side"`
		Channel      string `json:"channel"` // call | walk_in
		FirstName    string `json:"firstName"`
		LastName     string `json:"lastName"`
		PhoneCountry string `json:"phoneCountry"`
		Phone        string `json:"phone"`
		ContactID    int64  `json:"contactId"`
		Separate     bool   `json:"separate"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	ctx := r.Context()
	if err := mayWorkCustomers(personaFrom(ctx)); err != nil {
		return err
	}
	if ccTeams[in.Side] == nil || (in.Channel != "call" && in.Channel != "walk_in") {
		return httpx.BadRequest("side must be mn or kr, channel call or walk_in")
	}
	if _, err := m.checkEnd(ctx, in.Side, &in.customerEnd); err != nil {
		return err
	}
	phone, msg := normalizePhone(in.PhoneCountry, in.Phone)
	if msg != "" {
		return httpx.NewError(http.StatusBadRequest, "bad_phone", msg)
	}
	name := strings.TrimSpace(cleanName(in.LastName) + " " + cleanName(in.FirstName))
	if utf8.RuneCountInString(name) > 2*newStudentName {
		return errNewStudentName
	}
	made := int64(0)
	if in.Outcome == "consult" {
		teams, err := m.customerTeams(ctx, in.Side)
		if err != nil {
			return err
		}
		programmes := []newStudentProgramme{}
		category := 0
		for _, t := range teams {
			programmes = append(programmes, newStudentProgramme{t.CategoryID, t.Consultants})
			if t.Team == in.Team {
				category = t.CategoryID
			}
		}
		var matches []studentMatch
		made, matches, err = m.addPerson(ctx, newStudentIn{CategoryID: category, FirstName: in.FirstName, LastName: in.LastName,
			PhoneCountry: in.PhoneCountry, Phone: in.Phone, AssignedByID: in.ConsultantID, ContactID: in.ContactID, Separate: in.Separate,
			deal: map[string]any{"comments": in.words(in.Side, actualFrom(ctx).Name)}}, programmes)
		if err != nil || made == 0 {
			return newStudentAnswer(w, 0, matches, err)
		}
	}
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		me := actualFrom(ctx).AccountID
		var id string
		if err := tx.QueryRow(ctx, `insert into app.customer_intakes (side, channel, name, phone, taken_by, taken_at, service, goal, by_when, note,
				outcome, reason, team, consultant_id, result_deal_id, closed_by, closed_at)
			values ($1, $2, $3, $4, $5, now(), $6, $7, $8, $9, $10, $11, $12, $13, $14, $5, now()) returning id::text`,
			in.Side, in.Channel, name, phone.E164, me, in.Service, in.Goal, in.ByWhen, in.Note, in.Outcome, in.Reason, in.Team,
			nullable(in.ConsultantID), nullable(made)).Scan(&id); err != nil {
			return err
		}
		return audit.Log(ctx, tx, me, "customer.register", "customer:"+id, map[string]any{"side": in.Side, "channel": in.Channel, "outcome": in.Outcome, "team": in.Team})
	})
	if err != nil {
		if made == 0 {
			return err
		}
		logWarn(ctx, "crm: customer centre: a visit not kept", err) // the student is made: don't have them made twice
	}
	return httpx.JSON(w, http.StatusCreated, map[string]any{"created": true, "matches": []studentMatch{}})
}

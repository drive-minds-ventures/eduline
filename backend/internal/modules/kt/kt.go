// Package kt is the KT section: KT (the phone partner) numbers for students, KT's monthly bill sheets, each
// student's bill with "I paid", the reminders, and the account students pay KT into. Design: the "Eduline KT
// section: design" doc.
//
// Bitrix24 keeps the KT items (D4 pipeline 47, D2 Mongolia pipeline 37) as the record of what was sold; this
// module keeps a copy (app.kt_deals, linked by item id) and what Bitrix24 has no place for. Every staff change is
// written to app.audit_log ("kt.*").
//
// Who may do what (access below), from the person's dashboard teams and role (app.staff_members):
//   - admins: everything; only an admin can ask to change the pay-to account
//   - the KT agent (team kt, dashboard role staff or manager): numbers, sheets, bills, receipts, settings
//   - accounting (dashboard role accountant, or team acc_mn / acc_kr): reads bills
//   - viewers (app role) only read, as everywhere
//
// Students see their own number and bills. Push messages never carry an amount or an account number: the app
// shows those once it is open and signed in.
package kt

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Seoul time, even on an image without zoneinfo

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Notifier sends an inbox message and a push (implemented by the notifications module).
type Notifier interface {
	Notify(ctx context.Context, accountID, source, title, body string, data map[string]any) error
	NotifyTx(ctx context.Context, tx pgx.Tx, accountID, source, title, body string, data map[string]any) error
}

// Feed is the KT module's way into Bitrix24 (implemented by the crm module). The reads are always on; the two
// writes run only when an admin turns Bitrix24 writing on in the KT settings.
type Feed interface {
	// KTItems: every item in the two "Korean number" pipelines (the one-off copy of existing numbers).
	KTItems(ctx context.Context) ([]Item, error)
	// KTItemsOf: one contact's items in those pipelines.
	KTItemsOf(ctx context.Context, contactID int64) ([]Item, error)
	// KTAsked: has the student asked for a KT number, or agreed to one (crm.KTStudents)?
	KTAsked(ctx context.Context, studentID string) (bool, error)
	// KTFlight: the flight date on the student's D4 travel item, nil when there is none.
	KTFlight(ctx context.Context, contactID int64) (*time.Time, error)
	// KTRequest sets "wants a Korean number" on the student's item, which starts the KT item through
	// Bitrix24's own robots. It says which pipeline it wrote to (d4 or d2mn), or ErrNotInBitrix.
	KTRequest(ctx context.Context, contactID int64) (string, error)
	// KTRecord writes the number, connection fee, date and carrier "KT" to a KT item.
	KTRecord(ctx context.Context, entityType int, itemID int64, r Record) error
}

// Record is what KTRecord writes to a KT item.
type Record struct {
	Number      string // +8210…
	Fee         *float64
	FeeCurrency string // KRW or MNT
	On          time.Time
}

// ErrNotInBitrix: the student has no Bitrix24 item that a KT request can be written to (not linked, or not at
// a stage that has one yet).
var ErrNotInBitrix = errors.New("no Bitrix24 item to write the KT request to")

// Item is one Bitrix24 KT item: D4 (entity 1042, pipeline 47) or D2 Mongolia (entity 1046, pipeline 37).
type Item struct {
	EntityType int
	ID         int64
	ContactID  int64
	Title      string
	Stage      string // new | paid | not_paid (the pipeline's process, success and failure stages)
	Number     string // the Korean number field, as typed
	Carrier    string // "Оператор", as typed; empty on most items
	Connected  string // "Холбосон огноо" (YYYY-MM-DD…), empty when not filled
	Created    time.Time
}

type Module struct {
	d     *deps.Deps
	notif Notifier
	feed  Feed
	chat  Chat
	now   func() time.Time
}

func New(d *deps.Deps, notif Notifier, feed Feed, chat Chat) *Module {
	return &Module{d: d, notif: notif, feed: feed, chat: chat, now: time.Now}
}

// SetFeed swaps the Bitrix24 reader. Only tests use it, to feed made-up KT items.
func (m *Module) SetFeed(f Feed) { m.feed = f }

// SetClock swaps the clock. Only tests use it (reminders depend on the day).
func (m *Module) SetClock(now func() time.Time) { m.now = now }

// seoul: KT's bills, due dates and reminders are Korean days.
var seoul = func() *time.Location {
	if z, err := time.LoadLocation("Asia/Seoul"); err == nil {
		return z
	}
	return time.FixedZone("KST", 9*3600)
}()

// today is the current day in Seoul, as a UTC midnight (how dates come back from Postgres).
func (m *Module) today() time.Time {
	t := m.now().In(seoul)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (m *Module) Routes(r chi.Router) {
	r.Route("/kt", func(r chi.Router) {
		r.Use(auth.RequireKind(auth.KindStudent))
		r.Get("/", httpx.H(m.studentHome))
		r.Post("/bills/{id}/paid", httpx.H(m.markPaid))
		r.Delete("/bills/{id}/paid", httpx.H(m.undoPaid))
		r.Post("/bills/{id}/receipt", httpx.H(m.uploadReceipt))
		r.Get("/plans/{id}", httpx.H(m.studentPlan))
		r.Post("/requests", httpx.H(m.createRequest))
		r.Delete("/requests/current", httpx.H(m.cancelRequest))
		r.Put("/preferences", httpx.H(m.putPreferences))
	})
}

func (m *Module) AdminRoutes(r chi.Router) {
	write := auth.RequireStaff(auth.RoleConsultant, auth.RoleEditor) // viewers only read, as everywhere
	r.Route("/kt", func(r chi.Router) {
		r.Use(m.withAccess)
		r.Get("/me", httpx.H(m.staffMe))
		r.Get("/settings", httpx.H(m.getSettings))
		r.With(write).Put("/settings", httpx.H(m.putSettings))

		r.Get("/pay-to", httpx.H(m.getPayTo))
		r.With(write).Post("/pay-to/changes", httpx.H(m.requestPayTo))
		r.With(write).Post("/pay-to/changes/{id}/approve", httpx.H(m.approvePayTo))
		r.With(write).Post("/pay-to/changes/{id}/cancel", httpx.H(m.cancelPayTo))

		r.Get("/plans", httpx.H(m.listPlans))
		r.With(write).Post("/plans", httpx.H(m.createPlan))
		r.With(write).Patch("/plans/{id}", httpx.H(m.patchPlan))

		r.Get("/offers", httpx.H(m.listOffers))
		r.With(write).Post("/offers/preview", httpx.H(m.previewOffer))
		r.With(write).Post("/offers", httpx.H(m.sendOffer))
		r.Get("/commission", httpx.H(m.commissionReport))

		r.Get("/queue", httpx.H(m.queue))
		r.With(write).Post("/deals/{id}/visit", httpx.H(m.bookVisit))
		r.With(write).Post("/deals/{id}/sign", httpx.H(m.recordSigning))
		r.With(write).Post("/deals/{id}/handover", httpx.H(m.recordHandover))
		r.With(write).Post("/deals/{id}/cancel", httpx.H(m.cancelDeal))
		r.With(write).Post("/deals/{id}/bitrix", httpx.H(m.retryBitrix))
		r.With(write).Post("/deals/{id}/bitrix-item", httpx.H(m.linkBitrixItem))

		r.Get("/deals", httpx.H(m.listDeals))
		r.With(write).Post("/deals", httpx.H(m.createDeal))
		r.With(write).Post("/deals/backfill", httpx.H(m.backfill))
		r.Get("/deals/{id}", httpx.H(m.getDeal))
		r.With(write).Patch("/deals/{id}", httpx.H(m.patchDeal))

		r.Get("/imports", httpx.H(m.listImports))
		r.With(write).Post("/imports", httpx.H(m.uploadImport))
		r.Get("/imports/{id}", httpx.H(m.getImport))
		r.Get("/imports/{id}/file", httpx.H(m.importFile))
		r.With(write).Put("/imports/{id}/columns", httpx.H(m.putColumns))
		r.With(write).Post("/imports/{id}/rows/{row}/decision", httpx.H(m.decideRow))
		r.With(write).Post("/imports/{id}/publish", httpx.H(m.publishImport))
		r.With(write).Post("/imports/{id}/withdraw", httpx.H(m.withdrawImport))

		r.Get("/chats", httpx.H(m.listChats))
		r.With(write).Post("/chats", httpx.H(m.openChat))
		r.Get("/chats/{id}/messages", httpx.H(m.chatMessages))
		r.With(write).Post("/chats/{id}/messages", httpx.H(m.chatSend))
		r.With(write).Post("/chats/{id}/attachments", httpx.H(m.chatUpload))
		r.Get("/chats/{id}/attachments/{attachmentID}", httpx.H(m.chatDownload))
		r.Get("/chats/{id}/ws", m.chatWS)

		r.Get("/bills", httpx.H(m.listBills))
		r.With(write).Post("/bills/remind", httpx.H(m.remindBills))
		r.With(write).Post("/bills", httpx.H(m.addBill))
		r.With(write).Patch("/bills/{id}", httpx.H(m.patchBill))
		r.Get("/bills/{id}/receipt", httpx.H(m.billReceipt))
	})
}

/* ───────────── Who the caller is ───────────── */

type access struct {
	AccountID  string `json:"accountId"`
	Name       string `json:"name"`
	Admin      bool   `json:"admin"`
	Agent      bool   `json:"agent"`      // the KT agent: team kt, dashboard role staff or manager
	Accounting bool   `json:"accounting"` // reads bills
	ReadOnly   bool   `json:"readOnly"`   // app role viewer
	// Outsider: KT's own person, on no other team and no admin. They reach only students who asked for KT (mayReach).
	Outsider bool `json:"-"`
}

// canSee: the KT workspace at all.
func (a access) canSee() bool { return a.Admin || a.Agent || a.Accounting }

// canWork: numbers, sheets, bills, settings.
func (a access) canWork() bool { return !a.ReadOnly && (a.Admin || a.Agent) }

// canSeeDeals: who sees the number list (accounting reads bills only).
func (a access) canSeeDeals() bool { return a.Admin || a.Agent }

// canReadCommission: commission across deals is for admins and accounting; the KT agent enters it on a deal but
// doesn't read it back.
func (a access) canReadCommission() bool { return a.Admin || a.Accounting }

// Rules is what the dashboard may show and do in the KT section. It mirrors ktAccess in apps/admin/shared/perms.ts
// (same names); `npm run export-rules` writes the TypeScript's answers into crm/testdata/rule-cases.json and
// rules_test.go checks Go gives the same. The dashboard reads these from /kt/me; the routes check them again.
type Rules struct {
	Workspace       bool `json:"workspace"`       // the KT workspace at all
	Deals           bool `json:"deals"`           // the queue, deal drawer, numbers, plans and offers sent
	Work            bool `json:"work"`            // move deals, edit plans, upload and publish sheets, edit bills, send offers
	Bills           bool `json:"bills"`           // every student's bills and paid marks
	CommissionRead  bool `json:"commissionRead"`  // commission across deals
	CommissionEnter bool `json:"commissionEnter"` // enter commission on a deal
	Settings        bool `json:"settings"`        // change the KT settings
	PayToChange     bool `json:"payToChange"`     // ask for (and approve) a change of the pay-to account
}

// mayReach: may this person start something with the student (a chat, a number added by hand)? KT's own people may only
// with those who asked for KT or agreed to it: a consultant records an agreement by phone with "wants a Korean number"
// on the student's record.
func (m *Module) mayReach(ctx context.Context, a access, studentID string) error {
	if !a.Outsider {
		return nil
	}
	ok := false
	if m.feed != nil {
		var err error
		if ok, err = m.feed.KTAsked(ctx, studentID); err != nil {
			return err
		}
	}
	if !ok {
		return httpx.NewError(http.StatusForbidden, "not_kt_student", "this student hasn't asked for a KT number")
	}
	return nil
}

func (a access) rules() Rules {
	admin := a.Admin && !a.ReadOnly
	return Rules{Workspace: a.canSee(), Deals: a.canSeeDeals(), Work: a.canWork(), Bills: a.canSee(),
		CommissionRead: a.canReadCommission(), CommissionEnter: a.canWork(), Settings: admin, PayToChange: admin}
}

type ctxKey struct{}

func accessFrom(ctx context.Context) access { a, _ := ctx.Value(ctxKey{}).(access); return a }

func (m *Module) withAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, err := m.loadAccess(r.Context(), auth.MustFrom(r.Context()))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !a.canSee() {
			httpx.WriteError(w, r, httpx.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	})
}

func (m *Module) loadAccess(ctx context.Context, p auth.Principal) (access, error) {
	a := access{AccountID: p.AccountID, Admin: p.StaffRole == auth.RoleAdmin, ReadOnly: p.StaffRole == auth.RoleViewer}
	var role string
	var teams []string
	err := m.d.DB.QueryRow(ctx, `
		select coalesce(nullif(s.display_name, ''), split_part(coalesce(a.email, ''), '@', 1)), s.dashboard_role, s.teams
		from app.staff_members s join app.accounts a on a.id = s.account_id
		where s.account_id = $1 and s.active`, p.AccountID).Scan(&a.Name, &role, &teams)
	if db.IsNoRows(err) {
		return a, httpx.ErrForbidden
	}
	if err != nil {
		return a, err
	}
	a = accessOf(a, role, teams)
	return a, nil
}

// accessOf applies the dashboard role and teams (kept apart so the rule is easy to read and test).
func accessOf(a access, dashboardRole string, teams []string) access {
	if dashboardRole == "admin" {
		a.Admin = true
	}
	a.Agent = slices.Contains(teams, "kt") && (dashboardRole == "staff" || dashboardRole == "manager")
	a.Outsider = !a.Admin && len(teams) > 0 && !slices.ContainsFunc(teams, func(t string) bool { return t != "kt" })
	a.Accounting = dashboardRole == "accountant" || slices.Contains(teams, "acc_mn") || slices.Contains(teams, "acc_kr")
	return a
}

func (m *Module) staffMe(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	out := map[string]any{"access": a, "can": a.rules(), "canWork": a.canWork(), "canSeeDeals": a.canSeeDeals(), "canEditSettings": a.Admin && !a.ReadOnly}
	if a.canSeeDeals() {
		var pending *string
		if err := m.d.DB.QueryRow(r.Context(), `select id::text from app.kt_pay_to_changes where status = 'pending'`).Scan(&pending); err != nil && !db.IsNoRows(err) {
			return err
		}
		out["pendingPayToChange"] = pending
		var newRequests int
		if err := m.d.DB.QueryRow(r.Context(), `select count(*) from app.kt_deals where status = 'requested'`).Scan(&newRequests); err != nil {
			return err
		}
		out["newRequests"] = newRequests
		unread, err := m.unreadChats(r.Context(), a.AccountID)
		if err != nil {
			return err
		}
		out["unreadChats"] = unread
	}
	return httpx.OK(w, out)
}

/* ───────────── Settings ───────────── */

// PayTo is the account students pay KT into. One account for every student (the design's default).
type PayTo struct {
	Bank          string `json:"bank"`
	AccountName   string `json:"accountName"`
	AccountNumber string `json:"accountNumber"`
	Note          string `json:"note"` // e.g. "write your phone number as the payment note"
}

func (p PayTo) empty() bool { return p.Bank == "" && p.AccountName == "" && p.AccountNumber == "" }

// Help is who students ask about KT.
type Help struct {
	AgentName string `json:"agentName"`
	Phone     string `json:"phone"`
	Facebook  string `json:"facebook"`
	Kakao     string `json:"kakao"`
	Note      string `json:"note"`
}

// Reminders: when bill reminders go out (Seoul time).
type Reminders struct {
	DaysBefore int  `json:"daysBefore"` // 0 = none before the due day
	OnDueDay   bool `json:"onDueDay"`
	Hour       int  `json:"hour"` // 0–21, Seoul time
	// OverdueDays: one more reminder this many days after the due day (0 = none).
	OverdueDays int `json:"overdueDays"`
	// RenewalDays: this many days before a contract ends, the student is told to talk to the agent about renewing,
	// and the deal shows in the queue's "Ending soon" (0 = no message; the list then uses 30).
	RenewalDays int `json:"renewalDays"`
}

// BillRules are the answers the design left open, kept as settings so they can change without a release.
type BillRules struct {
	// EarlierUnpaid: KT's sheet shows only what is due now, and whether that includes last month's unpaid
	// amount isn't known. "show" (the default) keeps every unpaid month payable; "hide" is for a sheet that already
	// carries it: only the newest month's bill can be paid and reminded.
	EarlierUnpaid string `json:"earlierUnpaid"`
	// MarkPaidUndoHours: how long a student can take back "I paid" (the design says the same day; 0 = the same
	// Seoul day).
	MarkPaidUndoHours int `json:"markPaidUndoHours"`
}

// Requests: who can ask for a KT number in the app. The design left these open (when requests open, whether
// students applying from Korea use it), so they are settings.
type Requests struct {
	Open bool `json:"open"` // false: students read plans but can't ask
	// RequireContract: only students whose Eduline contract is signed (contractSigned in requests.go).
	RequireContract bool `json:"requireContract"`
	// StageIDs: when not empty, only students whose Bitrix24 deal is at one of these stages (e.g. the visa
	// stages); empty = the contract is enough.
	StageIDs []string `json:"stageIds"`
	// FromKorea: students applying from Korea (D2 Seoul) can ask too. Their requests go the other way (processResident).
	FromKorea bool `json:"fromKorea"`
	// ConsentText: what the student agrees to before their details go to KT. Saved with each request.
	ConsentText string `json:"consentText"`
	// CancelReasons: the list the agent picks from when cancelling.
	CancelReasons []string `json:"cancelReasons"`
	// FlightWarnDays: a request with no visit booked this close to the flight is marked in the queue.
	FlightWarnDays int `json:"flightWarnDays"`
}

// BitrixSync: whether the app writes requests and numbers to Bitrix24. Off until the Bitrix24 changes on
// Eduline's side are made (the design's release 2 prerequisites); reading Bitrix24 is always on.
type BitrixSync struct {
	Write bool `json:"write"`
}

// Settings is everything in app.kt_settings except the pay-to account, which changes only through a pay-to
// change (payto.go).
type Settings struct {
	Help      Help       `json:"help"`
	Reminders Reminders  `json:"reminders"`
	Bills     BillRules  `json:"bills"`
	Requests  Requests   `json:"requests"`
	Bitrix    BitrixSync `json:"bitrix"`
	Sheet     ColumnMap  `json:"sheet"` // the column map last used, offered for the next upload
}

const defaultConsent = "KT-ийн дугаар авахын тулд Eduline миний нэр, паспортын мэдээлэл, утасны дугаар болон " +
	"гэрээний мэдээллийг KT-д дамжуулахыг зөвшөөрч байна."

var defaultCancelReasons = []string{
	"Оюутан өөрөө цуцалсан",       // the student changed their mind
	"Өөр операторын дугаар авсан", // got a number from another carrier
	"Солонгос явахаа больсон",     // not going to Korea
	"Холбогдох боломжгүй",         // couldn't reach the student
	"KT татгалзсан",               // KT refused
	"Бусад",                       // other (with a note)
}

func defaultSettings() Settings {
	return Settings{
		Reminders: Reminders{DaysBefore: 3, OnDueDay: true, Hour: 9, OverdueDays: 3, RenewalDays: 30},
		Bills:     BillRules{EarlierUnpaid: "show"},
		Requests: Requests{Open: true, RequireContract: true, StageIDs: []string{}, FromKorea: true, ConsentText: defaultConsent,
			CancelReasons: defaultCancelReasons, FlightWarnDays: 7},
		Sheet: ColumnMap{HeaderRow: 1, Phone: -1, Amount: -1, DueDate: -1, Name: -1},
	}
}

var settingKeys = []string{"help_contacts", "reminders", "bills", "requests", "bitrix", "sheet"}

func (m *Module) settings(ctx context.Context, q querier) (Settings, error) {
	s := defaultSettings()
	rows, err := q.Query(ctx, `select key, value from app.kt_settings where key = any($1)`, settingKeys)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v json.RawMessage
		if err := rows.Scan(&k, &v); err != nil {
			return s, err
		}
		var dst any
		switch k {
		case "help_contacts":
			dst = &s.Help
		case "reminders":
			dst = &s.Reminders
		case "bills":
			dst = &s.Bills
		case "requests":
			dst = &s.Requests
		case "bitrix":
			dst = &s.Bitrix
		case "sheet":
			dst = &s.Sheet
		}
		if err := json.Unmarshal(v, dst); err != nil {
			return s, err
		}
	}
	return s, rows.Err()
}

func (m *Module) payTo(ctx context.Context, q querier) (PayTo, *time.Time, error) {
	var p PayTo
	var raw json.RawMessage
	var at time.Time
	err := q.QueryRow(ctx, `select value, updated_at from app.kt_settings where key = 'pay_to'`).Scan(&raw, &at)
	if db.IsNoRows(err) {
		return p, nil, nil
	}
	if err != nil {
		return p, nil, err
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, nil, err
	}
	return p, &at, nil
}

func (m *Module) getSettings(w http.ResponseWriter, r *http.Request) error {
	s, err := m.settings(r.Context(), m.d.DB)
	if err != nil {
		return err
	}
	return httpx.OK(w, s)
}

// querier is a pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// PUT /admin/v1/kt/settings — admins only (the design: "Settings, admin only to change"). The pay-to account
// is not here: it changes through /pay-to/changes.
func (m *Module) putSettings(w http.ResponseWriter, r *http.Request) error {
	a := accessFrom(r.Context())
	if !a.Admin || a.ReadOnly {
		return httpx.ErrForbidden
	}
	var in struct {
		Help      *Help       `json:"help"`
		Reminders *Reminders  `json:"reminders"`
		Bills     *BillRules  `json:"bills"`
		Requests  *Requests   `json:"requests"`
		Bitrix    *BitrixSync `json:"bitrix"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Reminders != nil {
		if in.Reminders.DaysBefore < 0 || in.Reminders.DaysBefore > 14 {
			return httpx.BadRequest("reminders.daysBefore must be 0 to 14")
		}
		if in.Reminders.OverdueDays < 0 || in.Reminders.OverdueDays > 30 {
			return httpx.BadRequest("reminders.overdueDays must be 0 to 30")
		}
		if in.Reminders.Hour < 0 || in.Reminders.Hour > lastReminderHour {
			return httpx.BadRequest("reminders.hour must be 0 to 21 (Seoul time; no reminders at night)")
		}
		if in.Reminders.RenewalDays < 0 || in.Reminders.RenewalDays > 120 {
			return httpx.BadRequest("reminders.renewalDays must be 0 to 120")
		}
	}
	if in.Bills != nil {
		if in.Bills.EarlierUnpaid != "hide" && in.Bills.EarlierUnpaid != "show" {
			return httpx.BadRequest("bills.earlierUnpaid must be hide or show")
		}
		if in.Bills.MarkPaidUndoHours < 0 || in.Bills.MarkPaidUndoHours > 72 {
			return httpx.BadRequest("bills.markPaidUndoHours must be 0 to 72")
		}
	}
	if in.Requests != nil {
		if err := in.Requests.check(); err != nil {
			return err
		}
	}
	if in.Help != nil {
		for _, v := range []string{in.Help.AgentName, in.Help.Phone, in.Help.Facebook, in.Help.Kakao} {
			if len([]rune(v)) > 200 {
				return httpx.BadRequest("each help contact must have at most 200 characters")
			}
		}
		if len([]rune(in.Help.Note)) > 1000 {
			return httpx.BadRequest("help.note must have at most 1000 characters")
		}
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		for key, v := range map[string]any{"help_contacts": in.Help, "reminders": in.Reminders, "bills": in.Bills,
			"requests": in.Requests, "bitrix": in.Bitrix} {
			if isNil(v) {
				continue
			}
			if err := putSetting(ctx, tx, key, v, a.AccountID); err != nil {
				return err
			}
			if err := audit.Log(ctx, tx, a.AccountID, "kt.settings", key, v); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return m.getSettings(w, r)
}

func isNil(v any) bool {
	switch t := v.(type) {
	case *Help:
		return t == nil
	case *Reminders:
		return t == nil
	case *BillRules:
		return t == nil
	case *Requests:
		return t == nil
	case *BitrixSync:
		return t == nil
	}
	return v == nil
}

func putSetting(ctx context.Context, q querier, key string, v any, by string) error {
	_, err := q.Exec(ctx, `
		insert into app.kt_settings (key, value, updated_by, updated_at) values ($1, $2, $3, now())
		on conflict (key) do update set value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`,
		key, v, by)
	return err
}

func (q *Requests) check() error {
	q.ConsentText = strings.TrimSpace(q.ConsentText)
	if q.ConsentText == "" {
		return httpx.BadRequest("requests.consentText is required: students agree to it before their details go to KT")
	}
	if len([]rune(q.ConsentText)) > 2000 {
		return httpx.BadRequest("requests.consentText must have at most 2000 characters")
	}
	if q.StageIDs == nil {
		q.StageIDs = []string{}
	}
	if len(q.StageIDs) > 50 {
		return httpx.BadRequest("requests.stageIds can have at most 50 stages")
	}
	for i, id := range q.StageIDs {
		q.StageIDs[i] = strings.TrimSpace(id)
		if q.StageIDs[i] == "" || len(q.StageIDs[i]) > 60 {
			return httpx.BadRequest("requests.stageIds must be Bitrix24 stage ids such as DT1042_21:SUCCESS")
		}
	}
	var reasons []string
	for _, r := range q.CancelReasons {
		if r = strings.TrimSpace(r); r != "" && !slices.Contains(reasons, r) {
			if len([]rune(r)) > 100 {
				return httpx.BadRequest("each cancel reason must have at most 100 characters")
			}
			reasons = append(reasons, r)
		}
	}
	if len(reasons) == 0 || len(reasons) > 20 {
		return httpx.BadRequest("requests.cancelReasons needs 1 to 20 reasons")
	}
	q.CancelReasons = reasons
	if q.FlightWarnDays < 0 || q.FlightWarnDays > 30 {
		return httpx.BadRequest("requests.flightWarnDays must be 0 to 30")
	}
	return nil
}

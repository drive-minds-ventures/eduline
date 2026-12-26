package crm

// The student app, seen from the dashboard. These replace the Worker's /api/app/* routes that needed
// a Bitrix24 record first (the student card's "App" tab and its documents). Everything else the app admin
// shows (posts, groups, schools, training) the web app reads from the real /admin/v1 routes directly.

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/forms"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// AppAccess: which app-admin areas a persona may use (shared/perms.ts appAccess). The screens only hide
// what is off; the /admin/v1 routes behind them check the person's app role.
type AppAccess struct {
	Menu      bool `json:"menu"`
	Users     bool `json:"users"`
	Posts     bool `json:"posts"`
	Announce  bool `json:"announce"`
	ChatInbox bool `json:"chatInbox"`
	Schools   bool `json:"schools"`
	Groups    bool `json:"groups"`
	Training  bool `json:"training"`
}

func appAccessFor(p Persona) AppAccess {
	mgr, adm := IsManager(p) && !KTOutsider(p), IsAdmin(p)
	training := adm || slices.Contains(p.Teams, "surgalt")
	return AppAccess{Menu: mgr, Users: mgr, Posts: mgr, Announce: mgr, ChatInbox: mgr, Schools: adm, Groups: adm, Training: training}
}

// GET /admin/v1/crm/app/access
func (m *Module) appAccess(w http.ResponseWriter, r *http.Request) error {
	return httpx.OK(w, struct {
		AppAccess
		Configured bool `json:"configured"`
		Demo       bool `json:"demo"`
	}{appAccessFor(personaFrom(r.Context())), true, m.d.Config.BitrixDemo})
}

// GET /admin/v1/crm/app/status → shared/appapi.ts AppStatus, for the app page's header (managers). The app's
// server is this API, so it is connected whenever this answers.
func (m *Module) appStatus(w http.ResponseWriter, r *http.Request) error {
	if !appAccessFor(personaFrom(r.Context())).Menu {
		return httpx.NewError(http.StatusForbidden, "forbidden", "You can’t use this part of the app admin.")
	}
	return httpx.OK(w, map[string]any{"configured": true, "demo": m.d.Config.BitrixDemo, "ok": true, "detail": ""})
}

// appStudent is shared/appapi.ts AppStudent.
type appStudent struct {
	ID               string     `json:"id"`
	Email            *string    `json:"email"`
	Phone            *string    `json:"phone"`
	FirstName        string     `json:"firstName"`
	LastName         string     `json:"lastName"`
	BirthDate        *string    `json:"birthDate"`
	Group            *string    `json:"group"`
	Programs         []string   `json:"programs"`
	PackageID        *string    `json:"packageId"`
	ApplyFrom        string     `json:"applyFrom"`
	Degree           string     `json:"degree"`
	BitrixStatus     string     `json:"bitrixStatus"`
	BitrixContactID  *int64     `json:"bitrixContactId"`
	BitrixDealID     *int64     `json:"bitrixDealId"`
	BitrixError      *string    `json:"bitrixError"`
	BitrixLinkedAt   *time.Time `json:"bitrixLinkedAt"`
	ContractSignedAt *time.Time `json:"contractSignedAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	// The app build they last signed in or refreshed with (app.app_installs), e.g. "ios" "1.3.0": a consultant
	// hearing "it doesn't work on my phone" sees whether the student is on an old build. Nil for a build made
	// before the app sent its version.
	AppPlatform *string    `json:"appPlatform"`
	AppVersion  *string    `json:"appVersion"`
	LastSeenAt  *time.Time `json:"lastSeenAt"`
}

// recordContact: the Bitrix24 record, if this persona may open it, and the student (contact) behind it.
// A smart-process item uses its deal's contact.
func (m *Module) recordContact(ctx context.Context, et int, id int64) (contactID int64, canEdit bool, title string, err error) {
	rc, err := m.recordStudentRef(ctx, et, id)
	return rc.contactID, rc.canEdit, rc.title, err
}

type recordInfo struct {
	contactID int64
	dealID    int64
	canEdit   bool
	title     string
	ref       RecordRef
}

func (m *Module) recordStudentRef(ctx context.Context, et int, id int64) (recordInfo, error) {
	it, ref, err := m.pageItem(ctx, et, id)
	if err != nil {
		return recordInfo{}, err
	}
	p := personaFrom(ctx)
	if !CanRead(p, ref) {
		return recordInfo{}, errCantOpen
	}
	contactID := num(it["contactId"])
	dealID, err := m.itemDealID(ctx, et, it)
	if err != nil {
		logWarn(ctx, "crm: the item's deal", err)
	}
	if contactID == 0 && dealID != 0 && et != 2 {
		if deal, _, err := m.pageItem(ctx, 2, dealID); err == nil {
			contactID = num(deal["contactId"])
		}
	}
	return recordInfo{contactID: contactID, dealID: dealID, canEdit: CanEdit(p, ref), title: str(it["title"]), ref: ref}, nil
}

// studentByContact: the app account linked to a Bitrix24 contact, or nil.
func (m *Module) studentByContact(ctx context.Context, contactID int64) (*appStudent, error) {
	if contactID == 0 {
		return nil, nil
	}
	var s appStudent
	err := m.d.DB.QueryRow(ctx, `
		select s.account_id::text, a.email, a.phone, s.first_name, s.last_name, to_char(s.birth_date, 'YYYY-MM-DD'),
		       s.group_id,
		       coalesce((select array_agg(sp.group_id order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc)
		                 from app.student_programs sp where sp.student_id = s.account_id and sp.status = 'active'), '{}'),
		       s.package_id::text, s.apply_from, s.degree, s.bitrix_status, s.bitrix_contact_id, s.bitrix_deal_id,
		       s.bitrix_error, s.bitrix_linked_at, s.contract_signed_at, s.created_at, i.platform, i.version, i.seen_at
		from app.students s join app.accounts a on a.id = s.account_id
		left join lateral (select platform, version, seen_at from app.app_installs
		                   where account_id = s.account_id order by seen_at desc limit 1) i on true
		where s.bitrix_contact_id = $1 and a.deleted_at is null`, contactID).Scan(
		&s.ID, &s.Email, &s.Phone, &s.FirstName, &s.LastName, &s.BirthDate, &s.Group, &s.Programs, &s.PackageID, &s.ApplyFrom, &s.Degree,
		&s.BitrixStatus, &s.BitrixContactID, &s.BitrixDealID, &s.BitrixError, &s.BitrixLinkedAt, &s.ContractSignedAt, &s.CreatedAt,
		&s.AppPlatform, &s.AppVersion, &s.LastSeenAt)
	if s.Programs == nil {
		s.Programs = []string{}
	}
	if len(s.Programs) == 0 && s.Group != nil && *s.Group != "" {
		s.Programs = []string{*s.Group}
	}
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &s, err
}

// appMatch: an app account with this contact's phone or e-mail that waits for staff to say whether it is them.
type appMatch struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
}

func (m *Module) matchOf(ctx context.Context, contactID int64) (*appMatch, error) {
	if contactID == 0 {
		return nil, nil
	}
	var x appMatch
	err := m.d.DB.QueryRow(ctx, `select s.account_id::text, trim(concat_ws(' ', s.last_name, s.first_name)), a.email, a.phone, s.created_at
		from app.students s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.match_contact_id = $1 and s.bitrix_contact_id is null order by s.created_at desc limit 1`, contactID).
		Scan(&x.ID, &x.Name, &x.Email, &x.Phone, &x.CreatedAt)
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &x, err
}

// GET /admin/v1/crm/app/record/{et}/{id} → {student, conversation, configured, canWrite, kt, match}: the student card's
// App tab. conversation is null until someone writes; canWrite is whether this persona may chat with them; kt is
// the student's KT line (kt.Line, read-only), null when they have no KT number or bill.
func (m *Module) appRecord(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	rc, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return err
	}
	canEdit := rc.canEdit
	s, err := m.studentByContact(ctx, rc.contactID)
	if err != nil {
		return err
	}
	var match *appMatch
	if s == nil {
		if match, err = m.matchOf(ctx, rc.contactID); err != nil {
			return err
		}
	}
	var conv *appConversation
	var ktLine *kt.Line
	outsider := KTOutsider(personaFrom(ctx)) // KT's own person has the student's KT chat in the KT section, not this one
	if s != nil && !outsider {
		program, err := m.recordProgram(ctx, s.ID, rc)
		if err != nil {
			return err
		}
		if conv, err = m.conversationOf(ctx, s, program, actualFrom(ctx).AccountID); err != nil {
			return err
		}
	}
	if s != nil {
		if ktLine, err = kt.StudentLine(ctx, m.d.DB, s.ID); err != nil {
			return err
		}
	}
	return httpx.OK(w, map[string]any{"student": s, "conversation": conv, "configured": true, "kt": ktLine, "match": match,
		"canWrite": canEdit && !outsider && m.chat != nil && canWriteApp(actualFrom(ctx))})
}

/* ───────────── The student's documents (PR 19's document box) ───────────── */

type studentDoc struct {
	Verified    *bool      `json:"verified,omitempty"`
	OCRReason   string     `json:"ocrReason,omitempty"`
	IssuedOn    string     `json:"issuedOn,omitempty"`
	ExpiresOn   string     `json:"expiresOn,omitempty"`
	ID          string     `json:"id"`
	Requirement string     `json:"requirement"`
	Label       string     `json:"label"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"contentType"`
	SizeBytes   *int64     `json:"sizeBytes"`
	UploadedAt  *time.Time `json:"uploadedAt"`
}

// GET /admin/v1/crm/record/{et}/{id}/documents → {inApp, items}: the files the student sent from the app, newest
// first. inApp false = no app account is linked to this record's student.
func (m *Module) documents(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	contactID, edit, _, err := m.recordContact(ctx, et, id)
	if err != nil {
		return err
	}
	s, err := m.studentByContact(ctx, contactID)
	if err != nil {
		return err
	}
	items := []studentDoc{}
	if s == nil {
		return httpx.OK(w, map[string]any{"inApp": false, "items": items})
	}
	rows, err := m.d.DB.Query(ctx, `select id::text, requirement, label, filename, content_type, size_bytes, uploaded_at,
 verified,coalesce(reason,''),coalesce(to_char(ocr_issued_on,'YYYY-MM-DD'),''),coalesce(to_char(ocr_expires_on,'YYYY-MM-DD'),'')
 from app.document_ocr_reviews v where student_id=$1
		order by uploaded_at desc, id`, s.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d studentDoc
		if err := rows.Scan(&d.ID, &d.Requirement, &d.Label, &d.Filename, &d.ContentType, &d.SizeBytes, &d.UploadedAt, &d.Verified, &d.OCRReason, &d.IssuedOn, &d.ExpiresOn); err != nil {
			return err
		}
		if !edit || !canWriteApp(actualFrom(ctx)) {
			d.Verified = nil
			d.OCRReason = ""
			d.IssuedOn = ""
			d.ExpiresOn = ""
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// The box as the student sees it (groups, what each line is for, what is missing). Without it (Bitrix24 down,
	// say) the card still lists the files.
	var box any
	if m.docs != nil {
		if box, err = m.docs.Box(ctx, s.ID, r.URL.Query().Get("cumulative") == "true"); err != nil {
			slog.WarnContext(ctx, "crm: student document box", "student", s.ID, "err", err)
			box = nil
		}
	}
	return httpx.OK(w, map[string]any{"inApp": true, "items": items, "box": box})
}

// GET /admin/v1/crm/record/{et}/{id}/form → {inApp, form}: the step 3 form the student filled in the app
// (modules/forms), with each answer's question as the student saw it. inApp false = no app account is linked.
func (m *Module) studentForm(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	contactID, _, _, err := m.recordContact(ctx, et, id)
	if err != nil {
		return err
	}
	s, err := m.studentByContact(ctx, contactID)
	if err != nil {
		return err
	}
	if s == nil {
		return httpx.OK(w, map[string]any{"inApp": false, "form": nil})
	}
	f, err := forms.Load(ctx, m.d.DB, s.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"inApp": true, "form": f})
}

// GET /admin/v1/crm/record/{et}/{id}/documents/{docID}/file → {url}: a link to the file that works for 5 minutes.
// Asked for on each click, never stored or put in Bitrix24, and every opening is logged.
func (m *Module) documentFile(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	contactID, _, title, err := m.recordContact(ctx, et, id)
	if err != nil {
		return err
	}
	s, err := m.studentByContact(ctx, contactID)
	if err != nil {
		return err
	}
	if s == nil {
		return httpx.ErrNotFound
	}
	var key, label, filename string
	err = m.d.DB.QueryRow(ctx, `select object_key, label, filename from app.student_documents
		where id::text = $1 and student_id = $2 and status = 'uploaded' and deleted_at is null`,
		chi.URLParam(r, "docID"), s.ID).Scan(&key, &label, &filename)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	url, err := m.d.Storage.PresignGet(ctx, key, 5*time.Minute)
	if err != nil {
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "Files can’t be opened right now.")
	}
	m.logAction(ctx, "document.open", et, id, LogData{Title: title, Changes: []Change{{Code: "DOCUMENT", Label: label, After: filename}}})
	return httpx.OK(w, map[string]string{"url": url})
}

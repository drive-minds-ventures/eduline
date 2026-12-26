package crm

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

// Step 5 of the sync plan, student e-mails (plan: https://claude.ai/artifact/K9K9YjVZ9qkThsTnm6tgXv). Bitrix24's
// robots e-mail a student when their deal or item reaches certain stages. With CRM_EMAILS on, a dashboard move to
// such a stage sends that e-mail from our app (MAIL_DRIVER, Resend in production) and sets the record's
// "…EMAIL_BY_APP" field to the stage, so the robot's e-mail step, given the condition "EMAIL_BY_APP is not this
// stage" in Bitrix24, skips it. A move made in Bitrix24 itself leaves the field as it was, so the robot still sends.
//
// data/emails holds the robots' e-mail steps: robots.json (stage, subject, conditions, pauses) and one HTML body per
// step, read from the live portal on 19 Dec 2026 and checked byte for byte (SHA-256) against it. Their {=Document:…}
// placeholders are filled from the record as the robot prints them (checked against e-mails the robots sent). One is our
// own: {=Eduline:CONTRACT_YEAR}, where the robots have the year 2026 typed into the contract number.
//
// The e-mails with a file attached (tuition invoice, flight ticket, admission letter) attach the record's file, read
// from Bitrix24 when the e-mail goes out (the files are uploaded there).
//
// The course (1038) invoices, timed from the course start date, are robot rules (stage_rules.go). Left with the
// robots for now: the C3 contract e-mail, which links a document a robot makes in the same run; and e-mail 727 (the D2 contract link),
// which eduline-forms starts.

//go:embed data/emails/*.html data/emails/robots.json
var emailFiles embed.FS

// KindCRMEmail sends one student e-mail. Payload: emailJob.
const KindCRMEmail = "crm.email"

// emailByApp: per entity type, the field that holds the stage where our app took over the robots' e-mail.
// Cyberio adds them to the portal (deal: UF_CRM_EMAIL_BY_APP, 19 Dec).
var emailByApp = map[int]string{
	2:    "UF_CRM_EMAIL_BY_APP",
	1042: "UF_CRM_9_EMAIL_BY_APP",
	1046: "UF_CRM_11_EMAIL_BY_APP",
	1050: "UF_CRM_13_EMAIL_BY_APP",
}

// fConsultant: the deal's Хариуцсан зөвлөх (employee); replies to a deal e-mail go there.
const fConsultant = "UF_CRM_1785660288"

// robotEmail is one robot e-mail step (data/emails/robots.json).
type robotEmail struct {
	Key          string `json:"key"` // data/emails/<key>.html: <deal|entity type>-<robot template>-<step>
	EntityTypeID int    `json:"entityTypeId"`
	Stage        string `json:"stage"`
	Subject      string `json:"subject"` // as the robot has it, spaces included
	// When: the robot's conditions. Every block holds (one per nested condition); a block holds when one of its
	// groups does, and a group when all its conditions do (Bitrix24's AND/OR joiners).
	When [][][]emailCond `json:"when"`
	// Pauses: the robot's pauses before the e-mail, in order.
	Pauses []emailPause `json:"pauses"`
	// Attach: the record's file fields the robot attaches (the tuition invoice, the flight ticket, the admission
	// letter).
	Attach []string `json:"attach,omitempty"`
}

type emailCond struct {
	Field string `json:"field"`
	Op    string `json:"op"` // =, !=, >, <=, empty, !empty
	Value string `json:"value"`
}

// emailPause: wait After ("14d", "5m"); with Hour, then set the time of day to Hour:Minute (Bitrix24's
// settime(dateadd(Now, After), Hour, Minute, Offset)). Offset is seconds from the portal server's time, UTC+3: 21600
// is Seoul (UTC+9), 18000 Ulaanbaatar (UTC+8).
type emailPause struct {
	After  string `json:"after"`
	Hour   *int   `json:"hour,omitempty"`
	Minute int    `json:"minute,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

var robotEmails = sync.OnceValue(func() []robotEmail {
	raw, err := emailFiles.ReadFile("data/emails/robots.json")
	if err != nil {
		panic(err)
	}
	var f struct {
		Emails []robotEmail `json:"emails"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		panic(err)
	}
	return f.Emails
})

func robotEmailByKey(key string) *robotEmail {
	for _, e := range robotEmails() {
		if e.Key == key {
			return &e
		}
	}
	return nil
}

// due: when the e-mail goes out for a move at t.
func (e robotEmail) due(t time.Time) time.Time {
	for _, p := range e.Pauses {
		t = t.Add(pauseLength(p.After))
		if p.Hour != nil {
			z := time.FixedZone("", portalOffset+p.Offset)
			l := t.In(z)
			t = time.Date(l.Year(), l.Month(), l.Day(), *p.Hour, p.Minute, 0, 0, z)
		}
	}
	return t
}

// portalOffset: the portal server's UTC offset (Moscow time), in seconds.
const portalOffset = 3 * 3600

func pauseLength(s string) time.Duration {
	if s == "" {
		return 0
	}
	n, _ := strconv.Atoi(s[:len(s)-1])
	switch s[len(s)-1] {
	case 'd':
		return time.Duration(n) * 24 * time.Hour
	case 'h':
		return time.Duration(n) * time.Hour
	case 'm':
		return time.Duration(n) * time.Minute
	}
	return 0
}

// holds: the robot would send it for this record.
func (e robotEmail) holds(it item) bool { return whenHolds(e.When, it) }

func (c emailCond) holds(it item) bool {
	v := it[c.Field]
	if c.Field == "OPPORTUNITY" {
		v = it["opportunity"]
	}
	switch c.Op {
	case "empty":
		return bxEmpty(v)
	case "!empty":
		return !bxEmpty(v)
	case "=":
		return valueIs(v, c.Value)
	case "!=":
		return !valueIs(v, c.Value)
	case ">", "<", ">=", "<=":
		a, b := floatOf(v), floatOf(c.Value)
		return map[string]bool{">": a > b, "<": a < b, ">=": a >= b, "<=": a <= b}[c.Op]
	}
	return false
}

// valueIs: the field (any of its values, for a list) equals want; numbers compare as numbers ("0" = "0.00").
func valueIs(v any, want string) bool {
	vals := []any{v}
	if l, ok := v.([]any); ok {
		vals = l
	}
	for _, x := range vals {
		s := jsString(x)
		if s == want {
			return true
		}
		a, err1 := strconv.ParseFloat(s, 64)
		b, err2 := strconv.ParseFloat(want, 64)
		if err1 == nil && err2 == nil && a == b {
			return true
		}
	}
	return want == "" && bxEmpty(v)
}

func floatOf(v any) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(jsString(v)), 64)
	return f
}

// emailStage: a robot e-mails the student at this stage.
func emailStage(et int, stageID string) bool {
	for _, e := range robotEmails() {
		if e.EntityTypeID == et && e.Stage == stageID {
			return true
		}
	}
	return false
}

// emailsTakenOver: this move is one where our app sends the stage's e-mails, not the robot. madeContract: the move
// made the contract here (CRM_CONTRACTS); the 4.1 C7 e-mail links to it, so without it the robot keeps the e-mail.
func (m *Module) emailsTakenOver(ctx context.Context, et int, it item, stageID string, madeContract bool) bool {
	if emailByApp[et] == "" || stageID == "" || str(it["stageId"]) == stageID || !emailStage(et, stageID) {
		return false
	}
	// The robot engine runs this stage's robots, e-mails included (bizproc.go).
	if m.bizprocRuns(ctx, et, it, stageID) {
		return false
	}
	// The contract e-mails link our contract: only ours when we made it.
	// Seoul's 4.1 e-mails (727's contract e-mail and 413's reminder) carry our confirmation link, which goes with our
	// contract (confirm.go).
	if et == 2 && (stageID == "C7:PREPAYMENT_INVOICE" || stageID == "C5:PREPARATION" || stageID == "C3:UC_OQQN2T" || stageID == confirmStage) && !madeContract {
		return false
	}
	switch m.d.Config.CRMEmails {
	case "all":
		return true
	case "test":
		return m.isTestStudent(ctx, it)
	}
	return false
}

// emailJob is one queued e-mail.
type emailJob struct {
	MoveID string `json:"moveId"`
	Key    string `json:"key"`
	ET     int    `json:"entityTypeId"`
	// DealID is the record's id (named when only deals had e-mails).
	DealID int64 `json:"dealId"`
}

// queueEmails queues the e-mails the robots would send on this move. An e-mail without a pause is decided now, on the
// record as the move leaves it (before the robots set their own "ran" flags); a paused one when it is due. A failure
// is noted on the record's timeline: the robot no longer sends it, so staff must know.
func (m *Module) queueEmails(ctx context.Context, et int, after item, stageID string) {
	moveID, id, now := uuid.NewString(), num(after["id"]), time.Now()
	for _, e := range robotEmails() {
		if e.EntityTypeID != et || e.Stage != stageID {
			continue
		}
		job := emailJob{MoveID: moveID, Key: e.Key, ET: et, DealID: id}
		var err error
		if len(e.Pauses) > 0 {
			err = m.d.Jobs.EnqueueAt(ctx, KindCRMEmail, job, e.due(now))
		} else if e.holds(after) {
			err = m.d.Jobs.Enqueue(ctx, KindCRMEmail, job)
		}
		if err != nil {
			logWarn(ctx, "crm: e-mail not queued", err)
			m.timelineComment(ctx, et, id, "Eduline: имэйл илгээж чадсангүй (дараалалд орсонгүй): "+strings.TrimSpace(e.Subject), "")
		}
	}
}

// sendDealEmail runs one emailJob. Safe to run twice: a row in app.crm_emails per move and e-mail, and Resend's
// idempotency key for the moment between sending and writing that row.
func (m *Module) sendDealEmail(ctx context.Context, payload json.RawMessage) error {
	var j emailJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return fmt.Errorf("crm e-mail: bad payload: %w", err)
	}
	if j.ET == 0 {
		j.ET = 2
	}
	e := robotEmailByKey(j.Key)
	if e == nil {
		return fmt.Errorf("crm e-mail: unknown e-mail %q", j.Key)
	}
	var done bool
	if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.crm_emails where move_id = $1 and email_key = $2)`, j.MoveID, j.Key).Scan(&done); err != nil {
		return err
	}
	if done {
		return nil
	}
	if held, err := m.holdResultEmail(ctx, j, e.Stage); err != nil || held {
		return err
	}
	res, err := m.copy.CallFull(ctx, "crm.item.get", map[string]any{"entityTypeId": j.ET, "id": j.DealID, "useOriginalUfNames": "Y"})
	if err != nil {
		return err
	}
	rec := decodeItem(res.Result, "item")
	// A paused robot is dropped when the record leaves the stage, and checks its conditions when it wakes.
	if rec == nil || (len(e.Pauses) > 0 && (str(rec["stageId"]) != e.Stage || !e.holds(rec))) {
		return m.recordEmail(ctx, j, e, "", "skipped")
	}
	// "Your payment is confirmed" never goes to a student who went ahead before paying; it is sent once they have paid.
	if j.ET == 2 && j.Key == paidEmailKey[int(num(rec["categoryId"]))] {
		fees, err := FeeStates(ctx, m.d.DB, []int64{j.DealID})
		if err != nil {
			return err
		}
		if fees[j.DealID].Deferred {
			return m.recordEmail(ctx, j, e, "", "skipped")
		}
	}
	var contact map[string]any
	if cid := num(rec["contactId"]); cid > 0 {
		if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": cid}, &contact); err != nil {
			return err
		}
	}
	to := firstEmail(contact)
	if to == "" {
		m.timelineComment(ctx, j.ET, j.DealID, "Eduline: имэйл илгээгээгүй, харилцагчид имэйл хаяг алга: "+strings.TrimSpace(e.Subject), "")
		return m.recordEmail(ctx, j, e, "", "no_address")
	}
	body, err := emailFiles.ReadFile("data/emails/" + e.Key + ".html")
	if err != nil {
		return err
	}
	assigned := m.staffUser(ctx, num(rec["assignedById"]))
	replyTo := assigned.Email
	if c := num(first(rec[fConsultant])); j.ET == 2 && c > 0 {
		if u := m.staffUser(ctx, c); u.Email != "" {
			replyTo = u.Email
		}
	}
	portal := m.portalNow(ctx, false).Portal
	if j.ET == 1046 {
		rec["UF_CRM_11_SCHOOL_NAME"] = m.schoolNameForEmail(ctx, portal, rec)
	}
	filled := string(body)
	if strings.Contains(filled, contractYearMark) {
		year, err := m.contractYear(ctx, rec)
		if err != nil {
			return err
		}
		filled = strings.ReplaceAll(filled, contractYearMark, year)
	}
	htmlBody := m.fillEmail(ctx, portal, j.ET, filled, rec, contact, assigned)
	files, err := m.emailAttachments(ctx, j, e)
	if err != nil {
		return err
	}
	err = m.d.Mail.Send(ctx, mail.Message{
		To: to, Subject: e.Subject, HTML: htmlBody, Text: htmlToText(htmlBody), ReplyTo: replyTo,
		IdempotencyKey: "crm-email/" + j.MoveID + "/" + j.Key, Attachments: files,
	})
	var me *mail.Error
	if errors.As(err, &me) && !me.Retry() {
		// Resend refused it (a bad address, the domain not set up): trying again won't help.
		slog.WarnContext(ctx, "crm: e-mail refused", "et", j.ET, "id", j.DealID, "key", j.Key, "err", err)
		m.timelineComment(ctx, j.ET, j.DealID, "Eduline: имэйл илгээж чадсангүй ("+me.Message+"): "+strings.TrimSpace(e.Subject), "")
		return m.recordEmail(ctx, j, e, to, "refused")
	}
	if err != nil {
		return err
	}
	if err := m.recordEmail(ctx, j, e, to, "sent"); err != nil {
		return err
	}
	m.timelineComment(ctx, j.ET, j.DealID, fmt.Sprintf("Eduline: имэйл илгээлээ → %s: %s", to, strings.TrimSpace(e.Subject)), "")
	return nil
}

// How long an e-mail is tried when the mail service or Bitrix24 is down: 30 times, half an hour apart at most, about 10
// hours in all. Less than 24 hours, for which Resend remembers the idempotency key, so a retry never sends it twice.
const (
	emailAttempts = 30
	emailMaxWait  = 30 * time.Minute
)

// emailGivenUp: the last try failed. The robot no longer sends this e-mail, so the person responsible gets a to-do and
// the record's timeline says so. Safe to run twice: the row in app.crm_emails is written with the to-do, once, and
// keeps the job from sending the e-mail after somebody was asked to do it by hand.
func (m *Module) emailGivenUp(ctx context.Context, payload json.RawMessage, cause error) error {
	var j emailJob
	if err := json.Unmarshal(payload, &j); err != nil {
		return nil //nolint:nilerr // a payload nobody can read names no student: the queue logs and keeps the job
	}
	if j.ET == 0 {
		j.ET = 2
	}
	e := robotEmailByKey(j.Key)
	if e == nil {
		return nil
	}
	subject := strings.TrimSpace(e.Subject)
	title, category, responsible := fmt.Sprintf("#%d", j.DealID), 0, int64(0)
	if it, ref, err := m.pageItem(ctx, j.ET, j.DealID); err != nil {
		logWarn(ctx, "crm: an unsent e-mail's record not read", err) // it goes to whoever hears about a deal nobody is on
	} else {
		title, responsible = str(it["title"]), num(it["assignedById"])
		if j.ET == 2 {
			category = ref.CategoryID
		} else if deal := num(it["parentId2"]); deal > 0 {
			if _, dealRef, err := m.pageItem(ctx, 2, deal); err == nil {
				category = dealRef.CategoryID
			}
		}
	}
	who, err := m.todoFor(ctx, responsible, category)
	if err != nil {
		return err
	}
	first := false
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into app.crm_emails (move_id, email_key, deal_id, stage_id, subject, status)
			values ($1, $2, $3, $4, $5, 'failed') on conflict do nothing`, j.MoveID, j.Key, j.DealID, e.Stage, e.Subject)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		first = true
		_, err = tx.Exec(ctx, `insert into app.staff_todos (bitrix_user_id, entity_type_id, item_id, title, text, source)
			select who, $2, $3, $4, $5, $6 from unnest($1::bigint[]) as who`, who, j.ET, j.DealID, title,
			"Сурагчид имэйл илгээж чадсангүй: «"+subject+"». Сурагчид өөрөө мэдэгдэнэ үү.", emailTodo+j.MoveID+":"+j.Key)
		return err
	})
	if err != nil || !first {
		return err
	}
	slog.ErrorContext(ctx, "crm: e-mail given up", "et", j.ET, "id", j.DealID, "key", j.Key, "err", cause)
	m.timelineComment(ctx, j.ET, j.DealID, "Eduline: имэйл илгээж чадсангүй (олон удаа оролдсон): "+subject, "")
	return nil
}

// emailAttachments reads the files the robot attaches from the record's file fields: a file uploaded on the dashboard
// from here, any other from Bitrix24 the first time (a fresh read for its link: they expire), then from here. An empty field sends the e-mail
// without it, as the robot does, and says so on the timeline. A failed read or download is returned, so the job
// tries again.
func (m *Module) emailAttachments(ctx context.Context, j emailJob, e *robotEmail) ([]mail.Attachment, error) {
	if len(e.Attach) == 0 {
		return nil, nil
	}
	// The files on the record now, from Bitrix24 (staff may have just replaced one there); each file's bytes come
	// from here once it has been read before (bitrixFile).
	rec, _, err := loadItemFrom(ctx, m.live(), j.ET, j.DealID)
	if err != nil {
		return nil, err
	}
	ours, err := recordFiles(ctx, m.d.DB, j.ET, j.DealID)
	if err != nil {
		return nil, err
	}
	var out []mail.Attachment
	total := 0
	for _, code := range e.Attach {
		v := rec[code]
		_, multiple := v.([]any)
		for i, fv := range fileViews(multiple, FileStaysHere(j.ET, code), v, ours[code]) {
			var b []byte
			var name string
			var err error
			if id, ok := strings.CutPrefix(fv.ID, "app:"); ok {
				for _, f := range ours[code] {
					if f.ID == id {
						name = f.Name
						b, err = m.d.Storage.Get(ctx, f.Key, maxCRMFile)
					}
				}
			} else if bx, ok := strings.CutPrefix(fv.ID, "bx:"); ok {
				n, _ := strconv.ParseInt(bx, 10, 64)
				b, name, _, err = m.bitrixFile(ctx, j.ET, j.DealID, code, n)
			} else {
				continue
			}
			if errors.Is(err, errTooBig) || (err == nil && total+len(b) > 28<<20) {
				m.timelineComment(ctx, j.ET, j.DealID, "Eduline: файл хэт том тул имэйлд хавсаргаагүй: "+strings.TrimSpace(e.Subject), "")
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("crm e-mail: file %s: %w", code, err)
			}
			if name == "" {
				name = fmt.Sprintf("%s-%d", code, i+1)
			}
			total += len(b)
			out = append(out, mail.Attachment{Filename: name, Content: b})
		}
	}
	if len(out) == 0 {
		m.timelineComment(ctx, j.ET, j.DealID, "Eduline: хавсаргах файл алга, имэйлийг файлгүй илгээв: "+strings.TrimSpace(e.Subject), "")
	}
	return out, nil
}

// schoolNameForEmail is robot 675's "Сургуулийн нэр (имэйлд)": each chosen school by name, or "Бусад сургуулийн нэр"
// where the choice is "other" (the option ids the robot names), joined without a space as the robot's formula does.
func (m *Module) schoolNameForEmail(ctx context.Context, p *Portal, rec item) string {
	var b strings.Builder
	for _, s := range []struct{ code, other string }{
		{"UF_CRM_11_1785406270", "217"}, {"UF_CRM_11_1785641792", "1441"}, {"UF_CRM_11_1785641824", "335"},
		{"UF_CRM_11_1785641852", "393"}, {"UF_CRM_11_1785641877", "451"},
	} {
		if valueIs(rec[s.code], s.other) {
			b.WriteString(listString(rec["UF_CRM_11_1795444574"]))
		} else if !bxEmpty(rec[s.code]) {
			b.WriteString(m.printableIn(ctx, p, 1046, s.code, rec[s.code]))
		}
	}
	return b.String()
}

func (m *Module) recordEmail(ctx context.Context, j emailJob, e *robotEmail, to, status string) error {
	_, err := m.d.DB.Exec(ctx, `insert into app.crm_emails (move_id, email_key, deal_id, stage_id, to_addr, subject, status)
		values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`, j.MoveID, j.Key, j.DealID, e.Stage, to, e.Subject, status)
	return err
}

// staffPerson is a Bitrix24 user as an e-mail needs them.
type staffPerson struct{ First, Name, Email string }

func (m *Module) staffUser(ctx context.Context, id int64) staffPerson {
	if id <= 0 {
		return staffPerson{}
	}
	var users []struct {
		Name     string `json:"NAME"`
		LastName string `json:"LAST_NAME"`
		Email    string `json:"EMAIL"`
	}
	if err := m.copy.Call(ctx, "user.get", map[string]any{"ID": id}, &users); err != nil || len(users) == 0 {
		return staffPerson{}
	}
	// Bitrix24 prints a user as "Name Last name" (seen in the robots' e-mails).
	u := users[0]
	return staffPerson{First: strings.TrimSpace(u.Name), Name: strings.TrimSpace(u.Name + " " + u.LastName), Email: strings.TrimSpace(u.Email)}
}

// firstEmail: the robots' EmailSelectRule "first", the contact's first e-mail address.
func firstEmail(contact map[string]any) string {
	list, _ := contact["EMAIL"].([]any)
	for _, x := range list {
		if e, _ := x.(map[string]any); e != nil {
			if v := strings.TrimSpace(str(e["VALUE"])); v != "" {
				return v
			}
		}
	}
	return ""
}

var (
	placeholder = regexp.MustCompile(`\{=Document:([A-Za-z0-9_.]+)( > (?:printable|server|friendly))?\}`)
	// {{Field label > printable}}: a field named by its label.
	labelPlaceholder = regexp.MustCompile(`\{\{([^{}]+?)(?: (?:&gt;|>) printable)?\}\}`)
)

// Date-times: Bitrix24's robots print them in the portal server's time (UTC+3), 5 hours before what staff typed
// (an interview at 09:00 went out as 04:00). REST gives the time staff typed, with the server's offset beside it
// (2026-09-29T09:00:00+03:00 for that interview), so we print its digits as they are: the time staff typed.
// fillEmail fills a robot e-mail's placeholders from the record as Bitrix24 prints them: amounts as 770000.00, dates
// as 11/20/2026, list fields by option name, people by name. Values are HTML-escaped.
func (m *Module) fillEmail(ctx context.Context, p *Portal, et int, body string, rec item, contact map[string]any, assigned staffPerson) string {
	defs := p.Fields[strconv.Itoa(et)]
	field := func(code string) string {
		v := rec[code]
		d := defs[code]
		if d == nil {
			return printDate(listString(v))
		}
		switch d.Type {
		case "employee":
			return m.staffUser(ctx, num(first(v))).Name
		case "date":
			return printDate(listString(v))
		case "datetime":
			return printDateTime(listString(v))
		case "enumeration", "iblock_element", "iblock_section", "crm_status":
			return m.printableIn(ctx, p, et, code, v)
		}
		return listString(v)
	}
	body = placeholder.ReplaceAllStringFunc(body, func(s string) string {
		code := placeholder.FindStringSubmatch(s)[1]
		var v string
		switch {
		case code == "ID":
			v = jsString(rec["id"])
		case code == "TITLE":
			v = str(rec["title"])
		case code == "OPPORTUNITY":
			v = strconv.FormatFloat(floatOf(rec["opportunity"]), 'f', 2, 64)
		case code == "ASSIGNED_BY_PRINTABLE":
			v = assigned.Name
		case code == "ASSIGNED_BY.NAME":
			v = assigned.First
		case strings.HasPrefix(code, "CONTACT."):
			v = jsString(contact[strings.TrimPrefix(code, "CONTACT.")])
		case strings.HasSuffix(code, "_PRINTABLE"):
			c := strings.TrimSuffix(code, "_PRINTABLE")
			v = m.printableIn(ctx, p, et, c, rec[c])
			if pays := floatOf(rec["opportunity"]); et == 2 && (pays > 0 || DealDiscount(rec) == 100) {
				v = feeAsPaid(int(num(rec["categoryId"])), c, v, pays)
			}
		default:
			v = field(code)
		}
		return html.EscapeString(v)
	})
	return labelPlaceholder.ReplaceAllStringFunc(body, func(s string) string {
		label := strings.TrimSpace(labelPlaceholder.FindStringSubmatch(s)[1])
		for code, d := range defs {
			if d.Label == label {
				return html.EscapeString(field(code))
			}
		}
		return "" // no such field on this record (robot 439 names a deal field on a 1050 item)
	})
}

func listString(v any) string {
	if l, ok := v.([]any); ok {
		parts := make([]string, 0, len(l))
		for _, x := range l {
			parts = append(parts, jsString(x))
		}
		return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), ", ")
	}
	return jsString(v)
}

var isoDate = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(T|$)`)

// printDate prints an ISO date as Bitrix24 does (11/20/2026); anything else as it is.
func printDate(s string) string {
	if g := isoDate.FindStringSubmatch(s); g != nil {
		return g[2] + "/" + g[3] + "/" + g[1]
	}
	return s
}

var isoDateTime = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})T(\d{2}:\d{2}:\d{2})`)

// printDateTime prints a date-time as 10/16/2026 15:00:00, the time staff typed.
func printDateTime(s string) string {
	if g := isoDateTime.FindStringSubmatch(s); g != nil {
		return g[2] + "/" + g[3] + "/" + g[1] + " " + g[4]
	}
	return printDate(s)
}

var (
	breaks   = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</li>|</tr>|</h\d>`)
	tags     = regexp.MustCompile(`<[^>]+>`)
	blankRun = regexp.MustCompile(`\n\s*\n\s*\n+`)
)

// htmlToText is the e-mail's plain-text part.
func htmlToText(h string) string {
	t := breaks.ReplaceAllString(h, "\n")
	t = html.UnescapeString(tags.ReplaceAllString(t, ""))
	t = strings.ReplaceAll(t, "\u00a0", " ")
	lines := strings.Split(t, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(blankRun.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

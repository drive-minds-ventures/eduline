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
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
)

// Step 5 of the sync plan, student e-mails (plan: https://claude.ai/artifact/K9K9YjVZ9qkThsTnm6tgXv). Bitrix24's
// robots e-mail a D2 student when their deal reaches certain stages. With CRM_EMAILS on, a dashboard move to such a
// stage sends that e-mail from our app (MAIL_DRIVER, Resend in production) and sets UF_CRM_EMAIL_BY_APP to the
// stage, so the robot's e-mail step, given the condition "UF_CRM_EMAIL_BY_APP is not this stage" in Bitrix24, skips
// it. A move made in Bitrix24 itself leaves the field as it was, so the robot still sends.
//
// The texts in data/emails are the robots' own, copied from the live portal on 19 Dec 2026 and checked byte for byte
// (SHA-256) against it. Their {=Document:…} placeholders are filled from the deal as the robot would.
//
// Not here: e-mail 727 (the contract link), which the eduline-forms worker starts once it has written the
// confirmation link; it stays there.

//go:embed data/emails/*.html
var emailFiles embed.FS

// KindCRMEmail sends one student e-mail. Payload: emailJob.
const KindCRMEmail = "crm.email"

// fEmailByApp: the stage at which our app took over the robots' e-mail (Cyberio adds it to the portal).
const fEmailByApp = "UF_CRM_EMAIL_BY_APP"

// Deal fields the e-mail conditions read.
const (
	fConsultant   = "UF_CRM_1785660288"    // Хариуцсан зөвлөх (employee)
	fFeePaidDate  = "UF_CRM_1789181770267" // Бүртгэлийн хураамж төлсөн өдөр (C9)
	fConfirmed    = "UF_CRM_1795160621745" // Гэрээ баталгаажсан эсэх (C9; 2757 Тийм, 2759 Цуцалсан)
	fConfirmLink  = "UF_CRM_1795160647816" // Гэрээ баталгаажуулах холбоос (eduline-forms writes it)
	fAutoWonRan   = "UF_CRM_AUTO_WON_RAN"  // robots 355/415 set it to the stage once they ran
	confirmedYes  = "2757"
	confirmReDays = 3 // robot 413 waits 3 days before its reminder
)

// dealEmail is one robot e-mail step.
type dealEmail struct {
	Key     string // data/emails/<key>.html; the robot template and step, e.g. deal-355-0
	Stage   string
	Subject string // as the robot has it, spaces included
	// Due: when a delayed e-mail goes out, from the moment of the move (the robot's pauses before it). nil = now.
	Due func(moved time.Time) time.Time
	// When: whether the robot would send it on this move. before is the deal before the move, after with it.
	When func(before, after item) bool
	// Still: checked again when a delayed e-mail is due, on the deal as it is then.
	Still func(deal item) bool
}

func after(d time.Duration) func(time.Time) time.Time {
	return func(t time.Time) time.Time { return t.Add(d) }
}

// setTime is Bitrix24's settime(date, hour, minute, offset): that day at hour:minute in UTC+offsetHours.
func setTime(t time.Time, hour, minute, offsetHours int) time.Time {
	z := time.FixedZone("", offsetHours*3600)
	l := t.In(z)
	return time.Date(l.Year(), l.Month(), l.Day(), hour, minute, 0, 0, z)
}

func positive(v any) bool { return num(v) > 0 || floatOf(v) > 0 }

func floatOf(v any) float64 {
	var f float64
	if s := jsString(v); s != "" {
		_, _ = fmt.Sscanf(s, "%g", &f)
	}
	return f
}

func notRan(stage string) func(before, _ item) bool {
	return func(before, _ item) bool { return jsString(before[fAutoWonRan]) != stage }
}

// dealEmails: the live portal's active e-mail steps on D2 deals, 19 Dec 2026 (robot template.step).
var dealEmails = []dealEmail{
	// 347: C7 2. ЗӨВЛӨГӨӨ, when the consultant is set.
	{Key: "deal-347-0", Stage: "C7:PREPARATION", Subject: "Таны зөвлөх томилогдлоо  -   Эдүлайн ХХК",
		When: func(_, a item) bool { return !bxEmpty(a[fConsultant]) }},
	// 557 / 603: 3. БҮРТГЭХ БОЛОМЖТОЙ, a nudge to students who stay there. 557 pauses 14 days twice; 603 pauses 7
	// days, then until 12:00 (UTC+6) 7 days later. Bitrix24 drops a waiting robot when the deal leaves the stage, so
	// both check the stage again. 603 not once the contract is confirmed.
	{Key: "deal-557-0", Stage: "C7:UC_5TDJ46", Subject: "Таны төлөвлөгөө аль шатандаа явж байгаа вэ? -  ЭДҮЛАЙН ХХК",
		Due:   after(28 * 24 * time.Hour),
		When:  func(_, _ item) bool { return true },
		Still: func(d item) bool { return str(d["stageId"]) == "C7:UC_5TDJ46" }},
	{Key: "deal-603-0", Stage: "C9:UC_2V8BP4", Subject: "Таны төлөвлөгөө аль шатандаа явж байгаа вэ? -  ЭДҮЛАЙН ХХК",
		Due:  func(t time.Time) time.Time { return setTime(t.Add(14*24*time.Hour), 12, 0, 6) },
		When: func(_, _ item) bool { return true },
		Still: func(d item) bool {
			return str(d["stageId"]) == "C9:UC_2V8BP4" && jsString(first(d[fConfirmed])) != confirmedYes
		}},
	// 349: C7 4.1, the contract. Only when our app made the contract on this move (see emailsTakenOver).
	{Key: "deal-349-0", Stage: "C7:PREPAYMENT_INVOICE", Subject: "📩 Эдүлайн - D-2 визээр суралцах гэрээ баталгаажуулах тухай ",
		When: func(_, _ item) bool { return true }},
	// 413.2: C9 4.1, 3 days later, if the student still hasn't confirmed the contract.
	{Key: "deal-413-2", Stage: "C9:EXECUTING", Subject: "Эдүлайн Сөүл салбар - Гэрээгээ баталгаажуулна уу",
		Due:  after(confirmReDays*24*time.Hour + 10*time.Minute), // two 5-minute pauses, then 3 days
		When: func(_, _ item) bool { return true },
		Still: func(d item) bool {
			return str(d["stageId"]) == "C9:EXECUTING" && bxEmpty(d[fConfirmed]) && !bxEmpty(d[fConfirmLink])
		}},
	// 355: C7 БАТАЛГААЖСАН, once (UF_CRM_AUTO_WON_RAN), paid or free.
	{Key: "deal-355-0", Stage: "C7:WON", Subject: "Эдүлайн - Бүртгэлийн төлбөр баталгаажлаа",
		When: func(b, a item) bool { return notRan("C7:WON")(b, a) && positive(a["opportunity"]) }},
	{Key: "deal-355-1", Stage: "C7:WON", Subject: "Эдүлайн - Бүртгэл баталгаажлаа",
		When: func(b, a item) bool { return notRan("C7:WON")(b, a) && !positive(a["opportunity"]) }},
	// 415: C9 БАТАЛГААЖСАН, once: paid, fee still owed, or free.
	{Key: "deal-415-0", Stage: "C9:WON", Subject: "Эдүлайн - Зуучлалын төлбөр баталгаажлаа",
		When: func(b, a item) bool {
			return notRan("C9:WON")(b, a) && positive(a["opportunity"]) && !bxEmpty(a[fFeePaidDate])
		}},
	{Key: "deal-415-1", Stage: "C9:WON", Subject: "Эдүлайн - Бүртгэл баталгаажлаа, төлбөр хүлээгдэж байна",
		When: func(b, a item) bool {
			return notRan("C9:WON")(b, a) && positive(a["opportunity"]) && bxEmpty(a[fFeePaidDate])
		}},
	{Key: "deal-415-2", Stage: "C9:WON", Subject: "Эдүлайн - Бүртгэл баталгаажлаа",
		When: func(b, a item) bool { return notRan("C9:WON")(b, a) && !positive(a["opportunity"]) }},
}

func dealEmailByKey(key string) *dealEmail {
	for i := range dealEmails {
		if dealEmails[i].Key == key {
			return &dealEmails[i]
		}
	}
	return nil
}

// emailsTakenOver: this move is one where our app sends the stage's e-mails, not the robot. madeContract: the move
// made the contract here (CRM_CONTRACTS); the 4.1 C7 e-mail links to it, so without it the robot keeps the e-mail.
func (m *Module) emailsTakenOver(et int, it item, stageID string, madeContract bool) bool {
	if et != 2 || stageID == "" || str(it["stageId"]) == stageID || (stageID == "C7:PREPAYMENT_INVOICE" && !madeContract) {
		return false
	}
	if !emailStage(stageID) {
		return false
	}
	switch m.d.Config.CRMEmails {
	case "all":
		return true
	case "test":
		return isTestTitle(it["title"])
	}
	return false
}

// emailStage: a robot e-mails the student at this stage.
func emailStage(stageID string) bool {
	for _, e := range dealEmails {
		if e.Stage == stageID {
			return true
		}
	}
	return false
}

// emailJob is one queued e-mail.
type emailJob struct {
	MoveID string `json:"moveId"`
	Key    string `json:"key"`
	DealID int64  `json:"dealId"`
	By     string `json:"by,omitempty"` // who moved the deal, for the log
}

// queueDealEmails queues the e-mails the robots would send on this move. A failure is logged on the deal's timeline:
// the robot no longer sends it, so staff must know.
func (m *Module) queueDealEmails(ctx context.Context, before, after item, stageID string) {
	moveID, id := uuid.NewString(), num(after["id"])
	for _, e := range dealEmails {
		if e.Stage != stageID || !e.When(before, after) {
			continue
		}
		job := emailJob{MoveID: moveID, Key: e.Key, DealID: id, By: actualFrom(ctx).Name}
		var err error
		if e.Due != nil {
			err = m.d.Jobs.EnqueueAt(ctx, KindCRMEmail, job, e.Due(time.Now()))
		} else {
			err = m.d.Jobs.Enqueue(ctx, KindCRMEmail, job)
		}
		if err != nil {
			logWarn(ctx, "crm: e-mail not queued", err)
			m.timelineComment(ctx, 2, id, "Eduline: имэйл илгээж чадсангүй (дараалалд орсонгүй): "+strings.TrimSpace(e.Subject), "")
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
	e := dealEmailByKey(j.Key)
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
	res, err := m.copy.CallFull(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": j.DealID, "useOriginalUfNames": "Y"})
	if err != nil {
		return err
	}
	deal := decodeItem(res.Result, "item")
	if deal == nil {
		return m.recordEmail(ctx, j, e, "", "skipped")
	}
	if e.Still != nil && !e.Still(deal) {
		return m.recordEmail(ctx, j, e, "", "skipped")
	}
	var contact map[string]any
	if cid := num(deal["contactId"]); cid > 0 {
		if err := m.copy.Call(ctx, "crm.contact.get", map[string]any{"id": cid}, &contact); err != nil {
			return err
		}
	}
	to := firstEmail(contact)
	if to == "" {
		m.timelineComment(ctx, 2, j.DealID, "Eduline: имэйл илгээгээгүй, харилцагчид имэйл хаяг алга: "+strings.TrimSpace(e.Subject), "")
		return m.recordEmail(ctx, j, e, "", "no_address")
	}
	body, err := emailFiles.ReadFile("data/emails/" + e.Key + ".html")
	if err != nil {
		return err
	}
	assigned := m.staffUser(ctx, num(deal["assignedById"]))
	replyTo := assigned.Email
	if c := num(first(deal[fConsultant])); c > 0 {
		if u := m.staffUser(ctx, c); u.Email != "" {
			replyTo = u.Email
		}
	}
	portal := m.portalNow(ctx, false).Portal
	htmlBody := m.fillEmail(ctx, portal, string(body), deal, contact, assigned)
	err = m.d.Mail.Send(ctx, mail.Message{
		To: to, Subject: e.Subject, HTML: htmlBody, Text: htmlToText(htmlBody), ReplyTo: replyTo,
		IdempotencyKey: "crm-email/" + j.MoveID + "/" + j.Key,
	})
	var me *mail.Error
	if errors.As(err, &me) && !me.Retry() {
		// Resend refused it (a bad address, the domain not set up): trying again won't help.
		slog.WarnContext(ctx, "crm: e-mail refused", "deal", j.DealID, "key", j.Key, "err", err)
		m.timelineComment(ctx, 2, j.DealID, "Eduline: имэйл илгээж чадсангүй ("+me.Message+"): "+strings.TrimSpace(e.Subject), "")
		return m.recordEmail(ctx, j, e, to, "refused")
	}
	if err != nil {
		return err
	}
	if err := m.recordEmail(ctx, j, e, to, "sent"); err != nil {
		return err
	}
	m.timelineComment(ctx, 2, j.DealID, fmt.Sprintf("Eduline: имэйл илгээлээ → %s: %s", to, strings.TrimSpace(e.Subject)), "")
	return nil
}

func (m *Module) recordEmail(ctx context.Context, j emailJob, e *dealEmail, to, status string) error {
	_, err := m.d.DB.Exec(ctx, `insert into app.crm_emails (move_id, email_key, deal_id, stage_id, to_addr, subject, status)
		values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`, j.MoveID, j.Key, j.DealID, e.Stage, to, e.Subject, status)
	return err
}

// staffPerson is a Bitrix24 user as an e-mail needs them.
type staffPerson struct{ Name, Email string }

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
	// Bitrix24 prints a user as "Name Last name".
	return staffPerson{Name: strings.TrimSpace(users[0].Name + " " + users[0].LastName), Email: strings.TrimSpace(users[0].Email)}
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

var placeholder = regexp.MustCompile(`\{=Document:([A-Za-z0-9_.]+)( > printable)?\}`)

// fillEmail fills a robot e-mail's {=Document:…} placeholders from the deal, as Bitrix24 prints them: list fields
// by option name (" > printable", "_PRINTABLE"), dates as 19.12.2026. Values are HTML-escaped.
func (m *Module) fillEmail(ctx context.Context, p *Portal, body string, deal item, contact map[string]any, assigned staffPerson) string {
	return placeholder.ReplaceAllStringFunc(body, func(s string) string {
		g := placeholder.FindStringSubmatch(s)
		code, printable := g[1], g[2] != ""
		var v string
		switch {
		case code == "ID":
			v = jsString(deal["id"])
		case code == "OPPORTUNITY":
			v = fmtMoney(floatOf(deal["opportunity"]))
		case code == "ASSIGNED_BY_PRINTABLE":
			v = assigned.Name
		case strings.HasPrefix(code, "CONTACT."):
			v = jsString(contact[strings.TrimPrefix(code, "CONTACT.")])
		case strings.HasSuffix(code, "_PRINTABLE"):
			c := strings.TrimSuffix(code, "_PRINTABLE")
			v = m.printable(ctx, p, c, deal[c])
		case printable:
			v = m.printable(ctx, p, code, deal[code])
		default:
			v = printDate(jsString(deal[code]))
		}
		return html.EscapeString(v)
	})
}

var isoDate = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(T|$)`)

// printDate prints an ISO date as Bitrix24 does (19.12.2026); anything else as it is.
func printDate(s string) string {
	if g := isoDate.FindStringSubmatch(s); g != nil {
		return g[3] + "." + g[2] + "." + g[1]
	}
	return s
}

var (
	breaks   = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</li>`)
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

package crm

// The app chat from the dashboard: a consultant reads and answers their own students' chat in the student
// card's App tab. Messages live in the chat module's tables (app.conversations, app.messages) and go to the
// student's phone through it, live over the app's WebSocket or as a push. Who may write is the same rule as
// changing the record: the persona must be able to edit it (their own students, or their team's for a
// manager), and the signed-in person needs an app role that may write.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/chat"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Chat is the part of the chat module the dashboard uses (set with SetChat).
type Chat interface {
	ConversationFor(ctx context.Context, studentID, program string) (string, error)
	Messages(ctx context.Context, conv string, before int64, limit int) ([]chat.Message, error)
	Send(ctx context.Context, conv, senderID, body, clientMessageID string) (chat.Message, error)
	RecordUpload(w http.ResponseWriter, r *http.Request, conv, sender string, authorize func(context.Context) error) error
	RecordDownload(w http.ResponseWriter, r *http.Request, conv string) error
	RecordSocket(w http.ResponseWriter, r *http.Request, conv, sender string, authorize func(context.Context) error)
}

const maxChatBody = 4000

var errNotInApp = httpx.NewError(http.StatusConflict, "not_in_app", "This student doesn’t use the app yet.")

func canWriteApp(a Actual) bool {
	return a.AppRole == auth.RoleAdmin || a.AppRole == auth.RoleConsultant || a.AppRole == auth.RoleEditor
}

// appConversation is shared/appapi.ts AppConversation.
type appConversation struct {
	ID              string     `json:"id"`
	StudentID       string     `json:"studentId"`
	StudentName     string     `json:"studentName"`
	BitrixContactID *int64     `json:"bitrixContactId"`
	ConsultantID    *string    `json:"consultantId"`
	LastMessageAt   *time.Time `json:"lastMessageAt"`
	LastMessage     *string    `json:"lastMessage"`
	Unread          int        `json:"unread"`
}

// recordProgram is the student's program a record is about, so the card shows that program's chat (a student in
// academy and a study-abroad program has one conversation per program): the program whose deal the record is or
// belongs to, else the one its pipeline or smart process serves. "" (the student's main program) when the student
// isn't in that program.
func (m *Module) recordProgram(ctx context.Context, studentID string, rc recordInfo) (string, error) {
	group := ""
	switch rc.ref.EntityTypeID {
	case 2:
		switch rc.ref.CategoryID {
		case bitrix.PipelineCourse:
			group = "academy"
		case bitrix.PipelineLanguage:
			group = "language"
		case bitrix.PipelineDegreeMN, bitrix.PipelineDegreeKR:
			group = "higher"
		}
	case bitrix.SPACourse, bitrix.SPACourseClasses:
		group = "academy"
	case bitrix.SPALanguage:
		group = "language"
	case bitrix.SPADegreeMN, bitrix.SPADegreeKR:
		group = "higher"
	}
	var program string
	err := m.d.DB.QueryRow(ctx, `
		select sp.group_id from app.student_programs sp
		where sp.student_id = $1 and sp.status = 'active'
		  and (sp.bitrix_deal_id = nullif($2::bigint, 0) or sp.group_id = $3)
		order by (sp.bitrix_deal_id = nullif($2::bigint, 0)) desc nulls last
		limit 1`, studentID, rc.dealID, group).Scan(&program)
	if db.IsNoRows(err) {
		return "", nil
	}
	return program, err
}

// conversationOf: the student's conversation for program ("" = main) as `reader` sees it (unread = student
// messages after their last read), or nil when nobody has written yet. It never creates one.
func (m *Module) conversationOf(ctx context.Context, s *appStudent, program, reader string) (*appConversation, error) {
	c := appConversation{StudentID: s.ID, StudentName: strings.TrimSpace(s.FirstName + " " + s.LastName), BitrixContactID: s.BitrixContactID}
	err := m.d.DB.QueryRow(ctx, `
		select c.id::text, c.consultant_id::text, c.last_message_at,
		       (select body from app.messages where conversation_id = c.id order by id desc limit 1),
		       (select count(*) from app.messages x where x.conversation_id = c.id and x.sender_id = c.student_id
		          and x.id > coalesce((select last_read_id from app.conversation_reads r
		                               where r.conversation_id = c.id and r.account_id::text = $2), 0))
		from app.conversations c join app.students st on st.account_id = c.student_id
		where c.student_id = $1 and c.program = coalesce(nullif($3, ''), st.group_id, '')`, s.ID, reader, program).
		Scan(&c.ID, &c.ConsultantID, &c.LastMessageAt, &c.LastMessage, &c.Unread)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// GET /admin/v1/crm/app/record/{et}/{id}/messages[?before=] → {items}: oldest first, the latest 100 (or the 100
// before `before`). Reading marks the student's messages read for the signed-in person.
func (m *Module) appMessages(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	rc, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return err
	}
	s, err := m.studentByContact(ctx, rc.contactID)
	if err != nil {
		return err
	}
	items := []chat.Message{}
	if s == nil || m.chat == nil {
		return httpx.OK(w, map[string]any{"items": items})
	}
	program, err := m.recordProgram(ctx, s.ID, rc)
	if err != nil {
		return err
	}
	var conv string
	if err := m.d.DB.QueryRow(ctx, `select c.id::text from app.conversations c join app.students st on st.account_id = c.student_id
		where c.student_id = $1 and c.program = coalesce(nullif($2, ''), st.group_id, '')`, s.ID, program).Scan(&conv); db.IsNoRows(err) {
		return httpx.OK(w, map[string]any{"items": items})
	} else if err != nil {
		return err
	}
	cursor := r.URL.Query().Get("cursor")
	if cursor == "" {
		cursor = r.URL.Query().Get("before")
	}
	before, _ := strconv.ParseInt(cursor, 10, 64)
	if items, err = m.chat.Messages(ctx, conv, before, 100); err != nil {
		return err
	}
	slices.Reverse(items)
	if len(items) > 0 && before == 0 {
		m.markRead(ctx, conv, actualFrom(ctx).AccountID, items[len(items)-1].ID)
	}
	var nextCursor string
	if len(items) == 100 {
		nextCursor = strconv.FormatInt(items[0].ID, 10)
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (m *Module) markRead(ctx context.Context, conv, account string, last int64) {
	_, _ = m.d.DB.Exec(ctx, `insert into app.conversation_reads (conversation_id, account_id, last_read_id) values ($1, $2, $3)
		on conflict (conversation_id, account_id) do update set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`,
		conv, account, last)
}

// POST /admin/v1/crm/app/record/{et}/{id}/messages {body} → the message: the signed-in person writes to the
// record's student in the app. The first staff message also makes the record's consultant (their Bitrix24
// responsible person, when they have a dashboard account) the conversation's consultant, so the student's
// answers push to them; otherwise the sender.
func (m *Module) appSend(w http.ResponseWriter, r *http.Request) error {
	et, id, err := etID(r)
	if err != nil {
		return err
	}
	var in struct {
		Body            string `json:"body"`
		ClientMessageID string `json:"clientMessageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return httpx.BadRequest("empty message")
	}
	if utf8.RuneCountInString(body) > maxChatBody {
		return httpx.NewError(http.StatusBadRequest, "too_long", "The message is too long.").With("max", maxChatBody)
	}
	ctx := r.Context()
	rc, err := m.recordStudentRef(ctx, et, id)
	if err != nil {
		return err
	}
	if !rc.canEdit {
		return errCantEdit
	}
	s, err := m.studentByContact(ctx, rc.contactID)
	if err != nil {
		return err
	}
	if s == nil {
		return errNotInApp
	}
	if m.chat == nil {
		return httpx.NewError(http.StatusServiceUnavailable, "chat_unavailable", "The app chat isn’t available on this server.")
	}
	a := actualFrom(ctx)
	program, err := m.recordProgram(ctx, s.ID, rc)
	if err != nil {
		return err
	}
	conv, err := m.chat.ConversationFor(ctx, s.ID, program)
	if err != nil {
		return err
	}
	if err := m.routeRecordChat(ctx, conv, a.AccountID, rc); err != nil {
		return err
	}
	msg, err := m.chat.Send(ctx, conv, a.AccountID, body, in.ClientMessageID)
	if err != nil {
		return err
	}
	m.markRead(ctx, conv, a.AccountID, msg.ID)
	// The log says who wrote to whom, not what: the words stay in the chat.
	m.logAction(ctx, "app.chat", et, id, LogData{Title: rc.title})
	return httpx.JSON(w, http.StatusCreated, msg)
}

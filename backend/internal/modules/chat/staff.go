package chat

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

type staffConversation struct {
	ID              string     `json:"id"`
	StudentID       string     `json:"studentId"`
	StudentName     string     `json:"studentName"`
	BitrixContactID *int64     `json:"bitrixContactId"`
	ConsultantID    *string    `json:"consultantId"`
	LastMessageAt   *time.Time `json:"lastMessageAt"`
	LastMessage     *string    `json:"lastMessage"`
	Unread          int        `json:"unread"`
}

// The Worker authenticates dashboard users and sends their identity with its service token.
// A caller with their own staff token cannot use the header to act as another person.
func (m *Module) staffActor(r *http.Request) (auth.Principal, error) {
	p := auth.MustFrom(r.Context())
	email := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Eduline-Actor")))
	if email == "" || strings.EqualFold(email, p.Email) {
		return p, nil
	}
	if p.StaffRole != auth.RoleAdmin || !strings.EqualFold(p.Email, m.d.Config.ChatServiceEmail) {
		return p, httpx.ErrForbidden
	}
	if m.d.Config.Env == "dev" && email == "you@example.com" && p.Email == "dashboard@example.com" {
		return p, nil // local demo identity from compose.yaml
	}
	var actor auth.Principal
	err := m.d.DB.QueryRow(r.Context(), `
		select a.id, a.email, s.role from app.accounts a join app.staff_members s on s.account_id = a.id
		where lower(a.email) = $1 and a.deleted_at is null and s.active`, email).
		Scan(&actor.AccountID, &actor.Email, &actor.StaffRole)
	if db.IsNoRows(err) || err == nil && actor.StaffRole != auth.RoleAdmin && actor.StaffRole != auth.RoleConsultant {
		return p, httpx.ErrForbidden
	}
	return actor, err
}

func (m *Module) staffConversations(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	student := r.URL.Query().Get("studentId")
	if student != "" {
		if _, err := uuid.Parse(student); err != nil {
			return httpx.ErrNotFound
		}
	}
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" {
		if _, err := uuid.Parse(cursor); err != nil {
			return httpx.BadRequest("invalid cursor")
		}
	}
	limit := httpx.PageFrom(r).Limit
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	unread := r.URL.Query().Get("unread") == "1"
	var deals, contacts []int64
	if p.StaffRole != auth.RoleAdmin {
		deals, contacts, err = m.assignedDeals(r.Context(), p.AccountID)
		if err != nil {
			return err
		}
	}
	rows, err := m.d.DB.Query(r.Context(), `
		with visible as (
		select c.id, c.student_id, trim(concat_ws(' ', s.first_name, s.last_name)) as student_name, s.bitrix_contact_id,
		       c.consultant_id, c.last_message_at,
		       (select x.body from app.messages x where x.conversation_id = c.id order by x.id desc limit 1) as last_message,
		       (select count(*) from app.messages x where x.conversation_id = c.id and x.sender_id = c.student_id
		         and x.id > coalesce((select last_read_id from app.conversation_reads
		           where conversation_id = c.id and account_id = $1), 0)) as unread
		from app.conversations c join app.students s on s.account_id = c.student_id
		join app.accounts student on student.id = s.account_id and student.deleted_at is null
		where ($2 or (
		    case when not $10 or (
		        coalesce(s.bitrix_deal_id, c.routing_deal_id) is null
		        and not exists (select 1 from app.student_programs sp
		                        where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null)
		    ) then c.consultant_id = $1 and (s.bitrix_contact_id is null or not $10)
		    else exists (select 1 from unnest($6::bigint[], $7::bigint[]) as owned(deal_id, contact_id)
		                 where (owned.deal_id = coalesce(s.bitrix_deal_id, c.routing_deal_id)
		                        or exists (select 1 from app.student_programs sp
		                                   where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id = owned.deal_id))
		                   and owned.contact_id = s.bitrix_contact_id) end))
		  and (nullif($3, '')::uuid is null or c.student_id = nullif($3, '')::uuid)
		  and (nullif($4, '')::uuid is null or (coalesce(c.last_message_at, '-infinity'::timestamptz), c.id) <
		       (select coalesce(k.last_message_at, '-infinity'::timestamptz), k.id from app.conversations k
		         where k.id = nullif($4, '')::uuid))
		)
		select * from visible where (not $8 or unread > 0) and ($9 = '' or
			strpos(lower(student_name), lower($9)) > 0 or strpos(lower(coalesce(last_message, '')), lower($9)) > 0)
		order by last_message_at desc nulls last, id desc limit $5`, p.AccountID, p.StaffRole == auth.RoleAdmin, student, cursor, limit+1, deals, contacts, unread, search, m.d.Bitrix.Configured())
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []staffConversation{}
	for rows.Next() {
		var c staffConversation
		if err := rows.Scan(&c.ID, &c.StudentID, &c.StudentName, &c.BitrixContactID, &c.ConsultantID, &c.LastMessageAt, &c.LastMessage, &c.Unread); err != nil {
			return err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": next})
}

func (m *Module) openStaffConversation(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	var in struct {
		StudentID string `json:"studentId"`
		DealID    int64  `json:"dealId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if _, err := uuid.Parse(in.StudentID); err != nil {
		return httpx.ErrNotFound
	}
	ctx := r.Context()
	var deal, contact int64
	var previous *string
	err = m.d.DB.QueryRow(ctx, `
		select coalesce(s.bitrix_deal_id, c.routing_deal_id, nullif($2::bigint, 0),
		       (select sp.bitrix_deal_id from app.student_programs sp
		        where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null
		        order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc
		        limit 1), 0),
		       coalesce(s.bitrix_contact_id, 0), c.consultant_id
		from app.students s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.conversations c on c.student_id = s.account_id where s.account_id = $1`,
		in.StudentID, in.DealID).Scan(&deal, &contact, &previous)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	var assigned *string
	var verifiedDeal int64
	if deal > 0 && m.d.Bitrix.Configured() {
		owner, err := m.actorOwnsAnyStudentDeal(ctx, p, in.StudentID, deal, contact)
		if err != nil {
			return err
		}
		verifiedDeal = owner.ID
		if p.StaffRole == auth.RoleConsultant {
			assigned = &p.AccountID
		} else {
			assigned, err = m.accountForBitrixOwner(ctx, owner.AssignedID)
			if err != nil {
				return err
			}
		}
	} else if p.StaffRole != auth.RoleAdmin {
		if (deal > 0 && m.d.Bitrix.Configured()) || (contact > 0 && m.d.Bitrix.Configured()) || previous == nil || *previous != p.AccountID {
			return httpx.ErrNotFound
		}
		assigned = previous
	}
	var id string
	err = m.d.DB.QueryRow(ctx, `
		insert into app.conversations (student_id, consultant_id, routing_deal_id)
		values ($1, $2, nullif($3::bigint, 0))
		on conflict (student_id) do update set
			routing_deal_id = coalesce(app.conversations.routing_deal_id, excluded.routing_deal_id),
			consultant_id = coalesce(excluded.consultant_id, app.conversations.consultant_id)
		returning id`, in.StudentID, assigned, verifiedDeal).Scan(&id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"id": id})
}

func (m *Module) staffStudent(ctx context.Context, p auth.Principal, conv string) (string, error) {
	if _, err := uuid.Parse(conv); err != nil {
		return "", httpx.ErrNotFound
	}
	var student, role string
	var consultant *string
	var deal, contact int64
	err := m.d.DB.QueryRow(ctx, `
		select c.student_id, s.role, c.consultant_id,
		       coalesce(u.bitrix_deal_id, c.routing_deal_id,
		         (select sp.bitrix_deal_id from app.student_programs sp
		          where sp.student_id = u.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null
		          order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc
		          limit 1), 0),
		       coalesce(u.bitrix_contact_id, 0)
		from app.conversations c join app.accounts a on a.id = c.student_id
		join app.students u on u.account_id = c.student_id
		join app.staff_members s on s.account_id = $2 and s.active
		join app.accounts staff on staff.id = s.account_id and staff.deleted_at is null
		where c.id = $1 and a.deleted_at is null and s.role in ('admin','consultant')`, conv, p.AccountID).
		Scan(&student, &role, &consultant, &deal, &contact)
	if db.IsNoRows(err) {
		return "", httpx.ErrNotFound
	}
	if err != nil || role == string(auth.RoleAdmin) {
		return student, err
	}
	if !m.d.Bitrix.Configured() || deal == 0 {
		if (contact > 0 && m.d.Bitrix.Configured()) || consultant == nil || *consultant != p.AccountID {
			return "", httpx.ErrNotFound
		}
		return student, nil
	}
	p.StaffRole = auth.RoleConsultant
	if _, err := m.actorOwnsAnyStudentDeal(ctx, p, student, deal, contact); err != nil {
		return "", err
	}
	if consultant == nil || *consultant != p.AccountID {
		_, err = m.d.DB.Exec(ctx, `update app.conversations set consultant_id = $2 where id = $1`, conv, p.AccountID)
	}
	return student, err
}

func (m *Module) staffMessages(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	ctx, conv := r.Context(), chi.URLParam(r, "id")
	if _, err := m.staffStudent(ctx, p, conv); err != nil {
		return err
	}
	page := httpx.PageFrom(r)
	before, _ := strconv.ParseInt(page.Cursor, 10, 64)
	rows, err := m.d.DB.Query(ctx, `
		select x.id, x.conversation_id, x.sender_id, x.body, x.attachments, x.created_at,
		       coalesce(x.sender_id = c.student_id, false), coalesce(nullif(trim(s.display_name), ''), nullif(trim(concat_ws(' ', u.first_name, u.last_name)), ''))
		from app.messages x join app.conversations c on c.id = x.conversation_id
		left join app.staff_members s on s.account_id = x.sender_id
		left join app.students u on u.account_id = x.sender_id
		where x.conversation_id = $1 and ($2 = 0 or x.id < $2) order by x.id desc limit $3`, conv, before, page.Limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Message{}
	var lastRead int64
	for rows.Next() {
		var msg Message
		if err := rows.Scan(&msg.ID, &msg.ConversationID, &msg.SenderID, &msg.Body, &msg.Attachments, &msg.CreatedAt, &msg.FromStudent, &msg.SenderName); err != nil {
			return err
		}
		if msg.FromStudent && before == 0 {
			lastRead = max(lastRead, msg.ID)
		}
		items = append(items, msg)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	if lastRead > 0 {
		if _, err := m.d.DB.Exec(ctx, `
			insert into app.conversation_reads (conversation_id, account_id, last_read_id) values ($1, $2, $3)
			on conflict (conversation_id, account_id) do update
			set last_read_id = greatest(app.conversation_reads.last_read_id, excluded.last_read_id)`, conv, p.AccountID, lastRead); err != nil {
			return err
		}
	}
	var nextCursor string
	if len(items) == page.Limit {
		nextCursor = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	return httpx.OK(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (m *Module) staffSend(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	ctx, conv := r.Context(), chi.URLParam(r, "id")
	if _, err := m.staffStudent(ctx, p, conv); err != nil {
		return err
	}
	var in struct {
		Body            string `json:"body"`
		ClientMessageID string `json:"clientMessageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" || utf8.RuneCountInString(in.Body) > 4000 {
		return httpx.BadRequest("message must have 1–4000 characters")
	}
	if _, err := m.d.DB.Exec(ctx, `update app.conversations set consultant_id = $2 where id = $1 and consultant_id is null`, conv, p.AccountID); err != nil {
		return err
	}
	msg, _, err := m.send(ctx, conv, p.AccountID, in.Body, in.ClientMessageID, nil, false)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

func (m *Module) staffWS(w http.ResponseWriter, r *http.Request) {
	p, err := m.staffActor(r)
	conv := r.URL.Query().Get("conversationId")
	if err == nil {
		_, err = m.staffStudent(r.Context(), p, conv)
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	m.stream(w, r, conv, p.AccountID, func(ctx context.Context) error {
		_, err := m.staffStudent(ctx, p, conv)
		return err
	})
}

// staffLinkedStudent resolves an already linked contact for the dashboard's record card.
func (m *Module) staffLinkedStudent(w http.ResponseWriter, r *http.Request) error {
	p, err := m.staffActor(r)
	if err != nil {
		return err
	}
	contact, err := strconv.ParseInt(r.URL.Query().Get("contactId"), 10, 64)
	if err != nil || contact <= 0 {
		return httpx.BadRequest("invalid contactId")
	}
	proposed, _ := strconv.ParseInt(r.URL.Query().Get("dealId"), 10, 64)
	var deal int64
	var assigned, conversation *string
	var student struct {
		ID           string    `json:"id"`
		BitrixStatus string    `json:"bitrixStatus"`
		CreatedAt    time.Time `json:"createdAt"`
	}
	err = m.d.DB.QueryRow(r.Context(), `
		select s.account_id, s.bitrix_status, a.created_at,
		       coalesce(s.bitrix_deal_id, c.routing_deal_id, nullif($2::bigint, 0),
		         (select sp.bitrix_deal_id from app.student_programs sp
		          where sp.student_id = s.account_id and sp.status = 'active' and sp.bitrix_deal_id is not null
		          order by case when sp.group_id in ('language', 'higher') then 0 else 1 end, sp.enrolled_at asc
		          limit 1), 0), c.consultant_id, c.id
		from app.students s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		left join app.conversations c on c.student_id = s.account_id
		where s.bitrix_contact_id = $1`, contact, proposed).
		Scan(&student.ID, &student.BitrixStatus, &student.CreatedAt, &deal, &assigned, &conversation)
	if db.IsNoRows(err) {
		return httpx.OK(w, map[string]any{"student": nil})
	}
	if err != nil {
		return err
	}
	if p.StaffRole != auth.RoleAdmin {
		if deal == 0 {
			if m.d.Bitrix.Configured() || assigned == nil || *assigned != p.AccountID {
				return httpx.OK(w, map[string]any{"student": nil})
			}
		} else if owner, err := m.actorOwnsAnyStudentDeal(r.Context(), p, student.ID, deal, contact); err != nil {
			if errors.Is(err, httpx.ErrNotFound) {
				return httpx.OK(w, map[string]any{"student": nil})
			}
			return err
		} else if conversation != nil && owner.ID > 0 {
			// A verified card can supply the parent deal for a contact-only link.
			if _, err := m.d.DB.Exec(r.Context(), `update app.conversations set routing_deal_id = $2
				where id = $1 and routing_deal_id is null`, *conversation, owner.ID); err != nil {
				return err
			}
		}
	}
	return httpx.OK(w, map[string]any{"student": student})
}

package teamchat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/files"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
)

const (
	bodyMax  = 4000
	pageSize = 60
)

// File is what a message carries: any kind of file, up to files.MaxFileBytes.
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MIME string `json:"mime"`
	Size int64  `json:"size"`
	// Preview is how the dashboard can show it: image, pdf, text and so on, or none (files.UploadInfo).
	Preview string `json:"preview"`
}

const filePrefix = "team-chat/"

func fileKey(chat, id string) string { return filePrefix + chat + "/" + id }

type Message struct {
	ID         int64      `json:"id"`
	ChatID     string     `json:"chatId"`
	SenderID   string     `json:"senderId"` // empty once the account is gone
	SenderName string     `json:"senderName"`
	Body       string     `json:"body"`
	File       *File      `json:"file"`
	Event      *Event     `json:"event"`
	ReplyTo    *Preview   `json:"replyTo"`
	CreatedAt  time.Time  `json:"createdAt"`
	EditedAt   *time.Time `json:"editedAt"`
	Deleted    bool       `json:"deleted"`
}

var messageSelect = `
	select x.id, x.chat_id::text, coalesce(x.sender_id::text, ''), ` + nameOf("s", "a") + `, x.body, x.file, x.event, x.created_at,
	       x.edited_at, x.deleted_at is not null,
	       q.id, coalesce(q.sender_id::text, ''), ` + nameOf("qs", "qa") + `, coalesce(left(q.body, 120), ''), coalesce(q.file->>'name', ''), q.deleted_at is not null
	from app.team_chat_messages x
	left join app.accounts a on a.id = x.sender_id left join app.staff_members s on s.account_id = x.sender_id
	left join app.team_chat_messages q on q.id = x.reply_to
	left join app.accounts qa on qa.id = q.sender_id left join app.staff_members qs on qs.account_id = q.sender_id
	where x.chat_id = $1`

func scanMessage(row pgx.CollectableRow) (Message, error) {
	var msg Message
	var reply Preview
	var replyID *int64
	err := row.Scan(&msg.ID, &msg.ChatID, &msg.SenderID, &msg.SenderName, &msg.Body, &msg.File, &msg.Event, &msg.CreatedAt, &msg.EditedAt, &msg.Deleted,
		&replyID, &reply.SenderID, &reply.SenderName, &reply.Body, &reply.FileName, &reply.Deleted)
	if replyID != nil {
		reply.ID = *replyID
		msg.ReplyTo = &reply
	}
	return msg, err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func message(ctx context.Context, q querier, chat string, id int64) (Message, error) {
	rows, err := q.Query(ctx, messageSelect+` and x.id = $2`, chat, id)
	if err != nil {
		return Message{}, err
	}
	msg, err := pgx.CollectExactlyOneRow(rows, scanMessage)
	if db.IsNoRows(err) {
		err = httpx.ErrNotFound
	}
	return msg, err
}

// GET /admin/v1/team-chat/chats/{id}/messages?cursor=&seen=1 → {chat, people, items, nextCursor}: oldest first, the
// newest 60 or the 60 before cursor. seen=1 marks the newest page read; the dashboard sends it only while the person
// is looking at the page, so a chat left open in another tab stays unread.
func (m *Module) listMessages(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	c, err := m.chat(ctx, me, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	rows, err := m.d.DB.Query(ctx, messageSelect+` and ($2 <= 0 or x.id < $2) order by x.id desc limit $3`, c.ID, before, pageSize+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, scanMessage)
	if err != nil {
		return err
	}
	next := ""
	if len(items) > pageSize {
		items = items[:pageSize]
		next = strconv.FormatInt(items[pageSize-1].ID, 10)
	}
	if items == nil {
		items = []Message{}
	}
	if before <= 0 && len(items) > 0 && r.URL.Query().Get("seen") == "1" {
		if err := m.markRead(ctx, c.ID, me, items[0].ID); err != nil {
			return err
		}
		c.Unread = 0
	}
	slices.Reverse(items)
	people, err := m.peopleIn(ctx, c.ID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"chat": c, "people": people, "items": items, "nextCursor": next})
}

// markRead moves the person's marker to message id, never back, and lets the others see it ("Seen by").
func (m *Module) markRead(ctx context.Context, chat, me string, id int64) error {
	tag, err := m.d.DB.Exec(ctx, `insert into app.team_chat_prefs as f (chat_id, account_id, last_read_id) values ($1, $2, $3)
		on conflict (chat_id, account_id) do update set last_read_id = excluded.last_read_id where f.last_read_id < excluded.last_read_id`, chat, me, id)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return announce(ctx, m.d.DB, notice{ChatID: chat, Read: true})
}

func cleanClientID(id string) error {
	if len(id) > 100 {
		return httpx.BadRequest("invalid clientMessageId")
	}
	return nil
}

func cleanBody(raw string, optional bool) (string, error) {
	b := strings.TrimSpace(raw)
	if (b == "" && !optional) || utf8.RuneCountInString(b) > bodyMax || strings.ContainsRune(b, 0) {
		return "", httpx.BadRequest("message must have 1–4000 characters")
	}
	return b, nil
}

type draft struct {
	body, clientID string
	replyTo        int64
	file           *File
}

// send stores a message and tells the chat's people. fresh is false when this clientMessageId was already sent (a retry).
func (m *Module) send(ctx context.Context, chat, me string, in draft) (msg Message, fresh bool, err error) {
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockChat(ctx, tx, chat, me); err != nil {
			return err
		}
		var id int64
		if in.clientID != "" {
			err := tx.QueryRow(ctx, `select id from app.team_chat_messages where chat_id = $1 and sender_id = $2 and client_message_id = $3`,
				chat, me, in.clientID).Scan(&id)
			if err == nil {
				msg, err = message(ctx, tx, chat, id)
				return err
			}
			if !db.IsNoRows(err) {
				return err
			}
		}
		// A reply only to a message of this chat: its text is quoted.
		if err := tx.QueryRow(ctx, `with ins as (
				insert into app.team_chat_messages (chat_id, sender_id, body, file, reply_to, client_message_id)
				values ($1, $2, $3, $4, (select id from app.team_chat_messages where id = $5 and chat_id = $1 and event is null), nullif($6, ''))
				returning id, created_at)
			update app.team_chats c set last_message_at = ins.created_at from ins where c.id = $1 returning ins.id`,
			chat, me, in.body, in.file, in.replyTo, in.clientID).Scan(&id); err != nil {
			return err
		}
		fresh = true
		if msg, err = message(ctx, tx, chat, id); err != nil {
			return err
		}
		return announce(ctx, tx, notice{ChatID: chat, MessageID: id})
	})
	return msg, fresh && err == nil, err
}

// POST /admin/v1/team-chat/chats/{id}/messages {body, replyTo, clientMessageId}
func (m *Module) sendMessage(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	var in struct {
		Body            string `json:"body"`
		ReplyTo         int64  `json:"replyTo"`
		ClientMessageID string `json:"clientMessageId"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	body, err := cleanBody(in.Body, false)
	if err != nil {
		return err
	}
	if err := cleanClientID(in.ClientMessageID); err != nil {
		return err
	}
	c, err := m.chat(ctx, me, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	msg, _, err := m.send(ctx, c.ID, me, draft{body: body, clientID: in.ClientMessageID, replyTo: in.ReplyTo})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

// POST /admin/v1/team-chat/chats/{id}/files (multipart: file, body, replyTo, clientMessageId): one file per message.
func (m *Module) sendFile(w http.ResponseWriter, r *http.Request) error {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	c, err := m.chat(ctx, me, chi.URLParam(r, "id")) // before reading the body
	if err != nil {
		return err
	}
	tooLarge := httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "max 50 MB")
	r.Body = http.MaxBytesReader(w, r.Body, files.MaxFileBytes+(256<<10))
	if err := r.ParseMultipartForm(4 << 20); err != nil { //nolint:gosec // G120: body capped by MaxBytesReader above
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			return tooLarge
		}
		return httpx.BadRequest("expected a multipart upload")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	if len(r.MultipartForm.File["file"]) != 1 || len(r.MultipartForm.File) != 1 {
		return httpx.BadRequest("attach one file per message")
	}
	body, err := cleanBody(r.FormValue("body"), true)
	if err != nil {
		return err
	}
	clientID := r.FormValue("clientMessageId")
	if err := cleanClientID(clientID); err != nil {
		return err
	}
	replyTo, _ := strconv.ParseInt(r.FormValue("replyTo"), 10, 64)
	f, header, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("file is required")
	}
	defer f.Close()
	if header.Size > files.MaxFileBytes {
		return tooLarge
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if n == 0 || (err != nil && !errors.Is(err, io.ErrUnexpectedEOF)) {
		return httpx.BadRequest("file is empty or unreadable")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	name, contentType, preview, err := files.UploadInfo(header.Filename, head[:n])
	if err != nil {
		return httpx.BadRequest(err.Error())
	}
	file := File{ID: uuid.NewString(), Name: name, MIME: contentType, Size: header.Size, Preview: preview}
	key := fileKey(c.ID, file.ID)
	if err := m.d.Storage.Put(ctx, key, f, header.Size, contentType); err != nil {
		slog.WarnContext(ctx, "team chat: storing a file failed", "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
	}
	msg, fresh, err := m.send(ctx, c.ID, me, draft{body: body, clientID: clientID, replyTo: replyTo, file: &file})
	if !fresh {
		// Not used: a retry, or it failed. The job checks first, in case the save did go through.
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := m.d.Jobs.Enqueue(clean, jobs.KindTeamChatFileDelete, fileJob{ChatID: c.ID, FileID: file.ID}); err != nil {
			slog.WarnContext(clean, "team chat: removing an unused file failed", "err", err)
		}
	}
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, msg)
}

type fileJob struct {
	ChatID string `json:"chatId"`
	FileID string `json:"fileId"`
}

func (m *Module) RegisterJobs(q *jobs.Queue) {
	q.Handle(jobs.KindTeamChatFileDelete, func(ctx context.Context, payload json.RawMessage) error {
		var in fileJob
		if err := json.Unmarshal(payload, &in); err != nil {
			return err
		}
		if err := errors.Join(uuid.Validate(in.ChatID), uuid.Validate(in.FileID)); err != nil {
			return err
		}
		var used bool
		if err := m.d.DB.QueryRow(ctx, `select exists (select 1 from app.team_chat_messages where chat_id = $1 and file->>'id' = $2)`,
			in.ChatID, in.FileID).Scan(&used); err != nil || used {
			return err
		}
		return m.d.Storage.Delete(ctx, fileKey(in.ChatID, in.FileID))
	})
}

// GET /admin/v1/team-chat/chats/{id}/files/{fileID}?download=1
func (m *Module) openFile(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	c, err := m.chat(ctx, auth.MustFrom(ctx).AccountID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	var f File
	err = m.d.DB.QueryRow(ctx, `select file from app.team_chat_messages where chat_id = $1 and file->>'id' = $2 limit 1`,
		c.ID, chi.URLParam(r, "fileID")).Scan(&f)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return files.ServeObject(w, r, m.d.Storage, fileKey(c.ID, f.ID), f.MIME, f.Name)
}

// changeOwn runs fn on one of the caller's own messages that isn't deleted.
func (m *Module) changeOwn(r *http.Request, fn func(ctx context.Context, tx pgx.Tx, msg Message) error) (Message, error) {
	ctx, me := r.Context(), auth.MustFrom(r.Context()).AccountID
	id, err := strconv.ParseInt(chi.URLParam(r, "messageID"), 10, 64)
	if err != nil {
		return Message{}, httpx.ErrNotFound
	}
	c, err := m.chat(ctx, me, chi.URLParam(r, "id"))
	if err != nil {
		return Message{}, err
	}
	var out Message
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if err := lockChat(ctx, tx, c.ID, me); err != nil {
			return err
		}
		msg, err := message(ctx, tx, c.ID, id)
		if err != nil {
			return err
		}
		if msg.Event != nil || msg.Deleted {
			return httpx.ErrNotFound
		}
		if msg.SenderID != me {
			return httpx.ErrForbidden
		}
		if err := fn(ctx, tx, msg); err != nil {
			return err
		}
		if out, err = message(ctx, tx, c.ID, id); err != nil {
			return err
		}
		return announce(ctx, tx, notice{ChatID: c.ID})
	})
	return out, err
}

// PATCH /admin/v1/team-chat/chats/{id}/messages/{messageID} {body}
func (m *Module) editMessage(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Body string `json:"body"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	msg, err := m.changeOwn(r, func(ctx context.Context, tx pgx.Tx, msg Message) error {
		body, err := cleanBody(in.Body, msg.File != nil)
		if err != nil || body == msg.Body {
			return err
		}
		_, err = tx.Exec(ctx, `update app.team_chat_messages set body = $2, edited_at = now() where id = $1`, msg.ID, body)
		return err
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, msg)
}

// DELETE /admin/v1/team-chat/chats/{id}/messages/{messageID}: the text and file go; "deleted" stays in its place.
func (m *Module) deleteMessage(w http.ResponseWriter, r *http.Request) error {
	msg, err := m.changeOwn(r, func(ctx context.Context, tx pgx.Tx, msg Message) error {
		if _, err := tx.Exec(ctx, `update app.team_chat_messages set body = '', file = null, reply_to = null, deleted_at = now() where id = $1`, msg.ID); err != nil {
			return err
		}
		if msg.File == nil {
			return nil
		}
		return jobs.EnqueueTx(ctx, tx, jobs.KindTeamChatFileDelete, fileJob{ChatID: msg.ChatID, FileID: msg.File.ID})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, msg)
}

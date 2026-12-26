package social

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// refused says a reply can't go, with a code the dashboard has words for.
func refused(code string) error {
	return httpx.NewError(http.StatusConflict, "reply_"+code, "This reply can’t be sent.")
}

// POST /admin/v1/social/threads/{id}/messages: words (JSON {body, clientMessageId}) or one file (multipart file,
// clientMessageId). The reply is written down first, then sent once: pressing again with the same number answers with the
// first one. status says what happened: sent; failed (it did not go, and problem says why); unknown (Meta didn't answer:
// it may have gone, so nothing is sent again by itself).
func (m *Module) send(w http.ResponseWriter, r *http.Request) error {
	c, err := m.openChat(r)
	if err != nil {
		return err
	}
	ctx, me := r.Context(), callerFrom(r.Context()).actual.AccountID
	var clientID string
	x := outgoing{Page: c.PageID, Person: c.PersonID}
	atts := []attachment{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if clientID, x.File, x.FileMIME, atts, err = readFile(w, r, c.Channel); err != nil {
			return err
		}
		x.FileName = "eduline" + kept[x.FileMIME] // Meta takes only Latin letters in names
	} else {
		var in struct {
			Body            string `json:"body"`
			ClientMessageID string `json:"clientMessageId"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
		clientID, x.Text = in.ClientMessageID, strings.TrimSpace(tidy(in.Body))
	}
	if !validClientID(clientID) {
		return httpx.BadRequest("clientMessageId is required: letters, digits, - and _")
	}
	state := c.reply(me, time.Now())
	size := utf8.RuneCountInString(x.Text)
	if state.InBytes {
		size = len(x.Text)
	}
	if x.File == nil && (size == 0 || size > state.MaxText) {
		return httpx.NewError(http.StatusBadRequest, "too_long", "The message is empty or too long.").With("max", state.MaxText)
	}

	known, err := m.byClientID(ctx, c.ID, clientID)
	if err != nil {
		return err
	}
	if known != nil {
		return httpx.OK(w, known)
	}
	if !state.Can {
		return refused(state.Why)
	}
	if x.Token, _, err = m.token(ctx, c.PageRow); err != nil {
		return refused("page")
	}
	x.Late = state.Late
	if x.File != nil {
		if err := m.d.Storage.Put(ctx, atts[0].key(c.ID), bytes.NewReader(x.File), int64(len(x.File)), x.FileMIME); err != nil {
			slog.WarnContext(ctx, "social: file not stored", "err", err)
			return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "")
		}
	}

	var id int64
	now := time.Now()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `insert into app.social_messages (thread_id, from_person, origin, sender_id, client_id, body, attachments, status, sent_at)
			values ($1, false, 'dashboard', $2, $3, $4, $5, 'sending', $6) on conflict (thread_id, client_id) do nothing returning id`,
			c.ID, me, clientID, x.Text, atts, now).Scan(&id)
		if err != nil {
			return err
		}
		return audit.Log(ctx, tx, me, "social.send", target(c.ID), map[string]any{"file": x.File != nil}) // who and to whom, not the words
	})
	if db.IsNoRows(err) { // pressed twice at once: the other one sends it
		if len(atts) > 0 {
			_ = m.d.Storage.Delete(ctx, atts[0].key(c.ID))
		}
		if known, err = m.byClientID(ctx, c.ID, clientID); err != nil {
			return err
		}
		return httpx.OK(w, known)
	}
	if err != nil {
		return err
	}

	// From here the browser may go away: what happened is written down all the same.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	mid, sendErr := m.graph.send(ctx, x)
	status, problem := outcome(sendErr)
	if sendErr != nil {
		slog.WarnContext(ctx, "social: reply not sent", "thread", c.ID, "status", status, "err", sendErr)
	}
	if problem == "page" {
		if _, err := m.d.DB.Exec(ctx, `update app.social_pages set status = 'expired', checked_at = now() where id = $1 and status <> 'off'`, c.PageRow); err != nil {
			return err
		}
	}
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		if mid != "" { // Meta told us about it before this line was written
			if _, err := tx.Exec(ctx, `delete from app.social_messages where mid = $1 and id <> $2`, mid, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update app.social_messages set mid = nullif($2, ''), status = $3, problem = $4 where id = $1 and status = 'sending'`, id, mid, status, problem); err != nil {
			return err
		}
		if status != "sent" {
			return nil
		}
		return touchThread(ctx, tx, c.ID, preview(x.Text, atts), false, now)
	})
	if err != nil {
		return err
	}
	out, err := m.byClientID(ctx, c.ID, clientID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, out)
}

func (m *Module) byClientID(ctx context.Context, thread int64, clientID string) (*messageOut, error) {
	rows, err := m.d.DB.Query(ctx, `select `+messageCols+messageFrom+`where m.thread_id = $1 and m.client_id = $2`, thread, clientID)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanMessage)
	if db.IsNoRows(err) {
		return nil, nil
	}
	return &x, err
}

// outcome: what to tell the person. The numbers are from Meta's list of messaging errors.
func outcome(err error) (status, problem string) {
	if err == nil {
		return "sent", ""
	}
	var no *graphError
	if !errors.As(err, &no) {
		return "unknown", "no_answer"
	}
	switch {
	case no.tokenGone():
		return "failed", "page"
	case no.Subcode == 2534022 || no.Subcode == 2018278 || no.Subcode == 2018065:
		return "failed", "window"
	case no.Subcode == 2018300 || no.Subcode == 2534037:
		return "failed", "other_app" // Bitrix24 or the page's inbox holds the chat
	case no.Code == 551 || no.Subcode == 1545041 || no.Subcode == 2018108:
		return "failed", "unavailable" // blocked us, or left
	case no.Code == 4 || no.Code == 613:
		return "failed", "busy"
	}
	return "failed", "refused"
}

func readFile(w http.ResponseWriter, r *http.Request, channel string) (clientID string, b []byte, mime string, atts []attachment, err error) {
	tooLarge := httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "")
	r.Body = http.MaxBytesReader(w, r.Body, maxFileOut+(64<<10))
	if err := r.ParseMultipartForm(1 << 20); err != nil { //nolint:gosec // G120: the body is capped by MaxBytesReader above
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			return "", nil, "", nil, tooLarge
		}
		return "", nil, "", nil, httpx.BadRequest("expected a multipart file")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f, head, err := r.FormFile("file")
	if err != nil {
		return "", nil, "", nil, httpx.BadRequest("file is required")
	}
	defer f.Close()
	if b, err = io.ReadAll(f); err != nil {
		return "", nil, "", nil, err
	}
	mime, ext, problem := outFile(channel, b)
	switch problem {
	case "file_too_large":
		return "", nil, "", nil, tooLarge
	case "file_type":
		return "", nil, "", nil, httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_file", "")
	}
	name := fileName(head.Filename)
	if !strings.HasSuffix(strings.ToLower(name), ext) && !(ext == ".jpg" && strings.HasSuffix(strings.ToLower(name), ".jpeg")) {
		name += ext
	}
	kind := "file"
	if strings.HasPrefix(mime, "image/") {
		kind = "image"
	}
	return r.FormValue("clientMessageId"), b, mime, []attachment{{ID: uuid.NewString(), Kind: kind, Name: name, MIME: mime, Size: len(b), State: "ready"}}, nil
}

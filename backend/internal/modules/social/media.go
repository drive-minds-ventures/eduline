package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

const (
	maxFileIn  = 25 << 20 // Meta's own limit for a message
	maxFileOut = 10 << 20 // as in the app's chat
	maxImageIG = 8 << 20  // Instagram takes no larger picture
)

// kept: what we store of what people send, by what the file really is, not by its name. Nothing a browser could run.
var kept = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "application/pdf": ".pdf",
	"video/mp4": ".mp4", "video/webm": ".webm", "audio/mpeg": ".mp3", "audio/mp4": ".m4a", "audio/wave": ".wav", "application/ogg": ".ogg", "audio/aac": ".aac",
}

// office files are all zip inside: these are told apart by the name.
var office = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

func kindOfFile(b []byte, name, said string) (mime, ext string) {
	mime, _, _ = strings.Cut(http.DetectContentType(b), ";")
	if mime == "application/zip" {
		ext = strings.ToLower(path.Ext(name))
		return office[ext], ext
	}
	said, _, _ = strings.Cut(said, ";")
	if (mime == "video/mp4" && strings.HasPrefix(said, "audio/")) || (mime == "application/octet-stream" && (said == "audio/aac" || said == "audio/mpeg")) {
		mime = said // a voice message; the first bytes don't say
		if mime != "audio/aac" && mime != "audio/mpeg" {
			mime = "audio/mp4"
		}
	}
	return mime, kept[mime]
}

func fileName(s string) string {
	s = path.Base(strings.ReplaceAll(tidy(s), "\\", "/"))
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > 100 {
		s = string(r[len(r)-100:])
	}
	if s == "" || s == "." || s == ".." || s == "/" {
		return "file"
	}
	return s
}

// nameInAddress is the file's name in Meta's address for it, when it has one.
func nameInAddress(address string) string {
	address, _, _ = strings.Cut(address, "?")
	return fileName(address)
}

// mediaJob copies a message's files to our storage: Meta's addresses stop working after a while.
func (m *Module) mediaJob(ctx context.Context, payload json.RawMessage) error {
	return m.copyFiles(ctx, payload, false)
}

// mediaGiveUp: Meta didn't give the file in any of the tries.
func (m *Module) mediaGiveUp(ctx context.Context, payload json.RawMessage, _ error) error {
	return m.copyFiles(ctx, payload, true)
}

func (m *Module) copyFiles(ctx context.Context, payload json.RawMessage, giveUp bool) error {
	var in struct {
		MessageID int64 `json:"messageId"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	var thread int64
	var atts []attachment
	err := m.d.DB.QueryRow(ctx, `select thread_id, attachments from app.social_messages where id = $1 and not deleted`, in.MessageID).Scan(&thread, &atts)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	done := map[string]attachment{}
	for _, a := range atts {
		if a.State != "pending" {
			continue
		}
		if giveUp {
			a.State, a.URL = "lost", ""
			done[a.ID] = a
			continue
		}
		b, said, err := m.graph.fetch(ctx, a.URL)
		if err != nil && !errors.Is(err, errRefusedFile) {
			errs = append(errs, err)
			continue
		}
		name := nameInAddress(a.URL)
		mime, ext := "", ""
		if err == nil {
			mime, ext = kindOfFile(b, name, said)
		}
		a.URL, a.Name = "", name
		if mime == "" || ext == "" {
			a.State = "refused"
			done[a.ID] = a
			continue
		}
		if err := m.d.Storage.Put(ctx, a.key(thread), bytes.NewReader(b), int64(len(b)), mime); err != nil {
			errs = append(errs, err)
			continue
		}
		if !strings.EqualFold(path.Ext(name), ext) {
			a.Name = strings.TrimSuffix(name, path.Ext(name)) + ext
		}
		a.State, a.MIME, a.Size = "ready", mime, len(b)
		done[a.ID] = a
	}
	if len(done) > 0 {
		err := pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
			var now []attachment
			err := tx.QueryRow(ctx, `select attachments from app.social_messages where id = $1 for update`, in.MessageID).Scan(&now)
			if err != nil && !db.IsNoRows(err) {
				return err
			}
			for i, a := range now {
				if x, ok := done[a.ID]; ok {
					now[i] = x
					delete(done, a.ID)
				}
			}
			// The person took the message back meanwhile: their file goes again.
			for _, x := range done {
				if err := dropFiles(ctx, tx, thread, []attachment{x}); err != nil {
					return err
				}
			}
			if now == nil {
				return nil
			}
			_, err = tx.Exec(ctx, `update app.social_messages set attachments = $2 where id = $1`, in.MessageID, now)
			return err
		})
		if err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}

// outFile checks a file staff want to send, by what it is and what the channel takes.
func outFile(channel string, b []byte) (mime, ext, problem string) {
	mime, ext = kindOfFile(b, "", "")
	if !slices.Contains([]string{"image/jpeg", "image/png", "image/gif", "application/pdf"}, mime) {
		return "", "", "file_type"
	}
	if len(b) > maxFileOut || (channel == instagram && mime != "application/pdf" && len(b) > maxImageIG) {
		return "", "", "file_too_large"
	}
	return mime, ext, ""
}

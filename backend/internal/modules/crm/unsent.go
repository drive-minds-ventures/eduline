package crm

// Changes saved here that Bitrix24 doesn't have yet, or refused (internal/crmsync/save.go). The card shows its own;
// GET /unsent is the dashboard's banner with what was refused.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

// Unsent is one change to a record that is saved here before Bitrix24 has it: fields or a timeline comment.
type Unsent struct {
	EntityTypeID int
	ItemID       int64
	ContactID    int64 // the student, 0 = none
	Fields       map[string]any
	Comment      string
	AccountID    string
	Via          string // person | webhook
	Action       string
	Log          LogData // for the log, if Bitrix24 refuses
	// IfStage: save only while the record is still at this stage (robots stop when their record leaves the stage);
	// ErrLeftStage otherwise.
	IfStage string
}

// ErrLeftStage: the record left the stage the change was meant for, so nothing was saved.
var ErrLeftStage = errors.New("crm: the record has left the stage")

// UnsentChange is how the dashboard shows one.
type UnsentChange struct {
	ID           int64     `json:"id"`
	EntityTypeID int       `json:"entityTypeId"`
	ItemID       int64     `json:"itemId"`
	Title        string    `json:"title"`
	Status       string    `json:"status"` // waiting | refused
	Error        string    `json:"error"`
	At           time.Time `json:"at"`
	By           string    `json:"by"`
	Changes      []Change  `json:"changes"`
	Comment      string    `json:"comment"`
	// Theirs: fields someone changed in Bitrix24 while this change waited, with Bitrix24's values (crmsync/conflicts.go).
	// Sending again keeps ours over them; dropping takes Bitrix24's.
	Theirs map[string]any `json:"theirs,omitempty"`

	account, via string
	bitrixUser   *int64
}

func (m *Module) unsentWhere(ctx context.Context, where string, args ...any) ([]UnsentChange, error) {
	rows, err := m.d.DB.Query(ctx, `select u.id, u.entity_type_id, u.item_id, u.status, u.error, u.created_at, coalesce(s.display_name, ''),
			u.comment, u.log, coalesce(u.account_id::text, ''), u.via, s.bitrix_user_id, u.theirs
		from app.crm_unsent u left join app.staff_members s on s.account_id = u.account_id where `+where+` order by u.id desc limit 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnsentChange{}
	for rows.Next() {
		var c UnsentChange
		var log []byte
		if err := rows.Scan(&c.ID, &c.EntityTypeID, &c.ItemID, &c.Status, &c.Error, &c.At, &c.By, &c.Comment, &log, &c.account, &c.via, &c.bitrixUser, &c.Theirs); err != nil {
			return nil, err
		}
		var d LogData
		if err := json.Unmarshal(log, &d); err != nil {
			return nil, err
		}
		c.Title, c.Changes = d.Title, d.Changes
		if c.Changes == nil || c.Comment != "" {
			c.Changes = []Change{}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// addUnsent puts a record's unsent changes on its card, and the notes that wait among its comments.
func (m *Module) addUnsent(ctx context.Context, portal *Portal, p Persona, rec *Record) error {
	student := int64(-1)
	if rec.Contact != nil {
		student = rec.Contact.ID
	}
	list, err := m.unsentWhere(ctx, `(u.entity_type_id = $1 and u.item_id = $2) or (u.entity_type_id = 3 and u.item_id = $3)`, rec.EntityTypeID, rec.ID, student)
	if err != nil {
		return err
	}
	hidden, contactHidden := HiddenFor(portal, p, rec.EntityTypeID), HiddenFor(portal, p, 3)
	notes := []comment{} // never nil: the card reads a list
	for i, c := range list {
		list[i].Changes = slices.DeleteFunc(c.Changes, func(x Change) bool {
			code, ofContact := strings.CutPrefix(x.Code, "CONTACT.")
			return (ofContact && contactHidden[code]) || (!ofContact && hidden[code])
		})
		h := hidden
		if c.EntityTypeID == 3 {
			h = contactHidden
		}
		maps.DeleteFunc(list[i].Theirs, func(code string, _ any) bool { return h[code] })
		if c.Comment != "" && c.Status == "waiting" {
			n := comment{ID: -c.ID, At: c.At.UTC().Format(time.RFC3339), Text: c.Comment}
			if c.via == "person" {
				n.AuthorID = c.bitrixUser
			}
			notes = append(notes, n)
		}
	}
	rec.Unsent, rec.Comments = list, append(notes, rec.Comments...)
	return nil
}

// GET /admin/v1/crm/unsent: the changes Bitrix24 refused: the person's own, and everyone's for an admin.
func (m *Module) refusedChanges(w http.ResponseWriter, r *http.Request) error {
	a := actualFrom(r.Context())
	list, err := m.unsentWhere(r.Context(), `u.status = 'refused' and ($1::bool or u.account_id::text = $2)`, a.IsAdmin(), a.AccountID)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].Theirs = nil // the bar names the records; the card shows the values, hidden fields left out
	}
	return httpx.OK(w, map[string]any{"refused": list})
}

// refusedChange is the refused change in the URL, if the person may decide about it: they made it, they are an admin,
// or they may change the record.
func (m *Module) refusedChange(r *http.Request) (UnsentChange, error) {
	ctx := r.Context()
	id, err := strconv.ParseInt(chi.URLParam(r, "changeID"), 10, 64)
	if err != nil {
		return UnsentChange{}, httpx.BadRequest("changeID must be a number")
	}
	list, err := m.unsentWhere(ctx, `u.id = $1 and u.status = 'refused'`, id)
	if err != nil {
		return UnsentChange{}, err
	}
	if len(list) == 0 {
		return UnsentChange{}, httpx.ErrNotFound
	}
	c, a := list[0], actualFrom(ctx)
	if a.IsAdmin() || c.account == a.AccountID {
		return c, nil
	}
	if c.EntityTypeID != 3 {
		_, ref, err := m.pageItem(ctx, c.EntityTypeID, c.ItemID)
		if err != nil {
			return c, err
		}
		if CanEdit(personaFrom(ctx), ref) {
			return c, nil
		}
	}
	return c, errCantEdit
}

// POST /admin/v1/crm/unsent/{changeID}/retry: send a refused change again.
func (m *Module) retryUnsent(w http.ResponseWriter, r *http.Request) error {
	c, err := m.refusedChange(r)
	if err != nil {
		return err
	}
	if err := m.copy.Resend(r.Context(), c.ID); err != nil {
		return err
	}
	m.Bump(c.EntityTypeID)
	return httpx.OK(w, map[string]bool{"ok": true})
}

// DELETE /admin/v1/crm/unsent/{changeID}: give up a refused change. Bitrix24's value stays.
func (m *Module) dropUnsent(w http.ResponseWriter, r *http.Request) error {
	c, err := m.refusedChange(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, m.d.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from app.crm_unsent where id = $1 and status = 'refused'`, c.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return m.logTx(ctx, tx, "unsent.drop", c.EntityTypeID, c.ItemID, LogData{Title: c.Title, Changes: c.Changes})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]bool{"ok": true})
}

// logTx is logAction inside the transaction that makes the change.
func (m *Module) logTx(ctx context.Context, tx pgx.Tx, action string, et int, id int64, d LogData) error {
	if v := personaFrom(ctx).ViewAs; v != nil {
		d.ViewAs = v.Label
	}
	return audit.Log(ctx, tx, actualFrom(ctx).AccountID, action, RecordTarget(et, id), d)
}

// unsentHealth is for Admin → Health.
func (m *Module) unsentHealth(ctx context.Context) (ok *bool, detail string, err error) {
	var waiting, refused int
	var oldest *time.Time
	var last *string
	err = m.d.DB.QueryRow(ctx, `select count(*) filter (where status = 'waiting'), count(*) filter (where status = 'refused'),
		min(created_at) filter (where status = 'waiting'), max(error) filter (where status = 'waiting' and error <> '')
		from app.crm_unsent`).Scan(&waiting, &refused, &oldest, &last)
	if err != nil {
		return nil, "", err
	}
	mode := m.d.Config.CRMSaveFirst
	if mode == "" && waiting+refused == 0 {
		return nil, "CRM_SAVE_FIRST is off: a save waits for Bitrix24", nil
	}
	detail = fmt.Sprintf("CRM_SAVE_FIRST=%s, %d changes waiting, %d refused", mode, waiting, refused)
	if oldest != nil {
		detail += ", the oldest from " + oldest.UTC().Format("2006-01-02 15:04:05") + " UTC"
	}
	if last != nil {
		detail += " · " + *last
	}
	return tri(refused == 0 && (oldest == nil || time.Since(*oldest) < 10*time.Minute)), detail, nil
}

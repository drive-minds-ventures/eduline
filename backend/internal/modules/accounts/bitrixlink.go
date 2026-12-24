package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
)

// Ported from the former Supabase edge function `bitrix-link`.
// Find the contact by the e-mail the student proved with a code; create one if none. A contact that only shares the
// phone number, or an e-mail nobody proved, may be someone else's: the account waits (status pending, match_contact_id)
// until staff say who it is (staff.relinkStudent). Then reuse the open deal (or an existing WON deal)
// in each target program's pipeline or create one at its first stage. Never moves a stage (stage moves fire robots).
// TODO(Myangaa): per the task list, create contact+deal only *after a package is picked*; today it runs on profile save.

type LinkResult struct {
	Status    string `json:"status"` // matched | created | pending (staff must confirm) | skipped | error
	ContactID int64  `json:"contactId,omitempty"`
	DealID    int64  `json:"dealId,omitempty"`
}

func (m *Module) LinkBitrix(ctx context.Context, accountID string) (LinkResult, error) {
	return m.LinkBitrixGroup(ctx, accountID, "")
}

type targetProgram struct {
	group  string
	dealID *int64
}

func (m *Module) LinkBitrixGroup(ctx context.Context, accountID, targetGroup string) (LinkResult, error) {
	conn, err := m.d.DB.Acquire(ctx)
	if err != nil {
		return LinkResult{}, err
	}
	defer conn.Release()

	// Serialize all link work for a student on one pooled connection so concurrent jobs never create two contacts
	// and never require a second connection from the pool.
	if _, err := conn.Exec(ctx, `select pg_advisory_lock(hashtext('bitrix-link'), hashtext($1))`, accountID); err != nil {
		return LinkResult{}, err
	}
	defer func() {
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(bg, `select pg_advisory_unlock(hashtext('bitrix-link'), hashtext($1))`, accountID); err != nil {
			_ = conn.Conn().Close(bg)
		}
	}()

	var (
		email, phone, groupID              *string
		first, last, applyFrom, prevStatus string
		contactID                          *int64
		proven, refused                    bool
	)
	err = conn.QueryRow(ctx, `
		select a.email, a.phone, s.first_name, s.last_name, s.group_id, s.apply_from, s.bitrix_contact_id, s.bitrix_status,
		       a.email_verified_at is not null, s.match_refused_at is not null
		from app.accounts a join app.students s on s.account_id = a.id
		where a.id = $1 and a.deleted_at is null`, accountID).
		Scan(&email, &phone, &first, &last, &groupID, &applyFrom, &contactID, &prevStatus, &proven, &refused)
	if db.IsNoRows(err) {
		return LinkResult{}, nil
	}
	if err != nil {
		return LinkResult{}, err
	}

	if !m.d.Bitrix.WriteEnabled() {
		_, err := conn.Exec(ctx, `
			update app.students set bitrix_status = 'skipped'
			where account_id = $1 and (bitrix_contact_id is null or bitrix_status = 'pending')`, accountID)
		return LinkResult{Status: "skipped"}, err
	}

	targets, err := loadTargetPrograms(ctx, conn, accountID, strings.TrimSpace(targetGroup), groupID)
	if err != nil {
		return LinkResult{}, err
	}

	l := m.linker(ctx, accountID, deref(email))
	res := LinkResult{Status: "matched"}
	if prevStatus == "created" {
		res.Status = "created"
	}
	if contactID != nil {
		res.ContactID = *contactID
	} else {
		cID, status, cErr := ensureContact(ctx, l, linkInput{
			email: deref(email), phone: deref(phone), first: first, last: last, emailProven: proven, isNew: refused,
		})
		if cErr != nil {
			return m.recordLinkError(ctx, conn, accountID, "", cErr)
		}
		if status == "pending" {
			return m.awaitStaff(ctx, conn, accountID, strings.TrimSpace(last+" "+first), cID)
		}
		res.ContactID, res.Status = cID, status
		if _, err := conn.Exec(ctx, `
			update app.students set bitrix_contact_id = $2, bitrix_status = $3,
			  bitrix_error = null, bitrix_linked_at = now(), match_contact_id = null where account_id = $1`,
			accountID, res.ContactID, res.Status); err != nil {
			return m.recordLinkError(ctx, conn, accountID, "", err)
		}
	}

	if len(targets) == 0 {
		// No active program to link a deal for (e.g. withdrawn target or empty group): clear pending status cleanly.
		if _, err := conn.Exec(ctx, `
			update app.students set bitrix_status = $2, bitrix_error = null, bitrix_linked_at = now()
			where account_id = $1 and bitrix_status = 'pending'`, accountID, res.Status); err != nil {
			return m.recordLinkError(ctx, conn, accountID, "", err)
		}
		return res, nil
	}

	name := strings.TrimSpace(last + " " + first)
	for _, tgt := range targets {
		active, curApplyFrom, spExists, checkErr := checkProgramActive(ctx, conn, accountID, tgt.group)
		if checkErr != nil {
			return m.recordLinkError(ctx, conn, accountID, tgt.group, checkErr)
		}
		if spExists && !active {
			continue
		}
		if tgt.group == "higher" && curApplyFrom != "" {
			applyFrom = curApplyFrom
		}
		dealID, dErr := ensureDeal(ctx, l, res.ContactID, tgt.group, applyFrom, dealTitle(firstNonEmpty(name, deref(email)), deref(email)), tgt.dealID)
		if dErr != nil {
			return m.recordLinkError(ctx, conn, accountID, tgt.group, dErr)
		}
		primaryDeal, txErr := persistProgramDeal(ctx, conn, accountID, tgt.group, applyFrom, res.ContactID, dealID, res.Status)
		if txErr != nil {
			return m.recordLinkError(ctx, conn, accountID, tgt.group, txErr)
		}
		if primaryDeal != nil {
			res.DealID = *primaryDeal
		} else {
			res.DealID = 0
		}
	}
	return res, nil
}

// awaitStaff leaves the account unlinked and asks staff whether it is the person of this contact.
func (m *Module) awaitStaff(ctx context.Context, conn *pgxpool.Conn, accountID, name string, contact int64) (LinkResult, error) {
	tell := func(pgx.Tx) error { return nil }
	if m.staff != nil {
		tell = m.staff.PhoneMatch(ctx, accountID, name, contact)
	}
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update app.students set match_contact_id = $2, bitrix_status = 'pending', bitrix_error = null
			where account_id = $1 and bitrix_contact_id is null and match_refused_at is null`, accountID, contact)
		if err != nil || tag.RowsAffected() == 0 { // staff answered in the meantime
			return err
		}
		return tell(tx)
	})
	if err != nil {
		return m.recordLinkError(ctx, conn, accountID, "", err)
	}
	return LinkResult{Status: "pending"}, nil
}

func (m *Module) recordLinkError(ctx context.Context, conn *pgxpool.Conn, accountID, group string, err error) (LinkResult, error) {
	slog.ErrorContext(ctx, "bitrix link", "account", accountID, "group", group, "err", err)
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, _ = conn.Exec(bg, `update app.students set bitrix_status = 'error', bitrix_error = left($2, 500) where account_id = $1`,
		accountID, err.Error())
	return LinkResult{Status: "error"}, err
}

func loadTargetPrograms(ctx context.Context, conn *pgxpool.Conn, accountID, targetGroup string, fallbackGroup *string) ([]targetProgram, error) {
	if targetGroup != "" {
		var status string
		var dealID *int64
		err := conn.QueryRow(ctx, `
			select status, bitrix_deal_id from app.student_programs
			where student_id = $1 and group_id = $2`, accountID, targetGroup).Scan(&status, &dealID)
		if db.IsNoRows(err) {
			return []targetProgram{{group: targetGroup}}, nil
		}
		if err != nil {
			return nil, err
		}
		if status != "active" {
			return nil, nil
		}
		return []targetProgram{{group: targetGroup, dealID: dealID}}, nil
	}
	rows, err := conn.Query(ctx, `
		select group_id, bitrix_deal_id from app.student_programs
		where student_id = $1 and status = 'active'
		order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc`, accountID)
	if err != nil {
		return nil, err
	}
	var out []targetProgram
	for rows.Next() {
		var t targetProgram
		if err := rows.Scan(&t.group, &t.dealID); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 && fallbackGroup != nil && *fallbackGroup != "" {
		out = append(out, targetProgram{group: *fallbackGroup})
	}
	return out, nil
}

func checkProgramActive(ctx context.Context, conn *pgxpool.Conn, accountID, group string) (active bool, applyFrom string, spExists bool, err error) {
	err = conn.QueryRow(ctx, `select apply_from from app.students where account_id = $1`, accountID).Scan(&applyFrom)
	if err != nil {
		return false, "", false, err
	}
	var status string
	spErr := conn.QueryRow(ctx, `select status from app.student_programs where student_id = $1 and group_id = $2`, accountID, group).Scan(&status)
	if db.IsNoRows(spErr) {
		return true, applyFrom, false, nil
	}
	if spErr != nil {
		return false, "", false, spErr
	}
	return status == "active", applyFrom, true, nil
}

func persistProgramDeal(ctx context.Context, conn *pgxpool.Conn, accountID, group, applyFrom string, contactID, dealID int64, status string) (*int64, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var curApplyFrom string
	if err := tx.QueryRow(ctx, `select apply_from from app.students where account_id = $1 for update`, accountID).Scan(&curApplyFrom); err != nil {
		return nil, err
	}
	var spStatus string
	spErr := tx.QueryRow(ctx, `select status from app.student_programs where student_id = $1 and group_id = $2`, accountID, group).Scan(&spStatus)
	if spErr != nil && !db.IsNoRows(spErr) {
		return nil, spErr
	}
	if (spErr == nil && spStatus != "active") || (group == "higher" && curApplyFrom != applyFrom) {
		if _, err := tx.Exec(ctx, `
			update app.students set bitrix_contact_id = $2, bitrix_status = $3,
			  bitrix_error = null, bitrix_linked_at = now() where account_id = $1`,
			accountID, contactID, status); err != nil {
			return nil, err
		}
		var curPrimary *int64
		_ = tx.QueryRow(ctx, `select bitrix_deal_id from app.students where account_id = $1`, accountID).Scan(&curPrimary)
		return curPrimary, tx.Commit(ctx)
	}
	if spErr == nil {
		if _, err := tx.Exec(ctx, `
			update app.student_programs set bitrix_deal_id = $3, updated_at = now()
			where student_id = $1 and group_id = $2`, accountID, group, dealID); err != nil {
			return nil, err
		}
	}
	var primaryGroup string
	var primaryDeal *int64
	if err := tx.QueryRow(ctx, `
		select group_id, bitrix_deal_id from app.student_programs
		where student_id = $1 and status = 'active'
		order by case when group_id in ('language', 'higher') then 0 else 1 end, enrolled_at asc
		limit 1`, accountID).Scan(&primaryGroup, &primaryDeal); err != nil && !db.IsNoRows(err) {
		return nil, err
	} else if db.IsNoRows(err) {
		primaryGroup = group
		d := dealID
		primaryDeal = &d
	}
	if _, err := tx.Exec(ctx, `
		update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3,
		  group_id = coalesce(nullif($5, ''), group_id), bitrix_status = $4,
		  bitrix_error = null, bitrix_linked_at = now() where account_id = $1`,
		accountID, contactID, primaryDeal, status, primaryGroup); err != nil {
		return nil, err
	}
	return primaryDeal, tx.Commit(ctx)
}

type linkInput struct {
	email, phone, first, last string
	emailProven               bool // with a code
	isNew                     bool // staff said they are nobody we have: a phone match is not them
}

// OwnCRM is our copy of the CRM when it makes a new student's contact and deal itself (crmsync.Sync): saved here first
// under our own number, sent to Bitrix24 after (step 2 of "Running Eduline without Bitrix24").
type OwnCRM interface {
	// OwnsSignUp: a student signing up with this e-mail gets their contact and deal made here (CRM_OWN_IDS).
	OwnsSignUp(ctx context.Context, email string) bool
	Create(ctx context.Context, et int, fields, find map[string]any, c crm.Unsent, log func(tx pgx.Tx, id int64) error) (int64, error)
	// LiveReader asks Bitrix24 itself, with our own numbers translated.
	LiveReader() crm.Reader
}

// linker is where sign-up linking looks for the student and makes what is new.
type linker struct {
	copy CRM // our copy where it knows, else Bitrix24 (bitrix.Client with no copy)
	live CRM // Bitrix24 itself, for what the copy can't know; nil when copy is Bitrix24 already
	// own makes new records here first. Bitrix24 is then only asked, never needed: when it can't answer, the student
	// is made here anyway and staff merge a duplicate.
	own       OwnCRM
	accountID string
}

func (m *Module) linker(ctx context.Context, accountID, email string) linker {
	l := linker{copy: m.crm, accountID: accountID}
	if CRM(m.d.Bitrix) != m.crm {
		l.live = m.d.Bitrix
	}
	if o, ok := m.crm.(OwnCRM); ok && o.OwnsSignUp(ctx, email) {
		l.own, l.live = o, o.LiveReader()
	}
	return l
}

// ask runs a lookup in our copy, then in Bitrix24 if the copy found nothing. Saving here first, a Bitrix24 that
// can't answer is logged and passed over.
func (l linker) ask(ctx context.Context, what string, find func(CRM) (int64, error)) (int64, error) {
	id, err := find(l.copy)
	if err != nil || id != 0 || l.live == nil {
		return id, err
	}
	id, err = find(l.live)
	if err != nil && l.own != nil {
		slog.WarnContext(ctx, "sign-up linking: Bitrix24 not asked, made here", "account", l.accountID, "what", what, "err", err)
		return 0, nil
	}
	return id, err
}

func (l linker) create(ctx context.Context, et int, fields, find map[string]any, contactID int64) (int64, error) {
	action := map[int]string{3: "student.crm_contact.create", 2: "student.crm_deal.create"}[et]
	title, _ := fields["title"].(string)
	if et == 3 {
		last, _ := fields["LAST_NAME"].(string)
		title = strings.TrimSpace(last + " " + fmt.Sprint(fields["NAME"]))
	}
	c := crm.Unsent{ContactID: contactID, Via: "webhook", Action: action, Log: crm.LogData{Title: title, Via: "webhook"}}
	return l.own.Create(ctx, et, fields, find, c, func(tx pgx.Tx, id int64) error {
		return audit.Log(ctx, tx, "", action, "student:"+l.accountID, map[string]any{"entityTypeId": et, "id": id})
	})
}

// ensureContact finds the student's contact by their proven e-mail, in our copy first. One that only has their phone (or
// an e-mail they didn't prove) comes back with status "pending": it is for staff to confirm. With none it makes one. The copy only holds contacts
// with a deal outside the Customer Center, so a number it doesn't know is asked of Bitrix24 before a contact is made:
// people who only called or wrote are contacts there too.
func ensureContact(ctx context.Context, l linker, in linkInput) (int64, string, error) {
	type search struct {
		typ    string
		values []string
		status string
	}
	phone, email := search{"PHONE", phoneVariants(in.phone), "pending"}, search{"EMAIL", []string{in.email}, "pending"}
	searches := []search{phone, email}
	if in.emailProven {
		email.status = "matched"
		searches = []search{email, phone}
	}
	for _, by := range searches { // each in our copy, then in Bitrix24
		if by.values[0] == "" || in.isNew && by.status == "pending" {
			continue
		}
		contactID, err := l.ask(ctx, "contact", func(c CRM) (int64, error) { return findContact(ctx, c, by.typ, by.values) })
		if err != nil {
			return 0, "error", err
		}
		if contactID != 0 {
			return contactID, by.status, nil
		}
	}
	fields := map[string]any{
		"NAME":               firstNonEmpty(in.first, in.email, "Eduline app"),
		"OPENED":             "Y",
		"SOURCE_DESCRIPTION": "Eduline student app",
	}
	if in.last != "" {
		fields["LAST_NAME"] = in.last
	}
	if in.phone != "" {
		fields["PHONE"] = []map[string]string{{"VALUE": in.phone, "VALUE_TYPE": "MOBILE"}}
	}
	if in.email != "" {
		fields["EMAIL"] = []map[string]string{{"VALUE": in.email, "VALUE_TYPE": "HOME"}}
	}
	if l.own != nil {
		find := map[string]any{"NAME": fields["NAME"]}
		if in.last != "" {
			find["LAST_NAME"] = in.last
		}
		id, err := l.create(ctx, 3, multiAsAny(fields), find, 0)
		if err != nil {
			return 0, "error", err
		}
		return id, "created", nil
	}
	var id json64
	if err := l.copy.Call(ctx, "crm.contact.add", map[string]any{"fields": fields}, &id); err != nil {
		return 0, "error", err
	}
	return int64(id), "created", nil
}

// multiAsAny: our copy keeps fields as JSON gives them back ([]any of map[string]any), so a record made here reads
// the same as one read from Bitrix24.
func multiAsAny(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		if list, ok := v.([]map[string]string); ok {
			vals := make([]any, len(list))
			for i, x := range list {
				vals[i] = map[string]any{"VALUE": x["VALUE"], "VALUE_TYPE": x["VALUE_TYPE"]}
			}
			v = vals
		}
		out[k] = v
	}
	return out
}

// dealTitle names the deal a sign-up makes. A test account (@example.com, as crm's isTestStudent) gets the [ТЕСТ]
// prefix the dashboard and staff know test students by.
func dealTitle(label, email string) string {
	title := "Апп бүртгэл: " + label
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(email)), "@example.com") {
		return "[ТЕСТ] " + title
	}
	return title
}

// ensureDeal reuses the contact's open deal in the program's pipeline, or its WON one, or makes one. Our copy is read
// first; Bitrix24 is asked before a deal is made. A new deal is read back into the copy (or made here first).
func ensureDeal(ctx context.Context, l linker, contactID int64, group, applyFrom, title string, existingDealID *int64) (int64, error) {
	category := bitrix.DealPipeline(group, applyFrom)
	openDeal := func(c CRM) (int64, error) {
		var open struct {
			Items []struct {
				ID json64 `json:"id"`
			} `json:"items"`
		}
		err := c.Call(ctx, "crm.item.list", map[string]any{
			"entityTypeId": 2, "useOriginalUfNames": "Y",
			"filter": map[string]any{"contactId": contactID, "categoryId": category, "closed": "N"},
			"select": []string{"id"},
			"order":  map[string]string{"id": "desc"},
		}, &open)
		if err != nil || len(open.Items) == 0 {
			return 0, err
		}
		return int64(open.Items[0].ID), nil
	}
	// None in our copy: a deal staff made minutes ago may not be copied yet, so Bitrix24 is asked before one is made.
	id, err := l.ask(ctx, "deal", openDeal)
	if err != nil || id != 0 {
		return id, err
	}
	// Preserve an already-WON deal in the same contact+pipeline (CLOSED="Y" in Bitrix24) instead of duplicating it.
	if existingDealID != nil && *existingDealID > 0 {
		var got struct {
			Item struct {
				ID         json64 `json:"id"`
				ContactID  json64 `json:"contactId"`
				CategoryID json64 `json:"categoryId"`
				StageID    string `json:"stageId"`
			} `json:"item"`
		}
		err := l.copy.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": 2, "id": *existingDealID, "useOriginalUfNames": "Y"}, &got)
		if err != nil {
			var apiErr *bitrix.APIError
			if !errors.As(err, &apiErr) || (apiErr.Status != http.StatusNotFound && apiErr.Code != "NOT_FOUND") {
				return 0, err
			}
		} else if int64(got.Item.ContactID) == contactID && int64(got.Item.CategoryID) == int64(category) &&
			strings.HasSuffix(got.Item.StageID, ":WON") {
			return *existingDealID, nil
		}
	}
	fields := map[string]any{
		"title":             title,
		"categoryId":        category,
		"contactId":         contactID,
		"sourceDescription": "Eduline student app",
		"comments":          "Eduline оюутны аппаас бүртгүүлсэн.",
	}
	if l.own != nil {
		return l.create(ctx, 2, fields, map[string]any{"categoryId": category, "contactId": contactID, "title": title}, contactID)
	}
	var made struct {
		Item struct {
			ID json64 `json:"id"`
		} `json:"item"`
	}
	err = l.copy.Call(ctx, "crm.item.add", map[string]any{"entityTypeId": 2, "useOriginalUfNames": "Y", "fields": fields}, &made)
	return int64(made.Item.ID), err
}

func findContact(ctx context.Context, bx CRM, typ string, values []string) (int64, error) {
	// Bitrix returns [] when nothing matches and {"CONTACT":[ids]} otherwise.
	var raw json.RawMessage
	if err := bx.Call(ctx, "crm.duplicate.findbycomm", map[string]any{"entity_type": "CONTACT", "type": typ, "values": values}, &raw); err != nil {
		return 0, err
	}
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		return 0, nil
	}
	var obj struct{ CONTACT []json64 }
	if err := json.Unmarshal(raw, &obj); err != nil {
		return 0, err
	}
	var best int64
	for _, v := range obj.CONTACT {
		id := int64(v)
		// Several matches: oldest (lowest id); staff confirm the link.
		if id > 0 && (best == 0 || id < best) {
			best = id
		}
	}
	return best, nil
}

// "+97699112233" → international and local forms, since staff type either.
func phoneVariants(phone string) []string {
	local := strings.TrimPrefix(strings.TrimPrefix(phone, "+976"), "+82")
	out := []string{phone, local}
	if strings.HasPrefix(phone, "+82") {
		out = append(out, "0"+local)
	}
	return out
}

// json64 decodes Bitrix ids that arrive as either 123 or "123".
type json64 int64

func (j *json64) UnmarshalJSON(b []byte) error {
	n, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	*j = json64(n)
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

package crm

// What staff type or add on the card and Bitrix24 must not get (contract, Annex 3, 7б): passport, ARC card and bank
// scans, the numbers on them, bank account numbers, and the login and password of a school's site. bitrix/sensitive.go
// checks every call once more.
//
//   - Files: only the file fields on the list (apps/admin/shared/sensitive.ts FILES_TO_BITRIX, rules.json) go to
//     Bitrix24. A file added to any other file field is only kept here (app.crm_files, never marked sent).
//   - Bank account numbers ("financial" text fields: the deposit's and a refund's account) and any register, passport or
//     residence card number in a field of its own: as the logins below. The contact's own two number fields are never
//     in a change at all (secret_writes.go).
//   - Logins: a text field of the "credentials" group. The value is sealed in app.crm_secrets and Bitrix24 gets a note
//     in its place (loginNote), so its trigger "the login has arrived" still moves the record. The note is also what
//     our copy, the change log and the queue hold; the card and the lists open the sealed value for the people who may
//     see the field. The note names the record it was typed on, so an item a robot copies still finds it.
//
// A login typed in Bitrix24 itself is shown as it is; saving it on the card replaces it there with the note.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
)

var errNoLoginKey = httpx.NewError(http.StatusServiceUnavailable, "secrets_unavailable",
	"This can’t be saved safely right now, so it wasn’t saved. Tell the people who run the website (CRM_TOKEN_KEY is not set).")

// FileStaysHere: a file added to this file field is never sent to Bitrix24.
func FileStaysHere(et int, code string) bool {
	return !slices.Contains(rules.FilesToBitrix[strconv.Itoa(et)], code)
}

// loginField: a text field whose value stays here: a login or password, an identity or a bank account number.
func loginField(d *FieldDef, code string) bool {
	if d == nil {
		return bitrix.StaysHere(code) // not in this portal's field list: still not Bitrix24's
	}
	if d.Type != "string" && d.Type != "text" && d.Type != "integer" && d.Type != "double" {
		return bitrix.StaysHere(code) // files have their own rule; a date or a list says no number
	}
	return slices.Contains([]string{"credentials", "financial", "identity"}, SensitiveGroup(code, d.Label, d.Type))
}

var loginNoteRe = regexp.MustCompile(`^` + bitrix.KeptNote + ` \(№(\d+)\)$`)

// loginNote is what Bitrix24 gets in place of the login typed on this record.
func loginNote(id int64) string {
	return fmt.Sprintf(bitrix.KeptNote+" (№%d)", id)
}

// notedRecord: the record whose login this note stands for, 0 when v isn't a note.
func notedRecord(v any) int64 {
	if x := loginNoteRe.FindStringSubmatch(strings.TrimSpace(str(v))); x != nil {
		return num(x[1])
	}
	return 0
}

// takeLogins takes the logins out of a change: logins has them by field (nil = cleared), rest is the change with the
// note in their place. A note sent back as the value changes nothing: it is dropped, so nobody can point one record at
// another's login.
func (m *Module) takeLogins(p *Portal, et int, id int64, input map[string]any) (logins map[string][]byte, rest map[string]any, err error) {
	rest = input
	for _, code := range sortedKeys(input) {
		if !loginField(p.Fields[strconv.Itoa(et)][code], code) {
			continue
		}
		if logins == nil {
			logins, rest = map[string][]byte{}, maps.Clone(input)
		}
		v := strings.TrimSpace(jsString(input[code]))
		switch {
		case input[code] == nil || v == "":
			logins[code] = nil
		case notedRecord(v) != 0:
			delete(rest, code)
		default:
			sealed, err := sealLogin(m.d, et, id, code, v)
			if err != nil {
				return nil, nil, err
			}
			logins[code], rest[code] = sealed, loginNote(id)
		}
	}
	return logins, rest, nil
}

func sealLogin(d *deps.Deps, et int, id int64, code, v string) ([]byte, error) {
	box, err := SecretsBox(d.Config.CRMTokenKey)
	if err != nil {
		return nil, err
	}
	if box == nil {
		return nil, errNoLoginKey
	}
	plain, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return box.Seal(plain, SecretAD(et, id, code)), nil
}

// keepLogins saves what takeLogins took out.
func (m *Module) keepLogins(ctx context.Context, q execer, et int, id int64, logins map[string][]byte) error {
	for _, code := range sortedKeys(logins) {
		var err error
		if sealed := logins[code]; sealed == nil {
			_, err = q.Exec(ctx, `delete from app.crm_secrets where entity_type_id = $1 and id = $2 and field = $3`, et, id, code)
		} else {
			_, err = q.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed) values ($1, $2, $3, $4)
				on conflict (entity_type_id, id, field) do update set sealed = excluded.sealed, updated_at = now()`, et, id, code, sealed)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// noteLogins puts the note in place of a login typed in Bitrix24, in the fields a robot copies to a new item. One that
// can't be kept is left out of the copy.
func (m *Module) noteLogins(ctx context.Context, p *Portal, et int, id int64, fields map[string]any) {
	for _, code := range sortedKeys(fields) {
		if !loginField(p.Fields[strconv.Itoa(et)][code], code) || notedRecord(fields[code]) != 0 {
			continue
		}
		sealed, err := sealLogin(m.d, et, id, code, jsString(fields[code]))
		if err == nil {
			err = m.keepLogins(ctx, m.d.DB, et, id, map[string][]byte{code: sealed})
		}
		if err != nil {
			logWarn(ctx, "crm: a school login was left out of a copied item", err)
			delete(fields, code)
			continue
		}
		fields[code] = loginNote(id)
	}
}

// loginsOf is a record whose values are about to be shown to someone who may see them.
type loginsOf struct {
	id, contactID int64
	values        map[string]any
}

// showLogins opens the sealed logins in values, in place of their notes. A note that names another record only opens
// when that record is the same student's (a robot copied the item). One that can't be opened shows as empty.
func (m *Module) showLogins(ctx context.Context, p *Portal, et int, records []loginsOf) error {
	var codes []string
	for code, d := range p.Fields[strconv.Itoa(et)] {
		if loginField(d, code) {
			codes = append(codes, code)
		}
	}
	var ids []int64
	for _, r := range records {
		for _, code := range codes {
			if from := notedRecord(r.values[code]); from != 0 {
				ids = append(ids, from)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	type key struct {
		id   int64
		code string
	}
	type secret struct {
		contact int64
		sealed  []byte
	}
	kept := map[key]secret{}
	rows, err := m.d.DB.Query(ctx, `select s.id, s.field, s.sealed, coalesce(nullif(r.fields->>'contactId', '')::bigint, 0)
		from app.crm_secrets s left join app.crm_records r on r.entity_type_id = s.entity_type_id and r.id = s.id
		where s.entity_type_id = $1 and s.id = any($2) and s.field = any($3)`, et, ids, codes)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k key
		var s secret
		if err := rows.Scan(&k.id, &k.code, &s.sealed, &s.contact); err != nil {
			return err
		}
		kept[k] = s
	}
	if err := rows.Err(); err != nil {
		return err
	}
	box, err := m.secretsBox()
	if err != nil {
		return err
	}
	for _, r := range records {
		for _, code := range codes {
			from := notedRecord(r.values[code])
			if from == 0 {
				continue
			}
			r.values[code] = ""
			s, ok := kept[key{from, code}]
			if !ok || box == nil || (from != r.id && (s.contact == 0 || s.contact != r.contactID)) {
				continue
			}
			plain, err := box.Open(s.sealed, SecretAD(et, from, code))
			var v string
			if err == nil {
				err = json.Unmarshal(plain, &v)
			}
			if err != nil {
				slog.WarnContext(ctx, "crm: a kept school login can't be opened", "et", et, "id", from, "err", err)
				continue
			}
			r.values[code] = v
		}
	}
	return nil
}

// KeepHere takes out of a change what must stay here, just before it is sent to Bitrix24: for changes queued before
// this rule. A file is dropped (it is kept already), a login is sealed and its note sent; one saved on the card since
// is newer and stays.
func KeepHere(ctx context.Context, d *deps.Deps, et int, id int64, fields map[string]any) (map[string]any, error) {
	defs := Snapshot().Fields[strconv.Itoa(et)]
	out := maps.Clone(fields)
	for code, v := range fields {
		if _, _, ok := appFileOf(v); ok {
			if FileStaysHere(et, code) {
				delete(out, code)
			}
			continue
		}
		if !loginField(defs[code], code) || isEmpty(v, "string") || notedRecord(v) != 0 {
			continue
		}
		sealed, err := sealLogin(d, et, id, code, jsString(v))
		if err != nil {
			return nil, err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.crm_secrets (entity_type_id, id, field, sealed) values ($1, $2, $3, $4)
			on conflict (entity_type_id, id, field) do nothing`, et, id, code, sealed); err != nil {
			return nil, err
		}
		out[code] = loginNote(id)
	}
	return out, nil
}

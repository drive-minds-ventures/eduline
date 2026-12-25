package crmsync

// Records our app makes from nothing (a registration form's contact, company and deal): saved here first under our own
// number, sent to Bitrix24 after, like any change (step 2 of "Running Eduline without Bitrix24").
//
// Create puts the record in our copy and app.crm_unsent in one transaction: one waiting change for the record itself,
// whose newItem spec carries "self". The send job makes it in Bitrix24 (makeOwn) and maps Bitrix24's number to ours;
// changes to the record saved meanwhile, and records pointing to it (a deal's contactId), wait until then.

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

const (
	company = 4
	// selfKey, in a new item's spec: the change makes the record it is for (Create), not one kept with another's.
	selfKey = "self"
	// findKey: what a retry looks for to find a record an earlier try made (crm.item.list / crm.contact.list filter).
	findKey = "find"
)

// Create makes a new record of this type with our own number. fields are as our copy keeps them: a contact's and a
// company's in Bitrix24's upper-case names (NAME, PHONE…), another type's as crm.item has them. find is how a retry
// recognises one an earlier try made (e.g. NAME and LAST_NAME; a deal's categoryId, contactId and title); it is
// compared with what was made since the change was saved. c gives who made it, for the log. log writes the audit row
// in the same transaction.
func (s *Sync) Create(ctx context.Context, et int, fields, find map[string]any, c crm.Unsent, log func(tx pgx.Tx, id int64) error) (int64, error) {
	tx, err := s.d.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id int64
	if err := tx.QueryRow(ctx, `select nextval('app.crm_own_id_seq')`).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `insert into app.crm_ids (own_id, entity_type_id) values ($1, $2)`, id, et); err != nil {
		return 0, err
	}
	// Bitrix returns updates to the second. A fractional local updated_at
	// would reject the first webhook if the record changed in that same second.
	created := time.Now().UTC().Truncate(time.Second)
	now := created.Format(time.RFC3339)
	rec := cloneMap(fields)
	if upperFields(et) {
		rec["ID"], rec["DATE_CREATE"], rec["DATE_MODIFY"] = strconv.FormatInt(id, 10), now, now
	} else {
		rec["id"], rec["entityTypeId"], rec["createdTime"], rec["updatedTime"], rec["movedTime"] = id, et, now, now, now
	}
	if et == deal {
		if err := newDealStage(ctx, tx, rec); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `insert into app.crm_records (entity_type_id, id, fields, comments, updated_at, synced_at)
		values ($1, $2, $3, '[]', $4, now())`, et, id, rec, created); err != nil {
		return 0, err
	}
	student := c.ContactID
	if et == contact {
		student = id
	}
	spec := map[string]any{"entityTypeId": et, "fields": fields, ownIDKey: id, selfKey: true, findKey: find}
	if _, err := tx.Exec(ctx, `insert into app.crm_unsent (entity_type_id, item_id, contact_id, fields, comment, account_id, via, action, log)
		values ($1, $2, nullif($3::bigint, 0), $4, '', nullif($5, '')::uuid, $6, $7, $8)`,
		et, id, student, map[string]any{newItemKey: spec}, c.AccountID, c.Via, c.Action, c.Log); err != nil {
		return 0, err
	}
	if err := log(tx, id); err != nil {
		return 0, err
	}
	if err := sendSoon(ctx, tx, 0); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// newDealStage gives a deal made here what Bitrix24 would: the pipeline's first stage when none is given, and
// "closed" from the stage's kind, so lists of open deals (sign-up linking's) find it before Bitrix24 has made it.
func newDealStage(ctx context.Context, tx pgx.Tx, rec map[string]any) error {
	cat := toInt(rec["categoryId"])
	stage, _ := rec["stageId"].(string)
	if stage == "" {
		stage = "NEW"
		if cat != 0 {
			stage = "C" + strconv.FormatInt(cat, 10) + ":NEW"
		}
		rec["stageId"] = stage
	}
	list := "DEAL_STAGE"
	if cat != 0 {
		list += "_" + strconv.FormatInt(cat, 10)
	}
	var closed bool
	err := tx.QueryRow(ctx, `select coalesce(bool_or(s->>'SEMANTICS' in ('S', 'F')), false)
		from app.crm_reference r, jsonb_array_elements(r.data) s where r.key = 'stages:' || $1 and s->>'STATUS_ID' = $2`,
		list, stage).Scan(&closed)
	if err != nil {
		return err
	}
	rec["closed"] = map[bool]string{true: "Y", false: "N"}[closed]
	return nil
}

// OwnsSignUp: a student signing up in the app gets their contact and deal made here first, with our own numbers
// (CRM_OWN_IDS: all, or students with an @example.com e-mail in test), when our copy holds deals and contacts.
func (s *Sync) OwnsSignUp(ctx context.Context, email string) bool {
	switch s.d.Config.CRMOwnIDs {
	case "all":
	case "test":
		if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(email)), "@example.com") {
			return false
		}
	default:
		return false
	}
	return s.Holds(ctx, deal) && s.Holds(ctx, contact)
}

// upperFields: Bitrix24's contacts and companies are kept (and made) with their own upper-case field names.
func upperFields(et int) bool { return et == contact || et == company }

// makesItself: the change makes the record it is for (Create).
func makesItself(fields map[string]any, item int64) bool {
	spec, ok := fields[newItemKey].(map[string]any)
	return ok && spec[selfKey] == true && toInt(spec[ownIDKey]) == item
}

// makeOwn makes a record Create saved. On a retry it first looks for one an earlier try made (spec[find], made since
// the change was saved).
func (s *Sync) makeOwn(ctx context.Context, token string, u *unsent, spec map[string]any, retry bool) error {
	et := int(toInt(spec["entityTypeId"]))
	fields, _ := spec["fields"].(map[string]any)
	if et == 0 || fields == nil {
		return &bitrix.APIError{Method: "crm.item.add", Code: "BAD_CHANGE", Description: "The new record to make is incomplete."}
	}
	if retry {
		id, err := s.findMade(ctx, et, spec, u.createdAt.Add(-time.Minute))
		if err != nil {
			return err
		}
		if id != 0 {
			return s.madeOwn(ctx, et, spec, id)
		}
	}
	var id int64
	switch et {
	case contact, company:
		method := map[int]string{contact: "crm.contact.add", company: "crm.company.add"}[et]
		var got any
		if err := s.d.Bitrix.CallAs(ctx, token, method, map[string]any{"fields": fields, "params": map[string]any{"REGISTER_SONET_EVENT": "Y"}}, &got); err != nil {
			return err
		}
		id = toInt(got)
	default:
		var out struct {
			Item struct {
				ID int64 `json:"id"`
			} `json:"item"`
		}
		if err := s.d.Bitrix.CallAs(ctx, token, "crm.item.add", map[string]any{"entityTypeId": et, "fields": fields, "useOriginalUfNames": "Y"}, &out); err != nil {
			return err
		}
		id = out.Item.ID
	}
	if id == 0 {
		return &bitrix.APIError{Method: "crm.item.add", Code: "NO_ID", Description: "Bitrix24 made no record."}
	}
	return s.madeOwn(ctx, et, spec, id)
}

func (s *Sync) madeOwn(ctx context.Context, et int, spec map[string]any, bitrixID int64) error {
	if err := s.mapNew(ctx, et, spec, bitrixID); err != nil {
		return err
	}
	if et == company { // not copied
		return nil
	}
	// Into our copy at the next run, under our number, with what robots did to it.
	if err := s.mark(ctx, et, bitrixID, "sent"); err != nil {
		slog.WarnContext(ctx, "crmsync: new record not marked", "et", et, "id", bitrixID, "err", err)
	}
	return nil
}

// findMade: Bitrix24's number of a record matching spec[find] made since since, 0 if none. A name is not enough to know
// a person or company by: one with phones or e-mails must share one, and a record that is already another of ours never
// matches (two students of the same name may wait for Bitrix24 at once).
func (s *Sync) findMade(ctx context.Context, et int, spec map[string]any, since time.Time) (int64, error) {
	find, _ := spec[findKey].(map[string]any)
	if len(find) == 0 {
		return 0, nil
	}
	if f, err := s.outFields(ctx, find); err != nil {
		return 0, err
	} else {
		find = f
	}
	fields, _ := spec["fields"].(map[string]any)
	type found struct {
		id      int64
		created string
	}
	var list []found
	switch et {
	case contact, company:
		method := map[int]string{contact: "crm.contact.list", company: "crm.company.list"}[et]
		var got []struct {
			ID      any    `json:"ID"`
			Created string `json:"DATE_CREATE"`
			Phone   any    `json:"PHONE"`
			Email   any    `json:"EMAIL"`
		}
		if err := s.d.Bitrix.Call(ctx, method, map[string]any{"filter": find, "select": []string{"ID", "DATE_CREATE", "PHONE", "EMAIL"},
			"order": map[string]string{"ID": "DESC"}}, &got); err != nil {
			return 0, err
		}
		for _, x := range got {
			if sameComm(fields, map[string]any{"PHONE": x.Phone, "EMAIL": x.Email}) {
				list = append(list, found{toInt(x.ID), x.Created})
			}
		}
	default:
		var got struct {
			Items []struct {
				ID      int64  `json:"id"`
				Created string `json:"createdTime"`
			} `json:"items"`
		}
		if err := s.d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": et, "filter": find,
			"select": []string{"id", "createdTime"}, "order": map[string]string{"id": "desc"}}, &got); err != nil {
			return 0, err
		}
		for _, x := range got.Items {
			list = append(list, found{x.ID, x.Created})
		}
	}
	ids := make([]int64, len(list))
	for i, x := range list {
		ids[i] = x.id
	}
	taken, err := toOwn(ctx, s.d.DB, et, ids)
	if err != nil {
		return 0, err
	}
	for _, x := range list {
		if own, ok := taken[x.id]; ok && own != toInt(spec[ownIDKey]) {
			continue
		}
		if at, err := time.Parse(time.RFC3339, x.created); err == nil && at.After(since) && x.id > 0 {
			return x.id, nil
		}
	}
	return 0, nil
}

// sameComm: the two share a phone or an e-mail, or want has neither to compare.
func sameComm(want, got map[string]any) bool {
	compared := false
	for _, k := range []string{"PHONE", "EMAIL"} {
		have := commValues(k, got[k])
		for _, v := range commValues(k, want[k]) {
			compared = true
			if slices.Contains(have, v) {
				return true
			}
		}
	}
	return !compared
}

// commValues: a contact's phones (digits only) or e-mails (lower case).
func commValues(kind string, v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		e, _ := x.(map[string]any)
		s, _ := e["VALUE"].(string)
		if kind == "PHONE" {
			s = strings.Map(func(r rune) rune {
				if r < '0' || r > '9' {
					return -1
				}
				return r
			}, s)
		}
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

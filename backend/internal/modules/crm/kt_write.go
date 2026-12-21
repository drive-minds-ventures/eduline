package crm

// The KT module's writes to Bitrix24 and the flight date it reads (kt.Feed). Writes go through the webhook,
// because they come from a student's request or a background job, not from a person signed in to Bitrix24;
// they pass through our copy of the CRM (m.copy) so it reads the record again. The read that decides a write
// (KTRequest) asks Bitrix24 itself; the flight date comes from the copy.
// The KT module calls them only when an admin has turned Bitrix24 writing on in the KT settings.
//
// A request is written the way consultants start one by hand, so Bitrix24's own robots make the KT item:
//   - D4 (1042): "СИМ КАРТ АВАХ ЭСЭХ" = ТИЙМ on the student's travel item (pipeline 41). Trigger 63 then moves
//     the item and robot 533 copies it to the KT pipeline 47.
//   - D2 Mongolia (1046): "wants a Korean number" = yes on the student's main item. Workflow 723 starts on the
//     change and copies it to the KT pipeline 37.

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/kt"
)

const (
	ktTravelCategory = 41                       // D4 "travel" pipeline
	ktSimField       = "UF_CRM_9_1790891565250" // D4 travel: СИМ КАРТ АВАХ ЭСЭХ (list)
	ktSimYes         = 2151                     // …its ТИЙМ option
	ktFlightField    = "UF_CRM_9_1788082672"    // D4 travel: flight date and time
	ktWantField      = "UF_CRM_11_KR_NUM_WANT"  // D2 Mongolia: wants a Korean number (yes/no)
	ktD2KTCategory   = 37                       // D2 Mongolia KT pipeline (never the item to request on)
)

// ktFields: where KTRecord writes, per smart process.
var ktFields = map[int]struct{ number, carrier, fee, date string }{
	spD4:   {"UF_CRM_9_KR_NUMBER", "UF_CRM_9_KR_CARRIER", "UF_CRM_9_KR_NUM_FEE", "UF_CRM_9_KR_NUM_DATE"},
	spD2MN: {"UF_CRM_11_KR_NUMBER", "UF_CRM_11_KR_CARRIER", "UF_CRM_11_KR_NUM_FEE", "UF_CRM_11_KR_NUM_DATE"},
}

// newestOf: the contact's newest item in a smart process, optionally in one pipeline; nil when there is none.
func (m *Module) newestOf(ctx context.Context, bx lister, et int, contactID int64, category int, sel ...string) (item, error) {
	filter := map[string]any{"contactId": contactID}
	if category > 0 {
		filter["categoryId"] = category
	}
	items, err := listItemsFrom(ctx, bx, et, filter, append([]string{"id", "categoryId", "stageId"}, sel...),
		map[string]string{"id": "DESC"}, 50)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if category == 0 && et == spD2MN && num(it["categoryId"]) == ktD2KTCategory {
			continue // the KT item itself
		}
		return it, nil
	}
	return nil, nil
}

// KTFlight reads the flight date on the student's newest D4 travel item. nil: no item, or no date yet.
func (m *Module) KTFlight(ctx context.Context, contactID int64) (*time.Time, error) {
	if contactID <= 0 {
		return nil, nil
	}
	it, err := m.newestOf(ctx, m.copy, spD4, contactID, ktTravelCategory, ktFlightField)
	if err != nil || it == nil {
		return nil, err
	}
	v := str(it[ktFlightField])
	if v == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, v); err == nil {
			return &t, nil
		}
	}
	return nil, nil // a value Bitrix24 never sends; no date rather than a failed run
}

// KTRequest marks the student's item as wanting a Korean number. D4 travel first (the student is about to fly),
// then a D2 Mongolia item; kt.ErrNotInBitrix when the student has neither.
func (m *Module) KTRequest(ctx context.Context, contactID int64) (string, error) {
	if !m.d.Bitrix.WriteEnabled() {
		return "", errWritesOff
	}
	if contactID <= 0 {
		return "", kt.ErrNotInBitrix
	}
	if it, err := m.newestOf(ctx, m.d.Bitrix, spD4, contactID, ktTravelCategory, ktSimField); err != nil {
		return "", err
	} else if it != nil {
		if num(it[ktSimField]) == ktSimYes {
			return "d4", nil // already yes: Bitrix24 made (or is making) the KT item
		}
		return "d4", m.ktWrite(ctx, "kt.request", spD4, num(it["id"]), map[string]any{ktSimField: ktSimYes})
	}
	if it, err := m.newestOf(ctx, m.d.Bitrix, spD2MN, contactID, 0, ktWantField); err != nil {
		return "", err
	} else if it != nil {
		if v := str(it[ktWantField]); v == "Y" || v == "1" || v == "true" {
			return "d2mn", nil
		}
		return "d2mn", m.ktWrite(ctx, "kt.request", spD2MN, num(it["id"]), map[string]any{ktWantField: "Y"})
	}
	return "", kt.ErrNotInBitrix
}

// KTRecord writes the number, carrier KT, connection fee and date to a KT item.
func (m *Module) KTRecord(ctx context.Context, entityType int, itemID int64, r kt.Record) error {
	if !m.d.Bitrix.WriteEnabled() {
		return errWritesOff
	}
	f, ok := ktFields[entityType]
	if !ok || itemID <= 0 {
		return fmt.Errorf("not a KT item: %d/%d", entityType, itemID)
	}
	fields := map[string]any{f.number: r.Number, f.carrier: "KT", f.date: r.On.Format("2006-01-02")}
	if r.Fee != nil {
		cur := r.FeeCurrency
		if cur == "" {
			cur = "KRW"
		}
		fields[f.fee] = strconv.FormatFloat(*r.Fee, 'f', -1, 64) + "|" + cur
	}
	return m.ktWrite(ctx, "kt.record", entityType, itemID, fields)
}

// ktWrite changes one item through the webhook and logs it like any other dashboard change.
func (m *Module) ktWrite(ctx context.Context, action string, et int, id int64, fields map[string]any) error {
	err := m.copy.Call(ctx, "crm.item.update", map[string]any{
		"entityTypeId": et, "id": id, "fields": fields, "useOriginalUfNames": "Y"}, nil)
	changes := make([]Change, 0, len(fields))
	for _, code := range sortedKeys(fields) {
		changes = append(changes, Change{Code: code, After: fields[code]})
	}
	d := LogData{Title: "KT", Changes: changes, Via: "webhook"}
	if err != nil {
		d.OK, d.Error = falsePtr(), err.Error()
	}
	m.logAction(ctx, action, et, id, d)
	return err // the raw message: the KT queue shows it to the agent on the deal
}

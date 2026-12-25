package crmsync

// Our database is the main record, and staff still edit in Bitrix24 (step 3 of "Running Eduline without Bitrix24").
// Two people may change the same field at once, one here and one in Bitrix24. A change remembers what our copy had in
// its fields when it was saved (crm_unsent.was). Just before it is sent, Bitrix24's values are read: a field that is
// neither what we had nor what we want was changed there meanwhile, and is not overwritten. The rest of the change is
// sent; that field stays on the card as refused, with Bitrix24's value (crm_unsent.theirs), for the person to keep
// theirs ("Send again") or take Bitrix24's ("Drop it").
//
// Only plain values are compared (text, numbers, dates, lists of them). The stage has its own check (stage_before),
// references to other records and files are not compared.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

// wasValues: what the record has now in the fields a change sets, for those that can be compared; nil if none.
func wasValues(current, fields map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range fields {
		if !comparable(k, v) {
			continue
		}
		cur := current[k]
		if _, ok := canon(cur); !ok {
			continue
		}
		out[k] = cur
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func comparable(key string, v any) bool {
	switch key {
	case "stageId", newItemKey, crm.FieldProductRows, "opportunity", "id", "ID":
		return false
	}
	if refType(key) != 0 {
		return false
	}
	_, ok := canon(v)
	return ok
}

// canon is a value as text that compares equal however Bitrix24 or our app wrote it: "" for empty, numbers without
// trailing zeros, Y/N for yes/no, a date's day for a date, lists sorted. ok is false for what isn't compared (objects).
func canon(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", true
	case bool:
		return map[bool]string{true: "Y", false: "N"}[x], true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case int, int64, int32:
		return fmt.Sprint(x), true
	case json.Number:
		return canon(string(x))
	case string:
		t := strings.TrimSpace(x)
		if f, err := strconv.ParseFloat(t, 64); err == nil && t != "" && !strings.HasPrefix(t, "0") || t == "0" {
			return strconv.FormatFloat(f, 'f', -1, 64), true
		}
		if len(t) >= 10 && t[4] == '-' && t[7] == '-' && strings.Trim(t[:4]+t[5:7]+t[8:10], "0123456789") == "" {
			return t[:10], true // a date or date and time: the day is what people edit
		}
		return t, true
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			c, ok := canon(e)
			if !ok {
				return "", false
			}
			if c != "" {
				parts = append(parts, c)
			}
		}
		slices.Sort(parts)
		return strings.Join(parts, "\x00"), true
	}
	return "", false
}

func same(a, b any) bool {
	ca, oka := canon(a)
	cb, okb := canon(b)
	return oka && okb && ca == cb
}

// changedThere reads the record in Bitrix24 and returns the fields of the change someone changed there since it was
// saved, with Bitrix24's values. u is the change as it goes out (Bitrix24's number in item).
func (s *Sync) changedThere(ctx context.Context, u *unsent, fields map[string]any) (map[string]any, error) {
	if len(u.was) == 0 {
		return nil, nil
	}
	check := false
	for k := range fields {
		if _, ok := u.was[k]; ok {
			check = true
		}
	}
	if !check {
		return nil, nil
	}
	var now map[string]any
	if u.et == contact {
		if err := s.d.Bitrix.Call(ctx, "crm.contact.get", map[string]any{"id": u.item}, &now); err != nil {
			return nil, err
		}
	} else {
		var got struct {
			Item map[string]any `json:"item"`
		}
		if err := s.d.Bitrix.Call(ctx, "crm.item.get", map[string]any{"entityTypeId": u.et, "id": u.item, "useOriginalUfNames": "Y"}, &got); err != nil {
			return nil, err
		}
		now = got.Item
		bitrix.OptionFromBitrix24(u.et, now)
	}
	theirs := map[string]any{}
	for k, want := range fields {
		was, ok := u.was[k]
		if !ok {
			continue
		}
		if there := now[k]; !same(there, was) && !same(there, want) {
			theirs[k] = there
		}
	}
	return theirs, nil
}

// conflictReason names the fields changed in Bitrix24, for the log and the card.
func conflictReason(theirs map[string]any) string {
	keys := make([]string, 0, len(theirs))
	for k := range theirs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return "Changed in Bitrix24 meanwhile: " + strings.Join(keys, ", ")
}

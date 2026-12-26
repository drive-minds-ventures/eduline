package bitrix

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
)

// What never goes to Bitrix24 (the owner's rule, row 98): passport, register and residence card numbers, bank account
// numbers and the schools' logins. They are kept sealed on our side (modules/crm/secret_writes.go, kept.go). This is
// the last gate, on every change this client sends: whatever a caller forgot is taken out here, whichever way the
// change came. What Bitrix24 already holds is still read; nothing there is deleted.

// staysHere: the fields that hold such a value, by what follows "UF_CRM_" without underscores (the REST name and the
// camelCase one of crm.item both reduce to it). docs/bitrix-architecture/fields.csv.
var staysHere = map[string]bool{
	"1779882720":  true, // Contact: Регистрийн дугаар
	"1779882735":  true, // Contact: Гадаад пасспортын дугаар
	"1782113268":  true, // Deal: Данс
	"23account":   true, // Refund (1080): Буцаах данс
	"91788074866": true, // Language school item (1042): Нэвтрэх нэр, нууц үг
}

// KeptNote starts the text Bitrix24 gets in place of a value we keep (crm/kept.go).
const KeptNote = "Вэб самбарт хадгалсан"

var (
	ufName = regexp.MustCompile(`(?i)^uf_?crm_?`)
	// A register number (two Cyrillic letters and 8 digits), a Korean registration number, a passport number. With a
	// space between, a small letter and a number that starts 6 to 9 is a short word and a phone ("нь 99112233").
	personalNumber = regexp.MustCompile(`(^|[^\p{L}\p{N}])(\p{Cyrillic}{2}[0-9]{8}|[А-ЯЁӨҮ]{2}\s[0-9]{8}|\p{Cyrillic}{2}\s[0-5][0-9]{7}|[0-9]{6}\s?-\s?[1-8][0-9]{6}|[EЕeе]\s?[0-9]{7,8})($|[^\p{L}\p{N}])`)
)

// StaysHere reports a field whose value must not go to Bitrix24.
func StaysHere(field string) bool {
	if !ufName.MatchString(field) {
		return false
	}
	return staysHere[strings.ToLower(strings.ReplaceAll(ufName.ReplaceAllString(field, ""), "_", ""))]
}

// HasPersonalNumber: free text with a register, residence card or passport number written in it.
func HasPersonalNumber(text string) bool { return personalNumber.MatchString(text) }

// hidePersonalNumbers takes them out of free text.
func hidePersonalNumbers(text string) string {
	for range 2 { // two numbers next to each other share the character between them
		text = personalNumber.ReplaceAllString(text, "${1}•••${3}")
	}
	return text
}

// writes: a method that changes something in Bitrix24.
func writes(method string) bool {
	i := strings.LastIndex(method, ".")
	switch method[i+1:] {
	case "add", "update", "set", "register", "import", "upload", "send", "bind":
		return true
	}
	return false
}

// withoutSensitive is params without anything that must stay here. It copies what it changes.
func withoutSensitive(method string, params any) any {
	if !writes(method) {
		return params
	}
	out, _ := scrub(method, "", params)
	return out
}

func scrub(method, key string, v any) (any, bool) {
	switch x := v.(type) {
	case map[string]any:
		var out map[string]any
		change := func() {
			if out == nil {
				out = make(map[string]any, len(x))
				for k, e := range x {
					out[k] = e
				}
			}
		}
		for k, e := range x {
			if StaysHere(k) {
				if s := strings.TrimSpace(fmt.Sprint(e)); e == nil || s == "" || strings.HasPrefix(s, KeptNote) {
					continue
				}
				slog.Error("bitrix: a value that must stay here was taken out of a change", "method", method, "field", k)
				change()
				delete(out, k)
				continue
			}
			if n, changed := scrub(method, k, e); changed {
				change()
				out[k] = n
			}
		}
		if out != nil {
			return out, true
		}
	case []any:
		var out []any
		for i, e := range x {
			if n, changed := scrub(method, key, e); changed {
				if out == nil {
					out = append([]any{}, x...)
				}
				out[i] = n
			}
		}
		if out != nil {
			return out, true
		}
	case string:
		// Notes and comments people and programs write; other fields hold names, codes and links that may look alike.
		if k := strings.ToLower(key); (k == "comment" || k == "comments") && HasPersonalNumber(x) {
			return hidePersonalNumbers(x), true
		}
	}
	return v, false
}

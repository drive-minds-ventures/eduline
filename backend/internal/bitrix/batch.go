package bitrix

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Cmd is one call inside a batch.
type Cmd struct {
	Method string
	Params any
}

// BatchResult holds each command's result, list total and error by key.
type BatchResult struct {
	Results map[string]json.RawMessage
	Totals  map[string]int
	Errors  map[string]string
}

// Batch runs any number of calls, 50 per request (Bitrix24's limit). A failed command doesn't fail the
// others: its message is in Errors. Reads only: it is never cached.
func (c *Client) Batch(ctx context.Context, cmds map[string]Cmd) (BatchResult, error) {
	out := BatchResult{Results: map[string]json.RawMessage{}, Totals: map[string]int{}, Errors: map[string]string{}}
	keys := make([]string, 0, len(cmds))
	for k := range cmds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i := 0; i < len(keys); i += 50 {
		cmd := map[string]string{}
		for _, k := range keys[i:min(i+50, len(keys))] {
			q, err := EncodeQuery(withAllSystemFields(cmds[k].Method, cmds[k].Params))
			if err != nil {
				return out, err
			}
			cmd[k] = cmds[k].Method + "?" + q
		}
		var r struct {
			Result      json.RawMessage `json:"result"`
			ResultError json.RawMessage `json:"result_error"`
			ResultTotal json.RawMessage `json:"result_total"`
		}
		if err := c.Call(ctx, "batch", map[string]any{"halt": 0, "cmd": cmd}, &r); err != nil {
			return out, err
		}
		// Bitrix24 sends [] instead of {} for an empty map.
		var results map[string]json.RawMessage
		var totals map[string]int
		var errs map[string]struct {
			Error       string `json:"error"`
			Description string `json:"error_description"`
		}
		decodeMap(r.Result, &results)
		decodeMap(r.ResultTotal, &totals)
		decodeMap(r.ResultError, &errs)
		for k, v := range results {
			out.Results[k] = v
		}
		for k, v := range totals {
			out.Totals[k] = v
		}
		for k, e := range errs {
			msg := e.Description
			if msg == "" {
				msg = e.Error
			}
			if msg == "" {
				msg = "error"
			}
			out.Errors[k] = msg
		}
	}
	return out, nil
}

func decodeMap(raw json.RawMessage, dst any) {
	if len(raw) == 0 || raw[0] != '{' {
		return
	}
	_ = json.Unmarshal(raw, dst)
}

// EncodeQuery writes params the way Bitrix24 reads them inside batch commands (PHP style: a[b][0]=c,
// booleans as Y/N, an empty list or map as "key=", every key and value
// escaped like encodeURIComponent). Keys are sorted so the same params give the same string.
func EncodeQuery(params any) (string, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	var parts []string
	m, ok := v.(map[string]any)
	if !ok {
		return "", fmt.Errorf("bitrix: batch params must be an object")
	}
	for _, k := range sortedKeys(m) {
		encodeValue(&parts, k, m[k])
	}
	var b bytes.Buffer
	for i, p := range parts {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(p)
	}
	return b.String(), nil
}

func encodeValue(parts *[]string, key string, v any) {
	k := uriComponent(key)
	switch x := v.(type) {
	case nil:
		*parts = append(*parts, k+"=")
	case map[string]any:
		if len(x) == 0 {
			*parts = append(*parts, k+"=")
			return
		}
		for _, kk := range sortedKeys(x) {
			encodeValue(parts, key+"["+kk+"]", x[kk])
		}
	case []any:
		if len(x) == 0 {
			*parts = append(*parts, k+"=")
			return
		}
		for i, e := range x {
			encodeValue(parts, key+"["+strconv.Itoa(i)+"]", e)
		}
	case bool:
		if x {
			*parts = append(*parts, k+"=Y")
		} else {
			*parts = append(*parts, k+"=N")
		}
	case json.Number:
		*parts = append(*parts, k+"="+uriComponent(x.String()))
	case string:
		*parts = append(*parts, k+"="+uriComponent(x))
	default:
		*parts = append(*parts, k+"="+uriComponent(fmt.Sprint(x)))
	}
}

// uriComponent is JavaScript's encodeURIComponent (what the dashboard's Worker sent, so the same strings).
func uriComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// withAllSystemFields works around how the portal answers crm.item.* when a request asks for original UF names
// (useOriginalUfNames=Y) and lists its fields (select): it returns only the UF_ fields and drops every system
// field (id, title, stageId, contactId…), so every item looks empty. With "*" in select the system fields come
// back again, with the UF_ fields under their original names. Other params are returned unchanged.
func withAllSystemFields(method string, params any) any {
	params = withoutSensitive(method, params) // every call goes through here (sensitive.go)
	if !strings.HasPrefix(method, "crm.item.") {
		return params
	}
	p, ok := params.(map[string]any)
	if !ok || fmt.Sprint(p["useOriginalUfNames"]) != "Y" {
		return params
	}
	var sel []string
	switch s := p["select"].(type) {
	case []string:
		sel = s
	case []any:
		for _, v := range s {
			sel = append(sel, fmt.Sprint(v))
		}
	default:
		return params
	}
	if len(sel) == 0 || slices.Contains(sel, "*") {
		return params
	}
	out := make(map[string]any, len(p))
	for k, v := range p {
		out[k] = v
	}
	out["select"] = append([]string{"*"}, sel...)
	return out
}

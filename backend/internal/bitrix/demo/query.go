package demo

import (
	"net/url"
	"strconv"
	"strings"
)

// DecodeQuery reads a PHP-style query (a[b][0]=c), as Bitrix24 does inside batch commands. Maps whose keys are
// 0, 1, 2… become lists, as in apps/admin/worker/bitrix/qs.ts decode.
func DecodeQuery(q string) map[string]any {
	root := map[string]any{}
	for _, pair := range strings.Split(q, "&") {
		if pair == "" {
			continue
		}
		rawKey, rawVal, _ := strings.Cut(pair, "=")
		key, err := url.QueryUnescape(rawKey)
		if err != nil {
			key = rawKey
		}
		val, err := url.QueryUnescape(rawVal)
		if err != nil {
			val = rawVal
		}
		keys := strings.Split(strings.ReplaceAll(key, "]", ""), "[")
		node := root
		for i, k := range keys {
			if i == len(keys)-1 {
				node[k] = val
				break
			}
			next, ok := node[k].(map[string]any)
			if !ok {
				next = map[string]any{}
				node[k] = next
			}
			node = next
		}
	}
	return arrays(root).(map[string]any)
}

func arrays(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	isList := len(m) > 0
	for i := 0; i < len(m) && isList; i++ {
		if _, ok := m[strconv.Itoa(i)]; !ok {
			isList = false
		}
	}
	if isList {
		out := make([]any, len(m))
		for i := range out {
			out[i] = arrays(m[strconv.Itoa(i)])
		}
		return out
	}
	for k, x := range m {
		m[k] = arrays(x)
	}
	return m
}

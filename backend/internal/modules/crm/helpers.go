package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// listItems reads up to max items of one type (first page, then the rest in batches).
func (m *Module) listItems(ctx context.Context, et int, filter map[string]any, sel []string, order map[string]string, max int) ([]item, error) {
	return listItemsFrom(ctx, m.copy, et, filter, sel, order, max)
}

type lister interface {
	CallFull(ctx context.Context, method string, params any) (bitrix.Response, error)
	Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error)
}

func listItemsFrom(ctx context.Context, bx lister, et int, filter map[string]any, sel []string, order map[string]string, max int) ([]item, error) {
	if max <= 0 {
		max = 500
	}
	if order == nil {
		order = map[string]string{"updatedTime": "DESC"}
	}
	params := func(start int) map[string]any {
		return map[string]any{"entityTypeId": et, "filter": filter, "select": sel, "order": order, "useOriginalUfNames": "Y", "start": start}
	}
	first, err := bx.CallFull(ctx, "crm.item.list", params(0))
	if err != nil {
		return nil, err
	}
	items := decodeItems(first.Result, "items")
	total := len(items)
	if first.Total != nil {
		total = *first.Total
	}
	total = min(total, max)
	if len(items) < total {
		cmds := map[string]bitrix.Cmd{}
		for start := 50; start < total; start += 50 {
			cmds[fmt.Sprintf("p%06d", start)] = bitrix.Cmd{Method: "crm.item.list", Params: params(start)}
		}
		res, err := bx.Batch(ctx, cmds)
		if err != nil {
			return nil, err
		}
		for start := 50; start < total; start += 50 {
			items = append(items, decodeItems(res.Results[fmt.Sprintf("p%06d", start)], "items")...)
		}
	}
	if len(items) > max {
		items = items[:max]
	}
	return items, nil
}

// otherChecker answers "is this school value the list's Бусад option?" for every school field with a name field.
// Lists that can't be read count as "not Бусад", so a Bitrix24 hiccup never blocks anyone.
func (m *Module) otherChecker(ctx context.Context, portal *Portal, ets []int) func(code string, v any) bool {
	iblocks := map[string]int{}
	for et, fields := range rules.Schools.OtherName {
		n, _ := strconv.Atoi(et)
		if ets != nil && !containsInt(ets, n) {
			continue
		}
		for school := range fields {
			if f := portal.Fields[et][school]; f != nil && f.IblockID != 0 {
				iblocks[school] = f.IblockID
			}
		}
	}
	other := map[int]map[string]bool{}
	for _, id := range iblocks {
		if other[id] != nil {
			continue
		}
		set := map[string]bool{}
		if opts, err := m.listOptions(ctx, id); err == nil {
			for _, o := range opts {
				if isOtherOption(o.Value) {
					set[o.ID] = true
				}
			}
		}
		other[id] = set
	}
	return func(code string, v any) bool {
		id, ok := iblocks[code]
		if !ok {
			return false
		}
		if list, ok := v.([]any); ok {
			for _, x := range list {
				if other[id][jsString(x)] {
					return true
				}
			}
			return false
		}
		return other[id][jsString(v)]
	}
}

func containsInt(list []int, n int) bool {
	for _, x := range list {
		if x == n {
			return true
		}
	}
	return false
}

// live is Bitrix24 itself for a read or change that must not come from our copy (a file link, a template, a
// record a change depends on). Unlike m.d.Bitrix, it knows our own record numbers (CRM_OWN_IDS): a record made in
// our app is asked for under Bitrix24's number for it.
func (m *Module) live() liveBitrix { return liveBitrix{m} }

type liveBitrix struct{ m *Module }

func (l liveBitrix) CallFull(ctx context.Context, method string, params any) (bitrix.Response, error) {
	if l.m.copy == nil {
		return l.m.d.Bitrix.CallFull(ctx, method, params)
	}
	return l.m.copy.Live(ctx, method, params)
}

func (l liveBitrix) Call(ctx context.Context, method string, params, out any) error {
	res, err := l.CallFull(ctx, method, params)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(res.Result, out)
}

// Batch goes to Bitrix24 as it is: no caller sends our numbers in one.
func (l liveBitrix) Batch(ctx context.Context, cmds map[string]bitrix.Cmd) (bitrix.BatchResult, error) {
	return l.m.d.Bitrix.Batch(ctx, cmds)
}

// Reader is one call to Bitrix24 (bitrix.Client.Call and the like).
type Reader interface {
	Call(ctx context.Context, method string, params, out any) error
}

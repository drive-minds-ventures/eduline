package crm

// A student's deal and smart-process items share the contact. They are not linked by parentId2: robots leave it
// empty on new items, and Bitrix24 refuses it in a filter ("field 'PARENT_ID_2' is not allowed in filter";
// docs/bitrix-architecture/bitrix24-dev-dictionary.md §3 and §9). So items are found by contactId, and an item's
// deal is the contact's newest deal in the pipeline whose robots make that smart process.

import (
	"context"
	"slices"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
)

// studentPipelines: the deal pipelines a student's paperwork belongs to (everything but the Customer Center).
var studentPipelines = []int{bitrix.PipelineCourse, bitrix.PipelineLanguage, bitrix.PipelineDegreeMN, bitrix.PipelineDegreeKR}

// outsideCC leaves out the Customer Center, whose deals our copy doesn't keep: a list of deals without it asks Bitrix24.
var outsideCC = map[string]any{"!categoryId": bitrix.PipelineCustomerCenter}

// dealPipelines: the deal pipelines whose robots make items of this smart process; all student pipelines when
// none does on its own (schools, classes, alumni, refunds).
func dealPipelines(et int) []int {
	for pipe, spa := range bitrix.SPAForPipeline {
		if spa == et {
			return []int{pipe}
		}
	}
	return studentPipelines
}

// ofDeal: may this item, found by the student's contact, be shown under deal dealID? An item that names another
// deal in parentId2 (older items do) belongs to that one.
func ofDeal(it item, dealID int64) bool {
	p := num(it["parentId2"])
	return p == 0 || dealID == 0 || p == dealID
}

// itemDealID: the deal a smart-process item belongs to, or 0 if none is found. Its parentId2 where set, else the
// contact's newest deal in the pipeline whose robots make this smart process.
func (m *Module) itemDealID(ctx context.Context, et int, it item) (int64, error) {
	if et == 2 {
		return num(it["id"]), nil
	}
	if p := num(it["parentId2"]); p != 0 {
		return p, nil
	}
	contactID := num(it["contactId"])
	if contactID == 0 {
		return 0, nil
	}
	deals, err := m.listItems(ctx, 2, map[string]any{"contactId": contactID, "@categoryId": dealPipelines(et)}, []string{"id"},
		map[string]string{"id": "DESC"}, 1)
	if err != nil || len(deals) == 0 {
		return 0, err
	}
	return num(deals[0]["id"]), nil
}

// contactItems: a student's items of one smart process, found by contact, without those that belong to another deal.
// filter adds to the contact (may be nil). No contact, no items.
func (m *Module) contactItems(ctx context.Context, bx lister, et int, contactID, dealID int64, filter map[string]any, sel []string, max int) ([]item, error) {
	if contactID == 0 {
		return nil, nil
	}
	f := map[string]any{"contactId": contactID}
	for k, v := range filter {
		f[k] = v
	}
	if !slices.Contains(sel, "parentId2") {
		sel = append(sel[:len(sel):len(sel)], "parentId2")
	}
	items, err := listItemsFrom(ctx, bx, et, f, sel, nil, max)
	if err != nil {
		return nil, err
	}
	out := items[:0]
	for _, x := range items {
		if ofDeal(x, dealID) {
			out = append(out, x)
		}
	}
	return out, nil
}

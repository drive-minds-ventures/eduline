package crm

// ContractDeals feeds the finance module (bonuses on signed contracts). Read only: it lists the consultant
// teams' deals that reached their pipeline's success stage (docs/bitrix-architecture/stages.csv: C3:WON ГЭРЭЭ
// БАЙГУУЛСАН, C5/C7/C9:WON БАТАЛГААЖСАН), and for the deals finance already holds as signed, those now at a
// failure stage (the contract was cancelled, e.g. flow.go cancelContract moves C9 to АМЖИЛТГҮЙ).

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
)

// contractPipelines: deal pipeline → the consultant team whose contracts it holds (apps/admin/shared/teams.ts).
var contractPipelines = map[int]string{3: "surgalt", 5: "d4mn", 7: "d2mn", 9: "d2kr"}

var dealSelect = []string{"id", "title", "stageId", "categoryId", "assignedById", "movedTime", "opportunity", "currencyId"}

func (m *Module) ContractDeals(ctx context.Context, since time.Time, open []int64) ([]finance.DealSignal, error) {
	portal := m.portalNow(ctx, false).Portal
	if portal == nil {
		return nil, fmt.Errorf("the Bitrix24 portal isn't loaded")
	}
	success := []string{}
	failure := []string{}
	stageName := map[string]string{}
	cats := []int{}
	for cat := range contractPipelines {
		pipe := portal.PipelineOf(2, cat)
		if pipe == nil {
			continue
		}
		cats = append(cats, cat)
		for _, s := range pipe.Stages {
			stageName[s.ID] = s.Name
			switch s.Semantics {
			case "success":
				success = append(success, s.ID)
			case "failure":
				failure = append(failure, s.ID)
			}
		}
	}
	slices.Sort(cats)
	if len(success) == 0 {
		return []finance.DealSignal{}, nil
	}

	var out []finance.DealSignal
	add := func(items []item, state string) {
		for _, it := range items {
			cat := int(num(it["categoryId"]))
			team, ok := contractPipelines[cat]
			if !ok {
				continue
			}
			at, err := time.Parse(time.RFC3339, str(it["movedTime"]))
			if err != nil {
				continue
			}
			amount := 0.0
			fmt.Sscan(jsString(it["opportunity"]), &amount) //nolint:errcheck
			out = append(out, finance.DealSignal{DealID: num(it["id"]), CategoryID: cat, Team: team, Title: str(it["title"]),
				AssignedTo: num(it["assignedById"]), Amount: amount, Currency: str(it["currencyId"]), State: state,
				StageName: stageName[str(it["stageId"])], At: at})
		}
	}

	signed, err := m.listAllDeals(ctx, map[string]any{"@categoryId": cats, "@stageId": success, ">=movedTime": since.Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	add(signed, "signed")
	for start := 0; start < len(open); start += 50 {
		chunk := open[start:min(start+50, len(open))]
		lost, err := m.listAllDeals(ctx, map[string]any{"@id": chunk, "@stageId": failure})
		if err != nil {
			return nil, err
		}
		add(lost, "cancelled")
	}
	if out == nil {
		out = []finance.DealSignal{}
	}
	return out, nil
}

// listAllDeals pages through crm.item.list (50 a page) for deals matching filter, up to 5,000.
func (m *Module) listAllDeals(ctx context.Context, filter map[string]any) ([]item, error) {
	params := func(start int) map[string]any {
		return map[string]any{"entityTypeId": 2, "filter": filter, "select": dealSelect, "order": map[string]string{"id": "ASC"}, "start": start}
	}
	first, err := m.d.Bitrix.Batch(ctx, map[string]bitrix.Cmd{"p0": {Method: "crm.item.list", Params: params(0)}})
	if err != nil {
		return nil, err
	}
	items := decodeItems(first.Results["p0"], "items")
	total := min(first.Totals["p0"], 5000)
	if total <= 50 {
		return items, nil
	}
	more := map[string]bitrix.Cmd{}
	for start := 50; start < total; start += 50 {
		more[fmt.Sprintf("p%d", start)] = bitrix.Cmd{Method: "crm.item.list", Params: params(start)}
	}
	res, err := m.d.Bitrix.Batch(ctx, more)
	if err != nil {
		return nil, err
	}
	for start := 50; start < total; start += 50 {
		items = append(items, decodeItems(res.Results[fmt.Sprintf("p%d", start)], "items")...)
	}
	return items, nil
}

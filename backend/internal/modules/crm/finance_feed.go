package crm

// ContractDeals feeds the finance module (bonuses on signed contracts). Read only: it lists the consultant
// teams' deals that reached their pipeline's success stage (docs/bitrix-architecture/stages.csv: C3:WON ГЭРЭЭ
// БАЙГУУЛСАН, C5/C7/C9:WON БАТАЛГААЖСАН), and for the deals finance already holds as signed, those now at a
// failure stage (the contract was cancelled, e.g. flow.go cancelContract moves C9 to АМЖИЛТГҮЙ).
//
// A deal can reach БАТАЛГААЖСАН before the student pays ("continue unpaid", flow_fee.go deferFee). Until the fee is
// confirmed (a Seoul deal: until its fee date is filled) it goes to finance as "deferred", which finance holds out of bonus and income; once paid it goes as
// "signed" on the fee date (or the move date, if that is later).

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/finance"
)

// contractPipelines: deal pipeline → the consultant team whose contracts it holds (apps/admin/shared/teams.ts).
var contractPipelines = map[int]string{3: "surgalt", 5: "d4mn", 7: "d2mn", 9: "d2kr"}

var dealSelect = []string{"id", "title", "stageId", "categoryId", "assignedById", "movedTime", "opportunity", "currencyId"}

// feeZone: the Seoul fee date is a calendar day in Korea; finance books it at noon that day.
var feeZone = func() *time.Location {
	if z, err := time.LoadLocation("Asia/Seoul"); err == nil {
		return z
	}
	return time.FixedZone("KST", 9*3600)
}()

// feeState: for a deal at the success stage, "signed" with the moment it counts from, or "deferred" when a Seoul
// deal with a fee has no fee date yet (it went ahead unpaid). A deal without a fee is confirmed by a Bitrix24 robot
// and has nothing to wait for.
func feeState(it item, cat int, moved time.Time, amount float64, note FeeState) (string, time.Time) {
	if note.Deferred && amount > 0 {
		return "deferred", moved
	}
	if day, err := time.ParseInLocation(time.DateOnly, note.PaidAt, feeZone); err == nil && cat != krCat() {
		if paid := day.Add(12 * time.Hour); paid.After(moved) {
			return "signed", paid // went ahead unpaid, and paid later
		}
	}
	if cat != krCat() || rules.KR.FeeDate == "" {
		return "signed", moved
	}
	v := str(it[rules.KR.FeeDate])
	if len(v) < 10 && amount == 0 {
		return "signed", moved
	}
	if len(v) < 10 {
		return "deferred", moved
	}
	day, err := time.ParseInLocation("2006-01-02", v[:10], feeZone)
	if err != nil {
		return "deferred", moved
	}
	paid := day.Add(12 * time.Hour)
	if paid.After(moved) {
		return "signed", paid
	}
	return "signed", moved
}

// ContractDeals: open = deals finance holds as signed or pending (checked for cancellation), pending = deals finance
// holds as waiting for the fee (checked for payment even when they moved more than 13 months ago).
func (m *Module) ContractDeals(ctx context.Context, since time.Time, open, pending []int64) ([]finance.DealSignal, error) {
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
	moved := map[int64]time.Time{} // when each deal reached its stage
	seen := map[int64]bool{}
	add := func(items []item, state string) error {
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = num(it["id"])
		}
		notes, err := FeeStates(ctx, m.d.DB, ids)
		if err != nil {
			return err
		}
		for _, it := range items {
			if seen[num(it["id"])] {
				continue
			}
			seen[num(it["id"])] = true
			cat := int(num(it["categoryId"]))
			team, ok := contractPipelines[cat]
			if !ok {
				continue
			}
			at, err := time.Parse(time.RFC3339, str(it["movedTime"]))
			if err != nil {
				continue
			}
			moved[num(it["id"])] = at
			amount := 0.0
			fmt.Sscan(jsString(it["opportunity"]), &amount) //nolint:errcheck
			st := state
			if state == "signed" {
				st, at = feeState(it, cat, at, amount, notes[num(it["id"])])
			}
			out = append(out, finance.DealSignal{DealID: num(it["id"]), CategoryID: cat, Team: team, Title: str(it["title"]),
				AssignedTo: num(it["assignedById"]), Amount: amount, Currency: str(it["currencyId"]), State: st,
				StageName: stageName[str(it["stageId"])], At: at})
		}
		return nil
	}

	signed, err := m.listAllDeals(ctx, map[string]any{"@categoryId": cats, "@stageId": success, ">=movedTime": since.Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	if err := add(signed, "signed"); err != nil {
		return nil, err
	}
	for start := 0; start < len(pending); start += 50 {
		chunk := pending[start:min(start+50, len(pending))]
		paid, err := m.listAllDeals(ctx, map[string]any{"@id": chunk, "@stageId": success})
		if err != nil {
			return nil, err
		}
		if err := add(paid, "signed"); err != nil {
			return nil, err
		}
	}
	for start := 0; start < len(open); start += 50 {
		chunk := open[start:min(start+50, len(open))]
		lost, err := m.listAllDeals(ctx, map[string]any{"@id": chunk, "@stageId": failure})
		if err != nil {
			return nil, err
		}
		if err := add(lost, "cancelled"); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []finance.DealSignal{}
	}
	// A student handed over after signing (handovers.go): the contract counts for whoever had them when it was signed,
	// whether finance reads the deal before or after the handover. The accountant can credit it to someone else.
	owners, err := m.signedOwners(ctx, slices.Collect(maps.Keys(moved)))
	if err != nil {
		return nil, err
	}
	for i, d := range out {
		if j := slices.IndexFunc(owners, func(o signedOwner) bool { return o.deal == d.DealID && o.until.After(moved[d.DealID]) }); j >= 0 {
			out[i].AssignedTo = owners[j].user
		}
	}
	return out, nil
}

// listAllDeals pages through crm.item.list (50 a page) for deals matching filter, up to 5,000.
func (m *Module) listAllDeals(ctx context.Context, filter map[string]any) ([]item, error) {
	params := func(start int) map[string]any {
		sel := dealSelect
		if rules.KR.FeeDate != "" {
			sel = append(slices.Clone(dealSelect), rules.KR.FeeDate)
		}
		return map[string]any{"entityTypeId": 2, "filter": filter, "select": sel, "order": map[string]string{"id": "ASC"},
			"useOriginalUfNames": "Y", "start": start}
	}
	// From our copy (internal/crmsync) where it is current: a deal confirmed in the dashboard is there before Bitrix24
	// has it, and Bitrix24's request limit stays for the pages.
	first, err := m.copy.Batch(ctx, map[string]bitrix.Cmd{"p0": {Method: "crm.item.list", Params: params(0)}})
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
	res, err := m.copy.Batch(ctx, more)
	if err != nil {
		return nil, err
	}
	for start := 50; start < total; start += 50 {
		items = append(items, decodeItems(res.Results[fmt.Sprintf("p%d", start)], "items")...)
	}
	return items, nil
}

// BonusSignals says, for the contracts finance holds, what the student's applications mean for the bonus (decided Dec
// 2026; finance/bonus_rules.go says which of it counts for each team): the visa is approved, or universities accepted
// the student and they decided to enrol in none. An enrolment put off to a later intake isn't a decision against it,
// and neither is a refused visa. D2 reads the University lists, so an answer typed there counts too; D4 reads its visa
// records.
func (m *Module) BonusSignals(ctx context.Context, deals []int64) ([]finance.BonusSignal, error) {
	want := map[int64]bool{}
	for _, id := range deals {
		want[id] = true
	}
	out := []finance.BonusSignal{}
	if len(want) == 0 {
		return out, nil
	}
	rows, err := m.uniAll(ctx)
	if err != nil {
		return nil, err
	}
	byDeal := map[int64][]uniRow{}
	for _, r := range rows {
		if want[r.dealID] {
			byDeal[r.dealID] = append(byDeal[r.dealID], r)
		}
	}
	d4, err := m.d4Visas(ctx, want)
	if err != nil {
		return nil, err
	}
	for _, id := range deals {
		s, ok := uniBonus(byDeal[id])
		if at, came := d4[id]; came && s.VisaAt == nil {
			s.VisaAt, ok = &at, true
		}
		if ok {
			s.DealID = id
			out = append(out, s)
		}
	}
	return out, nil
}

// uniBonus reads one contract's applications; false when they say nothing about the bonus.
func uniBonus(rows []uniRow) (finance.BonusSignal, bool) {
	var s finance.BonusSignal
	accepted, last := []string{}, time.Time{}
	for _, r := range rows {
		if v := r.Values; v["result"] == "accepted" && v["visa"] == "approved" {
			at := r.at
			if !r.visaAt.IsZero() {
				at = r.visaAt
			}
			if !at.IsZero() && (s.VisaAt == nil || at.Before(*s.VisaAt)) {
				s.VisaAt = &at
			}
		}
	}
	for _, r := range rows {
		v := r.Values
		if r.EntityTypeID == spD2MN {
			continue
		}
		putOff := v["enrol"] == "no" && uniPutOff(v["reason"])
		switch {
		case v["enrol"] == "yes", v["final"] == "yes", v["visa"] == "refused", putOff:
			return s, s.VisaAt != nil
		case v["result"] == "accepted" && v["enrol"] != "no", v["result"] == "" && v["enrol"] != "no":
			return s, s.VisaAt != nil // still deciding, or another university hasn't answered
		case v["result"] == "accepted":
			accepted = append(accepted, r.School)
		}
		if r.at.After(last) {
			last = r.at
		}
	}
	if len(accepted) == 0 || last.IsZero() {
		return s, s.VisaAt != nil
	}
	slices.Sort(accepted)
	s.LostAt, s.LostReason = &last, strings.Join(slices.Compact(accepted), ", ")
	return s, true
}

func uniPutOff(reason string) bool {
	r := strings.ToLower(reason)
	return slices.ContainsFunc([]string{"хойшил", "연기", "다음학기", "다음 학기", "postpon", "defer"}, func(w string) bool { return strings.Contains(r, w) })
}

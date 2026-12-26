package crmsync_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/crmsync"
	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

func TestFacetsProjectionAndBackfill(t *testing.T) {
	e := open(t)
	ctx := context.Background()

	// Facets are populated transactionally during import for journey entity types only.
	var totalFacets, liveJourney int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.crm_application_facets`).Scan(&totalFacets); err != nil {
		t.Fatal(err)
	}
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.crm_records where entity_type_id in (2, 1038, 1042, 1046, 1050) and deleted_at is null`).Scan(&liveJourney); err != nil {
		t.Fatal(err)
	}
	if totalFacets == 0 || totalFacets != liveJourney {
		t.Fatalf("facets count = %d, live journey records = %d", totalFacets, liveJourney)
	}

	// SPA 1042/1046/1050 facets with a parent_deal_id whose deal has a contact_id must not have null contact_id.
	var missingContact int
	if err := e.Pool.QueryRow(ctx, `
		select count(*)
		from app.crm_application_facets f
		join app.crm_application_facets d on d.entity_type_id = 2 and d.record_id = f.parent_deal_id
		where f.entity_type_id <> 2 and f.contact_id is null and d.contact_id is not null`).Scan(&missingContact); err != nil {
		t.Fatal(err)
	}
	if missingContact != 0 {
		t.Fatalf("expected 0 SPA facets missing inherited contact_id, got %d", missingContact)
	}

	// BackfillFacets recovers partial deletion idempotently and removes orphans.
	e.Exec(t, `delete from app.crm_application_facets where record_id in (select record_id from app.crm_application_facets limit 3)`)
	e.Exec(t, `insert into app.crm_application_facets (entity_type_id, record_id, category_id) values (2, 999999991, 7) on conflict do nothing`)
	if err := crmsync.BackfillFacets(ctx, e.Pool); err != nil {
		t.Fatalf("BackfillFacets: %v", err)
	}
	var after int
	if err := e.Pool.QueryRow(ctx, `select count(*) from app.crm_application_facets`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != liveJourney {
		t.Fatalf("after backfill count = %d, want %d", after, liveJourney)
	}
	// Running BackfillFacets twice converges cleanly.
	if err := crmsync.BackfillFacets(ctx, e.Pool); err != nil {
		t.Fatalf("second BackfillFacets: %v", err)
	}

	// Stale older copy never overwrites newer facet stage_id.
	var id int64
	if err := e.Pool.QueryRow(ctx, `select min(id) from app.crm_records where entity_type_id = 2 and deleted_at is null`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `update app.crm_records set updated_at = now() + interval '1 day', fields = jsonb_set(fields, '{stageId}', '"TEST:NEW"') where entity_type_id = 2 and id = $1`, id)
	e.Exec(t, `update app.crm_application_facets set stage_id = 'TEST:NEW', source_updated_at = now() + interval '1 day' where entity_type_id = 2 and record_id = $1`, id)
	e.Exec(t, `update app.crm_sync_state set checked_at = now() - interval '2 hours' where entity_type_id = 2`)
	e.run(t)
	var stage string
	if err := e.Pool.QueryRow(ctx, `select stage_id from app.crm_application_facets where entity_type_id = 2 and record_id = $1`, id).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	if stage != "TEST:NEW" {
		t.Fatalf("stale sync overwrote facet stage_id = %q, want TEST:NEW", stage)
	}

	// Soft-deleted record removes facet during BackfillFacets.
	e.Exec(t, `update app.crm_records set deleted_at = now() where entity_type_id = 2 and id = $1`, id)
	if err := crmsync.BackfillFacets(ctx, e.Pool); err != nil {
		t.Fatal(err)
	}
	var stillThere bool
	if err := e.Pool.QueryRow(ctx, `select exists(select 1 from app.crm_application_facets where entity_type_id = 2 and record_id = $1)`, id).Scan(&stillThere); err != nil {
		t.Fatal(err)
	}
	if stillThere {
		t.Fatalf("deleted record facet was not removed")
	}
}

func TestResolveSchoolsFromFields(t *testing.T) {
	snapFields := crm.Snapshot().Fields["2"]
	listOpts := map[int]map[string]string{}
	for code, def := range snapFields {
		if def == nil || def.IblockID == 0 {
			continue
		}
		switch code {
		case "UF_CRM_1785406192":
			listOpts[def.IblockID] = map[string]string{"10": "Gachon University", "99": "Бусад / Сургуулийн нэр бичих/"}
		case "UF_CRM_1785639619":
			listOpts[def.IblockID] = map[string]string{"20": "Сургууль сонгоогүй", "30": "Gachon University"}
		}
	}
	fields := map[string]any{
		"UF_CRM_1785406192": "10",
		"UF_CRM_1785639619": "20",
		"UF_CRM_1785639651": "99",
		"UF_CRM_1785639689": "30",
	}
	got := crm.ResolveSchoolsFromFields(2, fields, nil, listOpts)
	if len(got) != 1 || got[0] != "Gachon University" {
		t.Fatalf("expected deduplicated [Gachon University], got %v", got)
	}
}

// A change saved in the dashboard is in the facets at once, also while Bitrix24 is away: the chat inbox filters by them.
func TestFacetsFollowASaveAtOnce(t *testing.T) {
	s := openSaver(t, "fields")
	s.bx.set("dead")
	facet := func() string {
		return get[string](t, s.env, `select title from app.crm_application_facets where entity_type_id = 2 and record_id = `+strconv.FormatInt(s.id, 10))
	}
	before := facet()
	s.edit(t, "TITLE", "saved here")
	if got := facet(); got != "saved here" || got == before {
		t.Fatalf("facet after a save: %q (before %q)", got, before)
	}
}

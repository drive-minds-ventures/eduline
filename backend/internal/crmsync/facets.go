package crmsync

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
)

const facetBatchSize = 500

// facetTypes are the journey entity types projected into app.crm_application_facets.
var facetTypes = []int{2, 1038, 1042, 1046, 1050}

// schoolFacetTypes are re-projected whenever iblock lists or field definitions refresh.
var schoolFacetTypes = []int{2, 1042, 1046, 1050}

func isFacetType(et int) bool { return slices.Contains(facetTypes, et) }

type savedRow struct {
	id        int64
	fields    []byte
	updatedAt time.Time
}

type refMaps struct {
	listOpts   map[int]map[string]string
	fieldItems map[int]map[string]map[string]string
}

type schoolCanon struct {
	key  string
	name string
}

type schoolDir map[string]schoolCanon

func (d schoolDir) canonicalize(raw string) (key, name string) {
	raw = strings.TrimSpace(raw)
	norm := crm.NormalizeSchoolName(raw)
	if c, ok := d[norm]; ok {
		return c.key, c.name
	}
	return norm, raw
}

type facetQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadSchoolDir(ctx context.Context, q facetQuerier) (schoolDir, error) {
	rows, err := q.Query(ctx, `select slug, name, coalesce(name_ko, ''), match_names from app.schools`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dir := schoolDir{}
	for rows.Next() {
		var slug, name, nameKo string
		var matches []string
		if err := rows.Scan(&slug, &name, &nameKo, &matches); err != nil {
			return nil, err
		}
		c := schoolCanon{key: slug, name: name}
		for _, alias := range append([]string{name, nameKo}, matches...) {
			if n := crm.NormalizeSchoolName(alias); n != "" {
				if _, exists := dir[n]; !exists {
					dir[n] = c
				}
			}
		}
	}
	return dir, rows.Err()
}

func loadRefMaps(ctx context.Context, q facetQuerier) (refMaps, error) {
	rows, err := q.Query(ctx, `select key, data from app.crm_reference where key like 'list:%' or key like 'fields:%'`)
	if err != nil {
		return refMaps{}, err
	}
	defer rows.Close()
	out := refMaps{
		listOpts:   map[int]map[string]string{},
		fieldItems: map[int]map[string]map[string]string{},
	}
	for rows.Next() {
		var k string
		var data []byte
		if err := rows.Scan(&k, &data); err != nil {
			return refMaps{}, err
		}
		if rawID, ok := strings.CutPrefix(k, "list:"); ok {
			id, err := strconv.Atoi(rawID)
			if err != nil {
				continue
			}
			var items []struct {
				ID   json.RawMessage `json:"ID"`
				Name string          `json:"NAME"`
			}
			if err := json.Unmarshal(data, &items); err != nil {
				continue
			}
			m := make(map[string]string, len(items))
			for _, it := range items {
				optID := strings.Trim(string(it.ID), `" `)
				if optID != "" && it.Name != "" {
					m[optID] = it.Name
				}
			}
			out.listOpts[id] = m
		} else if rawET, ok := strings.CutPrefix(k, "fields:"); ok {
			et, err := strconv.Atoi(rawET)
			if err != nil {
				continue
			}
			var body struct {
				Fields map[string]struct {
					UpperName string `json:"upperName"`
					Items     []struct {
						ID    json.RawMessage `json:"ID"`
						Value string          `json:"VALUE"`
					} `json:"items"`
				} `json:"fields"`
			}
			if err := json.Unmarshal(data, &body); err != nil {
				continue
			}
			fm := map[string]map[string]string{}
			for fk, fv := range body.Fields {
				if len(fv.Items) == 0 {
					continue
				}
				code := fv.UpperName
				if code == "" {
					code = fk
				}
				im := make(map[string]string, len(fv.Items))
				for _, it := range fv.Items {
					optID := strings.Trim(string(it.ID), `" `)
					if optID != "" {
						im[optID] = it.Value
					}
				}
				fm[code] = im
			}
			out.fieldItems[et] = fm
		}
	}
	return out, rows.Err()
}

func jsonInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	default:
		return 0
	}
}

func jsonStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func projectRowsTx(ctx context.Context, tx pgx.Tx, et int, updated []savedRow, missing []int64, refs refMaps, dir schoolDir) error {
	if !isFacetType(et) {
		return nil
	}
	whereCols := crm.WhereFieldsFor(et)
	dealContacts := map[int64]int64{}
	var neededDeals []int64

	type parsedFacet struct {
		id              int64
		contactID       int64
		parentDealID    int64
		categoryID      int
		stageID         string
		assignedByID    *int64
		title           string
		schoolKeys      []string
		schoolNames     []string
		whereJSON       []byte
		sourceUpdatedAt time.Time
	}
	parsed := make([]parsedFacet, 0, len(updated))
	for _, r := range updated {
		var fields map[string]any
		if err := json.Unmarshal(r.fields, &fields); err != nil {
			continue
		}
		f := parsedFacet{
			id:              r.id,
			contactID:       jsonInt64(fields["contactId"]),
			parentDealID:    jsonInt64(fields["parentId2"]),
			categoryID:      int(jsonInt64(fields["categoryId"])),
			stageID:         jsonStr(fields["stageId"]),
			title:           jsonStr(fields["title"]),
			sourceUpdatedAt: r.updatedAt,
		}
		if a := jsonInt64(fields["assignedById"]); a > 0 {
			f.assignedByID = &a
		}
		if et != deal && f.contactID == 0 && f.parentDealID > 0 {
			neededDeals = append(neededDeals, f.parentDealID)
		}
		rawSchools := crm.ResolveSchoolsFromFields(et, fields, refs.fieldItems[et], refs.listOpts)
		seenKeys := map[string]bool{}
		f.schoolKeys = make([]string, 0, len(rawSchools))
		f.schoolNames = make([]string, 0, len(rawSchools))
		for _, rs := range rawSchools {
			k, nm := dir.canonicalize(rs)
			if k == "" || seenKeys[k] {
				continue
			}
			seenKeys[k] = true
			f.schoolKeys = append(f.schoolKeys, k)
			f.schoolNames = append(f.schoolNames, nm)
		}
		if len(whereCols) > 0 {
			wm := map[string]any{}
			for _, col := range whereCols {
				if val, ok := fields[col]; ok {
					wm[col] = val
				}
			}
			f.whereJSON, _ = json.Marshal(wm)
		} else {
			f.whereJSON = []byte("{}")
		}
		parsed = append(parsed, f)
	}

	if len(neededDeals) > 0 {
		rows, err := tx.Query(ctx, `
			select id, nullif(fields->>'contactId', '')::bigint
			from app.crm_records
			where entity_type_id = 2 and id = any($1) and deleted_at is null`, neededDeals)
		if err != nil {
			return err
		}
		for rows.Next() {
			var did int64
			var cid *int64
			if err := rows.Scan(&did, &cid); err != nil {
				rows.Close()
				return err
			}
			if cid != nil && *cid > 0 {
				dealContacts[did] = *cid
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	if len(parsed) > 0 {
		n := len(parsed)
		recIDs := make([]int64, n)
		contactIDs := make([]*int64, n)
		parentIDs := make([]*int64, n)
		catIDs := make([]int32, n)
		stageIDs := make([]string, n)
		assignedIDs := make([]*int64, n)
		titles := make([]string, n)
		schoolKeysJSON := make([]string, n)
		schoolNamesJSON := make([]string, n)
		whereJSONs := make([]string, n)
		sourceUpdatedAts := make([]time.Time, n)

		var dealBackfillIDs, dealBackfillContacts []int64
		for i, f := range parsed {
			if et != deal && f.contactID == 0 && f.parentDealID > 0 {
				f.contactID = dealContacts[f.parentDealID]
			}
			recIDs[i] = f.id
			if f.contactID > 0 {
				c := f.contactID
				contactIDs[i] = &c
				if et == deal {
					dealBackfillIDs = append(dealBackfillIDs, f.id)
					dealBackfillContacts = append(dealBackfillContacts, c)
				}
			}
			if f.parentDealID > 0 {
				p := f.parentDealID
				parentIDs[i] = &p
			}
			catIDs[i] = int32(f.categoryID)
			stageIDs[i] = f.stageID
			assignedIDs[i] = f.assignedByID
			titles[i] = f.title
			skB, _ := json.Marshal(f.schoolKeys)
			snB, _ := json.Marshal(f.schoolNames)
			schoolKeysJSON[i] = string(skB)
			schoolNamesJSON[i] = string(snB)
			whereJSONs[i] = string(f.whereJSON)
			sourceUpdatedAts[i] = f.sourceUpdatedAt
		}

		if _, err := tx.Exec(ctx, `
			insert into app.crm_application_facets
				(entity_type_id, record_id, contact_id, parent_deal_id, category_id, stage_id, assigned_by_id,
				 title, school_keys, school_names, where_values, source_updated_at, updated_at)
			select
				$1,
				r.record_id,
				r.contact_id,
				r.parent_deal_id,
				r.category_id,
				r.stage_id,
				r.assigned_by_id,
				r.title,
				coalesce(array(select jsonb_array_elements_text(r.school_keys::jsonb)), '{}'::text[]),
				coalesce(array(select jsonb_array_elements_text(r.school_names::jsonb)), '{}'::text[]),
				r.where_values::jsonb,
				r.source_updated_at,
				now()
			from unnest(
				$2::bigint[], $3::bigint[], $4::bigint[], $5::int[], $6::text[], $7::bigint[],
				$8::text[], $9::text[], $10::text[], $11::text[], $12::timestamptz[]
			) as r(record_id, contact_id, parent_deal_id, category_id, stage_id, assigned_by_id,
			       title, school_keys, school_names, where_values, source_updated_at)
			on conflict (entity_type_id, record_id) do update set
				contact_id = excluded.contact_id,
				parent_deal_id = excluded.parent_deal_id,
				category_id = excluded.category_id,
				stage_id = excluded.stage_id,
				assigned_by_id = excluded.assigned_by_id,
				title = excluded.title,
				school_keys = excluded.school_keys,
				school_names = excluded.school_names,
				where_values = excluded.where_values,
				source_updated_at = excluded.source_updated_at,
				updated_at = now()
			where excluded.source_updated_at >= app.crm_application_facets.source_updated_at`,
			et, recIDs, contactIDs, parentIDs, catIDs, stageIDs, assignedIDs,
			titles, schoolKeysJSON, schoolNamesJSON, whereJSONs, sourceUpdatedAts); err != nil {
			return err
		}

		if et == deal && len(dealBackfillIDs) > 0 {
			if _, err := tx.Exec(ctx, `
				update app.crm_application_facets f
				set contact_id = d.contact_id, updated_at = now()
				from unnest($1::bigint[], $2::bigint[]) as d(deal_id, contact_id)
				where f.entity_type_id <> 2 and f.parent_deal_id = d.deal_id and f.contact_id is null`,
				dealBackfillIDs, dealBackfillContacts); err != nil {
				return err
			}
		}
	}

	if len(missing) > 0 {
		if _, err := tx.Exec(ctx, `delete from app.crm_application_facets where entity_type_id = $1 and record_id = any($2)`, et, missing); err != nil {
			return err
		}
	}
	return nil
}

// projectNow brings the facets of records just changed or made in the dashboard up to date in the same transaction, so
// what is filtered by stage or university (the chat inbox, the files) doesn't wait for Bitrix24's answer.
func projectNow(ctx context.Context, tx pgx.Tx, et int, ids ...int64) error {
	if !isFacetType(et) {
		return nil
	}
	rows, err := tx.Query(ctx, `select id, fields, updated_at from app.crm_records
		where entity_type_id = $1 and id = any($2) and deleted_at is null`, et, ids)
	if err != nil {
		return err
	}
	changed, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (out savedRow, err error) {
		err = r.Scan(&out.id, &out.fields, &out.updatedAt)
		return out, err
	})
	if err != nil || len(changed) == 0 {
		return err
	}
	refs, err := loadRefMaps(ctx, tx)
	if err != nil {
		return err
	}
	dir, err := loadSchoolDir(ctx, tx)
	if err != nil {
		return err
	}
	return projectRowsTx(ctx, tx, et, changed, nil, refs, dir)
}

// reprojectAllFacets refreshes facets for the given entity types strictly from local Postgres tables in chunks.
func (s *Sync) reprojectAllFacets(ctx context.Context, ets []int) error {
	refs, err := loadRefMaps(ctx, s.d.DB)
	if err != nil {
		return err
	}
	dir, err := loadSchoolDir(ctx, s.d.DB)
	if err != nil {
		return err
	}
	for _, et := range ets {
		if !isFacetType(et) {
			continue
		}
		var lastID int64
		for {
			rows, err := s.d.DB.Query(ctx, `
				select id, fields, updated_at
				from app.crm_records
				where entity_type_id = $1 and deleted_at is null and id > $2
				order by id
				limit $3`, et, lastID, facetBatchSize)
			if err != nil {
				return err
			}
			var batch []savedRow
			for rows.Next() {
				var r savedRow
				if err := rows.Scan(&r.id, &r.fields, &r.updatedAt); err != nil {
					rows.Close()
					return err
				}
				batch = append(batch, r)
				lastID = r.id
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if len(batch) == 0 {
				break
			}
			if err := pgx.BeginFunc(ctx, s.d.DB, func(tx pgx.Tx) error {
				return projectRowsTx(ctx, tx, et, batch, nil, refs, dir)
			}); err != nil {
				return err
			}
			if len(batch) < facetBatchSize {
				break
			}
		}
	}
	return nil
}

// BackfillFacets removes orphan facets for deleted/missing crm_records rows and fills any live rows missing a facet.
// Idempotent: safe to run repeatedly on startup or after partial imports.
func BackfillFacets(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		delete from app.crm_application_facets f
		where not exists (
			select 1 from app.crm_records r
			where r.entity_type_id = f.entity_type_id and r.id = f.record_id and r.deleted_at is null
		)`); err != nil {
		return err
	}
	refs, err := loadRefMaps(ctx, pool)
	if err != nil {
		return err
	}
	dir, err := loadSchoolDir(ctx, pool)
	if err != nil {
		return err
	}
	for _, et := range facetTypes {
		var lastID int64
		for {
			rows, err := pool.Query(ctx, `
				select r.id, r.fields, r.updated_at
				from app.crm_records r
				where r.entity_type_id = $1 and r.deleted_at is null and r.id > $2
					and not exists (
						select 1 from app.crm_application_facets f
						where f.entity_type_id = r.entity_type_id and f.record_id = r.id
					)
				order by r.id
				limit $3`, et, lastID, facetBatchSize)
			if err != nil {
				return err
			}
			var batch []savedRow
			for rows.Next() {
				var r savedRow
				if err := rows.Scan(&r.id, &r.fields, &r.updatedAt); err != nil {
					rows.Close()
					return err
				}
				batch = append(batch, r)
				lastID = r.id
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if len(batch) == 0 {
				break
			}
			if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				return projectRowsTx(ctx, tx, et, batch, nil, refs, dir)
			}); err != nil {
				return err
			}
			if len(batch) < facetBatchSize {
				break
			}
		}
	}
	return nil
}

package crm

// The students of the dashboard's search box (modules/search): names as people type them (platform/find), phones in any
// form, e-mails, the student code and the contract number. Only what every reader of the record sees is searched: a name,
// a phone, an e-mail, a title, a code. Passport, bank and other sensitive fields are not in here for anyone, so a hit
// can't give one away. Who may see a hit is asked of the record as it is now (CanRead), never of the names kept in memory.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/find"
)

// FoundStudent is a person the search found, with the records of theirs the asker may open.
type FoundStudent struct {
	Key     string        `json:"key"`
	Name    string        `json:"name"`
	Phone   string        `json:"phone"`
	Email   string        `json:"email"`
	Matched string        `json:"matched"` // what else than the name was found: the contract number, the code, a second phone
	Records []FoundRecord `json:"records"` // the one to open first: where the student is now
	Score   float64       `json:"score"`
}

type FoundRecord struct {
	EntityTypeID int    `json:"entityTypeId"`
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	StageID      string `json:"stageId"`
	CategoryID   int    `json:"categoryId"`
	AssignedByID *int64 `json:"assignedById"`
	contact      int64
	updated      string
}

const (
	recordsShown = 4
	namesFresh   = 2 * time.Second  // how old the names in memory may be
	namesWhole   = 15 * time.Minute // and how often all of them are read again
	numbersTried = 500
)

/* ───────────── the names, in memory ───────────── */

// peopleIndex keeps every contact's name, phones and e-mails, because a name with a letter wrong can't be looked up in
// the database. A few thousand names take about a millisecond to go through.
type peopleIndex struct {
	mu      sync.RWMutex
	people  map[int64]*find.Person
	checked time.Time // when it was last brought up to date
	whole   time.Time // when it was last read in full
	seen    time.Time // the database's clock then
}

func (m *Module) loadPeople(ctx context.Context) error {
	x := m.people
	x.mu.RLock()
	fresh := time.Since(x.checked) < namesFresh
	x.mu.RUnlock()
	if fresh {
		return nil
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if time.Since(x.checked) < namesFresh {
		return nil
	}
	// The next letter typed cancels the request; the names are for everyone's.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	all := time.Since(x.whole) > namesWhole
	var now time.Time
	if err := m.d.DB.QueryRow(ctx, `select now()`).Scan(&now); err != nil {
		return err
	}
	// A change saved here first stands on the copy without a new synced_at until Bitrix24 has it (crmsync, overlay).
	rows, err := m.d.DB.Query(ctx, `select r.id, r.deleted_at is not null, concat_ws(' ', r.fields->>'LAST_NAME', r.fields->>'NAME'),
			coalesce(r.fields->>'SECOND_NAME', ''), array(select x->>'VALUE' from jsonb_path_query(r.fields, '$.PHONE[*]') x where x->>'VALUE' <> ''),
			array(select x->>'VALUE' from jsonb_path_query(r.fields, '$.EMAIL[*]') x where x->>'VALUE' <> '')
		from app.crm_records r where r.entity_type_id = 3 and ($1 or r.synced_at > $2
			or r.id in (select item_id from app.crm_unsent where entity_type_id = 3 and status = 'waiting'))`, all, x.seen.Add(-time.Minute))
	if err != nil {
		return err
	}
	defer rows.Close()
	if all || x.people == nil {
		x.people = map[int64]*find.Person{}
	}
	for rows.Next() {
		var id int64
		var gone bool
		var name, second string
		var phones, emails []string
		if err := rows.Scan(&id, &gone, &name, &second, &phones, &emails); err != nil {
			return err
		}
		if gone {
			delete(x.people, id)
			continue
		}
		x.people[id] = find.NewPerson(strings.Join(strings.Fields(name), " "), second, phones, emails)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	x.checked, x.seen = time.Now(), now
	if all {
		x.whole = x.checked
	}
	return nil
}

/* ───────────── the search ───────────── */

type hit struct {
	score   float64
	matched string
}

// FindStudents finds the people this person may open a record of, the best hit first; more says there are others.
func (m *Module) FindStudents(ctx context.Context, p Persona, q string, limit int) (found []FoundStudent, more bool, err error) {
	sq := find.ParsePerson(q)
	contacts := map[int64]hit{}
	byRecord := map[[2]int64]hit{} // found by the record itself: its title, code or contract number
	inCopy := m.copy.Copied(ctx, [][2]int{{3, 0}, {2, 7}})
	if inCopy {
		if err := m.loadPeople(ctx); err != nil {
			return nil, false, err
		}
		m.people.mu.RLock()
		for id, x := range m.people.people {
			if s, at := sq.Score(x); s > 0 {
				contacts[id] = hit{s, at}
			}
		}
		m.people.mu.RUnlock()
		if err := m.findNumbers(ctx, p, sq, byRecord); err != nil {
			return nil, false, err
		}
		if err := m.findTitles(ctx, p, sq, byRecord); err != nil {
			return nil, false, err
		}
		if err := m.findAccounts(ctx, sq, contacts); err != nil {
			return nil, false, err
		}
	}
	records, err := m.readable(ctx, p, contacts, byRecord)
	if err != nil {
		return nil, false, err
	}
	out := map[string]*FoundStudent{}
	put := func(r FoundRecord, h hit, name, phone, email string) {
		key := fmt.Sprintf("%d:%d", r.EntityTypeID, r.ID)
		if r.contact != 0 {
			key = fmt.Sprintf("c%d", r.contact)
		}
		s := out[key]
		if s == nil {
			s = &FoundStudent{Key: key, Name: cmp.Or(name, r.Title), Phone: phone, Email: email, Records: []FoundRecord{}}
			out[key] = s
		}
		if h.score > s.Score {
			s.Score, s.Matched = h.score, h.matched
		}
		if !slices.ContainsFunc(s.Records, func(x FoundRecord) bool { return x.EntityTypeID == r.EntityTypeID && x.ID == r.ID }) {
			s.Records = append(s.Records, r)
		}
	}
	m.people.mu.RLock()
	for _, r := range records {
		h := contacts[r.contact]
		if b := byRecord[[2]int64{int64(r.EntityTypeID), r.ID}]; b.score > h.score {
			h = b
		}
		var name, phone, email string
		if x := m.people.people[r.contact]; x != nil {
			name, phone, email = x.Name, oneOf(x.Phones), oneOf(x.Emails)
		}
		put(r, h, name, phone, email)
	}
	m.people.mu.RUnlock()
	// Whoever our copy doesn't have: everyone while there is no copy, and the Customer Center's callers for its people.
	if !inCopy || slices.Contains(p.Teams, "cc") {
		rows, err := m.searchRows(ctx, p, q)
		if err != nil {
			return nil, false, err
		}
		for _, r := range rows {
			rec := FoundRecord{EntityTypeID: r.EntityTypeID, ID: r.ID, Title: str(r.Title), StageID: r.StageID, CategoryID: r.CategoryID, AssignedByID: r.AssignedByID, updated: str(r.UpdatedTime)}
			x := find.NewPerson(titleName(rec.Title), "", nil, nil)
			if c := r.Contact; c != nil {
				rec.contact = c.ID
				x = find.NewPerson(c.Name, "", some(c.Phone), some(c.Email))
			}
			s, at := sq.Score(x)
			put(rec, hit{max(s, find.Weak), at}, x.Name, oneOf(x.Phones), oneOf(x.Emails))
		}
	}
	portal := m.portalNow(ctx, false)
	best := 0.0
	for _, s := range out {
		best = max(best, s.Score)
	}
	found = []FoundStudent{}
	for _, s := range out {
		if !find.Keep(s.Score, best) {
			continue
		}
		if s.Matched == s.Phone || strings.EqualFold(s.Matched, s.Name) {
			s.Matched = "" // the line shows it already
		}
		slices.SortFunc(s.Records, func(a, b FoundRecord) int {
			return cmp.Or(cmp.Compare(rank(portal, a), rank(portal, b)), cmp.Compare(b.updated, a.updated))
		})
		s.Records = s.Records[:min(len(s.Records), recordsShown)]
		found = append(found, *s)
	}
	slices.SortFunc(found, func(a, b FoundStudent) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(rank(portal, a.Records[0]), rank(portal, b.Records[0])), cmp.Compare(b.Records[0].updated, a.Records[0].updated), cmp.Compare(a.Key, b.Key))
	})
	if len(found) > limit {
		found, more = found[:limit], true
	}
	return found, more, nil
}

func some(v string) []string {
	if v == "" {
		return nil
	}
	return []string{v}
}

func oneOf(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// rank: a record still under way before a finished one, and a finished one before a lost one.
func rank(p *LivePortal, r FoundRecord) int {
	if s := p.StageOf(r.StageID); s != nil && s.Semantics == "success" {
		return 1
	} else if s != nil && s.Semantics == "failure" {
		return 2
	}
	return 0
}

// ownOnly is the person whose own students are all the asker may read, nil for anyone who reads others' too. It keeps
// a search with many hits from being filled with students they can't open; CanRead decides all the same.
func ownOnly(p Persona) *int64 {
	if EditsAll(p) || p.BitrixUserID == nil || slices.ContainsFunc(ScopesFor(p), func(s Scope) bool { return !s.Own && s.EntityTypeID != spSeasons }) {
		return nil
	}
	return p.BitrixUserID
}

// readable: the records of these people, and the ones found by themselves, that this person may open.
func (m *Module) readable(ctx context.Context, p Persona, contacts map[int64]hit, byRecord map[[2]int64]hit) ([]FoundRecord, error) {
	if len(contacts)+len(byRecord) == 0 {
		return nil, nil
	}
	types := searchTypes(p)
	ids, texts := make([]int64, 0, len(contacts)), make([]string, 0, len(contacts))
	for id := range contacts {
		ids, texts = append(ids, id), append(texts, fmt.Sprint(id))
	}
	var ets, recs []int64
	for k := range byRecord {
		ets, recs = append(ets, k[0]), append(recs, k[1])
	}
	where := []string{}
	for _, t := range types {
		where = append(where, whereFields[t]...)
	}
	// The other records of someone found by one (their contract number, say) come along: k is by contact.
	rows, err := m.d.DB.Query(ctx, `with named as (select unnest($4::bigint[]) et, unnest($5::bigint[]) id),
		people as (select unnest($2::bigint[]) id union select f.contact_id from app.crm_application_facets f join named n on n.et = f.entity_type_id and n.id = f.record_id where f.contact_id is not null),
		k as (select f.entity_type_id et, f.record_id id, f.contact_id contact from app.crm_application_facets f where f.contact_id in (select id from people)
			union select r.entity_type_id, r.id, (r.fields->>'contactId')::bigint from app.crm_records r
				where r.entity_type_id = any($1) and r.fields->>'contactId' = any($3)
			union select n.et, n.id, coalesce(f.contact_id, 0) from named n left join app.crm_application_facets f on f.entity_type_id = n.et and f.record_id = n.id)
		select k.et, k.id, k.contact, jsonb_build_object('title', r.fields->'title', 'stageId', r.fields->'stageId', 'categoryId', r.fields->'categoryId',
			'assignedById', r.fields->'assignedById', 'updatedTime', r.fields->'updatedTime')
			|| coalesce((select jsonb_object_agg(x, r.fields->x) from unnest($6::text[]) x), '{}')
		from k join app.crm_records r on r.entity_type_id = k.et and r.id = k.id
		where r.deleted_at is null and k.et = any($1)`, types, ids, texts, ets, recs, where)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FoundRecord{}
	for rows.Next() {
		r := FoundRecord{}
		var it item
		if err := rows.Scan(&r.EntityTypeID, &r.ID, &r.contact, &it); err != nil {
			return nil, err
		}
		ref := refOf(r.EntityTypeID, it)
		if !CanRead(p, ref) || (r.EntityTypeID == 2 && ref.CategoryID == bitrix.PipelineCustomerCenter && !slices.Contains(p.Teams, "cc")) {
			continue
		}
		r.Title, r.StageID, r.CategoryID, r.AssignedByID, r.updated = str(it["title"]), ref.StageID, ref.CategoryID, ref.AssignedByID, str(it["updatedTime"])
		out = append(out, r)
	}
	return out, rows.Err()
}

// findNumbers looks for contract numbers (D2KR2709-000001, 2026/12345, 2026/1305), as the table shows them, and the code the
// Seoul team gives a student.
func (m *Module) findNumbers(ctx context.Context, p Persona, q find.PersonQuery, into map[[2]int64]hit) error {
	text := strings.ToLower(strings.Join(strings.Fields(q.Text), ""))
	if q.Email != "" || len(text) < 3 || !strings.ContainsAny(text, "0123456789") {
		return nil
	}
	rows, err := m.d.DB.Query(ctx, `select x.deal, x.number from (
			select d.deal_id as deal, d.code as number from app.contract_app_documents d where d.code ilike $1
			union all select coalesce(i.own_id, b.deal_id), n.number from app.contract_bitrix_numbers b
				left join app.crm_ids i on i.entity_type_id = 2 and i.bitrix_id = b.deal_id
				cross join lateral (values (b.number), (to_char(b.made_at at time zone 'Asia/Ulaanbaatar', 'YYYY') || '/' || b.deal_id)) n(number) where n.number ilike $1
			union all select v.deal_id, v.value from app.crm_own_values v where v.field = any($2) and v.value ilike $1) x
		join app.crm_application_facets f on f.entity_type_id = 2 and f.record_id = x.deal
		where $3::bigint is null or f.assigned_by_id = $3
		order by lower(x.number) = $4 desc, x.deal desc limit $5`,
		"%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text)+"%", []string{ownCode, ownContractNo}, ownOnly(p), text, numbersTried)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var deal int64
		var number string
		if err := rows.Scan(&deal, &number); err != nil {
			return err
		}
		h := hit{0.82, number}
		switch n := strings.ToLower(number); {
		case n == text:
			h.score = 1
		case strings.HasPrefix(n, text):
			h.score = 0.92
		}
		if k := [2]int64{2, deal}; h.score > into[k].score {
			into[k] = h
		}
	}
	return rows.Err()
}

// titleName: "Н. Энхжин — 2. ВИЗ МЭДҮҮЛЭХ" is the student's name; the rest is the pipeline's, which a search for "виз"
// would find every one of.
func titleName(title string) string {
	name, _, _ := strings.Cut(title, " — ")
	return name
}

// findTitles: a deal is sometimes named otherwise than its student, or has no contact at all.
func (m *Module) findTitles(ctx context.Context, p Persona, q find.PersonQuery, into map[[2]int64]hit) error {
	words := strings.Fields(q.Text)
	if q.Words.Empty() || len(words) == 0 {
		return nil
	}
	for i, w := range words {
		words[i] = "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w) + "%"
	}
	rows, err := m.d.DB.Query(ctx, `select f.entity_type_id, f.record_id, f.title from app.crm_application_facets f
		where f.title ilike all($1) and ($2::bigint is null or f.assigned_by_id = $2) order by f.source_updated_at desc limit $3`, words, ownOnly(p), numbersTried)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k [2]int64
		var title string
		if err := rows.Scan(&k[0], &k[1], &title); err != nil {
			return err
		}
		name := titleName(title)
		if s := q.Words.Score(find.Text(name, 0.75)); s > into[k].score {
			into[k] = hit{s, name}
		}
	}
	return rows.Err()
}

// findAccounts: the phone and e-mail a student signed up in the app with, when their card has others.
func (m *Module) findAccounts(ctx context.Context, q find.PersonQuery, into map[int64]hit) error {
	if q.Email == "" && len(q.Phones) == 0 {
		return nil
	}
	rows, err := m.d.DB.Query(ctx, `select s.bitrix_contact_id, case when $1 <> '' then a.email else a.phone end
		from app.students s join app.accounts a on a.id = s.account_id and a.deleted_at is null
		where s.bitrix_contact_id is not null and case when $1 <> '' then strpos(lower(coalesce(a.email, '')), $1) > 0
			else exists (select 1 from unnest($2::text[]) d where strpos(regexp_replace(coalesce(a.phone, ''), '\D', '', 'g'), d) > 0) end`, q.Email, append([]string{}, q.Phones...))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var contact int64
		var at string
		if err := rows.Scan(&contact, &at); err != nil {
			return err
		}
		if into[contact].score < 0.85 {
			into[contact] = hit{0.85, at}
		}
	}
	return rows.Err()
}

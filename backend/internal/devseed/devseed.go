// Package devseed fills a database with demo and test data: the demo students the student app's login screen
// offers, test accounts at each journey step, a demo guardian, sample training data and posts. Every function is
// safe to re-run. The `eduline seed-*` commands (cmd/eduline) call it; only TestStudents is allowed in prod.
package devseed

import (
	"context"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/contracts"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// Demo creates the demo students the login screen offers (apps/student/src/data/mock/users.ts) and the
// dashboard@example.com staff account the dashboard signs in with in docker compose (all with password demo1234).
// Safe to re-run. Bitrix linking follows the normal job (skipped unless BITRIX_WRITE_ENABLED).
func Demo(ctx context.Context, d *deps.Deps) error {
	if d.Config.BitrixDemo {
		// Copies of the demo portal's old placeholder text: the contracts' own files (contractdoc) count instead.
		if _, err := d.DB.Exec(ctx, `delete from app.contract_templates where template_id = any('{53,55,61,63}')`); err != nil {
			return err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
	if err != nil {
		return err
	}
	demo := []struct{ email, first, group string }{
		{"test.academy@example.com", "test Тэмүүлэн", "academy"},
		{"test.language@example.com", "test Номин", "language"},
		{"test.higher@example.com", "test Анужин", "higher"},
	}
	for _, u := range demo {
		var id string
		err := d.DB.QueryRow(ctx, `
			with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
			             on conflict do nothing returning id)
			select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
			limit 1`, u.email).Scan(&id)
		if err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
			on conflict (account_id) do update set password_hash = excluded.password_hash`, id, string(hash)); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, group_id) values ($1, $2, $3)
			on conflict (account_id) do nothing`, id, u.first, u.group); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
			on conflict (student_id, group_id) do nothing`, id, u.group); err != nil {
			return err
		}
		fmt.Printf("%-28s %s (%s)\n", u.email, id, u.group)
	}
	// The staff dashboard's service account in docker compose (apps/admin signs in as it, see compose.yaml).
	var dash string
	if err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', 'dashboard@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'dashboard@example.com' and deleted_at is null
		limit 1`).Scan(&dash); err != nil {
		return err
	}
	// Keeps a password someone already set (README's older signup steps used another one).
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do nothing`, dash, string(hash)); err != nil {
		return err
	}
	if err := GrantStaff(ctx, d, "dashboard@example.com", "admin"); err != nil {
		return err
	}
	if err := stageAccounts(ctx, d, string(hash)); err != nil {
		return err
	}
	if err := Training(ctx, d, string(hash)); err != nil {
		return err
	}
	if d.Config.BitrixDemo {
		if err := linkDemoStudents(ctx, d); err != nil {
			return err
		}
		if err := linkStageAccounts(ctx, d); err != nil {
			return err
		}
		if err := demoPrices(ctx, d); err != nil {
			return err
		}
		if err := seedStaff(ctx, d, string(hash)); err != nil {
			return err
		}
	}
	if err := seedKT(ctx, d); err != nil {
		return err
	}
	if err := seedContent(ctx, d, string(hash)); err != nil {
		return err
	}
	if err := seedDocuments(ctx, d, string(hash)); err != nil {
		return err
	}
	// They joined a month ago: a new account isn't shown news from before it (content.sinceJoined), and the sample
	// posts are a few days old.
	_, err = d.DB.Exec(ctx, `update app.accounts set created_at = now() - interval '30 days'
		where email like 'test.%@example.com' and created_at > now() - interval '30 days'`)
	return err
}

// linkDemoStudents: on the made-up demo portal (BITRIX_DEMO=1), ties each demo app student to an open deal
// of their programme so the dashboard shows them in a student card's App tab, and starts their chat with one
// message from the student. Each student keeps the deal they got the first time.
func linkDemoStudents(ctx context.Context, d *deps.Deps) error {
	byGroup := []struct {
		email, hello string
		category     int
	}{
		{"test.academy@example.com", "Сайн байна уу! Хичээлийн хуваарь хэзээ гарах вэ?", 3},                     // Сургалт
		{"test.language@example.com", "Сайн байна уу, визний бичиг баримтаа илгээчихлээ. Шалгаад хэлээрэй.", 5}, // D4
		{"test.higher@example.com", "Сайн байна уу! Сургуулийн хариу хэзээ ирэх вэ?", 7},                        // D2 Mongolia
	}
	for _, u := range byGroup {
		var id string
		var linked *int64
		if err := d.DB.QueryRow(ctx, `select s.account_id::text, s.bitrix_contact_id from app.students s
			join app.accounts a on a.id = s.account_id where lower(a.email) = $1 and a.deleted_at is null`, u.email).
			Scan(&id, &linked); err != nil {
			return err
		}
		if linked == nil {
			if err := linkDemoDeal(ctx, d, id, u.email, u.category, 2, map[string]any{"categoryId": u.category}); err != nil {
				return err
			}
		}
		if err := markDemoDeal(ctx, d, id); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			with c as (insert into app.conversations (student_id, program, consultant_id)
			           -- dashboard@ is their consultant, so they can book meetings (calendar) without the CRM copy
			           values ($1, (select coalesce(group_id, '') from app.students where account_id = $1),
			                   (select id from app.accounts where lower(email) = 'dashboard@example.com' and deleted_at is null))
			           on conflict (student_id, program) do update
			           set consultant_id = coalesce(app.conversations.consultant_id, excluded.consultant_id) returning id)
			insert into app.messages (conversation_id, sender_id, body)
			select c.id, $1, $2 from c where not exists (select 1 from app.messages m where m.conversation_id = c.id)`,
			id, u.hello); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `update app.conversations set last_message_at = coalesce(last_message_at, now())
			where student_id = $1`, id); err != nil {
			return err
		}
	}
	return nil
}

type demoRecord struct {
	ID        int64  `json:"id"`
	ContactID *int64 `json:"contactId"`
	StageID   string `json:"stageId"`
	Title     string `json:"title"`
}

func demoRecords(ctx context.Context, d *deps.Deps, et int, filter map[string]any) ([]demoRecord, error) {
	var page struct {
		Items []demoRecord `json:"items"`
	}
	if err := d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": et, "filter": filter,
		"order": map[string]any{"id": "asc"}}, &page); err != nil {
		return nil, fmt.Errorf("demo portal records: %w", err)
	}
	return page.Items, nil
}

// linkDemoDeal ties the student to the first demo student nobody has yet with a record (a deal, or a smart-process
// item after the contract) that matches filter, and to that student's deal in the pipeline.
func linkDemoDeal(ctx context.Context, d *deps.Deps, id, email string, category, et int, filter map[string]any) error {
	items, err := demoRecords(ctx, d, et, filter)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.ContactID == nil {
			continue
		}
		deal := it.ID
		if et != 2 {
			deals, err := demoRecords(ctx, d, 2, map[string]any{"contactId": *it.ContactID, "categoryId": category})
			if err != nil {
				return err
			}
			if len(deals) == 0 {
				continue
			}
			deal = deals[0].ID
		} else if strings.HasSuffix(it.StageID, ":WON") || strings.HasSuffix(it.StageID, ":LOSE") {
			continue
		}
		tag, err := d.DB.Exec(ctx, `update app.students set bitrix_contact_id = $2, bitrix_deal_id = $3,
			bitrix_status = 'matched', bitrix_linked_at = now(), bitrix_error = null
			where account_id = $1 and bitrix_contact_id is null
			  and not exists (select 1 from app.students where bitrix_contact_id = $2)`, id, *it.ContactID, deal)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if _, err := d.DB.Exec(ctx, `
				update app.student_programs set bitrix_deal_id = $2, updated_at = now()
				where student_id = $1 and group_id = (select group_id from app.students where account_id = $1)`, id, deal); err != nil {
				return err
			}
			fmt.Printf("%-36s linked to demo deal %d (contact %d)\n", email, deal, *it.ContactID)
			return nil
		}
	}
	return fmt.Errorf("no free demo student for %s", email)
}

func unlinkDemo(ctx context.Context, d *deps.Deps, id string) error {
	_, err := d.DB.Exec(ctx, `with s as (update app.students set bitrix_contact_id = null, bitrix_deal_id = null,
			bitrix_status = 'skipped', bitrix_linked_at = null where account_id = $1)
		update app.student_programs set bitrix_deal_id = null where student_id = $1`, id)
	return err
}

// stageRecords: where each step account's demo student is in Bitrix24. Steps 2–5 are the deal's stage (5 is the
// contract); after the contract it is a smart-process item. Сургалт has fewer deal stages than the app has steps.
var stageRecords = map[string]struct {
	category int
	deals    [4]string // steps 2, 3, 4, 5
	et       int
	item     string
}{
	"academy":       {3, [4]string{"C3:NEW", "C3:NEW", "C3:NEW", "C3:UC_OQQN2T"}, 1038, "DT1038_29:UC_0UIEOA"},
	"language":      {5, [4]string{"C5:UC_8O3XVR", "C5:UC_ACIQ3T", "C5:UC_ACIQ3T", "C5:PREPARATION"}, 1042, "DT1042_21:PREPARATION"},
	"university-mn": {7, [4]string{"C7:PREPARATION", "C7:UC_5TDJ46", "C7:UC_5TDJ46", "C7:PREPAYMENT_INVOICE"}, 1046, "DT1046_25:UC_1NFBPZ"},
	"university-kr": {9, [4]string{"C9:PREPARATION", "C9:UC_2V8BP4", "C9:UC_2V8BP4", "C9:EXECUTING"}, 1050, "DT1050_35:NEW"},
}

// linkStageAccounts ties each step account to a demo student at its stage and names that student after the account,
// so staff find it by name or e-mail. The link stays in our database; the demo portal starts over with the server,
// so every start names them again.
func linkStageAccounts(ctx context.Context, d *deps.Deps) error {
	for _, p := range stageProfiles {
		at := stageRecords[p.slug]
		for step := 2; step <= afterContractStep; step++ {
			email := fmt.Sprintf("test.%s.%d@example.com", p.slug, step)
			var id string
			var contact *int64
			read := func() error {
				return d.DB.QueryRow(ctx, `select s.account_id::text, s.bitrix_contact_id from app.students s
					join app.accounts a on a.id = s.account_id where lower(a.email) = $1 and a.deleted_at is null`, email).Scan(&id, &contact)
			}
			if err := read(); err != nil {
				return err
			}
			et, stage := at.et, at.item
			if step < afterContractStep {
				et, stage = 2, at.deals[step-2]
			}
			// The portal starts over with the server, so a link that isn't at its stage now is from other demo data.
			if contact != nil {
				still, err := demoRecords(ctx, d, et, map[string]any{"contactId": *contact, "stageId": stage})
				if err != nil {
					return err
				}
				if len(still) == 0 {
					if err := unlinkDemo(ctx, d, id); err != nil {
						return err
					}
					contact = nil
				}
			}
			if contact == nil {
				if err := linkDemoDeal(ctx, d, id, email, at.category, et, map[string]any{"stageId": stage}); err != nil {
					return err
				}
				if err := read(); err != nil {
					return err
				}
			}
			if err := d.Bitrix.Call(ctx, "crm.contact.update", map[string]any{"id": *contact, "fields": map[string]any{
				"NAME": p.first, "LAST_NAME": fmt.Sprintf("Алхам%d", step),
				"EMAIL": []map[string]string{{"VALUE": email, "VALUE_TYPE": "HOME"}}}}, nil); err != nil {
				return fmt.Errorf("demo portal contact of %s: %w", email, err)
			}
			for _, et := range []int{2, at.et} {
				items, err := demoRecords(ctx, d, et, map[string]any{"contactId": *contact})
				if err != nil {
					return err
				}
				for _, it := range items {
					_, what, _ := strings.Cut(it.Title, " — ")
					if err := d.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": et, "id": it.ID,
						"fields": map[string]any{"title": fmt.Sprintf("[ТЕСТ] %s.%d — %s", p.slug, step, what)}}, nil); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// markDemoDeal puts [ТЕСТ] before the title of the student's demo deal, as a test account's sign-up does. The demo
// portal starts over with the server, so every start does it again.
func markDemoDeal(ctx context.Context, d *deps.Deps, studentID string) error {
	var deal *int64
	if err := d.DB.QueryRow(ctx, `select bitrix_deal_id from app.students where account_id = $1`, studentID).Scan(&deal); err != nil || deal == nil {
		return err
	}
	var page struct {
		Items []struct {
			Title string `json:"title"`
		} `json:"items"`
	}
	if err := d.Bitrix.Call(ctx, "crm.item.list", map[string]any{"entityTypeId": 2, "filter": map[string]any{"id": *deal}}, &page); err != nil {
		return fmt.Errorf("demo portal deal: %w", err)
	}
	// None: the database was linked to another portal before.
	if len(page.Items) == 0 || strings.HasPrefix(page.Items[0].Title, "[ТЕСТ]") {
		return nil
	}
	return d.Bitrix.Call(ctx, "crm.item.update", map[string]any{"entityTypeId": 2, "id": *deal,
		"fields": map[string]any{"title": "[ТЕСТ] " + page.Items[0].Title}}, nil)
}

// TestStudents creates the test students seed-demo does (the 3 demo students and the step accounts), and
// nothing else: no staff (a staff account with a known password would get an admin token from /v1/auth/login),
// no posts, no training data. Off the demo portal they are never linked to Bitrix24 (bitrix_status 'skipped'), so production's
// Bitrix24 writes don't create contacts or deals for them. Allowed in prod, by hand:
// `docker compose exec backend /eduline seed-test-students`. Safe to re-run.
func TestStudents(ctx context.Context, d *deps.Deps) error {
	// An e-mail of ours that belongs to someone else's kind of account (staff, guardian) is left alone.
	emails := []string{"test.academy@example.com", "test.language@example.com", "test.higher@example.com"}
	for _, p := range stageProfiles {
		for step := 2; step <= afterContractStep; step++ {
			emails = append(emails, fmt.Sprintf("test.%s.%d@example.com", p.slug, step))
		}
	}
	var clash string
	err := d.DB.QueryRow(ctx, `select coalesce(string_agg(email, ', '), '') from app.accounts
		where lower(email) = any($1) and kind <> 'student' and deleted_at is null`, emails).Scan(&clash)
	if err != nil {
		return err
	}
	if clash != "" {
		return fmt.Errorf("not a student account, refusing to touch: %s", clash)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
	if err != nil {
		return err
	}
	for _, u := range []struct{ email, first, group string }{
		{"test.academy@example.com", "test Тэмүүлэн", "academy"},
		{"test.language@example.com", "test Номин", "language"},
		{"test.higher@example.com", "test Анужин", "higher"},
	} {
		var id string
		if err := d.DB.QueryRow(ctx, `
			with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
			             on conflict do nothing returning id)
			select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
			limit 1`, u.email).Scan(&id); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
			on conflict (account_id) do update set password_hash = excluded.password_hash`, id, string(hash)); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, group_id, bitrix_status) values ($1, $2, $3, 'skipped')
			on conflict (account_id) do nothing`, id, u.first, u.group); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
			on conflict (student_id, group_id) do nothing`, id, u.group); err != nil {
			return err
		}
		fmt.Printf("%-36s %s (%s)\n", u.email, id, u.group)
	}
	return stageAccounts(ctx, d, string(hash))
}

// stageProfiles: one test account per group and journey step, so each step can be tried without walking
// through the ones before it. Emails test.<slug>.<step>@example.com, password demo1234. The app's login screen
// lists them (apps/student/src/data/mock/users.ts, stageAccounts) and must match these slugs.
var stageProfiles = []struct{ slug, first, group, applyFrom string }{
	{"academy", "test Тэмүүлэн", "academy", "mn"},
	{"language", "test Номин", "language", "mn"},
	{"university-mn", "test Анужин", "higher", "mn"},
	{"university-kr", "test Билгүүн", "higher", "kr"},
}

// afterContractStep is the "step" of the accounts past the contract (test.<slug>.6@example.com): journey step 5
// done, with the demo portal's applications, or the fixed ones of crm/applications_demo.go when not linked.
const afterContractStep = 6

// stageAccounts creates the stage test accounts (steps 2–5, and 6 past the contract) with
// app.students.demo_journey_step set. On the demo portal linkStageAccounts ties each to a made-up student at
// its stage. Elsewhere they get no Bitrix24 link: screens that read Bitrix24 show their "not linked yet" state,
// except the contract, which opens for a step-5 account without a deal (modules/contracts). Safe to re-run (`serve` runs it on
// every start when SEED_DEMO=true): it resets the step but keeps what was done, a signed contract included.
func stageAccounts(ctx context.Context, d *deps.Deps, passwordHash string) error {
	for _, p := range stageProfiles {
		for step := 2; step <= afterContractStep; step++ {
			email := fmt.Sprintf("test.%s.%d@example.com", p.slug, step)
			var id string
			err := d.DB.QueryRow(ctx, `
				with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', $1)
				             on conflict do nothing returning id)
				select id from ins union all select id from app.accounts where lower(email) = $1 and deleted_at is null
				limit 1`, email).Scan(&id)
			if err != nil {
				return err
			}
			if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
				on conflict (account_id) do update set password_hash = excluded.password_hash`, id, passwordHash); err != nil {
				return err
			}
			// Adults, so the contract doesn't ask for a guardian.
			journeyStep, after := min(step, 5), step == afterContractStep
			if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, last_name, birth_date, group_id, apply_from, bitrix_status, demo_journey_step, demo_after_contract)
				values ($1, $2, $3, '2004-05-17', $4, $5, 'skipped', $6, $7)
				on conflict (account_id) do update set group_id = excluded.group_id, apply_from = excluded.apply_from,
					demo_journey_step = excluded.demo_journey_step, demo_after_contract = excluded.demo_after_contract`,
				id, p.first, fmt.Sprintf("Алхам%d", step), p.group, p.applyFrom, journeyStep, after); err != nil {
				return err
			}
			if _, err := d.DB.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, $2, 'active')
				on conflict (student_id, group_id) do nothing`, id, p.group); err != nil {
				return err
			}
			// A demo portal link names a made-up student: on any other portal that id is a real person's.
			if !d.Config.BitrixDemo {
				if err := unlinkDemo(ctx, d, id); err != nil {
					return err
				}
			}
			// From step 3 the universities are chosen: the guide's first two bachelor pages, first programme each; the
			// first is the app's demoChoice (apps/student/src/data/mock/users.ts). Only into an empty list, so the
			// account's own changes stay.
			if p.group == "higher" && step >= 3 {
				if _, err := d.DB.Exec(ctx, `insert into app.student_school_choices (student_id, rank, school_id, page_id, program_index, program_name)
					select $1, row_number() over (order by position, id), school_id, id, 0, name
					from (select p.position, p.id, p.school_id, p.detail->'programs'->0->>'name' as name
						from app.school_pages p join app.schools s on s.id = p.school_id
						where s.published and p.level = 'undergrad'
						order by p.position, p.id limit 2) first2
					where not exists (select 1 from app.student_school_choices where student_id = $1)`, id); err != nil {
					return err
				}
			}
			fmt.Printf("%-36s step %d (%s/%s)\n", email, step, p.group, p.applyFrom)
		}
	}
	return nil
}

// Training seeds dynamic schedule types, the 1A–6B Korean textbook level chain, textbook chapter steps,
// classes across schedules, and 3 demo student states (active 1B after passing 1A, unplaced new student,
// and failed 2A requiring repeat). Safe to re-run (deterministic IDs + idempotent upserts).
func Training(ctx context.Context, d *deps.Deps, passwordHash string) error {
	if passwordHash == "" {
		hash, err := bcrypt.GenerateFromPassword([]byte("demo1234"), 12)
		if err != nil {
			return err
		}
		passwordHash = string(hash)
	}

	var teacherAccountID string
	err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', 'test.teacher@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'test.teacher@example.com' and deleted_at is null
		limit 1`).Scan(&teacherAccountID)
	if err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`, teacherAccountID, passwordHash); err != nil {
		return err
	}
	if err := GrantStaff(ctx, d, "test.teacher@example.com", "consultant"); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		update app.staff_members
		set teams = array['surgalt'], dashboard_role = 'staff', display_name = 'Ким Сүжин багш'
		where account_id = $1`, teacherAccountID); err != nil {
		return err
	}

	var managerAccountID string
	if err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'staff', 'test.manager@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'test.manager@example.com' and deleted_at is null
		limit 1`).Scan(&managerAccountID); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`, managerAccountID, passwordHash); err != nil {
		return err
	}
	if err := GrantStaff(ctx, d, "test.manager@example.com", "consultant"); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		update app.staff_members
		set teams = array['surgalt'], dashboard_role = 'manager', display_name = 'Сургалтын менежер', active = true
		where account_id = $1`, managerAccountID); err != nil {
		return err
	}
	if d.Config.BitrixDemo {
		if _, err := d.DB.Exec(ctx, `
			update app.staff_members
			set bitrix_user_id = coalesce(bitrix_user_id, 9002)
			where account_id = $1`, managerAccountID); err != nil {
			return err
		}
	}

	const (
		defaultTeacherID = "10000000-0000-4000-8000-000000000001"
		sched3Day        = "60000000-0000-4000-8000-000000000001"
		sched5Day        = "60000000-0000-4000-8000-000000000002"
		schedEvening     = "60000000-0000-4000-8000-000000000003"
		schedOnline      = "60000000-0000-4000-8000-000000000004"

		course1A = "21000000-0000-4000-8000-000000000001"
		course1B = "21000000-0000-4000-8000-000000000002"
		course2A = "21000000-0000-4000-8000-000000000003"
		course2B = "21000000-0000-4000-8000-000000000004"
		course3A = "21000000-0000-4000-8000-000000000005"
		course3B = "21000000-0000-4000-8000-000000000006"
		course4A = "21000000-0000-4000-8000-000000000007"
		course4B = "21000000-0000-4000-8000-000000000008"
		course5A = "21000000-0000-4000-8000-000000000009"
		course5B = "21000000-0000-4000-8000-000000000010"
		course6A = "21000000-0000-4000-8000-000000000011"
		course6B = "21000000-0000-4000-8000-000000000012"

		class1A3Day  = "31000000-0000-4000-8000-000000000001"
		class1A5Day  = "31000000-0000-4000-8000-000000000002"
		class1APast  = "31000000-0000-4000-8000-000000000003"
		class1BEve   = "31000000-0000-4000-8000-000000000004"
		class1B5Day  = "31000000-0000-4000-8000-000000000005"
		class2APast  = "31000000-0000-4000-8000-000000000006"
		class2A3Day  = "31000000-0000-4000-8000-000000000007"
		class2AEve   = "31000000-0000-4000-8000-000000000008"
		class2B5Day  = "31000000-0000-4000-8000-000000000009"
		class3A3Day  = "31000000-0000-4000-8000-000000000010"
		assessHigher = "71000000-0000-4000-8000-000000000001"
	)

	// Retire the earlier Milestone 1 placeholder catalog if present on an existing local dev volume.
	if _, err := d.DB.Exec(ctx, `
		update app.course_classes set deleted_at = now()
		where id in ('30000000-0000-4000-8000-000000000001','30000000-0000-4000-8000-000000000002',
		             '30000000-0000-4000-8000-000000000003','30000000-0000-4000-8000-000000000004',
		             '30000000-0000-4000-8000-000000000005')
		  and deleted_at is null`); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		update app.courses set deleted_at = now(), active = false
		where id in ('20000000-0000-4000-8000-000000000001','20000000-0000-4000-8000-000000000002',
		             '20000000-0000-4000-8000-000000000003')
		  and deleted_at is null`); err != nil {
		return err
	}

	var teacherID string
	if err := d.DB.QueryRow(ctx, `
		insert into app.teachers (id, account_id, full_name, bio, status)
		values ($1, $2, 'Ким Сүжин багш', 'Солонгос хэлний 1A–6B хөтөлбөрийн ахлах багш', 'active')
		on conflict (account_id) do update set deleted_at = null, status = 'active'
		returning id`, defaultTeacherID, teacherAccountID).Scan(&teacherID); err != nil {
		return err
	}

	optID := func(v int64) *int64 { return &v }
	scheduleTypes := []struct {
		id, code, label, desc string
		sortOrder             int
		comingSoon            bool
		bitrixOptionID        *int64
	}{
		{sched3Day, "3day", "7 хоногт 3 удаа", "Даваа, Лхагва, Баасан гарагийн танхимын хуваарь", 10, false, optID(2203)},
		{sched5Day, "5day", "7 хоногт 5 удаа", "Даваа–Баасан гарагийн эрчимжүүлсэн танхимын хуваарь", 20, false, optID(2201)},
		{schedEvening, "evening", "Оройн анги", "Ажил болон сургуулийн дараах 18:30 оройн хуваарь", 30, false, nil},
		{schedOnline, "online", "Онлайн анги", "Удахгүй нээгдэх зайн сургалтын хуваарь", 40, true, optID(2267)},
	}
	for _, st := range scheduleTypes {
		if _, err := d.DB.Exec(ctx, `
			insert into app.training_schedule_types (id, code, label, description, sort_order, active, coming_soon, bitrix_option_id)
			values ($1, $2, $3, $4, $5, true, $6, $7)
			on conflict (id) do nothing`, st.id, st.code, st.label, st.desc, st.sortOrder, st.comingSoon, st.bitrixOptionID); err != nil {
			return err
		}
	}

	type levelSeed struct {
		id, nextID, code, title, desc string
		sortOrder                     int
		bitrixOptionID                int64
		chapters                      [4]string
	}
	levels := []levelSeed{
		{course1A, course1B, "1A", "Солонгос хэл 1A · Анхан I", "Хангыл үсэг, үндсэн авиа, мэндчилгээ ба өдөр тутмын энгийн өгүүлбэр.", 100, 2211, [4]string{"1-р бүлэг · Хангыл үсэг ба авиа", "2-р бүлэг · Мэндчилгээ ба танилцуулга", "3-р бүлэг · Тоо ба цаг хугацаа", "4-р бүлэг · Худалдаа ба хоол захиалах"}},
		{course1B, course2A, "1B", "Солонгос хэл 1B · Анхан II", "Өнгөрсөн ба ирээдүй цаг, уулзалт товлох, зам асуух ба өдөр тутмын яриа.", 200, 2213, [4]string{"5-р бүлэг · Өдөр тутмын төлөвлөгөө", "6-р бүлэг · Зам асуух ба тээвэр", "7-р бүлэг · Уулзалт ба урилга", "8-р бүлэг · Хобби ба амралтын өдөр"}},
		{course2A, course2B, "2A", "Солонгос хэл 2A · Суурь I", "Шалтгаан ба нөхцөл, туршлага ярих, эмнэлэг болон үйлчилгээний харилцаа.", 300, 2215, [4]string{"9-р бүлэг · Цаг агаар ба улирал", "10-р бүлэг · Эрүүл мэнд ба эмнэлэг", "11-р бүлэг · Аялал ба туршлага", "12-р бүлэг · Зөвлөгөө ба хүсэлт"}},
		{course2B, course3A, "2B", "Солонгос хэл 2B · Суурь II", "Шууд бус яриа, харьцуулалт, ахуйн асуудал шийдвэрлэх ба богино эх бичих.", 400, 2217, [4]string{"13-р бүлэг · Орон сууц ба орчин", "14-р бүлэг · Мэдээлэл дамжуулах", "15-р бүлэг · Соёлын ялгаа ба ёс заншил", "16-р бүлэг · Богино эсээ ба тайлбар"}},
		{course3A, course3B, "3A", "Солонгос хэл 3A · Дунд I", "Академик үгийн сан, албан бус ба албан харилцаа, санал бодлоо үндэслэх.", 500, 2219, [4]string{"17-р бүлэг · Нийгмийн харилцаа", "18-р бүлэг · Суралцах арга барил", "19-р бүлэг · Албан захидал ба и-мэйл", "20-р бүлэг · Санал бодлоо илэрхийлэх"}},
		{course3B, course4A, "3B", "Солонгос хэл 3B · Дунд II", "Мэдээ нийтлэл унших, шалтгаан үр дагавар шинжлэх, TOPIK II суурь бичиг.", 600, 2221, [4]string{"21-р бүлэг · Хэвлэл мэдээлэл ба мэдээ", "22-р бүлэг · Технологи ба амьдрал", "23-р бүлэг · Өгөгдөл ба график тайлбар", "24-р бүлэг · Дунд шатны эсээ бичих"}},
		{course4A, course4B, "4A", "Солонгос хэл 4A · Ахисан дунд I", "Солонгосын их сургуулийн лекц ойлгох, хэлэлцүүлэг ба тайлан бичих.", 700, 2223, [4]string{"25-р бүлэг · Их сургуулийн хичээл ба илтгэл", "26-р бүлэг · Эдийн засаг ба хэрэглээ", "27-р бүлэг · Байгаль орчин ба нийгэм", "28-р бүлэг · Шүүмжлэлт уншлага"}},
		{course4B, course5A, "4B", "Солонгос хэл 4B · Ахисан дунд II", "Нарийн холбоос дүрэм, албан ярилцлага ба судалгааны эх бэлтгэх.", 800, 2225, [4]string{"29-р бүлэг · Ажлын ярилцлага ба CV", "30-р бүлэг · Солонгосын түүх ба соёл", "31-р бүлэг · Мэтгэлцээн ба нотолгоо", "32-р бүлэг · Тайлан ба дүгнэлт бичих"}},
		{course5A, course5B, "5A", "Солонгос хэл 5A · Ахисан I", "Мэргэжлийн эх унших, хэлц үг ба соёлын далд утга, гүнзгий яриа.", 900, 2227, [4]string{"33-р бүлэг · Хэлц үг ба зүйр цэцэн үг", "34-р бүлэг · Нийгмийн бодлого ба хандлага", "35-р бүлэг · Академик өгүүлэл унших", "36-р бүлэг · Илтгэл тавих ур чадвар"}},
		{course5B, course6A, "5B", "Солонгос хэл 5B · Ахисан II", "Шинжлэх ухаан, урлаг, олон улсын сэдвээр чөлөөтэй ярих ба бичих.", 1000, 2229, [4]string{"37-р бүлэг · Шинжлэх ухаан ба инноваци", "38-р бүлэг · Урлаг ба утга зохиол", "39-р бүлэг · Олон улсын харилцаа", "40-р бүлэг · Ахисан шатны эсээ"}},
		{course6A, course6B, "6A", "Солонгос хэл 6A · Мэргэжлийн I", "TOPIK 6-р зэргийн түвшний сонсгол, задлан шинжилгээ ба бичгийн найруулга.", 1100, 2231, [4]string{"41-р бүлэг · Уран зохиол ба найруулга", "42-р бүлэг · Хууль ба нийгмийн хэм хэмжээ", "43-р бүлэг · Философи ба сэтгэлгээ", "44-р бүлэг · Академик бичвэрийн бүтэц"}},
		{course6B, "", "6B", "Солонгос хэл 6B · Мэргэжлийн II", "Төгсөлтийн ахисан шат: бүрэн академик илтгэл, судалгаа ба төгсөлтийн шалгалт.", 1200, 2233, [4]string{"45-р бүлэг · Судалгааны эх бичих", "46-р бүлэг · Мэргэжлийн орчуулга", "47-р бүлэг · Төгсөлтийн илтгэл хамгаалах", "48-р бүлэг · Нийт хөтөлбөрийн нэгтгэл"}},
	}

	// Pass 1: insert all levels without next_course_id so FK targets exist before linking.
	for _, lv := range levels {
		if _, err := d.DB.Exec(ctx, `
			insert into app.courses (id, level_code, title, sort_order, description, mode, active, bitrix_option_id)
			values ($1, $2, $3, $4, $5, 'offline', true, $6)
			on conflict (id) do update
			  set sort_order = excluded.sort_order,
			      bitrix_option_id = coalesce(app.courses.bitrix_option_id, excluded.bitrix_option_id)`,
			lv.id, lv.code, lv.title, lv.sortOrder, lv.desc, lv.bitrixOptionID); err != nil {
			return err
		}
	}
	// Pass 2: wire next_course_id chain + curriculum steps (4 textbook chapters + 1 final exam).
	for idx, lv := range levels {
		var nextID *string
		if lv.nextID != "" {
			n := lv.nextID
			nextID = &n
		}
		if _, err := d.DB.Exec(ctx, `
			update app.courses set next_course_id = $2 where id = $1 and next_course_id is null`,
			lv.id, nextID); err != nil {
			return err
		}
		steps := []struct{ title, desc string }{
			{lv.chapters[0], "Нэгдсэн сурах бичгийн үндсэн хичээл ба дасгал"},
			{lv.chapters[1], "Үгийн сан, дүрмийн дадлага ба харилцан яриа"},
			{lv.chapters[2], "Сонсгол, уншлагын бататгал дасгал"},
			{lv.chapters[3], "Бичиг ба ярианы нэгтгэсэн дадлага"},
			{fmt.Sprintf("%s түвшний төгсөлтийн шалгалт", lv.code), "Тэнцвэл дараагийн түвшин автоматаар нээгдэнэ"},
		}
		for sIdx, st := range steps {
			stepUUID := fmt.Sprintf("41000000-0000-4000-8000-%012d", (idx+1)*100+(sIdx+1))
			if _, err := d.DB.Exec(ctx, `
				insert into app.curriculum_steps (id, course_id, step_order, title, description)
				values ($1, $2, $3, $4, $5)
				on conflict (id) do nothing`, stepUUID, lv.id, sIdx+1, st.title, st.desc); err != nil {
				return err
			}
		}
	}

	classes := []struct {
		id, courseID, schedTypeID, name, status, schedule string
		seats, startOffsetDays, fee                       int
	}{
		{class1A3Day, course1A, sched3Day, "1A · 3 өдрийн анги (Да, Лх, Ба 10:00)", "open", `{"days":"Даваа, Лхагва, Баасан","time":"10:00–12:00","location":"Улаанбаатар · 204 тоот"}`, 14, 7, 330_000},
		{class1A5Day, course1A, sched5Day, "1A · 5 өдрийн эрчимжүүлсэн анги (09:00)", "open", `{"days":"Даваа – Баасан","time":"09:00–11:00","location":"Улаанбаатар · 201 тоот"}`, 12, 10, 450_000},
		{class1APast, course1A, schedEvening, "1A · Оройн анги (Өмнөх элсэлт)", "completed", `{"days":"Даваа – Пүрэв","time":"18:30–20:30","location":"Улаанбаатар · 302 тоот"}`, 15, -60, 330_000},
		{class1BEve, course1B, schedEvening, "1B · Оройн анги (Да–Пү 18:30)", "in_progress", `{"days":"Даваа – Пүрэв","time":"18:30–20:30","location":"Улаанбаатар · 302 тоот"}`, 15, -14, 330_000},
		{class1B5Day, course1B, sched5Day, "1B · 5 өдрийн анги (14:00)", "open", `{"days":"Даваа – Баасан","time":"14:00–16:00","location":"Улаанбаатар · 205 тоот"}`, 12, 7, 450_000},
		{class2APast, course2A, sched3Day, "2A · 3 өдрийн анги (Өмнөх элсэлт)", "completed", `{"days":"Даваа, Лхагва, Баасан","time":"14:00–16:00","location":"Улаанбаатар · 305 тоот"}`, 14, -50, 330_000},
		{class2A3Day, course2A, sched3Day, "2A · 3 өдрийн анги (Да, Лх, Ба 15:00)", "open", `{"days":"Даваа, Лхагва, Баасан","time":"15:00–17:00","location":"Улаанбаатар · 305 тоот"}`, 14, 5, 330_000},
		{class2AEve, course2A, schedEvening, "2A · Оройн анги (Да–Пү 19:00)", "open", `{"days":"Даваа – Пүрэв","time":"19:00–21:00","location":"Улаанбаатар · 304 тоот"}`, 15, 12, 330_000},
		{class2B5Day, course2B, sched5Day, "2B · 5 өдрийн анги (10:00)", "open", `{"days":"Даваа – Баасан","time":"10:00–12:00","location":"Улаанбаатар · 301 тоот"}`, 12, 9, 450_000},
		{class3A3Day, course3A, sched3Day, "3A · 3 өдрийн анги (Мя, Пү, Бя 11:00)", "open", `{"days":"Мягмар, Пүрэв, Бямба","time":"11:00–13:00","location":"Улаанбаатар · 401 тоот"}`, 12, 14, 330_000},
	}
	for _, cl := range classes {
		if _, err := d.DB.Exec(ctx, `
			insert into app.course_classes (id, course_id, schedule_type_id, teacher_id, name, starts_on, schedule, seats, status, monthly_fee)
			values ($1, $2, $3, $4, $5, current_date + $6::int, $7::jsonb, $8, $9, $10)
			on conflict (id) do update
			  set schedule_type_id = coalesce(app.course_classes.schedule_type_id, excluded.schedule_type_id),
			      monthly_fee = coalesce(app.course_classes.monthly_fee, excluded.monthly_fee)`,
			cl.id, cl.courseID, cl.schedTypeID, teacherID, cl.name, cl.startOffsetDays, cl.schedule, cl.seats, cl.status, cl.fee); err != nil {
			return err
		}
	}

	studentByEmail := func(email string) (string, bool) {
		var sid string
		err := d.DB.QueryRow(ctx, `
			select s.account_id from app.students s
			join app.accounts a on a.id = s.account_id
			where lower(a.email) = $1 and a.deleted_at is null`, email).Scan(&sid)
		return sid, err == nil
	}

	// Demo student 1: test.academy@example.com — graduated 1A, eligible for 1B, actively studying 1B evening.
	if academyStudentID, ok := studentByEmail("test.academy@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'exam_passed', eligibility_updated_at = now() - interval '14 days'
			where account_id = $1 and eligible_course_id is null`, academyStudentID, course1B); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, last_completed_step_id, exam_result, exam_graded_at, exam_graded_by, contract_signed_at, paid_at)
			values ($1, $2, 'completed', '41000000-0000-4000-8000-000000000105', 'passed', now() - interval '14 days', $3, now() - interval '60 days', now() - interval '60 days')
			on conflict (class_id, student_id) do nothing`, class1APast, academyStudentID, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, '41000000-0000-4000-8000-000000000105', 'completed', $3)
			on conflict (student_id, course_id) do nothing`, academyStudentID, course1A, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, last_completed_step_id, contract_signed_at, paid_at)
			values ($1, $2, 'active', '41000000-0000-4000-8000-000000000203', now() - interval '12 days', now() - interval '12 days')
			on conflict (class_id, student_id) do nothing`, class1BEve, academyStudentID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_progress (student_id, course_id, last_completed_step_id, status, updated_by)
			values ($1, $2, '41000000-0000-4000-8000-000000000203', 'in_progress', $3)
			on conflict (student_id, course_id) do nothing`, academyStudentID, course1B, teacherAccountID); err != nil {
			return err
		}

		// Anchor demo evening sessions to 18:30–20:30 ULAT (10:30–12:30 UTC), with one scheduled today.
		ulat := time.FixedZone("ULAT", 8*3600)
		nowUlat := time.Now().In(ulat)
		baseEvening := time.Date(nowUlat.Year(), nowUlat.Month(), nowUlat.Day(), 18, 30, 0, 0, ulat).UTC()
		sessions := []struct {
			id, title, loc, status string
			dayOffset              int
			attStatus, attNote     string
		}{
			{"51000000-0000-4000-8000-000000000001", "5-р бүлэг · Өдөр тутмын төлөвлөгөө", "Eduline төв · 302 тоот", "completed", -6, "present", "Идэвхтэй оролцсон."},
			{"51000000-0000-4000-8000-000000000002", "6-р бүлэг · Зам асуух ба тээвэр", "Eduline төв · 302 тоот", "completed", -4, "late", "10 минут хоцорч орсон."},
			{"51000000-0000-4000-8000-000000000003", "7-р бүлэг · Уулзалт ба урилга", "Eduline төв · 302 тоот", "completed", -2, "excused", "Урьдчилан мэдэгдэж чөлөө авсан."},
			{"51000000-0000-4000-8000-000000000004", "8-р бүлэг · Хобби ба амралтын өдөр", "Eduline төв · 302 тоот", "scheduled", 0, "", ""},
			{"51000000-0000-4000-8000-000000000005", "1B ярианы дадлага ба давталт", "Eduline төв · 302 тоот", "scheduled", 2, "", ""},
			{"51000000-0000-4000-8000-000000000006", "1B түвшний төгсөлтийн шалгалт", "Eduline төв · 302 тоот", "scheduled", 5, "", ""},
		}
		for _, s := range sessions {
			startsAt := baseEvening.AddDate(0, 0, s.dayOffset)
			endsAt := startsAt.Add(2 * time.Hour)
			if _, err := d.DB.Exec(ctx, `
				insert into app.class_sessions (id, class_id, teacher_id, title, starts_at, ends_at, location_or_link, status)
				values ($1, $2, $3, $4, $5, $6, $7, $8)
				on conflict (id) do nothing`,
				s.id, class1BEve, teacherID, s.title, startsAt, endsAt, s.loc, s.status); err != nil {
				return err
			}
			if s.attStatus != "" {
				if _, err := d.DB.Exec(ctx, `
					insert into app.attendance_records (session_id, student_id, status, note, recorded_by)
					values ($1, $2, $3, $4, $5)
					on conflict (session_id, student_id) do nothing`,
					s.id, academyStudentID, s.attStatus, s.attNote, teacherAccountID); err != nil {
					return err
				}
			}
		}
	}

	// Demo student 2: test.language@example.com stays unplaced (eligible_course_id = NULL)
	// so the mandatory placement assessment gate can be exercised immediately.

	// Demo student 3: test.higher@example.com — placed into 2A, failed 2A final exam, must repeat 2A.
	if higherStudentID, ok := studentByEmail("test.higher@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			insert into app.student_programs (student_id, group_id, status)
			values ($1, 'academy', 'active')
			on conflict (student_id, group_id) do nothing`, higherStudentID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.placement_assessments (id, student_id, format, status, placed_course_id, evaluated_by, evaluated_at, note)
			values ($1, $2, 'in_person', 'completed', $3, $4, now() - interval '55 days', 'Түвшин тогтоох уулзалтаар 2A түвшинд хуваарилав.')
			on conflict (id) do nothing`, assessHigher, higherStudentID, course2A, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, exam_result, exam_graded_at, exam_graded_by, contract_signed_at, paid_at)
			values ($1, $2, 'failed', 'failed', now() - interval '3 days', $3, now() - interval '50 days', now() - interval '50 days')
			on conflict (class_id, student_id) do nothing`, class2APast, higherStudentID, teacherAccountID); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'repeat_required', eligibility_updated_at = now() - interval '3 days'
			where account_id = $1 and eligible_course_id is null`, higherStudentID, course2A); err != nil {
			return err
		}
	}

	// Sample CRM funnel states on stage accounts (leaves test.language@, test.academy@, test.academy.2@, test.higher@ untouched).
	if s3ID, ok := studentByEmail("test.academy.3@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'assessment', eligibility_updated_at = now() - interval '2 days'
			where account_id = $1 and eligible_course_id is null`, s3ID, course1A); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, contract_signed_at, paid_at)
			values ($1, $2, 'pending', now() - interval '1 day', null)
			on conflict (class_id, student_id) do nothing`, class1A3Day, s3ID); err != nil {
			return err
		}
		class := class1A3Day
		if err := seedSignedContract(ctx, d, signedContract{id: "81000000-0000-4000-8000-000000000001", studentID: s3ID, signer: "test Тэмүүлэн Алхам3",
			classID: &class, paidReported: true, ago: 24 * time.Hour, party: contracts.Party{FirstName: "test Тэмүүлэн", LastName: "Алхам3", Group: "academy",
				Training: &contracts.TrainingTerms{LevelCode: "1A", ClassName: "1A · 3 өдрийн анги", ScheduleDays: "Да, Лх, Ба", ScheduleTime: "10:00–12:00"}}}); err != nil {
			return err
		}
	}
	if s4ID, ok := studentByEmail("test.academy.4@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			insert into app.placement_assessments (id, student_id, format, status, note)
			values ('71000000-0000-4000-8000-000000000002', $1, 'in_person', 'requested', 'Түвшин тогтоох цаг хүсэв.')
			on conflict (id) do nothing`, s4ID); err != nil {
			return err
		}
	}
	if s5ID, ok := studentByEmail("test.academy.5@example.com"); ok {
		if _, err := d.DB.Exec(ctx, `
			update app.students
			set eligible_course_id = $2, eligibility_source = 'assessment', eligibility_updated_at = now() - interval '3 days'
			where account_id = $1 and eligible_course_id is null`, s5ID, course1A); err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.enrollments (class_id, student_id, status, contract_signed_at, paid_at)
			values ($1, $2, 'pending', null, null)
			on conflict (class_id, student_id) do nothing`, class1A5Day, s5ID); err != nil {
			return err
		}
	}

	// Seed a default published v1 Korean placement test (8 questions spanning 1A–2B)
	// so unplaced demo students can take the automated assessment right away.
	if err := seedPlacementTest(ctx, d, teacherAccountID, course1A, course1B, course2A, course2B); err != nil {
		return err
	}

	fmt.Printf("%-28s %s (seeded dynamic training catalog 1A–6B)\n", "test.teacher@example.com", teacherID)
	return nil
}

func seedPlacementTest(ctx context.Context, d *deps.Deps, authorAccountID, course1A, course1B, course2A, course2B string) error {
	const (
		testID    = "75000000-0000-4000-8000-000000000001"
		versionID = "76000000-0000-4000-8000-000000000001"
	)
	// Correct answers are distributed across indices 0-3 so picking the same option every time scores 2/8 (1A).
	questions := fmt.Sprintf(`[
		{"id":"77000000-0000-4000-8000-000000000001","prompt":"\"Сайн байна уу?\" гэсэн мэндчилгээг солонгосоор аль нь илэрхийлэх вэ?","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000101","text":"안녕하세요?","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000102","text":"감사합니다","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000103","text":"죄송합니다","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000104","text":"잘 자요","isCorrect":false}
		]},
		{"id":"77000000-0000-4000-8000-000000000002","prompt":"Дараах хангыл үгийн зөв дуудлагыг сонгоно уу: 학교","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000202","text":"хангук (Солонгос)","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000203","text":"хаксэн (сурагч)","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000201","text":"хакгю (сургууль)","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000204","text":"чэк (ном)","isCorrect":false}
		]},
		{"id":"77000000-0000-4000-8000-000000000003","prompt":"Зөв нөхцөлийг нөхнө үү: 저는 학생___.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000302","text":"먹어요","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000301","text":"입니다","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000303","text":"가요","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000304","text":"있어요","isCorrect":false}
		]},
		{"id":"77000000-0000-4000-8000-000000000004","prompt":"\"Өчигдөр найзтайгаа кино үзсэн\" гэж хэлэхдээ аль өнгөрсөн цагийн хэлбэрийг хэрэглэх вэ?","passage":"어제 친구하고 영화를 ___.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000401","text":"봐요","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000403","text":"볼 거예요","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000404","text":"보세요","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000402","text":"봤어요","isCorrect":true}
		]},
		{"id":"77000000-0000-4000-8000-000000000005","prompt":"Шалтгаан илэрхийлсэн зөв холбоосыг сонгоно уу:","passage":"비가 많이 ___ 우산을 썼어요.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000502","text":"오지만","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000503","text":"오려고","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000504","text":"오면","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000501","text":"와서","isCorrect":true}
		]},
		{"id":"77000000-0000-4000-8000-000000000006","prompt":"Дараах өгүүлбэрийн утгыг зөв орчуулсан нь аль вэ?","passage":"저는 한국에 가 본 적이 있어요.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000601","text":"Би Солонгос явах гэж байна.","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000602","text":"Би Солонгост очиж үзсэн.","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000603","text":"Би Солонгос руу явах ёстой.","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000604","text":"Би Солонгост амьдардаггүй.","isCorrect":false}
		]},
		{"id":"77000000-0000-4000-8000-000000000007","prompt":"Тохирох нөхцөлийг сонгоно уу:","passage":"몸이 안 ___ 병원에 가 보세요.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000702","text":"좋고","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000703","text":"좋은데도","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000701","text":"좋으면","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000704","text":"좋아서","isCorrect":false}
		]},
		{"id":"77000000-0000-4000-8000-000000000008","prompt":"Өгүүлбэрээс зорилго илэрхийлсэн зөв хариултыг сонгоно уу:","passage":"한국어를 잘 ___ 매일 단어를 외워요.","points":1,"targetCourseId":%q,"options":[
			{"id":"78000000-0000-4000-8000-000000000801","text":"말하기 위해","isCorrect":true},
			{"id":"78000000-0000-4000-8000-000000000802","text":"말했지만","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000803","text":"말한 적이","isCorrect":false},
			{"id":"78000000-0000-4000-8000-000000000804","text":"말하고 나서","isCorrect":false}
		]}
	]`, course1A, course1A, course1B, course1B, course2A, course2A, course2B, course2B)

	bands := fmt.Sprintf(`[
		{"minScore":0,"maxScore":2,"courseId":%q},
		{"minScore":3,"maxScore":4,"courseId":%q},
		{"minScore":5,"maxScore":6,"courseId":%q},
		{"minScore":7,"maxScore":8,"courseId":%q}
	]`, course1A, course1B, course2A, course2B)

	draft := fmt.Sprintf(`{"title":"Солонгос хэлний түвшин тогтоох тест","description":"Үсэг, дүрэм, унших ойлголтыг шалгаж таны эхлэх түвшинг автоматаар тогтооно.","timeLimitMinutes":20,"scoringMode":"score_bands","questions":%s,"bands":%s}`, questions, bands)

	tag, err := d.DB.Exec(ctx, `
		insert into app.placement_tests (id, slug, active, beginner_course_id, published_version, draft, updated_by)
		values ($1, 'default', true, $2, 1, $3::jsonb, $4)
		on conflict (slug) do nothing`, testID, course1A, draft, authorAccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		if _, err := d.DB.Exec(ctx, `
			insert into app.placement_test_versions (id, test_id, version, title, description, time_limit_minutes, scoring_mode, questions, bands, max_score, published_by)
			values ($1, $2, 1, 'Солонгос хэлний түвшин тогтоох тест', 'Үсэг, дүрэм, унших ойлголтыг шалгаж таны эхлэх түвшинг автоматаар тогтооно.', 20, 'score_bands', $3::jsonb, $4::jsonb, 8, $5)
			on conflict (test_id, version) do nothing`, versionID, testID, questions, bands, authorAccountID); err != nil {
			return err
		}
	}
	return nil
}

// GrantStaff makes an existing account staff with the role (the `eduline grant-staff` command; also the demo
// staff account). An app admin is also a dashboard admin.
func GrantStaff(ctx context.Context, d *deps.Deps, email, role string) error {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var id string
	err = tx.QueryRow(ctx, `update app.accounts set kind = 'staff' where lower(email) = lower($1) and deleted_at is null returning id`, email).Scan(&id)
	if err != nil {
		return fmt.Errorf("no account for %s: sign up first (POST /v1/auth/signup)", email)
	}
	// An app admin is also a dashboard admin (manages staff, sees every team).
	dash := "staff"
	if role == "admin" {
		dash = "admin"
	}
	if _, err := tx.Exec(ctx, `insert into app.staff_members (account_id, role, dashboard_role) values ($1, $2, $3)
		on conflict (account_id) do update set role = excluded.role, dashboard_role = case when excluded.role = 'admin'
		then 'admin' else app.staff_members.dashboard_role end, active = true`, id, role, dash); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("%s is now %s\n", email, role)
	return nil
}

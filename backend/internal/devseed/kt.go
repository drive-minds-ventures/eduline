package devseed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

// ktPlan is one sample KT plan. Sample names and prices only, not KT's price list.
type ktPlan struct {
	ID                    string  `json:"id"`
	NameMn                string  `json:"nameMn"`
	NameOriginal          string  `json:"nameOriginal"`
	Kind                  string  `json:"kind"`
	MonthlyKRW            int     `json:"monthlyKrw"`
	ConnectionFee         float64 `json:"connectionFee"`
	ConnectionFeeCurrency string  `json:"connectionFeeCurrency"`
	ContractMonths        int     `json:"contractMonths"`
	IncludesMn            string  `json:"includesMn"`
	docs, steps           string
}

var ktPlans = []ktPlan{
	{ID: "31000000-0000-4000-8000-000000000001", NameMn: "Оюутны SIM 5GB", NameOriginal: "KT Student 5GB", Kind: "sim",
		MonthlyKRW: 33000, ConnectionFee: 10000, ConnectionFeeCurrency: "KRW", ContractMonths: 12,
		IncludesMn: "5GB дата, хязгааргүй дуудлага, мессеж",
		docs:       "Паспорт\nГадаад иргэний үнэмлэх (ARC) эсвэл визний хуудас",
		steps:      "Аппаар хүсэлт илгээнэ\nKT-ийн агент уулзах цаг товлоно\nОффис дээр гэрээ байгуулж, SIM-ээ авна"},
	{ID: "31000000-0000-4000-8000-000000000002", NameMn: "Оюутны eSIM 10GB", NameOriginal: "KT Student eSIM 10GB", Kind: "esim",
		MonthlyKRW: 44000, ConnectionFee: 5000, ConnectionFeeCurrency: "KRW", ContractMonths: 12,
		IncludesMn: "10GB дата, хязгааргүй дуудлага, мессеж",
		docs:       "Паспорт\neSIM дэмждэг утас",
		steps:      "Аппаар хүсэлт илгээнэ\nKT-ийн агент уулзах цаг товлоно\nГэрээ байгуулсны дараа eSIM-ийн QR код ирнэ"},
	{ID: "31000000-0000-4000-8000-000000000003", NameMn: "Хязгааргүй дата", NameOriginal: "KT Unlimited", Kind: "sim",
		MonthlyKRW: 69000, ConnectionFee: 10000, ConnectionFeeCurrency: "KRW", ContractMonths: 24,
		IncludesMn: "Хязгааргүй дата, дуудлага, мессеж",
		docs:       "Паспорт\nГадаад иргэний үнэмлэх (ARC)",
		steps:      "Аппаар хүсэлт илгээнэ\nKT-ийн агент уулзах цаг товлоно\nОффис дээр гэрээ байгуулж, SIM-ээ авна"},
}

// seedKT gives the KT section something to show on the demo accounts (the student app's KT screen and the
// dashboard's KT workspace): sample plans, the account students pay into, who to ask, and the accounts past the
// contract (test.<slug>.6@example.com) at different points:
//
//	test.university-mn.6  has a number, this month's bill to pay and last month's paid
//	test.language.6       a visit at the office is booked
//	test.university-kr.6  a new request, entered by the agent (it waits in the dashboard's queue)
//	test.academy.6        nothing yet: the contract is signed, so they can send a request
//
// Fixed ids and ON CONFLICT DO NOTHING: safe to re-run, and what was changed in the dashboard or the app stays.
// Sample data only. Nothing goes to Bitrix24 (the rows are never queued for it).
func seedKT(ctx context.Context, d *deps.Deps) error {
	for i, p := range ktPlans {
		if _, err := d.DB.Exec(ctx, `insert into app.kt_plans (id, name_mn, name_original, kind, monthly_krw, connection_fee,
				connection_fee_currency, includes_mn, contract_months, docs_mn, steps_mn, sort)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) on conflict (id) do nothing`,
			p.ID, p.NameMn, p.NameOriginal, p.Kind, p.MonthlyKRW, p.ConnectionFee, p.ConnectionFeeCurrency, p.IncludesMn,
			p.ContractMonths, p.docs, p.steps, i); err != nil {
			return err
		}
	}
	settings := map[string]any{
		"pay_to": map[string]string{"bank": "KB Kookmin (жишээ)", "accountName": "KT Demo", "accountNumber": "000-00-0000-000",
			"note": "Утасны дугаараа бичнэ үү."},
		"help_contacts": map[string]string{"agentName": "KT агент (жишээ)", "phone": "+82 10-0000-0000",
			"note": "Ажлын өдөр 10:00–18:00"},
	}
	// Dated two months back: the app warns students for 30 days after the pay-to account changes.
	for key, v := range settings {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err := d.DB.Exec(ctx, `insert into app.kt_settings (key, value, updated_at) values ($1, $2, now() - interval '60 days')
			on conflict (key) do nothing`, key, raw); err != nil {
			return err
		}
	}
	// The accounts past the contract have signed it, which is what the "contract first" request rule reads.
	if _, err := d.DB.Exec(ctx, `update app.students s set contract_signed_at = coalesce(s.contract_signed_at, now())
		from app.accounts a where a.id = s.account_id and a.email like 'test.%.6@example.com'`); err != nil {
		return err
	}

	consent := "KT-ийн дугаар авахын тулд мэдээллээ KT-д дамжуулахыг зөвшөөрч байна."
	deals := []struct {
		id, email, status, source, note, ago string // ago: how long ago it was asked for
		plan                                 ktPlan
	}{
		{"32000000-0000-4000-8000-000000000001", "test.university-mn.6@example.com", "sim_handed", "app", "", "45 days", ktPlans[0]},
		{"32000000-0000-4000-8000-000000000002", "test.language.6@example.com", "visit_booked", "app", "Ирэх долоо хоногт очих боломжтой.", "3 days", ktPlans[1]},
		{"32000000-0000-4000-8000-000000000003", "test.university-kr.6@example.com", "requested", "consultant", "", "1 day", ktPlans[2]},
	}
	for _, x := range deals {
		snap, err := json.Marshal(x.plan)
		if err != nil {
			return err
		}
		// Only for a student without a KT deal, so a request made by hand on the account is left alone.
		if _, err := d.DB.Exec(ctx, `
			insert into app.kt_deals (id, student_id, plan_id, plan_snapshot, status, sim_type, source, request_note,
				consent_at, consent_text, connection_fee, connection_fee_currency, contract_months, created_at,
				visit_at, visit_place, korean_number, signed_on, sim_handed_on, contract_ends_on)
			select $1, a.id, $2, $3, $4, $5, $6, $7,
				case when $6 = 'app' then now() - $13::interval end, case when $6 = 'app' then $8 else '' end,
				$9, $10, $11, now() - $13::interval,
				case when $4 = 'visit_booked' then date_trunc('day', now()) + interval '3 days 5 hours' end,
				case when $4 = 'visit_booked' then 'KT Plaza, Хундэ (жишээ)' else '' end,
				case when $4 = 'sim_handed' then '+821000000001' end,
				case when $4 = 'sim_handed' then (now() - interval '40 days')::date end,
				case when $4 = 'sim_handed' then (now() - interval '40 days')::date end,
				case when $4 = 'sim_handed' then (now() - interval '40 days' + make_interval(months => $11))::date end
			from app.accounts a
			where lower(a.email) = $12 and a.deleted_at is null
			  and not exists (select 1 from app.kt_deals k where k.student_id = a.id)
			on conflict do nothing`,
			x.id, x.plan.ID, snap, x.status, x.plan.Kind, x.source, x.note, consent,
			x.plan.ConnectionFee, x.plan.ConnectionFeeCurrency, x.plan.ContractMonths, x.email, x.ago); err != nil {
			return fmt.Errorf("kt deal %s: %w", x.email, err)
		}
	}

	// Bills for the student with a number: last month's marked paid, this month's due on the 25th (Seoul's month).
	seoul := time.FixedZone("KST", 9*3600)
	now := time.Now().In(seoul)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	bills := []struct {
		id    string
		month time.Time
		paid  bool
	}{
		{"33000000-0000-4000-8000-000000000001", month.AddDate(0, -1, 0), true},
		{"33000000-0000-4000-8000-000000000002", month, false},
	}
	for _, b := range bills {
		if _, err := d.DB.Exec(ctx, `
			insert into app.kt_bills (id, deal_id, student_id, bill_month, amount_krw, due_on, phone, state, marked_paid_at, ready_notified_at)
			select $1, k.id, k.student_id, $2::date, $3, ($2::date + 24), k.korean_number,
				case when $4 then 'marked_paid' else 'due' end, case when $4 then ($2::date + 20)::timestamptz end, now()
			from app.kt_deals k where k.id = $5 and k.status = 'sim_handed'
			on conflict do nothing`,
			b.id, b.month.Format("2006-01-02"), ktPlans[0].MonthlyKRW, b.paid, deals[0].id); err != nil {
			return fmt.Errorf("kt bill %s: %w", b.month.Format("2006-01"), err)
		}
	}

	// The student with a number asked the KT agent something: an unanswered chat in the KT inbox.
	if _, err := d.DB.Exec(ctx, `
		with c as (
			insert into app.conversations (student_id, program, last_message_at)
			select student_id, 'kt', now() from app.kt_deals where id = $1
			on conflict (student_id, program) do nothing returning id, student_id)
		insert into app.messages (conversation_id, sender_id, body)
		select id, student_id, 'Сайн байна уу? Энэ сарын төлбөрөө Солонгосын банкны апп-аас шилжүүлж болох уу?' from c`, deals[0].id); err != nil {
		return fmt.Errorf("kt chat: %w", err)
	}
	return nil
}

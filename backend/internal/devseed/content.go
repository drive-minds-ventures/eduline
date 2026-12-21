package devseed

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/deps"
)

var nonAlpha = regexp.MustCompile(`[^a-z]+`)

// seedContent adds sample posts (Module 6), a few schools (Module 3) and a demo guardian (Module 2) so the news screens and the
// guardian views have something to show. Fixed ids + ON CONFLICT DO NOTHING: safe to re-run, and edits made
// in the dashboard are kept. Sample text only, not checked facts. Needs the demo students (seedDemo).
func seedContent(ctx context.Context, d *deps.Deps, passwordHash string) error {
	type post struct {
		id, kind, title, summary, body string
		groups                         []string
		contract, draft                bool
		daysAgo                        int
	}
	posts := []post{
		{id: "30000000-0000-4000-8000-000000000001", kind: "news", daysAgo: 0,
			title:   "EDU POP-UP: мэргэжил, сургуулиа сонгох семинар",
			summary: "Үнэгүй семинар · Улаанбаатар. Огноо, байршлыг удахгүй зарлана.",
			body: `Солонгосын их сургууль, мэргэжлээ хэрхэн сонгох талаар зөвлөхүүд хариулна.

## Хөтөлбөр

1. Мэргэжил сонголт: сонирхол ба ирээдүй
2. Сургуулиудын ялгаа, тэтгэлэг
3. Асуулт, хариулт

Оролцох нь **үнэгүй**. Байраа аппын чатаар захиалаарай.`},
		{id: "30000000-0000-4000-8000-000000000002", kind: "news", daysAgo: 1, groups: []string{"academy"},
			title:   "Өвлийн ээлжийн хэлний бэлтгэлийн бүртгэл эхэллээ",
			summary: "Академийн өвлийн ангид бүртгүүлэх хугацаа нээгдлээ.",
			body: `Өвлийн ээлжийн анги 1-р сарын эхээр хичээллэж эхэлнэ.

1. Аппын **Сургалт** хэсгээс ангиа сонгоно.
2. Бүртгүүлэх хүсэлт илгээнэ.
3. Зөвлөх тантай холбогдож баталгаажуулна.`},
		{id: "30000000-0000-4000-8000-000000000003", kind: "kt", daysAgo: 2, contract: true,
			title:   "KT: гэрээтэй оюутанд зориулсан тусгай хөнгөлөлт",
			summary: "Зөвхөн гэрээ байгуулсан оюутнуудад харагдана.",
			body:    "Энэ нийтлэл **гэрээ байгуулсан** оюутанд л харагдах ёстой. Туршилтын бүртгэлүүдэд гэрээ байхгүй тул харагдахгүй."},
		{id: "30000000-0000-4000-8000-000000000004", kind: "kt", daysAgo: 3,
			title:   "Солонгос дугаараа ирэхээсээ өмнө захиалаарай",
			summary: "KT-ийн гадаад оюутны багц: ирсэн өдрөөсөө утастай байна.",
			body: `KT хамтрагчийн санал. Үнэ, нөхцөл KT-ийн сайт дээрх мэдээллээр баталгаажна.

## Хэрхэн захиалах вэ

1. Паспорт, визийнхээ хуулбарыг бэлдэнэ.
2. KT-ийн сайт дээр гадаад оюутны багцаа сонгоно.
3. Ирэх өдөр, хаягаа оруулна.`},
		{id: "30000000-0000-4000-8000-000000000005", kind: "news", daysAgo: 5, groups: []string{"higher"},
			title:   "D-2 визийн бичиг баримтын бүрэн жагсаалт",
			summary: "Их сургуульд суралцах D-2 визэд ихэвчлэн шаардагддаг баримтууд.",
			body: `Шаардлага элчин сайдын яам болон сургуулиас хамаарч өөрчлөгдөж болно. Өргөдөл өгөхөөсөө өмнө зөвлөхтэйгөө тулгаж шалгаарай.

## Үндсэн баримтууд

- Гадаад паспорт
- Визийн өргөдлийн маягт, зураг
- Сургуулийн элсэлтийн бичиг (Certificate of Admission)
- Сүүлийн боловсролын диплом, дүнгийн хуулбар (баталгаажуулсан)
- Санхүүгийн баталгаа

Бичиг баримтаа 3-р алхмын **Материал** хэсэгт байршуулаарай.`},
		{id: "30000000-0000-4000-8000-000000000006", kind: "blog", daysAgo: 7, groups: []string{"higher", "language"},
			title:   "Сургалтын төлөвлөгөөгөө хэрхэн бичих вэ?",
			summary: "Элсэлтийн материалын хамгийн чухал баримтуудын нэг. Бүтэц, анхаарах зүйлсийг тоймлов.",
			body: `Сургалтын төлөвлөгөө (study plan) нь яагаад тэр мэргэжил, тэр сургуулийг сонгосноо тайлбарладаг.

## Бүтэц

1. Танилцуулга: хэн бэ, юу сонирхдог вэ.
2. Яагаад Солонгос, яагаад энэ сургууль.
3. Суралцах төлөвлөгөө: улирал бүрээр.
4. Төгсөөд юу хийх вэ.

## Анхаарах зүйл

- Ерөнхий үг биш, өөрийн жишээ бичээрэй.
- Сургуулийн шаардсан үгийн тоонд багтаа.
- Зөвхөн өөрөө бичсэн байх ёстой.`},
		{id: "30000000-0000-4000-8000-000000000007", kind: "blog", daysAgo: 10,
			title:   "Сөүлд ирээд эхний долоо хоногт хийх 7 зүйл",
			summary: "Онгоцноос буусны дараах эхний долоо хоногт амжуулах ёстой ажлуудын жагсаалт.",
			body: `## Эхний долоо хоног

1. Гадаад иргэний үнэмлэх (ARC) авах цаг захиална.
2. Солонгос дугаартай SIM карт авна.
3. Банкны данс нээнэ.
4. Дотуур байр эсвэл түрээсийн гэрээгээ шалгана.
5. Сургуулийнхаа олон улсын оюутны албанд бүртгүүлнэ.
6. T-money карт авч, нийтийн тээвэрт дасна.
7. Ойролцоох эмнэлэг, эмийн сангийн байршлыг тэмдэглэнэ.

Асуух зүйл гарвал аппын **Чат**-аар зөвлөхтэйгөө холбогдоорой.`},
		{id: "30000000-0000-4000-8000-000000000008", kind: "blog", daysAgo: 14,
			title:   "2027 оны гадаад оюутны тэтгэлгүүд: юуг анхаарах вэ?",
			summary: "Солонгосын ихэнх их сургууль гадаад оюутанд элсэлтийн болон улирал бүрийн тэтгэлэг олгодог. Нөхцөл нь сургууль бүрт өөр тул өргөдөл гаргахаасаа өмнө сайн харьцуулаарай.",
			body: `## Гурван гол зүйл

1. Хэлний оноо их нөлөөлдөг. TOPIK түвшин ахих тусам хөнгөлөлт нэмэгддэг.
2. Хугацаа нь элсэлтийн хугацаанаас өөр байж болно.
3. Улирал бүр голч дүнгээ хадгалах шаардлага тавьдаг.

Аль тэтгэлэгт тэнцэх магадлалтайг зөвлөхтэйгөө 4-р алхамд ярилцаарай.`},
		{id: "30000000-0000-4000-8000-000000000009", kind: "blog", draft: true,
			title:   "Ноорог: TOPIK-ийн бэлтгэлийн зөвлөгөө",
			summary: "Энэ ноорог тул апп дээр харагдахгүй.",
			body:    "Самбараас **Нийтлэх** дарвал апп дээр гарна."},
	}
	for _, p := range posts {
		groups := p.groups
		if groups == nil {
			groups = []string{}
		}
		if _, err := d.DB.Exec(ctx, `
			insert into app.posts (id, kind, title, summary, body, group_ids, requires_contract, status, published_at)
			values ($1, $2, $3, $4, $5, $6, $7,
			        case when $8 then 'draft' else 'published' end,
			        case when $8 then null else now() - make_interval(days => $9) end)
			on conflict (id) do nothing`,
			p.id, p.kind, p.title, p.summary, p.body, groups, p.contract, p.draft, p.daysAgo); err != nil {
			return err
		}
	}
	fmt.Printf("%d sample posts\n", len(posts))

	// A few schools for the dashboard's Сургууль tab, one of them hidden from the app. Real names; the flags
	// are made up. The app's real school list is still to be imported.
	type school struct {
		name, city, kind  string
		degrees           []string
		scholarship, dorm bool
		published         bool
	}
	schools := []school{
		{"Seoul National University", "Seoul", "university", []string{"ba", "ma", "phd"}, true, true, true},
		{"Yonsei University", "Seoul", "university", []string{"ba", "ma"}, true, false, true},
		{"Korea University", "Seoul", "university", []string{"ba", "ma"}, true, true, true},
		{"Pusan National University", "Busan", "university", []string{"ba", "ma"}, false, false, true},
		{"Shinansan University", "Ansan", "college", []string{"ba"}, false, true, true},
		{"Sogang Korean Language Center", "Seoul", "language_school", []string{}, false, false, false},
	}
	for i, sc := range schools {
		slug := strings.Trim(nonAlpha.ReplaceAllString(strings.ToLower(sc.name), "-"), "-")
		if _, err := d.DB.Exec(ctx, `
			insert into app.schools (slug, name, city, kind, degrees, languages, has_scholarship, has_dorm, published, sort)
			values ($1, $2, $3, $4, $5, '{ko}', $6, $7, $8, $9) on conflict (slug) do nothing`,
			slug, sc.name, sc.city, sc.kind, sc.degrees, sc.scholarship, sc.dorm, sc.published, i); err != nil {
			return err
		}
	}
	fmt.Printf("%d sample schools\n", len(schools))

	// A guardian of the academy demo student.
	var guardianID string
	err := d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'guardian', 'test.guardian@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'test.guardian@example.com' and deleted_at is null
		limit 1`).Scan(&guardianID)
	if err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`, guardianID, passwordHash); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status, accepted_at)
		select s.account_id, $1, 'mother', 'test Ээж', '+97699000000', 'active', now()
		from app.students s join app.accounts a on a.id = s.account_id where lower(a.email) = 'test.academy@example.com'
		  and not exists (select 1 from app.guardian_links g where g.student_id = s.account_id and g.guardian_id = $1)
		on conflict (student_id, phone) do nothing`, guardianID); err != nil {
		return err
	}
	fmt.Printf("%-28s %s (guardian of test.academy)\n", "test.guardian@example.com", guardianID)

	// A second child, under 18 and at step 5, so the parent's contract co-signing can be tried: sign in as
	// test.minor@example.com, sign the contract, then sign it again as test.guardian.
	var minorID string
	err = d.DB.QueryRow(ctx, `
		with ins as (insert into app.accounts (id, kind, email) values (gen_random_uuid(), 'student', 'test.minor@example.com')
		             on conflict do nothing returning id)
		select id from ins union all select id from app.accounts where lower(email) = 'test.minor@example.com' and deleted_at is null
		limit 1`).Scan(&minorID)
	if err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.credentials (account_id, password_hash) values ($1, $2)
		on conflict (account_id) do update set password_hash = excluded.password_hash`, minorID, passwordHash); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.students (account_id, first_name, last_name, birth_date, group_id, apply_from, bitrix_status, demo_journey_step)
		values ($1, 'test Сарнай', 'Бат', current_date - interval '16 years', 'language', 'mn', 'skipped', 5)
		on conflict (account_id) do update set demo_journey_step = 5`, minorID); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `insert into app.student_programs (student_id, group_id, status) values ($1, 'language', 'active')
		on conflict (student_id, group_id) do nothing`, minorID); err != nil {
		return err
	}
	if _, err := d.DB.Exec(ctx, `
		insert into app.guardian_links (student_id, guardian_id, relation, full_name, phone, status, accepted_at)
		select $1, $2, 'mother', 'test Ээж', '+97699000000', 'active', now()
		where not exists (select 1 from app.guardian_links g where g.student_id = $1 and g.guardian_id = $2)
		on conflict (student_id, phone) do nothing`, minorID, guardianID); err != nil {
		return err
	}
	fmt.Printf("%-28s %s (under 18, step 5, child of test.guardian)\n", "test.minor@example.com", minorID)
	return nil
}

package crm_test

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/drive-minds-ventures/eduline/backend/internal/modules/crm"
	"github.com/drive-minds-ventures/eduline/backend/migrations"
)

// Migrations 00025 and 00026 fill the universities, their pages and their document lists once.
func TestSeededSchools(t *testing.T) {
	e := open(t)
	ctx := t.Context()
	count := func(q string) int {
		t.Helper()
		var n int
		if err := e.Pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for q, want := range map[string]int{
		// 43 with a checklist, 16 more with an app page, 17 more only in Bitrix24 or the language team's sheet.
		`select count(*) from app.schools where cardinality(match_names) > 0`:                    76,
		`select count(*) from app.school_pages`:                                                  79,
		`select count(distinct school_id) from app.school_pages`:                                 57,
		`select count(*) from app.study_fields`:                                                  118,
		`select count(*) from app.school_requirement_sets where degree = 'ba'`:                   41,
		`select count(*) from app.school_requirement_sets where degree = 'ma'`:                   26,
		`select count(*) from app.school_requirements where degree = 'ba' and kind = 'document'`: 681,
		`select count(*) from app.school_requirements where degree = 'ma' and kind = 'document'`: 450,
		`select count(*) from app.application_forms`:                                             5,
		`select count(*) from app.application_form_fields`:                                       82,
		`select count(*) from app.application_form_fields where form_key = 'school_application'`: 44,
		// Published: the 57 universities the app showed. The rest wait for staff. Language centres have no pages: the app
		// lists them from /v1/language-schools (migration 00079 seeded 8).
		`select count(*) from app.schools where published and kind <> 'language_school'`:                                                                         57,
		`select count(*) from app.schools s where kind <> 'language_school' and published <> exists (select 1 from app.school_pages p where p.school_id = s.id)`: 0,
		`select count(*) from app.schools where published and kind = 'language_school'`:                                                                          8,
		`select count(*) from app.school_requirements where kind = 'document' and title = ''`:                                                                    0,
		`select count(*) from app.school_pages where detail = '{}' or summary->>'id' <> id`:                                                                      0,
		`select count(*) from app.schools s where 'college' = any(degrees) and kind <> 'college'`:                                                                0,
		`select count(*) from (select k from app.schools, unnest(match_names) k group by k having count(*) > 1) d`:                                               0,
	} {
		if got := count(q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
	// Every list has documents gathered in Mongolia, for special family cases and brought in Korea.
	if n := count(`select count(*) from app.school_requirement_sets rs where (
		select count(distinct section) from app.school_requirements r
		where r.school_id = rs.school_id and r.degree = rs.degree and r.kind = 'document' and r.section in ('mn', 'mn_plus', 'kr')) <> 3`); n != 0 {
		t.Errorf("%d lists miss a section", n)
	}

	// Each university is one row, whichever way it is written: the checklists' tabs, the app's pages, the Bitrix24
	// school lists and robots, the language team's sheet.
	for name, want := range map[string]string{
		"KYUNGHEE (SEOUL) UNIVERSITY":                                     "kyung-hee-university",
		"Kyung Hee University":                                            "kyung-hee-university",
		"CHUNG-ANG UNIVERSITY":                                            "chung-ang-university",
		"CHUNGANG UNIVERSITY":                                             "chung-ang-university",
		"SKKU /seoul campus/":                                             "sungkyunkwan-university",
		"Sungkyunkwan University (Suwon Campus)":                          "sungkyunkwan-university",
		"Sungkyunkwan / Suwon campus":                                     "sungkyunkwan-university",
		"Sungkyunkwan University (SKKU)":                                  "sungkyunkwan-university",
		"SUNKYUNGWAN UNIVERSITY":                                          "sungkyunkwan-university",
		"HANYANG SEOUL UNIVERSITY":                                        "hanyang-university",
		"Hanyang University (Seoul Campus)":                               "hanyang-university",
		"Hanyang University (Seoul & ERICA)":                              "hanyang-university",
		"HANYANG UNIVERSITY /ERICA/":                                      "hanyang-university-erica",
		"Hanyang University (Erica Campus)":                               "hanyang-university-erica",
		"INDUK  UNIVERSITY":                                               "induk-university",
		"SEOUL NAT'L UNIVERSITY OF SCIENCE AND TECHNOLOGY":                "seoul-national-university-of-science-and-technology",
		"Seoul National University of Science and Technology (SeoulTech)": "seoul-national-university-of-science-and-technology",
		"SEOUL NAT'L UNIVERSITY":                                          "seoul-national-university",
		"Seoul National University":                                       "seoul-national-university",
		"Sungshin women`s university":                                     "sungshin-women-s-university",
		"CATHOLIC UNIVERSITY":                                             "the-catholic-university-of-korea",
		"Catholic University of Korea (Songsim)":                          "the-catholic-university-of-korea",
		"SUNMOON UNIVERSITY":                                              "sun-moon-university",
		"Busan National University":                                       "pusan-national-university",
		"Busan University of Foreign studies":                             "busan-university-of-foreign-studies",
		"고려대학교":                                                           "korea-university",
		"Hankuk University of Foreign Studies (HUFS)":                     "hankuk-university-of-foreign-studies",
		"EWHA WOMEN'S UNIVERSITY":                                         "ewha-womans-university",
		"Ewha Womans University":                                          "ewha-womans-university",
		"DONGKUK UNIVERSITY":                                              "dongguk-university",
		"Kyungin Women's University":                                      "kyung-in-women-s-university",
		"Kyung In Women's University College":                             "kyung-in-women-s-university",
		"Shin Ansan University":                                           "shinansan-university",
		"Ajou Motor":                                                      "ajou-motor-college",
		"Ajou University":                                                 "ajou-university",
		"Hongik University":                                               "hongik-university",
		"Sunchon":                                                         "sunchon-national-university",
		"SAMYUOK UNIVERSITY":                                              "sahmyook-university",
		"Ghent University Global Campus":                                  "ghent-university-global-campus",
		"Gachon University (Global Campus)":                               "gachon-university",
		"University":                                                      "",
		"Бусад":                                                           "",
	} {
		var got []string
		rows, err := e.Pool.Query(ctx, `select slug from app.schools where $1 = any(match_names)`, crm.NormSchool(name))
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			got = append(got, s)
		}
		rows.Close()
		if strings.Join(got, ",") != want {
			t.Errorf("%q → %v, want %q", name, got, want)
		}
	}

	// A sample row, as the sources put it.
	var name, nameKo, city, kind string
	var degrees, languages []string
	var dorm bool
	if err := e.Pool.QueryRow(ctx, `select name, name_ko, city, kind, degrees, languages, has_dorm from app.schools where slug = 'korea-university'`).
		Scan(&name, &nameKo, &city, &kind, &degrees, &languages, &dorm); err != nil {
		t.Fatal(err)
	}
	if name != "Korea University" || nameKo != "고려대학교" || city != "Seoul" || kind != "university" || fmt.Sprint(degrees) != "[ba d4 ma]" || !dorm || len(languages) == 0 {
		t.Errorf("Korea University: %q %q %q %q %v %v %v", name, nameKo, city, kind, degrees, languages, dorm)
	}
	var levels []string
	if err := e.Pool.QueryRow(ctx, `select array_agg(p.level order by p.level) from app.school_pages p join app.schools s on s.id = p.school_id where s.slug = 'korea-university'`).Scan(&levels); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(levels) != "[grad undergrad]" {
		t.Errorf("Korea University pages: %v", levels)
	}
}

// The Seoul D2 sheet types identifiers Number. Each is stored as text with the right format.
func TestSeededFormFormats(t *testing.T) {
	e := open(t)
	want := map[string]string{
		"consultation/5": "phone", "consultation/8": "passport", "consultation/10": "arc",
		"school_application/5": "passport", "school_application/7": "arc", "school_application/11": "phone",
		"school_application/12": "phone", "school_application/16": "postal_code", "school_application/18": "postal_code",
		"school_application/22": "phone", "school_application/26": "phone", "school_application/30": "phone",
		"school_application/33": "phone", "school_placement_test/5": "passport", "school_placement_test/6": "arc",
		"school_placement_test/8": "phone", "school_placement_test/9": "bank_account",
	}
	rows, err := e.Pool.Query(t.Context(), `select form_key || '/' || number, type, sheet_type, format from app.application_form_fields`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	numberTyped, formatted := 0, 0
	for rows.Next() {
		var key, typ, sheetType, format string
		if err := rows.Scan(&key, &typ, &sheetType, &format); err != nil {
			t.Fatal(err)
		}
		if typ == "number" {
			t.Errorf("%s is still a number", key)
		}
		if sheetType == "Number" {
			numberTyped++
		}
		if format != "" {
			formatted++
			if want[key] != format || typ != "string" {
				t.Errorf("%s: %s %q, want string %q", key, typ, format, want[key])
			}
		}
	}
	if numberTyped != 17 || formatted != 17 {
		t.Errorf("%d Number-typed fields (want 17), %d with a format (want 17)", numberTyped, formatted)
	}
}

// The seed only adds: run again over edited rows, it leaves every edit and adds back only what was deleted.
func TestSeedKeepsEdits(t *testing.T) {
	e := open(t)
	ctx := t.Context()
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // the test's changes go with it
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update app.schools set name = 'Edited', published = true where slug = 'korea-university'`)
	exec(`update app.school_pages set summary = summary || '{"name": "Edited"}' where id = 'u-korea-university'`)
	exec(`update app.school_requirements r set title = 'Edited' from app.schools s where s.id = r.school_id and s.slug = 'korea-university' and r.degree = 'ba' and r.position = 1`)
	exec(`update app.application_form_fields set label = 'Edited' where form_key = 'school_application' and position = 1`)
	exec(`delete from app.school_requirements r using app.schools s where s.id = r.school_id and s.slug = 'yonsei-university' and r.degree = 'ma'`)

	stmt := regexp.MustCompile(`(?s)-- \+goose StatementBegin\n(.*?)\n-- \+goose StatementEnd`)
	for _, f := range []string{"00025_seed_schools.sql", "00026_seed_school_requirements.sql"} {
		raw, err := fs.ReadFile(migrations.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.SplitN(string(raw), "-- +goose Down", 2)[0]
		for _, m := range stmt.FindAllStringSubmatch(up, -1) {
			exec(m[1])
		}
	}
	var got []string
	if err := tx.QueryRow(ctx, `select array[
		(select name || ' ' || published::text from app.schools where slug = 'korea-university'),
		(select summary->>'name' from app.school_pages where id = 'u-korea-university'),
		(select r.title from app.school_requirements r join app.schools s on s.id = r.school_id where s.slug = 'korea-university' and r.degree = 'ba' and r.position = 1),
		(select label from app.application_form_fields where form_key = 'school_application' and position = 1),
		(select count(*)::text from app.school_requirements r join app.schools s on s.id = r.school_id where s.slug = 'yonsei-university' and r.degree = 'ma')]`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got[:4], []string{"Edited true", "Edited", "Edited", "Edited"}) || got[4] == "0" {
		t.Fatalf("after the seed again: %v", got)
	}
}

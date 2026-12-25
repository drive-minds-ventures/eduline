# Universities, document lists and forms

The database is the source for university data. Staff keep it up to date there (admin editing is the next step);
nothing imports spreadsheets or JSON files when the server starts.

## Tables

| Table | What it holds |
| --- | --- |
| `app.schools` | One row per university: slug, names, city, kind, degrees, languages, scholarship/dorm flags, `published`, and `match_names` (every spelling used in Bitrix24, the robots, the sheets and the app, squeezed by `crm.normSchool`). |
| `app.school_pages` | The student app's university pages (University Finder data), one per school and level (`undergrad`, `grad`, `college`): `summary` for the list and `detail` for the page, in the app's own shape. |
| `app.study_fields` | The app's field-of-study descriptions. |
| `app.school_requirement_sets`, `app.school_requirements` | Each university's bachelor's (`ba`) and master's (`ma`) document list, in mn / mn_plus / kr sections. |
| `app.application_forms`, `app.application_form_fields` | The Seoul D2 forms (contract, school application and the rest) with their fields. |
| `app.crm_requirement_status` | Each student's progress on their list. |

## Where the data came from

Migrations 00025 and 00026 filled these tables once, on 2026-12-14, from:

- the student app's bundled University Finder pages (79 pages, compiled 2026-10-22), now removed from the app;
- the team's bachelor's and master's checklist workbooks (41 and 26 universities) and the Seoul D2 workbook's
  Forms tab (5 forms, 82 fields);
- the system reference export (Bitrix24 school fields, robot names, the language team's sheets), used to match
  names only. The export holds secrets and is never committed.

The migrations insert with `on conflict do nothing`, so running them again never overwrites staff edits.

### How the sources were matched

Every school name in every source resolves to exactly one `app.schools` row (76 rows; 57 have app pages and are
published, the other 19 are unpublished until staff fill them in):

- 43 universities have checklists; 16 more have only app pages; 17 more appear only by name in Bitrix24 or the
  language team's sheets (no city, Korean name or page yet).
- Spellings merged into one row: Ewha Women's / Ewha Womans; SKKU Seoul and Suwon campuses (one checklist);
  Hanyang Seoul / ERICA spellings (ERICA keeps its own row); "DONGKUK" → Dongguk; "SEOUL NAT'L UNIVERSITY" → Seoul
  National; "Kyung In Women's University College" → Kyung-in; "Ajou Motor (Коллеж)" → Ajou Motor College;
  "SAMYUOK UNIVERSITY" → Sahmyook (a reading of the typo). Bitrix24's "Бусад" (Other) has no row.
- Where sources disagreed: the city is the undergraduate page's region (Gachon, Daegu and Yeungnam differ between
  their pages); the Korean name is the checklist's; colleges with a bachelor's checklist (Seojeong, Kyung-in,
  Shinansan, Induk, Jangan) have degrees `ba` and `college`; `d4` was added for the 25 schools on the language
  team's D4 list; the dorm flag is the app's.

`crm/seed_test.go` checks the counts, the name matching and the form formats.

## Identifier fields

The Forms tab typed passport, blue card, phone, bank account and zip code fields Number. They are stored as text
with a `format` (phone, passport, arc, postal_code, bank_account), so letters, a leading + and leading zeros are
kept. `crm.CheckFieldValue` checks an answer against its format, and GET /admin/v1/crm/requirements/forms returns
each format's pattern for the forms to use.

## Where it shows

- Students: the university list and pages from `GET /v1/universities`, `/v1/universities/{id}` and
  `/v1/study-fields` (published schools only); the Бичиг баримт tab from `GET /v1/school-documents?page=<page id>`
  (or `name=&degree=`).
- Staff: `/admin/v1/crm/requirements…` and a Seoul university item's list and progress at
  `/admin/v1/crm/flow/requirements/1050/{id}`.
- Students' university choices (up to three applying from Mongolia, five from Korea, in order of preference): `GET/PUT /v1/school-choices`, kept in
  `app.student_school_choices`. Staff approve or decline each on the student's card
  (`/admin/v1/crm/record/{et}/{id}/school-choices…`); approving writes it into a free school slot of the C7/C9 deal,
  only before 4.1 Гэрээ байгуулах.
- Korean language centres (D4): `GET /v1/language-schools`, from `app.schools` rows of kind `language_school`
  (published only). Their `details` hold what the app shows (shortName, fullName, district, terms, openTerm,
  installments, dormNote, noDorm, fees, paymentNote); what is missing reads "ask your consultant" in the app.
  Migration 00079 seeded eight centres with their names, cities and districts only: staff fill in the rest.
- A D4 student's language centre: `GET/PUT /v1/language-school-choice`, kept in `app.student_language_schools`.
  Staff see it on the student's card (`/admin/v1/crm/record/{et}/{id}/language-school`) next to the D4 deal's
  D4 Сонгосон сургууль, which they set in Bitrix24 themselves (robot 265 reads it at WON).

# University document and form requirements

`backend/internal/modules/crm/data/requirements.json` is built from the team's
Drive workbooks (bachelor's checklist, master's checklist, and the Seoul D2 process
workbook's Forms tab). The backend embeds it and imports it into
`app.school_requirement_sets`, `app.school_requirements`, `app.application_forms`
and `app.application_form_fields`.

## Refresh after the sheets change

1. Download the three workbooks as .xlsx.
2. `python3 -I docs/requirements/convert.py BACHELOR.xlsx MASTER.xlsx SEOUL_D2.xlsx`
   (needs openpyxl). It rewrites the JSON and lists what looked odd in the sheets under `anomalies`.
3. New university tab? Add a row to `school-names.json` (sheet name, slug, names,
   Bitrix spellings as aliases) before converting.
4. Run `(cd backend && go test ./internal/modules/crm/...)`.

## Import

- On start with `MIGRATE_ON_START=true` the server imports the file when its
  sha256 differs from the last import (`app.reference_imports`).
- By hand: `eduline import-requirements [--force]`.
- Universities in the sheets that are missing from `app.schools` are added
  unpublished. Existing schools are matched by slug or name and never renamed or
  published.
- Students' progress (`app.crm_requirement_status`) is kept across imports.

## Where it shows

- Staff: `/admin/v1/crm/requirements…` and a Seoul university item's list and progress at
  `/admin/v1/crm/flow/requirements/1050/{id}`.
- Students: the Бичиг баримт tab on a university page in the student app, from `GET /v1/school-documents?name=&degree=`.
  It matches the page's name (as is, then without brackets) against `app.schools.match_names`, reads the tables each
  time and sends only document titles, parts and the conditional flag. Publishing a school doesn't affect it.

## Identifier fields

The Forms tab types passport, blue card, phone, bank account and zip code fields Number. The converter stores them
as text with a `format` (phone, passport, arc, postal_code, bank_account), chosen from the field's label in
`FORMATS` in convert.py, so letters, a leading + and leading zeros are kept. `crm.CheckFieldValue` checks an answer
against its format, and GET /admin/v1/crm/requirements/forms returns each format's pattern for the forms to use.
A new identifier field whose label the rules don't recognise is still stored as text and listed under `anomalies`.

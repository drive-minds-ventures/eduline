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

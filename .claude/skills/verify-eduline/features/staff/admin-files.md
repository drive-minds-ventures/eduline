# Admin files & student document index

Staff manage internal folders and files (up to 50 MiB, stored in S3 with metadata in Postgres) at `/admin/files`, and browse a unified index of student uploads, signed contracts, and tagged staff files in the `Сурагчдын файлууд` tab. With `CRM_MIRROR=1` on the demo portal, `app.crm_application_facets` powers school, pipeline, stage, document type, source, and consultant filtering through the `Шүүлтүүр` button and removable pill chips.

## Sub-features

- `files-browse` browse `Миний файлууд`, `Надтай хуваалцсан`, `Сурагчдын файлууд`, and `Бүх файлууд` (admin only), plus breadcrumb navigation and portaled three-dot row action menus.
- `files-crud` create folders (`Шинэ хавтас`), upload files (up to 50 MiB), rename, move, tag (`Шошго / Холбох`), and delete nodes.
- `files-share` share a folder or file (`Хуваалцах`) with all staff, a team, or an individual user as `view` or `edit`.
- `files-preview` native in-app previews for PDF, images, CSV (sticky header table), Markdown, plain text/JSON, and audio/video; Office files fall back to download.
- `files-index` filter unified student uploads, signed contracts, and tagged staff files via the `Шүүлтүүр` button and color-coded pill chips, and group by list, student (`Сурагчаар`), or school (`Сургуулиар`).
- `files-scoping` team and role scoping (`surgalt` sees academy/training contracts and its shared folders; `kt` is blocked from student documents; `eduline_view_as` enforces the impersonated persona).

## How to get to it (user POV)

- Sign in to `http://localhost:8084/admin/` as `dashboard@example.com` / `demo1234`, dismiss any first-visit tour (`Алгасах`), and open `Файлууд` in the sidebar (or go straight to `http://localhost:8084/admin/files`).
- Switch tabs with the segmented control: `Миний файлууд`, `Надтай хуваалцсан`, `Сурагчдын файлууд`, `Бүх файлууд`.
- Open a folder such as `Сурагчдын материалууд`, click the row's three-dot button (`…`) to open `Урьдчилан харах`, `Татах`, `Хуваалцах`, `Нэр солих`, `Зөөх`, `Шошго / Холбох`, or `Устгах`.
- Click a PDF or `Inha-admission-checklist.csv` row to open the full-size preview modal.
- In `Сурагчдын файлууд`, click `Шүүлтүүр`, pick a field (`Сургууль`, `Чиглэл`, `Үе шат`, `Эх сурвалж`, `Баримтын төрөл`, `Зөвлөх`), and pick a value inside the chip's searchable popover.

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin`, and `$V doctor` reports `doctor: ok`, `admin: ok`, and `S3 on`.
- Confirm `app.crm_application_facets` is populated (`$V psql -c "select count(*) from app.crm_application_facets"` > 0).

- **API browse & index.**
  - `$V api GET '/admin/v1/files?scope=mine' --as dashboard@example.com --save admin-files-mine` → HTTP 200 with seeded folders (`Сурагчдын материалууд`, `Миний тэмдэглэл`).
  - `$V api GET /admin/v1/files/index --as dashboard@example.com --save admin-files-index` → HTTP 200 containing `student_doc`, `contract`, and `staff_file` items.
  - `$V api GET /admin/v1/files/index/filters --as dashboard@example.com --save admin-files-filters` → HTTP 200 with `mirrorReady: true`, non-empty `schools`, `pipelines`, and `docTypes`.
- **API create & read-back.**
  - `$V api POST /admin/v1/files/folders '{"name":"Verify Test Folder"}' --as dashboard@example.com --save admin-files-create` → HTTP 201 with created node `id`.
  - Confirm via `GET /admin/v1/files?scope=mine`, then clean up with `DELETE /admin/v1/files/nodes/<id>` → HTTP 204.
- **API scoping.**
  - `$V api GET /admin/v1/files/index --as test.teacher@example.com --save admin-files-teacher-scope` → HTTP 200 scoped to `surgalt` (training contract + shared `surgalt` folder; no unrelated `d2kr`/`d2mn` deal contracts).
- **Screens (`1440×900` desktop).**
  - Open `Сурагчдын материалууд` and open a row's three-dot menu → verify the menu floats outside the table card with no inner vertical scrollbar. Save `eduline-admin-files-folder-menu.png`.
  - Preview a PDF and `Inha-admission-checklist.csv` → verify full-width preview body and sticky CSV header. Save `eduline-admin-files-preview-pdf.png` and `eduline-admin-files-preview-csv.png`.
  - Open `Хуваалцах` on `Сурагчдын материалууд` → verify the `Бүх ажилтнууд` share row renders cleanly with auto-width selects. Save `eduline-admin-files-share-modal.png`.
  - Open `Сурагчдын файлууд`, click `Шүүлтүүр`, pick `Сургууль`, and select a school → verify the color-coded chip and filtered table rows. Save `eduline-admin-files-student-index.png`.
- **Proof.** The saved `.http.txt` files and screenshots in `$($V evidence)`.

## Gotchas

- `CRM_MIRROR=1` is required so `app.crm_application_facets` is populated from the demo portal; give the background `crmsync` job a few seconds after `up` before checking `/admin/v1/files/index/filters`.
- `dashboard@example.com` and `test.teacher@example.com` work as bearer tokens with `$V api --as` in this checkout because `/v1/auth/login` accepts seeded staff accounts on dev; browser sessions still use the `eduline_staff` cookie.
- If `S3 off` appears in `$V doctor`, seeded file previews and uploads return `503 storage_unavailable` (start `docker compose up -d s3`).
- `eduline-verify` seeds into its own database and the `eduline-verify` S3 bucket, separate from the developer's Docker stack on `:8080`/`:8082`.

# Training admin workspace (Сургалт)

Teachers and managers work in the integrated `Сургалт` workspace inside the staff dashboard (`/admin/`). Teachers land on `Өнөөдөр` with today's sessions and action inbox, browse a 3-column class card grid under `Ангиуд` with attendance tracking and curriculum pacing inside the class drawer, and check schedules on `Хуваарь`. Managers and admins see the `Тойм` overview, dynamic color-coded `Түвшин & Сурагчид`, the training `Хүснэгт` spreadsheet with Excel export, and `/admin/settings/training` setup health.

## Sub-features

- `tr-ws-home` `/admin/` (`Өнөөдөр` for `test.teacher@` with today's sessions, unmarked past count, active students, action inbox; `/admin/team` `Тойм` for `dashboard@` in the `Сургалт` team with level demand vs supply bars and teacher load table).
- `tr-ws-classes` `/admin/classes` 3-column card grid (level color bars, seats, schedule, `ирцгүй` / `хүлээгдэж буй` / `Дүн тавих` badges; sidebar `Ангиуд` carries unmarked count badge; teachers see own and unassigned classes with 0-count level chips hidden; managers/admins filter by teacher, schedule, unmarked, and grading KPIs).
- `tr-class-drawer` right-side `TrainingClassDrawer`:
  - `open` / `full` classes default to Roster with a schedule-only `Хуваарь` tab (no attendance matrix, no `Дараагийн сэдэв` pacing bar, readiness hint before start).
  - `in_progress` classes show top-bar curriculum pacing (`Дараагийн сэдэв: …` + optional `Сэдэв сонгох` dropdown), lifecycle actions (`Бүртгэл нээх`, `Бүртгэл хаах`, `Хичээл эхлүүлэх`, `Хичээл дуусгах`, `Анги цуцлах`), one auto-expanded `Одоогийн хичээл` (`↑↓` + `P`/`L`/`A`/`E` + `Бүгд ирсэн & Хадгалах`), collapsed `Өмнөх хичээлүүд` and schedule-only `Ирээдүйн хичээлүүд`, `Матриц` attendance matrix view (future columns dimmed/disabled), `Сурагчид` tab linking to the student drawer, and contextual `Дүн тавих` final exam grading.
  - `completed` / `cancelled` classes hide pacing and session CRUD; managers own admissions/add/approve/reject/transfer/pause/withdraw controls.
- `tr-ws-levels` `/admin/students` (teacher `Миний сурагчид` only; managers redirect to `/admin/flow/spa` or `/admin/flow/deal`).
- `tr-ws-deals` `/admin/flow/deal` (`① Гэрээний өмнө · Элсэлт & Гэрээ`, indigo, managers/admins/viewers/accountants): 4-stage Postgres admissions and re-enrollment funnel (`Бүртгэл үүссэн`, `Анги сонгоогүй`, `Гэрээ хүлээгдэж буй`, `Төлбөр хүлээгдэж буй`), `Бүгд / Шинэ / Дараагийн түвшин` origin filter, `paymentReportedAt` priority sorting (amber badge), Stage 1 legacy `1.3.0` request badge/chip (`Шалгалт хүссэн (1.3.0)`) and expired-test badge/chip (`Хугацаа дууссан`), level chips and shortage pills, inline actions (quick level picker, `QuickEnrollModal`, `TrainingContractModal`, manager-only `markPaid`), and `Bitrix C3 (хуучин)` toggle.
- `tr-ws-spa` `/admin/flow/spa` (`② Гэрээний дараа · Суралцаж байгаа`, teal, managers/admins/viewers/accountants): clean studying-students list (`active` / `paused` matching the `JourneyTabs` Phase 2 badge) with level lanes, search, sort, and `Ирц <80%` / `Түр зогсоосон` / `Гадаад (3A+)` filters (no inline level chips, bulk moves, or appointments sub-tab).
- `tr-student-drawer` `TrainingStudentDrawer` with `.actzone` + 4 collapsible `.scard` step windows (`1 Түвшин тогтоох`, `2 Анги сонгох`, `3 Гэрээ`, `4 Төлбөр`) matching `KrDealFlow` (collapsing to one `.sflow-done` bar when active & paid), `TrainingContractModal` (`Гэрээ харах` / manager `Гэрээ хүчингүй болгох`), plus the unified `Бүртгэлтэй анги` & attendance card. For automated tests, both managers and teachers see the method/score summary and `Хариулт харах` → `TrainingPlacementAttemptModal`. Managers also see: inline `Товлох`/`Цуцлах` for open legacy `1.3.0` requests, `"Дахин шалгалт өгүүлэх"` reset button when placed by test/beginner with no active enrollment, muted `"Өмнөх оролдлого"` styling after clearing level, and an amber warning callout when `hasExpiredPlacementAttempt` is true.
- `tr-placement-test-builder` `/admin/curriculum?sub=placement-test` (and linked from `/admin/settings/training`): manage the automated Korean placement test draft with collapsible question rows (collapsed by default), bottom `+ Асуулт нэмэх`, delete confirmation for non-empty questions, no default pre-selected correct option, unified `beginnerCourseId` saved with draft/publish, 1-indexed Mongolian client-side validation before publish confirm (auto-expand + scroll to failing question), image/audio media upload, score bands mapped to active courses, live student-style preview (`Урьдчилан харах`), publish (`Нийтлэх`), pause/activate toggle, and `409 course_in_placement_test` guard.
- `tr-activity-bell` top-bar bell (`#191` `app.student_activity`) receives `placement_test` (`Түвшин тогтоох тест өглөө: 6/8 → 2A`) `placement_beginner` (`Анхан шат (1A) сонголоо`), and, from apps before 1.4.0, `placement_meeting` / `placement_meeting_cancelled` (also counted on the ① menu item and listed on the manager's home) for the deal owner and active `surgalt` managers (`test.manager@example.com` has demo `bitrix_user_id = 9002`). Clicking opens the student's training drawer directly via `ActivityBellHost`.
- `tr-ws-calendar` `/admin/calendar` inside `surgalt` (class sessions and meetings only for teachers and admins/directors; `slotMaxTime` expands to `24:00:00` for evening sessions past 22:00 ULAT).
- `tr-ws-sheet` `/admin/sheet` inside `surgalt` (visible to managers/admins or in Advanced mode, hidden from teachers in Simple mode; five presets: `Төлбөр / Гэрээ хүлээгдэж буй`, `Ирц муу (<80%)`, `Гадаадад суралцах (3A+)`, `Бүх ангиуд`, `Бүх сурагчид`; Excel `.xlsx` and TSV copy; optional switch to legacy C3 CRM sheet).
- `tr-ws-settings` `/admin/settings/training` (setup health checklist, level progression chains, courses/curriculum/schedules, links to `/settings/prices` and `/settings/staff`).

## How to get to it (user POV)

- **Teacher (`test.teacher@example.com` / `demo1234`).** Sign in at `http://localhost:8084/admin/`. Lands directly in `Сургалт` on `Өнөөдөр` (`/admin/`). Sidebar links: `Өнөөдөр` (`/admin/`), `Ангиуд` (`/admin/classes`), `Хуваарь` (`/admin/calendar`), `Миний сурагчид` (`/admin/students`). `Хүснэгт`, `Хөтөлбөр`, and `Аялал` (`①` / `②`) stay hidden even in Advanced mode, and teachers cannot enroll, approve, transfer, pause, withdraw, or mark paid.
- **Manager (`test.manager@example.com` / `demo1234`).** Sign in at `http://localhost:8084/admin/` (`Тойм` in `Сургалт`). Sidebar shows `1 Гэрээний өмнө` (`/admin/flow/deal`) and `2 Суралцаж байгаа` (`/admin/flow/spa`) with live counts, plus `Ангиуд`, `Хуваарь`, `Хүснэгт`, and `Хөтөлбөр` (no redundant `/admin/students` link).
- **Admin (`dashboard@example.com` / `demo1234`).** Sign in at `http://localhost:8084/admin/` (`Ерөнхий тойм`). Click the `Сургалт` team row (or switch team to `Сургалт`) to open `/admin/team` (`Тойм`). Navigate `/admin/flow/deal`, `/admin/flow/spa`, `Ангиуд` (`/admin/classes`), `Хуваарь` (`/admin/calendar`), `Хүснэгт` (`/admin/sheet`), `Хөтөлбөр` (`/admin/curriculum`), and `Тохиргоо` → `Сургалт` (`/admin/settings/training`).

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin --no-web` (or `$V up --admin`) ends with `doctor: ok`, `admin: ok`.
- Seeded accounts (password `demo1234`): `test.teacher@example.com` (`Ким Сүжин багш`, `surgalt` staff), `test.manager@example.com` (`Сургалтын менежер`, `surgalt` manager), and `dashboard@example.com` (admin).
- Seeded CRM funnel states on stage accounts: `test.academy.3@example.com` (pending + signed contract + `payment_reported_at`, Stage 5), `test.academy.4@example.com` (open `requested` assessment, Stage 2), `test.academy.5@example.com` (pending unsigned contract, Stage 4), `test.higher@example.com` (`repeat_required` 2A, Stage 3 returning).
- Seeded class `1B · Оройн анги (Да–Пү 18:30)` is `31000000-0000-4000-8000-000000000004`, with 3 marked past sessions and today's 18:30–20:30 ULAT session `51000000-0000-4000-8000-000000000004`, and student `test.academy@example.com`.
- Seeded D2/D4-only student `test.language@example.com` has no `academy` program; `test.academy.2@example.com` and `test.academy.6@example.com` are unplaced academy students.

- **Sessions & matrix API.**
  - `$V api 'GET' '/admin/v1/training/sessions?from=<yesterday>&to=<+7d>' --staff test.teacher@example.com --save tr-admin-sessions` → HTTP 200, includes `51000000-0000-4000-8000-000000000004`.
  - `$V api GET /admin/v1/training/classes/31000000-0000-4000-8000-000000000004/attendance-matrix --staff test.teacher@example.com --save tr-admin-matrix` → HTTP 200.
- **Students & eligibility API.**
  - `$V api 'GET' '/admin/v1/training/students?limit=200' --staff dashboard@example.com --save tr-admin-students` → HTTP 200.
  - `$V api GET /admin/v1/training/students/<test.academy id> --staff test.teacher@example.com --save tr-admin-student-detail` → HTTP 200 (`eligibleLevelCode: "1B"`).
  - `$V api 'GET' '/admin/v1/training/students/<test.academy id>/attendance?limit=20' --staff test.teacher@example.com --save tr-admin-student-att` → HTTP 200 (3 seeded items).
  - `$V api PATCH /admin/v1/training/students/<test.language id>/eligibility '{"courseId":"21000000-0000-4000-8000-000000000001"}' --staff dashboard@example.com --save tr-admin-elig-d4-blocked` → HTTP 404.
  - `$V api PATCH /admin/v1/training/students/<test.academy.2 id>/eligibility '{"courseId":"21000000-0000-4000-8000-000000000001"}' --staff test.teacher@example.com --save tr-admin-elig-teacher-place` → HTTP 200 (`1A`).
  - `$V api PATCH /admin/v1/training/students/<test.academy.2 id>/eligibility '{"courseId":"21000000-0000-4000-8000-000000000002"}' --staff test.teacher@example.com --save tr-admin-elig-teacher-blocked` → HTTP 403 `forbidden`.
  - `$V api PATCH /admin/v1/training/students/<test.academy.2 id>/eligibility '{"courseId":"21000000-0000-4000-8000-000000000002"}' --staff dashboard@example.com --save tr-admin-elig-admin-override` → HTTP 200 (`1B`).
  - `$V api GET /admin/v1/training/students/<test.academy.2 id> --staff dashboard@example.com --save tr-admin-elig-readback` → HTTP 200 (`eligibleLevelCode: "1B"`, `source: "staff_override"`).
- **RBAC lock & contract API.**
  - `$V api POST /admin/v1/training/classes/31000000-0000-4000-8000-000000000004/enrollments '{"studentId":"<test.academy.2 id>"}' --staff test.teacher@example.com --save tr-rbac-teacher-enroll` → HTTP 403.
  - `$V api PATCH /admin/v1/training/classes/31000000-0000-4000-8000-000000000004/enrollments/<test.academy id> '{"status":"paused"}' --staff test.teacher@example.com --save tr-rbac-teacher-status` → HTTP 403.
  - `$V api PATCH /admin/v1/training/classes/31000000-0000-4000-8000-000000000001/enrollments/<test.academy.3 id> '{"markPaid":true}' --staff test.teacher@example.com --save tr-rbac-teacher-paid` → HTTP 403.
  - `$V api 'GET' '/admin/v1/students/<test.academy.3 id>/contract?scope=training&classId=31000000-0000-4000-8000-000000000001' --staff test.manager@example.com --save tr-mgr-contract` → HTTP 200.
- **Placement test admin API.**
  - `$V api GET /admin/v1/training/placement-test --staff test.manager@example.com --save tr-admin-pt-get` → HTTP 200 (draft, published version, active flag, beginner course, bands).
  - `$V api PATCH /admin/v1/training/courses/21000000-0000-4000-8000-000000000001 '{"active":false}' --staff test.manager@example.com --save tr-admin-course-guard` → HTTP 409 `course_in_placement_test`.
  - `$V api PATCH /admin/v1/training/placement-test '{"active":null}' --staff test.manager@example.com --save tr-admin-active-null` → HTTP 400.
  - `$V api GET /admin/v1/crm/activity --staff test.manager@example.com --save tr-admin-bell` → HTTP 200 (lists `placement_test` and `placement_beginner` events once students submit/pick beginner).
- **Placement test & 4-stage funnel screens (`1440×900` desktop).**
  - `07-admin-placement-test-builder.png`: sign in as `test.manager@example.com` / `demo1234`, dismiss tour if shown, open `/admin/curriculum?sub=placement-test`. Verify draft questions, score bands, and `Урьдчилан харах` / `Нийтлэх` controls.
  - `08-admin-placement-test-preview.png`: click `Урьдчилан харах` and select an option to verify interactive preview.
  - `09-admin-deals-4stage.png`: open `/admin/flow/deal`. Verify 4 stages and no manual `Түвшин тогтоох` stage or `AssessmentModal`.
  - `10-admin-student-attempt-review.png`: after `test.academy.2@example.com` completes the placement test, click `test Тэмүүлэн Алхам2`, verify `Автомат тест` + score, and click `Хариулт харах` to open `TrainingPlacementAttemptModal`.
  - `11-teacher-student-attempt-review.png`: enroll and activate `test Тэмүүлэн Алхам2` into an open class of their placed level assigned to `test.teacher@example.com` (teachers on `/admin/students` `Миний сурагчид` only see `active`/`paused` students in their own classes), sign out, sign in as `test.teacher@example.com`, open `/admin/students` → `test Тэмүүлэн Алхам2`, verify the placement card is visible to teachers, and click `Хариулт харах`.
- **Teacher screens (`1440×900` desktop).**
  - `01-teacher-today.png`: sign in as `test.teacher@example.com` / `demo1234`, dismiss tour (`Алгасах`). Verify sidebar shows `Өнөөдөр`, `Ангиуд`, `Хуваарь`, `Миний сурагчид`, and NO `Гэрээний өмнө` / `Хүснэгт` / `Хөтөлбөр` even in `Дэлгэрэнгүй` mode.
  - `02-teacher-classes-grid.png`: click `Ангиуд` (`/admin/classes`). Verify 3-column grid and no 0-count level chips.
  - `03-teacher-class-open-prestart.png`: open an `open` (pre-start) class card (`1A`). Verify Roster defaults, second tab is `Хуваарь`, no `Дараагийн сэдэв`, and clicking `Хуваарь` shows `Анги эхлэхэд ирц бүртгэл нээгдэнэ.` with no matrix toggle.
  - `04-teacher-class-inprogress-sessions.png`: open `1B · Оройн анги` (`in_progress`). Verify top-bar `Дараагийн сэдэв`, auto-expanded `Одоогийн хичээл` (`8-р бүлэг`), and collapsed `Ирээдүйн хичээлүүд`.
  - `05-teacher-class-matrix.png`: switch to `Матриц` and verify future session cells are disabled.
  - Switch back to `Хичээлээр`, mark today's session `Ирсэн`, click `Ирц хадгалах`, and verify read-back via `GET /admin/v1/training/students/<test.academy id>/attendance` (`total: 4`, saved as `tr-admin-att-after-ui`).
  - `06-teacher-student-drawer.png`: open `Сурагчид` inside `1B` drawer (no `+ Сурагч нэмэх`, no contract/payment badges), click `test Тэмүүлэн`. Verify no CRM `.scard` steps, no `Төлбөр баталгаажуулах`, no `Гэрээ харах`, no `Түр зогсоох` / `Гаргах` / `Шилжүүлэх`, and attendance history is shown.
  - `07-teacher-my-students.png`: open `/admin/students` (`Миний сурагчид`). Verify clean rows without inline level chips and without `Хүснэгт / Excel`.
  - `08-teacher-calendar.png`: open `/admin/calendar`. Verify FullCalendar grid shows `1B · Оройн анги` / `8-р бүлэг`.
- **Manager screens (`1440×900` desktop).**
  - `09-manager-overview.png`: sign in as `test.manager@example.com` / `demo1234`. Verify sidebar shows `1 Гэрээний өмнө` and `2 Суралцаж байгаа` with no duplicate `Түвшин & Сурагчид` link.
  - `10-manager-deals-funnel.png`: open `/admin/flow/deal`. Verify 4 stages, `test Тэмүүлэн Алхам3` (amber `Төлбөр мэдэгдсэн`), `test Тэмүүлэн Алхам5`, `test Анужин`.
  - `11-manager-drawer-payment-reported.png`: click `test Тэмүүлэн Алхам3`. Verify Step 4 open, `Сурагч төлбөр төлсөн гэж мэдэгдсэн`, single `Төлбөр баталгаажуулах`, no empty attendance block.
  - `12-manager-drawer-returning.png`: click `test Анужин`. Verify Step 2 active (`Ангид бүртгэх`), no stale contract/payment dates in Steps 3 & 4, prior class in folded history.
  - `13-manager-phase2-spa.png`: click `2 Суралцаж байгаа` (`/admin/flow/spa`). Verify tab badge matches displayed rows, no inline level-move chips, no `Түвшин тогтоогоогүй` lane.
- **Admin screens (`1440×900` desktop).**
  - `14-admin-training-sheet.png`: sign in as `dashboard@example.com` / `demo1234`, click `Сургалт`, open `Хүснэгт` (`/admin/sheet`), inspect presets and rows.
  - `15-admin-settings-training.png`: open `/admin/settings/training`. Verify `Тохиргооны эрүүл мэнд` and `Түвшний шатлал`.
- **Proof.** The saved `.http.txt` files and screenshots (`07`–`11` for automated placement test + funnel, plus full workspace captures when running all screens) in `$($V evidence)`.

## Gotchas

- `dashboard@example.com` has no default team (director mode) so it opens `Ерөнхий тойм`; click `Сургалт` to enter the `surgalt` workspace.
- `Хүснэгт` (`/admin/sheet`), `Хөтөлбөр`, and `Аялал` (`①`/`②`) stay hidden from teachers even in `Дэлгэрэнгүй` mode.
- `POST .../enrollments`, `POST .../transfer`, `PATCH .../enrollments/{studentId}` with `status` (without `examResult`), `markPaid`, or `markContracted` return `403 forbidden` for teachers.
- `open`/`full` classes report `0` unmarked sessions even if a session timestamp is in the past.
- `PATCH .../eligibility` rejects D2/D4-only students (e.g. `test.language@example.com`) with `404` and returns `403 forbidden` when a teacher tries to move an already-placed student.
- Standalone `/admin/training/classes` remains accessible in Advanced mode or by direct URL.
- Session times on `/calendar` and in the attendance matrix are anchored to ULAT (`Asia/Ulaanbaatar`); browsers in other timezones display local equivalents.

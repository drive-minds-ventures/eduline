# Training admin workspace (Сургалт)

Teachers and managers work in the integrated `Сургалт` workspace inside the staff dashboard (`/admin/`). Teachers land on `Өнөөдөр` with today's sessions and action inbox, browse a 3-column class card grid under `Ангиуд` with attendance tracking and curriculum pacing inside the class drawer, and check schedules on `Хуваарь`. Managers and admins see the `Тойм` overview, dynamic color-coded `Түвшин & Сурагчид`, the training `Хүснэгт` spreadsheet with Excel export, and `/admin/settings/training` setup health.

## Sub-features

- `tr-ws-home` `/admin/` (`Өнөөдөр` for `test.teacher@` with today's sessions, unmarked past count, active students, action inbox; `/admin/team` `Тойм` for `dashboard@` in the `Сургалт` team with level demand vs supply bars and teacher load table).
- `tr-ws-classes` `/admin/classes` 3-column card grid (level color bars, seats, schedule, `ирцгүй` / `хүлээгдэж буй` / `Дүн тавих` badges; sidebar `Ангиуд` carries unmarked count badge; teachers see own and unassigned classes; managers/admins filter by teacher and schedule).
- `tr-class-drawer` right-side `TrainingClassDrawer` with top-bar curriculum pacing (`Дараагийн сэдэв: …` + optional `Сэдэв сонгох` dropdown), lifecycle actions (`Бүртгэл нээх`, `Бүртгэл хаах`, `Хичээл эхлүүлэх`, `Хичээл дуусгах`, `Анги цуцлах`), one auto-expanded `Одоогийн хичээл` (`↑↓` + `P`/`L`/`A`/`E` + `Бүгд ирсэн & Хадгалах`) with collapsed `Өмнөх хичээлүүд` and `Ирээдүйн хичээлүүд`, `Матриц` attendance matrix view, `Сурагчид` tab linking to the student drawer, and contextual `Дүн тавих` final exam grading.
- `tr-ws-levels` `/admin/students` (`Түвшин & Сурагчид`) with dynamic color-coded level chips and capacity indicators, status filters (`Бүгд`, `Түвшингүй`, `Ангид ороогүй`, `Ангид буй`, `Ирц <80%`, `Шалгалтын тов`, `Гадаад (3A+)`), `Шалгалтын тов` appointments sub-tab, two-tier eligibility updates (`PATCH /admin/v1/training/students/{id}/eligibility`, blocking D2/D4-only students with `404`), and bulk level moves.
- `tr-student-drawer` consolidated 2-card `TrainingStudentDrawer` (`Түвшин ба үнэлгээ` + single `Бүртгэлтэй анги` card with status badges, actions, transfer, and class-scoped attendance log; no per-student pacing controls).
- `tr-ws-calendar` `/admin/calendar` inside `surgalt` (class sessions, placement tests, meetings for teachers and admins/directors; `slotMaxTime` expands to `24:00:00` for evening sessions past 22:00 ULAT).
- `tr-ws-sheet` `/admin/sheet` inside `surgalt` (visible to managers/admins or in Advanced mode, hidden from teachers in Simple mode; five presets: `Төлбөр / Гэрээ хүлээгдэж буй`, `Ирц муу (<80%)`, `Гадаадад суралцах (3A+)`, `Бүх ангиуд`, `Бүх сурагчид`; Excel `.xlsx` and TSV copy; optional switch to legacy C3 CRM sheet).
- `tr-ws-settings` `/admin/settings/training` (setup health checklist, level progression chains, courses/curriculum/schedules, links to `/settings/prices` and `/settings/staff`).

## How to get to it (user POV)

- **Teacher (`test.teacher@example.com` / `demo1234`).** Sign in at `http://localhost:8084/admin/`. Lands directly in `Сургалт` on `Өнөөдөр` (`/admin/`). Sidebar links: `Өнөөдөр` (`/admin/`), `Ангиуд` (`/admin/classes`), `Хуваарь` (`/admin/calendar`), `Түвшин & Сурагчид` (`/admin/students`). `Хүснэгт` is hidden in Simple mode.
- **Admin (`dashboard@example.com` / `demo1234`).** Sign in at `http://localhost:8084/admin/` (`Ерөнхий тойм`). Click the `Сургалт` team row (or switch team to `Сургалт`) to open `/admin/team` (`Тойм`). Navigate `Ангиуд` (`/admin/classes`), `Түвшин & Сурагчид` (`/admin/students`), `Хуваарь` (`/admin/calendar`), `Хүснэгт` (`/admin/sheet`), `Хөтөлбөр` (`/admin/curriculum`), and `Тохиргоо` → `Сургалт` (`/admin/settings/training`).

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin --no-web` (or `$V up --admin`) ends with `doctor: ok`, `admin: ok`.
- Seeded accounts (password `demo1234`): `test.teacher@example.com` (`Ким Сүжин багш`, `surgalt`) and `dashboard@example.com` (admin).
- Seeded class `1B · Оройн анги (Да–Пү 18:30)` is `31000000-0000-4000-8000-000000000004`, with 3 marked past sessions and today's 18:30–20:30 ULAT session `51000000-0000-4000-8000-000000000004`, and student `test.academy@example.com`.
- Seeded D2/D4-only student `test.language@example.com` has no `academy` program; `test.academy.2@example.com` is an unplaced academy student.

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
- **Teacher screens (`1440×900` desktop).**
  - Sign in as `test.teacher@example.com` / `demo1234`, dismiss tour (`Алгасах`). Verify `Өнөөдөр` and `1B · Оройн анги` render and `Хүснэгт` is absent from the sidebar in Simple mode. Save `01-teacher-today.png`.
  - Click `Ангиуд` (`/admin/classes`). Verify the 3-column class card grid renders. Save `02-teacher-classes-grid.png`.
  - Click `1B · Оройн анги` to open `TrainingClassDrawer`. Verify top-bar `Дараагийн сэдэв` and auto-expanded `Одоогийн хичээл` (`8-р бүлэг · Хобби ба амралтын өдөр`). Save `03-teacher-class-drawer-sessions.png`.
  - Switch to `Матриц` and verify the attendance matrix table renders. Save `04-teacher-class-drawer-matrix.png`.
  - Switch back to `Хичээлээр`, mark today's session `Ирсэн`, click `Ирц хадгалах`, and verify read-back via `GET /admin/v1/training/students/<test.academy id>/attendance` (`total: 4`, saved as `tr-admin-att-after-ui`).
  - Open `Сурагчид` inside the class drawer and click `test Тэмүүлэн`. Verify the 2-card `TrainingStudentDrawer` (`Түвшин ба үнэлгээ` + the enrolled class card heading `1B · Оройн анги (Да–Пү 18:30)`, or `Бүртгэлтэй анги` when unenrolled; no `Дараагийн сэдэв` button). Save `05-teacher-student-drawer.png`.
  - Close the drawer and click `Хуваарь` (`/admin/calendar`). Verify the FullCalendar grid shows `1B · Оройн анги` / `8-р бүлэг`. Save `06-teacher-calendar.png`.
- **Admin screens (`1440×900` desktop).**
  - Clear cookies and `localStorage`, sign in as `dashboard@example.com` / `demo1234`, dismiss tour, and click `Сургалт` on `Ерөнхий тойм` (`/admin/team`). Verify `Тойм`, `Түвшний хуваарилалт`, and `Багш нарын ачаалал ба ирц`. Save `07-admin-surgalt-overview.png`.
  - Click `Түвшин & Сурагчид` (`/admin/students`). Verify dynamic level chips and student rows. Save `08-admin-levels-students.png`.
  - Click `Хүснэгт` (`/admin/sheet`), verify the 5 presets, click `Бүх сурагчид`, and verify color-coded rows. Save `09-admin-training-sheet.png`.
  - Open `/admin/settings/training`. Verify `Тохиргооны эрүүл мэнд` and `Түвшний шатлал`. Save `10-admin-settings-training.png`.
- **Proof.** The saved `.http.txt` files and all 10 screenshots in `$($V evidence)`.

## Gotchas

- `dashboard@example.com` has no default team (director mode) so it opens `Ерөнхий тойм`; click `Сургалт` to enter the `surgalt` workspace.
- `Хүснэгт` (`/admin/sheet`) is intentionally hidden from teachers in Simple mode (toggle `Нарийвчилсан` or sign in as manager/admin).
- `PATCH .../eligibility` rejects D2/D4-only students (e.g. `test.language@example.com`) with `404` and returns `403 forbidden` when a teacher tries to move an already-placed student.
- Standalone `/admin/training/classes` remains accessible in Advanced mode or by direct URL.
- Session times on `/calendar` and in the attendance matrix are anchored to ULAT (`Asia/Ulaanbaatar`); browsers in other timezones display local equivalents.

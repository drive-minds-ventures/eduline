# Multi-program enrollment and switcher

A student can be enrolled in local Korean language training (`academy`) and at most one study-abroad programme (`language` or `higher`) at the same time; `language` + `higher` together is rejected. Students cannot add or change their own programmes. When a student has two active programmes, a compact switcher (`Хөтөлбөр солих`) appears on Home (`/`) and Profile (`/profile`) and stores the active UI view locally in `AsyncStorage` without changing backend enrollment. Guardians see the same switcher on a dual-enrolled child's `Явц` tab, and staff admins or consultant-managers manage programmes from `/admin/app/users`.

## Sub-features

- `prog-staff-manage` staff add or remove programmes via `POST /admin/v1/students/{id}/programs` and `DELETE /admin/v1/students/{id}/programs/{group}` (admin or consultant-manager only). Rejects `language` + `higher` with `409 study_abroad_conflict`, removing the last active programme with `409 last_active_program`, and removing `academy` while enrolled in a class with `409 active_training_enrollment`. `GET /admin/v1/students?group=<g>` filters via `app.student_programs`.
- `prog-no-self-switch` `PUT /v1/me/profile` trying to change or add `group` on an existing student → `409 group_change_not_allowed`.
- `prog-training-gate` a student without active `academy` in `programs` gets `403 program_not_enrolled` on training mutations (`POST /v1/training/placement-test/attempts`, class enroll, legacy `POST /v1/training/assessments`) and is redirected away from `/training`.
- `prog-student-screen` single-programme students see no switcher (`academy` Home omits Key Dates, Meeting card and Document Box; Profile has no `/training` shortcut). Dual-programme students see `Хөтөлбөр солих` on `/` and `/profile`, switching Home widgets and `/choose` (Training vs schools), persisting across reload.
- `prog-contract-scope` `?scope=training|deal` separates training and study-abroad contracts on student (`/v1/contract`, `/v1/contract/sign`), guardian (`/v1/guardian/children/<id>/contract`), and staff (`/admin/v1/students/<id>/contract`) routes. An `academy`-only student asking for `scope=deal` gets `not_ready` (or `422` on sign).
- `prog-guardian-screen` `/guardian` `Явц` tab shows `Хөтөлбөр солих` for a dual-enrolled child, toggling between the child's training view and study-abroad timeline. Pending banners label `сургалтын гэрээ` vs `элсэлтийн гэрээ`.
- `prog-staff-screen` `/admin/app/users` displays all programme tags per student, counts chip totals via `programs`, and exposes add/remove buttons under the expanded `Бүлэг` row (confirm dialog before removing).

## How to get to it (user POV)

- Student: Home (`/`) and Profile (`/profile`) show the segmented control `Хөтөлбөр солих` with options `Сургалтын төв`, `Хэлний бэлтгэл` or `Үндсэн анги` only when enrolled in 2+ active programmes. The `Хөтөлбөр` tab (`/choose`) switches between Training (`Миний сургалт`, `Түвшин & Бүртгэл`) and university selection to match.
- Guardian: `/guardian` → open a dual-enrolled child → `Явц` tab → `Хөтөлбөр солих`.
- Staff: `/admin/app/users` → expand a student row → `Бүлэг` row has `<label> (Хасах)` when 2+ programmes exist and `+ <label>` buttons for allowed additions. Success toasts: `Хөтөлбөр нэмэгдлээ` and `Хөтөлбөр хасагдлаа`.

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin`, and `doctor` shows `build: current`.
- On a fresh seed: `test.higher@example.com` has `["higher","academy"]` (primary `group: "higher"`), `test.academy@example.com` has `["academy"]` (active training enrollment, linked to `test.guardian@example.com`), `test.academy.2@example.com` has `["academy"]`, and `test.language.2@example.com` has `["language"]`.

- **Baseline.** `$V api GET /v1/me --as test.higher@example.com --save prog-me-higher` → `programs:["higher","academy"]`, `group:"higher"`. Check `test.academy@example.com` (`["academy"]`) and `test.language.2@example.com` (`["language"]`).
- **Training gate.** `$V api POST /v1/training/placement-test/attempts --as test.language.2@example.com --save prog-training-gate-pt` and `$V api POST /v1/training/assessments '{"format":"online"}' --as test.language.2@example.com --save prog-training-gate` → HTTP 403 `program_not_enrolled`.
- **No self-switch.** `$V api PUT /v1/me/profile '{"group":"language"}' --as test.academy.2@example.com --save prog-self-switch` → HTTP 409 `group_change_not_allowed`.
- **Staff RBAC & guards.** Get `test.academy@example.com`'s `id` from `GET /v1/me`:
  - Student token: `$V api POST /admin/v1/students/<id>/programs '{"group":"language"}' --as test.academy@example.com --save prog-rbac-student` → HTTP 403.
  - Non-manager staff: `$V api POST /admin/v1/students/<id>/programs '{"group":"language"}' --staff test.teacher@example.com --save prog-rbac-teacher` → HTTP 403.
  - Last active programme: `$V api DELETE /admin/v1/students/<id>/programs/academy --staff dashboard@example.com --save prog-last-active` → HTTP 409 `last_active_program`.
  - Add `language`: `$V api POST /admin/v1/students/<id>/programs '{"group":"language"}' --staff dashboard@example.com --save prog-add-language` → HTTP 200, `programs:["language","academy"]`, `group:"language"`.
  - Conflict: `$V api POST /admin/v1/students/<id>/programs '{"group":"higher"}' --staff dashboard@example.com --save prog-conflict` → HTTP 409 `study_abroad_conflict`.
  - Active training guard: `$V api DELETE /admin/v1/students/<id>/programs/academy --staff dashboard@example.com --save prog-active-training` → HTTP 409 `active_training_enrollment`.
- **Read-back & DB check.** `GET /v1/me --as test.academy@example.com --save prog-me-academy-dual` → `programs:["language","academy"]`. `GET '/admin/v1/students?group=language' --staff dashboard@example.com` and `GET '/admin/v1/students?group=academy' --staff dashboard@example.com` both include `<id>`. `$V psql -c "select student_id, group_id, status from app.student_programs where student_id='<id>' order by group_id;"` and `$V psql -c "select action, target, data from app.audit_log where target='student:<id>' order by created_at desc;"`.
- **Contract scope.**
  - `$V api GET '/v1/contract?scope=deal' --as test.academy.2@example.com --save prog-contract-academy-deal` → `status:"not_ready"`.
  - `$V api GET '/v1/contract?scope=training' --as test.academy@example.com --save prog-contract-dual-training` and `GET '/v1/contract?scope=deal' --as test.academy@example.com --save prog-contract-dual-deal`.
  - `$V api GET /v1/guardian/children --as test.guardian@example.com --save prog-guardian-children` → `test.academy@example.com` lists `programs:["language","academy"]`; check `/v1/guardian/children/<id>/contract?scope=training` vs `?scope=deal`.
- **Student screens (Chrome).**
  - Sign in as `test.academy.2@example.com`: confirm `/` and `/profile` have no `Хөтөлбөр солих`, Home omits Key Dates, Meeting and Document Box, and Profile has no `/training` link.
  - Sign in as `test.language.2@example.com` and open `/training`: confirm it redirects away from `/training`.
  - Sign in as `test.academy@example.com` (now dual-enrolled): confirm `Хөтөлбөр солих` shows on `/` and `/profile`. Switch to `Сургалтын төв`, save `program-switcher-academy.png`, open `/choose` and confirm `Миний сургалт` / `Түвшин & Бүртгэл`. Reload the page and confirm `Сургалтын төв` persists. Switch back to `Хэлний бэлтгэл` and save `program-switcher-abroad.png`.
- **Guardian screen (Chrome).** Sign in as `test.guardian@example.com` (`/guardian`), open `test Тэмүүлэн` (`test.academy@example.com`), confirm `Хөтөлбөр солих` appears on `Явц`, toggle views, and save `guardian-program-switcher.png`.
- **Staff screen & cleanup (Chrome).** Sign in at `http://localhost:8084/admin/` as `dashboard@example.com`, open `/admin/app/users`, filter search by `test.academy@example.com` (so it doesn't match `Алхам5 test Тэмүүлэн`), expand `test Тэмүүлэн`, verify both programme tags and `Хэлний бэлтгэл (Хасах)`, save `admin-app-users-programs.png`, click remove and accept the confirm dialog → toast `Хөтөлбөр хасагдлаа`. Read back `GET /v1/me --as test.academy@example.com` → `programs:["academy"]`, `group:"academy"`.
- **Proof.** The saved `.http.txt` files, the `psql` output, and the screenshots.

## Gotchas

- `test.higher@example.com` is dual-enrolled (`["higher","academy"]`) out of the box on a fresh seed because `devseed.Training()` seeds its 2A repeat placement alongside `'academy'` in `app.student_programs` (matching `00048_student_programs.sql`'s backfill).
- The active programme view lives only in client `AsyncStorage` (`eduline.activeGroup.<id>`); clearing `localStorage` resets the selection to the student's primary `group` (`language`/`higher` when dual-enrolled).
- Keep `test.academy@example.com`'s cleanup removal at the end of the recipe so subsequent recipes see baseline single-programme `academy`.
- Remember the `/v1/auth/*` rate limit (burst 20, then 1 every 3 s) shared across the browser and `$V api`.

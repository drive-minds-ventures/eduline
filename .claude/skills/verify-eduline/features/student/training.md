# Training (Korean classes)

A training-centre student takes a placement test, is placed into a level (1A–6B), asks to join an open class of that
level, and once staff activate the enrollment (paid, contract signed) sees upcoming lessons, attendance and progress
on the `Хөтөлбөр` tab. Teachers work in the dashboard's `Сургалт` section: placement requests, classes, sessions
and attendance.

## Sub-features

- `tr-assessment` the student requests a placement test (`in_person` or `online`). A second open request → 409 `assessment_already_open`.
- `tr-placement` staff schedule it (time, test link), then complete it with a level. The student's `eligibility` becomes that level (`source:"assessment"`). A completed test can't be reopened (409 `assessment_closed`).
- `tr-enroll` the student asks to join a class of their level: `pending`. Without a placement → 403 `assessment_required`, another level → 403 `level_not_eligible`, a second class → 409 `active_enrollment_exists`.
- `tr-activate` staff activate the enrollment (`markPaid`, `markContracted`).
- `tr-sessions` staff generate recurring sessions (Ulaanbaatar time); the student sees the upcoming ones.
- `tr-attendance` staff mark attendance (on screen or API); the student's summary and history show it, with the teacher's note.
- `tr-screen-student` the `Хөтөлбөр` tab and `/training/attendance`.
- `tr-screen-staff` `/admin/classes` in the `Сургалт` workspace: 3-column class card grid, right-side `TrainingClassDrawer` with `Сурагчид` and `Хичээл ба ирц` / `Матриц` (see [../staff/training-admin.md](../staff/training-admin.md)).
- `tr-program-gate` a student without active `academy` in `programs` gets `403 program_not_enrolled` on training mutations (`POST /v1/training/assessments`, class enroll), and `/training` redirects away in the app.

## How to get to it (user POV)

- Student: the tab `Хөтөлбөр` (`/choose`; `/training` redirects there for a training-centre student). Tabs `Миний
  сургалт` and `Түвшин & Бүртгэл`. `Миний сургалт` has the status card (`Идэвхтэй`, level), `Ойрын хичээлүүд`,
  `Ирцийн хураангуй` (`Ирсэн`, `Хоцорсон`, `Тасалсан`, `Чөлөөтэй`) with `Ирцийн дэлгэрэнгүй түүх`, and
  `Хөтөлбөрийн ахиц`. Home also lists the levels, with `Суралцаж буй` on the student's own level.
- `/training/attendance` (`Ирцийн түүх`): filter chips and one card per lesson, with `Багшийн тэмдэглэл: <note>`.
- Teacher: sign in to the `Сургалт` workspace (`/admin/` opens `Өнөөдөр`), then sidebar `Ангиуд` (`/admin/classes`, 3-column class card grid). Clicking a class card opens the right-side `TrainingClassDrawer` with `Сурагчид` and `Хичээл ба ирц` (`Хичээлээр` / `Матриц` views), plus `Дараагийн сэдэв` pacing in the top bar. Expand a session to mark attendance (`Ирсэн`, `Хоцорсон`, `Тасалсан`, `Чөлөөтэй`, `Бүгдийг "Ирсэн" болгох`) and save with `Ирц хадгалах`. Full staff recipes live in [../staff/training-admin.md](../staff/training-admin.md).

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin`. `test.academy.2@example.com` (card `Сургалтын төв` on `2-р алхам`) has no placement, enrollment or
  attendance. The teacher is `test.teacher@example.com` (`Ким Сүжин багш`, team `surgalt`).
- Course 1A is `21000000-0000-4000-8000-000000000001`. Its open class `1A · 3 өдрийн анги (Да, Лх, Ба 10:00)` is
  `31000000-0000-4000-8000-000000000001`, with no sessions on a fresh run.
- Read-only alternative: `test.academy@example.com` is already in 1A and 1B with 3 attendance marks.

- **Gate.** `$V api POST /v1/training/classes/31000000-0000-4000-8000-000000000003/enroll '{}' --as test.academy.2@example.com` → 403 `assessment_required`.
- **Request.** `$V api POST /v1/training/assessments '{"format":"online","note":"test"}' --as test.academy.2@example.com --save tr-assess-request` → 201 `status:"requested"`. Again → 409 `assessment_already_open`.
- **Staff see it.** `$V api GET '/admin/v1/training/assessments?status=open' --staff test.teacher@example.com` → one item, `studentName:"test Тэмүүлэн Алхам2"`.
- **Schedule, then place.** `PATCH /admin/v1/training/assessments/<id>` with `{"status":"scheduled","scheduledAt":"…","testUrl":"https://example.com/test"}` → `scheduled`. Then `{"status":"completed","placedCourseId":"21000000-0000-4000-8000-000000000001"}` `--save tr-assess-complete` → `placedLevelCode:"1A"`. Then `{"status":"cancelled"}` → 409 `assessment_closed`. `GET /v1/training/me` → `eligibility.eligibleLevelCode:"1A"`, `source:"assessment"`.
- **Enroll.** `$V api POST /v1/training/classes/31000000-0000-4000-8000-000000000001/enroll '{"note":"test"}' --as test.academy.2@example.com --save tr-enroll` → `enrollmentStatus:"pending"`. A 1B class (`…000000000004`) → 403 `level_not_eligible`. The other 1A class (`…000000000002`) → 409 `active_enrollment_exists`.
- **Activate.** Student id from `GET /v1/me`. `$V api PATCH /admin/v1/training/classes/<class>/enrollments/<student> '{"status":"active","markPaid":true,"markContracted":true}' --staff test.teacher@example.com --save tr-activate` → `status:"active"`, `paidAt` and `contractSignedAt` set.
- **Sessions.** `$V api POST /admin/v1/training/classes/<class>/sessions/generate '{"startDate":"<last Monday>","weekdays":[1,3,5],"startTime":"10:00","endTime":"12:00","count":6,"titlePrefix":"test"}' --staff test.teacher@example.com --save tr-sessions` → `created:6`, titles `test · 1`…`test · 6`. Starting last week gives past sessions to mark.
- **Mark (API).** `$V api PUT /admin/v1/training/sessions/<first session>/attendance '{"marks":[{"accountId":"<student>","mark":"late","reason":"test bus"}]}' --staff test.teacher@example.com --save tr-attendance` → 200. Two marks for the same student → 400 `duplicate accountId in marks`.
- **Student screen.** Sign in with the `Сургалтын төв` card on `2-р алхам` and open `/training`. The URL becomes `/choose`, showing `Идэвхтэй`, `test Тэмүүлэн Алхам2`, `1A`, three `Ойрын хичээлүүд` (`test · 4`…) and `Хоцорсон 1`. Save `training-student.jpg`. Press `Ирцийн дэлгэрэнгүй түүх`: `/training/attendance` shows `test · 1`, `Хоцорсон` and `Багшийн тэмдэглэл: test bus`.
- **Mark (screen).** Sign in at `/admin/` as `test.teacher@`, press `Алгасах` on the tour, then click sidebar `Ангиуд` (`/admin/classes`). Click the class card `1A · 3 өдрийн анги…` (`6 хичээл`, `1/14 суудал`) to open `TrainingClassDrawer`. The `Сурагчид` tab lists the student with `Сууж байгаа`. Open `Хичээл ба ирц (6)` (`Хичээлээр` or `Матриц`), expand `test · 2`, click `Ирсэн`, then `Ирц хадгалах`. The row shows `Ирц: 1`. Save `training-staff-mark.jpg`. See [../staff/training-admin.md](../staff/training-admin.md) for the full `surgalt` workspace verification recipe.
- **After.** `$V api GET /v1/training/me/attendance --as test.academy.2@example.com --save tr-me-attendance-after` → `present:1`, `late:1`, `total:2`.
- **Proof.** The `.http.txt` files and the three screenshots.

## Gotchas

- The student API calls the teacher's `reason` `note` (`items[].note`). On screen it is `Багшийн тэмдэглэл`.
- `Бүгдийг харах ›` in `Ирцийн хураангуй` didn't open `/training/attendance` on the first click on a fresh bundle. This wasn't retried, so it isn't proven broken; use `Ирцийн дэлгэрэнгүй түүх` (works), or open the route.
- Session times are Ulaanbaatar time: a 10:00 class shows as `03:00–05:00 (таны утасны цагаар)` in a GMT+1 browser.
- The `Түвшин тогтоох` tab (placement requests on screen) wasn't driven here; placement went through the API.
- A mark only counts after `Ирц хадгалах`. Until then the session shows `*`.
- Navigating the Chrome tab to another port must be its own call (auto mode blocks a cross-site navigation batched with other actions).
- The guardian's view (`/v1/guardian/children/<id>/training`) wasn't driven. `test.guardian@`'s child `test Тэмүүлэн` may be `test.academy@` (same name): check before writing that recipe.
- `test.higher@example.com` is dual-enrolled (`["higher","academy"]`) on a fresh seed because `devseed.Training()` seeds its 2A repeat placement alongside `'academy'` in `app.student_programs`.
- Profile no longer has a standalone `/training` shortcut row; academy students reach Training through the `Хөтөлбөр` tab (`/choose`).

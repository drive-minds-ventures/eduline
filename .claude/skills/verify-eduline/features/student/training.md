# Training (Korean classes)

A training-centre student takes the automated Korean placement test (or chooses the complete-beginner shortcut), is placed into a level (1A–6B), asks to join an open class of that level, and once staff activate the enrollment (paid, contract signed) sees upcoming lessons, attendance and progress on the `Хөтөлбөр` tab. Staff build and publish the placement test in `/admin/curriculum?sub=placement-test` and manage classes, sessions, and attendance in the `Сургалт` workspace.

## Sub-features

- `tr-placement-test` the student checks test availability (`GET /v1/training/placement-test`: `hasAudio`, `expiredAttempt`, `retakeBlocked`), starts or resumes an attempt (`POST /v1/training/placement-test/attempts`: returns `serverTime`, `audioPlays`, and deterministically shuffled options), autosaves answers and monotonic `audioPlays` (`PATCH /v1/training/placement-test/attempts/{id}/answers`), and submits (`POST /v1/training/placement-test/attempts/{id}/submit`). Once placed, `available: false` and `activeAttemptId: null` persist across reloads; starting again → 409 `already_placed`.
- `tr-expired-retake` Option A expiry policy: expired attempts are never auto-graded on start/resume. Submitting an expired 0-answer attempt returns 409 `attempt_expired_empty`; students get 1 automatic retake (or can explicitly grade saved partial answers). After 2 un-cleared expired attempts, `POST /attempts` returns 409 `retake_limit_reached` and `GET /placement-test` returns `retakeBlocked: true` until staff reset eligibility.
- `tr-audio-plays` `AudioQuestionPlayer` increments plays on fresh playback start (pause/resume does not burn a play) and persists monotonic `audioPlays` to the server immediately so navigating away or reloading cannot bypass `maxAudioPlays`.
- `tr-save-failure` failed autosaves display a visible `"Хариулт хадгалагдаагүй байна"` + `"Дахин хадгалах"` retry row until a save succeeds.
- `tr-server-clock` countdown and deadline locking derive from `serverTime` offset and `serverExpired` (`409 attempt_expired`), preventing wrong phone clocks from auto-placing at 0/8 or leaving expired questions unlocked.
- `tr-beginner-shortcut` an unplaced student with zero Korean knowledge can jump straight to the configured beginner level (`POST /v1/training/placement-test/beginner`). Repeating it → 409 `already_placed`.
- `tr-legacy-assessments` legacy `/v1/training/assessments` endpoints remain deprecated on the server for `1.3.0` app builds. Upgraded `1.4.0` students with an open legacy request (`test.academy.4@example.com`) still see the legacy request card above both the automated test and beginner cards so they are never stuck; taking either replaces the old request automatically.
- `tr-enroll` the student asks to join a class of their level: `pending`. Without a placement → 403 `assessment_required`, another level → 403 `level_not_eligible`, a second class → 409 `active_enrollment_exists`.
- `tr-activate` staff activate the enrollment (`markPaid`, `markContracted`).
- `tr-sessions` staff generate recurring sessions (Ulaanbaatar time); the student sees the upcoming ones.
- `tr-attendance` staff mark attendance (on screen or API); the student's summary and history show it, with the teacher's note.
- `tr-screen-student` the `Хөтөлбөр` tab (`/choose`), `/training/placement-test`, `/training/register`, and `/training/attendance`.
- `tr-screen-staff` `/admin/classes` and `/admin/curriculum?sub=placement-test` in the `Сургалт` workspace (see [../staff/training-admin.md](../staff/training-admin.md)).
- `tr-program-gate` a student without active `academy` in `programs` gets `available: false` from `GET /v1/training/placement-test` and `403 program_not_enrolled` on training mutations (`POST /v1/training/placement-test/attempts`, class enroll, legacy `POST /v1/training/assessments`), and `/training` redirects away in the app.

## How to get to it (user POV)

- Student: the tab `Хөтөлбөр` (`/choose`; `/training` redirects there for a training-centre student). Before placement, `/choose` offers the automated placement test (`/training/placement-test`) and the beginner shortcut (even when a legacy `1.3.0` meeting request is still open). On `/training/placement-test`, the intro shows single-attempt / continuous-timer rules (`Шалгалтын дүрэм`), shows the headphones notice (`Сонсголын даалгавар`) only when `hasAudio` is true, and surfaces Option A retake/grade-saved buttons when a prior attempt expired. During the quiz, the student answers timed, option-shuffled questions with a `serverTime`-synced countdown, progress bar, question pills, visible save-failure retry banner, and persisted audio play counts. Refreshing `/training/placement-test` after placement keeps the result view and hides `Шалгалт эхлүүлэх`.
- After enrolling and activation, `Миний сургалт` has the status card (`Идэвхтэй`, level), `Ойрын хичээлүүд`, `Ирцийн хураангуй` (`Ирсэн`, `Хоцорсон`, `Тасалсан`, `Чөлөөтэй`) with `Ирцийн дэлгэрэнгүй түүх`, and `Хөтөлбөрийн ахиц`.
- `/training/attendance` (`Ирцийн түүх`): filter chips and one card per lesson, with `Багшийн тэмдэглэл: <note>`.
- Staff: sign in to `Сургалт` (`/admin/`), build/preview/publish the test under `Хөтөлбөр` → `Түвшин тогтоох тест` (`/admin/curriculum?sub=placement-test`), and manage classes/attendance under `Ангиуд` (`/admin/classes`). Full staff recipes live in [../staff/training-admin.md](../staff/training-admin.md).

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin` (override ports with `EDULINE_VERIFY_API_PORT`, `EDULINE_VERIFY_WEB_PORT`, `EDULINE_VERIFY_ADMIN_PORT` if `8090`/`8083`/`8084` are busy).
- `test.academy.2@example.com` (card `Сургалтын төв` on `2-р алхам`) and `test.academy.6@example.com` are unplaced academy students on a fresh seed; `test.language.2@example.com` has no `academy` program. The teacher is `test.teacher@example.com` (`Ким Сүжин багш`, team `surgalt`), and the manager is `test.manager@example.com`.
- Course 1A is `21000000-0000-4000-8000-000000000001`. Its open class `1A · 3 өдрийн анги (Да, Лх, Ба 10:00)` is `31000000-0000-4000-8000-000000000001`, with no sessions on a fresh run.
- Read-only alternative: `test.academy@example.com` is already in 1A and 1B with 3 attendance marks.

- **Gate & program isolation.**
  - `$V api POST /v1/training/classes/31000000-0000-4000-8000-000000000003/enroll '{}' --as test.academy.2@example.com --save tr-gate` → 403 `assessment_required`.
  - `$V api GET /v1/training/placement-test --as test.language.2@example.com --save tr-non-academy-info` → 200 `available:false`.
  - `$V api POST /v1/training/placement-test/attempts --as test.language.2@example.com --save tr-non-academy-start` → 403 `program_not_enrolled`.
- **Placement test info (before).** `$V api GET /v1/training/placement-test --as test.academy.2@example.com --save tr-pt-info-before` → 200, `available:true`, `questionCount:8`.
- **Beginner shortcut (on `test.academy.6@`).**
  - `$V api POST /v1/training/placement-test/beginner --as test.academy.6@example.com --save tr-beginner-ok` → 200, `placedLevelCode:"1A"`.
  - `$V api GET /v1/training/placement-test --as test.academy.6@example.com --save tr-beginner-info-after` → 200, `available:false`.
  - `$V api POST /v1/training/placement-test/beginner --as test.academy.6@example.com --save tr-beginner-dup` → 409 `already_placed`.
- **Student placement test flow in browser (`390×844`, 2× DPR, mobile emulation).**
  - `01-student-unplaced-catalog.png`: sign in as `test.academy.2@example.com` and open `/choose`; verify placement test CTA appears.
  - `02-student-placement-intro.png`: open `/training/placement-test`; verify intro screen with `Шалгалт эхлүүлэх`.
  - `03-student-placement-quiz.png`: start the test; verify progress bar width > 0, countdown timer, and question pills.
  - `04-student-placement-result.png`: answer all 8 questions and submit (confirm dialog if prompted); verify result card with placed level and score.
  - `05-student-placement-after-refresh.png`: reload `/training/placement-test`; verify the result/placed view persists and `Шалгалт эхлүүлэх` is NOT rendered.
  - `06-student-register-unlocked.png`: tap the CTA to `/training/register`; verify unlocked banner and open classes for the placed level.
- **API read-back after placement.** `$V api GET /v1/training/me --as test.academy.2@example.com --save tr-me-after-ui` and `$V api GET /v1/training/placement-test --as test.academy.2@example.com --save tr-pt-after-ui` → `available:false`, `activeAttemptId:null`, `latestResult` matches UI.
- **Enroll, activate, sessions, attendance (optional continuation).**
  - `$V api POST /v1/training/classes/<open class for placed level>/enroll '{"note":"test"}' --as test.academy.2@example.com --save tr-enroll` → `enrollmentStatus:"pending"`. Another level → 403 `level_not_eligible`.
  - `$V api PATCH /admin/v1/training/classes/<class>/enrollments/<student> '{"status":"active","markPaid":true,"markContracted":true}' --staff test.manager@example.com --save tr-activate` → `status:"active"`.
  - `$V api POST /admin/v1/training/classes/<class>/sessions/generate '{"startDate":"<last Monday>","weekdays":[1,3,5],"startTime":"10:00","endTime":"12:00","count":6,"titlePrefix":"test"}' --staff test.teacher@example.com --save tr-sessions` → `created:6`.
  - `$V api PUT /admin/v1/training/sessions/<first session>/attendance '{"marks":[{"accountId":"<student>","mark":"late","reason":"test bus"}]}' --staff test.teacher@example.com --save tr-attendance` → 200.
  - `$V api GET /v1/training/me/attendance --as test.academy.2@example.com --save tr-me-attendance-after`.
- **Proof.** The saved `.http.txt` files and screenshots `01`–`06` copied into `$($V evidence)`.

## Gotchas

- Once `test.academy.2@example.com` or `test.academy.6@example.com` is placed, it cannot retake the placement test until a fresh `$V up`.
- On Expo web, `Alert.alert` confirmations may render via `window.confirm` or a React Native Web modal — handle browser dialog events in automated scripts.
- Legacy `POST /v1/training/assessments` still exists for `1.3.0` app compatibility. Open legacy requests stay visible to both the student (above the automated test cards on `/choose`) and staff (Stage 1 badge/chip + inline `Товлох`/`Цуцлах`).
- `test.academy.4@example.com` has a seeded open legacy `requested` assessment — ideal for verifying both the unblocked `1.4.0` student screen and the Stage 1 staff request badge/schedule form.
- Session times are Ulaanbaatar time: a 10:00 class shows as `03:00–05:00 (таны утасны цагаар)` in a GMT+1 browser.
- `test.higher@example.com` is dual-enrolled (`["higher","academy"]`) on a fresh seed because `devseed.Training()` seeds its 2A repeat placement alongside `'academy'` in `app.student_programs`.
- Profile no longer has a standalone `/training` shortcut row; academy students reach Training through the `Хөтөлбөр` tab (`/choose`).
- `expo-audio` adds native code (`apps/student/app.json` is `1.4.0`); test audio playback on a native dev build as well as web.

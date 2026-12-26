# The app backend, as the dashboard uses it

The dashboard (`apps/admin`) is served by the Go API (`backend/`) at `/admin` and calls it from the browser, as the
person who signed in. Student information comes from Bitrix24 through the API's `/admin/v1/crm` routes; this page
is about the other `/admin/v1` routes, for whoever builds their handlers. The full API contract is
`backend/api/openapi.yaml` (interactive at `http://localhost:8080/docs`); every endpoint is listed by
`cd backend && make routes`.

## How the dashboard signs in

- Each person signs in with Bitrix24 (`/v1/auth/staff/bitrix/start`) or, outside production, e-mail and password
  (`/v1/auth/staff/login`). The session is two httpOnly cookies: `eduline_staff` (15 minutes) and
  `eduline_staff_refresh`; the web app calls `POST /v1/auth/staff/refresh` once on a 401 and retries.
- Changes carry `X-Requested-With: eduline-admin` (the API refuses cookie-signed writes without it).
- The API knows who is calling: write the person to `app.audit_log` and on chat messages from the token, not from
  a header. Each route checks the person's app role (`auth.RequireStaff`); the dashboard also hides areas with
  `appAccess()` (`apps/admin/shared/perms.ts`, served by `/admin/v1/crm/app/access`), but hiding is not the check.
- Errors are `{"error": {"code", "message"}}`. **501** (and 405 for a method with no route) shows "not built yet" in
  the dashboard, with the owner from `TODO(<owner>)` in the message, so unbuilt routes are fine to leave as they are.

## In-app chat

The student card shows chat under the responsible staff member, through the record-scoped routes
`/admin/v1/crm/app/record/{et}/{id}/…`: the API resolves the card's contact and checks the person's record
permissions before showing the linked student or opening a live connection. The messenger (the bubble in
the corner and the `/messages` page) uses `/admin/v1/chat/conversations`, with the KT agents' `/admin/v1/kt/chats` and the
staff's `/admin/v1/team-chat` as its other tabs; `/app/chat`, `/kt/chat` and `/team-chat` redirect there. A chat left
open reads (and so marks read) new messages only while the person is at that browser tab. Both use the same receive-only WebSocket and regular requests to send and reload
stored messages, on the same origin as the dashboard.

A student in academy and a study-abroad program has a separate chat per program (`app.conversations` is unique on
student and program), each seen and answered only by whoever owns that program's deal. A card opens the chat of
its own program: the program whose deal it is, else the one its pipeline or smart process serves. The student app
picks the chat with `?program=` on every `/v1/chat` route; without it, the student's main program's.

Both sides can send one PDF, JPEG, PNG, GIF, or WebP per message, with an optional caption.
The maximum size is 10 MiB. Configure private S3-compatible storage in the Go API to enable
uploads. The API checks conversation access before issuing a download URL valid for two minutes.

`CHAT_SERVICE_EMAIL` was the old Cloudflare Worker's service account, whose forwarded identity
(`X-Eduline-Actor`) the chat routes accepted. The dashboard no longer uses it: leave it empty outside dev. Admins
can open student threads. For a Bitrix-linked chat, the assigned consultant is checked
against the linked deal's current responsible user. On a contact-only link, the API verifies the card's
parent deal belongs to that contact before using it for routing. Link the consultant’s Go staff account
to the matching Bitrix24 user so the API can verify ownership.

### Inbox filters

`GET /admin/v1/chat/conversations` takes `q`, `unread=1`, `program`, `phase=deal|spa`, `stage` (repeat it for several),
`picked=yes|no` and `school`. They all apply together, before the page is cut, and `nextCursor` follows on under any of
them (it is a place in the list, so a chat that gets a message meanwhile isn't listed twice). `GET
/admin/v1/chat/filters` gives the choices, each with how many of this person's chats it leaves: only chats they may see
are listed or counted, and KT chats are in neither. Each chat has a `context`: where its student is now. Code:
`modules/chat/filters.go`; the dashboard's part is `web/components/chat/ChatFilters.tsx`.

All of it is read from our copy of the CRM (`app.crm_application_facets`), never from Bitrix24. While the copy is off
(`CRM_MIRROR` empty) or not filled yet, chats are listed as always, `context` is null, `available` and
`filtersAvailable` are false, and `phase`, `stage`, `picked` and `school` are ignored; `q`, `unread` and `program` still work.

What the words mean. A chat is about one program, so only that program's records count: its deal, and the applications
of the same student made from it.

| | Before the contract: `phase=deal` | After it: `phase=spa` |
|---|---|---|
| When | The chat's deal is open, or lost with no application made, or there is none | The deal is won (signed and paid), or it isn't open and there is an application |
| Stage | The deal's | Every application still open (one per university, so a chat can be at several stages). None open: the one furthest along. No application yet: the deal's last stage |
| Schools | The deal's school fields, and what the student chose in the app that staff haven't declined | The applications', refused ones too. None of them has one: as before the contract |
| Shown on the chat | The deal, its first school | The open application furthest along. The Korean number (1042/47, 1046/37) only when nothing else is open |

**Has picked a school** (`picked`) = at least one school by the "Schools" row. Per team:

| Team | Before the contract | After the contract |
|---|---|---|
| D2 Korea | Deal C9, any of its five school slots; or a university chosen in the app (`student_school_choices`) | 1050 items: 33 Mongolia, 27 Seoul, 35 the chosen one |
| D2 Mongolia | Deal C7, the same slots; or chosen in the app | 1046 items: 25, 31, 37 |
| D4 | Deal C5, D4 Сонгосон сургууль; or a language centre chosen in the app (`student_language_schools`) | 1042 items: 19, 21, 41, 43, 47 |
| Academy | None to pick: `context.picked` is null, and `picked=yes` and `picked=no` both leave these chats out | the same (1038 items) |

"Сургууль сонгоогүй" in a slot is not a school. `school` with `stage` means the same application: "Soongsil, at the
interview" doesn't list someone whose interview is at another university. School ids are the facets' keys: the school's
slug in `app.schools`, or its plain name when it isn't there. Stage names and order are Bitrix24's (`app.crm_reference`).

### Chat rollout

- Apply migrations `00008_chat_delivery.sql` and `00009_chat_routing.sql` before replacing the API. Each API process needs a
  dedicated session to the same Postgres primary for `LISTEN`. Use a direct or session-pooled
  connection. In production, `/readyz` requires the listener to be connected.
- Serve the API and attachment endpoint over HTTPS. Keep the bucket private and reachable from
  student devices, and use a storage hostname separate from the app. Exercise upload, signed
  download, unsigned download denial, and deletion against the actual bucket. Configure the
  reverse proxy to support WebSocket upgrades and exclude WebSocket protocol headers and query strings from access logs. New student clients send
  the token in an offered protocol, and the server selects only `eduline-chat`.
- Run the job worker against the same database. Set `CHAT_RETENTION_DAYS` on the worker to the
  approved retention period. Zero leaves automatic expiry disabled. Expired messages are removed
  in batches, and object deletion is retried through the job queue. Monitor failed
  `chat.attachment.delete` jobs. A student account deletion schedules its chat purge after the
  existing 30-day grace period.
- In staging, verify two API instances, both deployed apps, the native attachment picker, uploads
  and downloads, connection interruptions, and access loss when a consultant is reassigned.
  A recipient connected through a different instance can still receive a push because online
  presence is tracked per instance.

## What the dashboard calls

✅ = works in the API today. The rest answer 501 until built; the shapes below are what the dashboard expects
(`apps/admin/shared/appapi.ts` has them as TypeScript).

| Dashboard | Call | Today |
|---|---|---|
| Health check | `GET /admin/v1/me` → `{id, email, role}` | ✅ |
| Group names, Бүлэг, багц | `GET /admin/v1/groups` → `[{id, name, mascot, packages: [{id, name, description}]}]` | ✅ |
| | `PATCH /admin/v1/groups/{id}` `{name?, mascot?}` → group | Bel |
| | `POST /admin/v1/packages` `{groupId, name, description}` → package · `PATCH /admin/v1/packages/{id}` `{name?, description?, active?}` | Bel |
| Хэрэглэгчид, student card | `GET /admin/v1/students?q=&group=&bitrixStatus=&bitrixContactId=&limit=&cursor=` → `{items: AppStudent[], nextCursor}` · `GET /admin/v1/students/{id}` | ✅ |
| | `POST /admin/v1/students/{id}/relink` → AppStudent (queue the Bitrix match again) | ✅ |
| Чат, student card | `GET /admin/v1/chat/conversations?studentId=&cursor=` → `{items: AppConversation[]}` | Myangaa |
| | `GET /admin/v1/chat/filters` → stages, schools, picked, programs with counts (see "Inbox filters") | Myangaa |
| | `POST /admin/v1/chat/conversations {studentId}` → AppConversation (open one if the student has none) | Myangaa |
| | `GET /admin/v1/chat/conversations/{id}/messages` → `{items: AppMessage[]}` (marks them read) | Myangaa |
| | `POST /admin/v1/chat/conversations/{id}/messages {body}` → AppMessage (pushes to the student) | Myangaa |
| Мэдээ | `GET /admin/v1/posts?status=&kind=&limit=&cursor=` → `{items: AdminPost[], nextCursor}` · `POST` · `PATCH /{id}` · `POST /{id}/publish` · `DELETE /{id}` (archive, 204) | ✅ |
| Мэдэгдэл | `GET /admin/v1/announcements` → `{items, nextCursor}` (each with `recipients` and `read`) · `POST {title, body, groupIds, studentIds, route}` → `{…, recipients}` (groupIds or studentIds, not both; neither = every student). Built: one inbox row + push per recipient | Bel |
| Сургалт | `GET /v1/training/courses` → `{items: TrainingCourse[]}` · `GET /v1/training/courses/{id}` → `TrainingCourseDetail` (classes with seats) | ✅ |
| | `GET /admin/v1/training/classes/{id}/enrollments` → `{items: [{accountId, fullName, bitrixContactId, status, enrolledAt}]}` | Tushig |
| Сургалт: class attendance | `GET /admin/v1/training/classes/{id}/attendance?date=YYYY-MM-DD` → `AttendanceDay` · `PUT` same path `{date, marks: [{accountId, mark, reason?}]}` → `AttendanceDay` | — |
| Сургалт: class fees | `GET /admin/v1/training/classes/{id}/fees?period=YYYY-MM` → `ClassFees` | — |
| Сургууль | `GET /admin/v1/schools?q=` → `{items: AdminSchool[]}` incl. unpublished · `PATCH /admin/v1/schools/{id}` `{published?, name?, city?, hasScholarship?, hasDorm?, details?}` · `POST` a new one | ✅ (photos: Cyber) |
| Сургууль: the editor | `GET·PUT /admin/v1/schools/{id}/pages/{pageID}` · `GET·PUT …/requirements/{ba\|ma}` · `GET …/history` · `POST …/history/{entry}/undo` · `POST …/pages` · `GET /admin/v1/schools/export` | ✅ |
| Refund amounts (1080) | `GET·PUT /admin/v1/crm/refunds/{id}` · `POST …/work-out` (nothing is saved) | ✅ |
| Сургууль: bringing in a file | `POST /admin/v1/schools/import/preview` `{schools}` → `{changes, problems}` · `POST /admin/v1/schools/import` `{schools, apply: [{key, seen}]}` → `{saved}` (editor). The file is the export's own shape; what it leaves out stays. `edited` on a change says who edited that part here by hand | ✅ |
| Сургуулийн мэдээлэл (`/schools`) | `GET·POST /admin/v1/school-info` · `GET /admin/v1/school-info/{id}` · `PUT /admin/v1/school-info/{id}/{part}/{section}` `{value, seen, note}` → `{applied, requestId}`. A consultant's change becomes a change request (`school.info`, `school.info.admin`) | ✅ |
| Хайх (top bar and `/search`) | `GET /admin/v1/search?q=&kind=&limit=` → `{students, academy, accounts, tasks, files: {items, more}, failed}`. Each kind by the rules of its own list (own students only, KT only who asked for KT); sensitive fields are searched for nobody. Matching: `backend/internal/platform/find`, and its twin `web/searchMatch.ts` for pages, settings, stages, schools, classes, staff and the guide, which the dashboard searches itself (`web/searchCatalog.ts`: only what the person's menu has). Both are tested on `find/testdata/cases.json`. A new page: other words for it go in `web/searchText.ts` | ✅ |
| Санхүү (budget requests, payroll, bonuses, reports) | `/admin/v1/finance/…`, every route and shape in `openapi.yaml` (tag `finance`); rules below | ✅ |
| Их сургуулийн жагсаалт (University lists) | `/admin/v1/crm/uni-lists…`, every route and shape in `openapi.yaml`; rules below | ✅ |
| Гэрээний дараах ажил (services, terms, translation, parcels, pick-ups) | `/admin/v1/crm/journey…`, `/services…`, `/terms…`, `/translations…`, `/paper-batches…`, `/arrivals…`, `/flow/d4/{id}/to-d2`, every route and shape in `openapi.yaml`; who does what in `docs/USER_FLOWS.md`, "What staff keep beside the stages" | ✅ |
| Сурагч шилжүүлэх, хүсэх (student handovers) | `/admin/v1/crm/handovers…`, every route and shape in `openapi.yaml`; rules below | ✅ |

### Shapes

Shapes with a schema in `openapi.yaml` (`StaffMe`, `TrainingCourse`, `TrainingCourseDetail`, `TrainingClass`, `AdminPost` = `AppPost`; `AppStudent` and `AdminSchool` are in it too, but the dashboard still uses its own copies because the demo app server leaves some fields out) are
imported from `@eduline/api`, so they follow the contract automatically. The ones below aren't in the contract yet;
add them to `openapi.yaml` with their handlers, regenerate (`npm run api:generate`), and the dashboard switches to the
generated types in `apps/admin/shared/appapi.ts`.

```ts
AppStudent { id, email, phone, firstName, lastName, birthDate, group, packageId, applyFrom: 'mn'|'kr', degree,
  bitrixStatus: 'pending'|'matched'|'created'|'skipped'|'error', bitrixContactId, bitrixDealId, bitrixError,
  bitrixLinkedAt, contractSignedAt, createdAt, isMinor?, lastSeenAt?, devices? }
AppConversation { id, studentId, studentName, bitrixContactId, consultantId, lastMessageAt, lastMessage, unread }
AppMessage { id, conversationId, senderId, fromStudent: boolean, senderName?, body, createdAt }
AppAnnouncement { id, title, body, groupIds, studentIds, students: [{id, name}], data: {route?}, recipients, read, sentBy, createdAt }
AppSchool { id, slug, name, city, kind, degrees, languages, hasScholarship, hasDorm, published? }
AttendanceDay { classId, date, items: [{ accountId, fullName, mark: 'present'|'late'|'absent'|'excused'|null, reason,
  rate /* share of marked days the student came (present or late), 0–1, null before the first */ }] }
ClassFees { classId, period, items: [{ accountId, fullName, amount, dueOn, paidAt }] }
```

Attendance and fees are new (the director asked for class attendance with reasons, low-attendance warnings, and
monthly fees with reminders to whoever hasn't paid): they need tables, e.g. `app.class_attendance (class_id, account_id,
day, mark, reason, marked_by, marked_at)` and `app.class_fees (class_id, account_id, period, amount, due_on, paid_at)`.
Reminders to unpaid students and to parents of absent ones are the app's push notifications, sent by the API, not the
dashboard. The PUT comes from the signed-in person, so `marked_by` is the real person.

The rest come from tables that already exist in `backend/migrations/00001_init.sql` (`app.students`, `app.conversations`,
`app.messages`, `app.posts`, `app.announcements`, `app.schools`, `app.groups`, `app.packages`). Two small additions
help: `bitrixContactId` as a filter on `/admin/v1/students` (the student card looks a student up by their Bitrix24
contact; `app.students.bitrix_contact_id` is already unique) and `studentId` on `/admin/v1/chat/conversations`.
| A parent's agreement (under 18) | `GET /admin/v1/parent-consents` (who waits) · `GET·PUT·DELETE /admin/v1/parent-consents/{id}` | ✅ |
| Old documents (admins) | `GET /admin/v1/crm/document-retention` · `PUT …/{contactId}` `{keep, reason}` | ✅ |
| "Ярилцсан" after a refusal | `POST /admin/v1/crm/record/{et}/{id}/talked` | ✅ |
| What the student reads at each step | `GET /admin/v1/crm/student-steps`; changes are the setting `messages.steps` | ✅ |

## Who may do what (in the dashboard)

| Area | Dashboard roles |
|---|---|
| Апп page: users, chat inbox, posts, notifications | managers and admins |
| Schools, groups and packages | admins |
| Training centre: courses, class setup, teachers | admins and the Сургалт team's managers |
| Training centre: rosters, registration, marking contract and payment, attendance | the class's teacher, the team's managers, admins |
| A student's app account and chat in their card | anyone who may open that Bitrix24 card; writing needs edit rights on it |
| Санхүү: ask for a budget | team managers, directors (team `mgmt`), accountants, approvers, admins |
| Санхүү: approve budget requests / payroll | the approvers set per branch in Санхүү → Тохиргоо (budgets default to `refunds.approvers`, payroll to directors and admins) |
| Санхүү: pay, hours, rules, contracts, ledger, reports | accountants of that branch (team `acc_mn` / `acc_kr`, or dashboard role accountant for both) |

KT's own people (team KT and no other, not admins, whatever their role) are outsiders: search, lists and direct links
give them only students who asked for a KT number, wrote to KT or agreed to one (`crm/student_access.go`). A consultant records
an agreement by ticking the "wants a Korean number" field on the student's record.
Of the staff API they reach only the routes in `outsiderPaths` (`crm/outsider.go`, `OutsiderGate`); any other route,
a new one too, answers them 403 until it is listed there. Settings give them office hours only; a student's item in the
KT pipelines gives them the number, flight, school and programme (`outsiderFields`); files shared with all staff don't
reach them.

**Which team sees which page** is the setting `access.pages` (`crm/team_pages.go`, edited in Тохиргоо → Дүрэм → Эрх by
admins and directors). `GET /admin/v1/crm/me` answers it as `menu`: the pages per workspace, for this person. A tick
for `customers` is also access to the waiting people (`CustomerSides`); for the other pages it only places the line on the
menu, and what the person may read stays with the page's own rules. `web/pages.tsx` marks a page the person may
open but the workspace doesn't show with `offMenu`, and `where` names the workspaces that have it.

On top of these, the person's own API role (`admin`, `consultant`, `editor`, `viewer`; Тохиргоо → Ажилтнууд)
decides what the API lets them change: viewers only read.

## Санхүү (finance)

Everything lives in our own Postgres (`backend/migrations/00012_finance.sql`), not in Bitrix24; the only Bitrix24
read is the contract sync. Every approval, payment, rule change and payroll calculation goes to `app.audit_log` with
the person who did it.

- **Pay rules and bonus plans are versioned by month.** Saving one adds a version from a month on; old versions are
  never edited, so a past month always recomputes the same. A version can't start in a month whose payroll is
  approved (409 `month_locked`).
- **Bonus tiers** are per part (own signings, or a team's signings for marketing), with a monthly quota per part.
  `marginal` (default) pays each student at the tier they fall in, like tax brackets; `flat` pays every student at the
  highest tier reached. Tier edges are % of quota.
- **Contracts** come from Bitrix24: a deal in a WON stage of C3 Сургалт, C5 D4, C7 D2 mn or C9 D2 kr counts as
  signed in the month it moved there, credited to the deal's responsible person (staff can re-credit or exclude). A
  held deal that later moves to a failure stage is cancelled in the first month whose payroll isn't approved yet.
- **When a bonus counts, and what takes it back** is the setting `bonus.rules` (admins), per programme: earned when the
  contract is signed, the fee is paid or the visa is approved; taken back when the contract is cancelled and/or (Seoul)
  when a university accepted the student and they enrol in none. Defaults: D2 and D4 Монгол at the visa, taken back on
  cancelling; D2 Солонгос at signing, taken back only for enrolling in none; Сургалт at signing, taken back on cancelling.
  Each contract keeps the rule it was added with (`bonus_basis`, `bonus_on_cancel`; `bonus_lost_at` when one is lost), so a change applies to new contracts.
  An accountant can keep a bonus that would be taken back (`bonusKept`).
- **No fines.** Minutes late and days absent come off as missed hours at the hourly rate (monthly pay ÷ weekdays in the
  month ÷ `bonus.day_hours`). Overtime is paid at `bonus.overtime_rate` unless the person's own rule has a number.
- **Pay days** (`bonus.pay_days`): one payroll run a month, paid on one or two days of the next month. Mongolia 5 and 20,
  half of the net each; Seoul 10. The days and shares are fixed when the run is approved. `POST …/paid` takes `part`.
- **Tax and insurance rates** (`bonus.tax_rates`) fill a new pay rule; existing rules keep theirs. Marked unconfirmed until
  an admin ticks that an accountant checked them.
- **Budget approvers**: those chosen in Санхүү → Тохиргоо, else the branch's refund approver (`refunds.approvers`, with
  Mongolia's covering while `refunds.seoul_away` is on), else directors, else admins, with a warning on screen.
- **Mediation fees** (`fin_mediation_fees`, D2 and D4 Монгол) are income on the day the student reaches the fee step. What
  was received is listed beside it, with and without VAT (`refunds.vat_pct`), and is not added to income again. Fees from months closed before this existed keep their own
  day and are left out of the lines (`fin_month_closes.before_mediation`).
- **Cancellations reverse the bonus in the month they happen**: for an earlier month M, the reversal is
  bonus(M's paid students − earlier cancellations) − bonus(… − cancellations through this month), using M's
  approved snapshot. Summed over the months this always lands on what the remaining students would have earned.
- **Negative pay is carried over**: when more comes off than was earned, gross and net are 0 and the rest (`carriedOut`)
  comes off the person's next payroll before tax (`carriedIn`), also after they leave.
- **Payroll runs** per branch and month: draft (recalculate freely) → approved (locked, full snapshot) → paid. Only an
  admin can reopen an approved month, with a reason, and not if a later month is approved. Approving is refused when
  hours, contracts, rules or an earlier payroll changed since the calculation (409 `stale_calculation`), or when it was
  calculated again since the approver opened it (`recalculated`). Voiding a payroll's payment takes it back to approved;
  paying it again pays only what no standing payment covers.
- The income/expense report combines signed contracts (income), paid budget requests, approved payroll and manual
  ledger rows. A balance sheet needs opening balances and accounts: not built yet.

## Managers edit everything (`editsAll`, `apps/admin/shared/perms.ts`)

Admins, and managers of the consultant teams and of management, read and edit every student at every stage, whichever
team's they are. Other queue teams' managers edit every stage of their own pipelines.

- **Going past a check.** Missing stage fields, contract stops and fields the forms own answer with `override: true` in
  the error when the person is a manager. Sending the same change with `force: true` and a `reason` saves it; the history
  gets the code `OVERRIDE` and the reason. Other people's `force` is ignored.
- **What stays closed**: `Never` fields, scans and logins (they never go to Bitrix24), confirming the fee of one's own
  student, a contract PDF of ours without its printed details, approved payroll (reopened by an admin in Санхүү).
- **What an edit doesn't change**: a signed contract's PDF, payments confirmed in Санхүү. Robots run on an edit as on
  any other.
- **Changing the consultant** of a deal in the table is a handover of kind `direct`.

## The Seoul team's sheet (Хүснэгт, D2 KR)

Its tabs follow the team's Google Sheet (`shared/sheetTabs.ts`). Columns Bitrix24 doesn't have are in
`app.crm_own_values` (`shared/ownFields.ts`); the payments tab has a line per university (`OWN_S2_…`, line 6 for a payment
tied to none). Fees are worked out from the price list (`shared/sheetMoney.ts`, `GET/PUT /admin/v1/crm/sheet-prices`,
migration 00099) and a typed amount wins. They are the team's notes: contracts and Санхүү don't read them. The compare
window (`web/sheetCompare.ts`) reads the sheet's .xlsx in the browser; the file is not uploaded.

## D2 Korea's school prices (Тохиргоо → Үнэ, admins)

`GET/PUT /admin/v1/crm/school-prices` (`backend/internal/modules/crm/school_prices.go`, `web/components/SchoolPrices.tsx`).
One line per school: its options in Bitrix24's five lists are put together by the price rows, the name and Сургуулийн
мэдээлэл. What it shows per programme comes from `ruleFor`, the lookup the contract itself uses: the programme's own row in
`app.contract_prices`, else the `*` row, else the `fees.kr.missing_price` setting. A press writes rows for every programme of
the column (bachelor and college, or master and doctor) and leaves the `*` row to the others. When all agree it becomes one
`*` row again.
The three packages are `app.price_packages` (migration 00120): a school is on the package whose amount its row has, so
changing a package's amount (`PATCH /admin/v1/crm/price-packages/{id}`) moves its rows, and `fees.kr.full_price` with the full
one. Each press is in `app.contract_price_edits` with the rows before and after (`POST …/school-prices/edits/{id}/undo`, refused
when a school was changed since) and in the activity log. No deal is touched: contracts already made keep their amount.

## Их сургуулийн жагсаалт (University lists, `/universities`)

Replaces management's Google Sheet (a file per intake, a tab per university). `backend/internal/modules/crm/unilists.go`
builds the rows from the D2 teams' university applications in Bitrix24, one per student, university and intake.

- **What the student's card says is locked here**, except for managers: their correction (`uni_answers.over`) goes before
  the card, also for the bonus, until they clear it; the blanks (exam number, answer, enrolling, visa, enrolled, …) are
  kept in our Postgres (`app.uni_answers`, migration 00098), never sent to Bitrix24.
- **Students who aren't in Bitrix24** (Vietnam, Myanmar) are kept in `app.uni_students` and `app.uni_applications`.
  Only the dashboard shows them: no app account, no Bitrix24 card. Their passport number is encrypted
  (`CRM_TOKEN_KEY`; without it a number can't be saved). Their contracts are added in Санхүү by hand.
- **Who sees it**: consultants of D2 Монгол and D2 Солонгос their own students, their managers the whole list,
  directors and accountants read all of it, admins everything. Nobody else.
- **Excel for a university** has no consultant, reason or note, and each one made is logged (it holds passport numbers).
- **Pasting from the spreadsheet** (managers, admins) shows what it will do first. It only fills blanks, and adds only
  students who aren't Mongolian; a Mongolian student who isn't found is skipped, because they belong in Bitrix24.
- University commissions are left out on purpose (Cyberio, 24 Dec 2026).
### Цаг бүртгэл (clock in and out)

`/admin/v1/timeclock/…` (`backend/internal/modules/finance/clock.go`, migration `00103`, tag `timeclock`).

- Admins set the places (name, coordinates, allowed distance). With none set, clocking in is off and only admins see
  the button.
- The browser's location is compared on the server and dropped. A shift keeps the nearest place, the distance and the
  accuracy, never coordinates. `ok` = inside the allowed distance with an accuracy of 1 km or better.
- Any other result (outside, unsure, no location) asks for a reason (422 `reason_needed`) and then works; the hours
  wait (`needsCheck`) until someone else confirms or corrects them. The same goes for a day the person forgot to end:
  open for over 12 hours and since an earlier day, it has to be finished before the next clock-in.
- Who corrects: the manager of one of the person's teams, or anyone who sees that branch's money (accountant,
  approver, director, admin). Never one's own. Each change keeps who, why and the old times (`app.clock_changes`, audit log).
- `GET /timeclock/hours` gives the confirmed hours per employee; the accountant fills the payroll's hours with them in
  Санхүү → Цалин. Nothing is written to `fin_timesheets` by itself, and an approved month can't be corrected.
- The day and month of a shift are the branch's (Ulaanbaatar or Seoul), by when it started. Breaks count unless the
  person clocks out for them. Overtime and lateness are still typed in.

## Сурагч шилжүүлэх, хүсэх (student handovers)

A consultant offers their student to a colleague, or requests one a colleague has. The other person answers; no manager
step. `backend/internal/modules/crm/handovers.go`, table `app.student_handovers` (migration 00100).

- **Same programme only**: both people are in the team of the deal's pipeline. The team's managers may answer for
  others, and change the consultant at once (`kind: direct`, no question asked). They see their team's history.
- **Finding a student to request** needs the whole phone number or e-mail. The answer has the consultant's name, the
  programme and the first letter of the student's name, nothing else, until the request is accepted.
- **Accepting moves** the deal, its smart process items and refunds that the old consultant had, the contact (unless
  the old consultant has another deal of that student), open to-dos, the app chat and the consultant the student sees.
  Calendar meetings already booked stay with the old consultant. The student gets no message.
- **If the consultant changed in another way first**, the question closes as `outdated` (409) and nothing moves.
- **Bonus**: a contract signed before the handover stays credited to the consultant who had the student then, whichever
  month finance syncs it; an accountant can re-credit it. A contract signed after it counts for the new consultant.

## Сургалт (training)

Current implementation of the top-level `/training` workspace (`backend/internal/modules/training`, migrations `00028` and `00029`, OpenAPI tag `training`). Every write is logged to `app.audit_log` with the signed-in staff actor.

### Who can do what (current implementation)

Access combines the person's API role (`app.staff_members` / JWT `StaffRole`: `viewer` is always read-only) with their dashboard role and teams (`apps/admin/shared/perms.ts` → `appAccess().training` and `backend/internal/modules/training/access.go`):

- **View `/training` (`canView`):** admins and any member of team `surgalt` (regardless of dashboard role; viewers stay read-only).
- **Catalog management (`canManageCatalog`):** admins and non-viewer `surgalt` **managers**. Covers creating/editing/archiving courses (`POST/PATCH /courses`), publishing new immutable curriculum versions (`PUT /courses/{id}/steps`), managing schedule types (`POST/PATCH /schedule-types`), and creating/editing classes (`POST /courses/{id}/classes`, `PATCH /classes/{id}`).
- **Daily class & student operations (`canOperate`):** admins and non-viewer, non-accountant `surgalt` staff (teachers and managers). Covers student lookup (`GET /students`), placement assessments (`PATCH /assessments/{id}`), sessions CRUD & bulk generator (`POST/PATCH/DELETE /sessions`), session attendance (`PUT /sessions/{id}/attendance`), enrollment add/patch/transfer (`POST/PATCH /classes/{id}/enrollments…`), and individual/bulk chapter pacing (`PATCH /classes/{id}/progress…`).
- **Teacher class ownership (`ensureClassOperatorAccess`):** admins and `surgalt` managers may mutate any class; `surgalt` teachers (`staff`) may only mutate unassigned classes or classes assigned to themselves (`app.teachers.account_id`).
- **Students & guardians (`/v1/training/…`, `/v1/guardian/children/{id}/training…`):** students view the dynamic level chain, request/cancel placement assessments, enroll/cancel pending enrollments for their single eligible level, and view their own schedule/progress/attendance; linked guardians have read-only access to the child's training overview and attendance.

### Payments, admissions and teachers

- **Teachers register students and mark contracts and payments** on their own classes, as the process map says (CP-020,
  CP-021; owner, 25 Dec 2026). A payment a teacher marks leaves an open invoice for accounting to reconcile.
- **Class payments** (`training/periods.go`, `app.training_periods`): one row per student and class length. Job
  `training.periods` runs every 3 hours: it records the next class `times.academy_invoice_day` days after the current one
  starts, asks finance for an invoice, and pauses students past the due day. `GET /classes/{id}/payments`, `GET /payments`
  (everyone waiting) and `POST /payments/{id}/{paid|continue|stop}`; `continue` and `stop` need a reason.
  Accounting voiding a confirmed invoice's payment makes its row owed again. The student and parents stop seeing an open
  invoice once staff marked the row paid or it was dropped; accounting still does.
- **Teachers list**: `GET /teachers/setup`, `POST /teachers`, `PATCH /teachers/{id}` (admins and Сургалт managers).

### Training walkthrough

Using the local Docker stack with the demo seed (`SEED_DEMO=true`, `BITRIX_DEMO=1`): students and guardians `test.language@example.com`, `test.academy@example.com`, `test.guardian@example.com`; staff `dashboard@example.com` (all password `demo1234`).

**Flow 1: placement, registration, activation** (`test Номин`, who starts without a level)

1. **Placement gate.** An unplaced student sees every level but can open none. They pick in-person or online and request a placement assessment.

2. **Request queued.** The open request shows `Хүсэлт илгээсэн` and can be cancelled while it waits.

3. **Staff place the student.** In `/training/assessments`, staff schedule a time or test link, or place the student in a level (`PATCH /admin/v1/training/assessments/{id}`).

4. **Level unlocks.** Only the placed level (`1A`) opens. The student filters classes by schedule type.

5. **Registration.** Choosing a class creates a `pending` enrollment and takes a seat. The student can cancel it until staff act on it.

6. **Staff activate.** In `/training/classes`, the class workspace lists the pending student with **Идэвхжүүлэх** and **Татгалзах**, next to the class's pinned curriculum version and seat count.

7. **Active class.** The student now sees their class, upcoming sessions, attendance summary and the curriculum tracker.

**Flow 2: attendance, curriculum progress, guardian** (`test Тэмүүлэн` in `1B · Оройн анги`)

8. **Roster and pacing.** The class workspace's roster tab moves the whole class, or one student, to a chapter, and records the exam result, transfer or pause.

9. **Sessions and attendance.** The sessions tab lists meetings in order. Opening one marks each student present, late, absent or excused, and shows their running attendance rate.

10. **Student progress.** The student sees chapters done out of the class's pinned curriculum, and the attendance tiles.

11. **Student attendance history.** A paginated log with status filters and teacher notes.

12. **Guardian home.** A linked parent sees each child's current class on one screen.

13. **Guardian child view.** The same progress and attendance as the student, read-only.

### Student record actions

Student cards start with chat closed. Only the contact row toggle opens (Чат нээх)
or closes (Чат хаах) the conversation. Closing preserves the draft. The app tab
shows account, school, form and file details. Unlinked records show a linking explanation.

The record chat and the messenger share the two one-click actions described below.
Older document links also open the full document page.

### Advisor questionnaires

Open the form counter on the student record to see each questionnaire’s
status. Сануулах sends a reminder card. The student opens it from chat, saves a private
draft or submits for review. Staff can approve or return it with feedback.
Requests are shared per linked student and template. A failed chat delivery
can be retried with Дахин сануулах. A stale revision requires a refresh.

All seven sections come from shared/admissions.ts. School registration collects
the application number and submission, interview, exam and result dates. Active
school choices have separate answers keyed by choice ID. An unassigned draft
stays separate if the student selects a school later. Staff review these values
on the student record and record them manually for the relevant university. In Элсэлтийн
мэдээлэл, Баталсан анкетаас нөхөх fills empty visible fields of the selected
section from approved answers. Review and save to apply to this school.
Conflicts are skipped. Portal credentials and notes remain staff-only. No stage moves.

GET /admin/v1/crm/record/2/{id}/contract-info says which of the student's and parents' details the deal's contract
needs and which are filled in (never the values); PUT `{answers: {key: value}}` fills them in. The move into the
contract stage answers 422 `missing_fields` until all are there. The same details are the student's `contract_*` form,
which reaches the record when staff approve it.

Staff use GET and POST /admin/v1/crm/record/{et}/{id}/advisor-forms.
Students see their applicable templates from GET /v1/advisor-forms before any reminder.
GET and PUT /v1/advisor-forms/{key} open and save their own answers. The first
save uses revision zero. Reminders preserve existing drafts and submissions.

### Workflow counters

Student record pages and drawers show Материал and Элсэлтийн мэдээлэл across team menus.
Student chat uses `GET /v1/checklists`. Staff cards and chat use
`GET /admin/v1/crm/record/{et}/{id}/checklists`. Both return the same rows and
totals for the linked account. The responses omit file metadata and answers.
Unlinked records show a notice. D2 Korea retains separate staff paperwork under
staff tools.

The material counter includes required lines due now. A staff receipt or one or
more active uploads completes a line. Optional, future and historical lines
stay out of the count. The student document box returns the same checklist.
Staff verify individual files with `POST /admin/v1/crm/record/{et}/{id}/documents/{docID}/verify`.
When every active file is verified, the line shows as received. A replacement
needs its own verification. CRM receipts remain authoritative.

Submitted and approved forms count once each. Returning a form for corrections
reopens it. Field completion remains private until submission. Each active school choice has its own
registration form. Extra workbook forms come from `app.school_required_forms` by
school and degree, and a form required by two selected schools appears once.

In a writable chat, Материал бөглөх sends a card for `/documents` and Форм бөглөх
sends a card for `/advisor-forms`. Each button sends its card immediately and keeps
any typed message or attachment in the composer.

### Payment reconciliation

Санхүү → Нэхэмжлэх reads GET `/admin/v1/finance/qpay`. Mock journey invoices originate on the linked CRM card. Branch accounting reconciles bank transfers through POST `/admin/v1/finance/qpay/{id}/bank`. The student reads `/v1/payments`. See [mock payments](../../../docs/QPAY.md) for QR checkout, external receipts and cash reporting.

### Fees, discounts and changing a school

Routes are in `openapi.yaml` under `/admin/v1/crm/flow/deal/{id}/…`: `fee-said`, `fee-paid`, `defer-fee`, `swap` (GET the
form, POST with `preview` for the money only) and `new-contract` (replaces `reapply`); `/admin/v1/crm/flow/unpaid` lists who went
on unpaid and `/admin/v1/crm/agency-prices` the agency packages. Refusals: `discount_closed`, `discount_late`, `never_register`
(nobody goes past it), `schools_locked`, `deal_locked`, `too_many_schools`.

## Харилцагч (customer centre, `/customers`)

`/admin/v1/crm/customers`: `GET ?side=mn|kr`, `GET /old`, `/options`, `/lookup`, `POST` (a caller or walk-in),
`POST /{id}/take|release|side|finish`, `PUT /{id}/answers` (`crm/customers.go`). A person's side is `ccSide` on their staff
row, and wins over the teams' table (`access.pages`); empty = by that table. Complaints and thanks: `/admin/v1/crm/feedback` (`crm/feedback.go`). Dates a team shares:
`/admin/v1/calendar/team-dates` (`calendar/teamdates.go`).

**Facebook and Instagram chats** (`/admin/v1/social`, `backend/internal/modules/social`; off without the `META_*` settings,
`me.config.social` says so). `GET /threads` (the person's own students' chats, or `?contact=` a card's), `GET /threads/{id}`,
`POST /threads/{id}/messages` (words, or one multipart file; `clientMessageId` sends once; read `status` and `problem`),
`GET /threads/{id}/files/{fileID}`, `DELETE /threads/{id}` (admins), `/pages…` (admins), `POST /demo` (demo portal only).
In the customers list such a person has `social` and an id below zero (minus the thread's), and the routes above take that
id; `finish` also takes the name and phone and may answer `ok: false` with `matches`; `POST /{id}/link` gives the chat to
the consultant the person already has. Who may read is `SocialAccess` in `crm/customers_social.go`. Messages come in at the
public `/webhooks/meta`, checked by Meta's signature.

**Downloads.** Only managers and admins, and accountants for finance reports. A screen that makes a file or copies rows
uses `useExport()` (`web/exports.ts`): it asks `POST /admin/v1/crm/exports` first, which refuses or records. A file the
server makes calls `crm.LogExport`.

**Office hours** come from `backend/internal/platform/workhours`: `IsWorkingTime(ctx, db, office, t)` and
`AddWorkingDays(ctx, db, office, t, n)`.

## Дүрэм, Зөвшөөрөл (settings and approvals)

What the company decides itself is a setting, not a constant. The package that uses it declares it once with
`orgset.Number/Switch/Words/Choice/Table` (`backend/internal/platform/orgset`): key, group, words in mn/en/ko, default,
limits, and whether managers may change it (`Managers`, `Team`). Read it with `.Get(ctx, tx)` where the constant was. It
then shows under **Тохиргоо → Дүрэм** by itself; `Table` needs an editor in `apps/admin/web/rules/editors.tsx`. Screens
read a value with `useOrgSetting(key, fallback)`. Stored in `app.org_settings`; each change is audited.

A change a consultant may suggest but not make goes through `changereq.Create` (`backend/internal/platform/changereq`)
and is made by the kind's `Apply` when a manager (or, for `AdminOnly` kinds, an admin) approves it under **Тохиргоо →
Зөвшөөрөл**. Kinds are listed in `server.go`; `CHANGE_VIEWS` in `editors.tsx` says how one reads.

# The app backend, as the dashboard uses it

The dashboard (`apps/admin`) reaches the Go API (`backend/`) only from its Worker, in `worker/appapi/client.ts`. Student
information never comes from here: it comes from Bitrix24 (`worker/bitrix/`). This page is the contract between
the two, for whoever builds the `/admin/v1` handlers. The full API contract is `backend/api/openapi.yaml`
(interactive at `http://localhost:8080/docs`); every endpoint is listed by `cd backend && make routes`.

## How the dashboard signs in

- One staff account per environment, e.g. `dashboard@eduline.mn`, with role **admin** in `app.staff_members`
  (`eduline grant-staff dashboard@eduline.mn admin`). Its password is the Worker secret `APP_API_PASSWORD`.
- `POST /v1/auth/login {email, password}` → `{accessToken, accessExpiresAt, refreshToken, …}`. The Worker keeps the
  access token (15 minutes) in KV for all its instances and signs in again a minute before it expires, or on a 401.
  It never uses refresh tokens (single use: two instances refreshing at once would end the sign-in) and calls
  `POST /v1/auth/logout` with the refresh token straight away.
- Every call carries `Authorization: Bearer <accessToken>`, and for changes the real person:
  `X-Eduline-Actor: <their e-mail>` and `X-Eduline-Actor-Name: <URI-encoded name>`. The API trusts these only from
  staff tokens; store them in `app.audit_log` and on chat messages (`senderName`) once it reads them.
- Permissions are checked in the dashboard (`appAccess()` in `apps/admin/shared/perms.ts`; Bitrix24 record rules for
  student cards). The API's own role check still applies to the service account.
- Errors are `{"error": {"code", "message"}}`. **501** (and 405 for a method with no route) shows "not built yet" in
  the dashboard, with the owner from `TODO(<owner>)` in the message, so unbuilt routes are fine to leave as they are.

## In-app chat

The student card shows chat under the responsible staff member. The Worker resolves the card's contact and
checks its record permissions before requesting the linked student or opening a live connection. The inbox
and student card use the same receive-only WebSocket to Go and regular authenticated requests to send and
reload stored messages. The browser connects to the same origin. The Go-hosted dashboard uses its record-scoped CRM routes for student cards.

Both sides can send one PDF, JPEG, PNG, GIF, or WebP per message, with an optional caption.
The maximum size is 10 MiB. Configure private S3-compatible storage in the Go API to enable
uploads. The API checks conversation access before issuing a download URL valid for two minutes.

Set `CHAT_SERVICE_EMAIL` in the Go API environment to the Worker service account's email. Go accepts
the Worker's forwarded identity only from this account and checks the actor's active staff role. Admins
can open student threads. For a Bitrix-linked chat, the Worker's assigned consultant is checked
against the linked deal's current responsible user. On a contact-only link, the API verifies the card's
parent deal belongs to that contact before using it for routing. Link the consultant’s Go staff account
to the matching Bitrix24 user so the API can verify ownership. The inbox applies search and unread
filters before pagination.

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
(`apps/admin/shared/appapi.ts` has them as TypeScript, and `worker/appapi/fake.ts` answers them in demo mode).

| Dashboard | Call | Today |
|---|---|---|
| Health check | `GET /admin/v1/me` → `{id, email, role}` | ✅ |
| Group names, Бүлэг, багц | `GET /admin/v1/groups` → `[{id, name, mascot, packages: [{id, name, description}]}]` | ✅ |
| | `PATCH /admin/v1/groups/{id}` `{name?, mascot?}` → group | Bel |
| | `POST /admin/v1/packages` `{groupId, name, description}` → package · `PATCH /admin/v1/packages/{id}` `{name?, description?, active?}` | Bel |
| Хэрэглэгчид, student card | `GET /admin/v1/students?q=&group=&bitrixStatus=&bitrixContactId=&limit=&cursor=` → `{items: AppStudent[], nextCursor}` · `GET /admin/v1/students/{id}` | ✅ |
| | `POST /admin/v1/students/{id}/relink` → AppStudent (queue the Bitrix match again) | ✅ |
| Чат, student card | `GET /admin/v1/chat/conversations?studentId=&cursor=` → `{items: AppConversation[]}` | Myangaa |
| | `POST /admin/v1/chat/conversations {studentId}` → AppConversation (open one if the student has none) | Myangaa |
| | `GET /admin/v1/chat/conversations/{id}/messages` → `{items: AppMessage[]}` (marks them read) | Myangaa |
| | `POST /admin/v1/chat/conversations/{id}/messages {body}` → AppMessage (pushes to the student) | Myangaa |
| Мэдээ | `GET /admin/v1/posts?status=&kind=&limit=&cursor=` → `{items: AdminPost[], nextCursor}` · `POST` · `PATCH /{id}` · `POST /{id}/publish` · `DELETE /{id}` (archive, 204) | ✅ |
| Мэдэгдэл | `GET /admin/v1/announcements` → `{items}` · `POST {title, body, groupIds, data: {route}}` → `{…, recipients}` | Bel |
| Сургалт | `GET /v1/training/courses` → `{items: TrainingCourse[]}` · `GET /v1/training/courses/{id}` → `TrainingCourseDetail` (classes with seats) | ✅ |
| | `GET /admin/v1/training/classes/{id}/enrollments` → `{items: [{accountId, fullName, bitrixContactId, status, enrolledAt}]}` | Tushig |
| Сургалт: class attendance | `GET /admin/v1/training/classes/{id}/attendance?date=YYYY-MM-DD` → `AttendanceDay` · `PUT` same path `{date, marks: [{accountId, mark, reason?}]}` → `AttendanceDay` | — |
| Сургалт: class fees | `GET /admin/v1/training/classes/{id}/fees?period=YYYY-MM` → `ClassFees` | — |
| Сургууль | `GET /admin/v1/schools?q=` → `{items: AdminSchool[]}` incl. unpublished · `PATCH /admin/v1/schools/{id}` `{published?, name?, city?, hasScholarship?, hasDorm?}` | ✅ (new schools, photos: Cyber) |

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
AppAnnouncement { id, title, body, groupIds, data: {route?}, recipients, sentBy, createdAt }
AppSchool { id, slug, name, city, kind, degrees, languages, hasScholarship, hasDorm, published? }
AttendanceDay { classId, date, items: [{ accountId, fullName, mark: 'present'|'late'|'absent'|'excused'|null, reason,
  rate /* share of marked days the student came (present or late), 0–1, null before the first */ }] }
ClassFees { classId, period, items: [{ accountId, fullName, amount, dueOn, paidAt }] }
```

Attendance and fees are new (the director asked for class attendance with reasons, low-attendance warnings, and
monthly fees with reminders to whoever hasn't paid): they need tables, e.g. `app.class_attendance (class_id, account_id,
day, mark, reason, marked_by, marked_at)` and `app.class_fees (class_id, account_id, period, amount, due_on, paid_at)`.
Reminders to unpaid students and to parents of absent ones are the app's push notifications, sent by the API, not the
dashboard. The PUT carries `X-Eduline-Actor`, so `marked_by` is the real person.

The rest come from tables that already exist in `backend/migrations/00001_init.sql` (`app.students`, `app.conversations`,
`app.messages`, `app.posts`, `app.announcements`, `app.schools`, `app.groups`, `app.packages`). Two small additions
help: `bitrixContactId` as a filter on `/admin/v1/students` (the student card looks a student up by their Bitrix24
contact; `app.students.bitrix_contact_id` is already unique) and `studentId` on `/admin/v1/chat/conversations`.

## Who may do what (in the dashboard)

| Area | Dashboard roles |
|---|---|
| Апп page: users, chat inbox, posts, notifications | managers and admins |
| Schools, groups and packages | admins |
| Training centre (courses, classes, rosters) | admins and the Сургалт team's managers |
| A student's app account and chat in their card | anyone who may open that Bitrix24 card; writing needs edit rights on it |

The API's own staff roles (`admin`, `consultant`, `editor`, `viewer`) apply to people who sign in to it directly.
A Bitrix24 sign-in for staff is planned in the API; when it exists, the dashboard can pass each person's own token
instead of the service account.

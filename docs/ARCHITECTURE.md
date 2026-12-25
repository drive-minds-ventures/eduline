# Eduline architecture

3 Dec 2026. How the app, the API, Postgres and Bitrix24 fit together, and where each module's code goes.

## The short version

```
 Student app (apps/student, Expo: iOS / Android)     Staff dashboard (apps/admin, React; the API serves it at /admin)
   │  lib/auth.ts → tokens, refresh on expiry            │  staff sign in with Bitrix24 (httpOnly cookies)
   │  lib/api.ts  → /v1/... with bearer token             │  /admin/v1/crm/... → Bitrix24 through the API
   │                                                      │  /admin/v1/...     → app data, as the signed-in person
   └──────────────────────────┬───────────────────────────┘   Neither app opens the database
                              ▼
 Go API  (backend/, one binary: serve | worker | migrate)
   ├─ /v1/auth/...    sign-up, login, refresh, logout, password reset (public, rate-limited)
   ├─ /v1/...         students + guardians
   ├─ /admin/v1/...   staff (role from app.staff_members)
   ├─ /webhooks/bitrix  outbound events → job queue
   ├─ Postgres (schema app.*)  — source of truth for app data + job queue
   ├─ Bitrix24 REST   — CRM source of truth (contacts, deals, SPA); rate-limited, cached, allowlisted
   ├─ S3 storage      — presigned URLs (production provider not chosen yet; local Docker runs SeaweedFS S3); new student files sealed by us when FILE_ENCRYPTION_KEY is set
   └─ Expo Push       — APNs + FCM
```

**Decisions**

| Question | Decision | Why |
|---|---|---|
| Server | Go modular monolith (`backend/`) | One deployable, one DB, module packages with owners. Split later only if a module needs it |
| Database | Postgres 17, schema `app` | Local Docker for now; production host is still open (any managed Postgres works). Only the API connects to it |
| Auth | Our own, in `modules/authn` | bcrypt passwords; 15-min HS256 access JWT + 30-day single-use refresh token (stored hashed; reuse revokes the sign-in); 6-digit reset codes (hashed, 15 min, 5 tries). Roles live in our tables, not in the token. Staff sign in to the dashboard with Bitrix24 (OAuth, local application) into httpOnly cookies, or, with `STAFF_EMAIL_CODES=1`, with a 6-digit code e-mailed to an active staff member (`authn/staffcode.go`, 10 min, 5 tries, one a minute; for when Bitrix24 goes; needs `MAIL_DRIVER=resend` in prod); e-mail + password staff sign-in exists only outside prod |
| Bitrix | Server code only: the API (writes off by default, `BITRIX_WRITE_ENABLED`). The dashboard's routes (`/admin/v1/crm`) are the staff's Bitrix24 interface | Robots fire on writes. Student-app field allowlist in `internal/bitrix/fields.go`; the dashboard routes check Bitrix24 roles and triggers (rules from `apps/admin/shared/perms.ts`, `process.ts`). The portal allows ~2 req/s |
| Background work | Postgres job table (`app.jobs`, SKIP LOCKED) | Retries without Redis. Bitrix events, Bitrix link, push, deletion. Finished jobs are deleted weekly |
| Push | Expo Push Service | The app is Expo; EAS holds the APNs key and FCM credentials |
| Chat | Postgres + WebSocket, consultant answers in the admin UI | Single instance now; LISTEN/NOTIFY when we run more than one |
| Admin UI | Separate web app (`apps/admin`): React, built into the API's image and served at `/admin` (moved off Cloudflare, 10 Dec 2026). Student information from Bitrix24 through `/admin/v1/crm`; everything else through `/admin/v1`. Uses the types from `packages/api`, not its fetch client (cookie sign-in) | Data-heavy desktop screens (tables, forms, Bitrix edits) are web React's strength; staff tools deploy on their own schedule; the public student app ships no staff code. Shared: the API contract (`openapi.yaml`) and design tokens |
| API docs | `backend/api/openapi.yaml`, served at `/docs` | Update it in the same PR as the handler; `npm run api:generate` turns it into the TypeScript types both apps use (`packages/api`), and CI checks they match |
| Supabase | Removed from the repo (3 Dec 2026) | Its edge functions are ported (`accounts/bitrixlink.go`, `journey`), auth is ours. The hosted project still exists; shut it down once nothing needs its data |

## Repository layout

```
backend/
  cmd/eduline/main.go          serve | worker | migrate | routes | devtoken | grant-staff
  api/openapi.yaml             API contract
  migrations/*.sql             goose migrations (embedded in the binary)
  internal/
    config/                    env vars (.env.example lists them)
    server/server.go           router: mounts every module's Routes + AdminRoutes
    platform/
      auth/                    JWT verify, Principal, RequireKind / RequireStaff
      db/  httpx/  jobs/  push/  storage/  deps/
    bitrix/                    client (retries, rate limit, cache), fields allowlist, mapping, webhook
    crmsync/                   our own copy of the CRM, see "CRM copy"
    modules/                   one package per module (below)
apps/
  student/                     Expo student app (src/lib/api.ts = API client)
  admin/                       staff dashboard: React, served by the API at /admin (README; docs/app-backend-api.md = the /admin/v1 calls it makes)
packages/
  api/                         @eduline/api: typed client + types generated from backend/api/openapi.yaml
docs/                          this file, bitrix-architecture/, BITRIX24_FIELDS.md
.github/workflows/ci.yml       go vet/test/build + migrations, tsc + eslint
```

## Modules

Each package exposes `Routes(r)` (mounted under `/v1`, signed in) and `AdminRoutes(r)` (under `/admin/v1`, staff). Unbuilt routes answer `501 not_implemented` with the owner's name, so the whole contract is visible today: `make routes`.

| Module | Package | Owner | Built now | Next |
|---|---|---|---|---|
| 0 Platform | `platform/*`, `bitrix`, `server` | Bel + Myangaa | Auth middleware, roles, DB, migrations, jobs, storage, push, Bitrix client + webhook receiver, CI, Docker | Sentry, staging/prod deploy, Bitrix field map from `portal.generated.json` |
| 1 Sign-up & Bitrix match | `authn`, `accounts` | Myangaa | Sign-up, login, refresh, logout, password reset/change; `GET /me`, `PUT /me/profile`, Bitrix link, consents, `DELETE /me` | E-mail/SMS provider (codes only go to the log today), phone OTP, wire the reset screen, link only after a package is picked, purge job, access tests |
| 2 Guardians | `guardians` | Murun | Under-18 wall check, guardian read access check, child status; invites with a one-time code (no SMS yet), accept after sign-up, list/remove, children list, staff list; staff edit (`PATCH /admin/v1/guardians/{id}`, then a job writes the deal's company in Bitrix24); guardian app (progress, contract co-signing, pushes) | Send the invite by SMS once there is a sender |
| 3 Groups & home | `groups` | Bel | `GET /groups` (public) | Admin edit, `/home`, real package names (16 Jan) |
| 5 Journey | `journey` | Bel | `/application-status` (ported), Bitrix event → notification; which stage starts the consultation or opens the contract (`platform/stagemap`, defaults in `bitrix/mapping.go`, changed by an admin in Тохиргоо → Шат) | per-school `/applications` (SPA) |
| Schools | `schools` | Cyber | Search + filters, detail | School information staff go by (`internal/schoolinfo`), admin editor and data import, media |
| 6 Content | `content` | Murun | Feed + post with group/KT visibility (guardians see what their children see); admin editor (`/admin/v1/posts`: list, draft, edit, publish now or at a set time, archive, uploads; audited); a push to readers when a post goes live; read counts; Word/PDF → post in the dashboard (pdf.js, mammoth: in the browser) | |
| 7 Admin | `staff` + `apps/admin` | Cyber | `/admin/v1/me` (with dashboard teams and role), staff list/add/edit, audit log, presigned uploads; staff sign-in with Bitrix24 (`authn/staffweb.go`, cookies; tokens sealed in `app.crm_bitrix_tokens`); `app.crm_*` tables for the dashboard's own data; dashboard imported with app admin screens | `modules/crm` (`/admin/v1/crm`, phase 2a): the dashboard's persona and view-as, live portal, Bitrix24 users and list options, saved views, change log, health; its rules are generated from `apps/admin/shared` | Moving the rest of the dashboard's Worker into the API (phases 2b–5 — record lists and cards, writes and flows, the React app on `/admin/v1`, switch-over), `/admin/v1` handlers the dashboard calls (see `apps/admin/docs/app-backend-api.md`) |
| 8 Notifications | `notifications` | Bel | Devices, inbox, `Notify()` send service + push log | Announcements, receipts, app tap routing |
| 9 Training centre | `training` | Tushig | Tables + route placeholders | Scope first |
| 10 Chat | `chat` | Myangaa | Student conversation, messages, WebSocket, offline push | Staff inbox, assignment, attachments |

## Bitrix24 contract

`docs/bitrix-architecture/` is the source for every Bitrix fact the backend uses: field codes and their `crm.item` names (`fields.csv`), list option IDs (`enum-options.csv`), stage IDs and semantics (`stages.csv`), what robots do on each stage (`automation-robots.csv`), and the whole model (`portal-schema.json`). Read `bitrix24-dev-dictionary.md` first. The constants in `internal/bitrix/mapping.go` and the allowlist in `internal/bitrix/fields.go` must match it.

## CRM copy

`internal/crmsync` keeps a copy of Bitrix24's deals, contacts, smart-process items and smart invoices in `app.crm_records` (with each
record's newest 50 comments), and its stages, fields, staff and lists in `app.crm_reference`. It only reads Bitrix24.

**The dashboard reads the copy** (`crmsync/serve.go`): lists, My Work, the student card, search, cheer, follow-ups,
stages, fields, staff and list options. Handlers still ask in Bitrix24's terms (`m.copy.Batch`, `CallFull`…); `Sync` answers
what the copy can answer and passes the rest on to Bitrix24:

- Customer Center deals, people who only called or wrote, tasks and chats;
- everything, while the first import runs or when the last check is over an hour old;
- any filter or order it doesn't know. `serve_test.go` compares every page with the same page read from Bitrix24.

Saves still go to Bitrix24 first, and the checks before a save read Bitrix24 itself (`loadItem`). What was saved is
read back before the next page is answered, so people see their own change at once. Finance's signed-contracts feed
(`crm/finance_feed.go`) and the accountants' smart invoices (type 31) read the copy too.

**The student app reads the copy too**: application status (and a guardian's view of it), the document box, and the
deal behind the contract. Those modules take a `bitrix.Reader` in `New(...)`, which is the `Sync`; it answers
`Read` and `Batch` from the copy, with the same fallback to Bitrix24. They read deals with `crm.item.get`
(`bitrix.ReadDeal`), the form the copy keeps. Chat's check of who owns a deal, and a consultant's list of their
students, read the copy when it is current (`chat.CRM`: `Sync.CopiedDeal`, `Copied`); a Customer Center deal, or a
copy that is off or stale, is asked of Bitrix24 itself, uncached. Writes, sign-up linking (it must find people who only
called or wrote) and signing a contract that
Bitrix24 made (it is asked for a newer document; see "Contract PDFs are ours") still go to Bitrix24.

**Refresh from Bitrix24.** The student card shows when the copy last read it (`syncedAt`) and a button that reads the
student again now: the record, its contact, and the contact's deals and items (`POST /admin/v1/crm/record/{et}/{id}/pull`,
`crmsync/pull.go`). A second click within 10 seconds reads nothing again.

**A student's deal and items share the contact.** Robots leave `parentId2` empty on new smart-process items and
Bitrix24 refuses it in a filter, so the dashboard finds them by `contactId` (`crm/student_link.go`).

**Contract PDFs are ours.** The contract Bitrix24 generates for a deal is downloaded once and kept in storage
(`app.contract_bitrix_documents`, `contracts/bitrixdoc.go`). The app is sent to that copy. Bitrix24 is asked again
only to see whether staff generated a newer one: at most every 10 minutes while the contract is viewed, and always
before the student signs. If it can't be reached, the stored copy is served, and can be signed.

**A contract our app makes is the company's Word file.** `contractdoc.FillDocx` writes the values into the template
(`contractdoc/templates/*.docx`) and leaves the rest of the file alone; the `topdf` service (`cmd/topdf`, LibreOffice in
its own container, `TOPDF_URL`) turns it into a PDF, so columns, tables, numbering and pictures stay. To change a
contract's wording or layout, replace the file. While `topdf` is down no contract is made: the move to the contract
stage answers 503 and staff try again. Without `TOPDF_URL` (a developer's machine, tests) the wording is set in a simple
layout. In the app, a demo or test student without a Bitrix24 contract reads the same wording as text, and their signed
copy is the Word file. To see every template filled in: `CONTRACT_SAMPLES=<folder> go test -run TestWriteSamples ./internal/contractdoc`.

**The company's stamp and the director's signature** are not in the repository, which is public. The contracts' Word
files have a blank picture where each goes (`word/media/stamp.png`, `signature.png`), and `contractdoc.WithSeal` puts
the real ones in before the conversion. They are in the private object storage (`contract-seal/seal.json`), stored with
`eduline contract-seal` from one of the company's own Word contracts. Until that is done contracts are made without them;
if the storage doesn't answer, no contract is made. The Seoul contract (53) has the stamp only: it doesn't name the director.

`crmsync/student_test.go` runs the student pages on the demo portal, which also generates contracts at stage 4.1,
both ways and checks they answer the same without asking Bitrix24.

**Saving here first** (`CRM_SAVE_FIRST`, `all` by default when `CRM_MIRROR=1`, `off` to switch it off; `crmsync/save.go`,
`send.go`). A field edit, note or stage move from a card or list is saved in the copy and in `app.crm_unsent` in one transaction, so people see it at once. A job sends
it within about a second.

| `CRM_SAVE_FIRST` | Saved here first |
|---|---|
| `off` | nothing: a save waits for Bitrix24 |
| empty | `all` with `CRM_MIRROR=1`, else `off` |
| `test` | changes to `[ТЕСТ]` students |
| `fields` | also everyone's field edits and notes |
| `all` | also stage moves |

- Only the changed fields are sent, so a Bitrix24 change to another field stays. While ours waits, the sync puts it on top
  of what it reads: for the same field, ours wins.
- One record's changes go in the order they were made. Bitrix24 down or busy: tried again until it works, at most 5
  minutes apart.
- Refused: the copy goes back to Bitrix24's value, the log gets a failed row, and the card and a banner show the change
  with "send again" and "drop" (`crm/unsent.go`). The banner shows people their own, and admins everyone's.
- The contract amount is saved here first too. Its reason is in the log and goes to the deal's timeline as a note.
- After a try without an answer, Bitrix24 is asked before a note or a stage is sent again, so nothing is posted twice and
  no robot e-mails twice. If the record is at a third stage by then, the move counts as refused and a person decides.
- The `/flow` actions (go ahead unpaid, fee paid, contact later, cancel, swap, apply again, choose a school, approve a
  school choice) decide on our copy (`ownItem`, `studentItems`) and save there first as well: the deal, the school items
  they move and their timeline notes wait in the same queue, in order. They work with Bitrix24 unreachable
  (`crmsync/flows_test.go`). A student's card opens without Bitrix24 too (only the open-channel chat is missing), and
  signing a contract goes by our copy's deal. The "payment confirmed" e-mail of a deal that went ahead unpaid is ours
  where `CRM_EMAILS` covers the student.
- Still waiting for Bitrix24: the open-channel chat on the card (chats stay in Bitrix24's Customer Center), a file
  Bitrix24 has the first time it is opened (then it is kept here, below), making a new contact or deal at sign-up
  (Bitrix24 gives the id), and anything while the copy is off or stale (`Holds` is false): those send the student's
  waiting changes first (`Settle`), then read Bitrix24 itself.
- Sign-up linking (`accounts/bitrixlink.go`) looks for the student's contact by the e-mail they proved with a code, in
  our copy. One that only shares their phone waits for staff to say who it is (`match_contact_id`, `POST
  /admin/v1/students/{id}/relink`). What the copy doesn't know is asked of Bitrix24 before a contact is made, since
  people who only called or wrote are contacts there and not here. The open or WON deal is read from the copy; a new
  contact or deal is read back into it.
- `CRM_SAVE_FIRST=off` stops new ones; what already waits is still sent. Health shows both as `unsent`.

**Robots moving here** (step 5 of the sync plan). Each Bitrix24 robot we take over stays switched on in Bitrix24 at
first, so emptying the switch gives it its job back. On the demo portal (`BITRIX_DEMO=1`) an empty `CRM_WON_ITEMS`,
`CRM_CONTRACTS` or `CRM_EMAILS` means `test`.

- School items on БАТАЛГААЖСАН (`CRM_WON_ITEMS`: empty, `test` = students whose contact e-mail ends in `@example.com`, `all`; `crm/won_items.go`). A
  dashboard move of a D2 deal to `C7:WON` or `C9:WON` first makes the school items robots 355 and 415 would (one
  1046 item per chosen school for C7; a "1. МОНГОЛ" and a "2. СОЛОНГОС" 1050 item for C9), with the robots' own field
  mapping, then sends the move with `UF_CRM_AUTO_SLOTn_ITEMS = Y`. The robots skip any slot whose flag is set and still
  send their e-mails and set `UF_CRM_AUTO_WON_RAN`. Such a move is saved here first (below). A deal Bitrix24 itself
  moves to WON (a robot, or someone on the portal) still gets its items from the robot.
- Course items on БАТАЛГААЖСАН (`CRM_WON_ITEMS`; `crm/won_items_courses.go`): `C5:WON` makes robot 265's 1042 item,
  `C3:WON` robot 255's 1038 item for the deal's "Тохирсон түвшин" (only when its e-mail is ours too). Every level's item gets the student, title, consultant and
  course fields, also the levels whose robot branch copies fewer (Cyberio, 19 Dec). The move sets
  `UF_CRM_AUTO_WON_RAN` to the stage, which those robots already check, so Bitrix24 needs no change. Robot 255's seat
  count on the course (1062) stays with the robot.
- Fee and contract at 4.1 (`CRM_CONTRACTS`: empty, `test`, `all`; `crm/contract_fee.go`, `crm/contract_doc.go`). A
  dashboard move of a deal to `C5:PREPARATION` (robot 261, template 55, fee by type plus the deal's discount and the
  "fee added" flag robot 263 checks), `C3:UC_OQQN2T` (the academy's ТӨЛБӨР НЭХЭМЖЛЭХ: robot 555, template 63, the
  class type's fee for a month, e-mail `deal-555-0`; the smart invoice is ours with `CRM_INVOICES`, below),
  `C7:PREPAYMENT_INVOICE` or `C9:EXECUTING` first sets the product rows from
  `app.contract_prices` (seeded from robots 349 and 413 on 19 Dec; for C9 the first paid school costs its price and
  every later paid school half, the deal's discount % applies to all), the KR fee type and the contract's school text.
  It then fills Bitrix24 template 61 (C7) or 53 (C9), whose text is in our own files (`internal/contractdoc/templates`; replace the file to
  change the wording), into a PDF in our storage
  (`app.contract_app_documents`), and sends the move with `UF_CRM_CONTRACT_BY_APP = Y` and
  `UF_CRM_CONTRACT_PDF_URL` = our public link (`GET /v1/contract/file/{token}`, a redirect to the file). Robots 349 and
  413 need a "BY_APP is empty" condition on their fee, text and document steps, and their e-mails and the
  eduline-forms webhook must use `UF_CRM_CONTRACT_PDF_URL`; until that is done in Bitrix24, leave it empty. The student
  app's contract shows this PDF when it is newer than the Bitrix24 one. Each contract made here gets a code, printed as
  its number (`{Id}`) and title: program and branch (C9 `D2KR`, C7 `D2MN`, C5 `D4MN`, C3 `ACMN`), the intake's year and
  month from the deal's Элсэлтийн он/улирал (Хавар = 03, Намар = 09; the academy and a deal without an intake use the
  month it is made), then a 6-digit number that starts again in each series (`D2KR2709-000001`). The number is taken
  in the same transaction that keeps the contract (`app.contract_code_counters`), so a failed contract leaves no gap; a
  voided one keeps its code. Finance → Contracts shows the code and searches every month by code, student or deal.
- Our database first: a move whose contract, school items or e-mails we make is saved in the copy at once whenever
  the copy holds the record, whatever `CRM_SAVE_FIRST` says. Bitrix24 is told afterwards through `app.crm_unsent`: first
  the fee's product rows (`productRows`, sent with `crm.item.productrow.set`) and the school items (`newItem`, made with
  `crm.item.add`; a retry looks for one an earlier try made), then the move with its skip flags and the PDF link in one
  update. Bitrix24 being down or refusing never blocks the move; a refusal shows on the card's unsent list.
- Student e-mails (`CRM_EMAILS`: empty, `test`, `all`; `crm/emails.go`). A dashboard move of a deal (C3, C5, C7, C9)
  or a 1042/1046/1050 item to a stage where a robot e-mails the student queues the robot's e-mail (`crm.email` job)
  and sends the move with the record's `…EMAIL_BY_APP` field (`UF_CRM_EMAIL_BY_APP`, `UF_CRM_9_/11_/13_EMAIL_BY_APP`)
  = the stage. `crm/data/emails` holds the 70 robot e-mail steps (`robots.json`: stage, subject, conditions, pauses;
  one HTML body each), read from the live portal 19 Dec and checked by hash. An e-mail without a pause is decided on
  the record as the move leaves it; a paused one (413's reminder 3 days, 557 28 days, 603 about 14) when due, if the
  record is still at that stage and the conditions hold. The job fills the placeholders as the robots print them
  (amounts 770000.00, dates 11/20/2026, lists by name; date-times as staff typed them, not the robots' UTC+3), sends
  through `MAIL_DRIVER` to the contact's first e-mail with Reply-To the deal's Хариуцсан зөвлөх (else the responsible
  person), keeps a row in `app.crm_emails` and notes it on the record's timeline. While the mail service is down it is
  tried for about 10 hours; then the timeline says it wasn't sent and the responsible person gets a to-do
  (`emailGivenUp`). `{=Eduline:CONTRACT_YEAR}` in a body is ours: the contract number's year (`contractYear`). C7's 4.1 e-mail is only ours when we
  made the contract. The e-mails with a file attached (1042 371 invoice, 531 flight ticket,
  1046 675 admission letter; `attach` in `robots.json`) attach the record's file, read from Bitrix24 when the e-mail
  goes out (a fresh `crm.item.get` for the link, then `portalFile`; a missing file sends it without, as the robot
  does, and notes it). Files uploaded on the dashboard card (`crm/files.go`, `POST record/{et}/{id}/file/{field}`) are
  kept here (`app.crm_files`, object storage), saved to the field as `{"appFile", "name"}` (first in our copy where the
  record saves first) and sent to Bitrix24 as the file itself (`ResolveAppFiles`; a multiple field keeps its other
  files); Bitrix24's answer gives each its id there (`NoteFilesSent`), so the card and the e-mails read our files from
  here. The card shows file fields as `CrmFile` lists and opens them through the API: Bitrix24's file links hold a
  token and never reach the browser. The course (1038) invoice e-mails are robot rules (`CRM_RULES`, below). Each
  robot e-mail step taken over needs "`…EMAIL_BY_APP` is not this stage".
- Smart invoices (`CRM_INVOICES`: empty, `test`, `all`; `crm/invoices.go`). A dashboard move to a stage where a robot
  makes the accounting invoice (smart process 31, category 11, stage `DT31_11:N`) makes it here first: robot 555
  (`C3:UC_OQQN2T`, only when the contract and e-mail are ours too: 555's flag also skips its rows, document and
  e-mail), 263 (`C5:PREPAYMENT_INVOICE`, once the "fee added" flag is Y), 351 (`C7:EXECUTING`) set
  `UF_CRM_AUTO_INVOICE_RAN` = the stage, 479 (1042 `DT1042_21:PREPARATION`) `UF_CRM_9_MEDIATION_INV_RAN` = Y. Those
  robots already skip when their flag is set, so Bitrix24 needs no change. The invoice is a `newItem` change in
  `app.crm_unsent`; once Bitrix24 makes it, the deal's product rows are copied onto it (`copyRowsFrom`,
  `crm.item.productrow.list` then `.set` with owner type `SI`).
- Contracts print the student's register and passport numbers (`Never` fields). The sync keeps them sealed
  (AES-GCM, key from `CRM_TOKEN_KEY`) in `app.crm_secrets`, never in `app.crm_records`; only the contract maker opens
  them (`crm/secrets.go`). The first contacts import is followed by a backfill. The one place staff type them is the
  Seoul admissions details (`passportNo`, `registrationNo`, also filled from a student's approved answers): a changed
  number goes sealed into `app.crm_secrets` and on to the Bitrix24 contact by a `crm.secret` job whose payload is
  sealed too (`crm/secret_writes.go`).
- Identity numbers typed in our app (the admissions details' passport, register and residence card numbers and the
  passport's expiry; the same answers in a student's forms) are kept sealed apart from the plain answers
  (`app.crm_extras_sealed`, `app.advisor_forms_sealed`; `crm/sealed_answers.go`) and read back for whoever saw them
  before. Values saved before are moved once at start (`crm.seal_backlog` job). Without `CRM_TOKEN_KEY` they stay plain.
- Bank account numbers, passport numbers and logins never go to Bitrix24 (`crm/` write path, `rules.FilesToBitrix`): a
  note that holds one is refused, and the four file fields that used to go stay here.
- Files (`platform/storage/sealed.go`): with `FILE_ENCRYPTION_KEY` set, a student's file is encrypted (AES-256-GCM)
  by a job right after it is uploaded and opened through `GET /v1/file/{token}`. Without the key, and for files uploaded before
  it was set, they are stored as they came. Not covered: post pictures, the staff's shared folders, the company seal,
  database backups. Details and how to turn it on: `deploy/prod/README.md`.
- Old documents (`crm/doc_retention.go`, `crm.doc_retention` job): off until an admin turns on
  `privacy.delete_documents`. Then a student's document files go `privacy.keep_years` years after their last record
  reached an end stage, after a week on the list in Тохиргоо → Хуучин баримт. Each deletion is in
  `app.documents_deleted`. Details, deals, contracts, receipts, chats and Bitrix24's own files stay.
- Seoul contract confirmation (C9 4.1, in place of eduline-forms and workflow 727): where we make the C9 contract and
  its e-mails, the move issues our own link (`app.contract_confirmations`, `GET/POST /v1/contract/confirm/{token}`,
  14 days, only the newest link at 4.1 counts) in `UF_CRM_1795160647816`, and 727's paid or free e-mail
  (`deal-727-0/1`) is ours. The student's answer is saved here first, then Bitrix24 gets the status field (2757
  confirmed, 2759 declined) and its time; a decline also moves the deal to `C9:UC_2V8BP4`. Trigger 149 still moves a
  confirmed deal to 4.2. Robot 413's eduline-forms webhook step needs "`UF_CRM_EMAIL_BY_APP` is not `C9:EXECUTING`".
- Registration forms (in place of eduline-forms; `crm/forms*.go`, public `/v1/forms/{undsen|seoul|d4}`): the same
  questions, checks and browser code (`crm/data/forms/form.js`, eduline-forms' own; `forms_internal_test.go` checks
  the Go port against its output in `testdata/forms`). A submission saves the contact (and the parent's company) and
  the deal here first with our own numbers (`crmsync.Create`: a waiting change that makes the record, mapped in
  `app.crm_ids` once Bitrix24 has it), matching by personal link, then phone, then e-mail, as eduline-forms did
  (contacts we don't copy, such as Customer Center leads, are looked up and updated in Bitrix24).
  Personal links (`app.form_links`) come from `/v1/forms/issue` (Bitrix24's robot 237, `FORMS_ISSUE_KEY`) or a
  robot's `FormLink` (C9 1.1, 407). Consultants' own links (`app.form_consultants`) are managed in Settings → Form
  links. Off until `FORMS_ENABLED=1` (every form address answers 404); needs `CRM_MIRROR`.
- Robot rules (`CRM_RULES`: empty, `test`, `all`; `crm/stage_rules.go`, rules in `crm/data/robots/*.json`): the
  robot engine, Bitrix24 automation run by our app. A rule belongs to a stage and runs once per entry into it, on
  entry or at a time from a date field (Ulaanbaatar time), when its conditions hold then: it sets fields, moves the
  record (our copy first, then `app.crm_unsent`) or sends an e-mail. A job every 5 minutes compares each record's
  stage in our copy with `app.crm_rule_entries` to find entries, and `app.crm_rule_runs` holds each rule's run (in
  the same transaction as its change). Records already at their stage when the mode was switched on stay with
  Bitrix24's robots. For a record we run, the stage goes into `UF_CRM_7_RULES_BY_APP` at once; Bitrix24's robots on
  those stages need "`UF_CRM_7_RULES_BY_APP` is not this stage" (handoff: `bitrix-sync/course-rules-handoff.md`).
  First rules: the Сургалт course, levels 1–6 (`course.json`: wait for the start date, reset the paid flag and set
  the level, the invoice e-mail at start + 21 days 11:00, unpaid at + 28 → the inactive stage, paid at + 30 → the
  next half or the exam with the start date + 30).
- Pipeline robots (`crm/bizproc.go`, `crm/robots_code.go`, one `crm/robots_<pipeline>.go` per pipeline, migration
  00070): the engine also runs the pipelines' robots, written as Go. Each stage's robots are a function that reads
  the record (`x.Is`, `x.Empty`, `x.Text`) and calls named actions (`x.Set`, `x.Move`, `x.Email`, `x.Todo`,
  `x.Create`, `x.Copy`, `x.Read`, `x.Update`…) and pauses (`x.Wait`, `x.WaitUntil`); per-school lookups are Go tables
  beside it. A stage whose robots do something the engine doesn't (a Bitrix24 document, a webhook…), or whose
  contract, invoice or school items another switch makes on dashboard moves, is listed in the pipeline's `Stays` with
  the reason, and Bitrix24 keeps running it. Each pipeline has a switch in Settings → Automation
  (`app.crm_rule_pipelines`): off, preview (writes down what it would do) or on (Cyberio switches that pipeline's
  robots off on the portal the same day; only with `CRM_RULES=all`, test only previews). A record stays with whoever
  had its pipeline when it entered the stage. One sweep runs at a time (an advisory lock), and a change is saved only
  while the record is still at the stage (`Unsent.IfStage`). Each action is done once per entry: a row in
  `app.crm_bizproc_steps` under its name, in the same transaction as its change; a pause waits there until its time.
  As in Bitrix24, conditions count when the robots reach them: actions are done only in the run after the record
  enters (`.entered` is written once it went through) or after a pause comes due, so a field filled in later doesn't
  fire an action late. What is left is dropped when the record moves on. Actions: set fields and move (our copy
  first), e-mails (the keys in `data/emails/robots.json`, sent once per entry; `CRM_EMAILS` leaves a stage run here
  to the engine), new items (`newItem`, own numbers with `CRM_OWN_IDS`), copies into another pipeline and moves to
  another pipeline, the responsible person and observers, reading and changing other items (found in our copy,
  `crm/bizproc_items.go`), and staff to-dos (`app.staff_todos`, on the person's home page) for the robots' messages,
  tasks, to-dos, planned calls and notices to the responsible person's head. `TestBizprocDataIsRunnable` runs every
  stage without doing anything, once per option value it asks about, and checks each action's e-mail key, formulas
  and pauses.
- "New student" on the dashboard's Students page (`crm/students_new.go`, `GET /admin/v1/crm/students/new`,
  `POST /admin/v1/crm/students`): a consultant adds a contact and a deal at the first stage of their programme (C3, C5,
  C7, C9); managers and admins choose the consultant from the team's dashboard staff. Saved here first with our own
  numbers (`Sync.Create`), whatever `CRM_OWN_IDS` says; it needs `CRM_MIRROR`. A phone or e-mail that is already someone's
  saves nothing and lists those people: the person adds the programme to one of them or says it is someone else. Names
  show only to people who may open one of the student's records. When Bitrix24 can't be asked (4 s), the student is made
  anyway, with a note on the deal to check for a duplicate.
- Our own record numbers (`CRM_OWN_IDS`: empty, `test`, `all`; needs `CRM_MIRROR`; `crmsync/ids.go`, migration
  00069): a record our app makes (a school item, a smart invoice: a `crm.FieldNewItem` change) gets a number from
  90,000,000 up (`app.crm_own_id_seq`) when it is saved, and is in our copy under it at once, even while Bitrix24 is
  down. `app.crm_ids` maps it to Bitrix24's number once Bitrix24 has made it. Our app only ever uses our number;
  crmsync translates at the edge: changes going out (and the fields pointing to other records) get Bitrix24's
  numbers, and a change for a record not made yet waits; records coming in are saved under ours; the nightly compare
  lists by Bitrix24's numbers. Reads that must go to Bitrix24 itself use `Sync.Live` (in crm: `m.live()`), never
  `d.Bitrix` with a record number. The card's "Open in Bitrix24" uses `bitrixId`. Records Bitrix24 made keep their
  number and have no map row. Sign-up linking (`accounts/bitrixlink.go`) makes a new student's contact and deal here
  first too (`Sync.OwnsSignUp`: `CRM_OWN_IDS` all, or @example.com students in test, and the copy holds deals and
  contacts): it looks in our copy, then asks Bitrix24, and when Bitrix24 can't answer it makes them here anyway
  (`Sync.Create`); the send job makes them in Bitrix24 later. Guardians' company writes and the sealed passport
  numbers go through `Sync.LiveReader` / `m.live()` so these numbers reach Bitrix24 as its own.
- Our database is the main record (step 3 of "Running Eduline without Bitrix24"), while staff still edit in
  Bitrix24 and its changes come in by events and the pending/nightly reads. Once a type has been copied in full, the
  copy answers for it however long Bitrix24 has been away or behind (`Sync.fresh`; Health shows the lag). Two people
  changing the same field on both sides: a change remembers what our copy had in its fields when it was saved
  (`crm_unsent.was`, migration 00073); just before sending, Bitrix24's values are read, and a plain field changed
  there meanwhile is not overwritten (`crmsync/conflicts.go`). The rest is sent; that field stays on the card as
  refused with Bitrix24's value (`theirs`): "Keep mine" sends it again over Bitrix24's, "Take Bitrix24's" drops it.
  The stage has its own check (`stage_before`); references and files aren't compared.
- Files Bitrix24 has (added on the portal): the first time one is opened on the card or attached to an e-mail it is
  read from Bitrix24 and kept here (`app.crm_files` with its Bitrix24 id), so later opens don't ask Bitrix24.
- `test` in `CRM_WON_ITEMS`, `CRM_CONTRACTS`, `CRM_EMAILS`, `CRM_INVOICES`, `CRM_RULES` and `CRM_OWN_IDS` means a student whose contact has an e-mail ending in
  `@example.com` (`isTestStudent`, read live from Bitrix24). Mail to `@example.com`/`.org`/`.net` never goes to Resend
  (it would bounce): `mail.Undeliverable` sends it to the log. `CRM_SAVE_FIRST=test` still means `[ТЕСТ]` titles.

`CRM_MIRROR=` (empty) and a restart puts every page back on Bitrix24.

**Left out: every Customer Center deal (pipeline 1: calls and chats, 13,917 of the 17,414 deals on 17 Dec 2026), and
contacts no copied deal or item points to.** A deal that moves from there to another pipeline is copied then, with its
contact. So the Customer Center's screens keep asking Bitrix24. Search finds only people we copy, except for the Customer
Center's own team, whose search asks Bitrix24.

On with `CRM_MIRROR=1`. What keeps it current, each catching what the one before can miss:

| When | What | Job |
|---|---|---|
| seconds after a change | the outbound webhook names a record; we read it again (changes within 2 s are read once) | `crm.sync.pending`, `crm.sync.comment` |
| every 15 minutes | records with a newer `updatedTime` than the last check | `crm.sync` |
| every night after 20:00 UTC | the id and `updatedTime` of every record, compared with ours; also finds deleted ones | `crm.sync` |

The first import is that nightly comparison against an empty copy. It stops after 70 seconds and goes on in the next
job, so a restart costs nothing. An older version of a record never replaces a newer one. If more than 10 % (and over
100) of a type's records vanish at once, nothing is marked deleted and Health shows the error: that is a webhook user
who lost rights, not a clean-up. `Never` fields (passport, registration number) are not stored in the copy; contacts'
register and passport numbers are kept sealed beside it for contracts (`app.crm_secrets`).

Admin → Health shows it as `mirror`: records, last check, what is waiting, the last error, and how many records the
nightly comparison found wrong. That last number should be close to 0 when the webhook works.

## Rules every module follows

1. **Own record only.** Student handlers never take a student id from the URL; they use `auth.MustFrom(ctx).AccountID`. Guardians go through `guardians.CanRead`. Staff go through `/admin/v1`.
2. **Bitrix data leaves the API only through `bitrix.Filter`** with the right audience. Unknown fields are dropped. `Never` fields are never returned, even to staff. The dashboard's `/admin/v1/crm` routes hide fields per person instead (sensitive groups by team and role, `modules/crm/perms.go`), and drop `Never` fields too.
3. **One way to notify:** `notifications.Notify(...)`. Put the screen to open in `data.route`.
4. **Anything that can fail remotely goes through a job** (`jobs.Enqueue` / `EnqueueTx`), not inline in the request.
5. **Schema changes are migrations** (`make migration name=...`), never edits to an applied file.
6. **Errors** are `httpx.Error` → `{"error":{"code","message"}}`.

## Running it locally

Everything in Docker: `docker compose up --build` from the repo root (see README, "Run with Docker"). One side only: `docker compose up --build student` or `... backend`. Tests: `docker compose -f compose.test.yaml run --rm backend-test`.

API on the host (faster Go edit loop):

```bash
cd backend
cp .env.example .env              # set AUTH_JWT_SECRET (openssl rand -hex 32) and the Bitrix values
make up                           # Postgres in Docker
make migrate
make seed                         # demo students, password demo1234
make run                          # http://localhost:8080/docs
make token id=<uuid> email=<email>              # an access token for curl
make staff email=<email> role=admin            # make a signed-up account the first admin
```

The app finds the local API by itself in development (the host running Metro, port 8080). Set `EXPO_PUBLIC_API_URL` in `apps/student/.env` for anything else. The API serves the admin app at `/admin`; its hot-reload dev server runs on port 8082 (see its README).

## Secrets

All in `backend/.env` (gitignored), never in the app or the repo: `AUTH_JWT_SECRET`, `DATABASE_URL`, `BITRIX_WEBHOOK_URL`, `BITRIX_APP_TOKEN`, S3 keys, `EXPO_ACCESS_TOKEN`. In staging/production they go into the host's secret store.

## Old Supabase data

The hosted Supabase project (`crchhymjwvjdwpjubjtg`) still holds the demo-era `public.students` rows and their auth users. Nothing reads them any more. If any are real students: copy them into `app.accounts` / `app.students` (same ids) and `auth.users.encrypted_password` into `app.credentials.password_hash` (both bcrypt, so passwords keep working), then shut the project down.

## Open questions

- Deploy target for the API (Fly.io / Render / Cloud Run / a VPS). Anything that runs a Docker image works; pick the region closest to Ulaanbaatar.
- Consultant chat: our admin UI (built for) or Bitrix Open Lines (would need a connector).
- Online/offline choice and Choice ↔ Information stage order (Module 3/5).
- School list source and format.

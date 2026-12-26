# Eduline Team (admin dashboard)

Eduline's internal dashboard, in `apps/admin/` of the Eduline repo. It is two things in one web app:

1. **The staff's Bitrix24 interface.** Student information (contacts, deals, smart processes, stages) is read and written in Bitrix24 directly; Bitrix24 keeps all student data and keeps running the robots. The dashboard adds a simpler screen for each team, guidance on the next step, and a log of who did what.
2. **The admin for the student mobile app** (`apps/student`). Everything Bitrix24 can't hold (app accounts, posts, push notifications, the school list, groups and packages, in-app chat) goes through the app's backend (`backend/`, the Go API).

It is a React web app with no server of its own: the Go API (`backend/`) serves it at **`/admin`** and answers everything it asks under `/admin/v1` (Bitrix24 through `/admin/v1/crm`, the app's data through the other `/admin/v1` routes). Nothing runs on Cloudflare any more. Until the API has a production server, run it with Docker on your computer (below); the Raspberry Pi dev server (`deploy/pi`) serves it at `https://<its ngrok domain>/admin`.

```
                ┌──────────── Bitrix24 (student records, robots) ◄──────────┐
                │                                                           │
 staff ─sign-in─► backend/ Go API ── /admin (this web app)                  │
   (Bitrix24 or │   /admin/v1/crm   student info, views, log ───────────────┘
    password)   │   /admin/v1/*     app accounts, posts, push, chat ──► Postgres ◄── apps/student (Expo)
```

## What each person sees

Everyone works in a **team workspace** (switch it at the top of the sidebar if you belong to more than one team). The home screen depends on the team and role:

| Who | Home | Built around |
|---|---|---|
| Consultant (D2 MN/KR, D4, Сургалт) | **Өнөөдөр** | New students assigned to me; four counters that double as filters (*Active*, *Needs attention* = 7+ days in one stage, *Ready to move*, *Missing info*); students by stage; my Bitrix24 tasks |
| Manager of a consultant team | **Багийн тойм** | Team counters, workload per consultant, students by stage, who is waiting longest, recent activity; plus *Миний ажил* for their own students |
| Accountant (MN/KR) | **Төлбөр** | Service and mediation fee queue, oldest first, with amount and fee type and a **Төлсөн →** button (asks for the paid date where Bitrix24 waits for one). University tuition and dorm fees are not here: the student pays the university and the consultant moves the item with the receipt |
| Documents and translation | **Материал** | Students collecting documents, with checklist progress; tick documents off in the side panel. Once the checklist is complete, one button sets "Материал бүрэн" (or "шууданд илгээсэн" + the date) as Bitrix24 expects |
| KT phones | **Дугаар** | New number requests with **Төлсөн / Төлөөгүй**; Төлсөн asks for the Korean number and the connection fee (and optionally the carrier), which Bitrix24 puts in its e-mail to the student |
| Customer Center | **Шинэ хүсэлт** | New calls and chats with one-click routing to **D2 / D4 / KR** or **Мэдээлэл өгсөн** |
| Foreign relations (D4) | **Сургууль** | The D4 foreign-relations specialist's school work from the process maps (CP-011..016): invitations and online registration, interviews, school results, tuition and dorm invoices (D4 1.2–1.9), the pick-up list (3.3), and students in Korea (grades, attendance, status) |
| Reception (collateral) | **Барьцаа** | Students back in Mongolia (4. СОЛОНГОСТ БАЙГАА → МОНГОЛД ИРСЭН) whose property collateral is still held, with a **Барьцаа чөлөөлсөн** button (→ ҮЛ ХӨДЛӨХ ХӨРӨНГӨ СУЛЛАСАН). Process map CP-014-02 |
| Directors (executive, Seoul branch) | **Удирдлага** | Their own steps in the process maps: D2 Mongolia application fees to pay (1.2.2, view only), pick-ups to arrange (D4 3.3 → Солонгос явсан), students who need attention (4. Анхаарах шаардлагатай) and overstays (ХАРЛАСАН, view only). The general director (an admin with no team) keeps the all-teams overview |

The Seoul consultants confirm their own students' registration fee (C9 4.2 → БАТАЛГААЖСАН) after checking the receipt, as in the to-be process map CP-006; Korean accounting can still do it. The process maps (current and to-be BPMN for every team) are in the project files under `process-maps/`.

**The mobile app (Апп).** Managers and admins get an **Апп** page in the sidebar: *Хэрэглэгчид* (who signed up in the app and whether they are linked to their Bitrix24 card, with **Дахин холбох** when the link failed), *Мэдээ* (news, blog and KT posts: write a draft, then **Нийтлэх**), *Мэдэгдэл* (a push notification to every student, to chosen groups, or to students picked by name, with a confirm step because it can't be taken back), *Сургалт* (for admins and the Сургалт team's managers: the training centre's courses by level, each class's seats, and who is in a class) and, for admins, *Сургууль* (show or hide schools in the app, and edit everything the app shows about one: its page, deadlines, programmes, tuition and required papers, with a history that can be undone; `web/screens/SchoolEditor.tsx`) and *Бүлэг, багц* (the groups and packages students pick when they sign up). When a student writes, staff see a red unread count on **Апп** and its *Чат* tab, and (after one click on the "turn on?" bar, or in the user menu) a desktop alert while the dashboard is open in any tab: admins for every student, everyone else for their own students (`web/useChatAlerts.ts`, `GET /admin/v1/chat/alerts`; nothing arrives when the dashboard is closed). Consultants don't get the page: on their own students' cards an **Апп** tab (with a green dot when the student uses the app) shows the app account and the chat, so they answer students where they already work. Parts the backend hasn't built yet show "not built yet" with the owner's name instead of an error; demo mode has a made-up app server so every screen can be tried now. Who may use what is `appAccess()` in `shared/perms.ts`.

**Chat (the round button in the bottom right corner).** One messenger for every chat a person has: *Сурагчид* (their students' app chats; every student for people whose app role is admin; the KT agents' inbox for KT) and *Ажилтнууд* (the staff's own). The button shows how many are unread and a short preview of a new message; the window stays open from page to page, and `/messages` is the same at full size (`web/messenger.ts`, `web/components/chat/`). The old pages `/app/chat`, `/team-chat` and `/kt/chat` lead there.

**KT chat and bill reminders (KT → Чат, Сарын төлбөр).** Each student has one chat with KT, separate from the consultant's chat, and every KT agent shares its inbox. Agents can start a chat with any student (**Шинэ чат**), or from a student's number or bill. The student gets a notification for each message, and agents get one when the student writes. On the monthly bills, **Төлөөгүйд сануулах** reminds everyone who hasn't paid that month and **Сануулга илгээх** reminds one student, at most once a day per bill (Seoul date). Automatic notices go out when a bill is published, before the due day, on it and once three days after it. No notification shows an amount or an account number.

**KT bills and "I paid".** The student says "Би төлсөн" in the app; the agent checks that the money came. Setting the bill back to **Төлөх** tells the student it didn't arrive. When the amount goes up after they said they paid, they owe only the difference; when it goes down, nothing more, and the list shows what they paid too much. A new due day, a withdrawn bill and a withdrawn sheet are told too. Earlier unpaid months stay payable in the app. If KT's sheet already adds them to the new month, turn that off in **Тохиргоо → Төлбөр**, or students would pay twice.

**Every home starts warm.** A greeting on the team's own clock (Seoul for D2 Солонгос and its accountant, Ulaanbaatar for everyone else) over a soft gradient that follows the time of day, a rotating line of thanks (now and then a student's words: replace the example quotes in `web/i18n.tsx` `cheerQuotes` with real ones), a full-width Seoul scene (N Seoul Tower, the skyline, the Han River and a riverside walkway) that follows the time of day (morning, afternoon, sunset, night) with trees that follow the season (`web/components/SeoulScene.tsx`), a gentle "you helped N students move forward this week" (never a ranking; managers see their team's total), and **This week's wins**: first name → university, flag and milestone. Milestones (contract confirmed, admitted, visa, departed, a Сургалт level finished) are listed in `shared/milestones.ts`; moving a student to one plays a short, silent confetti burst once. Motion switches off for anyone who prefers reduced motion.

**Who sees what** mirrors the Bitrix24 CRM roles (`CRM_ROLE` in the configuration export), in `shared/perms.ts`:

| Bitrix24 role | Here | Sees |
|---|---|---|
| Сөүл салбар, Үндсэн анги, Сургалтын төв, Хэлний бэлтгэл | consultant (`staff`) | Only students assigned to them (Bitrix24 "SELF"), in their team's deal pipeline and smart process |
| Deputy supervisor | team manager (`manager`) | The whole team, plus the other consultant teams **read-only** (e.g. a student who filled in the Mongolian form) |
| Supervisor, Administrator | `admin` | Everything |

Queue teams (accounting, documents, KT phones) see their stage queues whoever the student belongs to.

**Bitrix24 triggers lead the way.** Most stage changes in the portal are automation triggers ("when *Материал бүрэн* = Тийм, move to 1.2.1"). They come from the configuration export into `shared/portal.generated.json`, and `shared/process.ts` reads them: the record's *Next step* shows the answers Bitrix24 waits for (a hint, never required, because some students take another path), the queue buttons write those answers together with the move, and a consultant can't move a student to a stage the trigger itself would refuse (e.g. stage 3 for a student whose parents stay in Korea illegally; managers can). The contract confirmation fields belong to eduline-forms and are never written here.

**Two phases.** A student's journey has two halves, shown the same way everywhere (indigo ① and teal ②):
- **① Хэлцэл**: the consultant talks with the student until they sign the contract and pay our fee, or not.
- **② SPA**: after signing, the smart-process pipelines in order (1. Сургууль → 2. Виз → 3. Солонгос явах…) until the first day of school.

The sidebar has two groups, the two ways the staff work: *Сурагчтай ажиллах* (students, both phases, spreadsheet, calendar, schools) and *Eduline-ийн ажил* (tasks, finance, hours, files, training, app, settings). A group folds and the browser remembers it; its waiting count, the spreadsheet and both phases stay in sight (`web/pages.tsx` lists the pages, `web/navGroups.ts` splits them, `web/components/SidebarNav.tsx` draws them). The home pages use the same two parts. It has a page for each phase. Each pipeline is a row of stages with how many students are in each, and the students of the stage you pick are listed below with their next step. Records show the whole journey at the top. Which smart process follows which deal pipeline is in `shared/flows.ts`.

Clicking any student opens a **side panel** without leaving the list: stage progress, a **Next step** block that asks for exactly the fields Bitrix24 requires for the next stage, the card's sections (checkbox sections become tickable checklists), linked smart-process items, and notes that go to the Bitrix24 timeline. **Ctrl K** searches from anywhere.

**Хүснэгт (spreadsheet)** replaces the teams' separate Google Sheets:
- **Three views of the same rows.** *Бүх талбартай* puts everything important about a student in one row, like the old sheets. Without a hand-made column list, it builds its columns from the fields the journey requires. *Товч* shows a few columns. *Нэгтгэл* counts or sums the rows by one or two fields (consultant × outcome, school × intake, month…) for reports; click a number to see the students behind it.
- **Edit like a spreadsheet.** Click a cell and type, or use arrow keys, Enter, Tab, Delete, Ctrl+C / Ctrl+V (paste a column or block from Google Sheets or Excel) and Ctrl+Z. Yes/no and short lists save on the first click. The next-step buttons stay in the right-hand column.
- **Bulk actions.** Tick rows (shift-click for a range) to fill one field for all of them, move them to a stage (rows missing required fields are listed), copy them, or download them.
- **Sections and totals.** Group by any list, person or date field: sections per intake round, per school, per consultant. The bottom row counts "yes" answers and sums amounts.
- **Room.** Click a column's header to sort, tick the values to see, group, hide or move it; drag its edge to resize. "Group" in the toolbar puts rows under headings. Hide the views list, or go full screen.
- **Ready-made views:** per stage (under ① and ②), per team (*Хураамж төлөөгүй*, *Онлайн бүртгэл дуусаагүй*…), and **lists to hand to someone else** (in `shared/presets.ts` `LISTS`):

  | Team | Lists |
  |---|---|
  | D4 | Intake list by round (like the D4 sheet), for the embassy (visa), arriving in Korea in the next 30 days (pick-up), quarterly report |
  | D2 Korea | Contract register (like the MG27 sheet), list for universities by school, documents to send to Korea, quarterly report |
  | D2 Mongolia | List for universities, for the embassy, quarterly report |

  The student's own fields (Latin surname and given name, sex, birth date, passport number) come from the Bitrix24 contact and can be edited in the sheet. Passport numbers only reach teams allowed identity data (`shared/sensitive.ts`).
- **Download** (Excel with a frozen header, filters and green/red answer cells; copy for Google Sheets; CSV): managers, accounting, documents and KT phones. Consultant roles have no Export permission in Bitrix24, so they don't get it here either; change `canExport` in `web/screens/Sheet.tsx` to allow it.
- **Харагдац хадгалах** saves your own view. Managers can share one with their team, and with other teams too (e.g. D4's arrival list for the Seoul team's pick-up service).

**Filling in fields** takes as few clicks as possible: yes/no and short lists are buttons (TOPIK level 1–6, program, intake season), score scales are sliders (IELTS 4.0–9.0), and the intake year and season are pre-filled with the season people are applying for (`defaultIntake()` in `shared/fieldmeta.ts`; pin it with `INTAKE_OVERRIDE`). When the next stage is one click away, the button is right in the list and in the spreadsheet's *Дараагийн алхам* column; click once to arm it and again to move. Click any value in the side panel to change it (Enter or clicking away saves, Esc cancels). Fields named "(ашиглалтаас гарах)" never appear, nor do fields replaced by others (the old KR fee-type list *Төлбөртэй / Үнэгүй / Урамшуулал*; see `isHiddenField` in `shared/fieldmeta.ts`). An orange ◆ marks fields that Bitrix24 requires at some stage of the journey. **Чат нээх** opens the student's open-channel chat in Bitrix24.

**Filters, columns and grouping** open a large field browser: fields grouped by the stage that first requires them (from the Bitrix24 export) or by topic (university choice, language scores, payments, documents…), each group with its own colour. Inside a topic, related fields sit together: each university choice is a numbered card (school, major, admission language), with blocks for language tests, semesters, and the Bitrix24 card sections. Topics and sub-groups are defined in `shared/fieldmeta.ts`.

**Энгийн / Дэлгэрэнгүй** (top right) switches between fewer choices and every option (columns, grouping, empty fields).

## Run it on your computer

With Docker, from the repo root:

```powershell
docker compose up --build backend     # the API, with this dashboard built in: http://localhost:8080/admin
docker compose up --build admin       # also a hot-reload dev server for working on the screens: http://localhost:8082/admin
```

Sign in with `dashboard@example.com` / `demo1234` (seeded by `SEED_DEMO`; password sign-in exists only outside production). Bitrix24 is the made-up demo portal by default (the real pipelines, stages and fields, fake people; nothing reaches Bitrix24, and the three demo app students are linked to open deals with a first chat message). For the real portal set `BITRIX_DEMO=0` and `BITRIX_WEBHOOK_URL=...` in `backend/.env` (never commit that file); in Docker, start the backend with `BITRIX_DEMO=0 docker compose up -d --force-recreate backend`.

Without Docker: run the API (`cd backend && make run`), then from `apps/admin`:

```powershell
npm install
npm run dev          # http://localhost:8082/admin; passes /admin/v1 and /v1 to API_URL (default http://localhost:8080)
npm test             # the shared rules (perms, required fields, triggers), the demo portal export, the path table
npm run typecheck
```

The demo portal's people are in `demo/fake.ts`: one or two consultants and a manager per team, plus accountants, the documents and KT teams and a director (`DEMO_STAFF`). The Go API serves them from `backend/internal/bitrix/demo/portal.json.gz`; after changing `fake.ts` or `shared/`, run `npm run export-rules` (it also writes the rules the API reads, `backend/internal/modules/crm/data/`), and `npm test` fails while either is stale. In Тохиргоо → Өөр хүнээр харах, pick the person under "Хэний нүдээр" and then their team and role.

**Who may change things.** A person's dashboard role and teams decide what they see; their **API access** (Тохиргоо → Ажилтнууд) decides whether they may change anything: viewers only read, consultants and editors can change students. App-admin areas the API hasn't built yet show "not built yet" with the owner's name. The screens write short paths (`/api/record/2/5`); `goPath()` in `web/backend.ts` turns each into its API route, and `test/backend.test.ts` lists them.

**The student card's App tab** lists the documents the student sent from the app (each "Open" gets a link that works for 5 minutes and is logged) and holds the student's app chat: a consultant reads and answers their own students there, the student gets it live or as a push, and the tab shows a red count of unread messages. Who may write follows who may change the record.

## Settings (in the API's `backend/.env`)

| Setting | What for |
|---|---|
| `BITRIX_WEBHOOK_URL` | The inbound webhook, under a dedicated user such as "Eduline Dashboard", with scopes **crm, user, task, lists, imopenlines** (imopenlines finds the student's chat for **Чат нээх**). |
| `BITRIX_WRITE_ENABLED` | Off by default in Docker: robots fire on writes. Must be on where staff really work. |
| `BITRIX_CLIENT_ID`, `BITRIX_CLIENT_SECRET`, `CRM_TOKEN_KEY` | **Sign in with Bitrix24**: a Bitrix24 local application (server-side, API only, scopes crm, user, task, lists) whose handler path is `$PUBLIC_URL/v1/auth/staff/bitrix/callback`. Changes then carry the real person's name in Bitrix24; sign-ins are refreshed every night. |
| `BITRIX_APP_TOKEN` | The outbound webhook's application token. Handler `$PUBLIC_URL/webhooks/bitrix`; events: added/updated/deleted for deals, contacts, smart-process items and timeline comments. Without it, lists still refresh every minute. |
| `CRM_MIRROR` | `1` copies the CRM into our database and keeps it current ([CRM copy](../../docs/ARCHITECTURE.md#crm-copy)). The screens then read the copy instead of Bitrix24, except the Customer Center, which search leaves out too; Health shows it as `mirror`. |
| `STAFF_PASSWORD_LOGIN` | E-mail and password sign-in for staff, outside production only. |
| `ADMIN_WEB_DIR` | Where the built dashboard is; the API's Docker image sets it. Empty: the API doesn't serve the dashboard. |

Add a person in **Тохиргоо → Ажилтнууд** (or `make staff email=… role=…` in `backend/`); their first Bitrix24 sign-in matches them by e-mail.
Any other portal employee who signs in is added as a Viewer with no team. They see a page that tells them to ask an admin to add them to a team (`web/components/NoTeam.tsx`), and admins see a count on **Тохиргоо** and the **Ажилтнууд** tab, with those people listed first (`needsTeam` in `web/staff.ts`). Pick their team, role and API access there; it applies on their next click of **Дахин шалгах**, without signing in again.

### Check

Open **Тохиргоо → Төлөв** (Health). Every line should have a ✔.

The API routes the dashboard calls, and the shapes it expects for the ones not built yet, are in [`docs/app-backend-api.md`](./docs/app-backend-api.md). Types the API contract already describes come from `@eduline/api` (`packages/api`, generated from `backend/api/openapi.yaml`); `tsconfig.json`, `vite.config.ts` and `vitest.config.ts` point that name at `../../packages/api/src/types.ts`. Only the types are used, so this app stays out of the root npm workspace (its own `package-lock.json`). When a route gets a schema in `openapi.yaml`, run `npm run api:generate` at the repo root and switch its type in `shared/appapi.ts` to the generated one.

## Testing each team's view

**Тохиргоо → Өөр хүнээр харах** (View as): pick a team and role (and optionally a Bitrix24 user, so *My work* looks like theirs). An orange bar shows whose view you're in; **Өөрийнхөө харагдац руу буцах** returns to yours. Only admins can do this; changes you make while viewing as someone are logged under your name, with the view noted.

## Test students

**Тохиргоо → Туршилтын сурагч**: pick a pipeline and create a test student. It gets a `[ТЕСТ]` contact and deal, so robots run for real; robot e-mails go to the address you enter (yours by default). On a test record, **🧪 Туршилтын утгаар бөглөх** fills the fields the next stage requires with dummy values (the first option of lists, today's date, "ТЕСТ"), so you can click through a whole pipeline quickly. Files and CRM links still need filling in Bitrix24.

**Бүх туршилтын өгөгдлийг устгах** removes every test deal, its contact, and the smart-process items robots made under it. It only touches records created from this screen. Documents or e-mails robots already produced are not undone.

## How it fits together

```
browser ──► Go API (backend/) ──► /admin           this web app (web/, built by Vite into dist/)
                               ├─ /admin/v1/crm/*  checks role and team → Bitrix24 REST (rate-limited, cached)
                               ├─ /admin/v1/*      the app's data (app accounts, posts, chat…) in Postgres
                               └─ Postgres: staff, views, activity log, people's Bitrix24 sign-ins
Bitrix24 ──outbound webhook──► /webhooks/bitrix  (refreshes caches)
```

| Folder | What's there |
|---|---|
| `shared/teams.ts` | **Which team sees which pipelines and stages.** Edit here when teams change. Queue stages follow the 3 Dec 2026 export and its triggers. |
| `shared/process.ts` | Reads the Bitrix24 triggers: what answer moves a student into a stage, and which answers rule a stage out. |
| `shared/perms.ts` | Read/edit rules per role and team. |
| `shared/sensitive.ts` | Sensitive fields (registration number, bank account, school passwords, visa/immigration history) and which teams may see them. |
| `shared/portal.generated.json` | Pipelines, stages, fields, "required from stage" rules and card layouts from the Bitrix24 export. Re-create after big changes: run `npm run import-schema -- path/to/portal-schema.json` with the data dictionary made from a configuration export (stages, fields, card layouts, triggers), or unzip a raw export and run `npm run import-config -- path/to/folder` (also re-reads the "required from stage" rules). Never commit either export: they hold secrets. Stage names, field names and list options are also read live from Bitrix24 every 10 minutes. |
| `demo/fake.ts` | The demo portal's made-up students and staff, exported to the API by `npm run export-rules`. |
| `web/backend.ts`, `web/api.ts` | The API paths, cookie sign-in and refresh, errors. Shapes of app data in `shared/appapi.ts`. |
| `backend/internal/modules/crm` (repo root) | The dashboard's server side: the same rules, read from `backend/internal/modules/crm/data/` (generated from `shared/`). |
| `web/screens/MobileApp.tsx`, `web/components/AppPanel.tsx` | The **Апп** page and the **Апп** tab of a student card. Words in `web/appText.ts`. |
| `web/` | React screens, `web/i18n.tsx` for the three languages. |

## Security notes

- Every API call checks the person's role and team on the server; hiding a button is never the protection.
- Sensitive fields are removed in the API for roles that shouldn't see them; "Never" fields stay out for everyone.
- Secrets live only in `backend/.env` (or the server's environment). Never put a webhook URL in this repo, a chat or an issue.
- People's Bitrix24 tokens are encrypted in Postgres with `CRM_TOKEN_KEY`.
- Writes need the `X-Requested-With: eduline-admin` header and the sign-in cookies are httpOnly, so another site can't act as the person.
- Bitrix24 allows about 2 requests a second for the whole portal; keep `BITRIX_RATE_PER_SEC` at or under that.
- The activity log can't be edited from the app.

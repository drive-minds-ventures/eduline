# Eduline Team (admin dashboard)

Eduline's internal dashboard, in `apps/admin/` of the Eduline repo. It is two things in one web app:

1. **The staff's Bitrix24 interface.** Student information (contacts, deals, smart processes, stages) is read and written in Bitrix24 directly; Bitrix24 keeps all student data and keeps running the robots. The dashboard adds a simpler screen for each team, guidance on the next step, and a log of who did what.
2. **The admin for the student mobile app** (`apps/student`). Everything Bitrix24 can't hold (app accounts, posts, push notifications, the school list, groups and packages, in-app chat) goes through the app's backend (`backend/`, the Go API).

It is its own app: one Cloudflare Worker serves the web app and its API, deploys on its own, and never touches the app's database. It reaches the app only through the backend's API or through Bitrix24.

Live address: **https://edulineteam.cyberiomn.workers.dev**

```
                          ┌──────────── Bitrix24 (student records, robots) ◄──────────┐
                          │                                                           │
 staff ─Cloudflare Access─► apps/admin Worker ──/admin/v1 (service account)──► backend/ Go API ──► Postgres
                          │   worker/bitrix/   student info                         ▲
                          │   worker/appapi/   app accounts, posts, push, chat      │
                          └─ D1 (staff, log)                       students ── apps/student (Expo)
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

**The mobile app (Апп).** Managers and admins get an **Апп** page in the sidebar: *Хэрэглэгчид* (who signed up in the app and whether they are linked to their Bitrix24 card, with **Дахин холбох** when the link failed), *Чат* (every student's in-app chat), *Мэдээ* (news, blog and KT posts: write a draft, then **Нийтлэх**), *Мэдэгдэл* (a push notification to chosen groups, with a confirm step because it can't be taken back), *Сургалт* (for admins and the Сургалт team's managers: the training centre's courses by level, each class's seats, and who is in a class) and, for admins, *Сургууль* (show or hide schools in the app) and *Бүлэг, багц* (the groups and packages students pick when they sign up). Consultants don't get the page: on their own students' cards an **Апп** tab (with a green dot when the student uses the app) shows the app account and the chat, so they answer students where they already work. Parts the backend hasn't built yet show "not built yet" with the owner's name instead of an error; demo mode has a made-up app server so every screen can be tried now. Who may use what is `appAccess()` in `shared/perms.ts`.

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

The sidebar has a page for each phase. Each pipeline is a row of stages with how many students are in each, and the students of the stage you pick are listed below with their next step. Records show the whole journey at the top. Which smart process follows which deal pipeline is in `shared/flows.ts`.

Clicking any student opens a **side panel** without leaving the list: stage progress, a **Next step** block that asks for exactly the fields Bitrix24 requires for the next stage, the card's sections (checkbox sections become tickable checklists), linked smart-process items, and notes that go to the Bitrix24 timeline. **Ctrl K** searches from anywhere.

**Хүснэгт (spreadsheet)** replaces the teams' separate Google Sheets:
- **Three views of the same rows.** *Бүх талбартай* puts everything important about a student in one row, like the old sheets. Without a hand-made column list, it builds its columns from the fields the journey requires. *Товч* shows a few columns. *Нэгтгэл* counts or sums the rows by one or two fields (consultant × outcome, school × intake, month…) for reports; click a number to see the students behind it.
- **Edit like a spreadsheet.** Click a cell and type, or use arrow keys, Enter, Tab, Delete, Ctrl+C / Ctrl+V (paste a column or block from Google Sheets or Excel) and Ctrl+Z. Yes/no and short lists save on the first click. The next-step buttons stay in the right-hand column.
- **Bulk actions.** Tick rows (shift-click for a range) to fill one field for all of them, move them to a stage (rows missing required fields are listed), copy them, or download them.
- **Sections and totals.** Group by any list, person or date field: sections per intake round, per school, per consultant. The bottom row counts "yes" answers and sums amounts.
- **Room.** Resize columns by dragging, sort, filter, hide or move a column from its header menu. Hide the views list, or go full screen.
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

## Run it on your computer (no secrets needed)

With Docker, from the repo root: `docker compose up --build admin`, then open http://localhost:8082. It starts the Go API too and signs in to it as the seeded `dashboard@example.com`; Bitrix24 is the made-up portal. Settings live in the `admin` service of `compose.yaml` (the container doesn't read `.dev.vars`). Without Docker:

From the repo root, `cd apps/admin`, then:

```powershell
npm install
Copy-Item .dev.vars.example .dev.vars      # macOS/Linux: cp .dev.vars.example .dev.vars
npm run db:migrate:local      # run again after updating: new tables and columns are added in numbered files
npm run dev                                # open http://localhost:8082
```

`.dev.vars` has `DEMO=1`, which swaps Bitrix24 for a made-up portal and the app backend for a made-up app server (`worker/appapi/fake.ts`, whose app users are the demo students), with demo students (the real pipelines, stages and fields, fake people). Nothing touches the real Bitrix24. The demo has one or two consultants and a manager per team, plus accountants, the documents and KT teams and a director (`DEMO_STAFF` in `worker/bitrix/fake.ts`); everyone sees at least 5 students in each ready-made view and list, which `test/demo.test.ts` checks. In Тохиргоо → Өөр хүнээр харах, pick the person under "Хэний нүдээр" and then their team and role. To try the real portal locally, remove `DEMO=1` and add `BITRIX_WEBHOOK_URL=...` to `.dev.vars` (never commit that file). To try your local app backend (`cd backend && make run`), add the `APP_API_*` lines from `.dev.vars.example`; they work with or without `DEMO=1`. The Go API has the same demo portal (`BITRIX_DEMO=1` in `backend/.env`, refused in production); its copy of the students is `backend/internal/bitrix/demo/portal.json.gz`, which `npm run export-rules` regenerates and `npm test` checks after you change `fake.ts`.

```powershell
npm test            # permissions, required fields, stage moves, view-as, test students, events, the app connector
npm run typecheck
```

## On the Go API (the next home)

The dashboard is moving off Cloudflare into the Go API (`backend/`). The same web app builds two ways (`web/backend.ts`):

| | Worker (today) | Go API |
|---|---|---|
| Serves the app | the Worker, at `/` | the Go API, at `/admin` (`ADMIN_WEB_DIR`; the API's Docker image builds it in) |
| The app calls | `/api/*` | `/admin/v1/crm/*` for Bitrix24, the real `/admin/v1/*` routes for the app admin |
| Sign-in | Cloudflare Access | Bitrix24 (httpOnly cookies); e-mail and password outside production |
| App admin as | one service account, with the person in `X-Eduline-Actor` | the person who signed in |
| Run it | `npm run dev` | `npm run dev:go` with the API on :8080 (`API_URL` to change), or `docker compose up --build backend` → http://localhost:8080/admin |
| Build it | `npm run build` → `dist` | `npm run build:go` → `dist-go` |

The screens still call the Worker's `/api/...` paths; `goPath()` maps each to its Go route (`test/backend.test.ts` lists them). On the Go API, a person's dashboard role and teams decide what they see, and their **API access** (Тохиргоо → Ажилтнууд) decides whether they may change anything: viewers only read; consultants and editors can change students. App-admin areas the API hasn't built yet (the managers' chat inbox, announcements, group and package editing, the training centre's rosters) show "not built yet", as they do through the Worker. The student card's App tab lists the documents the student sent from the app (each "Open" gets a link that works for 5 minutes and is logged) and holds the student's app chat: a consultant reads and answers their own students there, the student gets it live or as a push, and the tab shows a red count of unread messages. Who may write follows who may change the record. On the demo portal (`BITRIX_DEMO=1` with `SEED_DEMO`), the three demo app students are linked to open deals (Сургалт, D4, D2 Mongolia) and have written a first message.

## Put it online (one-time setup)

Run these from `apps/admin`. Steps 1–2 create the database and cache, 3 locks the site, 4–6 connect Bitrix24, 7 connects the app backend.

**Automatic deploys** (Cloudflare Workers Builds): the Worker used to build from the `edulineteam` repo. Point it at this repo instead: Cloudflare dashboard → Workers & Pages → edulineteam → Settings → Build → connect the Eduline repo, **Root directory `apps/admin`**, build command `npm run build`, deploy command `npx wrangler deploy`. Add a build watch path of `apps/admin/*` so changes to the student app or the Go API don't redeploy the dashboard.

### 1. Database and cache

```powershell
npx wrangler login
npx wrangler d1 create edulineteam          # copy database_id into wrangler.jsonc
npx wrangler kv namespace create CACHE      # copy id into wrangler.jsonc
npm run db:migrate                          # creates the tables in the online database
```

In `wrangler.jsonc`, also set `OWNER_EMAILS` to your e-mail (comma-separate several). Owners are always admins, even before the staff list exists.

### 2. First deploy

```powershell
npm run deploy
```

Until step 3 is done, the site answers every request with "Cloudflare Access is not set up", so nothing is exposed.

While `wrangler.jsonc` has `"DEMO": "1"`, the live site runs on the made-up demo portal and never calls the real Bitrix24, whatever secrets are set. Steps 4 to 6 can wait until you remove that line to go live.

### 3. Cloudflare Access (sign-in)

1. Cloudflare dashboard → **Workers & Pages → edulineteam → Settings → Domains & Routes**. On the `workers.dev` row, turn on **Cloudflare Access**. This creates an Access application for the whole address.
2. Open that application in **Zero Trust → Access → Applications**. Under **Policies**, allow the staff e-mails, for example "Emails ending in" your company domain, or a list of addresses. Login methods: one-time PIN by e-mail works out of the box; add Google under **Settings → Authentication** if you want it.
3. Copy the application's **Application Audience (AUD) tag** and your **team domain** (`<team>.cloudflareaccess.com`) into `wrangler.jsonc` → `ACCESS_AUD` and `ACCESS_TEAM_DOMAIN`, then `npm run deploy` again.
4. Bitrix24 must be able to reach `/events` without signing in. Add a second Access application of type **Self-hosted** for `edulineteam.cyberiomn.workers.dev` with path `/events`, and give it one policy with action **Bypass** for **Everyone**. The Worker checks Bitrix24's own token on that path instead.

Menu names in the Cloudflare dashboard move around; if one isn't where this says, search the dashboard for "Access" or "Audience".

### 4. Inbound webhook (reads and fallback writes)

In Bitrix24, create the inbound webhook under a dedicated user such as "Eduline Dashboard", with scopes **crm, user, task, lists, imopenlines** (imopenlines finds the student's chat for the **Чат нээх** button; without it the button only appears when the contact has an open-channel link). Then:

```powershell
npx wrangler secret put BITRIX_WEBHOOK_URL     # paste https://eduline.bitrix24.com/rest/<user>/<key>/
```

### 5. Each person connects their Bitrix24 account (OAuth)

So that changes show the real person's name in Bitrix24:

1. Bitrix24 → **Developer resources → Other → Local application**. Choose a server-side application that uses the API only (no interface inside Bitrix24).
2. Handler path: `https://edulineteam.cyberiomn.workers.dev/auth/bitrix/callback`. Scopes: **crm, user, task, lists**. Save; Bitrix24 shows the **Application ID** and **Application key**.
3. Store them, plus an encryption key for people's tokens:

```powershell
npx wrangler secret put BITRIX_CLIENT_ID        # Application ID (client_id)
npx wrangler secret put BITRIX_CLIENT_SECRET    # Application key (client_secret)
npm run secret:generate                         # prints a random key; copy it
npx wrangler secret put TOKEN_KEY               # paste that key
```

Everyone then sees a blue "Bitrix24 бүртгэлээ холбоно уу" bar and clicks **Холбох** once. Their Bitrix24 user is linked to their staff entry automatically. Sign-ins are refreshed every night so they don't expire during holidays.

Until someone connects, their changes go through the webhook and the dashboard adds a timeline comment "<name> via dashboard" on stage moves. To require everyone to connect first, set `WRITE_MODE` to `user-required` in `wrangler.jsonc`.

### 6. Outbound webhook (instant refresh)

Bitrix24 → **Developer resources → Other → Outbound webhook**. Handler: `https://edulineteam.cyberiomn.workers.dev/events`. Events: deal added/updated/deleted, contact updated, and smart-process item added/updated/deleted. Bitrix24 shows an **application token**:

```powershell
npx wrangler secret put EVENTS_TOKEN
```

Without this, lists still refresh every minute.

### 7. The app backend (mobile app admin)

The dashboard signs in to the Go API as one staff account and checks each person's own permissions itself before every call (the activity log records the real person; the person is also sent to the API in `X-Eduline-Actor` headers).

1. Create the account in the API and make it an app admin (once per environment):

```bash
curl -X POST https://<api-address>/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"email":"dashboard@eduline.mn","password":"<a long random password>"}'
# on the API's server:  eduline grant-staff dashboard@eduline.mn admin
```

2. In `wrangler.jsonc` → `vars`, set `APP_API_URL` (the API's address, e.g. `https://api.eduline.mn`) and `APP_API_EMAIL`. Then store the password:

```powershell
npx wrangler secret put APP_API_PASSWORD
```

The Worker calls the API server-to-server, so the API's `CORS_ORIGINS` doesn't need the dashboard's address. While `DEMO` is `"1"` and `APP_API_URL` is empty, the made-up app server is used.

The API routes the dashboard calls, and the shapes it expects for the ones not built yet, are in [`docs/app-backend-api.md`](./docs/app-backend-api.md).

**Shared API types.** Types the API contract already describes (`StaffMe`, `TrainingCourse`, `TrainingClass`…) come from `@eduline/api` (`packages/api`, generated from `backend/api/openapi.yaml`); `tsconfig.json`, `vite.config.ts` and `vitest.config.ts` point that name at `../../packages/api/src/types.ts`. Only the types are used, so nothing from the package is bundled and this app stays out of the root npm workspace (its own `package-lock.json`, its own Cloudflare build). The package's fetch client isn't used here on purpose: it keeps one refresh token per browser or phone, and refresh tokens are single-use, so several Worker instances sharing one would sign each other out. `worker/appapi/client.ts` signs in its own way instead. When a route the dashboard uses gets a schema in `openapi.yaml`, run `npm run api:generate` at the repo root and switch its type in `shared/appapi.ts` to the generated one.

### Check

Open **Тохиргоо → Төлөв** (Health). Every line should have a ✔ (`app_api` shows whether the app backend answers and whether the dashboard's account is an app admin).

## Testing each team's view

**Тохиргоо → Өөр хүнээр харах** (View as): pick a team and role (and optionally a Bitrix24 user, so *My work* looks like theirs). An orange bar shows whose view you're in; **Өөрийнхөө харагдац руу буцах** returns to yours. Only admins can do this; changes you make while viewing as someone are logged under your name, with the view noted.

## Test students

**Тохиргоо → Туршилтын сурагч**: pick a pipeline and create a test student. It gets a `[ТЕСТ]` contact and deal, so robots run for real; robot e-mails go to the address you enter (yours by default). On a test record, **🧪 Туршилтын утгаар бөглөх** fills the fields the next stage requires with dummy values (the first option of lists, today's date, "ТЕСТ"), so you can click through a whole pipeline quickly. Files and CRM links still need filling in Bitrix24.

**Бүх туршилтын өгөгдлийг устгах** removes every test deal, its contact, and the smart-process items robots made under it. It only touches records created from this screen. Documents or e-mails robots already produced are not undone.

## How it fits together

```
browser ──Cloudflare Access──► Worker (worker/index.ts)
                                 ├─ web app (web/, built by Vite, served as static files)
                                 ├─ API /api/*  → checks role → Bitrix gateway → Bitrix24 REST
                                 ├─ D1: staff, activity log, people's Bitrix24 sign-ins, test students
                                 └─ KV: cached pipelines/fields, short list cache
Bitrix24 ──outbound webhook──► /events  (refreshes caches)
```

| Folder | What's there |
|---|---|
| `shared/teams.ts` | **Which team sees which pipelines and stages.** Edit here when teams change. Queue stages follow the 3 Dec 2026 export and its triggers. |
| `shared/process.ts` | Reads the Bitrix24 triggers: what answer moves a student into a stage, and which answers rule a stage out. |
| `shared/perms.ts` | Read/edit rules per role and team. |
| `shared/sensitive.ts` | Sensitive fields (registration number, bank account, school passwords, visa/immigration history) and which teams may see them. |
| `shared/portal.generated.json` | Pipelines, stages, fields, "required from stage" rules and card layouts from the Bitrix24 export. Re-create after big changes: run `npm run import-schema -- path/to/portal-schema.json` with the data dictionary made from a configuration export (stages, fields, card layouts, triggers), or unzip a raw export and run `npm run import-config -- path/to/folder` (also re-reads the "required from stage" rules). Never commit either export: they hold secrets. Stage names, field names and list options are also read live from Bitrix24 every 10 minutes. |
| `worker/` | API routes, sign-in, Bitrix24 gateway (one queue for everyone, under the portal's rate limit), OAuth, the fake portal used in demo mode and tests. |
| `worker/bitrix/` | **Bitrix24 connector**: student information. `client.ts` (calls, batches), `gateway.ts` (rate limit), `oauth.ts` (each person's sign-in), `fake.ts` (demo portal). |
| `worker/appapi/` | **App backend connector**: everything else. `client.ts` (service sign-in, calls, errors), `fake.ts` (demo app server). Routes in `worker/routes/app.ts` under `/api/app/*`; shapes in `shared/appapi.ts`. |
| `web/screens/MobileApp.tsx`, `web/components/AppPanel.tsx` | The **Апп** page and the **Апп** tab of a student card. Words in `web/appText.ts`. |
| `web/` | React screens, `web/i18n.tsx` for the three languages. |
| `migrations/` | D1 tables. Add a new numbered file for changes; never edit an applied one. |

## Security notes

- Every API call checks the person's role and team on the server; hiding a button is never the protection.
- Sensitive fields are removed before data leaves the Worker for roles that shouldn't see them.
- Secrets live only in `wrangler secret`. Never put a webhook URL in this repo, a chat or an issue. The webhook shared earlier during setup should be rotated.
- People's Bitrix24 tokens are encrypted in D1 with `TOKEN_KEY`.
- The browser never talks to the app backend. The Worker holds its one service account (`APP_API_PASSWORD` secret), checks the person's role (`appAccess`) or their right to the Bitrix24 record first, and logs every change under the person's name.
- Bitrix24 allows about 2 requests a second for the whole portal. The dashboard's gateway and the Go API (`BITRIX_RATE_PER_SEC`) each queue their own calls, so together they can go over it at busy times; keep the API's rate at 1 if both run against the live portal.
- The activity log can't be edited from the app.

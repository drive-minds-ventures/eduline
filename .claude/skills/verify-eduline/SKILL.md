---
name: verify-eduline
description: Drive Eduline the way a user does to prove a change works. Starts a private copy of this checkout's Go API (:8090, its own database, the made-up Bitrix24 demo portal) and the student app on Expo web (:8083), optionally the staff dashboard (:8084), next to the developer's own Docker stack. Use it to check a backend or student-app change end to end, to reproduce a bug, or to get screenshots and API evidence for a PR.
---

# Verify Eduline

Eduline has three surfaces: the **student app** (Expo; verified on web in Chrome), the **Go API** (`/v1`, `/admin/v1`)
and the **staff dashboard** (React, `/admin`). This skill starts all of them from the current checkout, on ports and
a database of their own, so it never shares the developer's running stack (Docker API :8080, Expo :8081, dashboard
:8082) and never reaches the live Bitrix24 portal.

All commands go through one helper, run from the repo root:

```bash
V=.claude/skills/verify-eduline/bin/eduline-verify
$V help
```

## Launch

```bash
$V up            # API :8090 + student web :8083   (~20 s; first Expo bundle included)
$V up --admin    # also the dashboard dev server on :8084/admin/
$V up --no-web   # API only, for API-level checks
$V up --robots   # also our own copies of Bitrix24's robots (add to any of the above)
```

Needs Docker, Node, Python 3.8+, `npm install` at the repo root (student app) and in `apps/admin` (dashboard, its
own lockfile). Without Go the API is built in Docker. On Windows run it from Git Bash: ports are read with `netstat`
and `down` ends each Windows process tree it started (`taskkill /T`); elsewhere it needs `lsof`.

What `up` does:

1. Refuses if a port it needs is already taken (it never drives an instance it did not start), or if a run is still up.
2. Uses the repo's Postgres container (`compose.yaml` service `db`), starting it only if it is down (in a git worktree it reuses an already-running Postgres container on `:5432` without stopping it on `down`), and creates
   `eduline_verify_<run>`.
3. Builds the API from the checkout **as it is**, uncommitted changes included, and starts it with
   `MIGRATE_ON_START=true SEED_DEMO=true BITRIX_DEMO=1 CRM_MIRROR=1`. It never reads `backend/.env`, which holds the live webhook.
   Pushes and e-mails go to the API log (`PUSH_DRIVER=log`, `MAIL_DRIVER=log`).
4. Uses the Docker SeaweedFS on :9000 (bucket `eduline-verify`) for uploads when it runs; otherwise uploads answer
   503 and `doctor` shows `S3 off` (`docker compose up -d s3` fixes it).
5. With `--robots`, sets `CRM_MIRROR=1`, `CRM_RULES=all`, `CRM_EMAILS=all` and `CRM_OWN_IDS=all`: our copy of the
   CRM is on, changes save there first, and each pipeline's robots can be switched on. Without it none of them run.
6. Starts Expo web with `EXPO_PUBLIC_API_URL=http://localhost:8090` and builds the bundle once.

Ready means `up` ends with `doctor: ok`: migrations ran, the demo seed is in, and a seeded student can sign in.

## Doctor

```bash
$V doctor
```

Read-only. It checks that the ports are held by **this run's** processes, `/readyz` answers, `test.higher@example.com`
signs in and `/v1/me` answers, and the web and dashboard servers answer. `build: STALE` means the code changed after
`up` (`.claude/` and `screenshots/` excepted): run `down` and `up` again before you trust a result. Run `doctor` first
whenever something looks off.

## Drive

**Accounts** (password `demo1234`, from `eduline seed-demo`, linked to the demo portal):

| Who | E-mail |
|---|---|
| Student at journey step N (2–5; 6 = after the contract), each linked to a demo student at that stage | `test.<academy\|language\|university-mn\|university-kr>.<N>@example.com` |
| Main demo students | `test.academy@`, `test.language@`, `test.higher@example.com` |
| Guardian / under-18 student | `test.guardian@example.com`, `test.minor@example.com` |
| Staff (dashboard, admin role) | `dashboard@example.com` |
| Staff (consultant, `surgalt` team) | `test.teacher@example.com` |
| Staff (manager, `surgalt` team) | `test.manager@example.com` |

Signing is once per account: after the contract recipe, `test.minor@` stays signed until a fresh `up`.

**Student app in Chrome** (Claude in Chrome tools): open `http://localhost:8083/login`. The first visit to each route
can show a blank page or `Bundling... <route file>` for up to about 15 s: wait, then read the page. Sign in with the test-profile picker: pick the
tab named `<N>-р алхам` in the tablist `Аяллын алхам`, then the button
`<profile label>, <N>-р алхам: тест профайлаар нэвтрэх` (the tab `Гэрээний дараа` is the accounts past the contract,
`test.<slug>.6@example.com`: `GET /v1/applications` shows the linked demo student's items, `[ТЕСТ] <slug>.6` in the dashboard) (labels: `Сургалтын төв`, `Хэлний бэлтгэл`,
`Үндсэн анги · Монголоос`, `Үндсэн анги · Солонгосоос`). Or fill `Имэйл` and `Нууц үг` and press `Нэвтрэх`.
Find elements by their accessible names (`find`, `read_page`). `document.body.innerText` via `javascript_tool` is a
quick way to read a screen's text. After signing in you can navigate straight to a route, such as `/documents`.

**API:**

```bash
$V api GET /v1/documents --as test.university-mn.3@example.com --save box   # prints body, status on stderr
$V api PUT /v1/me/form '{"...": "..."}' --as test.university-mn.3@example.com
$V api GET /v1/groups --as none                                               # no token
$V api GET /admin/v1/calendar/events --staff dashboard@example.com            # dashboard cookie session
$V upload app:passport ./passport.pdf --as test.university-mn.3@example.com --save upload
$V token test.higher@example.com                                              # raw access token for curl
```

`move ET ID STAGE [JSON]` makes one stage move as staff and sends the event Bitrix24 would; `walk <programme>|all` drives a
student from the contract through every stage (`features/staff/after-contract.md`).
`robots switch|enter|sweep|show|stages` runs what a stage does by itself: e-mails, to-dos, moves, copies
(`features/staff/robots.md`). After a change to `robots_*.go` or the engine, run `$V robots stages all`.
`upload` runs the app's three upload steps (start, PUT to storage, complete) and prints the line as
`GET /v1/documents` then shows it. **Database:** `$V psql -c "select ..."` (this run's database only).
**Logs:** `$V logs api|web|admin [lines]`. The routes are in `backend/api/openapi.yaml`.

The feature map in [`features/README.md`](features/README.md) has the recipe for each feature. Read it before you drive.

## Evidence

Everything goes in `$($V evidence)` (`~/.cache/eduline-verify/<run>/evidence/`): `--save` writes
`<name>.http.txt` (request, status, body), the logs are in `logs/`, and you copy screenshots there (Chrome's
`save_to_disk` path → `cp` into the folder). Proof standards:

- Take the user's path: the app's screens, or the same routes the app calls. Never write a result straight into the
  database to make a screen show it.
- Capture the action and the state after it: a screenshot or text of the screen before and after, plus the API's
  answer.
- Use a phone viewport (`390×844` at 2× DPR, `mobile: true`) for student-app (`:8083`) screenshots so they keep a phone
  aspect ratio; use a desktop viewport (`1440×900`) for staff-dashboard (`:8084/admin/`) screenshots.
- Check side effects with a second, read-only view: `GET` the record again, or `$V psql`.
- Bitrix24 here is the demo portal (`BITRIX_DEMO=1`): writes land in memory and reset when the API restarts. A proof
  here says nothing about the live portal's robots. Never test against the live portal from this skill.

## Cleanup

```bash
$V down
```

It kills only the process groups this run started, drops this run's database, and stops Postgres only if this run
started it and the Docker backend isn't using it. It keeps `~/.cache/eduline-verify/<run>/evidence/`. Run it after
every attempt, failed ones too. The files in the `eduline-verify` S3 bucket stay (they are tiny and under ids from
the dropped database). The machine has 8 GB RAM, so don't leave a run up.

## Helpers

`bin/eduline-verify` is the only helper to call (`bin/journey.py` is its `move` and `walk`, `bin/robots.py` its `robots`). `eduline-verify help` lists its commands. Ports can be moved with
`EDULINE_VERIFY_API_PORT`, `EDULINE_VERIFY_WEB_PORT` and `EDULINE_VERIFY_ADMIN_PORT`, and the run folder with
`EDULINE_VERIFY_DIR`.

# Eduline — agent & developer guide

Student journey app for Mongolian students heading to Korea. Read this first, then the guide for the part you touch.

| Folder | What | Read |
|---|---|---|
| `apps/student/` | Student app: Expo (iOS, Android) | `apps/student/AGENTS.md` |
| `apps/admin/` | Staff dashboard: React, served by the Go API at `/admin` (no server of its own). The staff's Bitrix24 interface and the student app's admin. Uses only the types from `packages/api` | `apps/admin/README.md`, then `apps/admin/docs/app-backend-api.md` |
| `apps/landing-page/` | The app's landing page (app.eduline.mn): static HTML, Mongolian with an English switch, served at app.eduline.mn (also the privacy, terms and support pages the stores link to) | `apps/landing-page/README.md` |
| `packages/api/` | Typed API client for both apps, generated from `backend/api/openapi.yaml` | `packages/api/README.md` |
| `backend/` | Go API, Postgres migrations, Bitrix24 integration | `docs/ARCHITECTURE.md` |

## Bitrix24 — the contract

**Before reading or writing anything in Bitrix24 (fields, stages, pipelines, smart processes, robots), look it up in `docs/bitrix-architecture/`.** Don't guess field codes or stage IDs, and don't invent them from memory.

| File | Use it for |
|---|---|
| `bitrix24-dev-dictionary.md` | Start here. How the portal is wired: REST rules (§2), the student journey (§3), pipelines and stages (§4), smart processes (§5), fields by entity (§6), automation (§7), gotchas (§9) |
| `fields.csv` | One row per custom field: REST name, `crm.item` camelCase name, type, list id, and which robots/triggers touch it |
| `enum-options.csv` | List options: numeric `option_id` for REST writes, `xml_id` for robot conditions |
| `stages.csv` | Every stage ID with its name and semantics (process / success / failure) |
| `automation-robots.csv` | Every robot step per stage: what it writes, its conditions, its targets. Check this before writing a field or moving a stage — robots fire on it |
| `portal-schema.json` | The whole model in one machine-readable file (generate constants/tests from it) |

`docs/USER_FLOWS.md` says who does what at each stage, what the student sees, and the known gaps. Update it when a
stage, a step's wording or a key date changes.

`apps/admin/web/guide/` is the staff's own guide, in Mongolian, one short part per team; the dashboard shows it under
Тусламж (the general part, then the person's team). Update the team's part when you change what that team does in the
dashboard or what the student sees after a staff action.

`docs/BITRIX24_FIELDS.md` is the older (24 Nov) student-app view of the same portal: which fields the app may **Show / Collect**, and which are **Staff** or **Never**. The `bitrix-architecture` files say what exists; `BITRIX24_FIELDS.md` says what the app may expose. Where they disagree on facts (codes, stages), `bitrix-architecture` is newer.

Rules that follow from it:

- Only server code talks to Bitrix24: the Go API (`backend/internal/bitrix`). Neither app holds a webhook URL; the dashboard reaches Bitrix24 through the API's `/admin/v1/crm` routes.
- The dashboard gets student information from Bitrix24 (through `/admin/v1/crm`) and everything else (app accounts, posts, push, chat, schools, groups) from the Go API's other `/admin/v1` routes, as the person who signed in. Nothing of it runs on Cloudflare any more.
- Every Bitrix record leaving the Go API for the student app goes through `bitrix.Filter` (the allowlist in `backend/internal/bitrix/fields.go`). Add a field there only after checking it in `fields.csv` and its App use in `BITRIX24_FIELDS.md`. The dashboard's routes (`/admin/v1/crm`, `backend/internal/modules/crm`) instead hide fields per person: sensitive groups by team and role, the same rules as `apps/admin/shared/perms.ts` (generated with `npm run export-rules` in `apps/admin`; `rules_test.go` checks Go and TypeScript agree). `Never` fields stay out for everyone.
- Passport, ARC card and bank scans and school logins never go to Bitrix24 (contract, Annex 3). A file field sends
  its files there only if it is in `FILES_TO_BITRIX` (`apps/admin/shared/sensitive.ts`); a new file field keeps them
  here until it is added. The code is `backend/internal/modules/crm/kept.go`.
- Never move a stage from the student app. Set a field and let staff or a robot move it. (Staff move stages in the dashboard, which checks the Bitrix24 triggers first: `apps/admin/shared/process.ts`.)
- Test records in the live portal are named `test <your name>`; tell the team their IDs so staff can delete them.
- `docs/bitrix-exports/` is the raw, unzipped configuration export behind these files. It is gitignored because it
  holds live webhook keys and tokens, so it may be missing on your machine (ask the team for it). Never commit it,
  and never paste its URLs or keys into code, docs, logs or PRs; the files in `bitrix-architecture` have them masked
  as `***`. It is portal configuration only: no students, deals or contacts.
- Start with `bitrix-architecture`. Open the raw export only for what the CSVs leave out, mainly a robot's full
  condition (operator and value) or text: `BIZPROC_MAIN/*.json` (robots; find the file by its `ID`, which is
  `template_id` in `automation-robots.csv`, not by its file name) and `BIZPROC_CRM_TRIGGER/*.json` (triggers).
- When the portal changes, replace `docs/bitrix-exports/` with a fresh export, run
  `python3 -I docs/bitrix-architecture/tools/refresh_from_export.py docs/bitrix-exports`, and update the "Built" date
  at the top of the dictionary.

## Old app versions — a new server must keep working with them

The dashboard is served by the API, so the two always deploy together. The phone app does not: a build goes through
store review, then each student updates when they want, and many don't. The server serves several app builds at
once, for months. We can roll the server back in minutes, but not an app that is already on a phone. A student who
hasn't updated must still be able to sign in, see their journey and upload documents.

This applies to the student app's routes: `/v1` without `/v1/auth/staff`. `/admin/v1` is free to change.

| Safe | Breaking |
|---|---|
| A new route | Removing or renaming a route, a field or an enum value the app sends |
| A new response field | Changing a field's type or what it means |
| A new optional input | Making an input required, or refusing a value that was accepted |
| A new value in a response enum (the app must show unknown values, see below) | Changing sign-in: the token format, the refresh rules, the error codes the app reads |

- **A breaking change becomes a new field or a new route.** The old one keeps working. To retire it: mark it
  `deprecated: true` in `openapi.yaml`, wait until no supported build uses it, then remove it.
- **CI checks this.** `npm run api:compat` (`backend/api/compat/check.sh`, oasdiff) compares `openapi.yaml` with the
  base branch and with the contract of every supported app build in `backend/api/released/`. It can only see what
  the contract describes, so give every student route a response schema.
- **An intended break needs Temuulen's yes** and a line in `backend/api/compat/approved-breaks.txt` saying why.
- **The server ignores request fields it does not know on the app's routes**, so after a rollback a newer build
  still works (`httpx.Decode`; the dashboard's `/admin` routes still answer 400). Don't add
  `DisallowUnknownFields` or `additionalProperties: false` to a `/v1` request (the one exception is
  `POST /v1/me/diagnostics`, `httpx.DecodeStrict`).
- **`backend/internal/server/oldbuild_test.go` replays the launch build's requests** (sign-in, profile, journey,
  document box, upload, token refresh) and checks the fields that build reads. When it fails, the change breaks a
  build on phones: don't edit the test to pass. Add a new build's requests when it goes to the stores.
- **The app shows values it does not know.** A status, kind or stage the server adds later must not crash an older
  build: read label tables with `metaFor(table, value, fallback)` (`apps/student/src/lib/known.ts`), never
  `table[value].label`. A screen that crashes anyway shows "try again" instead of going blank
  (`features/appUpdate/ScreenError`, exported as `ErrorBoundary` by each tab and the main screens; add it to a new
  one). New Bitrix24 stages are safe because their names and order come from the server
  (`/v1/application-status`); keep it that way.
- **The app says which build it is** on every request (`X-App-Version`, `X-App-Platform`; `platform/appversion`).
  The server can tell a build that is too old to update (426 `update_required`, a full-screen notice in the app)
  and one that is not the newest that an update exists. The settings and how to raise a minimum are in
  `deploy/prod/README.md`, "App versions". A request without a version is never refused.
- **Database migrations add first and remove in a later release**, so the previous server still starts on the new
  database and a rollback stays possible.
- **Deploy the server first, then the app.** Never send a build to the stores that needs a route production doesn't
  have yet. The release order, the smoke check after a deploy and how to go back are in
  `deploy/prod/README.md`, "Every deploy"; over-the-air updates are in `apps/student/AGENTS.md`.
- **When a build goes to the stores**, copy the contract to `backend/api/released/<version>.yaml`
  (`backend/api/released/README.md`). A build is supported for one month after a newer one is in the stores.

## Running it

The JS side is an npm workspace: run `npm install` once at the repo root (not inside `apps/student`). Add
packages with `npx expo install <pkg>` from `apps/student` (Expo) or `npm install <pkg> -w <workspace>`.
When an API response or request changes, update `backend/api/openapi.yaml` in the same PR and run
`npm run api:generate`; apps import types from `@eduline/api`, not hand-written copies.

See the README: A = everything in Docker, B = student app on a phone, C = API on your machine; the admin app's
own README covers it. Use the `make` targets in
`backend/` (they load `backend/.env`); plain `go run ./cmd/eduline …` doesn't.

## Tests

- `backend/internal/server/access_test.go` checks every route of the API: it needs a token (unless it is
  in `publicRoutes`), `/admin/v1` is staff only, viewers only read, and one student can't reach another's data.
  When it fails on a route you added, guard the route (`auth.RequireStaff` / `auth.RequireKind`); don't add
  the route to a list in the test unless the rule itself changes, and say so in the PR.
- New backend tests start from `testutil.Open(t)` (`backend/internal/testutil`): the real router on a real
  Postgres, plus `SeedStudent`, `SeedStaff`, `SeedGuardian`, `Token` and `Do`.

## Backend rules the linters and tests enforce

- `make lint` (golangci-lint, `backend/.golangci.yml`) must pass. Don't silence a finding without a reason:
  `//nolint:<linter> // why`. Don't read `r.RemoteAddr` or forwarding headers: use `httpx.IP(r)`.
- An audit row (`audit.Log`) goes in the same transaction as the change it records, and its error is returned.
- Don't ignore a request body's decode error: invalid JSON is a 400.
- Jobs (`platform/jobs`) are delivered at least once: handlers must be safe to run twice.
- Every route is in `backend/api/openapi.yaml` and nothing else is (`internal/server/openapi_test.go`); the
  contract must pass `npm run api:lint`. OpenAPI 3.1: write `type: [string, 'null']`, not `nullable: true`, and
  quote any description with a comma in `{ … }`.
- Modules get what they need through `New(...)`, not setters.

## Before committing

```bash
(cd backend && make lint && go test ./...)
npm run api:lint                             # from the repo root
npm run api:compat                           # student API still works for older app builds
(cd apps/student && npx tsc --noEmit && npx eslint .)
(cd apps/admin && npm run typecheck && npm test)
npm run api:generate && npm run typecheck   # from the repo root
```

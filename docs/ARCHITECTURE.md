# Eduline architecture

3 Dec 2026. How the app, the API, Postgres and Bitrix24 fit together, and where each module's code goes.

## The short version

```
 Expo app (iOS / Android / web admin)
   │  supabase.auth  → sign-up, login, OTP, password reset (unchanged)
   │  lib/api.ts     → everything else, with the Supabase access token as the bearer token
   ▼
 Go API  (backend/, one binary: serve | worker | migrate)
   ├─ /v1/...         students + guardians
   ├─ /admin/v1/...   staff (role from app.staff_members)
   ├─ /webhooks/bitrix  outbound events → job queue
   ├─ Postgres (schema app.*)  — source of truth for app data + job queue
   ├─ Bitrix24 REST   — CRM source of truth (contacts, deals, SPA); rate-limited, cached, allowlisted
   ├─ S3 storage      — presigned URLs (Supabase Storage / MinIO / R2)
   └─ Expo Push       — APNs + FCM
```

**Decisions**

| Question | Decision | Why |
|---|---|---|
| Server | Go modular monolith (`backend/`) | One deployable, one DB, module packages with owners. Split later only if a module needs it |
| Database | Postgres, schema `app` | Runs on Supabase's Postgres (already paid, managed backups) or any Postgres. No Supabase-only features in the schema |
| Auth | Keep Supabase Auth; the API verifies its JWTs (JWKS) | Login/OTP/reset already work. Roles live in our tables, not in the token. Replacing the provider = replacing `auth.Verifier` |
| Bitrix | Only the API calls it. Writes off by default (`BITRIX_WRITE_ENABLED`) | Robots fire on writes. Field allowlist in `internal/bitrix/fields.go` |
| Background work | Postgres job table (`app.jobs`, SKIP LOCKED) | Retries without Redis. Bitrix events, Bitrix link, push, deletion |
| Push | Expo Push Service | The app is Expo; EAS holds the APNs key and FCM credentials |
| Chat | Postgres + WebSocket, consultant answers in the admin UI | Single instance now; LISTEN/NOTIFY when we run more than one |
| Admin UI | Inside the Expo app at `/admin`, used on web | One codebase, one design system, one API client. Server enforces staff roles |
| API docs | `backend/api/openapi.yaml`, served at `/docs` | Update it in the same PR as the handler |
| Edge functions | Retire after the app switches to `/v1/me/profile` and `/v1/application-status` | Both are ported to Go already |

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
    modules/                   one package per module (below)
frontend/
  src/lib/api.ts               API client
  src/app/admin/               admin dashboard screens (web)
.github/workflows/ci.yml       go vet/test/build + migrations, tsc + eslint
```

## Modules

Each package exposes `Routes(r)` (mounted under `/v1`, signed in) and `AdminRoutes(r)` (under `/admin/v1`, staff). Unbuilt routes answer `501 not_implemented` with the owner's name, so the whole contract is visible today: `make routes`.

| Module | Package | Owner | Built now | Next |
|---|---|---|---|---|
| 0 Platform | `platform/*`, `bitrix`, `server` | Bel + Myangaa | Auth middleware, roles, DB, migrations, jobs, storage, push, Bitrix client + webhook receiver, CI, Docker | Sentry, staging/prod deploy, Bitrix field map from `portal.generated.json` |
| 1 Sign-up & Bitrix match | `accounts` | Myangaa | `GET /me`, `PUT /me/profile`, Bitrix link (port of the edge function), consents, `DELETE /me` | Link only after a package is picked; deletion purge job; access tests |
| 2 Guardians | `guardians` | Murun | Under-18 wall check, guardian read access check, child status | Invites, link CRUD, Bitrix company write |
| 3 Groups & home | `groups` | Bel | `GET /groups` (public) | Admin edit, `/home`, real package names (16 Jan) |
| 5 Journey | `journey` | Bel | `/application-status` (ported), Bitrix event → notification | `/journey` from `app.stage_maps`, per-school `/applications` (SPA), stage-map admin |
| Schools | `schools` | Cyber | Search + filters, detail | Admin editor, media, data import |
| 6 Content | `content` | Murun | Feed + post with group/KT visibility | Admin editor, cover URLs |
| 7 Admin | `staff` + `frontend/src/app/admin` | Cyber | `/admin/v1/me`, presigned uploads, admin shell | Student search/detail, staff CRUD, audit |
| 8 Notifications | `notifications` | Bel | Devices, inbox, `Notify()` send service + push log | Announcements, receipts, app tap routing |
| 9 Training centre | `training` | Tushig | Tables + route placeholders | Scope first |
| 10 Chat | `chat` | Myangaa | Student conversation, messages, WebSocket, offline push | Staff inbox, assignment, attachments |

## Bitrix24 contract

`docs/bitrix-architecture/` is the source for every Bitrix fact the backend uses: field codes and their `crm.item` names (`fields.csv`), list option IDs (`enum-options.csv`), stage IDs and semantics (`stages.csv`), what robots do on each stage (`automation-robots.csv`), and the whole model (`portal-schema.json`). Read `bitrix24-dev-dictionary.md` first. The constants in `internal/bitrix/mapping.go` and the allowlist in `internal/bitrix/fields.go` must match it.

## Rules every module follows

1. **Own record only.** Student handlers never take a student id from the URL; they use `auth.MustFrom(ctx).AccountID`. Guardians go through `guardians.CanRead`. Staff go through `/admin/v1`.
2. **Bitrix data leaves the API only through `bitrix.Filter`** with the right audience. Unknown fields are dropped. `Never` fields are never returned, even to staff.
3. **One way to notify:** `notifications.Notify(...)`. Put the screen to open in `data.route`.
4. **Anything that can fail remotely goes through a job** (`jobs.Enqueue` / `EnqueueTx`), not inline in the request.
5. **Schema changes are migrations** (`make migration name=...`), never edits to an applied file.
6. **Errors** are `httpx.Error` → `{"error":{"code","message"}}`.

## Running it locally

```bash
cd backend
cp .env.example .env
make up          # Postgres + MinIO in Docker
make migrate
make run         # http://localhost:8080/docs
make token id=11111111-1111-4111-8111-111111111111 email=test@example.com   # dev bearer token
go run ./cmd/eduline grant-staff <uuid> <email> admin                       # first staff member
```

For the app against the local API set `EXPO_PUBLIC_API_URL=http://<your-LAN-ip>:8080` in `frontend/.env`, and in `backend/.env` point auth at the Supabase project instead of the dev secret:
`AUTH_JWKS_URL=https://crchhymjwvjdwpjubjtg.supabase.co/auth/v1/.well-known/jwks.json` (if the project still signs with the legacy HS256 secret, set `AUTH_JWT_SECRET` to it instead).

## Moving off the edge functions

1. Deploy the API (staging) on the Supabase Postgres, `migrate up`.
2. Copy `public.students` into `app.accounts` + `app.students` (one SQL script; ids are the same Supabase user ids).
3. Switch `features/account.ts` to `PUT /v1/me/profile` and the status card to `GET /v1/application-status`.
4. Turn on `BITRIX_WRITE_ENABLED` in prod only; register the outbound webhook to `/webhooks/bitrix` with its own application token.
5. Delete `supabase/functions/*`.

## Open questions

- Deploy target for the API (Fly.io / Render / Cloud Run / a VPS). Anything that runs a Docker image works; pick the region closest to Ulaanbaatar.
- Consultant chat: our admin UI (built for) or Bitrix Open Lines (would need a connector).
- Online/offline choice and Choice ↔ Information stage order (Module 3/5).
- School list source and format.

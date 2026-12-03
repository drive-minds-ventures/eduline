# Eduline Admin (staff web app)

The employee side of Eduline: consultants and staff manage students, chat, content, schools and Bitrix24 data
from here. **Web only**, a separate React project. It shares the Go API and the Postgres database with the student
app (`apps/student`); it never talks to the database or Bitrix24 directly.

> This folder is a placeholder. The admin project will be imported here as is. Keep this README (or merge it
> into the project's own) so the contract below stays next to the code.

## Stack (suggested)

Vite + React + TypeScript, built as a single-page app (everything sits behind a login, so no server rendering
is needed). TanStack Query for API data. Any component library: shadcn/ui + Tailwind fits a dashboard well. Use
Eduline's colours and fonts from `apps/student/src/theme/` so both apps look like one product.

## Running it locally

```bash
# 1. The API (from the repo root): Postgres + Go API on http://localhost:8080
docker compose up -d backend

# 2. This app, on port 8082 (the student app uses 8081)
cd apps/admin
npm install
npm run dev -- --port 8082
```

The API allows browser calls from `http://localhost:8081` and `http://localhost:8082` (`CORS_ORIGINS` in
`compose.yaml`). Use another port and you'll have to add it there. The API base URL should come from an env var,
e.g. `VITE_API_URL=http://localhost:8080`.

## The API

- Interactive docs: http://localhost:8080/docs. Contract: `backend/api/openapi.yaml`.
- **Use the shared client, `@eduline/api` (`packages/api`):** login, token refresh, `ApiError`, and types
  generated from the contract (`Profile`, `StaffMe`, …). To use it, add `"apps/admin"` to `workspaces` in the
  root `package.json`, add `"@eduline/api": "*"` to this app's dependencies, and run `npm install` at the repo root.
  The browser storage example is in `packages/api/README.md`.
- Every endpoint: `cd backend && make routes`. Routes not built yet answer **501** with the owner's name, so you
  can build screens against the real URLs now.
- Errors are always `{"error": {"code": "...", "message": "..."}}`.
- All staff endpoints live under **`/admin/v1/...`** and need a staff account. Student endpoints are under `/v1/...`.

### Sign-in

Staff use the same login endpoints as students; what makes an account staff is its role on the server.

| Call | Body | Returns |
|---|---|---|
| `POST /v1/auth/login` | `{email, password}` | `{accessToken, accessExpiresAt, refreshToken, refreshExpiresAt, accountId}` |
| `POST /v1/auth/refresh` | `{refreshToken}` | a new pair. **Single use**: a reused refresh token ends the session |
| `POST /v1/auth/logout` | `{refreshToken}` | 204 |
| `GET /admin/v1/me` | (bearer token) | `{id, email, role}`, or **403** if the account isn't staff |

- Send `Authorization: Bearer <accessToken>` on every call. Access tokens last **15 minutes**: refresh shortly
  before expiry (or on a 401), one refresh at a time.
- After login, call `GET /admin/v1/me`. A 403 means "not staff": show a message and sign out.
- Roles: `admin` (everything, incl. staff management), `consultant` (students, chat, guardians), `editor`
  (content, schools, groups), `viewer` (read-only). The server enforces them; the UI should hide what a role
  can't use.

A Bitrix24 sign-in for staff is planned (staff log in with their Bitrix24 account, and Bitrix changes run as
them). Until then it's email + password.

### Making yourself staff (local)

```bash
curl -X POST localhost:8080/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"email":"you@example.com","password":"yourpass123"}'
docker compose exec backend /eduline grant-staff you@example.com admin
# (API running on the host instead: cd backend && make staff email=you@example.com role=admin)
```

### Staff endpoints (today)

| Area | Endpoints | Owner |
|---|---|---|
| Me, staff, audit | `GET /admin/v1/me` ✅ · `GET/POST /staff` · `PATCH /staff/{accountID}` · `GET /audit` | Cyber |
| Students | `GET /students` · `GET /students/{id}` · `POST /students/{id}/relink` · `GET /students/{id}/guardians` · `PATCH /guardians/{id}` | Cyber, Murun |
| Groups & journey | `GET /groups` ✅ · `PATCH /groups/{groupID}` · `POST /packages` · `PATCH /packages/{packageID}` · `GET/PUT /groups/{groupID}/stage-map` · `GET /bitrix/pipelines/{categoryID}/stages` ✅ (live from Bitrix24) | Bel |
| Schools | `POST /schools` · `PATCH/DELETE /schools/{id}` · `POST /schools/{id}/media` · `DELETE /schools/{id}/media/{mediaID}` | Cyber |
| Content | `GET/POST /posts` · `PATCH/DELETE /posts/{id}` · `POST /posts/{id}/publish` · `POST /posts/import` | Murun |
| Notifications | `GET/POST /announcements` · `GET /notifications/log` | Bel |
| Chat | `GET /chat/conversations` · `GET/POST /chat/conversations/{id}/messages` · `POST /chat/conversations/{id}/assign` · `GET /chat/ws` (WebSocket, token as `?access_token=`) | Myangaa |
| Training centre | `GET/POST /training/courses` · `PATCH /training/courses/{id}` · `POST /training/courses/{id}/classes` · `GET /training/classes/{id}/enrollments` | Tushig |

✅ = working now; the rest answer 501 until built. All paths are under `/admin/v1`. A new endpoint is added in
`backend/internal/modules/<module>/` and documented in `backend/api/openapi.yaml` in the same PR.

## Bitrix24

Staff screens show and change Bitrix24 data **through the API only**. Before building anything that touches
Bitrix (fields, stages, pipelines), look it up in [`docs/bitrix-architecture/`](../../docs/bitrix-architecture)
(start with `bitrix24-dev-dictionary.md`), and see [`AGENTS.md`](../../AGENTS.md) for the rules (never move a
deal stage directly; robots fire on writes).

## Hosting

The build is static files (`npm run build` → `dist/`). Planned: a static site next to the API (e.g. Render static
site or Cloudflare Pages) at an address like `admin.eduline.mn`, with every route rewritten to `/index.html`.
That address then goes into the API's `CORS_ORIGINS`.

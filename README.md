# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`apps/student/`](./apps/student) | Student app: Expo / React Native (iOS & Android) |
| [`apps/admin/`](./apps/admin) | Staff dashboard (Cloudflare Worker + React): the staff's Bitrix24 interface and the student app's admin |
| [`packages/api/`](./packages/api) | Typed API client shared by both apps, generated from the API contract |
| [`backend/`](./backend) | Go API (student + admin), Postgres migrations, Bitrix24 integration, jobs, push, chat — see [`docs/ARCHITECTURE.md`](./docs/ARCHITECTURE.md) |
| [`docs/`](./docs) | Architecture, the Bitrix24 portal contract (`bitrix-architecture/`) and which Bitrix fields the apps may expose (`BITRIX24_FIELDS.md`) |

## Which setup do I need?

| You want to… | Run |
|---|---|
| See the whole thing in a browser | **A.** `docker compose up --build` |
| Work on the app on a phone | **B.** API in Docker + `npx expo start` on your machine |
| Work on the Go API | **C.** Postgres in Docker + `make run` on your machine |
| Work on the student app in a browser only | `docker compose up --build student` with any API from A–C running |
| Work on the admin dashboard | `cd apps/admin && npm install && npm run dev` (demo data, nothing else needed); see [`apps/admin/README.md`](./apps/admin/README.md) |

Everyone needs **Docker Desktop** (running). B needs **Node.js 20+**; C needs **Go 1.27+** (`brew install go`).

## A. Everything in Docker

```bash
docker compose up --build
```

- App (Expo web): http://localhost:8081
- Staff dashboard: http://localhost:8082 (made-up Bitrix24 students, the real API for everything else)
- Staff dashboard on the Go API (replacing the Worker, see below): http://localhost:8080/admin
- API: http://localhost:8080, docs at http://localhost:8080/docs
- Postgres: `localhost:5432`, user / password / database `eduline`

On start the API creates the tables and the [demo accounts](#demo-accounts), so you can log in right away.

```bash
docker compose up --build -d      # run in the background
docker compose logs -f backend    # follow the API log
docker compose down               # stop (add -v to also wipe the database)
```

- App changes reload live (the `apps/student` folder is mounted into the container).
- Added an npm package? `docker compose up --build --renew-anon-volumes student`
- Changed the API contract (`backend/api/openapi.yaml`)? `npm run api:generate` updates the shared types.
- Changed Go code? `docker compose up --build backend`
- Dashboard changes reload live too (`apps/admin` web, worker and shared are mounted). Added an npm package there?
  `docker compose up --build admin`

## B. App on your phone

You also need a free **Expo account** (https://expo.dev/signup) and the **Expo Go** app (App Store / Google Play).

```bash
docker compose up --build -d backend   # API + Postgres (or use C instead)

npm install           # once, at the repo root (npm workspaces: apps/student + packages/*)
cd apps/student
npx expo login        # the SAME Expo account you use in Expo Go
npx expo start
```

Scan the QR code: iPhone → Camera app, Android → Expo Go. The app reloads when code changes. It finds the API
on the computer running `expo start` (port 8080), so keep the phone on the **same Wi-Fi** as your computer.

- Don't start the Docker `student` service at the same time: both use port 8081.
- **iPhone:** Expo Go only opens projects when Expo Go and `npx expo login` use the same Expo account.
- **Images (post covers) on the phone:** put `S3_PUBLIC_ENDPOINT=<your computer's Wi-Fi IP>:9000` in a `.env`
  at the repo root (gitignored) and run `docker compose up -d backend` again. Otherwise image links point at
  `localhost`, which only this computer reaches.
- **Different networks:** `npx expo start --tunnel` tunnels the app but not the API; set `EXPO_PUBLIC_API_URL`
  in `apps/student/.env` to an API address the phone can reach.
- **"Incompatible SDK" in Expo Go:** this project uses Expo SDK 58. Update Expo Go from the store.
- **Something looks stale:** `npx expo start -c` clears the bundler cache.
- **Web on your machine** instead of a phone: `npx expo start --web`.

## C. API on your machine

```bash
cd backend
cp .env.example .env   # works as is for local use
make up                # Postgres in Docker
make migrate           # create the tables
make seed              # the demo accounts
make run               # API on http://localhost:8080
```

`make` reads `backend/.env`; plain `go run` doesn't, so use the `make` targets. Other useful ones:
`make routes` (every endpoint), `make test-docker` (vet + tests against a throwaway database),
`make migration name=add_x` (new SQL migration), `make down` (stop Postgres).

## Settings and secrets

Everything secret lives in `backend/.env` (never committed): the JWT secret, the database URL and the Bitrix24
webhook. The app holds no secrets. Docker (A, B) also reads `backend/.env` when it exists, but uses its own
database and JWT settings.

- **Bitrix24** is optional locally. Set `BITRIX_WEBHOOK_URL` and `BITRIX_APP_TOKEN` in `backend/.env` to read live
  data. Writes (creating contacts and deals) stay off unless `BITRIX_WRITE_ENABLED=true`, because Bitrix robots
  fire on them. Name test records "test <your name>" so staff can delete them. Without a webhook, `BITRIX_DEMO=1`
  runs the API on a made-up portal (the same students as the dashboard's demo mode); it is refused in production.
- **Production** needs its own random `AUTH_JWT_SECRET` (`openssl rand -hex 32`), never the example value.
- **File storage** isn't set up yet, so uploads are off.

## Admin dashboard

The staff dashboard is its own app in [`apps/admin/`](./apps/admin): a Cloudflare Worker that serves a React web
app on http://localhost:8082. It reads and writes student information in **Bitrix24** directly, and everything
Bitrix24 can't hold (app accounts, posts, push notifications, chat, schools, groups) through this repo's **Go API**
(`/admin/v1`). Staff sign in with Cloudflare Access; the Worker calls the API as one service account.

In Docker it needs no setup: `docker compose up --build admin` (with the API) runs it on the made-up Bitrix24 and
signs in to the API as `dashboard@example.com` / `demo1234`, which the API's demo seed creates. On your machine:

```bash
cd apps/admin
cp .dev.vars.example .dev.vars   # DEMO=1: made-up Bitrix24 and a made-up app server
npm install && npm run db:migrate:local && npm run dev
```

To point it at your local API instead of the made-up app server, add the `APP_API_*` lines from `.dev.vars.example`.
With `SEED_DEMO=true` (Docker's default, or `make seed`) the `dashboard@example.com` account already exists with
password `demo1234`; otherwise make one:

```bash
curl -X POST localhost:8080/v1/auth/signup -H 'Content-Type: application/json' \
  -d '{"email":"dashboard@example.com","password":"dashboard-pass-123"}'
cd backend && make staff email=dashboard@example.com role=admin                 # setup C
docker compose exec backend /eduline grant-staff dashboard@example.com admin    # setup A or B
```

Which API routes it uses: [`apps/admin/docs/app-backend-api.md`](./apps/admin/docs/app-backend-api.md).

**Moving to the Go API.** The same web app also runs on the Go API alone, with no Worker: the API serves it at
http://localhost:8080/admin (Docker builds it into the API image), and it calls `/admin/v1` directly as the person
who signed in. Staff sign in with Bitrix24; outside production there is also an e-mail and password form
(`dashboard@example.com` / `demo1234` with the demo seed). For made-up students set `BITRIX_DEMO=1` in
`backend/.env`. Working on it without Docker: `cd backend && make run`, then `cd apps/admin && npm run dev:go`
(http://localhost:8082/admin). The Worker stays until the switch-over.

## Demo accounts

On the login screen, tap a card under **"Демо профайл"**, or sign in with:

| Group | Name | Email | Password |
|---|---|---|---|
| Хэлний бэлтгэл академи | test Тэмүүлэн | test.academy@example.com | `demo1234` |
| Хэлний сургууль | test Номин | test.language@example.com | `demo1234` |
| Үндсэн хөтөлбөр | test Анужин | test.higher@example.com | `demo1234` |
| Guardian of test Тэмүүлэн | test Ээж | test.guardian@example.com | `demo1234` |
| Staff dashboard's API account (admin) | — | dashboard@example.com | `demo1234` |

They exist in your local database only (Docker creates them on start; `make seed` otherwise), with sample
news posts (one per kind and group, a KT post for students with a contract, and a draft). The seed only adds
what's missing, so posts you edit in the dashboard stay as they are.

Sign-up uses email + password; the phone is optional and not verified yet (any 6-digit SMS code is accepted).
Password-reset codes are printed in the API log until an e-mail provider is set up. Switch profile or sign out
from the **Профайл** tab.

## For developers

Start with [`AGENTS.md`](./AGENTS.md) and [`apps/student/AGENTS.md`](./apps/student/AGENTS.md), then
[`apps/student/docs/PLAN.md`](./apps/student/docs/PLAN.md) (build plan) and
[`apps/student/docs/DESIGN_SYSTEM.md`](./apps/student/docs/DESIGN_SYSTEM.md). Before committing:

```bash
(cd backend && go vet ./... && go test ./...)
(cd apps/student && npx tsc --noEmit && npx eslint .)
(cd apps/admin && npm run typecheck && npm test)
npm run api:generate && npm run typecheck   # shared API types + both TypeScript projects
```

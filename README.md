# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`apps/student/`](./apps/student) | Student app: Expo / React Native (iOS & Android) |
| [`apps/admin/`](./apps/admin) | Staff dashboard (React, served by the Go API at `/admin`): the staff's Bitrix24 interface and the student app's admin |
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
- Staff dashboard: http://localhost:8080/admin (and its hot-reload dev server at http://localhost:8082/admin), see below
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

- **Bitrix24** is a made-up demo portal locally (made-up students from `apps/admin/demo/fake.ts`; refused in
  production). For live data set `BITRIX_DEMO=0`, `BITRIX_WEBHOOK_URL` and `BITRIX_APP_TOKEN` in `backend/.env`; in
  Docker, `BITRIX_DEMO=0` goes on the command line or in the root `.env`. Use a fresh database when you switch: demo
  accounts keep their demo deal ids, which are other people's deals on the live portal. Writes (creating contacts and deals) stay off unless `BITRIX_WRITE_ENABLED=true`, because Bitrix robots
  fire on them. Name test records "test <your name>" so staff can delete them.
- **Production** needs its own random `AUTH_JWT_SECRET` (`openssl rand -hex 32`), never the example value.
- **File storage** isn't set up yet, so uploads are off.

## Admin dashboard

The staff dashboard is a React web app in [`apps/admin/`](./apps/admin) that the Go API serves at
http://localhost:8080/admin (the API's Docker image builds it in). It calls `/admin/v1` as the person who signed in:
student information in **Bitrix24** through `/admin/v1/crm`, and everything Bitrix24 can't hold (app accounts,
posts, push notifications, chat, schools, groups) through the other `/admin/v1` routes. Nothing runs on Cloudflare.

Staff sign in with Bitrix24; outside production there is also an e-mail and password form (`dashboard@example.com` /
`demo1234` with the demo seed, `SEED_DEMO=true`, Docker's default). The students are the demo portal's (see "Settings and secrets" for live data). To work on the screens with hot reload: `docker compose up --build admin` (http://localhost:8082/admin),
or without Docker `cd backend && make run`, then `cd apps/admin && npm install && npm run dev`.

Which API routes it uses: [`apps/admin/docs/app-backend-api.md`](./apps/admin/docs/app-backend-api.md).

## Demo accounts

On the login screen, tap a card under **"Демо профайл"**, or sign in with:

| Group | Name | Email | Password |
|---|---|---|---|
| Сургалтын төв | test Тэмүүлэн | test.academy@example.com | `demo1234` |
| Хэлний бэлтгэл | test Номин | test.language@example.com | `demo1234` |
| Үндсэн анги | test Анужин | test.higher@example.com | `demo1234` |
| Guardian of test Тэмүүлэн and test Сарнай | test Ээж | test.guardian@example.com | `demo1234` |
| Хэлний бэлтгэл, under 18, step 5 (try the parent's co-signing: sign as her, then as test Ээж) | test Сарнай | test.minor@example.com | `demo1234` |
| Staff dashboard's API account (admin) | — | dashboard@example.com | `demo1234` |

In the dashboard you can also sign in as one person of each team (same password; with the demo Bitrix24, as in Docker):
`d2mn@`, `d2mn.manager@`, `d2kr@`, `d2kr.manager@`, `d4mn@`, `d4mn.manager@`, `customers@`, `accounting.mn@`,
`accounting.kr@`, `documents@`, `kt@`, `test.manager@` and `test.teacher@` (the academy), all at `example.com`.

They exist in your local database only (Docker creates them on start; `make seed` otherwise), with sample
news posts (one per kind and group, a KT post for students with a contract, and a draft). The seed only adds
what's missing, so posts you edit in the dashboard stay as they are.

Sign-up uses email + password; the phone is optional and not verified (no SMS step). A forgotten password is reset with a code sent by e-mail (in development it is in the API log, `MAIL_DRIVER=log`).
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

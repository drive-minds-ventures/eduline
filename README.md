# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`apps/student/`](./apps/student) | Student app: Expo / React Native (iOS & Android) |
| [`apps/admin/`](./apps/admin) | Staff app: React web dashboard (being imported; see its README) |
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
| Work on the admin dashboard | API from B or C, then see [`apps/admin/README.md`](./apps/admin/README.md) |

Everyone needs **Docker Desktop** (running). B needs **Node.js 20+**; C needs **Go 1.27+** (`brew install go`).

## A. Everything in Docker

```bash
docker compose up --build
```

- App (Expo web): http://localhost:8081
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
  fire on them. Name test records "test <your name>" so staff can delete them.
- **Production** needs its own random `AUTH_JWT_SECRET` (`openssl rand -hex 32`), never the example value.
- **File storage** isn't set up yet, so uploads are off.

## Admin dashboard

The staff dashboard is a separate web app in [`apps/admin/`](./apps/admin) (port 8082); its README has the
API contract and login. Only staff accounts get in. Sign up (in the student app, or `POST /v1/auth/signup`), then:

```bash
cd backend && make staff email=you@example.com role=admin                      # setup C
docker compose exec backend /eduline grant-staff you@example.com admin         # setup A or B
```

## Bitrix stage tool (testing)

A page for moving **test** deals between Bitrix24 stages, so you can watch the app react without access to
Bitrix's own screens. It's part of the API, so there's nothing extra to run:

1. Start the API (`docker compose up -d backend`, or `make run`) and open **http://localhost:8080/dev/bitrix**.
2. Sign in with an **admin** staff account (see [Admin dashboard](#admin-dashboard)).
3. Pick a deal, or the app account you're signed in with on the phone. If that account isn't linked to a
   deal yet, open a test deal and link it ("Show this deal in the app").
4. Press **Next stage →**. On the phone, pull down on Home or Journey to refresh.

- It changes the **live** CRM, and robots on the target stage still run (contracts, e-mails, SMS).
- Only deals whose contact's name starts with `test` can be changed; the server refuses everything else.
- On by default in Docker. With `make run`, set `DEV_TOOLS_ENABLED=true` in `backend/.env`. It can never be
  turned on with `APP_ENV=prod`. Every move is written to the audit log.

## Demo accounts

On the login screen, tap a card under **"Демо профайл"**, or sign in with:

| Group | Name | Email | Password |
|---|---|---|---|
| Хэлний бэлтгэл академи | test Тэмүүлэн | test.academy@example.com | `demo1234` |
| Хэлний сургууль | test Номин | test.language@example.com | `demo1234` |
| Үндсэн хөтөлбөр | test Анужин | test.higher@example.com | `demo1234` |

They exist in your local database only (Docker creates them on start; `make seed` otherwise).

Sign-up uses email + password; the phone is optional and not verified yet (any 6-digit SMS code is accepted).
Password-reset codes are printed in the API log until an e-mail provider is set up. Switch profile or sign out
from the **Профайл** tab.

## For developers

Start with [`AGENTS.md`](./AGENTS.md) and [`apps/student/AGENTS.md`](./apps/student/AGENTS.md), then
[`apps/student/docs/PLAN.md`](./apps/student/docs/PLAN.md) (build plan) and
[`apps/student/docs/DESIGN_SYSTEM.md`](./apps/student/docs/DESIGN_SYSTEM.md). Before committing:

```bash
(cd backend && go vet ./... && go test ./...)
npm run api:generate && npm run typecheck   # shared API types + both TypeScript projects
(cd apps/student && npx eslint .)
```

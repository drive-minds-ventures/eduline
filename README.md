# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`frontend/`](./frontend) | Expo / React Native mobile app (iOS & Android) |
| [`backend/`](./backend) | Go API (student + admin), Postgres migrations, Bitrix24 integration, jobs, push, chat — see [`docs/ARCHITECTURE.md`](./docs/ARCHITECTURE.md) |
| [`docs/bitrix-architecture/`](./docs/bitrix-architecture) | Bitrix24 portal contract: fields, list options, stages, robots, full schema JSON. Start with `bitrix24-dev-dictionary.md` |

## 1. Run the backend

You need **Go 1.27+** (`brew install go`) and **Docker Desktop**.

```bash
cd backend
cp .env.example .env          # then set AUTH_JWT_SECRET (openssl rand -hex 32) and the Bitrix24 values
make up                       # Postgres + MinIO in Docker
make migrate                  # create the tables
go run ./cmd/eduline seed-demo   # the 3 demo accounts below
make run                      # API on http://localhost:8080 (docs at /docs)
```

All secrets live in `backend/.env` (never committed): the JWT secret, the database URL and the Bitrix24 webhook.
The app holds no secrets. Details: [`docs/ARCHITECTURE.md`](./docs/ARCHITECTURE.md).

## 2. Run the app on your phone

You need: **Node.js 20+** (LTS), **git**, a free **Expo account** (https://expo.dev/signup), and the
**Expo Go** app on your phone (App Store / Google Play).

```bash
cd frontend
npm install
npx expo login        # use the SAME Expo account you sign in with in Expo Go
npx expo start
```

Scan the QR code: iPhone → Camera app, Android → Expo Go. The app reloads when code changes.
In development the app calls the API on the computer running `expo start` (port 8080), so keep the phone on the
same Wi-Fi. To use another API, set `EXPO_PUBLIC_API_URL` in `frontend/.env`.

- **iPhone:** Expo Go only opens projects when Expo Go and `npx expo login` use the same Expo account.
- **Phone and laptop on different networks:** `npx expo start --tunnel` tunnels the app only, not the API;
  set `EXPO_PUBLIC_API_URL` to a reachable API URL in that case.
- **"Incompatible SDK" in Expo Go:** this project uses Expo SDK 58. Update Expo Go from the store.
- **Something looks stale:** `npx expo start -c` clears the bundler cache.

## Demo accounts

On the login screen, tap a card under **"Демо профайл"**, or sign in with:

| Group | Name | Email | Password |
|---|---|---|---|
| Хэлний бэлтгэл академи | test Тэмүүлэн | test.academy@example.com | `demo1234` |
| Хэлний сургууль | test Номин | test.language@example.com | `demo1234` |
| Үндсэн хөтөлбөр | test Анужин | test.higher@example.com | `demo1234` |

Created in your local database by `go run ./cmd/eduline seed-demo` (dev/staging only).

Sign-up uses email + password; the phone is optional and not verified yet (any 6-digit SMS code is accepted).
With `BITRIX_WRITE_ENABLED=true`, every new account gets a Bitrix24 contact (matched by phone, then email, or
created) and a deal in its group's pipeline. Name test sign-ups "test <your name>" so they can be deleted.
Switch profile or sign out from the **Профайл** tab.

## For developers

Start with [`AGENTS.md`](./AGENTS.md) and [`frontend/AGENTS.md`](./frontend/AGENTS.md), then [`frontend/docs/PLAN.md`](./frontend/docs/PLAN.md)
(build plan) and [`frontend/docs/DESIGN_SYSTEM.md`](./frontend/docs/DESIGN_SYSTEM.md). Before committing:

```bash
cd backend && go vet ./... && go test ./...
cd frontend && npx tsc --noEmit && npx eslint .
```

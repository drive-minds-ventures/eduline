# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`frontend/`](./frontend) | Expo / React Native mobile app (iOS & Android) |
| [`backend/`](./backend) | Go API (student + admin), Postgres migrations, Bitrix24 integration, jobs, push, chat — see [`docs/ARCHITECTURE.md`](./docs/ARCHITECTURE.md) |
| [`docs/bitrix-architecture/`](./docs/bitrix-architecture) | Bitrix24 portal contract: fields, list options, stages, robots, full schema JSON. Start with `bitrix24-dev-dictionary.md` |
| [`supabase/`](./supabase) | Supabase Auth (login stays here) + the original edge functions, being replaced by `backend/` |

## Run the app on your phone

You need: **Node.js 20+** (LTS), **git**, a free **Expo account** (https://expo.dev/signup), and the
**Expo Go** app on your phone (App Store / Google Play).

```bash
git clone git@github.com:drive-minds-ventures/eduline.git
cd eduline/frontend
npm install
npx expo login        # use the SAME Expo account you sign in with in Expo Go
npx expo start
```

Scan the QR code: iPhone → Camera app, Android → Expo Go. The app reloads when code changes.

- **iPhone:** Expo Go only opens projects when Expo Go and `npx expo login` use the same Expo account.
- **Phone and laptop on different networks** (or the QR code won't connect): `npx expo start --tunnel`.
- **"Incompatible SDK" in Expo Go:** this project uses Expo SDK 58. Update Expo Go from the store.
- **Something looks stale:** `npx expo start -c` clears the bundler cache.

## Demo accounts

On the login screen, tap a card under **"Демо профайл"**, or sign in with:

| Group | Name | Email | Password |
|---|---|---|---|
| Хэлний бэлтгэл академи | test Тэмүүлэн | test.academy@example.com | `demo1234` |
| Хэлний сургууль | test Номин | test.language@example.com | `demo1234` |
| Үндсэн хөтөлбөр | test Анужин | test.higher@example.com | `demo1234` |

These are real Supabase accounts, each linked to a Bitrix24 contact and deal named "test …" so staff can find
and delete them. Recreate them with `node --env-file=frontend/.env supabase/scripts/seed-demo-accounts.mjs`.

Sign-up uses email + password; the phone is optional and not verified yet (any 6-digit SMS code is accepted).
Every new account gets a Bitrix24 contact (matched by phone, then email, or created) and a deal in its group's
pipeline. Name test sign-ups "test <your name>" so they can be deleted. Switch profile or sign out from the
**Профайл** tab.

## Backend (Supabase)

Project ref `crchhymjwvjdwpjubjtg`. The app only holds the publishable key (`frontend/.env`); the Bitrix24
webhook URL is a Supabase secret (`BITRIX_WEBHOOK_URL`) and never goes in the app. Field contract:
[`frontend/docs/BITRIX24_FIELDS.md`](./frontend/docs/BITRIX24_FIELDS.md).

```bash
brew install supabase/tap/supabase && supabase login
supabase link --project-ref crchhymjwvjdwpjubjtg
supabase db push --remote                         # apply migrations
supabase functions deploy bitrix-link --use-api   # deploy an edge function
```

## For developers

Start with [`frontend/AGENTS.md`](./frontend/AGENTS.md), then [`frontend/docs/PLAN.md`](./frontend/docs/PLAN.md)
(build plan) and [`frontend/docs/DESIGN_SYSTEM.md`](./frontend/docs/DESIGN_SYSTEM.md). Before committing:

```bash
cd frontend && npx tsc --noEmit && npx eslint .
```

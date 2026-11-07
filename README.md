# Eduline

Student journey platform for Mongolian students heading to Korea.

| Folder | What |
|---|---|
| [`frontend/`](./frontend) | Expo / React Native mobile app (iOS & Android) |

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

| Group | Name | Phone | Password |
|---|---|---|---|
| Хэлний бэлтгэл академи | Тэмүүлэн | +976 8800 1122 | `demo1234` |
| Хэлний сургууль | Номин | +976 9500 3344 | `demo1234` |
| Үндсэн хөтөлбөр | Анужин | +976 9911 2233 | `demo1234` |

These are fake, local-only accounts (no backend yet). Sign-up works too: any 6-digit SMS code is accepted.
Switch profile or sign out from the **Профайл** tab.

## For developers

Start with [`frontend/AGENTS.md`](./frontend/AGENTS.md), then [`frontend/docs/PLAN.md`](./frontend/docs/PLAN.md)
(build plan) and [`frontend/docs/DESIGN_SYSTEM.md`](./frontend/docs/DESIGN_SYSTEM.md). Before committing:

```bash
cd frontend && npx tsc --noEmit && npx eslint .
```

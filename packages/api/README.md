# @eduline/api

Typed client for the Eduline Go API, shared by `apps/student` (Expo) and `apps/admin` (React web).
Plain TypeScript and `fetch` only, with no React, React Native or browser APIs. Each app plugs in its own token storage.

## What's in it

| File | What |
|---|---|
| `src/schema.ts` | **Generated** from `backend/api/openapi.yaml`. Don't edit by hand |
| `src/types.ts` | Named types picked from the schema: `Tokens`, `Profile`, `ApplicationStatus`, `StaffMe`, … |
| `src/client.ts` | `createApiClient()`: login / signup / logout, token refresh, `request()`, `ApiError`, `chatSocketConnection()` |

## Use it

```ts
import { createApiClient, ApiError, type Profile } from '@eduline/api';

const api = createApiClient({
  baseUrl: 'http://localhost:8080',
  storageKey: 'eduline.admin.auth.v1',   // each app its own key
  storage: {                              // browser: localStorage; Expo: AsyncStorage
    get: (k) => localStorage.getItem(k),
    set: (k, v) => localStorage.setItem(k, v),
    remove: (k) => localStorage.removeItem(k),
  },
});

await api.login(email, password);
const me = await api.request<Profile>('/v1/me');
api.onSignedOut(() => { /* refresh token expired or revoked: send to the login screen */ });
```

- **Tokens:** the access token (15 min) is added and refreshed automatically. A 401 triggers one refresh and a retry.
  Refresh tokens are single use, so refreshes are serialized.
- **Errors:** every non-2xx answer throws `ApiError { status, code, message }`, e.g. `401 invalid_credentials`.
- The student app's wrapper is `apps/student/src/lib/auth.ts` + `lib/api.ts`.

## When the API changes

1. Change the handler in `backend/` **and** `backend/api/openapi.yaml` in the same PR.
2. From the repo root: `npm run api:generate`, then commit `packages/api/src/schema.ts`.
3. If it's a type apps use by name, export it from `src/types.ts`.

CI regenerates the file and fails if the committed copy is out of date.

The generator runs through `npx openapi-typescript@7.13.0`, not as a dependency: it only supports TypeScript 5,
and the repo uses 6.

This is an Expo/React Native mobile application. Prioritize mobile-first patterns, performance, and cross-platform compatibility.

## Eduline project docs — read before any feature work

- `docs/PLAN.md` — build plan, phases, route map, product model. Tick its checkboxes when you finish work.
- `docs/DESIGN_SYSTEM.md` — tokens (`src/theme`) and components (`src/ui`). Screens use only these; no raw hex/font sizes.
- `../../docs/BITRIX24_FIELDS.md` — the backend data contract: which Bitrix24 fields each screen may show, collect or never touch. The app never calls Bitrix24 directly (a student API sits in between).
- `../../docs/bitrix-architecture/` — the full Bitrix24 portal contract (fields, list options, stages, robots, `portal-schema.json`). Look field codes and stage IDs up here; start with `bitrix24-dev-dictionary.md`. See `../../AGENTS.md`.
- `docs/design-spec/` — the design artboards (`Mxx-*.dc.html`). Open the one for your screen; copy is verbatim Mongolian.

## Older builds stay on phones for months

The API serves several builds of this app at once (root `AGENTS.md`, "Old app versions"). In the app that means:

- Read a label table keyed by something the API sent with `metaFor(table, value, fallback)` (`src/lib/known.ts`):
  the server may add a status or kind this build has never heard of.
- A new tab or main screen exports the crash fallback:
  `export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';`
- `src/features/appUpdate` shows "update the app" when the API refuses this build, and a banner on Home when the
  store has a newer one. The build's version is `expo.version` in `app.json`: bump it for every store build.

## Expo has changed — do not trust your training data

Expo ships breaking changes every SDK release. APIs you remember are likely renamed, moved, or removed. Before writing any code that touches an Expo, EAS, or React Native API:

1. Read the major version of the `expo` package in `package.json`.
2. Fetch the matching versioned docs: `https://docs.expo.dev/versions/v<major>.0.0/`
3. For anything else, fetch https://docs.expo.dev/llms.txt — an index of all Expo docs with corrections to common LLM misconceptions. Follow its links to the specific page you need; never answer from memory.

## Commands

Use `bunx` instead of `npx` if the project uses bun (`bun.lock` present).

```bash
npx expo install <package>  # ALWAYS use instead of npm/yarn/pnpm/bun add — resolves SDK-compatible versions
npx expo start              # start the dev server
npx expo lint               # lint
npx tsc --noEmit            # typecheck
npx expo-doctor             # diagnose dependency and config issues
npx expo install --fix      # fix incompatible package versions
```

Run lint and typecheck before declaring any task done.

## Navigation & Routing

- Use **Expo Router** for all navigation. Routes live in `src/app/` — every file there is a screen, `_layout.tsx` files define navigators. Keep non-route code (components, hooks, utils) outside `src/app/`.
- Import `Link`, `router`, and `useLocalSearchParams` from `expo-router`.
- Docs: https://docs.expo.dev/router/introduction.md

## Building with EAS

Use EAS to build, sign, and submit the app in the cloud (`eas build`, `eas submit`) and to ship over-the-air updates (`eas update`) — no local Xcode or Android Studio required. Run EAS CLI as `bunx eas-cli <command>` in Bun projects, or `npx eas-cli@latest <command>` otherwise; substitute that for bare `eas` in docs examples.
Docs: https://docs.expo.dev/eas/index.md

## Rules

- If `ios/` and `android/` directories do not exist, they are generated (Continuous Native Generation). Never create or edit them by hand — configure native behavior in `app.json` and config plugins.
- Expo Go only includes its bundled native modules. After adding a library with native code, the app needs a development build: `npx expo run:ios|android` locally, or `eas build --profile development`.
- Prefer recommended Expo modules over third-party libraries, and check your available skills before adding dependencies. Docs: https://docs.expo.dev/versions/latest/index.md

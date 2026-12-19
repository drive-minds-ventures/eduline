# Eduline verification map

The maintained source for verifying what Eduline's users can do. Read this index before driving the app, then use the
matching feature file as the recipe. Commands assume `V=.claude/skills/verify-eduline/bin/eduline-verify` from the repo root.

## Baseline preconditions

- `$V up` (add `--admin` for dashboard features) has ended with `doctor: ok`, and `$V doctor` still shows `build: current`.
- The API is `http://localhost:8090`, the student app `http://localhost:8083`, the dashboard `http://localhost:8084/admin/`.
- The database is fresh from `seed-demo` on the demo Bitrix24 portal. Every seeded password is `demo1234`.
- Never drive :8080, :8081 or :8082: those are the developer's own stack.

## Driving conventions

- Start every recipe from the baseline. A recipe that changes data says how to put it back, or needs a fresh `up`.
- In the browser, find elements by accessible name (Claude in Chrome `find` / `read_page`), not by coordinates. Run `find` again after the page changes: old references go stale.
- The first visit to a route shows `Bundling... <route file>` for up to about 15 s. Wait and read again.
- To switch student accounts, run `localStorage.clear(); sessionStorage.clear()` through `javascript_tool`, then open `/login`.
- Names are Mongolian and literal: keep them exactly as written here. Kickers and labels in capitals (`ДАРААГИЙН АЛХАМ`, `БАТАЛГААЖСАН`) are capitals only through CSS: `innerText` shows them in capitals, `find` and `read_page` in mixed case.
- A Chrome extension can add its own widget to the page (for example a `Bug report` panel with `Home` and `Manage`). Its text shows up in `innerText` and `find`; it isn't part of the app.
- Run API calls through `$V api` / `$V upload`, so they sign in the same way the app does.

## Proof and skip reporting

- Capture the user's action and the state after it, not only the last screen.
- Browser proof is the screen text (`document.body.innerText`) or a screenshot copied into `$($V evidence)`.
- API proof is a `--save`d call: request, status and body.
- A change to stored data is proved by a second, read-only view (`GET` again, or `$V psql`).
- Name the feature ID and the entry point with every artifact.
- Report an entry point you could not drive, with the command you tried and what was missing. Never report it as
  verified through a different entry point.

## Feature entry contract

Each feature file has an H1, one paragraph on what the user sees, then exactly these H2s in order: `Sub-features`,
`How to get to it (user POV)`, `Driving it with eduline-verify and Chrome` (starting with `Preconditions:`), `Gotchas`.

## Features

- [Student sign-in](./student-sign-in.md): the test-profile picker, the e-mail form, and the API login.
- [Document box](./document-box.md): the app's and the chosen universities' document lists, uploading, taking back, and the limits.
- [Step 3 form](./step3-form.md): the step-3 form, saved as the student types, sent to the consultant.
- [Staff dashboard](./staff-dashboard.md): staff e-mail sign-in, the overview, the student list from the demo portal, and search.
- [Contract signing](./contract.md): the student signs, a parent co-signs for an under-18 student, and the signed copy is built.

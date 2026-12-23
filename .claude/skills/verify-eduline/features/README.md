# Eduline verification map

The maintained source for verifying what Eduline's users can do. Read this index before driving the app, then use the
matching feature file as the recipe. Commands assume `V=.claude/skills/verify-eduline/bin/eduline-verify` from the repo root.

## Baseline preconditions

- `$V up` (add `--admin` for dashboard features, `--robots` for our copies of Bitrix24's robots) has ended with `doctor: ok`, and `$V doctor` still shows `build: current`.
- The API is `http://localhost:8090`, the student app `http://localhost:8083`, the dashboard `http://localhost:8084/admin/`.
- The database is fresh from `seed-demo` on the demo Bitrix24 portal. Every seeded password is `demo1234`.
- Never drive :8080, :8081 or :8082: those are the developer's own stack.

## Driving conventions

- Start every recipe from the baseline. A recipe that changes data says how to put it back, or needs a fresh `up`.
- In the browser, find elements by accessible name (Claude in Chrome `find` / `read_page`), not by coordinates. Run `find` again after the page changes: old references go stale.
- Capture student-app (`:8083`) screenshots at a phone aspect ratio (`390×844`, 2× DPR, mobile emulation); capture staff-dashboard (`:8084/admin/`) screenshots at desktop (`1440×900`).
- The first visit to a route shows `Bundling... <route file>` for up to about 15 s. Wait and read again.
- To switch student accounts, run `localStorage.clear(); sessionStorage.clear()` through `javascript_tool`, then open `/login`.
- Names are Mongolian and literal: keep them exactly as written here. Kickers and labels in capitals (`ДАРААГИЙН АЛХАМ`, `БАТАЛГААЖСАН`) are capitals only through CSS: `innerText` shows them in capitals, `find` and `read_page` in mixed case.
- A Chrome extension can add its own widget to the page (for example a `Bug report` panel with `Home` and `Manage`). Its text shows up in `innerText` and `find`; it isn't part of the app.
- Run API calls through `$V api` / `$V upload`, so they sign in the same way the app does. `--staff <email>` calls `/admin/v1` with the dashboard's cookie session.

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

Recipes live in a folder per user: `student/` (the student app, guardian screens included when a student flow
needs them), `guardian/` (the parent's own app) and `staff/` (the dashboard). Name a recipe after what the user does,
not after its route. A row without a link has no recipe yet: report it as not verified, and add the recipe when you
first drive it.

| User | Feature | Journey step | Entry points | Recipe |
|---|---|---|---|---|
| Student | Sign-in (cards, form, parent card, API) | any | `/welcome`, `/login` | [student/sign-in.md](./student/sign-in.md) |
| Student | Sign-up, e-mail code, consent | before 1 | `/sign-up`, `/verify`, `/consent` | — |
| Student | Choose a group (onboarding) | 1 | `/choose-group` | — |
| Student | Journey and home | all | `/`, `/journey` | — |
| Staff + student + parent | After the contract: every stage, papers, dates, pushes | after 5 | `$V walk`, `/admin/r/<type>/<id>`, `/`, `/journey` | [staff/after-contract.md](./staff/after-contract.md) |
| Staff + student | Robots: e-mails, to-dos, moves and copies a stage makes by itself | after 1 | `$V robots`, `/admin/settings/automation`, `/admin/` | [staff/robots.md](./staff/robots.md) |
| Student | Choosing schools | 2 | `/choose`, `/my-schools`, `/universities/<id>` | — |
| Student | Application form | 3–4 | `/documents`, `/step3/submitted` | [student/application-form.md](./student/application-form.md) |
| Student | Document box | 3–4 | `/documents` | [student/document-box.md](./student/document-box.md) |
| Student + parent | Contract signing | 5 | `/contract`, `/guardian/contract/<id>` | [student/contract.md](./student/contract.md) |
| Student | Meetings (booking) | any | `/meetings` | [student/meetings.md](./student/meetings.md) |
| Student + staff | Chat requests and shared checklists | any | `/chat`, `/documents`, `/admin/r/2/<id>` | [student/chat-requests.md](./student/chat-requests.md) |
| Student | Training (placement test, enroll, attendance) | academy | `/choose`, `/training/placement-test`, `/training/register`, `/training/attendance` | [student/training.md](./student/training.md) |
| Student + guardian + staff | Multi-program enrollment & switcher | any | `/`, `/profile`, `/guardian`, `/admin/app/users` | [student/program-switcher.md](./student/program-switcher.md) |
| Student | News and notifications | any | `/news`, `/notifications` | — |
| Guardian | Guardian app (children, progress) | — | `/guardian` | — |
| Staff | Sign-in, overview, students, search | — | `/admin/`, `/admin/students`, `/admin/search` | [staff/dashboard.md](./staff/dashboard.md) |
| Staff | Admin files & student document index | — | `/admin/files` | [staff/admin-files.md](./staff/admin-files.md) |
| Staff | Calendar, busy times, hours | — | `/admin/calendar` | [student/meetings.md](./student/meetings.md) (hours by API only) |
| Staff | Training workspace (classes, attendance, placement test, sheet, settings) | — | `/admin/`, `/admin/classes`, `/admin/students`, `/admin/calendar`, `/admin/sheet`, `/admin/curriculum?sub=placement-test`, `/admin/settings/training` | [staff/training-admin.md](./staff/training-admin.md) |
| Staff | Mobile-app posts and push | — | `/admin/app/…` | — |
| Staff | Record page and CRM writes | — | `/admin/r/<type>/<id>` | — |
| Staff | Finance | — | `/admin/finance/…` | — |

# Staff dashboard

Staff sign in to the dashboard at `/admin/`. Locally, Bitrix24 OAuth isn't set up, so the e-mail and password form
shows straight away. `dashboard@example.com` is an admin with no team, so the dashboard opens the all-teams overview
`Ерөнхий тойм`. On the demo portal (badge `ДЕМО`), the student list at `/admin/students` shows made-up students, and `/admin/search` finds them by name, phone or e-mail.

## Sub-features

- `staff-signin` e-mail and password sign-in opens `Ерөнхий тойм`.
- `staff-students` `/admin/students` lists demo students by stage.
- `staff-search` `/admin/search?q=<text>` (and the top-bar search, Ctrl K) lists up to 40 matching deals and smart-process items.
- `staff-not-staff` a student account is refused: `403 not_staff`, with the alert `Таны Bitrix24 бүртгэл ажилтны жагсаалтад алга…`.

## How to get to it (user POV)

- Open `http://localhost:8084/admin/`. The card shows `Eduline Team` and `Bitrix24 бүртгэлээрээ нэвтэрнэ үү.`, then a caption (not a button) `И-мэйл, нууц үгээр нэвтрэх`, the fields `И-мэйл` and `Нууц үг`, and the button `Нэвтрэх`.
- Students: open `/admin/students` directly. The sidebar link `Сурагчид` only shows once a consultant team is chosen, e.g. after clicking the `D2 Монгол` row in the overview.

## Driving it with eduline-verify and Chrome

Preconditions:

- `$V up --admin`, and `doctor` shows `admin: ok`. The browser has no session for `localhost:8084`, and its `localStorage` is empty: the tour only shows while `et_tour_done` is unset, and `et_team_<email>` keeps the last team chosen. Clear it with `localStorage.clear()` through `javascript_tool` on a `localhost:8084` page.

- **Methods.** `$V api GET /v1/auth/staff/methods --as none` → `{"bitrix":false,"password":true}`.
- **Refused student.** `$V api POST /v1/auth/staff/login '{"email":"test.higher@example.com","password":"demo1234"}' --as none --save staff-signin-student` → HTTP 403 `not_staff`.
- **API sign-in.** The same call with `dashboard@example.com`, `--save staff-signin` → HTTP 200 `{"accountId":…,"accessExpiresAt":…}`, which sets the `eduline_staff` cookies.
- **Screen sign-in.** On `/admin/`, `find` shows the textboxes `И-мэйл` and `Нууц үг`. Type `dashboard@example.com` and `demo1234`, then click `Нэвтрэх`. The URL stays `/admin/`, and the text shows `ДЕМО`, `Ерөнхий тойм` and a team table with rows such as `D2 Монгол` and `D2 Солонгос`. A first-visit tour (`Өнөөдөр хийх ажлаа хар`, `1/3`) covers the page: press `Алгасах`. A banner asks about chat notifications (`Асаах`, `Дараа`); leave it. Save `staff-overview.jpg`.
- **Students.** Open `http://localhost:8084/admin/students`. It shows the heading `Сурагчид`, the chip `Бүгд`, a section count such as `17 сурагч`, and demo names such as `Б. Батболд` and `П. Ариунзаяа`.
- **Search.** Open `http://localhost:8084/admin/search?q=Батболд`. It shows the heading `Хайх` and `«Батболд» хайлтын үр дүн` with the count `40`, rows such as `О. Батболд` with phone, pipeline and stage, and no Customer Center rows (the admin isn't on the `cc` team). `/admin/search?q=x` shows `Нэр, утас эсвэл имэйлээр хайна (дор хаяж 2 тэмдэгт).`. The API answer: `fetch('/admin/v1/crm/search?q=' + encodeURIComponent('Батболд')).then(r => r.json())` through `javascript_tool` → 200 `{"rows":[…]}`.
- **Proof.** The screenshot, the page text, and the two `.http.txt` files.

## Gotchas

- `И-мэйл, нууц үгээр нэвтрэх` is a caption. The form is already showing, so there is nothing to choose.
- The lead line still says `Bitrix24 бүртгэлээрээ нэвтэрнэ үү.` with no Bitrix24 button. That's expected locally.
- Staff sessions are cookies, not bearer tokens, so `$V api --as` (student tokens) can't call `/admin/v1`. Drive the dashboard in the browser.
- The Vite server on :8084 proxies `/admin/v1` and `/v1` to `:8090`, so the browser stays on one origin and needs no CORS setup. If the page shows `Bitrix24-тэй холбогдож чадсангүй`, check `$V logs api` and `$V logs admin`.
- The dashboard reads students and search through the CRM copy (`backend/internal/crmsync`) only when `CRM_MIRROR=1`. `eduline-verify` doesn't set it, so these screens read the demo portal directly and there is nothing to sync or wait for. A proof here says nothing about the copy.
- Staff sign-in shares the `/v1/auth/*` rate limit with students: a burst of 20, then one every 3 s.

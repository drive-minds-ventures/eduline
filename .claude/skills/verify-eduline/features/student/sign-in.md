# Student sign-in

A student signs in with e-mail and password, or with a test-profile card for a group at journey step 2–5. A student
lands on the home tab (`/`), which greets them with `Сайн уу, <name>!`. A guardian lands on `/guardian`.

## Sub-features

- `signin-demo` signs in with a test-profile card.
- `signin-guardian` signs in with the parent card (accessible name `Эцэг эхийн демо профайлаар нэвтрэх`, visible text `Эцэг эх`) as `test.guardian@example.com` and lands on `/guardian`.
- `signin-form` signs in with the e-mail and password form.
- `signin-wrong` shows `Имэйл эсвэл нууц үг буруу байна.` for a wrong password.
- `signin-api` signs in through `POST /v1/auth/login`.

## How to get to it (user POV)

- Signed out, open `/welcome` and press `Нэвтрэх` (next to `Бүртгүүлэх`), or open `/login` directly.
- Under `Тест профайл · алхам`, pick a step tab, then a profile card. The cards always show, even in production, where the seeded accounts don't exist and the card sign-in fails.
- Fill `Имэйл` and `Нууц үг`, then press `Нэвтрэх` or Enter. The button stays disabled until both fields are filled.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline, with the web app up. The browser is signed out of `localhost:8083`. To sign out between recipes, run `localStorage.clear(); sessionStorage.clear()` through `javascript_tool`, then open `/login`.

- **Open login.** Open `http://localhost:8083/welcome`. The first time a route opens, the page shows `Bundling... app/(auth)/welcome.tsx` for up to about 15 s, so wait and read again. Then press `Нэвтрэх`. The URL becomes `/login` and the text contains `Эргээд тавтай морил!`.
- **Pick a step.** The tab `2-р алхам` in the tablist `Аяллын алхам` is selected at first. Click `3-р алхам`. The card buttons are now named `<label>, 3-р алхам: тест профайлаар нэвтрэх`, with labels `Сургалтын төв`, `Хэлний бэлтгэл`, `Үндсэн анги · Монголоос` and `Үндсэн анги · Солонгосоос`. Their small text shows the e-mail without the domain, e.g. `test.university-mn.3`.
- **Demo sign-in.** Click `Үндсэн анги · Солонгосоос, 3-р алхам: тест профайлаар нэвтрэх`. The URL becomes `/` and the text contains `Сайн уу, test Билгүүн!` and `ДАРААГИЙН АЛХАМ · 3/5`.
- **Wrong password.** Signed out: fill `Имэйл` = `test.university-mn.3@example.com` and `Нууц үг` = `wrong`, then press Enter. The URL stays `/login` and the text contains `Имэйл эсвэл нууц үг буруу байна.`
- **Form sign-in.** Replace `Нууц үг` with `demo1234` (triple-click the field, then type) and press Enter. The URL becomes `/`.
- **Parent card.** Signed out, on `/login`, click `Эцэг эхийн демо профайлаар нэвтрэх` (below the step cards; scroll to it). The URL becomes `/guardian` and the text contains `Ээж · Эцэг эхийн хэсэг`, `Сайн байна уу` and `ТАНЫ ХҮҮХДҮҮД` with `test Тэмүүлэн` and `test Сарнай Бат`.
- **API.** `$V api POST /v1/auth/login '{"email":"test.higher@example.com","password":"demo1234"}' --as none --save signin` → HTTP 200 with `accessToken`, `refreshToken`, `accountId`. With `"password":"wrong"` → HTTP 401 `{"error":{"code":"invalid_credentials"}}`.
- **Proof.** The URL and screen text after each step, plus `signin.http.txt`.

## Gotchas

- `/v1/auth/*` is rate limited per client IP: a burst of 20 requests, then one every 3 s. 429 `rate_limited` shows `Хэт олон оролдлого хийлээ…`. The browser and `$V api` (which signs in on every call) share the bucket, because both call from localhost.
- The cards change e-mail with the step tab, so always pick the tab first.
- An element reference from an earlier `find` can point at nothing after the page changes. Run `find` again before each click.
- Signing in keeps the session in the browser for `localhost:8083`, so later recipes start signed in.

# Step 3 form

At journey step 3 the student fills in an application form made of section cards, one open at a time. Answers save
to the server by themselves 1.5 s after typing. The progress shows `<done>/<total> хэсэг бөглөсөн`, and section 1
(`Хувийн мэдээлэл`) is done from the start. For higher-ed students the last button is `Зөвлөхөд илгээх`, which sends
the form and opens `/step3/submitted`. Language students go through `/step3/documents` first. Higher-ed students'
sponsor and visa sections are step 4 (`/step3/form?part=visa`).

## Sub-features

- `form-open-saves` opening the form saves it at once (`started:true`), with nothing typed.
- `form-autosave` typed answers survive a reload.
- `form-send` `Зөвлөхөд илгээх` sets `submittedAt` and shows `Мэдээлэл илгээгдлээ!`.
- `form-visa` the step-4 part (`?part=visa`) leads to `/step3/documents?part=visa` and `Бичиг баримт илгээгдлээ!`.
- `form-opens-box` the first save opens the document box for a student with no demo step.

## How to get to it (user POV)

- Journey tab (`/journey`): the step-3 card `Мэдээлэл ба бичиг баримт` (higher-ed), with `<k>/2 хэсэг` and the button `Үргэлжлүүлэх ›`.
- Directly: `/step3/form`. `Буцах` goes back to `/journey`.
- Bottom button: `Хадгалаад үргэлжлүүлэх` while sections are left, `Хадгалаад бичиг баримт руу` before a documents step, `Бичиг баримт руу` on the documents card, and `Зөвлөхөд илгээх` at the end when there is no documents step.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline with the web app up. Read the form through the API **before** opening it in the browser, because opening it saves.
- `test.university-kr.3@example.com` (higher-ed, Korea). On a fresh database every account starts with `started:false`, because the seed writes no forms.

- **Before.** `$V api GET /v1/me/form --as test.university-kr.3@example.com --save form-before` → `{"started":false,"answers":{},…,"submittedAt":null}`.
- **Open.** Sign in as the account with the card `Үндсэн анги · Солонгосоос, 3-р алхам…`. Open `/journey` and press `Үргэлжлүүлэх ›`. The URL becomes `/step3/form`, the kicker reads `3-Р АЛХАМ · ҮНДСЭН АНГИ · СОЛОНГОСООС`, the title is `Мэдээлэл ба бичиг баримт`, and the progress name is `1/2 хэсэг бөглөсөн`. `Хувийн мэдээлэл` is done (button `Хувийн мэдээлэл засах`), and `Боловсрол ба хэлний оноо` is open with the textboxes `Төгссөн / төгсөх сургууль`, `Төгсөх он`, `Голч дүн`, `Хэлний оноо` and `IELTS`.
- **Saved on open.** `$V api GET /v1/me/form … --save form-opened` → `started:true`, though nothing was typed.
- **Fill and reload.** Type `Шинэ Эхлэл сургууль`, `3.4` and `TOPIK 3` into `Төгссөн / төгсөх сургууль`, `Голч дүн` and `Хэлний оноо`. Wait 3 s and reload: the three values are still in the fields.
- **Send.** Press `Зөвлөхөд илгээх`. The URL becomes `/step3/submitted`, showing `Мэдээлэл илгээгдлээ!`, `3-р алхам дууслаа…`, `Дараагийн алхам: Зөвлөгөө авах`, and the buttons `Зөвлөхтэйгөө чатлах` and `Үйл явц руу буцах`. Save `form-submitted.jpg`.
- **After.** `$V api GET /v1/me/form … --save form-after` → `submittedAt` set, `done:[0,1]`, `answers.highSchool:"Шинэ Эхлэл сургууль"`.
- **Opens the box (API).** `test.higher@example.com` has no demo step. `GET /v1/documents` returns `groups:[]`. Then send `$V api PUT /v1/me/form '{"answers":{},"sections":[],"done":[]}' --as test.higher@example.com`, and `GET /v1/documents` lists the `app` lines.
- **Proof.** `form-before`, `form-opened` and `form-after` `.http.txt`, and the screenshot.

## Gotchas

- `form-visa` was found in the source but hasn't been driven live yet. Its texts come from the code: confirm them on the screen the first time and fix this file.
- `/v1/me/form` is not read-only from the app: opening the form, or choosing a group, PUTs it. Capture "before" through the API first.
- The `test.<slug>.3` accounts already have the document box open (demo step 3), so `form-opens-box` needs an account with no demo step, such as `test.higher@`, `test.language@` or `test.academy@`.
- After sending, a reload puts a stage account back at step 3 on the journey, because the demo step overrides the local "done". The server's `submittedAt` stays.
- The header's `Хадгалагдсан` is static text, so it proves nothing.
- `test.university-kr.3` has a chosen university (Sungshin), which the form names at the top.
- `PUT /v1/me/form` replaces the whole form: send the full `answers`, `sections` and `done`. `"done":[4]` or a non-string answer → 400.

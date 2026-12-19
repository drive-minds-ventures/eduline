# Document box

The document box (kicker `Бичиг баримт`, title `Бүрдүүлэх материал`, route `/documents`) lists the documents a
step-3 student still has to give, in groups. The app's own lists are `Хувийн бичиг баримт` and
`Санхүүгийн батлан даагч`, both with the hint `D-2 визэнд` for a student applying from Mongolia. The chosen universities' lists follow: `Монголоос бүрдүүлэх`,
`Тусгай тохиолдолд` (optional lines), `Ярилцлагын дараа` and `Тэнцсэний дараа` (later groups). Each university line
names the schools that need it. A counter `<due>-аас <sent> нь илгээгдсэн` counts the lines that are due, which leaves
out optional lines and later groups. A line moves from `Дутуу` to `Шалгаж байна` once a file is sent, and to
`Хүлээн авсан` (green) when staff accept it.

## Sub-features

- `box-list` the app's groups, lines and counter for a step-3 student.
- `box-schools` choosing a university adds its groups, with `neededFor`, optional (`Шаардлагатай бол`) and later (`Дараа нь`) lines.
- `box-upload` uploading a file to a line changes the line and the counter.
- `box-remove` takes an uploaded file back (`DELETE /v1/documents/{id}`).
- `box-limits` refuses a bad file type, a file over 10 MB, or an unknown line.
- `box-before-step3` a student before step 3 sees `3-р алхамд нээгдэнэ`.
- `box-accepted` a line staff accepted shows `Хүлээн авсан`. This can't be driven here: see Gotchas.

## How to get to it (user POV)

- From the home header's icon button `Бичиг баримт, <n> дутуу` (just `Бичиг баримт` when nothing is due), or the route `/documents`.
- For higher-ed students, from step 4: `/step3/form?part=visa`, then `Бичиг баримт руу`, which opens `/step3/documents?part=visa`. Its `Зөвлөхөд илгээх` sends the documents to the consultant.
- Per line: the button `<document title> оруулах` (shown as `Оруулах`). Once a file is on the line: `<filename> устгах` and `+ Өөр файл нэмэх`.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline with the web app up, and `S3 on` in `$V doctor`.
- `test.university-mn.3@example.com` has no school choices (`GET /v1/school-choices`). If it has some, reset with `PUT /v1/school-choices '{"choices":[]}'`.
- A small PDF: `printf '%%PDF-1.4\n' > /tmp/passport.pdf`.

- **API list.** `$V api GET /v1/documents --as test.university-mn.3@example.com --save box-before` → `linked:false`, `outstanding:5`. Groups `app` (`app:passport`, `app:diploma`, `app:topik`) and `app-sponsor` (`app:bank`, `app:sponsorWork`). Every line has `files:[]`.
- **Screen list.** Sign in as that account (see [Student sign-in](./sign-in.md)). On home, click `Бичиг баримт, 5 дутуу`. `/documents` shows `5-аас 0 нь илгээгдсэн`, both groups, and every line `Дутуу` with `Оруулах`. Save `document-box-before.jpg`.
- **Upload.** `$V upload app:passport /tmp/passport.pdf --as test.university-mn.3@example.com --save box-upload` → start 200, PUT 200, complete `{"id":…,"status":"uploaded"}`, then the line has one file and `outstanding:4`.
- **Screen after.** Reload `/documents`. It shows `5-аас 1 нь илгээгдсэн`, and under `Гадаад паспорт`: `Шалгаж байна`, `passport.pdf · 1KB` and `+ Өөр файл нэмэх`. Save `document-box-after.jpg`.
- **Universities.** `$V api PUT /v1/school-choices '{"choices":[{"pageId":"u-ajou-university"}]}' --as test.university-mn.3@example.com`, then `GET /v1/documents --save box-schools`. Three groups are added:
  - `school:mn` (`Монголоос бүрдүүлэх`, 5 lines, `neededFor:["Ajou University"]`)
  - `school:mn_plus` (`Тусгай тохиолдолд`, 4 optional lines)
  - `school:kr_after_admission` (`Тэнцсэний дараа`, `later:true`)

  `outstanding` is 10 minus the files sent. Reload `/documents`: `10-аас <sent> нь илгээгдсэн`, school lines show `Ajou University`, optional lines `Шаардлагатай бол`, and the later group `Дараа нь`. Afterwards, restore with `PUT /v1/school-choices '{"choices":[]}'`.
- **Take back.** `$V api DELETE /v1/documents/<file id from the upload> --as test.university-mn.3@example.com` → 204. Run it again → 404. `GET /v1/documents` → the line has no file and `outstanding:5`.
- **Limits.** Start an upload with `$V api POST /v1/documents/uploads '<body>' --as test.university-mn.3@example.com`:
  - `{"requirement":"app:passport","filename":"x.exe"}` → 400 `bad_request`
  - `{"requirement":"app:passport","filename":"a.pdf","sizeBytes":10485761}` → 413 `too_large`
  - `{"requirement":"app:photo","filename":"a.pdf"}` → 422 `unknown_requirement`
- **Before step 3.** `$V api GET /v1/documents --as test.higher@example.com` → `{"linked":true,"groups":[],"outstanding":0}`. On screen, sign in with the card `Үндсэн анги · Солонгосоос` on the `2-р алхам` tab (`test.university-kr.2`) and open `/documents`: it shows `3-р алхамд нээгдэнэ` and the button `Миний аялал`.
- **Proof.** The screenshots and the saved `.http.txt` files.

## Gotchas

- `box-before-step3`: any `PUT /v1/me/form` (the application-form recipe) opens the box for that account, so read `test.higher@` before the step-3 recipe or after a fresh `up`. The screen depends on the journey step, so prove it with a step-2 account.
- `Оруулах` opens the browser's file picker (expo-document-picker makes a hidden `<input type=file>` on click), which the Chrome tools can't fill. Upload with `$V upload`, which calls the same routes in the same order, then prove the screen by reloading. Report the picker click itself as not driven.
- `box-accepted` can't be driven in demo mode. App lines (`app:*`) and university lines (`school:*`) are never received: only Bitrix24 checklist lines can be ticked, and the seeded step-3 accounts have none. Report it as not verified unless a linked student has an open checklist item.
- `S3 off` makes every upload answer 503. That's the setup, not the feature.
- The box reloads on focus only if its data is more than 15 s old. After an API change, reload the page.
- `test.university-kr.3@example.com` (applying from Korea) gets a different app list: `app` (`app:passport`, `app:diploma`, `app:topik`, `app:langSchool`) and `app-sponsor` (`app:bank`), hint `Их сургуулийн өргөдөлд`, `outstanding:5`. No seeded account has a school choice on the server; the Sungshin the app shows comes from the app itself.

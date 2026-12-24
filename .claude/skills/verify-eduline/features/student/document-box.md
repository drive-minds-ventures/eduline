# Document box

The box (title `Материал ба анкет`, route `/documents`) lists the forms and documents a student has to give. `Одоо
хэрэгтэй` on top holds what is needed now: corrections (red), then what a consultant asked for (`Зөвлөх хүссэн`), then
what the current step needs; three show, `+N бусад` opens the rest. Below it every group is a dropdown, the one needed
now first and open, finished ones last. The app's own lists are `Хувийн бичиг баримт` and
`Санхүүгийн батлан даагч`, both with the hint `D-2 визэнд` for a student applying from Mongolia. The chosen universities' lists follow: `Монголоос бүрдүүлэх`,
`Тусгай тохиолдолд` (optional lines), `Ярилцлагын дараа` and `Тэнцсэний дараа` (later groups). Each university line
names the schools that need it. A counter `<due>-аас <sent> нь илгээгдсэн` counts forms and required
documents, without optional lines. A line moves from `Дутуу` to `Шалгаж байна` once a file is sent, and to
`Хүлээн авсан` (green) when staff accept it.

## Sub-features

- `box-list` the app's groups, lines and counter for a step-3 student.
- `box-schools` choosing a university adds its groups, with `neededFor`, optional (`Шаардлагатай бол`) and later (`Дараа нь`) lines.
- `box-upload` uploading a file to a line changes the line and the counter.
- `box-remove` takes an uploaded file back (`DELETE /v1/documents/{id}`).
- `box-limits` refuses a bad file type, a file over 10 MB, or an unknown line.
- `box-request` a consultant's request puts the line on top until a new file arrives.
- `box-before-step3` a student before step 3 sees the forms but no document groups.
- `box-accepted` a line staff accepted shows `Хүлээн авсан`. This can't be driven here: see Gotchas.

## How to get to it (user POV)

- From the home header's icon button `Материал ба анкет, <n> бичиг баримт дутуу` (just `Материал ба анкет` when nothing is due), the profile row `Материал ба анкет`, or the route `/documents`.
- From steps 3 and 4 of the journey: see [Steps 3 and 4](./application-form.md).
- Per line: the button `<document title> оруулах` (shown as `Оруулах`). Once a file is on the line: `<filename> устгах` and `+ Өөр файл нэмэх`.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline with the web app up, and `S3 on` in `$V doctor`.
- `test.university-mn.3@example.com` starts with two seeded school choices, which add 5 required lines (`outstanding:10`). The numbers below are without them, so clear them first: `$V api PUT /v1/school-choices '{"choices":[]}' --as test.university-mn.3@example.com`.
- A small PDF: `printf '%%PDF-1.4\n' > /tmp/passport.pdf`.

- **API list.** `$V api GET /v1/documents --as test.university-mn.3@example.com --save box-before` → `linked:true`, `outstanding:5`. Groups `app` (`app:passport`, `app:diploma`, `app:topik`) and `app-sponsor` (`app:bank`, `app:sponsorWork`). Every line has `files:[]`.
- **Screen list.** Sign in as that account (see [Student sign-in](./sign-in.md)). On home, click `Материал ба анкет, 5 бичиг баримт дутуу`. `/documents` shows the forms and both document groups; open a group to see its lines, each with `Оруулах`. Save `document-box-before.jpg`.
- **Upload.** `$V upload app:passport /tmp/passport.pdf --as test.university-mn.3@example.com --save box-upload` → start 200, PUT 200, complete `{"id":…,"status":"uploaded"}`, then the line has one file and `outstanding:4`.
- **Screen after.** Reload `/documents`. The counter went up by one, and in `Хувийн бичиг баримт`, under `Гадаад паспорт`: `Шалгаж байна`, `passport.pdf · 1KB` and `+ Өөр файл нэмэх`. Save `document-box-after.jpg`.
- **Universities.** `$V api PUT /v1/school-choices '{"choices":[{"pageId":"u-ajou-university"}]}' --as test.university-mn.3@example.com`, then `GET /v1/documents --save box-schools`. Three groups are added:
  - `school:mn` (`Монголоос бүрдүүлэх`, 5 lines, `neededFor:["Ajou University"]`)
  - `school:mn_plus` (`Тусгай тохиолдолд`, 4 optional lines)
  - `school:kr_after_admission` (`Тэнцсэний дараа`, `later:true`)

  `outstanding` is 10 minus the files sent. Reload `/documents` and open the groups: school lines show `Ajou University`, optional lines `Шаардлагатай бол`, and the later group `Дараа нь`. Afterwards, restore with `PUT /v1/school-choices '{"choices":[]}'`.
- **Request.** `$V api POST /admin/v1/crm/record/2/<deal id>/documents/request '{"requirement":"app:photo"}' --staff dashboard@example.com` for `test.language.3@example.com` → 204. `GET /v1/documents` has `requested:true` on that line, `/documents` shows it first with `Зөвлөх хүссэн`, and the chat gets a card. Uploading to it clears the flag. In the dashboard the button is `Хүсэх` on the record's student-app panel.
- **Take back.** `$V api DELETE /v1/documents/<file id from the upload> --as test.university-mn.3@example.com` → 204. Run it again → 404. `GET /v1/documents` → the line has no file and `outstanding:5`.
- **Limits.** Start an upload with `$V api POST /v1/documents/uploads '<body>' --as test.university-mn.3@example.com`:
  - `{"requirement":"app:passport","filename":"x.exe"}` → 400 `bad_request`
  - `{"requirement":"app:passport","filename":"a.pdf","sizeBytes":10485761}` → 413 `too_large`
  - `{"requirement":"app:photo","filename":"a.pdf"}` → 422 `unknown_requirement`
- **Before step 3.** `$V api GET /v1/documents --as test.higher@example.com` → `{"linked":true,"groups":[],"outstanding":0}`. On screen, sign in with the card `Үндсэн анги · Солонгосоос` on the `2-р алхам` tab (`test.university-kr.2`) and open `/documents`: it lists the forms, with no document groups.
- **Proof.** The screenshots and the saved `.http.txt` files.

## Gotchas

- `box-before-step3`: any `PUT /v1/me/form` (the application-form recipe) opens the box for that account, so read `test.higher@` before the step-3 recipe or after a fresh `up`. The screen depends on the journey step, so prove it with a step-2 account.
- `Оруулах` opens the browser's file picker (expo-document-picker makes a hidden `<input type=file>` on click), which the Chrome tools can't fill. Upload with `$V upload`, which calls the same routes in the same order, then prove the screen by reloading. Report the picker click itself as not driven.
- `box-accepted` can't be driven in demo mode. App lines (`app:*`) and university lines (`school:*`) are never received: only Bitrix24 checklist lines can be ticked, and the seeded step-3 accounts have none. Report it as not verified unless a linked student has an open checklist item.
- `S3 off` makes every upload answer 503. That's the setup, not the feature.
- The box reloads on focus only if its data is more than 15 s old. After an API change, reload the page.
- `test.university-kr.3@example.com` (applying from Korea) gets a different app list: `app` (`app:passport`, `app:diploma`, `app:topik`, `app:langSchool`) and `app-sponsor` (`app:bank`), hint `Их сургуулийн өргөдөлд`, `outstanding:5` once its seeded school choices are cleared (9 with them: a paper the schools also ask for, such as the passport or TOPIK, is one line, under the schools; both ids still take uploads).

# Steps 3 and 4: forms and documents sent to the consultant

Steps 3 and 4 have no form of their own. Both open `/documents` (`Материал ба анкет`), where the shared forms
(`/v1/advisor-forms`) and the document box are one list; see [Document box](./document-box.md). What a step needs is
in `apps/student/src/features/step3/definitions.ts`:

| Group | Step 3 | Step 4 |
|---|---|---|
| language | `admission_personal`, `admission_finance`, required documents | |
| higher | `admission_personal`, `admission_education`, `admission_language` | `admission_finance`, required documents |

`Зөвлөхөд илгээх` at the bottom sends the step (`PUT /v1/me/form` with `submit: info` or `visa`) and opens
`/step3/submitted`. It stays disabled while something is under `Одоо хэрэгтэй`, except for test accounts
(`@example.com`). Academy students have only the contract form, and no such button.

## Driving it with eduline-verify and Chrome

- **Open.** As `test.language.3@example.com`, press the `Дараагийн алхам` card on home → `/documents`.
- **Send step 3.** Press `Зөвлөхөд илгээх` → `/step3/submitted`, `Мэдээлэл илгээгдлээ!`; `GET /v1/me/form` has `submittedAt`.
- **Send step 4.** As `test.university-mn.4@example.com`, the same button → `Бичиг баримт илгээгдлээ!`; `visaSubmittedAt` is set and the button is gone when `/documents` opens again.
- **Old links.** `/advisor-forms` redirects to `/documents`.

## Gotchas

- Test accounts may send with things missing, so the disabled button can't be seen with them.
- After sending, a reload puts a stage account back at step 3, because the demo step overrides the local "done". The server's `submittedAt` stays.
- `PUT /v1/me/form` replaces the whole form: send the full `answers`, `sections` and `done`.

## Contract details (`contract_*`)

`test.language.3`, `test.university-mn.3`, `test.university-kr.3` and `test.academy.3` are one stage before their
contract: `GET /v1/advisor-forms` lists their `contract_*` form with `due: true`, and `/documents` shows it under
`Одоо хэрэгтэй`. On the dashboard the stage card (for D2 Seoul the `Гэрээ` card) shows `Гэрээнд хэрэгтэй мэдээлэл`.

- `POST /admin/v1/crm/record/2/{deal}/stage` into the contract stage answers 422 `missing_fields` with what is left.
- Fill in from either side: the student submits and staff approve, or `PUT …/record/2/{deal}/contract-info`. Then the
  panel says `Гэрээний мэдээлэл бүрэн` and, once the deal's own fields are filled too, the move answers 200.
- `GET …/contract-info` also lists `stops`: why the contract waits although everything is filled in. The move answers 409
  with the same code: `choices_pending` (`test.university-*.3` and `.4` have two unanswered choices), `form_unread`,
  `form_correction`, `two_numbers` and `visa_risk` (a manager or admin passes it with `reason`).
- A corrected phone or e-mail is the one printed: approve or save it, move the deal, then read the PDF of `GET /v1/contract`.
- The new app sends `strict: true`; then a blank required question or a badly written phone, e-mail, register or
  passport number answers 422. Without it (older builds) the shared forms are accepted as before.
- A sent form adds a to-do for the deal's responsible person (`GET /admin/v1/crm/todos`); approving or sending it back closes it.
- The demo's students have made-up passport numbers, so Seoul asks only for Facebook.

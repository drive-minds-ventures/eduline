# Contract signing

At journey step 5 (`Гэрээ ба төлбөр`) the student reads the contract at `/contract` and signs it on
`/contract/sign` by typing their name and drawing a signature. A student under 18 then waits for a parent, who
co-signs in their own app. Once everyone has signed, a job builds the signed PDF copy, which both can open.

## Sub-features

- `contract-ready` a step-5 student gets `status:"ready"` with the contract's `version` and `hash`.
- `contract-sign` signing gives `signed`, or `pending_guardian` for a student under 18.
- `contract-guardian` the parent co-signs, and the student then sees `signed`. A second co-sign → 409.
- `contract-copy` the finalize job stores the signed copy (`…-signed-1.pdf` for the student alone, `…-signed-2.pdf` with the parent).
- `contract-payment-reported` `POST /v1/contract/payment-reported` sets `payment.reportedAt` and puts one message in the student's chat; again → same time, no second message; nothing due → 409.
- `contract-payment` once `signed`, `payment` (bank, account, the student's e-mail, the deal's amount; the account is the programme's, `app.payment_accounts`) shows as `Төлбөр төлөх` until staff mark the class paid or the deal is won.
- `contract-screen` `/contract` shows `БАТАЛГААЖСАН`, the parent's `ЭЦЭГ ЭХ` co-signature, and `Гарын үсэгтэй хувийг нээх`.
- `contract-scope` `?scope=training|deal` selects the training or study-abroad contract on student (`/v1/contract`, `/v1/contract/sign`), guardian (`/v1/guardian/children/<id>/contract`), and staff (`/admin/v1/students/<id>/contract`) routes. An `academy`-only student requesting `scope=deal` gets `not_ready` (or `422` when signing).

## How to get to it (user POV)

- Student: the journey's step 5, or `/contract`. There: the checkbox `Гэрээний нөхцөлтэй бүрэн танилцсан бөгөөд зөвшөөрч байна.`, then `Гарын үсэг зурах` (`Эхлээд гэрээгээ нээж уншина уу` until a Bitrix24 PDF has been opened). `/contract/sign` has the `Овог нэр` field, a signature pad with `Арилгах`, and `Гэрээ байгуулах`.
- Parent: the guardian app, `/guardian/contract/<studentId>`.

## Driving it with eduline-verify and Chrome

Preconditions:

- Baseline. `test.minor@example.com` (under 18, step 5, child of `test.guardian@example.com`) hasn't signed: `GET /v1/contract` gives `ready`.

- **Ready.** `$V api GET /v1/contract --as test.minor@example.com --save contract-before` → `status:"ready"`, `guardianRequired:true`, `contract.version` (`contract-2026-12-20`) and `contract.hash`.
- **Student signs.** `$V api POST /v1/contract/sign '{"version":"<version>","hash":"<hash>","signerName":"test Сарнай","agreed":true,"signature":{"path":"M10 20 L40 30 L80 25","width":300,"height":120}}' --as test.minor@example.com --save contract-sign` → `status:"pending_guardian"`.
- **Parent sees it.** Before the student signs, the parent's `GET` gives `status:"waiting_child"`. Get the student id from `$V api GET /v1/me --as test.minor@example.com` (`id`). Then `$V api GET /v1/guardian/children/<id>/contract --as test.guardian@example.com` → `status:"ready"`, `guardianRequired:true`.
- **Parent co-signs.** `$V api POST /v1/guardian/children/<id>/contract/sign '<same body, signerName "test Ээж">' --as test.guardian@example.com --save contract-guardian-sign` → `status:"signed"`. Repeat → HTTP 409 `already_signed`.
- **Student sees signed.** `$V api GET /v1/contract --as test.minor@example.com --save contract-after` → `status:"signed"`.
- **Signed copy.** After a few seconds, `$V psql -tAc "select signed_pdf_key from app.student_contracts where student_id='<id>'"` → `contracts/<id>/<contract>-signed-2.pdf`.
- **Screen.** Sign in as `test.minor@example.com` and open `/contract`. It shows `БАТАЛГААЖСАН`, `<date>-нд гарын үсэг зурсан`, `test Сарнай`, `ЭЦЭГ ЭХ`, `<date>-нд хамт баталгаажуулсан`, `test Ээж`, and `Гарын үсэгтэй хувийг нээх`. Save `contract-signed.jpg`.
- **Proof.** The four `.http.txt` files, the `psql` line, and the screenshot.

## Gotchas

- The signature pad can't be drawn on through the Chrome tools. Playwright can: send touch events (`Input.dispatchTouchEvent`) over the element named `Гарын үсэг зурах талбар`. Otherwise sign through the API with the same body the app sends (`signature.path` is SVG moves and lines starting with `M`, width and height 50–2000). Report the drawing itself as not driven.
- The demo shows the company's own contract, never a placeholder: the texts in `backend/internal/contractdoc/templates`, filled in with made-up details (`ТЕСТ…`). An account linked to a deal gets it as the deal's PDF (`bitrix-…`); the others, and every class, get it as text (`contract-…`). If you see the tag `Төсөл`, `[_______]` or `Demo contract`, that's a bug. The text has the date in it, so a `version`/`hash` read on another day → 409 `contract_changed`. Read it again before signing.
- Signing is once per contract: after a test run, `test.minor` stays signed until a fresh `up` (or staff void it, `POST /admin/v1/students/<id>/contract/void`).
- Without S3 the finalize job builds nothing (`signed_pdf_key` stays empty) and `/contract` has no `Гарын үсэгтэй хувийг нээх`. That's the setup, not a failure.
- `БАТАЛГААЖСАН` and `ЭЦЭГ ЭХ` are capitals only through CSS: `innerText` shows them so, the accessibility tree shows `Баталгаажсан` and `Эцэг эх`.
- Dual-enrolled students and guardians pass explicit `?scope=training` or `?scope=deal` to target the right contract; `academy`-only students receive `not_ready` (read) / `422` (sign) for `scope=deal`. See [program-switcher.md](./program-switcher.md).

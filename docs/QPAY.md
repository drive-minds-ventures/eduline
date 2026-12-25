# QPay for Eduline

See [journey fees](JOURNEY_FEES.md) for automatic demo invoices, progression and external fees. Sending the fee step from the linked student card creates an invoice and an in-app notification. There is no separate payment request action.

Manual MNT bank transfers use TRANSFER_BANK, TRANSFER_BENEFICIARY and TRANSFER_ACCOUNT in live mode. Configure all three only after accounting verifies the receiving account. Mock mode always uses demo details. Students can switch a pending mock MNT journey invoice between QR and bank transfer. Switching invalidates its old QR. In Хуулгатай тулгах, check the student and full amount against the bank statement. Enter the bank transaction ID and correct the deposit date if it differs from today in the branch’s time zone. Орлого батлах shows the amount that will be booked. Leave mismatched deposits unconfirmed. A standalone manual receipt updates cash only.

Every unpaid invoice in the responsible accountant's branch offers Хуулгатай тулгах, including invoices originally sent with a QR. Use it only for a direct bank deposit verified on the statement. For a live or sandbox QR, the API requires an explicit empty payment check before accepting the deposit. Both paths lock the same invoice. The first settlement records the ledger entry and closes the local checkout. This does not cancel an external QR at the provider. Reconcile any second real transfer separately.

## Bank-only rollout

Use `QPAY_MODE=bank` for actual statement matching. Keep `QPAY_MODE=mock` in a separate development database. Mock settlement must never touch the company ledger. Bank mode needs no merchant credentials, QR listener or QPay callback. Changing modes switches the invoice register. Never switch with outstanding balances.

1. Confirm the database has migrations 83–85. Check `BITRIX_WRITE_ENABLED=true`, the correct CRM connection, event delivery and the running jobs worker.
2. Have accounting verify `PAYMENT_BANK_NAME`, `PAYMENT_ACCOUNT_NAME`, `PAYMENT_ACCOUNT_NUMBER` and their `PAYMENT_KRW_*` equivalents. All six are required. Each invoice retains its original destination.
3. Test D2 Mongolia and D4 in MNT and D2 Korea in KRW. Confirm that a linked student gets one invoice at the fee stage, including after refresh. D2 Korea always requires a bank statement. Academy charges stay outside automatic bank billing.
4. In Санхүү → Нэхэмжлэх use Хуулгатай тулгах with the exact amount, statement ID and deposit date. The ledger and progress job commit together. A pending stage means the deposit is booked. Check CRM required fields, the original accountant's permissions and the job log. After correction, use Дахин оролдох. Never enter the deposit twice.
5. Before rollout compare existing unpaid stages against historical deposits. Resolve inconsistencies with accounting and verify contract automation, permissions and stage changes on staging.

## Where payments belong

| Area | Decision |
|---|---|
| Санхүү → Нэхэмжлэх | Review invoices by currency and match bank deposits. |
| Student profile → Төлбөр | Lists the signed-in student's invoices, bank checkout and receipts. Return from a bank app or press Төлсөн — шалгах to refresh the backend state. |
| D2 Mongolia, D2 Korea and D4 Mongolia | The signed contract links to the student's payment list. Only issue MNT charges collected by the Mongolian entity, such as approved service or mediation fees. Only the mock portal creates journey invoices on eligible sends. Seoul invoices use KRW transfers. |
| Сургалт | Step 4 links to payments for a signed, unpaid enrollment. Accounting can issue a training fee. A generic invoice cannot identify a class or prove an installment completes it. The mock links a single signed pending enrollment to its finalized CRM total and checks availability before activation. |
| Санхүү → Тайлан → cash report | Each successful QPay settlement adds a single incoming fee with method qpay, the provider payment ID as reference and invoice number in the note. Existing closed-month rules apply. Revenue by signing date and staff bonuses are separate. |
| CRM fee queue | The existing Төлсөн workflow writes cash and may trigger Bitrix24 automation. Never record the same QPay receipt again through that button or manual cash entry. Automatic linking requires a verified deal or invoice mapping and deduplication before enabling both workflows for a charge. |
| Other payments | Leave direct-to-school tuition, dorm bills, KRW charges, partner products, payroll, expenses and refunds outside this collection flow. |

## Reconciliation

In Хийх зүйл, open Нэхэмжлэх to inspect outstanding invoices and unreviewed school receipts. Filter the register by email, description, reference, deal number, branch, method, status and month. Month uses the cash posting date when available and otherwise the local invoice creation date. Excel exports the filtered rows. Mongolia and Seoul amounts stay separate. Directors can read both registers. Only the responsible branch can confirm a deposit.

The seven-day deadline exercises mock overdue filtering only. No late fee is applied. The DEMO reference is a simulated receipt and cannot be used as a tax receipt. A cash void removes it from collected totals without reopening the checkout. Escalate corrections to accounting. A changed CRM amount makes the previous checkout stale. Use a new demo deal to test another price.

The student payments screen keeps earlier tuition and dormitory receipts visible for review. New bank confirmations require no file upload. Older clients can still submit school receipts through the existing API. A Seoul accountant can inspect the file through a five-minute link and approve or return it. The student's payment history shows the review status. These external transfers never book Eduline income.

## Local test

Use a disposable local database. Test settlements create labeled cash entries in that database.
Use separate databases for test and live systems. Changing the mode filters the invoice list,
but leaves previously posted cash in the cash report.

1. In a fresh checkout without production secrets, use a new Docker project and free local ports. Set QPAY_MOCK_HOST to the computer’s private Wi-Fi address for a phone, or omit it for loopback testing. From the repository root run `QPAY_MODE=mock BITRIX_DEMO=1 QPAY_MOCK_HOST=192.168.1.20 docker compose -p eduline-payment-demo up --build` after substituting your address. The API creates the schema in the project's new test database. Never reuse a production database or real bank details.
2. In Гэрээ хүртэл, open a linked student at Бүртгэх боломжтой. Choose the applicable price in the contract flow and send it. Check Санхүү → Нэхэмжлэх and the student’s Home or Journey. Repeating the same submission should keep one invoice and one notification. Waived fees create neither.
3. Open Профайл → Төлбөр. Each pending MNT QPay mock invoice shows a QR code. Scan with a camera
   and confirm Туршилтаар төлөх on the separate checkout page. The student screen refreshes every five seconds.
   GET only displays the amount and reference. Confirmation posts a simulated payment.
   Anyone with this QR can confirm that one test invoice. Use synthetic data only.
   This is a local checkout URL and cannot transfer money in a bank app.
4. Check the student receipt, the invoice tab (refreshes every five seconds while pending)
   and the cash report for the Ulaanbaatar payment date (refreshes every 15 seconds).
   Compare the provider reference and amount. The mock prefix identifies test money.
5. Run `go test ./internal/modules/finance -run 'QPay|MerchantCallback'` from backend with
   TEST_DATABASE_URL pointing to a disposable Postgres. The tests use a real router and
   database, including a local HTTP transport standing in for Merchant V2.

## Server settings

| Name | Value |
|---|---|
| QPAY_MODE | off (default), bank (manual statement matching), mock (dev/test only), sandbox (outside prod), live (prod only) |
| QPAY_MOCK_ADDR | Separate mock-only listener, default 127.0.0.1:55811. For phone testing run the API on the host with its private Wi-Fi IPv4 and port, e.g. 192.168.1.20:55811. Use the same trusted Wi-Fi on both devices and allow the checkout listener. Restart after address changes. Docker uses QPAY_MOCK_HOST for both the published address and the checkout URL. It defaults to loopback. |
| QPAY_CLIENT_ID | Merchant ID for the chosen environment |
| QPAY_CLIENT_SECRET | Matching secret, backend only |
| QPAY_INVOICE_CODE | Invoice code assigned to that merchant |
| QPAY_CALLBACK_ORIGIN | Public HTTPS origin of this Go API without a path or trailing slash |

Restart or recreate the backend after changing settings. Credentials stay out of both clients.
The [Merchant V2 API](https://developer.qpay.mn/mn/docs/merchant) uses the sandbox or live
merchant host selected by mode. Configure inbound HTTPS POST to `/webhooks/qpay/{key}`.
The opaque key is unique per invoice. Redact these paths in access logs. The webhook
accepts no app session and trusts no payment data in the notification. Only the backend
calls [payment/check](https://developer.qpay.mn/mn/docs/merchant/post-v2-payment-check)
using its stored provider invoice ID. Student refresh can also check CRM eligibility.

## Before enabling a real QPay merchant

Test with actual sandbox credentials, a public callback and bank apps on iOS and Android.
Verify the merchant's QR and link format, payment date, exact MNT amount, callback retries
and reconciliation against the merchant statement. Confirm that a replay leaves one cash row.
The handler requires one PAID result and rejects inconsistent or missing details. An unsuccessful
check returns an error and leaves the invoice pending. Investigate missing callbacks or uncertain
invoice creation with the merchant before reissuing. No background provider polling is performed.
Refunds, automatic reversals, e-receipts, partial payments and automatic CRM confirmation are outside
this version. A cash void is an accounting adjustment and does not refund the bank transfer.

### Recovering a bank invoice

Keep production on `QPAY_MODE=off` until the bank rollout checks pass. Apply migration 00097 before deploying the API. Release the student changes in the next app build. Do not publish them as an OTA from main.

For a changed price or deferred Seoul fee, correct the CRM record first. Under Санхүү → Нэхэмжлэх, the responsible branch accountant can choose **Цуцалж шинэчлэх** on an unpaid automatic bank invoice. The old reference stops accepting deposits immediately. The worker checks the current fees and issues a new reference only if a fee is still due. Refreshing payments also runs this check. If the replacement is missing, check the sync job and student linkage before recording cash.

For a deposit matched to the wrong student, a different authorized accountant must void the ledger entry with a reason. The old receipt stays in history. Match its statement ID to the correct invoice. Review any CRM transition already applied to the wrong student separately. Voiding cash does not roll back a CRM stage.

GET and POST callbacks both require the invoice capability and use server-side payment verification. Confirm the delivery method and retry behavior with QPay in sandbox before enabling merchant checkout.

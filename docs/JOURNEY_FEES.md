# Student payments by journey

This is a map of repository rules for local testing. The amounts below come from the CRM export, pricing migrations and email templates. Check external invoices and current provider charges before collection.

## Eduline fees

In local mock mode the admin stage submission issues the invoice immediately for a linked student. D2 Mongolia and D4 simulate the contract automation into the payment stage. D2 Korea issues the KRW invoice on contract send. Contract confirmation unlocks bank instructions. Only Seoul accounting or an authorized admin can match a statement and record payment. No QPay QR or automatic settlement is available for this journey. Training requires a signed enrollment and the finalized total. The first invoice creates one in-app notification without external push. An already-open Home or Journey checks for new mock invoices every ten seconds.

| Journey | When requested | Amount source | Successful demo payment |
|---|---|---|---|
| D2 Монгол | Phone step 5, CRM 4.2 C7:EXECUTING | Contract type 1837 one school or 1841 training student = ₮0, 1839 two schools = ₮385,000, 2109 two schools = ₮770,000, 2875 promotion = ₮330,000 | C7:WON, then the demo's selected-school automation |
| D2 Монгол | Visa step 2.3 DT1046_31:PREPARATION, approved visa, no paid date | 2585 standard = ₮990,000, 2587 discounted = ₮495,000, 2589 waived = ₮0 | Record date, then 2.4 tickets and entry guidance |
| D2 Солонгос | Phone step 5, CRM 4.2 C9:PREPAYMENT_INVOICE, or deferred C9:WON with no paid date | Final KRW deal total. Contract pricing uses ₩0, ₩100,000 or ₩300,000 per school and program. First paid school at full price, subsequent paid schools at half, then the contract discount. | KR accounting matches a demo bank deposit, records the Seoul payment date and confirms C9:WON. Deferred deals remain confirmed. |
| Хэлний бэлтгэл | Phone step 5, CRM 4.2 C5:PREPAYMENT_INVOICE | 1683 standard = ₮330,000 less the deal discount. 1685 promotion and 1687 training student = ₮0. | C5:WON, then language-school processing |
| Хэлний бэлтгэл | Visa 2.3 DT1042_21:PREPARATION | 1991 standard = ₮1,650,000, 1711 four months = ₮1,237,500, 1705 GPA = ₮1,150,000, 1707 family = ₮850,000, 1713 six months or 1717 promotion = ₮825,000, 1709 relatives = ₮500,000, 1703 or 1715 waived = ₮0 | Mark paid (2147), then 2.4 visa application |
| Сургалт | Phone step 4, C3:UC_OQQN2T with one signed, pending, unpaid enrollment | Use the finalized CRM MNT total. Demo assumes the generated-invoice marker Y or the current stage code and uses opportunity. The exported rules do not establish a universal class price. | Record paid_at, check eligibility and activate the class, then C3:WON |

The office changes prices itself in the dashboard's Үнэ: the D2 Солонгос fee steps, the agency fee's packages and the contract price list. The amounts in this table are what they start from. A contract keeps the price it was signed at.

Pricing sources include migrations 00042, 00046 and 00107, crm/contract_fee.go and docs/bitrix-architecture/enum-options.csv. Admin quickFields.ts tracks the two agency fees. Triggers 133 and 57 define the transitions. The agency fee is due three working days after acceptance (D2 Mongolia) or after the visa code or invitation (D4).

## Separate payments and other journeys

| Journey | Point | How to determine the charge |
|---|---|---|
| D2 Монгол | Online registration 1.2.2, tuition 1.6, dorm registration 1.7 | Email 1046-589-0 quotes ₩50,000–150,000 for online registration. Use the actual school invoice per school. Dorm registration alone does not establish a charge. |
| D2 Солонгос | Online registration 2.2.2, selected school 2.4.1 then chosen-school payment 3.1, visa change 3.2 | Tuition is school-specific. Count the selected-school tuition only once. Email 1050-617-0 gives preliminary visa change figures of ₩135,000 in person or ₩119,000 online. |
| Хэлний бэлтгэл | School registration 1.2, tuition 1.5 and dorm 1.9 | School-issued amounts and deadlines. Payment methods include Flywire and single-use school accounts. |
| D2 Монгол and D4 | Visa submission 2.2 and 2.4 respectively | The export lists USD 60 and ₮57,000 for embassy and KVAC. These are checklist entries. |
| D2 Монгол and D4 | Optional Korean number, processes 37 and 47 | Use the individual connection fee and provider instructions if requested. No fixed amount established. |
| Сургалт | Level renewals | CRM class 1062 has a monthly fee. The deal offers monthly, quarterly, six- and twelve-month schedules. Require a new confirmed billing period and amount before recurring charges. |
| Other | Guardian, consultation, documents, assessment, alumni, refunds, partners, travel | No separate mandatory Eduline fee established. Translation, notarization, travel and partner charges require their own evidence. A bank balance requirement is not a payment. |

## Testing and rollout

Use an isolated database with APP_ENV=dev, BITRIX_DEMO=1, QPAY_MODE=mock and WORKER_INLINE=true. The portal lives in one process. Link the student's contact and deal to the demo records. Home, Journey and Payments refresh the student's own fees. Stage events can also request reconciliation. The finance test TestJourneyBilling creates its own fixtures. Run it with a disposable TEST_DATABASE_URL from backend using go test ./internal/modules/finance -run 'TestJourneyBilling|TestBankReceipt' -count=1.

The demo supports one full fee per source item. Waived and unresolved amounts do not issue a payment. A changed stage or amount blocks settlement of a stale QR. Reissue, installments, external invoice verification and production workflow transitions are not implemented. Use a fresh demo DB after resetting the in-memory portal. The simulated payment ledger and job queue persist across API restarts.

The demo cannot write to the live portal. Before rollout, map a stable issued invoice ID and signed enrollment to each source, replace the demo-only adapter with an authorized backend integration, verify existing CRM automation and reconcile with any manual receipts. A real payment must remain recorded even when progression needs review. Never use a phone request as authority to move a live CRM stage.

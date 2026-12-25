# Eduline Bitrix24 field dictionary — student app

24 Nov 2026 · Cyberio

This is a map of every Bitrix24 field the student app could touch: what it holds, where it lives, and whether the app should show it, collect it, or never see it. It covers the contact, 6 deal pipelines and 8 smart processes on eduline.bitrix24.com. It was read from the live portal on 24 Nov 2026.

> Source: Claude Docs "Eduline Bitrix24 field dictionary — student app" (https://claude.ai/code/artifact/c559af72-6369-4132-809a-3890ca0c16c2), saved here on 2026-11-24. Machine-readable copy: `shared/portal.generated.json` in the edulineteam repo.

## How to read this

A student is one contact. Each service they buy is a deal in one pipeline. Once they sign, a robot creates a smart process (SPA) item that tracks the paperwork. The app joins all of these through the contact ID.

| Entity | entityTypeId | Field code in REST | Doc template placeholder | What it is |
| --- | --- | --- | --- | --- |
| Contact | 3 | `UF_CRM_1779882720` | `{ContactUfCrm1779882720}` | The student |
| Company | 4 | `UF_CRM_…` | `{CompanyPhone}` | Used as the parent or guardian on contracts |
| Deal | 2 | `UF_CRM_1785406192` | `{UfCrm1785406192}` | One enquiry or sale, in a pipeline (category) |
| SPA 1042 Хэлний бэлтгэл (D4) | 1042 | `ufCrm9_1787655637` | `{UfCrm91787655637}` | Language-programme paperwork after signing |
| SPA 1046 Үндсэн анги (mn) | 1046 | `ufCrm11_…` | `{UfCrm11…}` | Degree paperwork, students applying from Mongolia |
| SPA 1050 Үндсэн анги (kr) | 1050 | `ufCrm13_…` | `{UfCrm13…}` | Degree paperwork, students applying from Korea |
| SPA 1038 Сургалт | 1038 | `ufCrm7_…` | — | Language course students (levels 1–6) |
| SPA 1056 Их сургуулийн мэдээлэл | 1056 | `ufCrm15_…` | — | University admissions calendar (one item per school and intake) |
| SPA 1062 Сургалтын анги | 1062 | `ufCrm17_…` | — | Course classes and seats |
| SPA 1068 Эдүлайн оюутнууд | 1068 | `ufCrm19_…` | — | Alumni: students now studying in Korea |
| SPA 1072 University App Choices | 1072 | — | — | Unused. Planned to be replaced by 1056 |

Rules that trip people up:

- Deals and contacts use `crm.deal.*` / `crm.contact.*` with codes like `UF_CRM_1785406192`. SPA items use `crm.item.*` with camelCase codes: `UF_CRM_9_1787655637` becomes `ufCrm9_1787655637`.
    - Named SPA fields camel-case fully: `UF_CRM_15_MATCH_KEY` becomes `ufCrm15MatchKey`.
- List fields (type `iblock_element`) store a numeric element ID, not a name. Each school slot has its own list, so Hanyang Seoul is 147 in slot 1, 221 in slot 2 and 279 in slot 3. Never compare IDs across slots. See [School lists](#school-lists).
- Enumeration fields also store an ID. Read the labels from `crm.deal.fields` (or `crm.item.fields`) and cache them.
- Labels marked (ашиглалтаас гарах) are being retired. Don't build on them.
- Machine-readable copy: `shared/portal.generated.json` in the edulineteam repo holds every field with type, label and options. Regenerate it from a fresh export when fields change.

## Integration architecture

The app should never hold a Bitrix24 webhook or call Bitrix24 directly. A small student API in between holds the secret. It decides which fields a student may see or change, and it turns Bitrix24 events into push notifications.

- **Identity.** Store the student's contact ID against their app account when they first log in (match on phone or email, then confirm with staff). A new contact field "Student app ID" would let staff see the link from Bitrix24. It does not exist yet.
- **Reading a student.** Get the contact. Then list deals with `filter[CONTACT_ID]` and SPA items with `filter[contactId]` for 1042, 1046, 1050 and 1038. Deals and SPA items are not linked to each other (no `parentId2`), so join them on the contact. SPA items in 1042, 1046 and 1050 link to their university row through `parentId1056`.
- **Writing.** Write only fields on the allowlist in [Student app integration map](#student-app-integration-map). Never move a stage from the app. Stage moves fire robots that add products, generate contracts and send emails. Set a field instead, and let staff or a robot move the stage.
- **Events.** Register an outbound webhook for `ONCRMDEALADD`, `ONCRMDEALUPDATE`, `ONCRMCONTACTUPDATE`, `ONCRMDYNAMICITEMADD` and `ONCRMDYNAMICITEMUPDATE`. Events carry only the ID and entity type, so re-fetch the record. Check the `application_token` on every call. The edulineteam worker already receives these at `/events`. The student API should register its own outbound webhook rather than share that one.
- **Robot webhooks.** For a moment the student must hear about (visa issued, school result), add a "Webhook" robot on that stage that calls the student API. The suggested stages are in the integration map.
- **Files.** File fields return download links that need Bitrix24 auth. Proxy them through the API, and upload through it too.
- **Secrets.** A webhook URL is a password. Keep it in server secrets, never in the app bundle or the repo. The current inbound webhook has been exposed before and should be rotated.

## Pipelines and stages

The app should show the deal stage until the contract is signed, then switch to the SPA item. A robot creates the SPA item when the deal reaches WON. Full stage IDs are on the Stage reference tab (of the source doc).

| Pipeline | Stage ID prefix | Creates at WON | Notes for the app |
| --- | --- | --- | --- |
| C1 CUSTOMER CENTER | `C1:` | — | Calls and chats. Not student-facing |
| C3 СУРГАЛТ | `C3:` | 1038 item at the chosen level; seat count in 1062 goes up | Course students |
| C5 ХЭЛНИЙ БЭЛТГЭЛ | `C5:` | 1042 item, category 19 | 4.1 generates the contract |
| C7 ҮНДСЭН АНГИ (mn) | `C7:` | 1046 item, category 25 | WON is a Workflow Designer template (ID 355). 4.1 generates the contract |
| C9 ҮНДСЭН АНГИ (kr) | `C9:` | 1050 item | 4.1 builds the school text and the contract |
| 1068 ЭДҮЛАЙН ОЮУТНУУД | `DT1068_61` to `_67` | — | Alumni by degree level (college, bachelor, master, doctor) |

Stage IDs look like `C9:EXECUTING` for deals and `DT1042_19:UC_RSS1BZ` for SPA items (`DT<entityTypeId>_<categoryId>:<code>`). Show the stage name, not the ID. Each stage has a semantics value: process, success or failure. Use it to tell "still going" from "done" or "stopped".

## App use values

The App use column means the same thing in every table:

- **Show**: the student may see it.
- **Collect**: the student may enter or edit it.
- **Staff**: internal, so leave it out.
- **Robot**: set by automation, so read it only.
- **Never**: sensitive. Not even the API should return it.
- **Retiring**: being removed. Don't use it.

## Contact fields

The contact is the student's profile and the app's login anchor. Two of its custom fields are identity numbers that must never reach the app.

| Field | Label | Type | App use | Note |
| --- | --- | --- | --- | --- |
| `NAME` / `LAST_NAME` | First name / last name | string | Collect | Latin spelling |
| `UF_CRM_1788076462` | Нэр /крилл/ | string | Collect | Cyrillic first name. Printed on D4 contracts |
| `UF_CRM_1788076480` | Овог /крилл/ | string | Collect | Cyrillic last name |
| `PHONE` | Phone (multi) | multifield | Collect | Use it to match the login. Contracts print the first one |
| `EMAIL` | E-mail (multi) | multifield | Collect | Use it to match the login |
| `IM` | Messenger | multifield | Staff | Open Channel links (Facebook, Instagram), not a readable name |
| `ADDRESS` | Address | address | Collect | Printed on the guarantee annex |
| `UF_CRM_1788404690` | Хүйс | enumeration | Collect | Эрэгтэй / Эмэгтэй |
| `UF_CRM_1779882699` | Хамгийн сүүлд төгсөн сургуулийн нэр | string | Collect | Last school attended |
| `UF_CRM_1779882709` | …голч дүн | string | Collect | Last school GPA |
| `UF_CRM_1788611335` | Сургалтын төвийн түвшин | enumeration | Show | Highest course level finished (1–6) |
| `UF_CRM_1779882720` | Регистрийн дугаар | string | **Never** | National ID number |
| `UF_CRM_1779882735` | Гадаад пасспортын дугаар | string | **Never** | Passport number |

**Parent or guardian.** Contracts print the linked company's `PHONE` and `IM` as the guardian's contact details ("Асран хамгаалагчийн утас"). If the app collects guardian details, write them to the company linked to the deal, not to the contact.

## Deal fields

A deal holds what the student told us before signing: background, school choices, fees and contract links. Most of these fields should only show in the app. The student's own background and language scores are the main fields worth collecting, and the four visa and family fields must never leave Bitrix24.

The Pipelines column lists the deal pipelines whose card shows the field (— means it isn't on any card). A student often has several deals, one per pipeline. Use the deal in the pipeline that matches the programme they signed for.

### Enquiry (C1 Customer Center)

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1779951654` | Лавлагааны төрөл | enum | C1 | Staff | Хэлний бэлтгэл; Үндсэн анги; Сургалтын төв; Сөүл салбар … |
| `UF_CRM_1779951697` | Хэлний бэлтгэл | enum | C1 | Staff | Enquiry topic |
| `UF_CRM_1779951728` | Үндсэн анги | enum | C1 | Staff | Enquiry topic |
| `UF_CRM_1779951760` | Сөүл салбар | enum | C1 | Staff | Enquiry topic |
| `UF_CRM_1779951784` | Сургалтын төв | enum | C1 | Staff | Enquiry topic |
| `UF_CRM_1779951833` | Гомдол/санлын төрөл | enum | C1 | Staff | Complaint or suggestion type |
| `UF_CRM_1779886499` | Мэдээллийн эх сурвалж | enum | C3, C5, C7 | Staff | Facebook; Instagram; Website; Google хайлт … |
| `UF_CRM_WEBFORM_PARTICIPATION_FORMAT` | Event format | enum | — | Staff | Virtual (online); In-person; recorded stream |
| `UF_CRM_1779887818` | Хэрэглэгчийн төрөл | enum | — | Staff | Энэ жил ЕБС төгсөх сурагч; Сурагч; Оюутан … |
| `UF_CRM_1779886415` | Хэрэглэгчийн төрөл | enum | C3, C7 | Staff | 6-9-р анги; 10-11-р анги; 12-р анги … |
| `UF_CRM_1781509553` | Сурагчийн төрөл | enum | — | Staff | Same options as above |
| `UF_CRM_1778687161` | Сургууль | enum | — | Staff | Ахлах дунд анги; Бага анги |
| `UF_CRM_1782110589` | Анги | enum | C3 | Staff | 10-р; 11-р; 12-р анги |
| `UF_CRM_1782214312` | Бүртгүүлж буй хот | enum | C7 | Staff | Улаанбаатар; Эрдэнэт |

### Student background and language level

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1785636873` | Ажил эрхлэлтийн байдал | enum | C5, C7 | Collect | ЕБС сурагч; 2027 онд ЕБС төгсөх сурагч … |
| `UF_CRM_1782214436` | Хамгийн сүүлд сургууль төгссөн он | number | C7 | Collect | Year of last graduation |
| `UF_CRM_1785636985` | …төгссөн сургуулийн голч дүн | string | C7 | Collect | GPA |
| `UF_CRM_1779949908` | Д4 - Хамгийн сүүлд сургууль төгссөн он | string | C5 | Collect | D4 version of the year field |
| `UF_CRM_1785635263` | Бүртгүүлж байсан эсэх | enum | — | Collect | Бүртгэлтэй; Бүртгэлгүй |
| `UF_CRM_1785635314` | Оюутны дугаар | string | — | Collect | Student ID at a Korean language school |
| `UF_CRM_1785635679` | Сурч буй сургуулийн нэр | string | — | Collect | |
| `UF_CRM_1785635841` | Хэлний бэлтгэлийн левел | number | — | Collect | |
| `UF_CRM_1779951046` | Сурч буй хэлний бэлтгэлийн сургуулийн нэр | string | C9 | Collect | |
| `UF_CRM_1779951119` | Хэлний бэлтгэлийн одоо сурч буй лэвэл | enum | C9 | Collect | 1–6 |
| `UF_CRM_1779951164` | Анх ирэхдээ зуучлуулсан компани | enum | C9 | Collect | Эдүлайн; Next Education; ITOP Edu … |
| `UF_CRM_1779950008` | Сурч байгаа/байсан сургалтын төвийн нэр | enum | C7 | Collect | Eduline; Molly class; Боломж … |
| `UF_CRM_1781508962` | Солонгос хэл сурч байсан эсэх | enum | — | Collect | Тийм; Үгүй |
| `UF_CRM_1781509502` | Хаана сурч байсан бэ? | enum | — | Collect | Course provider list |
| `UF_CRM_1781509526` | Суралцсан хугацаа | enum | — | Collect | 1 сар … 1 жилээс дээш |
| `UF_CRM_1781509706` | Солонгос хэл сурч байгаа зорилго | enum | — | Collect | Learning goal |
| `UF_CRM_1785657228` | Хэлний оноотой эсэх | list | — | Collect | List 53. The API user can't read this list |
| `UF_CRM_1785636278` | Хэлний оноо | string | C7, C9 | Collect | Free-text score |
| `UF_CRM_1785636401` | Хэлний оноогүй | enum | C9 | Collect | Plan if there is no score yet |
| `UF_CRM_1795355454` | TOPIK түвшин | enum | C7, C9 | Collect | 1–6 |
| `UF_CRM_1795355675` | IELTS оноо | enum | C7, C9 | Collect | 4.0, 4.5 … |
| `UF_CRM_1795355714` | TOEFL оноо | number | C7, C9 | Collect | |
| `UF_CRM_1795355741` | Бусад хэлний оноо | string | C7, C9 | Collect | |
| `UF_CRM_1779950507` | Хэлний шалгалт өгөх эсэх | enum | — | Collect | Which test they plan to take |
| `UF_CRM_1779950555` | Сонирхож буй сургууль | enum | C7 | Collect | Kind of school wanted (Top 5, scholarship, Seoul …) |
| `UF_CRM_1779950590` | Сонирхож буй мэргэжил | string | C7 | Collect | Major of interest |
| `UF_CRM_1782214266` | Хаанаас бүртгүүлж байгаагаа сонгох | enum | — | Collect | Монгол-оос; Солонгос-оос |
| `UF_CRM_1785138229` | Хаанаас бүртгүүлж байгаа вэ? | enum | — | Collect | Duplicate of the field above. Confirm which one is live |
| `UF_CRM_1779949968` | Д2 - Хэлний оноотой эсэх (ашиглалтаас гарах) | enum | C7 | Retiring | |
| `UF_CRM_1779950437` | Хэлний оноотой эсэх (ашиглалтаас гарах) | enum | C9 | Retiring | |
| `UF_CRM_1795068345` | Хэлний онооны төрөл (ашиглалтаас гарах) | enum (multi) | C7, C9 | Retiring | Replaced by the TOPIK / IELTS / TOEFL fields |

### Visa and family history

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1779887855` | БНСУ -руу ямар нэг төрлийн виз мэдүүлж байсан эсэх | enum | C5, C7 | **Never** | Past Korean visa applications and refusals |
| `UF_CRM_1779949846` | Эцэг/эх өмнө нь Солонгос улсад хууль бусаар оршин сууж байсан эсэх | enum | C5, C7 | **Never** | Parents' immigration status |
| `UF_CRM_1792212830688` | Эцэг эх, асран хамгаалагч нь … G1 … хүсэлт гаргаж байсан эсэх | enum | C5, C7 | **Never** | G1 visa history |
| `UF_CRM_1779031367` | Гар үүсэл | enum | — | **Never** | Ethnicity |

### School choices (C7, C9)

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1785657202` | Элсэн орох хөтөлбөр | list | C7, C9 | Show | List 61: Бакалавр 717, Магистр 719 … |
| `UF_CRM_1785654583` | Элсэлтийн он | list | C5, C7, C9 | Show | List 47 |
| `UF_CRM_1785654620` | Элсэлтийн улирал | list | C5, C7, C9 | Show | List 49 |
| `UF_CRM_1788675680` | Элсэн орох хэлний сонголт | list (multi) | C7, C9 | Show | List 63 |
| `UF_CRM_1785406192` | Сонгосон сургууль | list | C7, C9 | Show | Slot 1, list 37. Agreed with the consultant (see the note below the table) |
| `UF_CRM_1785639619` | 2 дахь сургууль сонгох | list | C7, C9 | Show | Slot 2, list 39. 987 = Сургууль сонгоогүй (none) |
| `UF_CRM_1785639651` | 3 дахь сургууль сонгох | list | C7, C9 | Show | Slot 3, list 41 |
| `UF_CRM_1785639689` | 4 дэх сургууль сонгох | list | — | Show | Slot 4, list 43 |
| `UF_CRM_1785639714` | 5 дахь сургууль сонгох | list | — | Show | Slot 5, list 45 |
| `UF_CRM_1795444427` | 1 дэх сургуулийн нэр (Бусад) | string | — | Collect | Required when slot 1 = Бусад (217) |
| `UF_CRM_1795444442` | 2 дахь сургуулийн нэр (Бусад) | string | — | Collect | Required when slot 2 = Бусад (1441) |
| `UF_CRM_1795444453` | 3 дахь сургуулийн нэр (Бусад) | string | — | Collect | Required when slot 3 = Бусад (335) |
| `UF_CRM_1795444464` | 4 дэх сургуулийн нэр (Бусад) | string | — | Collect | Required when slot 4 = Бусад (393) |
| `UF_CRM_1795444477` | 5 дахь сургуулийн нэр (Бусад) | string | — | Collect | Required when slot 5 = Бусад (451) |
| `UF_CRM_1789722943` … `UF_CRM_1789723054` | 1–5 дахь мэргэжил | string | C7, C9 | Show | Major per slot: …2943, …2957, …2976, …3007, …3054 |
| `UF_CRM_1795352324` … `UF_CRM_1795352431` | 1–5 дахь сургуулийн элсэх хэл | list | C7, C9 | Show | Admission language per slot, list 63: …2324, …2351, …2374, …2400, …2431 |
| `UF_CRM_1795359989` | Гэрээний сургуулиуд | string | — | Robot | Built at C7 and C9 stage 4.1 from the five slots, with Бусад names. Use it as the display text |
| `UF_CRM_1789384615498` | 1 дэхь сургуулийн мэргэжил (ашиглалтаас гарах) | string | C7 | Retiring | |

> **App school choices (2026-12-14).** The student picks up to three universities applying from Mongolia, five from Korea, in the app; they are kept in
> Eduline's database (`app.student_school_choices`), never written by the student. When the consultant approves one
> on the student's card in the dashboard, the API writes it into the deal's first free slot (school, the programme
> as the slot's major, or Бусад + the name field), as that staff member. Only before 4.1 Гэрээ байгуулах: robots
> 349/413 build the contract from the slots there, and 355/415 create the university items at WON. See
> `backend/internal/modules/crm/school_choices.go`.

### Language programme (C5)

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1787655271` | D4 Сонгосон сургууль | list | C5 | Show | List 55. The list has no Бусад option |
| `UF_CRM_1792221807` | Эдүлайн - Хэлний бэлтгэлийн сургууль | list | C9 | Show | List 55. The language school a Seoul student came from |
| `UF_CRM_1788694430` | Оюутны авсан тэтгэлэг | list (multi) | C5 | Show | List 65: scholarships |
| `UF_CRM_1782112991` | Барьцаа төлбөр | money | — | Show | Deposit amount |
| `UF_CRM_1788509955192` | Бүртгэх боломжгүй шалтгаан | enum | C7 | Staff | Why the student can't register |
| `UF_CRM_1782113268` | Данс | string | — | **Never** | Bank account for the deposit refund |
| `UF_CRM_1782113338` | Банк | enum | — | **Never** | Bank for the deposit refund |

### Course (C3)

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1781515601` | Тохирсон түвшин | enum | C3 | Show | Placed level: 1-A, 1-B, 2-A … |
| `UF_CRM_1791257294968` | Сонгосон сургалтын анги | string | C3 | Show | Class code |
| `UF_CRM_1791257905674` | Суудал баталгаажсан эсэх | enum | C3 | Show | Seat confirmed |
| `UF_CRM_1791776987` | Сургалтын цаг | list | C3 | Show | List 57: class times |
| `UF_CRM_1791265298` | Хичээл эхлэх өдөр | date | C3 | Show | Start date |
| `UF_CRM_1791265335` | Сарын төлбөр | money | — | Show | Monthly fee |
| `UF_CRM_1782108767` | Сургагч багш | employee | C3 | Show | Teacher. Name only |
| `UF_CRM_1791775656` / `UF_CRM_1791776373` / `UF_CRM_1791774372` | … - Auto (class type, branch, class) | list | C3 | Robot | Filled from SPA 1062 (lists 69, 71, 67) |
| `UF_CRM_1791265134` … `UF_CRM_1791265239` | КОД … (5 fields) | string | — | Robot | Parts of the class code |
| `UF_CRM_1779886441`, `UF_CRM_1779886465`, `UF_CRM_1779886547`, `UF_CRM_1782113193`, `UF_CRM_1791270337914`, `UF_CRM_6A98C41D66BDC`, `UF_CRM_1788397256834`, `UF_CRM_1783302755`, `UF_CRM_1783302810`, `UF_CRM_1786525641868` | Older class type, level, time, branch, start and payment-frequency fields | enum / date | — | Staff | Not on any card. Superseded by the SPA 1062 fields above |

### Fees and payment

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1787840057199` | Бүртгэлийн хураамжийн төрөл | enum | C5 | Show | Үндсэн - 330,000₮; Урамшуулалтай - 0₮; Сургалтын төвийн суралцагч - 0₮ |
| `UF_CRM_1787839771845` | Бүртгэлийн хураамж | money | — | Show | |
| `UF_CRM_1789377157591` | Д2 - Бүртгэлийн хураамжийн төрөл | enum | C7 | Show | 1 сургууль - 0₮; 2 сургууль - 385,000₮; 2 сургууль - 770,000₮ … |
| `UF_CRM_1795152318460` | Бүртгэлийн хураамжийн төрөл KR | enum | C9 | Show | Төлбөртэй; Үнэгүй; Урамшуулал |
| `UF_CRM_1795152770637` | Хөнгөлөлт % (Урамшуулал) | number | C5, C9 | Show | Discount %. Robots apply it to the product rows |
| `UF_CRM_1789181770267` | Бүртгэлийн хураамж төлсөн өдөр | date | C9 | Show | Registration fee paid on |
| `UF_CRM_1789181792644` | Сургуулийн онлайн бүртгэлийн хураамж төлсөн өдөр | date | — | Show | School application fee paid on |
| `UF_CRM_1795349329275` | Хураамж нэмэгдсэн | checkbox | C5 | Robot | Fee row added |
| `UF_CRM_1795422860` | (price helper) | number | — | Robot | Used by the 300k/150k school-price robots in C9 |

The deal's own `OPPORTUNITY` (total) and product rows (`crm.deal.productrows.get`) are what the student owes. Show the total and the rows. Don't recalculate them in the app.

### Contract and integration links

| Field | Label | Type | Pipelines | App use | Options / note |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1795160647816` | Гэрээ баталгаажуулах холбоос | string | C9 | Show | Link the student opens to confirm the contract |
| `UF_CRM_1795160679776` | Гэрээний холбоос | string | C9 | Show | Link to the generated contract |
| `UF_CRM_1795160621745` | Гэрээ баталгаажсан эсэх | enum | C9 | Robot | Тийм; Цуцалсан. Set when the contract is confirmed |
| `UF_CRM_1795160668496` | Гэрээ баталгаажуулсан огноо | date | C9 | Robot | Confirmation date |
| `UF_CRM_1795011715` | Бүртгэлийн формын холбоос | string | C1 | Robot | Registration form link from eduline-forms |
| `UF_CRM_1782108610` / `UF_CRM_1782108636` | Гэрээ эхлэх / дуусах хугацаа | date | C3 | Show | Contract start and end dates |
| `UF_CRM_1785660288` | Хариуцсан зөвлөх | employee | C7, C9 | Show | Consultant. Name and photo only. `ASSIGNED_BY_ID` is the responsible staff member |
| `UF_CRM_1790518341559` | Гэрээ байгуулах төрөл | enum | — | Staff | Online or office signing |
| `UF_CRM_1790060023414` / `UF_CRM_1793610609547` | Зөвлөгөө авсан өдөр | date | C5 / C7 | Staff | Consultation dates |

The signed contract file itself comes from the document generator (`crm.documentgenerator.document.list` filtered by the deal). Show its PDF link, not the template.

## Smart process fields

After signing, the SPA item is the student's to-do list. Its fields fall into six repeating kinds, and the app needs a pattern for each kind rather than for each field. The tables below list the fields that matter for each SPA. Every field is on the Field reference tab (of the source doc).

| Kind of field | How to spot it | App use | How to show it |
| --- | --- | --- | --- |
| Document checklist | boolean, label is a document name (АПОСТИЛЬ, Гадаад пасспорт …) | Show | A checklist of documents still to bring. Staff tick them |
| Milestone status | Label starts with ⭐ or ❤️, enum or date | Show | A progress timeline. These are the moments to notify |
| Deadline | date copied from the 1056 university row | Show | Upcoming dates, soonest first |
| Student upload | file, label "Оюутны илгээсэн материал" or a receipt | Collect | Upload through the API. These fields are multi-file, so append and don't overwrite |
| Staff file | file: invitation, invoice, admission letter | Show | Download through the API |
| School and intake | iblock_element lists 37–45, 47, 49, 55, 61, 63 | Show | Resolve labels from the lists. Add the Бусад name field |

### 1042 Хэлний бэлтгэл (D4): 142 fields, 40 of them checklist items

| Field | Label | App use | Note |
| --- | --- | --- | --- |
| `ufCrm9_1787655637` + `ufCrm9_1795444592` | Сонгосон сургууль + Бусад сургуулийн нэр | Show | List 55 |
| `ufCrm9_1787546589`, `ufCrm9_1788071172`, `ufCrm9_1787546688`, `ufCrm9_1788697631068` | Programme, intake year, season, ээлж (round) | Show | |
| `ufCrm9_1788075919` | Суралцуулах гэрээний дугаар | Show | Contract number |
| `ufCrm9_1790840119624`, …`1790853128642`, …`1790853995437`, …`1788694781584`, …`1790869036126` | Documents complete, online registration, interview, school result, dorm registration | Show | Milestones |
| `ufCrm9_1790878221624`, …`1790884563395`, …`1790878470090`, …`1790885173167`, …`1790891881935` | Visa documents done, applied on, visa result, issued on, left for Korea | Show | Milestones |
| `ufCrm9_1789392201838` … `ufCrm9_1789396770522`, `ufCrm9_1788164093316` | Documents, registration, interview, tuition, dorm, pickup decision, dorm move-in, border entry, class start, level test, interview schedule | Show | Deadlines |
| `ufCrm9_1788082672`, …`1788082690`, …`1788082718`, …`1790891565250` | Flight date and time, flight number, airport pickup, SIM card | Show, or Collect for the yes/no choices | |
| `ufCrm9_1787547073`, …`1790879270969`, …`1787827741481`, …`1787827811776`, …`1789659049404`, …`1789658306997` | Student documents, visa documents, tuition receipt, dorm receipt, TOPIK certificate, signed dorm rules | Collect | Uploads |
| `ufCrm9_1787827666520`, …`1787827791660`, …`1787829180581`, …`1788082864`, …`1790879301988` | Tuition invoice, dorm invoice, school invitation, flight ticket, scholarship proof | Show | Staff files |
| `ufCrm9_1790892350930`, semester fields …`1790892204605` … …`1790893454772` | Current level; semesters 1–4 passed, attendance, grade, note | Show | Category 43 (in Korea) |
| `ufCrm9_1787908663068`, …`1789671498060`, …`1790883872247`, …`1790880587329` | Agency fee type, scholarship type, fee paid, payment method | Show | |
| `ufCrm9_1789392827330`, `ufCrm9_1789391844` | D4 UNIVERSITY ID, link to the 1056 row | Robot | Join keys |
| `ufCrm9_1790892467346`, …`1790892501690`, …`1787832157192` | ОЮУТНЫ СТАТУС, collateral status, collateral contract file | Staff | |
| `ufCrm9_1788074866` | Нэвтрэх нэр, нууц үг | **Never** | The school portal login and password |
| `ufCrm9_1788076044` … `ufCrm9_1788077013` (10 fields) | Collateral owner, property, address, registry number, value | **Never** | Family property details for the guarantee |

### 1046 Үндсэн анги (mn): 103 fields, about 50 checklist items

| Field | Label | App use | Note |
| --- | --- | --- | --- |
| `ufCrm11_1785406270`, …`1785641792`, …`1785641824`, …`1785641852`, …`1785641877` + `ufCrm11_1795444574` | School slots 1–5 + Бусад name | Show | Same lists as the deal slots (37–45) |
| `ufCrm11_1788612375`, …`1788675818`, …`1785659473`, …`1785659504` | Programme, admission language, intake year, season | Show | |
| `ufCrm11_1789723086` … …`1789723124`, …`1792009717768`, …`1792010235851` | Majors 1–5, final major, final university | Show | |
| `ufCrm11_1792007956428`, …`1792007986355`, …`1792008011254`, …`1788692381632`, …`1792008430332`, …`1792008453819` | Documents done, online registration, interview, admitted, documents sent, sent on | Show | Milestones |
| `ufCrm11_1792013433652`, …`1792013597956`, …`1792016893294`, …`1792017834774`, …`1792214877851`, …`1792016967010` | Dorm registered, tuition paid, visa documents, visa result, visa date, book flight | Show | Milestones |
| `ufCrm11_1785667460`, …`1786946324`, …`1786946344`, …`1786946357` | Online registration link; school name in Korean, address, phone | Show | |
| `ufCrm11_1785670696`, …`1787555566`, …`1792013666372` | Student documents, visa documents, tuition receipt | Collect | Uploads |
| `ufCrm11_1786435762`, …`1792220886542` | School invitation, admission letter | Show | Staff files |
| `ufCrm11_1792015589588`, …`1792015603677`, …`1792015721520` | Agency fee type, paid on, visa category | Show | |
| `ufCrm11_1786949557`, …`1786349816` (Comment), …`1792220333406` | Material status, staff comment, property contract scan | Staff | |

The checklist includes certificates of no criminal record and a TB test. These are yes/no flags that a document was received. Show them as checklist items only, and never ask the student to upload the document contents to the app.

### 1050 Үндсэн анги (kr): 67 fields, about 33 checklist items

| Field | Label | App use | Note |
| --- | --- | --- | --- |
| `ufCrm13_1786430297` … `ufCrm13_1786430399` + `ufCrm13_1795444548` | School slots 1–5 + Бусад name | Show | Lists 37–45 |
| `ufCrm13_1788612651`, …`1788959711`, …`1786430257`, …`1795353709`, …`1795351446` | Programme, intake year, season, admission language, score type | Show | |
| `ufCrm13_1791991306425`, …`1791997308`, …`1791997173450`, …`1791996847059` | School result, final school, final major, chosen | Show | |
| `ufCrm13_1791989650478`, …`1791989696842`, …`1791991270094`, …`1792002447043`, …`1792000384759`, …`1792000467223`, …`1789177741402` | Documents from Mongolia, Korean documents, online registration, interview, tuition paid, enrolled, documents sent from Mongolia | Show | Milestones |
| `ufCrm13_1785669262` | Оюутны илгээсэн материал | Collect | Uploads |
| `ufCrm13_1786430429`, `ufCrm13_1790556589` | Online registration link, link to the 1056 row | Show / Robot | |
| `ufCrm13_1792001051030` | ⭐ Сургуульд элсэн ороогүй шалтгаан | Staff | Reason the student didn't enrol |

### 1056 Их сургуулийн мэдээлэл (university calendar): 31 fields

There is one item per school, programme and intake. It is the source of every deadline shown to students, and the app may read it freely because it holds no personal data. Match on `ufCrm15School` (list 37), `ufCrm15Program` (list 61), `ufCrm15IntakeYear` (list 47) and `ufCrm15IntakeSeason` (list 49), or on `ufCrm15MatchKey`. It holds the dates from `ufCrm15_1789390878` to `ufCrm15_1790555098245`, plus the interview, dorm, visa type, tuition payment method, registration fee and online registration link.

### 1038 Сургалт, 1062 Сургалтын анги, 1068 Эдүлайн оюутнууд

- **1038** (course student): current level `ufCrm7_1792151935422`, attendance counts `ufCrm7_1791808238` / …`8257` / …`8267`, paid `ufCrm7_1788610704`, TOPIK registration and result `ufCrm7_1788427344024` … …`7448893`. All Show. `ufCrm7_1788427516320` (whether they'll use Eduline for D2/D4) is a good Collect field for upselling.
- **1062** (class): class code, type, level, days, time, branch, teacher, start date, monthly fee, seats. Read-only catalogue. Only list classes with `ufCrm17_1791223185` (Сайт дээр харуулах) = Тийм.
- **1068** (alumni): branch, university, major, visa date, intake. Show to the student themselves only.

### Key dates (student app, 19 Dec 2026)

Every date field the dashboard's Хуваарь shows staff (`apps/admin/shared/dates.ts`) is **Show**: the student sees their
own on the home screen through `GET /v1/key-dates`, only while the record is at the stages the date belongs to.

| Entity | Field | Label | App use |
|---|---|---|---|
| 1042 | `UF_CRM_9_1789392201838` | Материал бүрдүүлэлтийн хугацаа | Show |
| 1042 | `UF_CRM_9_1789392220019` | Онлайн бүртгэлийн хугацаа | Show |
| 1042 | `UF_CRM_9_1788164093316` | Ярилцлагын шатны хуваарь | Show |
| 1042 | `UF_CRM_9_1789392244584` | Ярилцлага авах өдөр | Show |
| 1042 | `UF_CRM_9_1789396642927` | Сургалтын төлбөр төлөх хугацаа | Show |
| 1042 | `UF_CRM_9_1789396658065`, `UF_CRM_9_DORM_DEADLINE` | Дотуур байрны төлбөр төлөх хугацаа | Show |
| 1042 | `UF_CRM_9_1789396770522`, `UF_CRM_9_LEVEL_TEST_AT` | LEVEL TEST / Түвшин тогтоох шалгалтын өдөр | Show |
| 1042 | `UF_CRM_9_1789396677148` | Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа | Show |
| 1042 | `UF_CRM_9_1788082672` | Нислэгийн өдөр цаг | Show |
| 1042 | `UF_CRM_9_1789396743932` | Хилээр нэвтрэх өдөр | Show |
| 1042 | `UF_CRM_9_1789396708088` | Дотуур байранд орох өдөр | Show |
| 1042 | `UF_CRM_9_1789396756712` | Хичээл эхлэх өдөр | Show |
| 1046 | `UF_CRM_11_1786948853` | Шуудан сургууль дээр очсон байх хугацаа | Show |
| 1046 | `UF_CRM_11_INTERVIEW_AT` | Ярилцлагын огноо, цаг | Show |
| Deal | `UF_CRM_1791265298` | Хичээл эхлэх өдөр | Show |
| 1038 | `UF_CRM_7_1788609383` | Хичээл эхлэх хугацаа | Show |
| 1062 | `UF_CRM_17_1791222477` | Анги: хичээл эхлэх өдөр | Show |

## School lists

School, intake and programme fields store a list element ID. Load each list once with `lists.element.get` (`IBLOCK_TYPE_ID=lists`), cache it, and show the `NAME`. Each school slot has its own copy of the school list with different IDs. To compare schools across slots, compare names (or the 1056 UNIVERSITY ID), never IDs.

| List ID | Name | Items | Used by | Бусад (other) ID |
| --- | --- | --- | --- | --- |
| 37 | Сургууль (slot 1) | 64 | Deal, 1046, 1050 slot 1; 1056 | 217 |
| 39 | 2 дахь сургууль сонгох | 66 | Slot 2. Also 987 = Сургууль сонгоогүй (none) | 1441 |
| 41 | 3 дахь сургууль сонгох | 64 | Slot 3 | 335 |
| 43 | 4 дэх сургууль сонгох | 64 | Slot 4 | 393 |
| 45 | 5 дахь сургууль сонгох | 64 | Slot 5 | 451 |
| 55 | D4 Сургууль | 35 | Deal (C5), 1042 | none |
| 47 | Элсэлтийн он | 10 | Intake year (453 = 2026, 455 = 2027 …) | — |
| 49 | Элсэлтийн улирал | 4 | Intake season (473 Хавар, 477 Намар, 669 Өвөл …) | — |
| 61 | Элсэн орох хөтөлбөр | 7 | Programme (717 Бакалавр, 719 Магистр, 721 Доктор …) | — |
| 63 | Элсэн орох хэлний сонголт | 2 | 941 Солонгос хэл, 943 Англи хэл | — |
| 65 | Оюутны авсан тэтгэлэг | 10 | Scholarships | — |
| 57, 59, 67, 69, 71 | Class time, user type, class, class type, branch | — | Course (C3, 1038) | — |
| 53 | (no access) | — | Deal `UF_CRM_1785657228` | — |

When a slot holds its Бусад ID, show the typed name from the matching name field instead of the list label. The dashboard and the Bitrix24 robots already do this. Use the deal field `UF_CRM_1795359989` (Гэрээний сургуулиуд) when you only need the finished text.

## Sensitive fields

These 19 fields must never be returned by the student API, logged, cached or sent in a push notification, even to the student they belong to. Strip them on the server with a denylist, and also select only allowlisted fields. Two layers, so a new field added in Bitrix24 can't leak by default.

| Group | Fields | Why |
| --- | --- | --- |
| Identity numbers | Contact `UF_CRM_1779882720` (Регистрийн дугаар), `UF_CRM_1779882735` (Гадаад пасспортын дугаар) | Identity theft risk. Only printed on contracts |
| Bank details | Deal `UF_CRM_1782113268` (Данс), `UF_CRM_1782113338` (Банк) | Financial account data |
| Immigration and family history | Deal `UF_CRM_1779887855`, `UF_CRM_1779949846`, `UF_CRM_1792212830688` | Past refusals and parents' status. Harmful if exposed |
| Ethnicity | Deal `UF_CRM_1779031367` (Гар үүсэл) | Protected attribute |
| Credentials | 1042 `ufCrm9_1788074866` (Нэвтрэх нэр, нууц үг) | Logins saved in the dashboard stay there, sealed; Bitrix24 gets a note. Older ones are still plain text in the CRM |
| Collateral property | 1042 `ufCrm9_1788076044`, …`6059`, …`6107`, …`6116`, …`6140`, …`6150`, …`6164`, …`6178`, …`6212`, …`7013` | Family property, registry numbers and values |

Also keep these as Staff: staff comments, `ufCrm9_1790892467346` (ОЮУТНЫ СТАТУС, which includes outcomes such as leaving the programme), not-enrolled reasons, and everything in the C1 enquiry group. The timeline (`crm.timeline.*`) holds staff notes and chat history, so don't expose it.

## Student app integration map

This is where each app screen reads from, what it may write, and where the webhooks go. Writes are limited to Collect fields and file uploads. Everything else is read-only.

### Screens

| Screen | Reads | May write |
| --- | --- | --- |
| Profile | Contact `NAME`, `LAST_NAME`, Cyrillic name, `PHONE`, `EMAIL`, gender, last school and GPA. Guardian = linked company `PHONE` | The same fields. Guardian phone goes to the company |
| My application (before signing) | Deal `STAGE_ID` and stage name, consultant, programme, intake, school slots 1–5 with Бусад names, majors, language scores | Background and language-score fields. Бусад names only while the deal is before stage 4.1 |
| Fees | Deal `OPPORTUNITY`, product rows, fee type, discount %, paid dates | Nothing |
| Contract | `UF_CRM_1795160647816` (confirm link), `UF_CRM_1795160679776` (contract link), `UF_CRM_1795160621745` and …`8496` (confirmed, date) | Nothing. Confirmation stays in eduline-forms |
| Progress (after signing) | SPA stage, ⭐ milestone fields, document checklist, deadlines, staff files | Uploads to the student file fields. Yes/no choices: airport pickup, SIM card, dorm |
| Deadlines | SPA date fields, or the matching 1056 row when the SPA date is empty | Nothing |
| Course | 1038 level, attendance, TOPIK; 1062 classes where Сайт дээр харуулах = Тийм | `ufCrm7_1788427516320` (future plans) |

### Notifications

| Trigger | How to detect it | Message to the student |
| --- | --- | --- |
| Contract ready | Deal update where `UF_CRM_1795160647816` becomes non-empty (C5, C7 and C9 stage 4.1) | Open and confirm your contract |
| Milestone reached | SPA update where a ⭐ field changes (school result, visa result, dorm, tuition) | The milestone and the next step |
| Staff file added | SPA update where an invitation, invoice or admission-letter file is added | A new document is ready to download |
| Deadline close | Daily job over SPA date fields, 7 and 2 days before | What is due and by when |
| Stage change | Deal or SPA `STAGE_ID` changes | Only where the stage name means something to students. Agree the list with staff first |

Bitrix24 events don't say which field changed. Keep the last copy of each record the app has seen, and compare it with the fresh copy.

### Where the webhooks and new fields go

- **Inbound webhook** (the API calls Bitrix24). Create a dedicated user with read access to CRM, lists and the document generator, and write access only to the entities above. Scopes: `crm`, `lists`, `documentgenerator`, `user_basic`. Store the URL as a server secret.
- **Outbound webhook** (Bitrix24 calls the API). The events are listed under [Integration architecture](#integration-architecture). Point it at the student API's own endpoint, not at the edulineteam worker.
- **Robot webhook.** Use it only when staff want a notification tied to one specific stage. Add the "Webhook" robot to that stage in Automation rules, with the record ID in the query string. Robots on these stages already create documents and products, so add it last and set it to run after the previous robot.
- **New fields to create** (none exist yet):
    - Contact "Student app ID" (string), set by the API at first login.
    - Contact "App status" (list: invited, active, disabled), so staff can see who uses the app.
    - On 1042, 1046 and 1050, "Аппаар материал ирсэн" (date), set by the API on each upload. Add a timeline comment too, so the assigned staff member sees it.

## Open questions

- [ ] Which deal counts when a student has more than one, for example a C1 enquiry plus a C7 deal? The proposed rule is the newest non-C1 deal, but confirm it.
- [ ] Two pairs of fields look like duplicates. Which one is live in each pair: `UF_CRM_1782214266` or `UF_CRM_1785138229` (Хаанаас бүртгүүлж…), and `UF_CRM_1779887818` or `UF_CRM_1779886415` (Хэрэглэгчийн төрөл)?
- [ ] When will the "ашиглалтаас гарах" fields be deleted?
- [ ] List 53 (deal `UF_CRM_1785657228`) can't be read by the current API user. Grant access, or retire the field.
- [x] The school portal password (`ufCrm9_1788074866`): a login saved in the dashboard is kept sealed in our database and Bitrix24 only gets a note (`backend/internal/modules/crm/kept.go`).
- [ ] Logins and scans typed or added in Bitrix24 before that are still there.
- [ ] Is the linked company always the parent or guardian? The contracts assume it is. The guarantee annex prints the contact for both the guarantor and the student.
- [ ] Which stage names may students see? Some are internal (АМЖИЛТГҮЙ, ТӨЛӨӨГҮЙ).
- [ ] The edulineteam dashboard's sensitive-field rules don't cover Гар үүсэл (`UF_CRM_1779031367`). Add it there as well.

## Sources

Live field, list and robot metadata read from eduline.bitrix24.com on 24 Nov 2026, and `shared/portal.generated.json` in the edulineteam repo (export cfg5, 22 Nov 2026).

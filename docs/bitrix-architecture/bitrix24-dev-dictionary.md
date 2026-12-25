# Eduline Bitrix24: developer data dictionary

Portal `eduline.bitrix24.com` (Eduline Seoul). Built 3 Dec 2026 from `configuration (2).zip`; refreshed 10 Dec 2026 from `configuration_Dec10.zip` (see "What changed on 10 Dec" below). It covers 6 deal pipelines, 8 smart processes, 582 custom fields with 706 list options, 226 automation/workflow templates (921 robot steps) and 81 triggers.

**How this was made.** Everything in sections 3 to 9 is read directly from the export, except where a line is marked *(inferred)* or *(handoff)*. *(inferred)* means general Bitrix24 REST behaviour that the export cannot show; check it with a real call before relying on it. *(handoff)* means it comes from the 24 Nov handoff doc, which was checked live at the time but is not in this export. Nothing here was checked against the live portal today.

**What is deliberately not here:** no deal, contact or student records (the export has none), no e-mail bodies, and no secrets. Every `key=`, `token=` and webhook path in robot URLs is masked as `***`. The real values live in the export zip, so treat that zip as secret.

Machine-readable companions in the same folder:

| File | What it holds |
| --- | --- |
| `portal-schema.json` | The whole model: entities, categories, stages, fields with options, card layouts, templates, robots, triggers, forms, apps, roles |
| `fields.csv` | One row per custom field, with type, REST names, and which robots and triggers touch it |
| `enum-options.csv` | Every list option: numeric ID (for REST writes) and XML_ID (for robot conditions) |
| `stages.csv` | Every pipeline / category stage ID with its name and semantics |
| `automation-robots.csv` | Every robot step: stage, type, conditions, fields written, targets, masked webhook URL |
| `automation-triggers.csv` | Every trigger: which stage it moves to, which fields it watches, its condition |
| `tools/refresh_from_export.py` | Rebuilds the JSON and CSVs from a newer export (`python3 -I tools/refresh_from_export.py <unzipped export>`). Sections 3 to 10 of this file are still edited by hand |

## What changed on 10 Dec 2026

All additions, made live while consultants kept working; only the D2 Mongolia visa pipeline was reordered (approved by Cyberio; only test items were in it).

- **New smart process 1080 "Буцаалт, цуцлалт"** (type id 23, `UF_CRM_23_*`, parent: deal). One category, 71 "Буцаалт": `DT1080_71:NEW` 1. Хүсэлт ирсэн → `PREPARATION` 2. Зөвлөх шалгасан → `CLIENT` 3. Менежер батлах → `UC_ACCOUNT` 4. Нягтлан буцаах → `SUCCESS` Буцаасан; failures `FAIL` Татгалзсан, `UC_NOREFUND` Буцаах боломжгүй. Fields: `UF_CRM_23_REFUND_TYPE` (list; "Сөүл - үйлчилгээний хураамж" XML `28c45eff5ea1de692d331b8ab809d104`), `PAID_AMOUNT`, `CURRENCY`, `PAID_HOW`, `DEDUCTION`, `REFUND_AMOUNT`, `REASON`, `ACCOUNT`, `RECEIPT`, `APPROVER`, `APPROVED_AT`, `REFUNDED_AT`. Robots are "Plan activity" to-dos that close when the item leaves the stage: stage 3 → Индра (user 47) for the Seoul service fee, Нурсауле (user 1) for every other type; stage 4 → Санхүү users 13 and 15 for non-Seoul types (the Seoul accountant works in the staff dashboard). Task robots are avoided on purpose: the portal's task fields "Дундын хугацаа" and "Пост орох хугацаа" are required, so a Create task robot cannot be saved without them.
- **Roles for 1080:** Үндсэн анги, Сөүл салбар, Сургалтын төв, Хэлний бэлтгэл read/add/edit their own items and may move them only to stages 1–3; Observer (Санхүү) reads and edits all and moves `UC_ACCOUNT` → `SUCCESS` / `UC_NOREFUND`; Supervisor, Deputy supervisor, Administrator unchanged.
- **SPA 1042 collateral fields** `UF_CRM_9_COLL_NUMBER`, `_ORIGINAL`, `_ARCHIVED`, `_REASON` (list: Монголд ирсэн / Цэнхэр үнэмлэх авсан / Виз гараагүй / Барьцаа сольсон), `_PROOF` (files), `_LETTER`, `_SWAPPED`. The existing status field `UF_CRM_9_1790892501690` (Барьцаанд байгаа / Сулласан) stays the switch.
- **Deal feedback fields** `UF_CRM_FEEDBACK_KIND` (Гомдол / Талархал / Асуулт), `UF_CRM_FEEDBACK_STAFF` (employee), `UF_CRM_FEEDBACK_SERIOUS` (yes/no).
- **SPA 1046** `UF_CRM_11_SEOUL_VISA` (yes/no): the visa is mediated by the Seoul branch, so 100,000₩ is paid up front.
- **1046 category 31 reordered** to the to-be map (CP-005/014-03): `NEW` 2.1 Материал → `UC_N7DNTQ` 2.2 Виз мэдүүлэх → `PREPARATION` 2.3 Виз гарсан: зуучлалын төлбөр → `UC_1U747V` 2.4 Тикет, хилээр гарах зөвлөгөө → `SUCCESS`. Robot 385 (25 СОНГОСОН СУРГУУЛЬ) now copies into `DT1046_31:NEW`; the three "Визний ангилал" set-field robots moved from 467 to 465 (before the e-mails that read them); 467 now holds a to-do "Виз гарсан: зуучлалын төлбөр нэхэмжлэх" for the responsible person while the fee date is empty. Triggers: new **169** "Виз гарсан" → `PREPARATION` when `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН; **133** now moves to `UC_1U747V` and also needs the visa issued (watches the visa field too); **137** also needs the fee date and the visa issued. Robot "Виз аль хэдийн гарсан бол → ВИЗ ГАРСАН" in 471 also requires `UF_CRM_11_1792016967010` = Үгүй (XML `9c44ee674b236270e91c4c5230228438`); that condition was saved just after this export was taken, so the export and `portal-schema.json` still show the older two-condition version.

## Contents

1. Quick reference
2. Talking to Bitrix24 from a backend
3. How the student journey is wired
4. Deal pipelines and stages
5. Smart processes, categories and stages
6. Custom fields by entity
7. Automation: templates, robots, triggers
8. Integrations, forms, apps and roles
9. Gotchas for developers
10. Reference lists and status dictionaries

## 1. Quick reference

| entityTypeId | Entity | REST methods | Custom field prefix (crm.deal.* / UF name) | crm.item.* camel prefix *(inferred)* | Categories |
| --- | --- | --- | --- | --- | --- |
| 2 | Deal | `crm.deal.*` or `crm.item.*` with `entityTypeId: 2` | `UF_CRM_<n>` | `ufCrm_<n>` | 0 Default pipeline, 1 CUSTOMER CENTER, 3 СУРГАЛТ, 5 ХЭЛНИЙ БЭЛТГЭЛ, 7 ҮНДСЭН АНГИ (mn), 9 ҮНДСЭН АНГИ (kr) |
| 3 | Contact (the student) | `crm.contact.*` | `UF_CRM_<n>` | `ufCrm_<n>` | — |
| 4 | Company (used as the parent / guardian) | `crm.company.*` | `UF_CRM_<n>` | `ufCrm_<n>` | — |
| 1038 | Сургалт (smart process) | `crm.item.*` with `entityTypeId: 1038` | `UF_CRM_7_<n>` | `ufCrm7_<n>` | 15 1-Р ТҮВШИН, 29 2-Р ТҮВШИН, 49 3-Р ТҮВШИН, 51 4-Р ТҮВШИН, 53 5-Р ТҮВШИН, 55 6-Р ТҮВШИН |
| 1042 | Хэлний бэлтгэл (smart process) | `crm.item.*` with `entityTypeId: 1042` | `UF_CRM_9_<n>` | `ufCrm9_<n>` | 19 1. СУРГУУЛЬ, 21 2. VISA, 41 3. СОЛОНГОС ЯВАХ, 43 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД, 47 5. СОЛОНГОС ДУГААР |
| 1046 | Үндсэн анги (mn) (smart process) | `crm.item.*` with `entityTypeId: 1046` | `UF_CRM_11_<n>` | `ufCrm11_<n>` | 25 1. СУРГУУЛЬ, 31 2. ВИЗ МЭДҮҮЛЭХ, 37 3. СОЛОНГОС ДУГААР |
| 1050 | Үндсэн анги (kr) (smart process) | `crm.item.*` with `entityTypeId: 1050` | `UF_CRM_13_<n>` | `ufCrm13_<n>` | 27 2. СОЛОНГОС, 33 1. МОНГОЛ, 35 3. СОНГОСОН СУРГУУЛЬ |
| 1056 | ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ (smart process) | `crm.item.*` with `entityTypeId: 1056` | `UF_CRM_15_<n>` | `ufCrm15_<n>` | 57 Default pipeline |
| 1062 | СУРГАЛТЫН АНГИ (smart process) | `crm.item.*` with `entityTypeId: 1062` | `UF_CRM_17_<n>` | `ufCrm17_<n>` | 59 Default pipeline |
| 1068 | ЭДҮЛАЙН ОЮУТНУУД (smart process) | `crm.item.*` with `entityTypeId: 1068` | `UF_CRM_19_<n>` | `ufCrm19_<n>` | 61 КОЛЛЕЖИЙН ОЮУТНУУД, 63 БАКАЛАВРЫН ОЮУТНУУД, 65 МАГИСТРЫН ОЮУТНУУД, 67 ДОКТОРЫН ОЮУТНУУД |
| 31 | Smart invoice | `crm.item.*` with `entityTypeId: 31` | — | — | see section 10 |

Leads are switched off (`LEAD_MODE = N`, simple CRM), so every inquiry starts as a deal in pipeline C1. SPA 1072 "University App Choices", which the 24 Nov review saw, is **no longer in this export**.

## 2. Talking to Bitrix24 from a backend

These are Bitrix24 REST conventions, not portal data, so they are all *(inferred)* from Bitrix24 documentation and from how this portal already behaves. Confirm the shape of any write with one test record.

### Authentication

- **Server-to-server:** an inbound webhook (`https://eduline.bitrix24.com/rest/<userId>/<secret>/<method>`) or a local/marketplace OAuth app. Keep the URL on the server only, never in a browser or mobile app. Give it only the scopes you need (`crm`, plus `bizproc`, `lists`, `documentgenerator`, `user` if used). The handoff notes that the current inbound webhook was exposed once and should be rotated.
- Actions run **as the webhook's user**, so that user's CRM role decides what the app can read and write (see section 8, roles). The role "Forms Integration" (ID 45) exists for the eduline-forms worker.
- **Inside the portal** (a placement or page open in Bitrix24), `BX.rest.callMethod` runs as the signed-in user with no webhook.

### Method families

| Task | Deals | Smart processes (SPA) |
| --- | --- | --- |
| Read schema | `crm.deal.fields`, `crm.deal.userfield.list` (gives option IDs and XML_IDs) | `crm.item.fields {entityTypeId}` |
| Get / list | `crm.deal.get`, `crm.deal.list` | `crm.item.get`, `crm.item.list {entityTypeId, filter, select}` |
| Create / update | `crm.deal.add`, `crm.deal.update {id, fields}` | `crm.item.add`, `crm.item.update {entityTypeId, id, fields}` |
| Pipelines | `crm.category.list {entityTypeId: 2}` (or the older `crm.dealcategory.list`) | `crm.category.list {entityTypeId}` |
| Stages | `crm.status.list {filter:{ENTITY_ID:"DEAL_STAGE_9"}}` | `crm.status.list {filter:{ENTITY_ID:"DYNAMIC_1050_STAGE_33"}}` |
| Contacts linked | `crm.deal.contact.items.get` | `contactId` / `contactIds` on the item |
| Timeline note | `crm.timeline.comment.add {ENTITY_TYPE:"deal", ENTITY_ID, COMMENT}` | same with `ENTITY_TYPE:"DYNAMIC_<et>"` *(inferred)* |
| Start a workflow | `bizproc.workflow.start {TEMPLATE_ID, DOCUMENT_ID:["crm","CCrmDocumentDeal","DEAL_<id>"]}` | `DOCUMENT_ID:["crm","Bitrix\\Crm\\Integration\\BizProc\\Document\\Dynamic","DYNAMIC_<et>_<id>"]` |
| Lists (iblock) for school fields | `lists.element.get {IBLOCK_TYPE_ID:"lists", IBLOCK_ID}` | same |
| Batch | `batch {halt:0, cmd:{a:"crm.deal.get?id=1", …}}`, up to 50 commands | same |

- `crm.item.*` returns camelCase names (`stageId`, `categoryId`, `assignedById`, `ufCrm11_1785406270`). Pass **`useOriginalUfNames: "Y"`** to get and send `UF_CRM_11_1785406270` instead, so one name works everywhere. The camel names in this dictionary follow the rule the portal showed in the handoff (`ufCrm9_…`, `ufCrm15MatchKey`) and are *(inferred)* for the rest.
- `crm.deal.*` uses UPPER_CASE (`STAGE_ID`, `CATEGORY_ID`, `UF_CRM_…`).
- Lists page at **50 rows**. Use `start` (or the `>ID` filter with `order:{ID:"ASC"}` and `start:-1` for fast full scans).
- Rate limit on cloud portals is a leaky bucket of about 2 requests per second per app with a small burst, and a long-running query can be blocked for a while. Use `batch` and back off on `QUERY_LIMIT_EXCEEDED` *(inferred)*.
- To react to changes, register event handlers on your backend (`event.bind` with `ONCRMDEALUPDATE`, `ONCRMDEALADD`, `ONCRMDYNAMICITEMUPDATE`, …). The event only carries the ID, so re-read the record. Or let a robot call your backend with an Outbound webhook, which is what this portal already does (section 8).

### Value formats when writing

| Field type (`USER_TYPE_ID`) | Count here | What to send *(inferred, test once)* |
| --- | --- | --- |
| `enumeration` | 145 | The option's **numeric ID** (e.g. `2757`), an array of IDs if multiple. Not the label and not the XML_ID. See `enum-options.csv`. |
| `string` | 126 | Plain text. |
| `boolean` | 126 | `1` / `0` (`"Y"`/`"N"` also accepted by `crm.deal.*`). |
| `iblock_element` | 54 | The **list element ID** from the field's iblock (e.g. school `217`). Each school slot uses its own list with different IDs. |
| `date` | 34 | `YYYY-MM-DD` (ISO 8601 also accepted). |
| `file` | 27 | `{fileData: ["name.pdf", "<base64>"]}` on `crm.item.*`; `["name.pdf","<base64>"]` style on `crm.deal.*`. To delete, send the old file ID with `remove`. |
| `datetime` | 16 | ISO 8601 with offset, e.g. `2026-12-03T09:00:00+09:00`. |
| `double` | 11 | Number. |
| `money` | 7 | `"150000|MNT"` (amount, pipe, currency). |
| `url` | 5 | Full URL string. |
| `employee` | 3 | Bitrix user ID. |
| `integer` | 3 | Integer. |
| `crm_status` | 1 | The status ID string from the linked status list. |
| `crm` | 1 | Linked CRM record. With one allowed type send the ID; with several send a prefixed ID such as `L_12`, `D_34`. |

Standard fields that matter: `TITLE`, `CATEGORY_ID` (pipeline, set on create; moving pipelines needs `crm.item.update` with `categoryId` or the robot "Change pipeline"), `STAGE_ID` (must belong to the category), `CONTACT_ID` / `CONTACT_IDS`, `COMPANY_ID`, `ASSIGNED_BY_ID`, `OPPORTUNITY` + `CURRENCY_ID`, `SOURCE_ID`, `COMMENTS`, `BEGINDATE`, `CLOSEDATE`. On SPA items via `crm.item.*`: `title`, `categoryId`, `stageId`, `contactId`, `companyId`, `assignedById`, `opportunity`, `currencyId`, `parentId<entityTypeId>` (link to a parent, e.g. `parentId1056` for the university record).

## 3. How the student journey is wired

Read from the robots in the export, with intent from the handoff.

```
Inquiry (open channel / web form)
  └─ Deal C1 CUSTOMER CENTER
       ├─ C1:PREPARATION "ШИНЭ ЧАТ" → webhook to eduline-forms /issue (form=seoul | undsen) → personal form link in UF_CRM_1795011715
       ├─ C1 "KR ШИЛЖҮҮЛЭХ" / "D4" / "D2" → copy deal into C9 / C5 / C7
       └─ form submitted → eduline-forms closes C1 and creates/updates the deal in the right pipeline
  C3 СУРГАЛТ (course)            WON → creates SPA 1038 item at the chosen level (categories 15…55)
  C5 ХЭЛНИЙ БЭЛТГЭЛ (D4)         4.1 contract → 4.2 fee → WON → creates SPA 1042 item (category 19)
  C7 ҮНДСЭН АНГИ (mn, D2)        4.1 contract (doc template 61) → 4.2 fee → WON (template 355, Workflow Designer) → SPA 1046 (category 25)
  C9 ҮНДСЭН АНГИ (kr, Seoul)     4.1 contract (doc template 53, eduline-forms /contract/issue) → student confirms → 4.2 → WON
                                 → SPA 1050 items: per school, one in category 33 (1. МОНГОЛ) and one in 27 (2. СОЛОНГОС)
  SPA 1042 / 1046 / 1050         school → visa → going to Korea → in Korea → Korean phone number (categories in order)
  SPA 1056 university info       parent of 1042/1046/1050 items (parentId1056) for deadlines
  SPA 1062 course classes        seat counts, updated from C3
  SPA 1068 alumni                one category per degree
```

**Deals and SPA items are not linked by `parentId2`.** They share the contact (and company). To find a student's SPA items from a deal, look them up by `contactId`.

Robots that hand a record to another pipeline or SPA, read from the export:

| From (template · stage) | Robot | Goes to | Active |
| --- | --- | --- | --- |
| 1 · Deal `NEW` New | Move deal | Deal · cat 1 · `C1:NEW` ШИНЭ ДУУДЛАГА | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 1A | SPA 1038 Сургалт · cat 15 · `DT1038_15:NEW` 1А ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 1B | SPA 1038 Сургалт · cat 15 · `DT1038_15:CLIENT` 1B ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 2А | SPA 1038 Сургалт · cat 29 · `DT1038_29:NEW` 2A ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 2B | SPA 1038 Сургалт · cat 29 · `DT1038_29:CLIENT` 2B ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 3А | SPA 1038 Сургалт · cat 49 · `DT1038_49:NEW` 3А ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 3B | SPA 1038 Сургалт · cat 49 · `DT1038_49:CLIENT` 3B ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 4А | SPA 1038 Сургалт · cat 51 · `DT1038_51:NEW` 4А ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 4B | SPA 1038 Сургалт · cat 51 · `DT1038_51:CLIENT` 4B ИДЭВХИГҮЙ | yes |
| 255 · Deal `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | Create SPA - 5А | SPA 1038 Сургалт · cat 53 · `DT1038_53:NEW` 5А ИДЭВХИГҮЙ | yes |
| 263 · Deal `C5:PREPAYMENT_INVOICE` 4.2. ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ НЭХЭМЖЛЭХ | Create using source | invoice / document created from this deal (create using source) | yes |
| 265 · Deal `C5:WON` БАТАЛГААЖСАН | Create SPA - Сонгосон сургууль  1 | SPA 1042 Хэлний бэлтгэл · cat 19 · `DT1042_19:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН | yes |
| 303 · SPA 1038 Сургалт `DT1038_15:SUCCESS` ТӨГССӨН | Move SPA | SPA 1038 Сургалт · cat 29 · `DT1038_29:NEW` 2A ИДЭВХИГҮЙ | yes |
| 305 · SPA 1038 Сургалт `DT1038_15:FAIL` ГАРСАН | Create CRM item | Deal · cat 5 · `C5:UC_QRD8L1` 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ | yes |
| 321 · SPA 1038 Сургалт `DT1038_29:SUCCESS` ТӨГССӨН | Move SPA | SPA 1038 Сургалт · cat 49 · `DT1038_49:NEW` 3А ИДЭВХИГҮЙ | yes |
| 323 · SPA 1038 Сургалт `DT1038_29:FAIL` ГАРСАН | Create CRM item | Deal · cat 5 · `C5:UC_QRD8L1` 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ | yes |
| 345 · Deal `C7:NEW` 1.1 ШИНЭ БҮРТГЭЛ | Move deal - Form KR | Deal · cat 9 · `C9:NEW` 1.1. ШИНЭ БҮРТГЭЛ | yes |
| 351 · Deal `C7:EXECUTING` 4.2 ХУРААМЖ ТӨЛӨХ | Create using source | invoice / document created from this deal (create using source) | yes |
| 355 · Deal `C7:WON` БАТАЛГААЖСАН | Create SPA -Сонгосон сургууль | SPA 1046 Үндсэн анги (mn) · cat 25 · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | yes |
| 355 · Deal `C7:WON` БАТАЛГААЖСАН | Create SPA -Сонгосон сургууль 2 | SPA 1046 Үндсэн анги (mn) · cat 25 · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | yes |
| 355 · Deal `C7:WON` БАТАЛГААЖСАН | Create SPA -Сонгосон сургууль 3 | SPA 1046 Үндсэн анги (mn) · cat 25 · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | yes |
| 355 · Deal `C7:WON` БАТАЛГААЖСАН | Create SPA -Сонгосон сургууль 4 | SPA 1046 Үндсэн анги (mn) · cat 25 · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | yes |
| 355 · Deal `C7:WON` БАТАЛГААЖСАН | Create SPA -Сонгосон сургууль 5 | SPA 1046 Үндсэн анги (mn) · cat 25 · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | yes |
| 357 · Deal `C7:LOSE` ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ | Copy deal | Deal · cat 5 · `C5:NEW` 1.1. ШИНЭ БҮРТГЭЛ | yes |
| 375 · SPA 1042 Хэлний бэлтгэл `DT1042_19:SUCCESS` АМЖИЛТТАЙ | Copy SPA | SPA 1042 Хэлний бэлтгэл · cat 21 · `DT1042_21:NEW` 2.1. ВИЗИЙН МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 385 · SPA 1046 Үндсэн анги (mn) `DT1046_25:SUCCESS` СОНГОСОН СУРГУУЛЬ | Copy SPA | SPA 1046 Үндсэн анги (mn) · cat 31 · `DT1046_31:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль (MN) | SPA 1050 Үндсэн анги (kr) · cat 33 · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль (KR) | SPA 1050 Үндсэн анги (kr) · cat 27 · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 2 (MN) | SPA 1050 Үндсэн анги (kr) · cat 33 · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 2 (KR) | SPA 1050 Үндсэн анги (kr) · cat 27 · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 3 (MN) | SPA 1050 Үндсэн анги (kr) · cat 33 · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 3 (KR)  | SPA 1050 Үндсэн анги (kr) · cat 27 · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 4 (MN) | SPA 1050 Үндсэн анги (kr) · cat 33 · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 4 (KR) | SPA 1050 Үндсэн анги (kr) · cat 27 · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 5 (MN) | SPA 1050 Үндсэн анги (kr) · cat 33 · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 415 · Deal `C9:WON` БАТАЛГААЖСАН | Create SPA-Сонгосон сургууль 5 (KR) | SPA 1050 Үндсэн анги (kr) · cat 27 · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | yes |
| 437 · SPA 1050 Үндсэн анги (kr) `DT1050_27:SUCCESS` СОНГОСОН СУРГУУЛЬ | Copy SPA | SPA 1050 Үндсэн анги (kr) · cat 35 · `DT1050_35:NEW` 3.1. ТӨЛБӨР ТӨЛӨХ | yes |
| 463 · Deal `C1:UC_VYB9IX` KR ШИЛЖҮҮЛЭХ | Copy deal | Deal · cat 9 · `C9:PREPARATION` 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ | yes |
| 473 · SPA 1046 Үндсэн анги (mn) `DT1046_31:SUCCESS` ВИЗ ГАРСАН | Create SPA - Бакалавр | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 63 · `DT1068_63:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 473 · SPA 1046 Үндсэн анги (mn) `DT1046_31:SUCCESS` ВИЗ ГАРСАН | Create SPA - Магистр | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 65 · `DT1068_65:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 473 · SPA 1046 Үндсэн анги (mn) `DT1046_31:SUCCESS` ВИЗ ГАРСАН | Create SPA - Коллеж | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 61 · `DT1068_61:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 473 · SPA 1046 Үндсэн анги (mn) `DT1046_31:SUCCESS` ВИЗ ГАРСАН | Create SPA - Доктор | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 67 · `DT1068_67:NEW` Start | yes |
| 479 · SPA 1042 Хэлний бэлтгэл `DT1042_21:PREPARATION` 2.3. ЗУУЧЛАЛЫН ХӨЛС | Create CRM item | Smart invoice · cat 11 · `DT31_11:N` ТӨЛБӨР БАТАЛГААЖУУЛАХ ХҮСЭЛТ | yes |
| 485 · SPA 1042 Хэлний бэлтгэл `DT1042_21:SUCCESS` ВИЗ ГАРСАН | Copy SPA | SPA 1042 Хэлний бэлтгэл · cat 41 · `DT1042_41:PREPARATION` 3.1. НИСЛЭГИЙН ӨДӨР | yes |
| 497 · SPA 1042 Хэлний бэлтгэл `DT1042_19:UC_NNSZ2P` ТЭНЦЭЭГҮЙ | Create SPA | SPA 1042 Хэлний бэлтгэл · cat 19 · `DT1042_19:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН | no |
| 515 · SPA 1042 Хэлний бэлтгэл `DT1042_41:SUCCESS` Солонгос явсан | Copy SPA | SPA 1042 Хэлний бэлтгэл · cat 43 · `DT1042_43:NEW` 1-р улирал | yes |
| 533 · SPA 1042 Хэлний бэлтгэл `DT1042_41:CLIENT` 3.2.2. СИМ КАРТ ХОЛБОХ | Copy SPA | SPA 1042 Хэлний бэлтгэл · cat 47 · `DT1042_47:NEW` 5.1. ШИНЭ ДУГААР | yes |
| 539 · SPA 1042 Хэлний бэлтгэл `DT1042_43:UC_B2PLD6` 2-р улирал | Create CRM item - Хэлний бэлтгэлийн оюутан | Deal · cat 9 · `C9:UC_GUHVWY` 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД | yes |
| 555 · Deal `C3:UC_OQQN2T` ТӨЛБӨР НЭХЭМЖЛЭХ | Create using source | invoice / document created from this deal (create using source) | yes |
| 565 · SPA 1038 Сургалт `DT1038_49:SUCCESS` ТӨГССӨН | Move SPA | SPA 1038 Сургалт · cat 51 · `DT1038_51:NEW` 4А ИДЭВХИГҮЙ | yes |
| 565 · SPA 1038 Сургалт `DT1038_49:SUCCESS` ТӨГССӨН | Create CRM item | Deal · cat 7 · `C7:UC_CRYD6T` 1.2 EDULINE- СУРАГЧ | yes |
| 567 · SPA 1038 Сургалт `DT1038_51:SUCCESS` ТӨГССӨН | Move SPA | SPA 1038 Сургалт · cat 53 · `DT1038_53:NEW` 5А ИДЭВХИГҮЙ | yes |
| 569 · SPA 1038 Сургалт `DT1038_53:SUCCESS` ТӨГССӨН | Move SPA | SPA 1038 Сургалт · cat 55 · `DT1038_55:NEW` 6А ИДЭВХИГҮЙ | yes |
| 585 · SPA 1038 Сургалт `DT1038_49:FAIL` ГАРСАН | Create CRM item | Deal · cat 5 · `C5:UC_QRD8L1` 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ | yes |
| 595 · Deal `C5:UC_EZBU1X` ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ | Copy deal | Deal · cat 7 · `C7:NEW` 1.1 ШИНЭ БҮРТГЭЛ | yes |
| 619 · SPA 1050 Үндсэн анги (kr) `DT1050_35:SUCCESS` АМЖИЛТТАЙ | Create SPA - Бакалавр | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 63 · `DT1068_63:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 619 · SPA 1050 Үндсэн анги (kr) `DT1050_35:SUCCESS` АМЖИЛТТАЙ | Create SPA - Магистр | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 65 · `DT1068_65:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 619 · SPA 1050 Үндсэн анги (kr) `DT1050_35:SUCCESS` АМЖИЛТТАЙ | Create SPA - Доктор | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 67 · `DT1068_67:NEW` Start | yes |
| 619 · SPA 1050 Үндсэн анги (kr) `DT1050_35:SUCCESS` АМЖИЛТТАЙ | Create SPA - Коллеж | SPA 1068 ЭДҮЛАЙН ОЮУТНУУД · cat 61 · `DT1068_61:NEW` ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | yes |
| 635 · Deal `C1:UC_Z57UA5` D4 | Copy deal | Deal · cat 5 · `C5:NEW` 1.1. ШИНЭ БҮРТГЭЛ | yes |
| 637 · Deal `C1:UC_FIUPZ1` D2 | Copy deal → Үндсэн анги (mn) | Deal · cat 7 · `C7:NEW` 1.1 ШИНЭ БҮРТГЭЛ | yes |
| 723 · SPA 1046 Үндсэн анги (mn) ``  | Солонгос дугаар руу хуулах | SPA 1046 Үндсэн анги (mn) · cat 37 · `DT1046_37:NEW` ШИНЭ ДУГААР | yes |

## 4. Deal pipelines and stages

Stage IDs are `C<categoryId>:<CODE>`; the default pipeline (category 0) has no prefix. Custom stages have random codes such as `C9:UC_2V8BP4`, so always use the ID, never the name. Stage order is by `sort`, not by the number in the name (for example C9 4.1 `EXECUTING` sorts before 4.2 `PREPAYMENT_INVOICE`).

### C0 · Default pipeline  (categoryId `0`, status list `DEAL_STAGE`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `NEW` | New | process | 1: 6/6 |
| `PREPARATION` | Create papers | process | 5: 5/5 |
| `PREPAYMENT_INVOICE` | Invoice | process | 7: 5/5 |
| `EXECUTING` | In progress | process | 9: 3/3 |
| `FINAL_INVOICE` | Final invoice | process | 11: 5/5 |
| `WON` | Deal won | success | 23: empty |
| `LOSE` | Deal lost | failure | 3: 1/1 |
| `APOLOGY` | Analyze failure | failure | 25: empty |

### C1 · CUSTOMER CENTER  (categoryId `1`, status list `DEAL_STAGE_1`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `C1:NEW` | ШИНЭ ДУУДЛАГА | process | 235: 1/1 |
| `C1:PREPARATION` | ШИНЭ ЧАТ | process | 237: 2/2 |
| `C1:PREPAYMENT_INVOICE` | ХҮЛЭЭЛГЭ | process | 239: empty |
| `C1:EXECUTING` | ТОДРУУЛГА | process | 241: empty |
| `C1:WON` | МЭДЭЭЛЭЛ ӨГСӨН | success | 243: empty |
| `C1:LOSE` | АМЖИЛТГҮЙ | failure | 245: empty |
| `C1:UC_VYB9IX` | KR ШИЛЖҮҮЛЭХ | failure | 463: 1/1 |
| `C1:UC_Z57UA5` | D4 | failure | 635: 1/1 |
| `C1:UC_FIUPZ1` | D2 | failure | 637: 1/1 |

### C3 · СУРГАЛТ  (categoryId `3`, status list `DEAL_STAGE_3`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `C3:NEW` | ШИНЭ ЭЛСЭЛТ | process | 249: 25/25 |
| `C3:UC_OQQN2T` | ТӨЛБӨР НЭХЭМЖЛЭХ | process | 555: 10/10 |
| `C3:WON` | ГЭРЭЭ БАЙГУУЛСАН | success | 255: 14/14 |
| `C3:LOSE` | АМЖИЛТГҮЙ | failure | 257: empty |

### C5 · ХЭЛНИЙ БЭЛТГЭЛ  (categoryId `5`, status list `DEAL_STAGE_5`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `C5:NEW` | 1.1. ШИНЭ БҮРТГЭЛ | process | 259: empty |
| `C5:UC_QRD8L1` | 1.2. ЭДҮЛАЙН СУРГАЛТЫН СУРАГЧ | process | 689: empty |
| `C5:UC_8O3XVR` | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ АВАХ | process | 495: 2/2 |
| `C5:UC_ACIQ3T` | 3. БҮРТГЭХ БОЛОМЖТОЙ | process | 327: 2/2 |
| `C5:PREPARATION` | 4.1. ГЭРЭЭНИЙ ШАТ | process | 261: 7/8 |
| `C5:PREPAYMENT_INVOICE` | 4.2. ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ НЭХЭМЖЛЭХ | process | 263: 3/3 |
| `C5:WON` | БАТАЛГААЖСАН | success | 265: 2/2 |
| `C5:UC_EZBU1X` | ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ | failure | 595: 2/2 |
| `C5:LOSE` | ДАРАА БҮРТГЭХ БОЛОМЖТОЙ | failure | 267: 3/3 |
| `C5:UC_41CK1S` | БҮРТГЭХ БОЛОМЖГҮЙ | failure | 561: empty |
| `C5:UC_LE4YAI` | ЯВАХАА БОЛЬСОН | failure | 651: empty |

### C7 · ҮНДСЭН АНГИ (mn)  (categoryId `7`, status list `DEAL_STAGE_7`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `C7:NEW` | 1.1 ШИНЭ БҮРТГЭЛ | process | 345: 1/1 |
| `C7:UC_CRYD6T` | 1.2 EDULINE- СУРАГЧ | process | 587: 1/1 |
| `C7:PREPARATION` | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ | process | 347: 6/6 |
| `C7:UC_5TDJ46` | 3. БҮРТГЭХ БОЛОМЖТОЙ | process | 557: 4/4 |
| `C7:PREPAYMENT_INVOICE` | 4.1 ГЭРЭЭ БАЙГУУЛАХ | process | 349: 13/13 |
| `C7:EXECUTING` | 4.2 ХУРААМЖ ТӨЛӨХ | process | 351: 3/3 |
| `C7:WON` | БАТАЛГААЖСАН | success | 355: 13/13 |
| `C7:LOSE` | ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ | failure | 357: 2/2 |
| `C7:UC_V03C74` | ЭРГЭЭД ХОЛБОГДОХ | failure | 563: empty |
| `C7:UC_1AJE9D` | БҮРТГЭХ БОЛОМЖГҮЙ | failure | 559: empty |

### C9 · ҮНДСЭН АНГИ (kr)  (categoryId `9`, status list `DEAL_STAGE_9`)

| Stage ID | Name | Semantics | Robots (template ID: active/total) |
| --- | --- | --- | --- |
| `C9:NEW` | 1.1. ШИНЭ БҮРТГЭЛ | process | 407: 3/3 |
| `C9:UC_GUHVWY` | 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД | process | 597: 1/1 |
| `C9:PREPARATION` | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ | process | 409: 1/2 |
| `C9:UC_2V8BP4` | 3. БҮРТГЭХ БОЛОМЖТОЙ | process | 603: 5/5 |
| `C9:EXECUTING` | 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ | process | 413: 136/141 |
| `C9:PREPAYMENT_INVOICE` | 4.2. ХУРААМЖ ТӨЛӨХ | process | 411: 2/3 |
| `C9:WON` | БАТАЛГААЖСАН | success | 415: 21/21 |
| `C9:LOSE` | ЭРГЭН ХОЛБОГДОХ | failure | 417: 3/3 |
| `C9:UC_3PNRTD` | АМЖИЛТГҮЙ | failure | 599: empty |

In this portal several "transfer" and "call back later" stages are **failure** stages, so a deal there counts as lost (see the 24 Nov review, finding 6). Filter by stage ID, not by "open/closed", if you need them.

## 5. Smart processes, categories and stages

Stage IDs are `DT<entityTypeId>_<categoryId>:<CODE>`.

### 1038 · Сургалт

UF entity `CRM_7`, field prefix `UF_CRM_7_`, 20 custom fields, bizproc document `DYNAMIC_1038`. Features on: categories, stages, begin_close_dates, client, use_in_userfield, link_with_products, mycompany, documents, source, observers, recurring, recyclebin, automation, biz_proc, counters.

**Category 15 · 1-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_15`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_15:NEW` | 1А ИДЭВХИГҮЙ | process | 297: 4/4 |
| `DT1038_15:PREPARATION` | 1А ИДЭВХИТЭЙ | process | 299: 8/9 |
| `DT1038_15:CLIENT` | 1B ИДЭВХИГҮЙ | process | 301: 2/2 |
| `DT1038_15:UC_CRC79P` | 1B ИДЭВХИТЭЙ | process | 571: 7/7 |
| `DT1038_15:UC_4N0719` | ШАЛГАЛТ | process | 573: empty |
| `DT1038_15:SUCCESS` | ТӨГССӨН | success | 303: 2/2 |
| `DT1038_15:FAIL` | ГАРСАН | failure | 305: 1/1 |

**Category 29 · 2-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_29`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_29:NEW` | 2A ИДЭВХИГҮЙ | process | 307: 2/2 |
| `DT1038_29:PREPARATION` | 2A ИДЭВХИТЭЙ | process | 309: 8/9 |
| `DT1038_29:CLIENT` | 2B ИДЭВХИГҮЙ | process | 311: empty |
| `DT1038_29:UC_0UIEOA` | 2B ИДЭВХИТЭЙ | process | 313: 6/6 |
| `DT1038_29:UC_M3UG4Z` | ШАЛГАЛТ | process | 315: empty |
| `DT1038_29:SUCCESS` | ТӨГССӨН | success | 321: 3/3 |
| `DT1038_29:FAIL` | ГАРСАН | failure | 323: 2/2 |

**Category 49 · 3-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_49`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_49:NEW` | 3А ИДЭВХИГҮЙ | process | 575: empty |
| `DT1038_49:PREPARATION` | 3А ИДЭВХИТЭЙ | process | 577: empty |
| `DT1038_49:CLIENT` | 3B ИДЭВХИГҮЙ | process | 579: empty |
| `DT1038_49:UC_SXEF2R` | 3B ИДЭВХИТЭЙ | process | 581: empty |
| `DT1038_49:UC_16O5PO` | ШАЛГАЛТ | process | 583: empty |
| `DT1038_49:SUCCESS` | ТӨГССӨН | success | 565: 3/3 |
| `DT1038_49:FAIL` | ГАРСАН | failure | 585: 1/1 |

**Category 51 · 4-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_51`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_51:NEW` | 4А ИДЭВХИГҮЙ | process | — |
| `DT1038_51:PREPARATION` | 4А ИДЭВХИТЭЙ | process | — |
| `DT1038_51:CLIENT` | 4B ИДЭВХИГҮЙ | process | — |
| `DT1038_51:UC_29SLL2` | 4B ИДЭВХИТЭЙ | process | — |
| `DT1038_51:UC_RPMVKQ` | ШАЛГАЛТ | process | — |
| `DT1038_51:SUCCESS` | ТӨГССӨН | success | 567: 1/1 |
| `DT1038_51:FAIL` | ГАРСАН | failure | — |

**Category 53 · 5-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_53`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_53:NEW` | 5А ИДЭВХИГҮЙ | process | — |
| `DT1038_53:PREPARATION` | 5А ИДЭВХИТЭЙ | process | — |
| `DT1038_53:CLIENT` | 5B ИДЭВХИГҮЙ | process | — |
| `DT1038_53:UC_THTGLD` | 5B ИДЭВХИТЭЙ | process | — |
| `DT1038_53:UC_Q9ILE8` | ШАЛГАЛТ | process | — |
| `DT1038_53:SUCCESS` | ТӨГССӨН | success | 569: 1/1 |
| `DT1038_53:FAIL` | ГАРСАН | failure | — |

**Category 55 · 6-Р ТҮВШИН** (status list `DYNAMIC_1038_STAGE_55`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1038_55:NEW` | 6А ИДЭВХИГҮЙ | process | — |
| `DT1038_55:PREPARATION` | 6А ИДЭВХИТЭЙ | process | — |
| `DT1038_55:CLIENT` | 6B ИДЭВХИГҮЙ | process | — |
| `DT1038_55:UC_TOD1DX` | 6B ИДЭВХИТЭЙ | process | — |
| `DT1038_55:UC_EMTMM4` | ШАЛГАЛТ | process | — |
| `DT1038_55:SUCCESS` | ТӨГССӨН | success | — |
| `DT1038_55:FAIL` | ГАРСАН | failure | — |

### 1042 · Хэлний бэлтгэл

UF entity `CRM_9`, field prefix `UF_CRM_9_`, 158 custom fields, bizproc document `DYNAMIC_1042`. Features on: categories, stages, begin_close_dates, client, use_in_userfield, link_with_products, mycompany, documents, source, observers, recurring, recyclebin, automation, biz_proc, counters.

**Category 19 · 1. СУРГУУЛЬ** (status list `DYNAMIC_1042_STAGE_19`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1042_19:NEW` | 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН | process | 361: 12/13 |
| `DT1042_19:UC_RSS1BZ` | 1.1 МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 593: 36/36 |
| `DT1042_19:PREPARATION` | 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ | process | 363: 18/18 |
| `DT1042_19:CLIENT` | 1.3. ЯРИЛЦЛАГАД ОРОХ | process | 365: 2/2 |
| `DT1042_19:UC_T9JOE9` | 1.4. СУРГУУЛИЙН ХАРИУ | process | 493: 2/2 |
| `DT1042_19:UC_4C7R12` | 1.4.1 ТЭНЦСЭН | process | 591: 6/7 |
| `DT1042_19:UC_SA20MK` | 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | process | 371: 5/7 |
| `DT1042_19:UC_JJ0W19` | 1.6.1 ҮЛ ХӨДЛӨХ ХҮЛЭЭГДЭЖ БАЙГАА | process | 645: 2/2 |
| `DT1042_19:UC_IVPHZN` | 1.6.2 САЙН ЦАХИМ - ҮЛ ХӨДЛӨХ | process | 529: 2/3 |
| `DT1042_19:UC_0CK6X6` | 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | process | 367: 2/2 |
| `DT1042_19:UC_0NQF10` | 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ | process | 369: 3/3 |
| `DT1042_19:UC_C8L9ZE` | 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР | process | 373: 2/2 |
| `DT1042_19:SUCCESS` | АМЖИЛТТАЙ | success | 375: 2/3 |
| `DT1042_19:FAIL` | Явахаа больсон | failure | 377: empty |
| `DT1042_19:UC_NNSZ2P` | ТЭНЦЭЭГҮЙ | failure | 497: 2/3 |
| `DT1042_19:UC_ZEAZOL` | ХУГАЦАА ЗАСВАРЛАХ | failure | 643: 33/33 |

**Category 21 · 2. VISA** (status list `DYNAMIC_1042_STAGE_21`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1042_21:NEW` | 2.1. ВИЗИЙН МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 477: 5/5 |
| `DT1042_21:UC_41LF8J` | 2.2. ҮЛ ХӨДЛӨХ ГЭРЭЭ ХҮЛЭЭГДЭЖ БАЙГАА | process | 647: 1/1 |
| `DT1042_21:CLIENT` | 2.2.1. ЦАХИМ БУС - ҮЛ ХӨДЛӨХ | process | 481: 2/2 |
| `DT1042_21:PREPARATION` | 2.3. ЗУУЧЛАЛЫН ХӨЛС | process | 479: 10/10 |
| `DT1042_21:UC_DKSYXZ` | 2.4. ВИЗ МЭДҮҮЛЭХ | process | 483: 2/3 |
| `DT1042_21:UC_PPYECO` | 2.5. ОНГОЦНЫ ТИЙЗ ЗАХИАЛГА | process | 511: 2/2 |
| `DT1042_21:SUCCESS` | ВИЗ ГАРСАН | success | 485: 5/5 |
| `DT1042_21:UC_8LXOR3` | ГЭРЭЭ ЦУЦАЛСАН | failure | 513: empty |
| `DT1042_21:FAIL` | ВИЗ ГАРААГҮЙ | failure | 487: 1/1 |

**Category 41 · 3. СОЛОНГОС ЯВАХ** (status list `DYNAMIC_1042_STAGE_41`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1042_41:PREPARATION` | 3.1. НИСЛЭГИЙН ӨДӨР | process | 531: 4/4 |
| `DT1042_41:UC_605N4R` | 3.2.1 ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | process | 649: 6/6 |
| `DT1042_41:CLIENT` | 3.2.2. СИМ КАРТ ХОЛБОХ | process | 533: 4/4 |
| `DT1042_41:NEW` | 3.3. ТОСОХ ҮЙЛЧИЛГЭЭНД ХАМРАГДАХ | process | 535: 3/3 |
| `DT1042_41:SUCCESS` | Солонгос явсан | success | 515: 1/1 |
| `DT1042_41:FAIL` | Явахаа больсон | failure | 537: empty |

**Category 43 · 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД** (status list `DYNAMIC_1042_STAGE_43`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1042_43:NEW` | 1-р улирал | process | 517: 2/2 |
| `DT1042_43:UC_B2PLD6` | 2-р улирал | process | 539: 1/1 |
| `DT1042_43:UC_NO8FO5` | 3-р улирал | process | 541: empty |
| `DT1042_43:UC_75D61X` | 4-р улирал | process | 543: empty |
| `DT1042_43:UC_F7CJBG` | 5-р улирал | process | 545: empty |
| `DT1042_43:UC_HV72R8` | 6-р улирал | process | 547: empty |
| `DT1042_43:UC_5XGBMF` | 7-р улирал | process | 549: empty |
| `DT1042_43:UC_ZRMNIE` | 8-р улирал | process | 551: empty |
| `DT1042_43:UC_95DQXS` | Анхаарах шаардлагатай | process | 519: 1/1 |
| `DT1042_43:SUCCESS` | ҮЛ ХӨДЛӨХ ХӨРӨНГӨ СУЛЛАСАН | success | 525: empty |
| `DT1042_43:FAIL` | МОНГОЛД ИРСЭН | failure | 527: empty |
| `DT1042_43:UC_11GMBR` | ХАРЛАСАН | failure | 553: empty |

**Category 47 · 5. СОЛОНГОС ДУГААР** (status list `DYNAMIC_1042_STAGE_47`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1042_47:NEW` | 5.1. ШИНЭ ДУГААР | process | 703: 1/1 |
| `DT1042_47:SUCCESS` | ТӨЛСӨН | success | 705: 1/1 |
| `DT1042_47:FAIL` | ТӨЛӨӨГҮЙ | failure | 707: empty |

### 1046 · Үндсэн анги (mn)

UF entity `CRM_11`, field prefix `UF_CRM_11_`, 113 custom fields, bizproc document `DYNAMIC_1046`. Features on: categories, stages, begin_close_dates, client, use_in_userfield, link_with_products, mycompany, documents, source, observers, recurring, recyclebin, automation, biz_proc, counters.

**Category 25 · 1. СУРГУУЛЬ** (status list `DYNAMIC_1046_STAGE_25`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1046_25:NEW` | 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | process | 379: 25/25 |
| `DT1046_25:UC_DGBEVJ` | 1.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 665: 1/1 |
| `DT1046_25:PREPARATION` | 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ | process | 381: 56/56 |
| `DT1046_25:UC_67QD00` | 1.2.2. ОНЛАЙН БҮРТГЭЛ | process | 589: 1/1 |
| `DT1046_25:UC_D3WEKG` | 1.3. ШУУДАНД ИЛГЭЭСЭН | process | 489: 4/4 |
| `DT1046_25:CLIENT` | 1.4. ЯРИЛЦЛАГАД ОРОХ | process | 383: 12/12 |
| `DT1046_25:UC_EP0QW9` | 1.5. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | process | 447: 2/2 |
| `DT1046_25:UC_1NFBPZ` | 1.5.1. ТЭНЦСЭН | process | 675: 4/4 |
| `DT1046_25:UC_N5RWDO` | 1.6. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | process | 449: 50/50 |
| `DT1046_25:UC_BKCXGD` | 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ | process | 677: 2/2 |
| `DT1046_25:UC_3V444Z` | 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | process | 443: 1/1 |
| `DT1046_25:SUCCESS` | СОНГОСОН СУРГУУЛЬ | success | 385: 1/1 |
| `DT1046_25:FAIL` | АМЖИЛТГҮЙ | failure | 387: 2/2 |
| `DT1046_25:UC_4RXEOX` | СОНГООГҮЙ | failure | 491: empty |

**Category 31 · 2. ВИЗ МЭДҮҮЛЭХ** (status list `DYNAMIC_1046_STAGE_31`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1046_31:NEW` | 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 465: 6/6 |
| `DT1046_31:UC_N7DNTQ` | 2.2. ВИЗ МЭДҮҮЛЭХ | process | 469: 1/1 |
| `DT1046_31:PREPARATION` | 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР | process | 467: 1/2 |
| `DT1046_31:UC_1U747V` | 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | process | 471: 2/2 |
| `DT1046_31:SUCCESS` | ВИЗ ГАРСАН | success | 473: 7/7 |
| `DT1046_31:FAIL` | ВИЗ ТАТГАЛЗСАН | failure | 475: 1/1 |

**Category 37 · 3. СОЛОНГОС ДУГААР** (status list `DYNAMIC_1046_STAGE_37`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1046_37:NEW` | ШИНЭ ДУГААР | process | 717: 1/1 |
| `DT1046_37:SUCCESS` | ТӨЛСӨН | success | 719: empty |
| `DT1046_37:FAIL` | ТӨЛӨӨГҮЙ | failure | 721: empty |

### 1050 · Үндсэн анги (kr)

UF entity `CRM_13`, field prefix `UF_CRM_13_`, 68 custom fields, bizproc document `DYNAMIC_1050`. Features on: categories, stages, begin_close_dates, client, use_in_userfield, link_with_products, mycompany, documents, source, observers, recurring, recyclebin, automation, biz_proc, counters.

**Category 27 · 2. СОЛОНГОС** (status list `DYNAMIC_1050_STAGE_27`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1050_27:NEW` | 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 419: 1/1 |
| `DT1050_27:UC_LCDFHV` | 2.2.1. ОНЛАЙН БҮРТГЭЛИЙН МЭДЭЭЛЭЛ | process | 601: 1/1 |
| `DT1050_27:PREPARATION` | 2.2.2. ONLINE БҮРТГЭЛ | process | 421: 55/55 |
| `DT1050_27:CLIENT` | 2.3.1 ЯРИЛЦЛАГАД ОРОХ | process | 423: 11/11 |
| `DT1050_27:UC_O5ALGL` | 2.3.2 ШАЛГАЛТАНД ОРОХ | process | 709: empty |
| `DT1050_27:UC_658QFR` | 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | process | 671: 1/1 |
| `DT1050_27:UC_ME3XE2` | 2.4.1. ТЭНЦСЭН СУРГУУЛЬ | process | 623: 1/1 |
| `DT1050_27:SUCCESS` | СОНГОСОН СУРГУУЛЬ | success | 437: 64/64 |
| `DT1050_27:UC_OW1CBD` | СОНГООГҮЙ СУРГУУЛЬ | failure | 441: empty |
| `DT1050_27:FAIL` | ТЭНЦЭЭГҮЙ | failure | 439: 1/1 |
| `DT1050_27:UC_OLUV5K` | СУРГУУЛЬ СОЛИХ | failure | 711: empty |
| `DT1050_27:UC_9RTVKX` | ГЭРЭЭ ЦУЦЛАЛТ | failure | 673: empty |

**Category 33 · 1. МОНГОЛ** (status list `DYNAMIC_1050_STAGE_33`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1050_33:NEW` | МАТЕРИАЛ БҮРДҮҮЛЭЛТ | process | 605: 1/1 |
| `DT1050_33:UC_0E6F5U` | ДУТУУ | process | 607: empty |
| `DT1050_33:UC_T0Q802` | БҮРЭН БОЛСОН | process | 639: empty |
| `DT1050_33:UC_XU3GY2` | СОЛОНГОСРУУ ЯВУУЛАХАД БЭЛЭН БОЛСОН | process | 641: empty |
| `DT1050_33:SUCCESS` | МАТЕРИАЛ ИЛГЭЭСЭН | success | 453: 6/6 |
| `DT1050_33:FAIL` | ЯВУУЛАХАА БОЛЬСОН | failure | 611: empty |

**Category 35 · 3. СОНГОСОН СУРГУУЛЬ** (status list `DYNAMIC_1050_STAGE_35`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1050_35:NEW` | 3.1. ТӨЛБӨР ТӨЛӨХ | process | 613: 1/1 |
| `DT1050_35:CLIENT` | 3.2. ВИЗ АНГИЛАЛ ӨӨРЧЛӨХ | process | 617: 1/1 |
| `DT1050_35:SUCCESS` | АМЖИЛТТАЙ | success | 619: 4/4 |
| `DT1050_35:FAIL` | АМЖИЛТГҮЙ | failure | 621: empty |

### 1056 · ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ

UF entity `CRM_15`, field prefix `UF_CRM_15_`, 31 custom fields, bizproc document `DYNAMIC_1056`. Features on: stages, automation, biz_proc.

**Category 57 · Default pipeline** (status list `DYNAMIC_1056_STAGE_57`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1056_57:NEW` | ҮНДСЭН АНГИ | process | 625: empty |
| `DT1056_57:CLIENT` | СӨҮЛ САЛБАР | process | 629: empty |
| `DT1056_57:PREPARATION` | ХЭЛНИЙ БЭЛТГЭЛ | process | 627: empty |
| `DT1056_57:SUCCESS` | АРХИВЛАСАН | success | 631: empty |
| `DT1056_57:FAIL` | ЭЛСЭЛТ АВАХАА БОЛЬСОН | failure | 633: empty |

### 1062 · СУРГАЛТЫН АНГИ

UF entity `CRM_17`, field prefix `UF_CRM_17_`, 14 custom fields, bizproc document `DYNAMIC_1062`. Features on: stages, automation, biz_proc.

**Category 59 · Default pipeline** (status list `DYNAMIC_1062_STAGE_59`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1062_59:NEW` | Бэлтгэл | process | 653: 1/1 |
| `DT1062_59:UC_EX0C6B` | Элсэлт явагдаж байна | process | 663: 2/2 |
| `DT1062_59:PREPARATION` | Дүүрсэн | process | 655: 1/1 |
| `DT1062_59:CLIENT` | Хичээллэж байгаа | process | 657: empty |
| `DT1062_59:SUCCESS` | Success | success | 659: empty |
| `DT1062_59:FAIL` | Failed | failure | 661: empty |

### 1068 · ЭДҮЛАЙН ОЮУТНУУД

UF entity `CRM_19`, field prefix `UF_CRM_19_`, 6 custom fields, bizproc document `DYNAMIC_1068`. Features on: categories, stages, client, mycompany, source, automation.

**Category 61 · КОЛЛЕЖИЙН ОЮУТНУУД** (status list `DYNAMIC_1068_STAGE_61`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1068_61:NEW` | ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | process | 693: empty |
| `DT1068_61:PREPARATION` | УДАХГҮЙ ТӨГСӨХ | process | 695: empty |
| `DT1068_61:CLIENT` | ТӨГССӨН | process | 697: empty |
| `DT1068_61:SUCCESS` | Success | success | 699: empty |
| `DT1068_61:FAIL` | Failed | failure | 701: empty |

**Category 63 · БАКАЛАВРЫН ОЮУТНУУД** (status list `DYNAMIC_1068_STAGE_63`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1068_63:NEW` | ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | process | 679: empty |
| `DT1068_63:PREPARATION` | УДАХГҮЙ ТӨГСӨХ | process | 681: empty |
| `DT1068_63:CLIENT` | ТӨГССӨН | process | 683: empty |
| `DT1068_63:SUCCESS` | Success | success | 685: empty |
| `DT1068_63:FAIL` | Failed | failure | 687: empty |

**Category 65 · МАГИСТРЫН ОЮУТНУУД** (status list `DYNAMIC_1068_STAGE_65`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1068_65:NEW` | ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА | process | — |
| `DT1068_65:PREPARATION` | УДАХГҮЙ ТӨГСӨХ | process | — |
| `DT1068_65:CLIENT` | ТӨГССӨН | process | — |
| `DT1068_65:SUCCESS` | Success | success | — |
| `DT1068_65:FAIL` | Failed | failure | — |

**Category 67 · ДОКТОРЫН ОЮУТНУУД** (status list `DYNAMIC_1068_STAGE_67`)

| Stage ID | Name | Semantics | Robots (template: active/total) |
| --- | --- | --- | --- |
| `DT1068_67:NEW` | Start | process | — |
| `DT1068_67:PREPARATION` | Prepare | process | — |
| `DT1068_67:CLIENT` | Approval | process | — |
| `DT1068_67:SUCCESS` | Success | success | — |
| `DT1068_67:FAIL` | Failed | failure | — |

## 6. Custom fields by entity

Columns: **Field** is the name for `crm.deal.*` and for `crm.item.*` with `useOriginalUfNames: "Y"`. **camel** is the `crm.item.*` default name *(inferred)*. **Type** adds `[]` when multiple. **Notes**: list options as `ID label` (send the ID; XML_IDs are in `enum-options.csv`), the iblock list for school-type fields, ⚠ sensitive (a keyword guess on the label: visa, bank, registration number, ethnicity, passwords; keep these out of student-facing screens), 🤖 written by robots (template IDs), 🎯 watched by triggers, ✖ label says it is being retired. No field is marked required in the export.

Field sets per entity:

- Deal: 136
- Contact: 9
- Company: 4
- SPA 1038 Сургалт: 20
- SPA 1042 Хэлний бэлтгэл: 158
- SPA 1046 Үндсэн анги (mn): 113
- SPA 1050 Үндсэн анги (kr): 68
- SPA 1056 ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ: 31
- SPA 1062 СУРГАЛТЫН АНГИ: 14
- SPA 1068 ЭДҮЛАЙН ОЮУТНУУД: 6

### Deal

Card layout ID per category: `DEALC`, `DEALC_1`, `DEALC_3`, `DEALC_5`, `DEALC_7`, `DEALC_9`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1795444427` | `ufCrm_1795444427` | 1 дэх сургуулийн нэр (Бусад) | string | 5 7 |  |
| `UF_CRM_1795352324` | `ufCrm_1795352324` | 1 дэх сургуулийн элсэх хэл | iblock_element | 7 9 | list (iblock) 63 |
| `UF_CRM_1789722943` | `ufCrm_1789722943` | 1 дэхь мэргэжил | string | 7 9 |  |
| `UF_CRM_1789384615498` | `ufCrm_1789384615498` | 1 дэхь сургуулийн мэргэжил (ашиглалтаас гарах) | string | 7 | ✖ |
| `UF_CRM_1789722957` | `ufCrm_1789722957` | 2 дахь мэргэжил | string | 7 9 |  |
| `UF_CRM_1795444442` | `ufCrm_1795444442` | 2 дахь сургуулийн нэр (Бусад) | string | 7 |  |
| `UF_CRM_1795352351` | `ufCrm_1795352351` | 2 дахь сургуулийн элсэх хэл | iblock_element | 7 9 | list (iblock) 63 |
| `UF_CRM_1785639619` | `ufCrm_1785639619` | 2 дахь сургууль сонгох | iblock_element | 7 9 | list (iblock) 39 |
| `UF_CRM_1789722976` | `ufCrm_1789722976` | 3 дахь мэргэжил | string | 7 9 |  |
| `UF_CRM_1795444453` | `ufCrm_1795444453` | 3 дахь сургуулийн нэр (Бусад) | string | 7 |  |
| `UF_CRM_1795352374` | `ufCrm_1795352374` | 3 дахь сургуулийн элсэх хэл | iblock_element | 7 9 | list (iblock) 63 |
| `UF_CRM_1785639651` | `ufCrm_1785639651` | 3 дахь сургууль сонгох | iblock_element | 7 9 | list (iblock) 41 |
| `UF_CRM_1795422860` | `ufCrm_1795422860` | 300k сургуулийн үнэ | double |  | 🤖 413 |
| `UF_CRM_1795352400` | `ufCrm_1795352400` | 4 дахь сургуулийн элсэх хэл | iblock_element |  | list (iblock) 63 |
| `UF_CRM_1789723007` | `ufCrm_1789723007` | 4 дэх мэргэжил | string |  |  |
| `UF_CRM_1795444464` | `ufCrm_1795444464` | 4 дэх сургуулийн нэр (Бусад) | string |  |  |
| `UF_CRM_1785639689` | `ufCrm_1785639689` | 4 дэх сургууль сонгох | iblock_element |  | list (iblock) 43 |
| `UF_CRM_1789723054` | `ufCrm_1789723054` | 5 дах мэргэжил | string |  |  |
| `UF_CRM_1795444477` | `ufCrm_1795444477` | 5 дахь сургуулийн нэр (Бусад) | string |  |  |
| `UF_CRM_1795352431` | `ufCrm_1795352431` | 5 дахь сургуулийн элсэх хэл | iblock_element |  | list (iblock) 63 |
| `UF_CRM_1785639714` | `ufCrm_1785639714` | 5 дахь сургууль сонгох | iblock_element |  | list (iblock) 45 |
| `UF_CRM_6A98C41D66BDC` | `ufCrm_6A98C41D66BDC` | 6+6 хөтөлбөрийн хичээллэх боломжтой салбар | enumeration |  | `1755` ТӨВ САЛБАР (ЧД, 1-р хороо, Урт цагааны зүүн талд, Дельта төвийн 2 давхарт ) |
| `UF_CRM_1788397256834` | `ufCrm_1788397256834` | 6+6 хөтөлбөрийн хичээллэх цаг | enumeration[] |  | `1757` Өдөр 13:00-15:00 |
| `UF_CRM_1787655271` | `ufCrm_1787655271` | D4 Сонгосон сургууль | iblock_element | 5 | list (iblock) 55 |
| `UF_CRM_WEBFORM_PARTICIPATION_FORMAT` | `ufCrmWebformParticipationFormat` | Event format | enumeration |  | `1997` Virtual (online); `1999` In-person; `2001` I'll watch the recorded stream |
| `UF_CRM_1795355675` | `ufCrm_1795355675` | IELTS оноо | enumeration | 7 9 | `2783` 4.0; `2785` 4.5; `2787` 5.0; `2789` 5.5; `2791` 6.0; `2793` 6.5; `2795` 7.0; `2797` 7.5; `2799` 8.0; `2801` 8.5; `2803` 9.0 |
| `UF_CRM_1795355714` | `ufCrm_1795355714` | TOEFL оноо | double | 7 9 |  |
| `UF_CRM_1795355454` | `ufCrm_1795355454` | TOPIK түвшин | enumeration | 7 9 | `2771` 1; `2773` 2; `2775` 3; `2777` 4; `2779` 5; `2781` 6 |
| `UF_CRM_AUTO_WON_RAN` | `ufCrmAutoWonRan` | Автомат: WON ажилласан | string |  | 🤖 255,265,355,415 · help: UF_CRM_AUTO_WON_RAN |
| `UF_CRM_AUTO_INVOICE_RAN` | `ufCrmAutoInvoiceRan` | Автомат: нэхэмжлэх ажилласан | string |  | 🤖 263,351,555 · help: UF_CRM_AUTO_INVOICE_RAN |
| `UF_CRM_1785636873` | `ufCrm_1785636873` | Ажил эрхлэлтийн байдал | enumeration | 5 7 | `1527` ЕБС сурагч; `1515` 2027 онд ЕБС төгсөх сурагч; `1517` 2028 онд ЕБС төгсөх сурагч; `1519` ЕБС төгссөн - эрхэлсэн тодорхой ажилгүй; `1521` 2027 онд Их сургууль төгсөх оюутан; `1529` 2028 онд Их сургууль төгсөх оюутан; `1523` Бакалаврын оюутан; `1525` Магистрын оюутан; `1531` Ажил эрхэлдэг; `2729` Их сургууль төгссөн |
| `UF_CRM_1782110589` | `ufCrm_1782110589` | Анги | enumeration | 3 | `709` 10-р анги; `711` 11-р анги; `713` 12-р анги |
| `UF_CRM_1779951164` | `ufCrm_1779951164` | Анх ирэхдээ зуучлуулсан компани | enumeration | 9 | `1833` Эдүлайн; `231` Next Education; `233` ITOP Edu; `235` Sets Oyu; `237` World Edupia; `239` KJC; `241` K line; `243` World Korea; `247` Ace education; `249` Elite garnet; `251` Ido class; `253` Nariin garts; `255` SR consulting; `257` Lumo tour llc; `259` Hi korea; `261` Oneroad llc; `245` Хувиараа; `263` Бусад · 🤖 539 |
| `UF_CRM_1782113338` | `ufCrm_1782113338` | Банк | enumeration |  | `719` Хаан банк; `721` Худалдаа хөгжлийн банк; `723` Голомт банк; `725` Төрийн банк; `727` М-банк; `729` Хас банк; `731` Ариг банк · ⚠ |
| `UF_CRM_1782112991` | `ufCrm_1782112991` | Барьцаа төлбөр | money |  |  |
| `UF_CRM_1779887855` | `ufCrm_1779887855` | БНСУ -руу ямар нэг төрлийн виз мэдүүлж байсан эсэх | enumeration | 5 7 | `149` Огт виз мэдүүлж байгаагүй; `151` Аялалын виз мэдүүлээд татгалзсан хариу авсан; `153` Сургалтын виз мэдүүлээд татгалзсан хариу авсан; `155` Виз мэдүүлээд Солонгос руу зорчоод ирсэн; `2633` Хууль бусаар оршин сууж байсан · ⚠ · 🎯 33 |
| `UF_CRM_1779886547` | `ufCrm_1779886547` | Боломжит хичээлийн цаг | enumeration |  | `105` 10:00-12:00; `107` 13:00-15:00; `109` 16:00-18:00; `111` 18:00-20:00; `113` 14:00-16:00 (WEEKEND); `115` 08:00-09:30 (ЭРТЭЧ) |
| `UF_CRM_1795355741` | `ufCrm_1795355741` | Бусад хэлний оноо | string | 7 9 |  |
| `UF_CRM_1795011715` | `ufCrm_1795011715` | Бүртгэлийн формын холбоос | string | 1 |  |
| `UF_CRM_1787839771845` | `ufCrm_1787839771845` | Бүртгэлийн хураамж | money |  |  |
| `UF_CRM_1789181770267` | `ufCrm_1789181770267` | Бүртгэлийн хураамж төлсөн өдөр | date | 9 | 🤖 565 · 🎯 91 |
| `UF_CRM_1787840057199` | `ufCrm_1787840057199` | Бүртгэлийн хураамжийн төрөл | enumeration | 5 | `1683` Үндсэн - 330,000₮; `1685` Урамшуулалтай - 0₮; `1687` Сургалтын төвийн суралцагч - 0₮ |
| `UF_CRM_1795152318460` | `ufCrm_1795152318460` | Бүртгэлийн хураамжийн төрөл KR | enumeration | 9 | `2751` Төлбөртэй; `2753` Үнэгүй; `2755` Урамшуулал · 🤖 413,415 |
| `UF_CRM_1788509955192` | `ufCrm_1788509955192` | Бүртгэх боломжгүй шалтгаан | enumeration | 7 | `1783` Эцэг эхийн визний асуудалтай; `1785` Хэлний шаардлага хангахгүй |
| `UF_CRM_1785635263` | `ufCrm_1785635263` | Бүртгүүлж байсан эсэх | enumeration |  | `1503` Бүртгэлтэй; `1505` Бүртгэлгүй · 🤖 539 |
| `UF_CRM_1782214312` | `ufCrm_1782214312` | Бүртгүүлж буй хот | enumeration | 7 | `793` Улаанбаатар; `795` Эрдэнэт |
| `UF_CRM_1779031367` | `ufCrm_1779031367` | Гар үүсэл | enumeration |  | `49` Казак; `51` Монгол; `53` Буриад; `55` Туа · ⚠ |
| `UF_CRM_1779951833` | `ufCrm_1779951833` | Гомдол/санлын төрөл | enumeration | 1 | `329` Үйлчилгээ, үйл ажиллагаатай холбоотой; `331` Хэлний бэлтгэлийн зөвлөх ажилтантай холбоотой; `333` Үндсэн ангийн зөвлөх ажилтантай холбоотой; `335` Сөүл салбарын зөвлөх ажилтантай холбоотой; `337` Сургалтын төвийн багштай холбоотой; `339` Бусад |
| `UF_CRM_1790518341559` | `ufCrm_1790518341559` | Гэрээ байгуулах төрөл | enumeration | 9 | `2009` Онлайн; `2011` Оффис |
| `UF_CRM_1795160621745` | `ufCrm_1795160621745` | Гэрээ баталгаажсан эсэх | enumeration | 9 | `2757` Тийм; `2759` Цуцалсан · 🎯 149 |
| `UF_CRM_1795160647816` | `ufCrm_1795160647816` | Гэрээ баталгаажуулах холбоос | string | 9 |  |
| `UF_CRM_1795160668496` | `ufCrm_1795160668496` | Гэрээ баталгаажуулсан огноо | date | 9 |  |
| `UF_CRM_1782108636` | `ufCrm_1782108636` | Гэрээ дуусах хугацаа | date | 3 |  |
| `UF_CRM_1782108610` | `ufCrm_1782108610` | Гэрээ эхлэх хугацаа | date | 3 |  |
| `UF_CRM_1795359989` | `ufCrm_1795359989` | Гэрээний сургуулиуд | string |  | 🤖 349,413 |
| `UF_CRM_1795160679776` | `ufCrm_1795160679776` | Гэрээний холбоос | string | 9 |  |
| `UF_CRM_1789377157591` | `ufCrm_1789377157591` | Д2 - Бүртгэлийн хураамжийн төрөл | enumeration | 7 | `1837` 1 сургууль - 0₮; `1839` 2 сургууль - 385,000₮; `1841` Сургалтын төвийн суралцагч - 0₮; `2109` 2 сургууль - 770,000₮; `2875` Урамшуулал - 330,000₮ · 🤖 565 |
| `UF_CRM_1779949968` | `ufCrm_1779949968` | Д2 - Хэлний оноотой эсэх (ашиглалтаас гарах)) | enumeration | 7 | `163` Солонгос хэл; `165` Англи хэл; `167` Оноогүй · ✖ |
| `UF_CRM_1779949908` | `ufCrm_1779949908` | Д4 - Хамгийн сүүлд сургууль төгссөн он | string | 5 |  |
| `UF_CRM_1782113268` | `ufCrm_1782113268` | Данс | string |  | ⚠ |
| `UF_CRM_1793610609547` | `ufCrm_1793610609547` | Зөвлөгөө авсан өдөр - Д2 | date | 7 |  |
| `UF_CRM_1790060023414` | `ufCrm_1790060023414` | Зөвлөгөө мэдээлэл авсан өдөр | date | 5 |  |
| `UF_CRM_1791265158` | `ufCrm_1791265158` | КОД Суралцах түвшин | string |  | 🤖 249 |
| `UF_CRM_1791265134` | `ufCrm_1791265134` | КОД Сургалтын төрөл | string |  | 🤖 249 |
| `UF_CRM_1791265239` | `ufCrm_1791265239` | КОД Хичээллэх салбар | string |  | 🤖 249 |
| `UF_CRM_1791265217` | `ufCrm_1791265217` | КОД Хичээллэх цаг | string |  | 🤖 249 |
| `UF_CRM_1791265189` | `ufCrm_1791265189` | КОД Хичээллэх өдөр | string |  | 🤖 249 |
| `UF_CRM_1779951654` | `ufCrm_1779951654` | Лавлагааны төрөл | enumeration | 1 | `279` Хэлний бэлтгэл; `281` Үндсэн анги; `283` Сургалтын төв; `285` Сөүл салбар; `287` Хаяг байршил цагийн хуваарь |
| `UF_CRM_1779886499` | `ufCrm_1779886499` | Мэдээллийн эх сурвалж | enumeration | 3 5 7 | `91` Facebook; `93` Instagram; `1011` Website; `1013` Google хайлт; `97` Танил; `95` Tiktok; `1015` Сургалт; `99` Экспо; `101` Зуучлал зөвлөх (D2, D4); `1017` Хэвлэмэл зар сурталчилгаа; `1019` Facebook group; `1021` Сургуулийн монгол ажилтан; `103` Бусад · 🤖 539 |
| `UF_CRM_1788694430` | `ufCrm_1788694430` | Оюутны авсан тэтгэлэг | iblock_element[] | 5 | list (iblock) 65 · 🤖 565 |
| `UF_CRM_1785635314` | `ufCrm_1785635314` | Оюутны дугаар | string |  |  |
| `UF_CRM_1791265335` | `ufCrm_1791265335` | Сарын төлбөр | money |  |  |
| `UF_CRM_1781509706` | `ufCrm_1781509706` | Солонгос хэл сурч байгаа зорилго | enumeration |  | `663` TOPIK-н оноотой болж, БНСУ-д бакалавраар суралцах; `665` TOPIK-н оноотой болж, БНСУ-д магистраар суралцах; `667` Анхан шатны мэдлэгтэй болох; `669` Сонирхолоороо; `671` Хэлний бэлтгэлд сурахын өмнө тодорхой суурь түвшинтэй болох; `673` Бусад / Шалтгаанаа бичих / |
| `UF_CRM_1781508962` | `ufCrm_1781508962` | Солонгос хэл сурч байсан эсэх | enumeration |  | `617` Тийм; `619` Үгүй |
| `UF_CRM_1791257294968` | `ufCrm_1791257294968` | Сонгосон сургалтын анги | string | 3 |  |
| `UF_CRM_1791774372` | `ufCrm_1791774372` | Сонгосон сургалтын анги - Auto | iblock_element |  | list (iblock) 67 |
| `UF_CRM_1785406192` | `ufCrm_1785406192` | Сонгосон сургууль | iblock_element | 7 9 | list (iblock) 37 |
| `UF_CRM_1779950590` | `ufCrm_1779950590` | Сонирхож буй мэргэжил | string | 7 |  |
| `UF_CRM_1779950555` | `ufCrm_1779950555` | Сонирхож буй сургууль | enumeration | 7 | `205` Top 5д ордог их сургууль; `207` Тэтгэлэг өндөр их сургууль; `209` Сөүлд байрладаг их сургууль; `211` Төлбөр хямд их сургууль; `213` Байрлал хамаагүй тэтгэлэг сайн, төлбөр хямд сургууль; `215` Бусад |
| `UF_CRM_1781509553` | `ufCrm_1781509553` | Сурагчийн төрөл | enumeration |  | `647` 6-9р анги; `649` 10-11р анги; `651` 12-р анги; `653` ЕБС төгссөн; `655` Оюутан; `657` Их, дээд сургууль төгссөн; `659` Ажил хийдэг; `661` Бусад |
| `UF_CRM_1782113193` | `ufCrm_1782113193` | Суралцах боломжтой салбар | enumeration |  | `715` ТӨВ САЛБАР (ЧД, 1-р хороо, Урт цагааны зүүн талд, Дельта төвийн 2 давхарт ); `717` ЭРХИ САЛБАР (БГД, Баруун 4 зам, Гранд Плазагийн зүүн талд, Эрхи төвийн 8 давхар, 803/806 тоот) |
| `UF_CRM_1781509526` | `ufCrm_1781509526` | Суралцсан хугацаа | enumeration |  | `635` 1 сар; `637` 1-3 сар; `639` 3-6 сар; `641` 6-с дээш сар; `643` 1 жил; `645` 1 жилээс дээш |
| `UF_CRM_1782108767` | `ufCrm_1782108767` | Сургагч багш | employee | 3 | 🤖 249 |
| `UF_CRM_1779951784` | `ufCrm_1779951784` | Сургалтын төв | enumeration | 1 | `323` Сургалтын төвийн шинэ элсэлт; `325` Багшийн мэдээлэл; `327` Урамшуулал |
| `UF_CRM_1791776987` | `ufCrm_1791776987` | Сургалтын цаг | iblock_element | 3 | list (iblock) 57 · 🤖 249 · 🎯 85 |
| `UF_CRM_1789181792644` | `ufCrm_1789181792644` | Сургуулийн онлайн бүртгэлийн хураамж төлсөн өдөр | date |  |  |
| `UF_CRM_1778687161` | `ufCrm_1778687161` | Сургууль | enumeration |  | `45` Ахлах дунд анги; `47` Бага анги |
| `UF_CRM_AUTO_SLOT1_ITEMS` | `ufCrmAutoSlot1Items` | Сургууль 1 item үүссэн | string |  | 🤖 355,415 · help: UF_CRM_AUTO_SLOT1_ITEMS |
| `UF_CRM_AUTO_SLOT2_ITEMS` | `ufCrmAutoSlot2Items` | Сургууль 2 item үүссэн | string |  | 🤖 355,415 · help: UF_CRM_AUTO_SLOT2_ITEMS |
| `UF_CRM_AUTO_SLOT3_ITEMS` | `ufCrmAutoSlot3Items` | Сургууль 3 item үүссэн | string |  | 🤖 355,415 · help: UF_CRM_AUTO_SLOT3_ITEMS |
| `UF_CRM_AUTO_SLOT4_ITEMS` | `ufCrmAutoSlot4Items` | Сургууль 4 item үүссэн | string |  | 🤖 355,415 · help: UF_CRM_AUTO_SLOT4_ITEMS |
| `UF_CRM_AUTO_SLOT5_ITEMS` | `ufCrmAutoSlot5Items` | Сургууль 5 item үүссэн | string |  | 🤖 355,415 · help: UF_CRM_AUTO_SLOT5_ITEMS |
| `UF_CRM_1779950008` | `ufCrm_1779950008` | Сурч байгаа/байсан сургалтын төвийн нэр | enumeration | 7 | `169` Eduline; `171` Molly class; `173` Боломж; `175` Ido; `177` Ganada; `179` Сэжүн Хагдан; `181` Бусад · 🤖 305,323,565,585,587 |
| `UF_CRM_1785635679` | `ufCrm_1785635679` | Сурч буй сургуулийн нэр | string |  | 🤖 539 |
| `UF_CRM_1779951046` | `ufCrm_1779951046` | Сурч буй хэлний бэлтгэлийн сургуулийн нэр | string | 9 |  |
| `UF_CRM_1791257905674` | `ufCrm_1791257905674` | Суудал баталгаажсан эсэх | enumeration | 3 | `2273` Тийм; `2275` Үгүй · 🤖 255 |
| `UF_CRM_1779951760` | `ufCrm_1779951760` | Сөүл салбар | enumeration | 1 | `317` Солонгос дахь салбарын орчуулга; `319` Зөвлөхийн мэдээлэл; `321` Бүрдүүлэх материалтай холбоотой |
| `UF_CRM_1781515601` | `ufCrm_1781515601` | Тохирсон түвшин | enumeration | 3 | `691` 1-A; `693` 1-B; `695` 2-A; `697` 2-B; `699` 3-A; `701` 3-B; `703` 4-A; `705` 4-B; `707` 5 (TOPIK) · 🤖 249 · 🎯 85 |
| `UF_CRM_1786525641868` | `ufCrm_1786525641868` | Түвшин тогтоох шалгалтанд хамрагдах эсэх | boolean |  |  |
| `UF_CRM_1783302810` | `ufCrm_1783302810` | Төлбөрийн давтамж | enumeration |  | `805` Сар бүр; `807` Улирал бүр; `809` 6 сар; `811` 12 сар |
| `UF_CRM_1781509502` | `ufCrm_1781509502` | Хаана сурч байсан бэ? | enumeration |  | `621` Солонгос хэл заадаг ЕБС-н сургууль; `623` Боломж; `625` Molly's Class; `627` iDO Class; `629` Ganada; `631` Sejeong Hakdang; `633` Бусад |
| `UF_CRM_1785138229` | `ufCrm_1785138229` | Хаанаас бүртгүүлж байгаа вэ? | enumeration |  | `1035` Монгол-оос; `1037` Солонгос-оос · 🤖 539 |
| `UF_CRM_1782214266` | `ufCrm_1782214266` | Хаанаас бүртгүүлж байгаагаа сонгох | enumeration |  | `789` Монгол-оос; `791` Солонгос-оос · 🤖 539,565 |
| `UF_CRM_1782214436` | `ufCrm_1782214436` | Хамгийн сүүлд сургууль төгссөн он | double | 7 |  |
| `UF_CRM_1785636985` | `ufCrm_1785636985` | Хамгийн сүүлд сургууль төгссөн сургуулийн голч дүн | string | 7 |  |
| `UF_CRM_1785660288` | `ufCrm_1785660288` | Хариуцсан зөвлөх | employee | 7 9 | 🤖 347,409 |
| `UF_CRM_1783302755` | `ufCrm_1783302755` | Хичээл эхлэх хугацаа | date |  |  |
| `UF_CRM_1791265298` | `ufCrm_1791265298` | Хичээл эхлэх өдөр | date | 3 | 🤖 249 · 🎯 85 |
| `UF_CRM_1791270337914` | `ufCrm_1791270337914` | Хичээллэх салбар | enumeration |  | `2313` Салбар 1 : Дельта төв; `2315` Салбар 2 : Эрхи төв |
| `UF_CRM_1791776373` | `ufCrm_1791776373` | Хичээллэх салбар - Auto | iblock_element | 3 | list (iblock) 71 · 🤖 249 · 🎯 85 |
| `UF_CRM_1795349329275` | `ufCrm_1795349329275` | Хураамж нэмэгдсэн | boolean | 5 | 🤖 261 |
| `UF_CRM_1779951697` | `ufCrm_1779951697` | Хэлний бэлтгэл | enumeration | 1 | `289` Хэлний бэлтгэлийн элсэлт; `291` Зөвлөхийн мэдээлэл; `293` Бүрдүүлэх материалтай холбоотой; `295` Үл хөдлөх цуцлахтай холбоотой мэдээлэл; `297` Урамшуулал; `299` Эвент, экспо үйл ажиллагаа |
| `UF_CRM_1785635841` | `ufCrm_1785635841` | Хэлний бэлтгэлийн левел | double |  |  |
| `UF_CRM_1779951119` | `ufCrm_1779951119` | Хэлний бэлтгэлийн одоо сурч буй лэвэл | enumeration | 9 | `217` 1; `219` 2; `221` 3; `223` 4; `225` 5; `227` 6; `229` Бусад · 🤖 539 |
| `UF_CRM_1785636278` | `ufCrm_1785636278` | Хэлний оноо | string | 7 9 |  |
| `UF_CRM_1785636401` | `ufCrm_1785636401` | Хэлний оноогүй | enumeration | 9 | `1507` Сургуулийн түвшин тогтоох шалгалт өгөх; `1509` Топик шалгалт өгсөн хариу хүлээж буй; `1511` Топик өгнө; `1513` Хэлний бэлтгэлийн левелээр элсэх |
| `UF_CRM_1795068345` | `ufCrm_1795068345` | Хэлний онооны төрөл (ашиглалтаас гарах) | enumeration[] | 7 9 | `2679` IELTS; `2681` TOPIK; `2683` TOEIC; `2685` TEPS; `2687` Байхгүй; `2689` Бусад · ✖ |
| `UF_CRM_1785657228` | `ufCrm_1785657228` | Хэлний оноотой эсэх | iblock_element |  | list (iblock) 53 |
| `UF_CRM_1779950437` | `ufCrm_1779950437` | Хэлний оноотой эсэх (ашиглалтаас гарах) | enumeration | 9 | `191` IELTS; `193` TOEFL; `195` TOPIK; `197` Үгүй · ✖ |
| `UF_CRM_1779950507` | `ufCrm_1779950507` | Хэлний шалгалт өгөх эсэх | enumeration |  | `199` Сургуулийн түвшин тогтоох шалгалт; `201` Солонгос хэлний шалгалт; `203` Англи хэлний шалгалт; `1567` Хэлний оноогоор сургуульд элсэнэ |
| `UF_CRM_1779886415` | `ufCrm_1779886415` | Хэрэглэгчийн төрөл | enumeration | 3 7 | `57` 6-9-р анги; `59` 10-11-р анги; `61` 12-р анги; `63` ЕБС төгссөн; `65` Оюутан; `67` Их, дээд сургууль төгссөн; `69` Ажил хийдэг; `71` Бусад |
| `UF_CRM_1779887818` | `ufCrm_1779887818` | Хэрэглэгчийн төрөл | enumeration |  | `137` Энэ жил ЕБС төгсөх сурагч; `139` Сурагч; `141` Оюутан; `143` Ажил эрхэлдэг; `145` Энэ жил Их сургууль төгсөх оюутан; `147` Эрхэлсэн ажилгүй ЕБС төгсөгч |
| `UF_CRM_1795152770637` | `ufCrm_1795152770637` | Хөнгөлөлт % (Урамшуулал) | double | 5 9 |  |
| `UF_CRM_1792221807` | `ufCrm_1792221807` | Эдүлайн - Хэлний бэлтгэлийн сургууль | iblock_element | 9 | list (iblock) 55 · 🤖 539 |
| `UF_CRM_1779886465` | `ufCrm_1779886465` | Элсэж буй ангийн түвшин | enumeration |  | `81` Суурьгүй анхан шат; `83` Суурьтай анхан шат; `85` Дунд шат; `87` Гүнзгий шат; `89` TOPIK ТАКТИК; `1745` 6+6 ХӨТӨЛБӨР |
| `UF_CRM_1779886441` | `ufCrm_1779886441` | Элсэж буй ангийн төрөл | enumeration |  | `73` Үндсэн - 5 өдөр; `2293` Үндсэн - 3 өдөр; `75` Online; `77` WEEKEND анги; `79` ЭРТЭЧ анги; `2295` 6+6 хөтөлбөр |
| `UF_CRM_1791775656` | `ufCrm_1791775656` | Элсэж буй ангийн төрөл - Auto | iblock_element | 3 | list (iblock) 69 · 🤖 249 · 🎯 85 |
| `UF_CRM_1785654583` | `ufCrm_1785654583` | Элсэлтийн он | iblock_element | 5 7 9 | list (iblock) 47 · 🎯 31,33 |
| `UF_CRM_1785654620` | `ufCrm_1785654620` | Элсэлтийн улирал | iblock_element | 5 7 9 | list (iblock) 49 · 🎯 31,33 |
| `UF_CRM_1788675680` | `ufCrm_1788675680` | Элсэн орох хэлний сонголт | iblock_element[] | 7 9 | list (iblock) 63 · 🤖 565 |
| `UF_CRM_1785657202` | `ufCrm_1785657202` | Элсэн орох хөтөлбөр | iblock_element | 7 9 | list (iblock) 61 |
| `UF_CRM_RECONTACT_DATE` | `ufCrmRecontactDate` | Эргэн холбогдох огноо | date |  | help: UF_CRM_RECONTACT_DATE |
| `UF_CRM_RECONTACT_REASON` | `ufCrmRecontactReason` | Эргэн холбогдох шалтгаан | string |  | help: UF_CRM_RECONTACT_REASON |
| `UF_CRM_1792212830688` | `ufCrm_1792212830688` | Эцэг эх, асран хамгаалагч нь Солонгос улсын G1 /цагаачлалын виз/-ний хүсэлт гаргаж байсан эсэх | enumeration | 5 7 | `2637` Тийм; `2639` Үгүй · ⚠ · 🎯 33 |
| `UF_CRM_1779949846` | `ufCrm_1779949846` | Эцэг/эх өмнө нь Солонгос улсад хууль бусаар оршин сууж байсан эсэх | enumeration | 5 7 | `157` Тийм; `159` Үгүй; `161` Одоо хууль бусаар оршин суудаг · 🎯 27,33 |
| `UF_CRM_1779951728` | `ufCrm_1779951728` | Үндсэн анги | enumeration | 1 | `301` ТОПИК оноогоор элсэх элсэлт; `303` Англи хэлний оноогоор элсэх элсэлт; `305` Сургуулийн шалгалтаар элсэх элсэлт; `307` Монгол хэлээр элсэх элсэлт; `309` Зөвлөхийн мэдээлэл; `311` Бүрдүүлэх материалтай холбоотой; `313` Урамшуулал; `315` Эвент, экспо үйл ажиллагаа |

### Contact

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_1779882735` | `ufCrm_1779882735` | Гадаад пасспортын дугаар | string | yes | ⚠ |
| `UF_CRM_1788076462` | `ufCrm_1788076462` | Нэр / крилл/ | string | yes |  |
| `UF_CRM_1788076480` | `ufCrm_1788076480` | Овог /крилл/ | string | yes |  |
| `UF_CRM_1779882720` | `ufCrm_1779882720` | Регистрийн дугаар | string | yes | ⚠ |
| `UF_CRM_1795502935` | `ufCrm_1795502935` | Солонгос утасны дугаар | double |  |  |
| `UF_CRM_1788611335` | `ufCrm_1788611335` | Сургалтын төвийн түвшин | enumeration | yes | `1795` 1-р түвшин төгссөн; `1797` 2-р түвшин төгссөн; `1799` 3-р түвшин төгссөн; `1801` 4-р түвшин төгссөн; `1803` 5-р түвшин төгссөн; `1805` 6-р түвшин төгссөн |
| `UF_CRM_1779882709` | `ufCrm_1779882709` | Хамгийн сүүлд төгссөн сургуулийн голч дүн | string | yes |  |
| `UF_CRM_1779882699` | `ufCrm_1779882699` | Хамгийн сүүлд төгссөн сургуулийн нэр | string | yes |  |
| `UF_CRM_1788404690` | `ufCrm_1788404690` | Хүйс | enumeration | yes | `1759` Эрэгтэй; `1761` Эмэгтэй |

### Company

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_DIRECTOR_SIGN` | `UF_DIRECTOR_SIGN` | CEO's signature | file |  |  |
| `UF_ACCOUNTANT_SIGN` | `UF_ACCOUNTANT_SIGN` | Chief Accountant's signature | file |  |  |
| `UF_STAMP` | `UF_STAMP` | Company stamp | file |  |  |
| `UF_LOGO` | `UF_LOGO` | Logo | file |  |  |

### SPA 1038 Сургалт

Card layout ID per category: `DYNAMIC_1038C_15`, `DYNAMIC_1038C_29`, `DYNAMIC_1038C_49`, `DYNAMIC_1038C_51`, `DYNAMIC_1038C_53`, `DYNAMIC_1038C_55`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_7_1788427438024` | `ufCrm7_1788427438024` | Авсан шалгалтын оноо | string | 15 29 |  |
| `UF_CRM_7_1788427448893` | `ufCrm7_1788427448893` | Авсан шалгалтын түвшин | string | 15 29 |  |
| `UF_CRM_7_1791808238` | `ufCrm7_1791808238` | Ирсэн тоо | double | 15 |  |
| `UF_CRM_7_1792151935422` | `ufCrm7_1792151935422` | Одоо суралцаж байгаа түвшин | enumeration | 15 | `2609` 1A; `2611` 1B; `2613` 2A; `2615` 2B; `2617` 3A; `2619` 3B; `2621` 4A; `2623` 4B; `2625` 5A; `2627` 5B; `2629` 6A; `2631` 6B · 🤖 299,309,313,571 |
| `UF_CRM_7_1791805636` | `ufCrm7_1791805636` | Сонгосон сургалтын анги - Auto | string | 15 | 🤖 255 |
| `UF_CRM_7_1791866068590` | `ufCrm7_1791866068590` | Сургалтын SPA ID | string | 15 | 🤖 297,301 |
| `UF_CRM_7_1791808257` | `ufCrm7_1791808257` | Тасалсан тоо | double | 15 |  |
| `UF_CRM_7_1788427401260` | `ufCrm7_1788427401260` | ТОПИК-н багшийн нэр | string | 15 29 |  |
| `UF_CRM_7_1788427383060` | `ufCrm7_1788427383060` | ТОПИК-н бүртгэлийн дугаар | string | 15 29 |  |
| `UF_CRM_7_1788427344024` | `ufCrm7_1788427344024` | ТОПИК-н шалгалтанд бүртгүүлсэн эсэх | enumeration | 15 29 | `1763` Тийм; `1765` Үгүй |
| `UF_CRM_7_1788427425360` | `ufCrm7_1788427425360` | ТОПИК-т тэнцсэн эсэх | enumeration | 15 29 | `1767` Тийм; `1769` Үгүй |
| `UF_CRM_7_1788610704` | `ufCrm7_1788610704` | Төлбөр төлсөн эсэх | enumeration | 15 | `1791` Тийм; `1793` Үгүй · 🤖 313,571 |
| `UF_CRM_7_1788609383` | `ufCrm7_1788609383` | Хичээл эхлэх хугацаа | date | 15 | 🤖 255,299,309,571 |
| `UF_CRM_7_1788609287` | `ufCrm7_1788609287` | Хичээлийн цаг | iblock_element | 15 | list (iblock) 57 · 🤖 255 |
| `UF_CRM_7_1791776709` | `ufCrm7_1791776709` | Хичээллэх салбар | iblock_element | 15 | list (iblock) 71 · 🤖 255 |
| `UF_CRM_7_1788427368132` | `ufCrm7_1788427368132` | Хэд дэх ТОПИК-т бүртгүүлсэн | string | 15 29 |  |
| `UF_CRM_7_1788609330` | `ufCrm7_1788609330` | Хэрэглэгчийн төрөл | iblock_element |  | list (iblock) 59 · 🤖 255 |
| `UF_CRM_7_1791808267` | `ufCrm7_1791808267` | Чөлөө авсан тоо | double | 15 |  |
| `UF_CRM_7_1788427516320` | `ufCrm7_1788427516320` | Эдүлайн компаниар зуучлуулах эсэх | enumeration | 15 29 | `1771` Д2 - Бакалавр, Магистр; `1773` Д4 - Хэлний бэлтгэл; `1775` Дараа жил зуучлуулах төлөвлөгөөтэй; `1777` Зуучлуулахгүй |
| `UF_CRM_7_1791776736` | `ufCrm7_1791776736` | Элсэж буй ангийн төрөл | iblock_element | 15 | list (iblock) 69 · 🤖 255 |

### SPA 1042 Хэлний бэлтгэл

Card layout ID per category: `DYNAMIC_1042C_19`, `DYNAMIC_1042C_21`, `DYNAMIC_1042C_41`, `DYNAMIC_1042C_43`, `DYNAMIC_1042C_47`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_9_1787556064` | `ufCrm9_1787556064` |  | file[] |  |  |
| `UF_CRM_9_1789658306997` | `ufCrm9_1789658306997` |  Дотуур байрны журамтай танилцсан бичиг | file |  |  |
| `UF_CRM_9_1787556328` | `ufCrm9_1787556328` |  Иргэний эрүүгийн хариуцлага хүлээж байгаа эсэх лавлагаа | boolean | 21 |  |
| `UF_CRM_9_1787546738` | `ufCrm9_1787546738` |  Хэлний оноо | string | 19 | 🤖 265,497 |
| `UF_CRM_9_1787546759` | `ufCrm9_1787546759` |  Хэлний оноотой эсэх | enumeration | 19 | `1665` Солонгос хэл; `1667` Англи хэл; `1669` Оноогүй · 🤖 497 |
| `UF_CRM_9_1790892204605` | `ufCrm9_1790892204605` | 1-р улиралд тэнцсэн эсэх | enumeration | 43 | `2159` ТЭНЦСЭН; `2161` ТЭНЦЭЭГҮЙ · 🎯 69 |
| `UF_CRM_9_1790892234779` | `ufCrm9_1790892234779` | 1-р улирлын дүн | string | 43 | 🎯 69 |
| `UF_CRM_9_1790892224280` | `ufCrm9_1790892224280` | 1-р улирлын ирц | string | 43 | 🎯 69 |
| `UF_CRM_9_1790893096780` | `ufCrm9_1790893096780` | 1-р улирлын тэмдэглэл | string | 43 |  |
| `UF_CRM_9_1790893239889` | `ufCrm9_1790893239889` | 2-р улиралд тэнцсэн эсэх | enumeration | 43 | `2189` ТЭНЦСЭН; `2191` ТЭНЦЭЭГҮЙ · 🎯 71 |
| `UF_CRM_9_1790893296720` | `ufCrm9_1790893296720` | 2-р улирлын дүн | string | 43 |  |
| `UF_CRM_9_1790893284549` | `ufCrm9_1790893284549` | 2-р улирлын ирц | string | 43 |  |
| `UF_CRM_9_1790893309756` | `ufCrm9_1790893309756` | 2-р улирлын тэмдэглэл | string | 43 |  |
| `UF_CRM_9_1790893353362` | `ufCrm9_1790893353362` | 3-р улиралд тэнцсэн эсэх | enumeration | 43 | `2193` ТЭНЦСЭН; `2195` ТЭНЦЭЭГҮЙ · 🎯 73 |
| `UF_CRM_9_1790893375294` | `ufCrm9_1790893375294` | 3-р улирлын дүн | string | 43 |  |
| `UF_CRM_9_1790893365277` | `ufCrm9_1790893365277` | 3-р улирлын ирц | string | 43 |  |
| `UF_CRM_9_1790893386022` | `ufCrm9_1790893386022` | 3-р улирлын тэмдэглэл | string | 43 |  |
| `UF_CRM_9_1790893422358` | `ufCrm9_1790893422358` | 4-р улиралд тэнцсэн эсэх | enumeration | 43 | `2197` ТЭНЦСЭН; `2199` ТЭНЦЭЭГҮЙ · 🎯 75 |
| `UF_CRM_9_1790893441405` | `ufCrm9_1790893441405` | 4-р улирлын дүн | string | 43 |  |
| `UF_CRM_9_1790893432284` | `ufCrm9_1790893432284` | 4-р улирлын ирц | string | 43 |  |
| `UF_CRM_9_1790893454772` | `ufCrm9_1790893454772` | 4-р улирлын тэмдэглэл | string | 43 |  |
| `UF_CRM_9_1788612822` | `ufCrm9_1788612822` | Calendar link | url |  | 🤖 361,375 |
| `UF_CRM_9_1789392827330` | `ufCrm9_1789392827330` | D4 UNIVERSITY ID | string |  | 🤖 593,643 · 🎯 37 |
| `UF_CRM_9_1789396770522` | `ufCrm9_1789396770522` | LEVEL TEST авах өдөр | datetime | 21 41 | 🤖 593,643 |
| `UF_CRM_9_1787908711202` | `ufCrm9_1787908711202` | UF_CRM_9_1787908711202 | file |  |  |
| `UF_CRM_9_DORM_INV_SENT` | `ufCrm9DormInvSent` | Автомат: байрны нэхэмжлэл илгээсэн | string |  | 🤖 725 |
| `UF_CRM_9_MEDIATION_INV_RAN` | `ufCrm9MediationInvRan` | Автомат: зуучлалын нэхэмжлэх үүсгэсэн | string |  | 🤖 479 |
| `UF_CRM_9_ARRIVAL_NOTIFIED` | `ufCrm9ArrivalNotified` | Автомат: ирсэн эсэх мэдэгдэл явсан | string |  | 🤖 533,535,649 |
| `UF_CRM_9_TICKET_MAIL_SENT` | `ufCrm9TicketMailSent` | Автомат: тийзний имейл явсан | string |  | 🤖 485,511 |
| `UF_CRM_9_LEVEL_TEST_NOTIFIED` | `ufCrm9LevelTestNotified` | Автомат: шалгалтын өдөр мэдэгдсэн | string |  | 🤖 725 |
| `UF_CRM_9_PROPERTY_MAIL_SENT` | `ufCrm9PropertyMailSent` | Автомат: үл хөдлөхийн имейл явсан | string |  | 🤖 477,591 |
| `UF_CRM_9_1787547279` | `ufCrm9_1787547279` | Ажил цалингийн тодорхойлолт | boolean |  |  |
| `UF_CRM_9_1787547224` | `ufCrm9_1787547224` | Апостиль гэрчилгээ | boolean |  |  |
| `UF_CRM_9_1787556268` | `ufCrm9_1787556268` | Апостиль гэрчилгээ юмуу сүүлд төгссөн сургуулийн боловсролын гэрчилгээ /эх хувь/  | boolean | 21 | help: - Ахлах сургууль төгссөн бол: Бүрэн дунд боловсролын үнэмлэх - Их, дээд сургууль төгссөн бол: Бакалаврын диплом - Коллеж |
| `UF_CRM_9_1788076116` | `ufCrm9_1788076116` | Байршил, хаяг, талбайн хэмжээ  | string |  | 🎯 49,53 |
| `UF_CRM_9_1788076107` | `ufCrm9_1788076107` | Барьцаа хөрөнгийн нэр, зориулалт | string |  | 🎯 49,53 |
| `UF_CRM_9_1788076059` | `ufCrm9_1788076059` | Барьцаалуулагч нэр | string |  | 🎯 49,53 |
| `UF_CRM_9_1788076044` | `ufCrm9_1788076044` | Барьцаалуулагч овог | string |  | 🎯 49,53 |
| `UF_CRM_9_1788077013` | `ufCrm9_1788077013` | Барьцаалуулагчийн оршин суугаа хаяг | string |  | 🎯 49,53 |
| `UF_CRM_9_1787556030` | `ufCrm9_1787556030` | Барьцааны гэрээ байгуулах | boolean |  |  |
| `UF_CRM_9_1788076212` | `ufCrm9_1788076212` | Барьцааны зүйлийг өөр этгээдэд барьцаалуулсан эсэх  | string |  | 🎯 49,53 |
| `UF_CRM_9_1790892501690` | `ufCrm9_1790892501690` | БАРЬЦААТ БАТАЛГААНЫ ГЭРЭЭ | enumeration | 43 | `2185` Барьцаанд байгаа; `2187` Сулласан · 🤖 517 |
| `UF_CRM_9_1787828487541` | `ufCrm9_1787828487541` | Батлан даагч нь АЖИЛ ЭРХЭЛДЭГ | boolean |  | help: Ажил цалингийн тодорхойлолт Нийгмийн даатгалын лавлагаа |
| `UF_CRM_9_1787828592581` | `ufCrm9_1787828592581` | Батлан даагч нь КОМПАНИТАЙ | boolean |  | help: Компанийн УБГ Компанийн тодорхойлолт Дансны хураангуй хуулга |
| `UF_CRM_9_1787828554349` | `ufCrm9_1787828554349` | Батлан даагч нь МАЛЧИН | boolean |  | help: Малчны үнэмлэх Засаг даргын тодорхойлолт Дансны хураангуй хуулга |
| `UF_CRM_9_1787828611849` | `ufCrm9_1787828611849` | Батлан даагч нь ТЭЭВРИЙН ХЭРЭГСЛЭЭР ОРЛОГО ОЛДОГ | boolean |  | help: Тээврийн хэрэгслийн гэрчилгээ Тээврийн хэрэгслийн зураг Хороо болон засаг даргын тодорхойлолт /жнь: том тэргээр тээвэрт  |
| `UF_CRM_9_1787828576648` | `ufCrm9_1787828576648` | Батлан даагч нь ХУВИАРАА БИЗНЕС ЭРХЭЛДЭГ | boolean |  | help: Түрээсийн тодорхойлолт Түрээсийн гэрээ Түрээсийн ҮА-тай холбоотой зураг Дансны хураангуй хуулга |
| `UF_CRM_9_1795444592` | `ufCrm9_1795444592` | Бусад сургуулийн нэр | string |  | 🤖 265 |
| `UF_CRM_9_1790885173167` | `ufCrm9_1790885173167` | Виз гарсан өдөр | date | 21 41 | ⚠ · 🤖 485 |
| `UF_CRM_9_1789662424167` | `ufCrm9_1789662424167` | Визний ангилал | enumeration |  | `1985` Цахим код; `1987` Шилдэг магадлан - Урилга; `1989` Урилга · ⚠ · 🎯 53 |
| `UF_CRM_9_1790879270969` | `ufCrm9_1790879270969` | Визний материал - Оюутан | file | 21 | ⚠ |
| `UF_CRM_9_1787556002` | `ufCrm9_1787556002` | Визний хураамж 60$ + 57.000 төгрөг | boolean | 21 | ⚠ |
| `UF_CRM_9_1787547208` | `ufCrm9_1787547208` | Гадаад пасспорт эх хувь | boolean | 21 | ⚠ |
| `UF_CRM_9_1787556317` | `ufCrm9_1787556317` | Гэрлэсний бүртгэлгүй лавлагаа | boolean | 21 |  |
| `UF_CRM_9_1787549014` | `ufCrm9_1787549014` | Гэрлэсэн эсэх лавлагаа | boolean |  |  |
| `UF_CRM_9_1787548986` | `ufCrm9_1787548986` | Дансны дэлгэрэнгүй хуулга | boolean |  | ⚠ |
| `UF_CRM_9_1787548977` | `ufCrm9_1787548977` | Дансны хураангуй хуулга | boolean |  | ⚠ |
| `UF_CRM_9_1787548968` | `ufCrm9_1787548968` | Дасны үлдэгдэлтэй тодорхойлолт /10.000$ доошгүй/ | boolean |  |  |
| `UF_CRM_9_1787546916` | `ufCrm9_1787546916` | Дотуур байранд орох эсэх | enumeration | 19 | `1671` Тийм; `1673` Үгүй · 🎯 145 |
| `UF_CRM_9_1789396708088` | `ufCrm9_1789396708088` | Дотуур байранд орох өдөр | date | 21 41 | 🤖 593,643 |
| `UF_CRM_9_DORM_REG_DONE` | `ufCrm9DormRegDone` | Дотуур байрны бүртгэл хийгдсэн | boolean |  | 🎯 155 |
| `UF_CRM_9_1787827791660` | `ufCrm9_1787827791660` | Дотуур байрны нэхэмжлэл | file |  |  |
| `UF_CRM_9_DORM_INVOICE` | `ufCrm9DormInvoice` | Дотуур байрны нэхэмжлэл | file |  |  |
| `UF_CRM_9_1787827811776` | `ufCrm9_1787827811776` | Дотуур байрны төлбөр төлсөн баримт | file |  |  |
| `UF_CRM_9_DORM_RECEIPT` | `ufCrm9DormReceipt` | Дотуур байрны төлбөр төлсөн баримт | file |  | 🎯 159 |
| `UF_CRM_9_1789396658065` | `ufCrm9_1789396658065` | Дотуур байрны төлбөр төлөх хугацаа | datetime |  | 🤖 593,643 |
| `UF_CRM_9_DORM_DEADLINE` | `ufCrm9DormDeadline` | Дотуур байрны төлбөр төлөх хугацаа | date |  |  |
| `UF_CRM_9_1789611954694` | `ufCrm9_1789611954694` | Дотуур байрны хүрэлцээ | enumeration |  | `1965` Хүрэлцээ сайн; `1967` Хүрэлцээ бага; `1969` Дотуур байргүй · 🤖 361,593 |
| `UF_CRM_9_1787548551` | `ufCrm9_1787548551` | Засаг даргын тодорхойлолт | boolean |  |  |
| `UF_CRM_9_1790883872247` | `ufCrm9_1790883872247` | ЗУУЧЛАЛЫН ТӨЛБӨР ТӨЛСӨН ЭСЭХ | enumeration | 21 | `2147` ТИЙМ; `2149` ҮГҮЙ · 🎯 57 |
| `UF_CRM_9_1789671498060` | `ufCrm9_1789671498060` | Зуучлалын төлбөрийн тэтгэлгийн төрөл | enumeration |  | `1991` Үндсэн - 1,650,000₮; `1993` Голч дүн +95А эсвэл +3.5 - 1,150,000₮; `1995` Голч дүн +98А - 0₮ |
| `UF_CRM_9_1787556014` | `ufCrm9_1787556014` | Зуучлалын хөлс /Данс руу шилжүүлнэ/ | boolean |  | ⚠ |
| `UF_CRM_9_1787547248` | `ufCrm9_1787547248` | Иргэний үнэмлэхний хуулбар эсвэл лавлагаа | boolean | 21 | help:  /өөрийн, эцэг, эх, батлан даагчийн/ |
| `UF_CRM_9_1787548698` | `ufCrm9_1787548698` | Компанийн тодорхойлолт | boolean |  |  |
| `UF_CRM_9_1787548688` | `ufCrm9_1787548688` | Компанийн УБГ | boolean |  |  |
| `UF_CRM_9_1787549044` | `ufCrm9_1787549044` | Малчны үнэмлэх | boolean |  |  |
| `UF_CRM_9_1789392201838` | `ufCrm9_1789392201838` | Материал бүрдүүлэлтийн хугацаа | date |  | 🤖 593,643 |
| `UF_CRM_9_1787547286` | `ufCrm9_1787547286` | Нийгмийн даатгалын лавлагаа | boolean |  |  |
| `UF_CRM_9_1788082690` | `ufCrm9_1788082690` | Нислэгийн дугаар | string | 41 |  |
| `UF_CRM_9_1788082672` | `ufCrm9_1788082672` | Нислэгийн өдөр цаг | datetime | 41 |  |
| `UF_CRM_9_1788074866` | `ufCrm9_1788074866` | Нэвтрэх нэр, нууц үг | string |  | ⚠ · 🎯 47 · help: Төлбөр төлөхөд шаардлагатай мэдээлэл |
| `UF_CRM_9_1788082864` | `ufCrm9_1788082864` | Онгоцны тийз - File | file[] | 41 |  |
| `UF_CRM_9_1787546948` | `ufCrm9_1787546948` | Онлайн бүртгэлийн линк | url | 19 | 🤖 363 |
| `UF_CRM_9_1789392220019` | `ufCrm9_1789392220019` | Онлайн бүртгэлийн хугацаа | date |  | 🤖 593,643 |
| `UF_CRM_9_KR_CARRIER` | `ufCrm9KrCarrier` | Оператор | string |  |  |
| `UF_CRM_9_1788694453` | `ufCrm9_1788694453` | Оюутны авсан тэтгэлэг | iblock_element |  | list (iblock) 65 |
| `UF_CRM_9_1787547073` | `ufCrm9_1787547073` | Оюутны илгээсэн материал | file[] | 19 |  |
| `UF_CRM_9_1790892467346` | `ufCrm9_1790892467346` | ОЮУТНЫ СТАТУС | enumeration | 43 | `2177` ✅ ИДЭВХТЭЙ СУРАЛЦАЖ БАЙГАА; `2179` ❌ МОНГОЛД ИРСЭН; `2181` ; `2183` ⬤ АНХААРАХ ШААРДЛАГАТАЙ · 🤖 517 · 🎯 165,167 |
| `UF_CRM_9_1790891565250` | `ufCrm9_1790891565250` | СИМ КАРТ АВАХ ЭСЭХ | enumeration | 41 | `2151` ТИЙМ; `2153` ҮГҮЙ · 🎯 63 |
| `UF_CRM_9_KR_NUMBER` | `ufCrm9KrNumber` | Солонгос дугаар | string |  | 🎯 163 |
| `UF_CRM_9_1789659077071` | `ufCrm9_1789659077071` | Солонгос хэл сурсан хугацаа (Сараар) | string |  |  |
| `UF_CRM_9_1787655637` | `ufCrm9_1787655637` | Сонгосон сургууль | iblock_element | 21 41 43 | list (iblock) 55 · 🤖 265 |
| `UF_CRM_9_1789659160397` | `ufCrm9_1789659160397` | Суралцаж байсан номны нэр | string |  |  |
| `UF_CRM_9_1789659101436` | `ufCrm9_1789659101436` | Суралцаж байсан сургалтын төвийн нэр | string |  |  |
| `UF_CRM_9_1790892350930` | `ufCrm9_1790892350930` | СУРАЛЦАЖ БУЙ ТҮВШИН | enumeration | 43 | `2175` LEVEL 0; `2163` LEVEL 1; `2165` LEVEL 2; `2167` LEVEL 3; `2169` LEVEL 4; `2171` LEVEL 5; `2173` LEVEL 6 |
| `UF_CRM_9_1787547201` | `ufCrm9_1787547201` | Суралцах төлөвлөгөөний эссе | boolean |  |  |
| `UF_CRM_9_1788075919` | `ufCrm9_1788075919` | Суралцуулах гэрээний дугаар/тоот | string |  | 🎯 49,53 |
| `UF_CRM_9_1787827741481` | `ufCrm9_1787827741481` | Сургалтын төлбөр төлсөн баримт | file |  | 🎯 43 |
| `UF_CRM_9_1789396642927` | `ufCrm9_1789396642927` | Сургалтын төлбөр төлөх хугацаа | datetime |  | 🤖 593,643 |
| `UF_CRM_9_1787827666520` | `ufCrm9_1787827666520` | Сургалтын төлбөрийн нэхэмжлэл | file |  | 🎯 23 |
| `UF_CRM_9_1788073911` | `ufCrm9_1788073911` | Сургалтын төлбөрийн төрөл | enumeration |  | `1719` Цаас; `1721` Flywire эсвэл Солонгос 1 удаагийн данс; `1723` Мейл - Солонгос 1 удаагийн данс; `1725` Flywire · 🤖 361 |
| `UF_CRM_9_1788694781584` | `ufCrm9_1788694781584` | Сургуулийн хариу | enumeration |  | `1817` ТЭНЦСЭН; `1819` ТЭНЦЭЭГҮЙ · 🤖 591 · 🎯 29,153 |
| `UF_CRM_9_1789391844` | `ufCrm9_1789391844` | СУРГУУЛЬ \| ЭЛСЭЛТ | crm |  | links: LEAD |
| `UF_CRM_9_1787555988` | `ufCrm9_1787555988` | Сүрьеэгийн шинжилгээ  | boolean | 21 |  |
| `UF_CRM_9_1787548714` | `ufCrm9_1787548714` | Татварын тодорхойлолт | boolean |  |  |
| `UF_CRM_9_1789659049404` | `ufCrm9_1789659049404` | ТОПИК онооны сертификат | file |  |  |
| `UF_CRM_9_1789659025379` | `ufCrm9_1789659025379` | ТОПИК оноотой эсэх | enumeration |  | `1971` Оноогүй; `1973` ТОПИК 1; `1975` ТОПИК 2; `1977` ТОПИК 3; `1979` ТОПИК 4; `1981` ТОПИК 5; `1983` ТОПИК 6 |
| `UF_CRM_9_1788082718` | `ufCrm9_1788082718` | Тосох үйлчилгээнд хамрагдах эсэх | enumeration | 41 | `1737` Тийм; `1739` Үгүй  |
| `UF_CRM_9_1789396677148` | `ufCrm9_1789396677148` | Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа | datetime |  | 🤖 593,643 |
| `UF_CRM_9_1790879301988` | `ufCrm9_1790879301988` | Тэтгэлэг баталгаажуулах баримт | file | 21 |  |
| `UF_CRM_9_1787548913` | `ufCrm9_1787548913` | Тээврийн хэрэгслийн гэрчилгээ | boolean |  |  |
| `UF_CRM_9_1787548922` | `ufCrm9_1787548922` | Тээврийн хэрэгслийн зураг | boolean |  |  |
| `UF_CRM_9_LEVEL_TEST_DONE` | `ufCrm9LevelTestDone` | Түвшин тогтоох шалгалт өгсөн | boolean |  | 🎯 157 |
| `UF_CRM_9_1787845538613` | `ufCrm9_1787845538613` | Түвшин тогтоох шалгалт өгөх эсэх | enumeration |  | `1699` Тийм; `1701` Үгүй · 🎯 147 |
| `UF_CRM_9_LEVEL_TEST_AT` | `ufCrm9LevelTestAt` | Түвшин тогтоох шалгалтын өдөр | datetime |  |  |
| `UF_CRM_9_1787548567` | `ufCrm9_1787548567` | Түрээсийн гэрээ | boolean |  |  |
| `UF_CRM_9_1787548559` | `ufCrm9_1787548559` | Түрээсийн тодорхойлолт | boolean |  |  |
| `UF_CRM_9_1787548577` | `ufCrm9_1787548577` | Түрээсийн ҮА-тай холбоотой зураг | boolean |  |  |
| `UF_CRM_9_1787556303` | `ufCrm9_1787556303` | Төрсний бүртгэлийн лавлагаа | boolean | 21 |  |
| `UF_CRM_9_1787547258` | `ufCrm9_1787547258` | Төрсний бүртгэлийн лавлагаа /e-mongolia-с англи эсвэл солонгос хэлээр/ | boolean |  |  |
| `UF_CRM_9_1787547269` | `ufCrm9_1787547269` | Төрөл садангийн лавлагаа | boolean | 21 | help: /эцэг, эх, ах, эгч гэж авах/ |
| `UF_CRM_9_1788076140` | `ufCrm9_1788076140` | Улсын бүртгэлийн дугаар, гэрчилгээний дугаар  | string |  | 🎯 49,53 |
| `UF_CRM_9_1789396743932` | `ufCrm9_1789396743932` | Хилээр нэвтрэх өдөр | date | 21 41 | 🤖 593,643 · help: Хилээр хэдний дотор нэвтэрсэн байхыг оруулна |
| `UF_CRM_9_1789396756712` | `ufCrm9_1789396756712` | Хичээл эхлэх өдөр | datetime | 21 41 | 🤖 593,643 |
| `UF_CRM_9_KR_NUM_FEE` | `ufCrm9KrNumFee` | Холболтын төлбөр | money |  | currency MNT · 🎯 163 |
| `UF_CRM_9_KR_NUM_DATE` | `ufCrm9KrNumDate` | Холбосон огноо | date |  |  |
| `UF_CRM_9_1787548951` | `ufCrm9_1787548951` | Хороо болон засаг даргын тодорхойлолт /жнь: том тэргээр тээвэрт явдаг бол түүнийгээ тусгах г.м/ | boolean |  |  |
| `UF_CRM_9_1789659139801` | `ufCrm9_1789659139801` | Хэддүгээр түвшин хүртэл суралцсан | double |  |  |
| `UF_CRM_9_1789659188302` | `ufCrm9_1789659188302` | Хэддүгээр түвшнээс эхлэн суралцах  | string |  |  |
| `UF_CRM_9_1787547217` | `ufCrm9_1787547217` | Цээж зураг | boolean | 21 |  |
| `UF_CRM_9_1788076164` | `ufCrm9_1788076164` | Эд хөрөнгийн үнэ   | money |  | 🎯 49,53 |
| `UF_CRM_9_1788076150` | `ufCrm9_1788076150` | Эд хөрөнгийн өмчлөх эрхийг бүртгэсэн байгууллагын нэр, огноо  | string |  | 🎯 49,53 |
| `UF_CRM_9_1790840119624` | `ufCrm9_1790840119624` | Элсэлтийн материал бүрэн болсон эсэх | enumeration |  | `2119` ТИЙМ; `2121` ҮГҮЙ · 🎯 35,41,87 |
| `UF_CRM_9_1788071172` | `ufCrm9_1788071172` | Элсэлтийн он | iblock_element | 21 41 43 | list (iblock) 47 · 🤖 265,497 |
| `UF_CRM_9_1787546688` | `ufCrm9_1787546688` | Элсэлтийн улирал | iblock_element | 19 21 41 43 | list (iblock) 49 · 🤖 265,497 |
| `UF_CRM_9_1787546589` | `ufCrm9_1787546589` | Элсэн орох хөтөлбөр | enumeration | 19 | `1657` Бакалавр; `1659` Магистр; `1661` Доктор; `1663` Коллеж · 🤖 265 |
| `UF_CRM_9_1787549022` | `ufCrm9_1787549022` | Эрүүгийн хариуцлага хүлээж буй эсэх талаар лавлагаа | boolean |  |  |
| `UF_CRM_9_1788697631068` | `ufCrm9_1788697631068` | Ээлж | enumeration | 21 | `1821` 1-р ээлж; `1823` 2-р ээлж; `1825` 3-р ээлж; `1827` 4-р ээлж · 🤖 593 · 🎯 161 |
| `UF_CRM_9_1789392244584` | `ufCrm9_1789392244584` | Ярилцлага авах өдөр | datetime |  | 🤖 593,643 |
| `UF_CRM_9_1787829470836` | `ufCrm9_1787829470836` | Ярилцлагатай эсэх | enumeration |  | `1679` Ярилцлагатай сургууль; `1681` Ярилцлагагүй сургууль · 🤖 361,593 · 🎯 87 |
| `UF_CRM_9_1788164211267` | `ufCrm9_1788164211267` | Ярилцлагын зөвлөмжтэй танилцсан байдал :  | enumeration |  | `1741` Тийм; `1743` Үгүй |
| `UF_CRM_9_1788164093316` | `ufCrm9_1788164093316` | Ярилцлагын шатны хуваарь :  | datetime |  |  |
| `UF_CRM_9_1787549006` | `ufCrm9_1787549006` | Үл хөдлөх хөрөнгийн гэрчилгээний хуулбар | boolean |  |  |
| `UF_CRM_9_1787548997` | `ufCrm9_1787548997` | Үл хөдлөх хөрөнгийн гэрчилгээний хуулбар /зөвхөн өөрийн болон эцэг эхийн нэр дээрх/ | boolean |  |  |
| `UF_CRM_9_1788077676` | `ufCrm9_1788077676` | Үл хөдлөхийн гэрээ байгууллагдсан эсэх | enumeration | 21 | `1733` Тийм; `1735` Үгүй · 🤖 529 · 🎯 45,55 |
| `UF_CRM_9_1788076178` | `ufCrm9_1788076178` | Үл хөдлөхийн чанар | enumeration |  | `1727` Сайн; `1729` Дунд; `1731` Муу · 🎯 49,53 |
| `UF_CRM_9_1787829180581` | `ufCrm9_1787829180581` | ❤️️ Сургуулийн урилга | file | 21 |  |
| `UF_CRM_9_1790853995437` | `ufCrm9_1790853995437` | ❤️️ Ярилцлаганд орсон эсэх | enumeration |  | `2127` ОРСОН; `2129` ОРООГҮЙ · 🎯 41 |
| `UF_CRM_9_1790884563395` | `ufCrm9_1790884563395` | ⭐ Виз мэдүүлсэн өдөр | date | 21 41 | ⚠ · 🤖 483 |
| `UF_CRM_9_1790878221624` | `ufCrm9_1790878221624` | ⭐ Визний материал бүрдүүлж дууссан | enumeration | 21 | `2135` ТИЙМ; `2137` ҮГҮЙ · ⚠ · 🎯 51,55 |
| `UF_CRM_9_1790878470090` | `ufCrm9_1790878470090` | ⭐ Визний хариу | enumeration | 21 | `2139` ВИЗ ГАРСАН; `2141` ВИЗ ГАРААГҮЙ · ⚠ · 🎯 59,61 |
| `UF_CRM_9_1790869036126` | `ufCrm9_1790869036126` | ⭐ Дотуур байрны бүртгэл  | enumeration |  | `2131` ХИЙГДСЭН; `2133` ХИЙГДЭЭГҮЙ |
| `UF_CRM_9_1787908663068` | `ufCrm9_1787908663068` | ⭐ Зуучлалын төлбөрийн төрөл | enumeration | 21 | `1703` Голч дүнгийн тэтгэлэг - 0₮; `1705` Голч дүнгийн тэтгэлэг - 1,150,000₮; `1707` Гэр бүлийн тэтгэлэг - 850,000₮; `1709` Хамаатан садны тэтгэлэг - 500,000₮; `1711` Сургалтын төвийн 4 сар суралцагч - 1,237,500₮; `1713` Сургалтын төвийн 6 сар суралцагч - 825,000₮; `1715` Урамшуулал - 0₮; `1717` Урамшуулал - 825,000₮ · 🎯 55 |
| `UF_CRM_9_1790853128642` | `ufCrm9_1790853128642` | ⭐ Онлайн бүртгэл хийгдсэн эсэх | enumeration |  | `2123` ТИЙМ; `2125` ҮГҮЙ · 🤖 363 · 🎯 39 |
| `UF_CRM_9_1790891881935` | `ufCrm9_1790891881935` | ⭐ Солонгос явсан эсэх | enumeration | 41 | `2155` ТИЙМ; `2157` ҮГҮЙ · 🎯 65,67 |
| `UF_CRM_9_1790880587329` | `ufCrm9_1790880587329` | ⭐ Төлбөрийн хэлбэр | enumeration | 21 | `2143` Бэлнээр; `2145` Дансаар |
| `UF_CRM_9_1787832157192` | `ufCrm9_1787832157192` | ⭐ Үл хөдлөх хөрөнгийн барьцааны гэрээ - FILE | file | 21 41 43 | 🎯 45 |
| `UF_CRM_9_1787832204279` | `ufCrm9_1787832204279` | ⭐ Үл хөдлөх хөрөнгийн гэрээ байгуулсан өдөр | date | 21 41 |  |

### SPA 1046 Үндсэн анги (mn)

Card layout ID per category: `DYNAMIC_1046C_25`, `DYNAMIC_1046C_31`, `DYNAMIC_1046C_37`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_11_1785670017` | `ufCrm11_1785670017` |  Эцэг эхийн гэрлэлт дуусгавар болсон лавлагаа | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд |
| `UF_CRM_11_1785670036` | `ufCrm11_1785670036` |  Эцэг эхийн гэрлэлтийн бүртгэлгүй лавлагаа | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд |
| `UF_CRM_11_1792008453819` | `ufCrm11_1792008453819` |  ⭐ Материал илгээсэн огноо | date |  | 🎯 115 |
| `UF_CRM_11_1792008430332` | `ufCrm11_1792008430332` |  ⭐ Материал илгээсэн эсэх | enumeration |  | `2475` Тийм; `2477` Үгүй · 🎯 115 |
| `UF_CRM_11_1789723086` | `ufCrm11_1789723086` | 1 дэх мэргэжил | string |  | 🤖 355 |
| `UF_CRM_11_1785729037` | `ufCrm11_1785729037` | 10,11,12-р ангийн улирал бүрийн дүнгийн тодорхойлолт  | boolean |  |  |
| `UF_CRM_11_1789723093` | `ufCrm11_1789723093` | 2 дах мэргэжил | string |  | 🤖 355 |
| `UF_CRM_11_1785641792` | `ufCrm11_1785641792` | 2 дахь сургууль сонгох | iblock_element | 25 | list (iblock) 39 · 🤖 355 |
| `UF_CRM_11_1789723102` | `ufCrm11_1789723102` | 3 дах мэргэжил | string |  | 🤖 355 |
| `UF_CRM_11_1785641824` | `ufCrm11_1785641824` | 3 дахь сургууль сонгох | iblock_element | 25 | list (iblock) 41 · 🤖 355 |
| `UF_CRM_11_1789723116` | `ufCrm11_1789723116` | 4 дэх мэргэжил | string |  | 🤖 355 |
| `UF_CRM_11_1785641852` | `ufCrm11_1785641852` | 4 дэх сургууль сонгох | iblock_element | 25 | list (iblock) 43 · 🤖 355 |
| `UF_CRM_11_1789723124` | `ufCrm11_1789723124` | 5 дах мэргэжил | string |  | 🤖 355 |
| `UF_CRM_11_1785641877` | `ufCrm11_1785641877` | 5 дахь сургууль сонгох | iblock_element | 25 | list (iblock) 45 · 🤖 355 |
| `UF_CRM_11_1786349816` | `ufCrm11_1786349816` | Comment | string |  |  |
| `UF_CRM_11_1785670161` | `ufCrm11_1785670161` | GPA буюу голч дүнгийн тодорхойлолт | boolean |  |  |
| `UF_CRM_11_1786435134` | `ufCrm11_1786435134` | KVAC үйлчилгээний хураамж – 57,000 төгрөг | boolean | 31 | help: - Хүлээн авагч: *International Organization for Migration, Country Office in Mongolia* - Банк: **ХХБ** - Данс: **4042029 |
| `UF_CRM_11_1787555566` | `ufCrm11_1787555566` | Visa-ийн илгээсэн материал | file[] |  | ⚠ |
| `UF_CRM_11_KR_NUM_ITEM` | `ufCrm11KrNumItem` | Автомат: дугаарын item үүссэн | string |  | 🤖 723 |
| `UF_CRM_11_1785670209` | `ufCrm11_1785670209` | Ажлын газрын тодорхойлолт - оюутны | boolean |  |  |
| `UF_CRM_11_1785669641` | `ufCrm11_1785669641` | АПОСТИЛЬ | boolean |  |  |
| `UF_CRM_11_1786435394` | `ufCrm11_1786435394` | Аттестатын эх хувь | boolean | 31 |  |
| `UF_CRM_11_1785729305` | `ufCrm11_1785729305` | Ахлах сургуулийн танилцуулга профайл | boolean |  |  |
| `UF_CRM_11_1785729342` | `ufCrm11_1785729342` | Ахлах сургуульд авч байсан шагнал урамшуулал, сайн дурын ажлын тодорхойлолт, нэмэлт хэлний онооны сертификат | boolean |  |  |
| `UF_CRM_11_1785670273` | `ufCrm11_1785670273` | Банкны баталгаа- 20,000,000W /Тэнцсэний дараа/ | boolean |  | ⚠ |
| `UF_CRM_11_1785670286` | `ufCrm11_1785670286` | Банкны баталгаа- 20,000,000W /Тэнцэхийн өмнө/ | boolean |  | ⚠ |
| `UF_CRM_11_1785729580` | `ufCrm11_1785729580` | Батлан даагч ажилладаг бол: Ажлын газрын тодорхойлолт /ажлын газрын нэр, цалингийн хэмжээ, хаяг,холбогдох дугаар/ Нийгмийн даатгалын лавлагаа /сүүлийн 1-2 жил/  | boolean |  |  |
| `UF_CRM_11_1785729611` | `ufCrm11_1785729611` | Батлан даагч компанитай бол: Аж ахуйн нэгжийн улсын бүртгэлийн гэрчилгээ Аж ахуйн нэгжийн татварын тодорхойлолт Банкны 6 сарын хураангуй хуулга | boolean |  | ⚠ |
| `UF_CRM_11_1785729683` | `ufCrm11_1785729683` | Батлан даагч малтай бол: Мал тооллогын лавлагаа (иргэн) E-mongolia - с Монгол хэл дээр файл-р нь татаж илгээх | boolean |  |  |
| `UF_CRM_11_1785729643` | `ufCrm11_1785729643` | Батлан даагч малтай бол: Малчны тодорхойлолт E-mongolia - с Монгол хэл дээр файл-р нь татаж илгээх | boolean |  |  |
| `UF_CRM_11_1785729628` | `ufCrm11_1785729628` | Батлан даагч түрээслэгч бол: Түрээсийн гэрээ Түрээсийн тодорхойлолт Банкны 6 сарын хураангуй хуулга | boolean |  | ⚠ |
| `UF_CRM_11_1786435172` | `ufCrm11_1786435172` | Батлан даагчийн өргөдөл | boolean |  |  |
| `UF_CRM_11_1795444574` | `ufCrm11_1795444574` | Бусад сургуулийн нэр | string |  | 🤖 355 |
| `UF_CRM_11_1785670294` | `ufCrm11_1785670294` | Бүтээл өгөх; Урлагийн сургуульд элсэж байгаа тохиолдолд | boolean |  |  |
| `UF_CRM_11_1786435330` | `ufCrm11_1786435330` | Бүх материалыг визэнд орох өдрөөс өмнө 10 хоногийн дотор бүрдүүлсэн байх | boolean |  | ⚠ |
| `UF_CRM_11_1792015721520` | `ufCrm11_1792015721520` | Визний ангилал | enumeration |  | `2591` Шилдэг магадлан; `2593` Цахим бус; `2595` Е-ВИЗ · ⚠ · 🤖 467 |
| `UF_CRM_11_1785669928` | `ufCrm11_1785669928` | Гадаад пасспорт /Эцэг, эх/ | boolean |  | ⚠ |
| `UF_CRM_11_1785670256` | `ufCrm11_1785670256` | Гадаад пасспорт /Өөрийн/ | boolean | 31 | ⚠ |
| `UF_CRM_11_1786435039` | `ufCrm11_1786435039` | Гэрлэлт бүртгэлгүй лавлагаа | boolean | 31 | help: (e-Mongolia-аас авсан, англи хэл дээр) |
| `UF_CRM_11_1794920539666` | `ufCrm11_1794920539666` | Д2 - Хэлний оноотой эсэх? | enumeration[] |  | `2673` Англи хэл; `2675` Солонгос хэл; `2677` Хэлний оноогүй |
| `UF_CRM_11_1785670202` | `ufCrm11_1785670202` | Дипломны ажил | boolean |  |  |
| `UF_CRM_11_1785662177` | `ufCrm11_1785662177` | Дотуур байранд орох эсэх | enumeration | 25 | `1547` Тийм; `1549` Үгүй |
| `UF_CRM_11_MEDIATION_INV_SENT` | `ufCrm11MediationInvSent` | Зуучлалын нэхэмжлэл илгээсэн | string |  | 🤖 713 |
| `UF_CRM_11_1792015603677` | `ufCrm11_1792015603677` | Зуучлалын төлбөр төлсөн өдөр | date |  | 🎯 133,139 |
| `UF_CRM_11_1792015589588` | `ufCrm11_1792015589588` | Зуучлалын төлбөрийн төрөл | enumeration |  | `2585` Үндсэн - 990,000₮; `2587` Урамшуулалтай - 495,000₮; `2589` Урамшуулалтай - 0₮ · 🎯 133 |
| `UF_CRM_11_1785669948` | `ufCrm11_1785669948` | Иргэний үнэмлэх /эцэг эх болон өөрийн/  | boolean |  |  |
| `UF_CRM_11_1785670150` | `ufCrm11_1785670150` | Их дээд сургуульд авч байсан шагнал урамшуулал, сайн дурын ажлын тодорхойлолт, нэмэлт хэлний онооны сертификат, тэтгэлэг | boolean |  |  |
| `UF_CRM_11_1786949557` | `ufCrm11_1786949557` | Материал төлөв | enumeration |  | `1563` Бүрэн; `1565` Дутуу |
| `UF_CRM_11_1785667460` | `ufCrm11_1785667460` | Онлайн бүртгэлийн линк | url | 25 | 🤖 381 |
| `UF_CRM_11_KR_CARRIER` | `ufCrm11KrCarrier` | Оператор | string |  |  |
| `UF_CRM_11_1785670696` | `ufCrm11_1785670696` | Оюутны илгээсэн материал | file[] | 31 |  |
| `UF_CRM_11_1785668237` | `ufCrm11_1785668237` | Оюутны сонголт | enumeration | 25 | `1551` Сонгосон; `1553` Сонгоогүй · 🎯 117,121 |
| `UF_CRM_11_KR_NUMBER` | `ufCrm11KrNumber` | Солонгос дугаар | string |  | 🎯 151 |
| `UF_CRM_11_KR_NUM_WANT` | `ufCrm11KrNumWant` | Солонгос дугаар авах эсэх | boolean |  |  |
| `UF_CRM_11_1789384876590` | `ufCrm11_1789384876590` | Сонгосон мэргэжил | string |  |  |
| `UF_CRM_11_1785406270` | `ufCrm11_1785406270` | Сонгосон сургууль | iblock_element | 25 | list (iblock) 37 · 🤖 355 |
| `UF_CRM_11_1786435203` | `ufCrm11_1786435203` | Сурагч / Эцэг, эх / Бусад батлан даагчийн иргэний үнэмлэхийн хуулбар | boolean |  |  |
| `UF_CRM_11_1785729458` | `ufCrm11_1785729458` | Суралцах төлөвлөгөө | boolean |  |  |
| `UF_CRM_11_1792013666372` | `ufCrm11_1792013666372` | Сургалтын төлбөр төлсөн баримт | file |  | 🎯 131 |
| `UF_CRM_11_1786946357` | `ufCrm11_1786946357` | Сургуулийн дугаар | string |  | 🤖 379 |
| `UF_CRM_11_SCHOOL_NAME` | `ufCrm11SchoolName` | Сургуулийн нэр (имэйлд) | string |  | 🤖 383,387,447,449,675,715 |
| `UF_CRM_11_1786946324` | `ufCrm11_1786946324` | Сургуулийн нэр /Солонгос/ | string |  | 🤖 379 |
| `UF_CRM_11_1786435013` | `ufCrm11_1786435013` | Сургуулийн урилга | boolean | 31 |  |
| `UF_CRM_11_1786435762` | `ufCrm11_1786435762` | Сургуулийн урилга file | file[] | 31 |  |
| `UF_CRM_11_1786946344` | `ufCrm11_1786946344` | Сургуулийн хаяг | string |  | 🤖 379 |
| `UF_CRM_11_1788692381632` | `ufCrm11_1788692381632` | Сургуульдаа тэнцсэн эсэх | enumeration |  | `1813` ТЭНЦСЭН; `1815` ТЭНЦЭЭГҮЙ · 🎯 117,119,121,125 |
| `UF_CRM_11_1786435091` | `ufCrm11_1786435091` | Сүрьеэгийн шинжилгээ | boolean | 31 | help: (Хариу англи хэл дээр, эмчийн гарын үсэг, тамгатай) |
| `UF_CRM_11_1785729329` | `ufCrm11_1785729329` | Төгссөн ахлах сургуулийн багшийн тодорхойлох захидал | boolean |  |  |
| `UF_CRM_11_1785670176` | `ufCrm11_1785670176` | Төгссөн бакалавр сургуулийн багшийн тодорхойлох захидал | boolean |  |  |
| `UF_CRM_11_1785729445` | `ufCrm11_1785729445` | Төгсөлтийн шалгалтын дүнгийн хуудас /ACT, A-LEVEL, AP, IGCSE, IB, NCEA, SAT зэрэг шалгалтын дүн/ | boolean |  |  |
| `UF_CRM_11_1785669978` | `ufCrm11_1785669978` | Төрсний бүртгэлийн лавлагаа | boolean | 31 | help:    (e-Mongolia-аас авсан, англи хэл дээр) |
| `UF_CRM_11_1785669962` | `ufCrm11_1785669962` | Төрөл садангийн лавлагаа /Эцэг, эх/ | boolean |  |  |
| `UF_CRM_11_1792215336595` | `ufCrm11_1792215336595` | Харъяалагдах салбар | enumeration |  | `2641` Монгол салбар; `2643` Сөүл салбар · 🤖 473 |
| `UF_CRM_11_KR_NUM_FEE` | `ufCrm11KrNumFee` | Холболтын төлбөр | money |  | currency MNT · 🎯 151 |
| `UF_CRM_11_KR_NUM_DATE` | `ufCrm11KrNumDate` | Холбосон огноо | date |  |  |
| `UF_CRM_11_1785658958` | `ufCrm11_1785658958` | Хэлний оноо | string | 25 | 🤖 355 |
| `UF_CRM_11_1785670216` | `ufCrm11_1785670216` | Хэлний оноо /TOPIK эсвэл IELTS/  | boolean |  |  |
| `UF_CRM_11_1795072341906` | `ufCrm11_1795072341906` | Хэлний онооны төрөл (ашиглалтаас гарах) | string |  | ✖ |
| `UF_CRM_11_1785658916` | `ufCrm11_1785658916` | Хэлний оноотой эсэх | enumeration | 25 | `1541` Солонгос хэл; `1543` Англи хэл; `1545` Оноогүй |
| `UF_CRM_11_1785670265` | `ufCrm11_1785670265` | Цээж зураг- 2% | boolean | 31 |  |
| `UF_CRM_11_1786948853` | `ufCrm11_1786948853` | Шуудан сургууль дээр очсон байх хугацаа | date |  |  |
| `UF_CRM_11_1785659473` | `ufCrm11_1785659473` | Элсэлтийн он | iblock_element | 25 | list (iblock) 47 · 🤖 355 |
| `UF_CRM_11_1785659504` | `ufCrm11_1785659504` | Элсэлтийн улирал | iblock_element | 25 | list (iblock) 49 · 🤖 355 |
| `UF_CRM_11_1795366736` | `ufCrm11_1795366736` | Элсэн орох хэл | string |  | 🤖 355 |
| `UF_CRM_11_1788675818` | `ufCrm11_1788675818` | Элсэн орох хэлний сонголт | iblock_element |  | list (iblock) 63 |
| `UF_CRM_11_1788612375` | `ufCrm11_1788612375` | Элсэн орох хөтөлбөр | iblock_element |  | list (iblock) 61 · 🤖 355 |
| `UF_CRM_11_1785670307` | `ufCrm11_1785670307` | Элсэн сурах гэж буй сургуулийн удирдагч багшийн захидал | boolean |  |  |
| `UF_CRM_11_1786435111` | `ufCrm11_1786435111` | Элчин сайдын визний хураамж – 60 USD | boolean | 31 | ⚠ · help: - Хүлээн авагч: *International Organization for Migration, Country Office in Mongolia* - Банк: **ХХБ** - Данс: **4042029 |
| `UF_CRM_11_1786435050` | `ufCrm11_1786435050` | Эрүүгийн хэрэгт холбогдоогүй лавлагаа | boolean | 31 |  |
| `UF_CRM_11_1785670094` | `ufCrm11_1785670094` | Эцэг эхийн гэрлэсний бүртгэлийн лавлагаа | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд, дахин гэрлэсэн тохиолдолд |
| `UF_CRM_11_1786435298` | `ufCrm11_1786435298` | Эцэг, эх / Батлан даагчийн орлогыг нотлох баримт | boolean |  | help: - Сарын орлого **2,500,000 төгрөгөөс дээш** - Нийгмийн даатгал **сүүлийн 1 жил тасралтгүй** - (e-Mongolia-аас авсан, **а |
| `UF_CRM_11_1785669986` | `ufCrm11_1785669986` | Эцэг, эх нь нас барсан тохиолдолд:  Нас барсны бүртгэлийн лавлагаа | boolean |  |  |
| `UF_CRM_11_INTERVIEW_AT` | `ufCrm11InterviewAt` | Ярилцлагын огноо, цаг | datetime |  |  |
| `UF_CRM_11_INTERVIEW_REMIND` | `ufCrm11InterviewRemind` | Ярилцлагын сануулга тохируулсан | string |  | 🤖 715 |
| `UF_CRM_11_1792010235851` | `ufCrm11_1792010235851` | ҮНДСЭН АНГИЙН ИХ СУРГУУЛЬ | enumeration |  | `2479` Ajou Motor College; `2481` Ajou University; `2483` Busan University of Foreign studies; `2485` Calvin University; `2487` Chung-Ang University; `2489` Chungbuk Health & Science University; `2491` Chungbuk National University; `2493` Chungcheong University; `2495` Chungwoon University; `2497` Dongguk University; `2499` Ewha Women's University; `2501` Gachon University; `2503` Hanseo University; `2505` Hanyang University (Seoul Campus); `2507` Hanyang University (Erica Campus); `2509` Hongik University; `2511` Induk University; `2513` Inha University; `2515` Jangan University; `2517` KAIST; `2519` Keimyung University; `2521` Konkuk University; `2523` Kookmin University; `2525` Korea Aerospace University; `2527` Korea University … +24 more · 🤖 449 |
| `UF_CRM_11_1792009717768` | `ufCrm11_1792009717768` | ҮНДСЭН АНГИЙН МЭРГЭЖИЛ | string |  | 🤖 449 |
| `UF_CRM_11_1785670222` | `ufCrm11_1785670222` | Өөрийн танилцуулга болон суралцах төлөвлөгөө | boolean |  |  |
| `UF_CRM_11_1792220306710` | `ufCrm11_1792220306710` | ⭐ SOONGSIL - Үл хөдлөхийн гэрээ байгуулсан эсэх | enumeration |  | `2653` Тийм; `2655` Үгүй · 🎯 143 |
| `UF_CRM_11_1792017834774` | `ufCrm11_1792017834774` | ⭐ Виз гарсан эсэх | enumeration |  | `2605` ВИЗ ГАРСАН; `2607` ВИЗ ГАРААГҮЙ · ⚠ · 🎯 139,141 |
| `UF_CRM_11_1792214877851` | `ufCrm11_1792214877851` | ⭐ Виз гарсан өдөр | date |  | ⚠ · 🤖 473 |
| `UF_CRM_11_1792016893294` | `ufCrm11_1792016893294` | ⭐ Визний материал бүрдүүлсэн эсэх | enumeration |  | `2597` Тийм; `2599` Үгүй · ⚠ · 🎯 135,137,139 |
| `UF_CRM_11_1792008066919` | `ufCrm11_1792008066919` | ⭐ Дотуур байрны бүртгэл хийлгэх эсэх | enumeration |  | `2471` Тийм; `2473` Үгүй |
| `UF_CRM_11_1792013433652` | `ufCrm11_1792013433652` | ⭐ Дотуур байрны бүртгэлийг хийсэн эсэх | enumeration |  | `2577` Тийм; `2579` Үгүй · 🎯 127 |
| `UF_CRM_11_1792007956428` | `ufCrm11_1792007956428` | ⭐ Материал бүрдүүлэлт дууссан эсэх | enumeration |  | `2459` Тийм; `2461` Үгүй · 🎯 111 |
| `UF_CRM_11_1792016967010` | `ufCrm11_1792016967010` | ⭐ Онгоцны тийз захиалах эсэх | enumeration |  | `2601` Тийм; `2603` Үгүй · 🎯 137,139 |
| `UF_CRM_11_1792007986355` | `ufCrm11_1792007986355` | ⭐ Онлайн бүртгэл хийсэн эсэх | enumeration |  | `2463` Хийгдсэн; `2671` Хийхэд бэлэн болсон; `2465` Хийгдээгүй · 🎯 113 |
| `UF_CRM_11_1792013597956` | `ufCrm11_1792013597956` | ⭐ Сургалтын төлбөр төлсөн эсэх | enumeration |  | `2581` Тийм; `2583` Үгүй · 🎯 129 |
| `UF_CRM_11_1792220886542` | `ufCrm11_1792220886542` | ⭐ Сургуулийн тэнцсэн бичиг - FILE | file |  | 🎯 125 |
| `UF_CRM_11_1792008011254` | `ufCrm11_1792008011254` | ⭐ Ярилцлаганд орсон эсэх | enumeration |  | `2467` Орсон; `2469` Ороогүй · 🎯 123 |
| `UF_CRM_11_1792220333406` | `ufCrm11_1792220333406` | ⭐ Үл хөдлөхийн гэрээ SCAN FILE | file |  |  |
| `UF_CRM_11_1785670244` | `ufCrm11_1785670244` | 성적증명서 및 출석증명서 – Сурсан бүх улирлын дүн, ирцийн тодорхойлолт | boolean |  |  |
| `UF_CRM_11_1785670229` | `ufCrm11_1785670229` | 재학증명서 – Сурч буй нь үнэн тодорхойлолт | boolean |  |  |
| `UF_CRM_11_1785729504` | `ufCrm11_1785729504` | 출입국사실증명서- Улсын хилээр нэвтэрсэн, гарсан бүртгэлийн лавлагаа | boolean |  |  |

### SPA 1050 Үндсэн анги (kr)

Card layout ID per category: `DYNAMIC_1050C_27`, `DYNAMIC_1050C_33`, `DYNAMIC_1050C_35`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_13_1789723148` | `ufCrm13_1789723148` | 1 дэх мэргэжил | string | 27 | 🤖 415 |
| `UF_CRM_13_1786433074` | `ufCrm13_1786433074` | 10,11,12-р ангийн улирал бүрийн дүнгийн тодорхойлолт  | boolean |  |  |
| `UF_CRM_13_1789723156` | `ufCrm13_1789723156` | 2 дах мэргэжил | string |  | 🤖 415 |
| `UF_CRM_13_1786430324` | `ufCrm13_1786430324` | 2 дахь сургууль сонгох | iblock_element | 27 33 | list (iblock) 39 · 🤖 415 |
| `UF_CRM_13_1789723165` | `ufCrm13_1789723165` | 3 дах мэргэжил | string |  | 🤖 415 |
| `UF_CRM_13_1786430340` | `ufCrm13_1786430340` | 3 дахь сургууль сонгох | iblock_element | 27 33 | list (iblock) 41 · 🤖 415 |
| `UF_CRM_13_1786430379` | `ufCrm13_1786430379` | 4 дахь сургууль сонгох | iblock_element | 27 33 | list (iblock) 43 · 🤖 415 |
| `UF_CRM_13_1789723175` | `ufCrm13_1789723175` | 4 дэх мэргэжил | string |  | 🤖 415 |
| `UF_CRM_13_1789723186` | `ufCrm13_1789723186` | 5 дах мэргэжил | string |  | 🤖 415 |
| `UF_CRM_13_1786430399` | `ufCrm13_1786430399` | 5 дахь сургууль сонгох | iblock_element | 27 33 | list (iblock) 45 · 🤖 415 |
| `UF_CRM_13_1786433246` | `ufCrm13_1786433246` | GPA буюу голч дүнгийн тодорхойлолт | boolean |  |  |
| `UF_CRM_13_1786937352` | `ufCrm13_1786937352` | Ажлын газрын тодорхойлолт - оюутны | boolean |  |  |
| `UF_CRM_13_1785669213` | `ufCrm13_1785669213` | АПОСТИЛЬ | boolean | 33 |  |
| `UF_CRM_13_1786433262` | `ufCrm13_1786433262` | Ахлах сургуулийн танилцуулга профайл | boolean |  |  |
| `UF_CRM_13_1786433236` | `ufCrm13_1786433236` | Ахлах сургуульд авч байсан шагнал урамшуулал, сайн дурын ажлын тодорхойлолт, нэмэлт хэлний онооны сертификат | boolean |  |  |
| `UF_CRM_13_1786433640` | `ufCrm13_1786433640` | Банкны баталгаа- 20,000,000W /Тэнцсэний дараа/ | boolean | 27 | ⚠ |
| `UF_CRM_13_1786433648` | `ufCrm13_1786433648` | Банкны баталгаа- 20,000,000W /Тэнцэхийн өмнө/ | boolean | 27 | ⚠ |
| `UF_CRM_13_1786931992` | `ufCrm13_1786931992` | Батлан даагчийн Ажлын газрын тодорхойлолт  | boolean |  | help: Ажилладаг бол: Ажлын газрын тодорхойлолт /ажлын газрын нэр, цалингийн хэмжээ, хаяг,холбогдох дугаар/ Нийгмийн даатгалын  |
| `UF_CRM_13_1795444548` | `ufCrm13_1795444548` | Бусад сургуулийн нэр | string |  | 🤖 415 |
| `UF_CRM_13_1786433658` | `ufCrm13_1786433658` | Бүтээл өгөх; Урлагийн сургуульд элсэж байгаа тохиолдолд | boolean | 27 |  |
| `UF_CRM_13_1786433091` | `ufCrm13_1786433091` | Гадаад пасспорт /Эцэг, эх/ | boolean |  | ⚠ |
| `UF_CRM_13_1786433616` | `ufCrm13_1786433616` | Гадаад пасспорт /Өөрийн/  | boolean | 27 | ⚠ |
| `UF_CRM_13_1786433152` | `ufCrm13_1786433152` | Гэрлэлт дуусгавар болсон | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд |
| `UF_CRM_13_1786433170` | `ufCrm13_1786433170` | Гэрлэлтийн бүртгэлгүй лавлагаа | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд |
| `UF_CRM_13_1786433204` | `ufCrm13_1786433204` | Дахин гэрлэсэн тохиолдолд гэрлэсний бүртгэлийн лавлагаа | boolean |  | help: Эцэг, эх нь  салсан тохиолдолд |
| `UF_CRM_13_1786937339` | `ufCrm13_1786937339` | Дипломны ажил | boolean |  |  |
| `UF_CRM_13_1786433098` | `ufCrm13_1786433098` | Иргэний үнэмлэх /Эцэг эх болон өөрийн/  | boolean |  |  |
| `UF_CRM_13_1786937167` | `ufCrm13_1786937167` | Их дээд сургуульд авч байсан шагнал урамшуулал, сайн дурын ажлын тодорхойлолт, нэмэлт хэлний онооны сертификат, тэтгэлэг | boolean |  |  |
| `UF_CRM_13_1790556589` | `ufCrm13_1790556589` | Их сургуулийн мэдээлэл | crm_status |  | status list DYNAMIC_1056_STAGE_57 · 🤖 415 |
| `UF_CRM_13_MN_DOCS_SENT` | `ufCrm13MnDocsSent` | Монголоос материал илгээсэн огноо | date |  |  |
| `UF_CRM_13_1789177741402` | `ufCrm13_1789177741402` | Монголоос материал илгээсэн эсэх | enumeration |  | `1829` ИЛГЭЭСЭН; `1831` ИЛГЭЭГЭЭГҮЙ |
| `UF_CRM_13_1786430429` | `ufCrm13_1786430429` | Онлайн бүртгэлийн линк | url | 33 | 🤖 421 |
| `UF_CRM_13_1785669262` | `ufCrm13_1785669262` | Оюутны илгээсэн материал | file[] | 27 33 |  |
| `UF_CRM_13_1786430297` | `ufCrm13_1786430297` | Сонгосон сургууль | iblock_element | 27 33 | list (iblock) 37 · 🤖 415 |
| `UF_CRM_13_1791996847059` | `ufCrm13_1791996847059` | Сонгосон эсэх | enumeration | 27 | `2337` Тийм; `2339` Үгүй · 🎯 101,103 |
| `UF_CRM_13_1786433581` | `ufCrm13_1786433581` | Суралцах төлөвлөгөө | boolean | 27 |  |
| `UF_CRM_13_1786433254` | `ufCrm13_1786433254` | Төгссөн ахлах сургуулийн багшийн тодорхойлох захидал | boolean |  |  |
| `UF_CRM_13_1786937312` | `ufCrm13_1786937312` | Төгссөн бакалавр сургуулийн багшийн тодорхойлох захидал | boolean |  |  |
| `UF_CRM_13_1786433561` | `ufCrm13_1786433561` | Төгсөлтийн шалгалтын дүнгийн хуудас /ACT, A-LEVEL, AP, IGCSE, IB, NCEA, SAT зэрэг шалгалтын дүн/ | boolean |  |  |
| `UF_CRM_13_1786433108` | `ufCrm13_1786433108` | Төрсний бүртгэлийн лавлагаа | boolean |  |  |
| `UF_CRM_13_1786433121` | `ufCrm13_1786433121` | Төрөл садангийн лавлагаа /Эцэг, эх/ | boolean |  |  |
| `UF_CRM_13_1786430284` | `ufCrm13_1786430284` | Хэлний оноо | string | 27 33 | 🤖 415 |
| `UF_CRM_13_1786433569` | `ufCrm13_1786433569` | Хэлний оноо /TOPIK эсвэл IELTS/  | boolean | 27 |  |
| `UF_CRM_13_1795351446` | `ufCrm13_1795351446` | Хэлний онооны төрөл | string |  |  |
| `UF_CRM_13_1786433625` | `ufCrm13_1786433625` | Цэнхэр үнэмлэх | boolean | 27 |  |
| `UF_CRM_13_1786433633` | `ufCrm13_1786433633` | Цээж зураг- 2% | boolean | 27 |  |
| `UF_CRM_13_1788959711` | `ufCrm13_1788959711` | Элсэлтийн он | iblock_element | 27 35 | list (iblock) 47 · 🤖 415 |
| `UF_CRM_13_1786430257` | `ufCrm13_1786430257` | Элсэлтийн улирал | iblock_element | 27 33 35 | list (iblock) 49 · 🤖 415 |
| `UF_CRM_13_1795353709` | `ufCrm13_1795353709` | Элсэн орох хэл | string | 27 | 🤖 415 |
| `UF_CRM_13_1788959458` | `ufCrm13_1788959458` | Элсэн орох хэлний сонголт (ашиглалтаас гарах) | iblock_element | 27 35 | list (iblock) 63 · ✖ |
| `UF_CRM_13_1788612651` | `ufCrm13_1788612651` | Элсэн орох хөтөлбөр | iblock_element | 27 35 | list (iblock) 61 · 🤖 415 |
| `UF_CRM_13_1786938774` | `ufCrm13_1786938774` | Элсэн сурах гэж буй сургуулийн удирдагч багшийн захидал | boolean |  |  |
| `UF_CRM_13_1786433129` | `ufCrm13_1786433129` | Эцэг, эх нь нас барсан тохиолдолд:  Нас барсны бүртгэлийн лавлагаа | boolean |  |  |
| `UF_CRM_13_1791997173450` | `ufCrm13_1791997173450` | ҮНДСЭН АНГИЙН МЭРГЭЖИЛ | string | 35 | 🤖 437 |
| `UF_CRM_13_1791997308` | `ufCrm13_1791997308` | ҮНДСЭН АНГИЙН СОНГОСОН СУРГУУЛЬ | enumeration | 35 | `2341` Ajou Motor College; `2343` Ajou University; `2345` Busan University of Foreign studies; `2347` Calvin University; `2349` Chung-Ang University; `2351` Chungbuk Health & Science University; `2353` Chungbuk National University; `2355` Chungcheong University; `2357` Chungwoon University; `2359` Dongguk University; `2361` Ewha Women's University; `2363` Gachon University; `2365` Hanseo University; `2367` Hanyang University (Seoul Campus); `2369` Hanyang University (Erica Campus); `2371` Hongik University; `2373` Induk University; `2375` Inha University; `2377` Jangan University; `2379` KAIST; `2381` Keimyung University; `2383` Konkuk University; `2385` Kookmin University; `2387` Korea Aerospace University; `2389` Korea University … +37 more · 🤖 437 |
| `UF_CRM_13_1786937383` | `ufCrm13_1786937383` | Өөрийн танилцуулга болон суралцах төлөвлөгөө | boolean |  |  |
| `UF_CRM_13_1791989650478` | `ufCrm13_1791989650478` | ⭐ Монголоос бүрдүүлэх материал ирсэн | enumeration | 27 | `2321` Ирсэн; `2323` Ирээгүй |
| `UF_CRM_13_1791991270094` | `ufCrm13_1791991270094` | ⭐ Онлайн бүртгэл хийгдсэн эсэх | enumeration | 27 | `2329` Тийм; `2331` Үгүй · 🎯 93 |
| `UF_CRM_13_1791989696842` | `ufCrm13_1791989696842` | ⭐ Солонгосоос бүрдүүлэх материал бүрэн болсон | enumeration | 27 | `2325` Бүрэн; `2327` Бүрэн болоогүй · 🎯 95 |
| `UF_CRM_13_1792000384759` | `ufCrm13_1792000384759` | ⭐ Сургалтын төлбөр төлсөн эсэх | enumeration | 35 | `2439` Төлсөн; `2441` Төлөөгүй · 🎯 105 |
| `UF_CRM_13_1791991306425` | `ufCrm13_1791991306425` | ⭐ Сургуулийн хариу | enumeration | 27 | `2333` Тэнцсэн; `2335` Тэнцээгүй · 🎯 97,99,101,103 |
| `UF_CRM_13_1792001051030` | `ufCrm13_1792001051030` | ⭐ Сургуульд элсэн ороогүй шалтгаан | enumeration |  | `2447` Элсэлт хойшилсон; `2449` Монгол буцсан; `2451` Өөр газраар, эсвэл хувиараа зуучлуулсан; `2453` Визний ангилал өөрчлөгдсөн /Төлбөрийн боломжгүй болсон/ |
| `UF_CRM_13_1792000467223` | `ufCrm13_1792000467223` | ⭐ Сургуульд элсэн орсон эсэх | enumeration | 35 | `2443` Тийм; `2445` Үгүй · 🎯 107 |
| `UF_CRM_13_1792002447043` | `ufCrm13_1792002447043` | ⭐ Ярилцлаганд орсон эсэх | enumeration | 27 | `2455` Тийм; `2457` Үгүй · 🎯 109 |
| `UF_CRM_13_1786433600` | `ufCrm13_1786433600` | 성적증명서 및 출석증명서 – Сурсан бүх улирлын дүн, ирцийн тодорхойлолт | boolean | 27 |  |
| `UF_CRM_13_1786433608` | `ufCrm13_1786433608` | 수료증명서 – Хамгийн сүүлд төгссөн левелийн сертификат | boolean | 27 |  |
| `UF_CRM_13_1786433590` | `ufCrm13_1786433590` | 재학증명서 – Сурч буй нь үнэн тодорхойлолт | boolean | 27 |  |
| `UF_CRM_13_1786433667` | `ufCrm13_1786433667` | 출입국사실증명서- Улсын хилээр нэвтэрсэн, гарсан бүртгэлийн лавлагаа | boolean | 27 |  |

### SPA 1056 ИХ СУРГУУЛИЙН МЭДЭЭЛЭЛ

Card layout ID per category: `DYNAMIC_1056C_57`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_15_1789396461676` | `ufCrm15_1789396461676` | LEVEL TEST авах өдөр | datetime | 57 |  |
| `UF_CRM_15_1789390262` | `ufCrm15_1789390262` | UNIVERSITY ID | string | 57 | help: Дахин давтагдашгүй сургуулийн кодлолыг энд хадгална  Жи : SUNMOON-D4-2027-03-R1,  SUNGSHIN-D2-B-2027-09-R2 Сургууль - Ха |
| `UF_CRM_15_REG_FEE` | `ufCrm15RegFee` | Бүртгэлийн хураамж (₩) | double | 57 | help: Eduline registration fee for this school and program, in won. 0 = free. The 4.1 robots add it as the product price. |
| `UF_CRM_15_VISA_TYPE` | `ufCrm15VisaType` | Визний ангилал | enumeration | 57 | `2851` Цахим код; `2853` Шилдэг магадлан - Урилга; `2855` Урилга; `2857` Шилдэг магадлан; `2859` Цахим бус; `2861` Е-ВИЗ · ⚠ · help: Visa type for this school. Today nothing sets it on D4 items (D4-29). |
| `UF_CRM_15_1789396234` | `ufCrm15_1789396234` | Дотуур байранд орох хугацаа | date | 57 |  |
| `UF_CRM_15_1789396007` | `ufCrm15_1789396007` | Дотуур байрны төлбөр төлөх хугацаа | datetime | 57 |  |
| `UF_CRM_15_1789396423129` | `ufCrm15_1789396423129` | Дотуур байртай эсэх | enumeration | 57 | `1959` Дотуур байртай; `1961` Дотуур байрны хүрэлцээ муу; `1963` Дотуур байргүй |
| `UF_CRM_15_1789390878` | `ufCrm15_1789390878` | Материал бүрдүүлэлтийн хугацаа | date | 57 | help: Бүрдүүлж дуусгасан байх хугацаа |
| `UF_CRM_15_1790555038561` | `ufCrm15_1790555038561` | Материал хүлээн авах хугацаа | date | 57 |  |
| `UF_CRM_15_ONLINE_REG_URL` | `ufCrm15OnlineRegUrl` | Онлайн бүртгэлийн линк | url | 57 | help: The school's application link. Replaces the link typed into each school's robot. |
| `UF_CRM_15_1790555098245` | `ufCrm15_1790555098245` | Онлайн бүртгэлийн мэдээлэл авах хугацаа | date | 57 |  |
| `UF_CRM_15_1790555118749` | `ufCrm15_1790555118749` | Онлайн бүртгэлийн хураамж | string | 57 |  |
| `UF_CRM_15_HAS_ONLINE_REG` | `ufCrm15HasOnlineReg` | Онлайн бүртгэлтэй эсэх | enumeration | 57 | `2839` Тийм; `2841` Үгүй · help: Does the school take an online application? Replaces the "schools without online registration" lists in robot conditions |
| `UF_CRM_15_1789395974` | `ufCrm15_1789395974` | Сургалтын төлбөр төлөх хугацаа | datetime | 57 |  |
| `UF_CRM_15_TUITION_PAY_TYPE` | `ufCrm15TuitionPayType` | Сургалтын төлбөрийн төрөл | enumeration | 57 | `2843` Цаас; `2845` Flywire эсвэл Солонгос 1 удаагийн данс; `2847` Мейл - Солонгос 1 удаагийн данс; `2849` Flywire · help: How students pay this school's tuition. Decides which invoice email they get. |
| `UF_CRM_15_1789390971` | `ufCrm15_1789390971` | Сургуулийн онлайн бүртгэлийн хугацаа | date | 57 |  |
| `UF_CRM_15_1789396116` | `ufCrm15_1789396116` | Сургуулийн ярилцлага авах өдөр | datetime | 57 |  |
| `UF_CRM_15_SCHOOL` | `ufCrm15School` | Сургууль (жагсаалт 37) | iblock_element | 57 | list (iblock) 37 · help: Same list as the deal's "Сонгосон сургууль". Replaces "Хамтран ажилладаг сургууль". |
| `UF_CRM_15_1789396053` | `ufCrm15_1789396053` | Тосох үйлчилгээнд хамрагдах эсэхийг шийдэх хугацаа | datetime | 57 |  |
| `UF_CRM_15_MATCH_KEY` | `ufCrm15MatchKey` | Хайлтын түлхүүр | string | 57 | help: School \\| program \\| year \\| season, by name. Robots find this record with it. Filled by the season-records script; do n |
| `UF_CRM_15_1789390392` | `ufCrm15_1789390392` | Хамтран ажилладаг сургууль | enumeration | 57 | `1849` Hanyang University / Seoul campus; `1851` Sungshin women's University; `1853` Korea University; `1855` Chung-Ang University; `1857` Sungkyunkwan / Seoul campus; `1859` Sungkyunkwan / Suwon campus; `1861` Konkuk University; `1863` Inha University; `1865` Ajou University; `1867` Hongik University; `1869` Dongguk University; `1871` Kyung Hee University; `1873` University of Seoul; `1875` Seoul Theological University; `1877` Sunmoon University; `1879` Seoul Women`s University; `1881` Sookmyung Women`s University; `1883` Busan University of Foreign Studies; `1885` Keimyung University; `1887` Silla University; `1889` Chungbuk National University; `1891` Yeungnam University; `1893` Seoul National University; `1895` Gachon University; `1897` Hanyang University / Erica campus … +8 more |
| `UF_CRM_15_1789396257` | `ufCrm15_1789396257` | Хилээр нэвтрэх хугацаа | date | 57 |  |
| `UF_CRM_15_1789396295` | `ufCrm15_1789396295` | Хичээл эхлэх хугацаа | datetime | 57 |  |
| `UF_CRM_15_1789390787` | `ufCrm15_1789390787` | Элсэлтийн он | enumeration | 57 | `1925` 2026; `1927` 2027; `1929` 2028; `1931` 2029; `1933` 2030; `1935` 2031 |
| `UF_CRM_15_INTAKE_YEAR` | `ufCrm15IntakeYear` | Элсэлтийн он (жагсаалт 47) | iblock_element | 57 | list (iblock) 47 · help: Same list as the deal's "Элсэлтийн он". |
| `UF_CRM_15_1789390738` | `ufCrm15_1789390738` | Элсэлтийн төрөл | enumeration | 57 | `1915` Бакалавр; `1917` Магистр; `1919` Доктор; `1921` Коллеж; `1923` Хэлний бэлтгэл |
| `UF_CRM_15_1789390849` | `ufCrm15_1789390849` | Элсэлтийн улирал | enumeration | 57 | `1937` Хавар; `1939` Зун; `1941` Намар; `1943` Өвөл |
| `UF_CRM_15_INTAKE_SEASON` | `ufCrm15IntakeSeason` | Элсэлтийн улирал (жагсаалт 49) | iblock_element | 57 | list (iblock) 49 · help: Same list as the deal's "Элсэлтийн улирал". |
| `UF_CRM_15_PROGRAM` | `ufCrm15Program` | Элсэн орох хөтөлбөр (жагсаалт 61) | iblock_element | 57 | list (iblock) 61 · help: Same list as the deal's "Элсэн орох хөтөлбөр". Replaces "Элсэлтийн төрөл". |
| `UF_CRM_15_1789390932` | `ufCrm15_1789390932` | Ээлж | enumeration | 57 | `1945` 1-р ээлж; `1947` 2-р ээлж; `1949` 3-р ээлж; `1951` 4-р ээлж; `1953` 5-р ээлж |
| `UF_CRM_15_1789391269517` | `ufCrm15_1789391269517` | Ярилцлагатай эсэх | enumeration | 57 | `1955` Ярилцлагатай; `1957` Ярилцлагагүй |

### SPA 1062 СУРГАЛТЫН АНГИ

Card layout ID per category: `DYNAMIC_1062C_59`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_17_1791222445` | `ufCrm17_1791222445` | Анги даасан багш | employee | 59 |  |
| `UF_CRM_17_1791221970` | `ufCrm17_1791221970` | Ангийн код | string | 59 | help: Хөтөлбөр-Цаг-Түвшин-Багшийн код Жи : 5D-13-15-2A-001 Хэрэв Weekend бол хөтөлбөр нь W Өглөөний анги бол хөтөлбөр нь E 5 ө |
| `UF_CRM_17_1791222923` | `ufCrm17_1791222923` | Боломжит суудлын тоо | integer | 59 |  |
| `UF_CRM_17_1791222955` | `ufCrm17_1791222955` | Бүртгүүлсэн сурагчийн тоо | integer | 59 | 🎯 83 |
| `UF_CRM_17_1791223185` | `ufCrm17_1791223185` | Сайт дээр харуулах эсэх | enumeration | 59 | `2269` Тийм; `2271` Үгүй · 🤖 655,663 |
| `UF_CRM_17_1791223004` | `ufCrm17_1791223004` | Сарын төлбөр | money |  |  |
| `UF_CRM_17_1791222185` | `ufCrm17_1791222185` | Суралцах түвшин | enumeration | 59 | `2211` 1А; `2213` 1В; `2215` 2А; `2217` 2В; `2219` 3А; `2221` 3В; `2223` 4А; `2225` 4В; `2227` 5А; `2229` 5В; `2231` 6А; `2233` 6В |
| `UF_CRM_17_1791221996` | `ufCrm17_1791221996` | Сургалтын төрөл | enumeration | 59 | `2201` Үндсэн элсэлт - 7 хоногийн 5 өдөр; `2203` Үндсэн элсэлт - 7 хоногийн 3 өдөр; `2205` Эртэч анги - Өглөөний хөтөлбөр; `2207` Weekend анги - Амралтын өдрийн хөтөлбөр; `2209` 6+6 хөтөлбөр - Монголд 6 сар, Солонгост 6 сар; `2267` Онлайн анги |
| `UF_CRM_17_1791222477` | `ufCrm17_1791222477` | Хичээл эхлэх өдөр | date | 59 |  |
| `UF_CRM_17_1791222503` | `ufCrm17_1791222503` | Хичээллэх салбар | enumeration | 59 | `2255` Салбар 1 : Урт цагааны зүүн талд, Дельта төвийн 2 давхарт; `2257` Салбар 2 : Гранд плазагийн зүүн танд, Эрхи төвийн 8 давхарт 803, 806 тоот |
| `UF_CRM_17_1791222366` | `ufCrm17_1791222366` | Хичээллэх цаг | enumeration | 59 | `2243` 10:00 - 12:00; `2245` 13:00 - 15:00; `2247` 16:00 - 18:00; `2249` 18:00 - 20:00; `2251` 12:00 - 14:00; `2253` 14:00 - 16:00 |
| `UF_CRM_17_1791222294` | `ufCrm17_1791222294` | Хичээллэх өдөр | enumeration | 59 | `2235` Даваа - Баасан; `2237` Даваа, Лхагва, Баасан; `2239` Мягмар, Пүрэв, Бямба; `2241` Бямба, Ням |
| `UF_CRM_17_1791223027` | `ufCrm17_1791223027` | Элсэлт авч байгаа эсэх | enumeration | 59 | `2259` Элсэлт явагдаж байна; `2261` Элсэлт удахгүй зарлагдана; `2263` Элсэлт дүүрсэн; `2265` Элсэлт хаагдсан · 🤖 655,663 |
| `UF_CRM_17_1791222978` | `ufCrm17_1791222978` | Үлдсэн суудлын тоо | integer | 59 | 🤖 663 · 🎯 79,81 |

### SPA 1068 ЭДҮЛАЙН ОЮУТНУУД

Card layout ID per category: `DYNAMIC_1068C_61`, `DYNAMIC_1068C_63`, `DYNAMIC_1068C_65`, `DYNAMIC_1068C_67`. Shown on cards lists category IDs.

| Field | camel | Label | Type | Shown on cards | Notes |
| --- | --- | --- | --- | --- | --- |
| `UF_CRM_19_1792215697` | `ufCrm19_1792215697` | Виз гарсан өдөр | date | 63 | ⚠ · 🤖 473,619 |
| `UF_CRM_19_1792215608` | `ufCrm19_1792215608` | Суралцаж буй их сургууль | string | 63 | 🤖 473,619 |
| `UF_CRM_19_1792215662` | `ufCrm19_1792215662` | Суралцаж буй мэргэжил | string | 63 | 🤖 473,619 |
| `UF_CRM_19_1792215449` | `ufCrm19_1792215449` | Харъяалагдах салбар | enumeration | 63 | `2645` Монгол салбар; `2647` Сөүл салбар · 🤖 473,619 |
| `UF_CRM_19_1792217812` | `ufCrm19_1792217812` | Элсэн орсон он | iblock_element | 63 | list (iblock) 47 · 🤖 473,619 |
| `UF_CRM_19_1792217838` | `ufCrm19_1792217838` | Элсэн орсон улирал | iblock_element | 63 | list (iblock) 49 · 🤖 473,619 |

### School list fields (iblock), from the handoff

*(handoff)* The lists themselves are not in the export. Each school slot uses **its own list with different IDs** for the same school, so map by slot.

| Slot | Deal field | List (iblock) | "Бусад" (other) element | Name field when Бусад |
| --- | --- | --- | --- | --- |
| 1 | `UF_CRM_1785406192` | 37 | 217 | `UF_CRM_1795444427` |
| 2 | `UF_CRM_1785639619` | 39 | 1441 (987 = Сургууль сонгоогүй) | `UF_CRM_1795444442` |
| 3 | `UF_CRM_1785639651` | 41 | 335 | `UF_CRM_1795444453` |
| 4 | `UF_CRM_1785639689` | 43 | 393 | `UF_CRM_1795444464` |
| 5 | `UF_CRM_1785639714` | 45 | 451 | `UF_CRM_1795444477` |
| D4 | `UF_CRM_1787655271` | 55 | none | — |

Other lists *(handoff)*: 47 intake year, 49 season, 61 programme (717 Бакалавр, 719 Магистр, 723 Коллеж), 63 admission language (941 Солонгос, 943 Англи), 65 scholarships. List 53 could not be read by the API user. Read any list live with `lists.element.get {IBLOCK_TYPE_ID:"lists", IBLOCK_ID:<id>}`.

## 7. Automation: templates, robots, triggers

219 templates hold 916 robot steps (897 active). Robot types: 483 SetFieldActivity, 102 CrmAddProductRow, 88 CrmSendEmailActivity, 61 CrmChangeStatusActivity, 40 CrmCreateDynamicActivity, 38 RobotDelayActivity, 28 SocNetMessageActivity, 10 CrmGenerateEntityDocumentActivity, 7 CrmCopyDynamicActivity, 6 WebHookActivity, 6 CrmUpdateDynamicActivity, 6 Task2Activity, 5 CrmControlNotifyActivity, 5 CrmChangeDynamicCategoryActivity, 5 CrmCopyDealActivity, 4 CrmGetDynamicInfoActivity, 4 CrmRemoveProductRow, 4 CrmChangeResponsibleActivity, 3 CrmConvertDocumentActivity, 3 DelayActivity, 2 CrmChangeDealCategoryActivity, 2 CrmCreateCallActivity, 2 CrmSetContactField, 2 CrmSetObserverField. Full detail per step is in `automation-robots.csv`.

What this means for an app: **a write from your backend can start robots and triggers.** Changing `STAGE_ID` runs that stage's robots (e-mails to the student, documents, new SPA items). Changing a field that a trigger watches can move the record to another stage. Check the 🎯 and 🤖 marks in section 6 before writing a field, and test on a dummy deal.

### Workflow Designer templates (not stage robots)

These are started on create/edit or manually / by API rather than by entering a stage. `autoExecute`: 0 = manual or API only, 1 = on create, 2 = on change, 3 = both.

| Template ID | Entity | Name | autoExecute | Steps |
| --- | --- | --- | --- | --- |
| 713 | SPA 1046 Үндсэн анги (mn) | Үндсэн анги mn: зуучлалын нэхэмжлэл (2.1) | 2 | 2 |
| 715 | SPA 1046 Үндсэн анги (mn) | Үндсэн анги mn: ярилцлагын сануулга | 2 | 6 |
| 723 | SPA 1046 Үндсэн анги (mn) | Үндсэн анги mn: Солонгос дугаар | 2 | 2 |
| 725 | SPA 1042 Хэлний бэлтгэл | Хэлний бэлтгэл D4: шалгалтын өдөр, дотуур байрны нэхэмжлэл | 2 | 6 |
| 727 | Deal | Сөүл 4.1 гэрээний имэйл (eduline-forms эхлүүлнэ) | 0 | 2 |

Our app has its own copy of 713, 715, 723 and 725 (`backend/internal/modules/crm/robots_on_change.go`), each with its own switch in Settings → Automation, off until it is switched on there and off on the portal the same day. Their e-mail texts (`1046-713-0`, `1046-715-0`, `1042-725-0`, `1042-725-1`) are our own: this repository doesn't hold the portal's.

Template **727** is started by the eduline-forms worker with `bizproc.workflow.start` right after it writes the confirm link (C9 4.1 contract e-mail). It takes no parameters. C7 WON (template 355) was edited in the Workflow Designer, so the robot editor shows it empty *(handoff)*; its steps are still in the export and in the CSV.

### Stage robot templates

One per stage that has robots. Actions are summarised; "writes" lists the custom fields the robots set.

| Template | Entity · stage | Active/total | Actions | Writes |
| --- | --- | --- | --- | --- |
| 235 | Deal · `C1:NEW` ШИНЭ ДУУДЛАГА | 1/1 | 1× change stage |  |
| 237 | Deal · `C1:PREPARATION` ШИНЭ ЧАТ | 2/2 | 2× outbound webhook |  |
| 637 | Deal · `C1:UC_FIUPZ1` D2 | 1/1 | 1× copy deal |  |
| 463 | Deal · `C1:UC_VYB9IX` KR ШИЛЖҮҮЛЭХ | 1/1 | 1× copy deal |  |
| 635 | Deal · `C1:UC_Z57UA5` D4 | 1/1 | 1× copy deal |  |
| 249 | Deal · `C3:NEW` ШИНЭ ЭЛСЭЛТ | 25/25 | 24× set field, 1× read SPA item | `UF_CRM_1781515601` `UF_CRM_1782108767` `UF_CRM_1791265134` `UF_CRM_1791265158` `UF_CRM_1791265189` `UF_CRM_1791265217` `UF_CRM_1791265239` `UF_CRM_1791265298` `UF_CRM_1791775656` `UF_CRM_1791776373` … |
| 555 | Deal · `C3:UC_OQQN2T` ТӨЛБӨР НЭХЭМЖЛЭХ | 10/10 | 6× add product, 1× create from source, 1× create document, 1× e-mail, 1× set field | `UF_CRM_AUTO_INVOICE_RAN` |
| 255 | Deal · `C3:WON` ГЭРЭЭ БАЙГУУЛСАН | 14/14 | 9× create SPA item, 2× set field, 1× read SPA item, 1× update SPA item, 1× e-mail | `UF_CRM_1791257905674` `UF_CRM_AUTO_WON_RAN` |
| 267 | Deal · `C5:LOSE` ДАРАА БҮРТГЭХ БОЛОМЖТОЙ | 3/3 | 2× notify, 1× wait |  |
| 261 | Deal · `C5:PREPARATION` 4.1. ГЭРЭЭНИЙ ШАТ | 7/8 | 2× add product, 2× create document, 1× remove products, 1× set field, 1× e-mail, 1× change stage | `UF_CRM_1795349329275` |
| 263 | Deal · `C5:PREPAYMENT_INVOICE` 4.2. ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ НЭХЭМЖЛЭХ | 3/3 | 1× change stage, 1× create from source, 1× set field | `UF_CRM_AUTO_INVOICE_RAN` |
| 495 | Deal · `C5:UC_8O3XVR` 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ АВАХ | 2/2 | 1× change responsible, 1× e-mail |  |
| 327 | Deal · `C5:UC_ACIQ3T` 3. БҮРТГЭХ БОЛОМЖТОЙ | 2/2 | 1× wait, 1× task |  |
| 595 | Deal · `C5:UC_EZBU1X` ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ | 2/2 | 1× set observers, 1× copy deal |  |
| 265 | Deal · `C5:WON` БАТАЛГААЖСАН | 2/2 | 1× create SPA item, 1× set field | `UF_CRM_AUTO_WON_RAN` |
| 351 | Deal · `C7:EXECUTING` 4.2 ХУРААМЖ ТӨЛӨХ | 3/3 | 1× change stage, 1× create from source, 1× set field | `UF_CRM_AUTO_INVOICE_RAN` |
| 357 | Deal · `C7:LOSE` ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ | 2/2 | 1× set observers, 1× copy deal |  |
| 345 | Deal · `C7:NEW` 1.1 ШИНЭ БҮРТГЭЛ | 1/1 | 1× change pipeline |  |
| 347 | Deal · `C7:PREPARATION` 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ | 6/6 | 2× notify, 1× change responsible, 1× e-mail, 1× set field, 1× wait | `UF_CRM_1785660288` |
| 349 | Deal · `C7:PREPAYMENT_INVOICE` 4.1 ГЭРЭЭ БАЙГУУЛАХ | 13/13 | 5× set field, 4× add product, 1× remove products, 1× create document, 1× e-mail, 1× change stage | `UF_CRM_1795359989` |
| 557 | Deal · `C7:UC_5TDJ46` 3. БҮРТГЭХ БОЛОМЖТОЙ | 4/4 | 2× wait, 1× task, 1× e-mail |  |
| 587 | Deal · `C7:UC_CRYD6T` 1.2 EDULINE- СУРАГЧ | 1/1 | 1× set field | `UF_CRM_1779950008` |
| 355 | Deal · `C7:WON` БАТАЛГААЖСАН | 13/13 | 6× set field, 5× create SPA item, 2× e-mail | `UF_CRM_AUTO_SLOT1_ITEMS` `UF_CRM_AUTO_SLOT2_ITEMS` `UF_CRM_AUTO_SLOT3_ITEMS` `UF_CRM_AUTO_SLOT4_ITEMS` `UF_CRM_AUTO_SLOT5_ITEMS` `UF_CRM_AUTO_WON_RAN` |
| 413 | Deal · `C9:EXECUTING` 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ | 136/141 | 84× add product, 46× set field, 3× wait, 3× e-mail, 1× remove products, 1× create document, 1× outbound webhook, 1× notify, 1× change stage | `UF_CRM_1795152318460` `UF_CRM_1795359989` `UF_CRM_1795422860` |
| 417 | Deal · `C9:LOSE` ЭРГЭН ХОЛБОГДОХ | 3/3 | 2× notify, 1× wait |  |
| 407 | Deal · `C9:NEW` 1.1. ШИНЭ БҮРТГЭЛ | 3/3 | 1× change responsible, 1× set field, 1× outbound webhook |  |
| 409 | Deal · `C9:PREPARATION` 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ | 1/2 | 2× set field | `UF_CRM_1785660288` |
| 411 | Deal · `C9:PREPAYMENT_INVOICE` 4.2. ХУРААМЖ ТӨЛӨХ | 2/3 | 1× set field, 1× e-mail, 1× change stage |  |
| 603 | Deal · `C9:UC_2V8BP4` 3. БҮРТГЭХ БОЛОМЖТОЙ | 5/5 | 2× wait, 1× set field, 1× task, 1× e-mail |  |
| 597 | Deal · `C9:UC_GUHVWY` 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД | 1/1 | 1× set field |  |
| 415 | Deal · `C9:WON` БАТАЛГААЖСАН | 21/21 | 10× create SPA item, 7× set field, 3× e-mail, 1× wait | `UF_CRM_1795152318460` `UF_CRM_AUTO_SLOT1_ITEMS` `UF_CRM_AUTO_SLOT2_ITEMS` `UF_CRM_AUTO_SLOT3_ITEMS` `UF_CRM_AUTO_SLOT4_ITEMS` `UF_CRM_AUTO_SLOT5_ITEMS` `UF_CRM_AUTO_WON_RAN` |
| 9 | Deal · `EXECUTING` In progress | 3/3 | 1× notify, 1× wait, 1× control alert |  |
| 11 | Deal · `FINAL_INVOICE` Final invoice | 5/5 | 2× notify, 2× wait, 1× call activity |  |
| 3 | Deal · `LOSE` Deal lost | 1/1 | 1× control alert |  |
| 1 | Deal · `NEW` New | 6/6 | 2× notify, 2× wait, 1× change pipeline, 1× control alert |  |
| 5 | Deal · `PREPARATION` Create papers | 5/5 | 2× notify, 2× wait, 1× control alert |  |
| 7 | Deal · `PREPAYMENT_INVOICE` Invoice | 5/5 | 2× wait, 1× notify, 1× call activity, 1× control alert |  |
| 301 | SPA 1038 Сургалт · `DT1038_15:CLIENT` 1B ИДЭВХИГҮЙ | 2/2 | 1× set field, 1× outbound webhook | `UF_CRM_7_1791866068590` |
| 305 | SPA 1038 Сургалт · `DT1038_15:FAIL` ГАРСАН | 1/1 | 1× create SPA item |  |
| 297 | SPA 1038 Сургалт · `DT1038_15:NEW` 1А ИДЭВХИГҮЙ | 4/4 | 1× set field, 1× outbound webhook, 1× wait, 1× change stage | `UF_CRM_7_1791866068590` |
| 299 | SPA 1038 Сургалт · `DT1038_15:PREPARATION` 1А ИДЭВХИТЭЙ | 8/9 | 3× wait, 3× change stage, 2× set field, 1× e-mail | `UF_CRM_7_1788609383` `UF_CRM_7_1792151935422` |
| 303 | SPA 1038 Сургалт · `DT1038_15:SUCCESS` ТӨГССӨН | 2/2 | 1× set contact field, 1× change category | `UF_CRM_1788611335` |
| 571 | SPA 1038 Сургалт · `DT1038_15:UC_CRC79P` 1B ИДЭВХИТЭЙ | 7/7 | 3× set field, 2× wait, 1× e-mail, 1× change stage | `UF_CRM_7_1788609383` `UF_CRM_7_1788610704` `UF_CRM_7_1792151935422` |
| 323 | SPA 1038 Сургалт · `DT1038_29:FAIL` ГАРСАН | 2/2 | 1× e-mail, 1× create SPA item |  |
| 307 | SPA 1038 Сургалт · `DT1038_29:NEW` 2A ИДЭВХИГҮЙ | 2/2 | 1× wait, 1× change stage |  |
| 309 | SPA 1038 Сургалт · `DT1038_29:PREPARATION` 2A ИДЭВХИТЭЙ | 8/9 | 3× wait, 3× change stage, 2× set field, 1× e-mail | `UF_CRM_7_1788609383` `UF_CRM_7_1792151935422` |
| 321 | SPA 1038 Сургалт · `DT1038_29:SUCCESS` ТӨГССӨН | 3/3 | 1× set contact field, 1× e-mail, 1× change category | `UF_CRM_1788611335` |
| 313 | SPA 1038 Сургалт · `DT1038_29:UC_0UIEOA` 2B ИДЭВХИТЭЙ | 6/6 | 2× set field, 2× wait, 1× e-mail, 1× change stage | `UF_CRM_7_1788610704` `UF_CRM_7_1792151935422` |
| 585 | SPA 1038 Сургалт · `DT1038_49:FAIL` ГАРСАН | 1/1 | 1× create SPA item |  |
| 565 | SPA 1038 Сургалт · `DT1038_49:SUCCESS` ТӨГССӨН | 3/3 | 1× e-mail, 1× change category, 1× create SPA item |  |
| 567 | SPA 1038 Сургалт · `DT1038_51:SUCCESS` ТӨГССӨН | 1/1 | 1× change category |  |
| 569 | SPA 1038 Сургалт · `DT1038_53:SUCCESS` ТӨГССӨН | 1/1 | 1× change category |  |
| 365 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:CLIENT` 1.3. ЯРИЛЦЛАГАД ОРОХ | 2/2 | 1× change stage, 1× e-mail |  |
| 361 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН | 12/13 | 11× set field, 1× e-mail, 1× change stage | `UF_CRM_9_1787829470836` `UF_CRM_9_1788073911` `UF_CRM_9_1788612822` `UF_CRM_9_1789611954694` |
| 363 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:PREPARATION` 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ | 18/18 | 16× set field, 1× e-mail, 1× change stage | `UF_CRM_9_1787546948` `UF_CRM_9_1790853128642` |
| 375 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:SUCCESS` АМЖИЛТТАЙ | 2/3 | 1× set field, 1× e-mail, 1× copy item | `UF_CRM_9_1788612822` |
| 367 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_0CK6X6` 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | 2/2 | 1× change stage, 1× e-mail |  |
| 369 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_0NQF10` 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ | 3/3 | 2× change stage, 1× notify |  |
| 591 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_4C7R12` 1.4.1 ТЭНЦСЭН | 6/7 | 4× e-mail, 2× set field, 1× task | `UF_CRM_9_1788694781584` `UF_CRM_9_PROPERTY_MAIL_SENT` |
| 373 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_C8L9ZE` 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР | 2/2 | 1× change stage, 1× notify |  |
| 529 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_IVPHZN` 1.6.2 САЙН ЦАХИМ - ҮЛ ХӨДЛӨХ | 2/3 | 2× create document, 1× set field | `UF_CRM_9_1788077676` |
| 645 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_JJ0W19` 1.6.1 ҮЛ ХӨДЛӨХ ХҮЛЭЭГДЭЖ БАЙГАА | 2/2 | 1× change stage, 1× e-mail |  |
| 497 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_NNSZ2P` ТЭНЦЭЭГҮЙ | 2/3 | 1× e-mail, 1× create SPA item, 1× notify |  |
| 593 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_RSS1BZ` 1.1 МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 36/36 | 32× set field, 1× read SPA item, 1× e-mail, 1× wait, 1× notify | `UF_CRM_9_1787829470836` `UF_CRM_9_1788697631068` `UF_CRM_9_1789392201838` `UF_CRM_9_1789392220019` `UF_CRM_9_1789392244584` `UF_CRM_9_1789392827330` `UF_CRM_9_1789396642927` `UF_CRM_9_1789396658065` `UF_CRM_9_1789396677148` `UF_CRM_9_1789396708088` … |
| 371 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_SA20MK` 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | 5/7 | 5× e-mail, 2× change stage |  |
| 493 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_T9JOE9` 1.4. СУРГУУЛИЙН ХАРИУ | 2/2 | 1× change stage, 1× e-mail |  |
| 643 | SPA 1042 Хэлний бэлтгэл · `DT1042_19:UC_ZEAZOL` ХУГАЦАА ЗАСВАРЛАХ | 33/33 | 31× set field, 1× read SPA item, 1× change stage | `UF_CRM_9_1789392201838` `UF_CRM_9_1789392220019` `UF_CRM_9_1789392244584` `UF_CRM_9_1789392827330` `UF_CRM_9_1789396642927` `UF_CRM_9_1789396658065` `UF_CRM_9_1789396677148` `UF_CRM_9_1789396708088` `UF_CRM_9_1789396743932` `UF_CRM_9_1789396756712` … |
| 481 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:CLIENT` 2.2.1. ЦАХИМ БУС - ҮЛ ХӨДЛӨХ | 2/2 | 2× create document |  |
| 487 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:FAIL` ВИЗ ГАРААГҮЙ | 1/1 | 1× e-mail |  |
| 477 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:NEW` 2.1. ВИЗИЙН МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 5/5 | 4× e-mail, 1× set field | `UF_CRM_9_PROPERTY_MAIL_SENT` |
| 479 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:PREPARATION` 2.3. ЗУУЧЛАЛЫН ХӨЛС | 10/10 | 6× add product, 1× remove products, 1× create SPA item, 1× set field, 1× e-mail | `UF_CRM_9_MEDIATION_INV_RAN` |
| 485 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:SUCCESS` ВИЗ ГАРСАН | 5/5 | 2× set field, 2× e-mail, 1× copy item | `UF_CRM_9_1790885173167` `UF_CRM_9_TICKET_MAIL_SENT` |
| 647 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:UC_41LF8J` 2.2. ҮЛ ХӨДЛӨХ ГЭРЭЭ ХҮЛЭЭГДЭЖ БАЙГАА | 1/1 | 1× change stage |  |
| 483 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:UC_DKSYXZ` 2.4. ВИЗ МЭДҮҮЛЭХ | 2/3 | 1× set field, 1× e-mail, 1× change stage | `UF_CRM_9_1790884563395` |
| 511 | SPA 1042 Хэлний бэлтгэл · `DT1042_21:UC_PPYECO` 2.5. ОНГОЦНЫ ТИЙЗ ЗАХИАЛГА | 2/2 | 1× e-mail, 1× set field | `UF_CRM_9_TICKET_MAIL_SENT` |
| 533 | SPA 1042 Хэлний бэлтгэл · `DT1042_41:CLIENT` 3.2.2. СИМ КАРТ ХОЛБОХ | 4/4 | 1× copy item, 1× wait, 1× notify, 1× set field | `UF_CRM_9_ARRIVAL_NOTIFIED` |
| 535 | SPA 1042 Хэлний бэлтгэл · `DT1042_41:NEW` 3.3. ТОСОХ ҮЙЛЧИЛГЭЭНД ХАМРАГДАХ | 3/3 | 1× wait, 1× notify, 1× set field | `UF_CRM_9_ARRIVAL_NOTIFIED` |
| 531 | SPA 1042 Хэлний бэлтгэл · `DT1042_41:PREPARATION` 3.1. НИСЛЭГИЙН ӨДӨР | 4/4 | 1× notify, 1× e-mail, 1× wait, 1× change stage |  |
| 515 | SPA 1042 Хэлний бэлтгэл · `DT1042_41:SUCCESS` Солонгос явсан | 1/1 | 1× copy item |  |
| 649 | SPA 1042 Хэлний бэлтгэл · `DT1042_41:UC_605N4R` 3.2.1 ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | 6/6 | 2× e-mail, 1× change stage, 1× wait, 1× notify, 1× set field | `UF_CRM_9_ARRIVAL_NOTIFIED` |
| 517 | SPA 1042 Хэлний бэлтгэл · `DT1042_43:NEW` 1-р улирал | 2/2 | 2× set field | `UF_CRM_9_1790892467346` `UF_CRM_9_1790892501690` |
| 519 | SPA 1042 Хэлний бэлтгэл · `DT1042_43:UC_95DQXS` Анхаарах шаардлагатай | 1/1 | 1× notify |  |
| 539 | SPA 1042 Хэлний бэлтгэл · `DT1042_43:UC_B2PLD6` 2-р улирал | 1/1 | 1× create SPA item |  |
| 703 | SPA 1042 Хэлний бэлтгэл · `DT1042_47:NEW` 5.1. ШИНЭ ДУГААР | 1/1 | 1× notify |  |
| 705 | SPA 1042 Хэлний бэлтгэл · `DT1042_47:SUCCESS` ТӨЛСӨН | 1/1 | 1× e-mail |  |
| 383 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:CLIENT` 1.4. ЯРИЛЦЛАГАД ОРОХ | 12/12 | 10× change stage, 1× set field, 1× e-mail | `UF_CRM_11_SCHOOL_NAME` |
| 387 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:FAIL` АМЖИЛТГҮЙ | 2/2 | 1× set field, 1× e-mail | `UF_CRM_11_SCHOOL_NAME` |
| 379 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:NEW` 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД | 25/25 | 24× set field, 1× change stage | `UF_CRM_11_1786946324` `UF_CRM_11_1786946344` `UF_CRM_11_1786946357` |
| 381 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:PREPARATION` 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ | 56/56 | 55× set field, 1× e-mail | `UF_CRM_11_1785667460` |
| 385 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:SUCCESS` СОНГОСОН СУРГУУЛЬ | 1/1 | 1× copy item |  |
| 675 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_1NFBPZ` 1.5.1. ТЭНЦСЭН | 4/4 | 2× e-mail, 1× set field, 1× change stage | `UF_CRM_11_SCHOOL_NAME` |
| 443 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_3V444Z` 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | 1/1 | 1× change stage |  |
| 589 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_67QD00` 1.2.2. ОНЛАЙН БҮРТГЭЛ | 1/1 | 1× e-mail |  |
| 677 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_BKCXGD` 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ | 2/2 | 2× change stage |  |
| 489 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_D3WEKG` 1.3. ШУУДАНД ИЛГЭЭСЭН | 4/4 | 1× create document, 1× task, 1× e-mail, 1× change stage |  |
| 665 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_DGBEVJ` 1.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 1/1 | 1× e-mail |  |
| 447 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_EP0QW9` 1.5. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | 2/2 | 1× set field, 1× e-mail | `UF_CRM_11_SCHOOL_NAME` |
| 449 | SPA 1046 Үндсэн анги (mn) · `DT1046_25:UC_N5RWDO` 1.6. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | 50/50 | 49× set field, 1× e-mail | `UF_CRM_11_1792009717768` `UF_CRM_11_1792010235851` `UF_CRM_11_SCHOOL_NAME` |
| 475 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:FAIL` ВИЗ ТАТГАЛЗСАН | 1/1 | 1× e-mail |  |
| 465 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 6/6 | 3× set field, 3× e-mail | `UF_CRM_11_1792015721520` |
| 467 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:PREPARATION` 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР | 1/2 | 1× to-do, 1× e-mail (off) |  |
| 473 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:SUCCESS` ВИЗ ГАРСАН | 7/7 | 4× create SPA item, 2× set field, 1× e-mail | `UF_CRM_11_1792214877851` `UF_CRM_11_1792215336595` |
| 471 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:UC_1U747V` 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | 2/2 | 1× e-mail, 1× change stage (only when no ticket is wanted) |  |
| 469 | SPA 1046 Үндсэн анги (mn) · `DT1046_31:UC_N7DNTQ` 2.2. ВИЗ МЭДҮҮЛЭХ | 1/1 | 1× e-mail |  |
| 717 | SPA 1046 Үндсэн анги (mn) · `DT1046_37:NEW` ШИНЭ ДУГААР | 1/1 | 1× notify |  |
| 423 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:CLIENT` 2.3.1 ЯРИЛЦЛАГАД ОРОХ | 11/11 | 10× change stage, 1× e-mail |  |
| 439 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:FAIL` ТЭНЦЭЭГҮЙ | 1/1 | 1× e-mail |  |
| 419 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:NEW` 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 1/1 | 1× e-mail |  |
| 421 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:PREPARATION` 2.2.2. ONLINE БҮРТГЭЛ | 55/55 | 55× set field | `UF_CRM_13_1786430429` |
| 437 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:SUCCESS` СОНГОСОН СУРГУУЛЬ | 64/64 | 63× set field, 1× copy item | `UF_CRM_13_1791997173450` `UF_CRM_13_1791997308` |
| 671 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:UC_658QFR` 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | 1/1 | 1× e-mail |  |
| 601 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:UC_LCDFHV` 2.2.1. ОНЛАЙН БҮРТГЭЛИЙН МЭДЭЭЛЭЛ | 1/1 | 1× e-mail |  |
| 623 | SPA 1050 Үндсэн анги (kr) · `DT1050_27:UC_ME3XE2` 2.4.1. ТЭНЦСЭН СУРГУУЛЬ | 1/1 | 1× e-mail |  |
| 605 | SPA 1050 Үндсэн анги (kr) · `DT1050_33:NEW` МАТЕРИАЛ БҮРДҮҮЛЭЛТ | 1/1 | 1× change responsible |  |
| 453 | SPA 1050 Үндсэн анги (kr) · `DT1050_33:SUCCESS` МАТЕРИАЛ ИЛГЭЭСЭН | 6/6 | 5× update SPA item, 1× task |  |
| 617 | SPA 1050 Үндсэн анги (kr) · `DT1050_35:CLIENT` 3.2. ВИЗ АНГИЛАЛ ӨӨРЧЛӨХ | 1/1 | 1× e-mail |  |
| 613 | SPA 1050 Үндсэн анги (kr) · `DT1050_35:NEW` 3.1. ТӨЛБӨР ТӨЛӨХ | 1/1 | 1× e-mail |  |
| 619 | SPA 1050 Үндсэн анги (kr) · `DT1050_35:SUCCESS` АМЖИЛТТАЙ | 4/4 | 4× create SPA item |  |
| 653 | SPA 1062 СУРГАЛТЫН АНГИ · `DT1062_59:NEW` Бэлтгэл | 1/1 | 1× change stage |  |
| 655 | SPA 1062 СУРГАЛТЫН АНГИ · `DT1062_59:PREPARATION` Дүүрсэн | 1/1 | 1× set field | `UF_CRM_17_1791223027` `UF_CRM_17_1791223185` |
| 663 | SPA 1062 СУРГАЛТЫН АНГИ · `DT1062_59:UC_EX0C6B` Элсэлт явагдаж байна | 2/2 | 2× set field | `UF_CRM_17_1791222978` `UF_CRM_17_1791223027` `UF_CRM_17_1791223185` |

93 more stage templates are empty (some belong to stages that no longer exist).

### Triggers

A trigger moves the record **to** the stage shown when its event happens. Most here are "field changed" with a condition on a list option (matched by XML_ID; the label is shown).

| ID | Entity | Name | Moves to | Watches | Condition |
| --- | --- | --- | --- | --- | --- |
| 85 | Deal | Төлбөр хүсэлт | `C3:UC_OQQN2T` ТӨЛБӨР НЭХЭМЖЛЭХ | `UF_CRM_1781515601` `UF_CRM_1791265298` `UF_CRM_1791775656` `UF_CRM_1791776373` | `UF_CRM_1791775656` !empty ; `UF_CRM_1781515601` !empty ; `UF_CRM_1791776373` !empty ; `UF_CRM_1791776987` !empty ; `UF_CRM_1791265298` !empty  |
| 19 | Deal | Нэхэмжлэл төлөгдсөн | `C3:WON` ГЭРЭЭ БАЙГУУЛСАН |  |  |
| 27 | Deal | Эцэг эх харлаж байсан | `C5:UC_41CK1S` БҮРТГЭХ БОЛОМЖГҮЙ | `UF_CRM_1779949846` | `UF_CRM_1779949846` = Одоо хууль бусаар оршин суудаг |
| 31 | Deal | Бүртгэх боломжтой - элсэлтийн он, улирал сонгосон | `C5:UC_ACIQ3T` 3. БҮРТГЭХ БОЛОМЖТОЙ | `UF_CRM_1785654583` `UF_CRM_1785654620` | `UF_CRM_1785654583` !empty ; `UF_CRM_1785654620` !empty  |
| 17 | Deal | Invoice was paid | `C5:WON` БАТАЛГААЖСАН |  |  |
| 33 | Deal | Бүртгэх боломжтой оюутан | `C7:UC_5TDJ46` 3. БҮРТГЭХ БОЛОМЖТОЙ | `UF_CRM_1785654583` `UF_CRM_1785654620` | `UF_CRM_1785654583` !empty ; `UF_CRM_1785654620` !empty ; `UF_CRM_1779887855` != Хууль бусаар оршин сууж байсан; `UF_CRM_1779949846` != Тийм; `UF_CRM_1779949846` != Одоо хууль бусаар оршин суудаг; `UF_CRM_1792212830688` != Тийм |
| 21 | Deal | Invoice was paid | `C7:WON` БАТАЛГААЖСАН |  |  |
| 149 | Deal | Гэрээ баталгаажсан | `C9:PREPAYMENT_INVOICE` 4.2. ХУРААМЖ ТӨЛӨХ | `UF_CRM_1795160621745` | `UF_CRM_1795160621745` = Тийм |
| 91 | Deal | Бүртгэлийн хураамж баталгаажсан | `C9:WON` БАТАЛГААЖСАН | `UF_CRM_1789181770267` | `UF_CRM_1789181770267` !empty  |
| 7 | e-Signature document (B2E) | Document signing completed | `DT39_7:COMPLETED`  |  |  |
| 1 | e-Signature document (B2E) | Approve document | `DT39_7:COORDINATION`  |  |  |
| 3 | e-Signature document (B2E) | Fill out fields | `DT39_7:FILLING`  |  |  |
| 5 | e-Signature document (B2E) | Document signing started | `DT39_7:SIGNING`  |  |  |
| 13 | e-Signature document (B2E) | Document signing completed | `DT39_9:EMPLOYEE_COMPLETED`  |  |  |
| 9 | e-Signature document (B2E) | Approve document | `DT39_9:EMPLOYEE_COORDINATION`  |  |  |
| 11 | e-Signature document (B2E) | Document signing started | `DT39_9:EMPLOYEE_SIGNING`  |  |  |
| 39 | SPA 1042 Хэлний бэлтгэл | Онлайн бүртгэл хийгдсэн | `DT1042_19:CLIENT` 1.3. ЯРИЛЦЛАГАД ОРОХ | `UF_CRM_9_1790853128642` | `UF_CRM_9_1790853128642` = ТИЙМ |
| 35 | SPA 1042 Хэлний бэлтгэл | Материал бүрэн болсон | `DT1042_19:PREPARATION` 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ | `UF_CRM_9_1790840119624` | `UF_CRM_9_1790840119624` = ТИЙМ |
| 159 | SPA 1042 Хэлний бэлтгэл | Дотуур байрны төлбөр төлсөн | `DT1042_19:SUCCESS` АМЖИЛТТАЙ | `UF_CRM_9_DORM_RECEIPT` | `UF_CRM_9_DORM_RECEIPT` !empty ; `STAGE_ID` = 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР |
| 45 | SPA 1042 Хэлний бэлтгэл | Үл хөдлөхийн гэрээ хийгдсэн | `DT1042_19:UC_0CK6X6` 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | `UF_CRM_9_1788077676` `UF_CRM_9_1787832157192` | `UF_CRM_9_1788077676` = Тийм; `UF_CRM_9_1787832157192` !empty  |
| 145 | SPA 1042 Хэлний бэлтгэл | Дотуур байрны бүртгэл алгасах | `DT1042_19:UC_0NQF10` 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ | `UF_CRM_9_1787546916` | `UF_CRM_9_1787546916` = Үгүй; `STAGE_ID` = 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ |
| 155 | SPA 1042 Хэлний бэлтгэл | Дотуур байрны бүртгэл хийгдсэн | `DT1042_19:UC_0NQF10` 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ | `UF_CRM_9_DORM_REG_DONE` | `UF_CRM_9_DORM_REG_DONE` = Y; `STAGE_ID` = 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ |
| 29 | SPA 1042 Хэлний бэлтгэл | Сургуульд тэнцсэн | `DT1042_19:UC_4C7R12` 1.4.1 ТЭНЦСЭН | `UF_CRM_9_1788694781584` | `UF_CRM_9_1788694781584` = ТЭНЦСЭН |
| 147 | SPA 1042 Хэлний бэлтгэл | Түвшин тогтоох шалгалт алгасах | `DT1042_19:UC_C8L9ZE` 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР | `UF_CRM_9_1787845538613` | `UF_CRM_9_1787845538613` = Үгүй; `STAGE_ID` = 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ |
| 157 | SPA 1042 Хэлний бэлтгэл | Түвшин тогтоох шалгалт өгсөн | `DT1042_19:UC_C8L9ZE` 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР | `UF_CRM_9_LEVEL_TEST_DONE` | `UF_CRM_9_LEVEL_TEST_DONE` = Y; `STAGE_ID` = 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ |
| 49 | SPA 1042 Хэлний бэлтгэл | Үл хөдлөхийн мэдээлэл бүрэн болсон | `DT1042_19:UC_IVPHZN` 1.6.2 САЙН ЦАХИМ - ҮЛ ХӨДЛӨХ | `UF_CRM_9_1788075919` `UF_CRM_9_1788076044` `UF_CRM_9_1788076059` `UF_CRM_9_1788076107` `UF_CRM_9_1788076116` `UF_CRM_9_1788076140` `UF_CRM_9_1788076150` `UF_CRM_9_1788076164` `UF_CRM_9_1788076178` `UF_CRM_9_1788076212` `UF_CRM_9_1788077013` | `UF_CRM_9_1788075919` !empty ; `UF_CRM_9_1788076044` !empty ; `UF_CRM_9_1788076059` !empty ; `UF_CRM_9_1788076107` !empty ; `UF_CRM_9_1788076116` !empty ; `UF_CRM_9_1788076140` !empty ; `UF_CRM_9_1788076150` !empty ; `UF_CRM_9_1788077013` !empty ; `UF_CRM_9_1788076212` !empty ; `UF_CRM_9_1788076178` !empty  |
| 43 | SPA 1042 Хэлний бэлтгэл | Сургалтын төлбөр төлөгдсөн | `DT1042_19:UC_JJ0W19` 1.6.1 ҮЛ ХӨДЛӨХ ХҮЛЭЭГДЭЖ БАЙГАА | `UF_CRM_9_1787827741481` | `UF_CRM_9_1787827741481` !empty  |
| 153 | SPA 1042 Хэлний бэлтгэл | Сургуульд тэнцээгүй | `DT1042_19:UC_NNSZ2P` ТЭНЦЭЭГҮЙ | `UF_CRM_9_1788694781584` | `UF_CRM_9_1788694781584` = ТЭНЦЭЭГҮЙ |
| 23 | SPA 1042 Хэлний бэлтгэл | Нэхэмжлэл ирсэн | `DT1042_19:UC_SA20MK` 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | `UF_CRM_9_1787827666520` | `UF_CRM_9_1787827666520` !empty  |
| 47 | SPA 1042 Хэлний бэлтгэл | Нэвтрэх мэдээлэл ирсэн | `DT1042_19:UC_SA20MK` 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | `UF_CRM_9_1788074866` | `UF_CRM_9_1788074866` !empty  |
| 41 | SPA 1042 Хэлний бэлтгэл | Ярилцлаганд орсон | `DT1042_19:UC_T9JOE9` 1.4. СУРГУУЛИЙН ХАРИУ | `UF_CRM_9_1790853995437` `UF_CRM_9_1790840119624` | `UF_CRM_9_1790840119624` = ТИЙМ; `UF_CRM_9_1790853995437` !empty  |
| 87 | SPA 1042 Хэлний бэлтгэл | Сургуулийн хариу шатанд шилжих ярилцлагагүй сургууль | `DT1042_19:UC_T9JOE9` 1.4. СУРГУУЛИЙН ХАРИУ | `UF_CRM_9_1790840119624` | `UF_CRM_9_1790840119624` = ТИЙМ; `UF_CRM_9_1787829470836` = Ярилцлагагүй сургууль |
| 37 | SPA 1042 Хэлний бэлтгэл | Хугацаа оруулах | `DT1042_19:UC_ZEAZOL` ХУГАЦАА ЗАСВАРЛАХ | `UF_CRM_9_1789392827330` | `UF_CRM_9_1789392827330` !empty  |
| 161 | SPA 1042 Хэлний бэлтгэл | Ээлж өөрчлөгдсөн (1.1) | `DT1042_19:UC_ZEAZOL` ХУГАЦАА ЗАСВАРЛАХ | `UF_CRM_9_1788697631068` | `UF_CRM_9_1788697631068` !empty ; `STAGE_ID` = 1.1 МАТЕРИАЛ БҮРДҮҮЛЭЛТ |
| 53 | SPA 1042 Хэлний бэлтгэл | Үл хөдлөхийн мэдээлэл бүрэн болсон | `DT1042_21:CLIENT` 2.2.1. ЦАХИМ БУС - ҮЛ ХӨДЛӨХ | `UF_CRM_9_1788075919` `UF_CRM_9_1788076044` `UF_CRM_9_1788076059` `UF_CRM_9_1788076107` `UF_CRM_9_1788076116` `UF_CRM_9_1788076140` `UF_CRM_9_1788076150` `UF_CRM_9_1788076164` `UF_CRM_9_1788076178` `UF_CRM_9_1788076212` `UF_CRM_9_1788077013` | `UF_CRM_9_1788075919` !empty ; `UF_CRM_9_1788076044` !empty ; `UF_CRM_9_1788076059` !empty ; `UF_CRM_9_1788076107` !empty ; `UF_CRM_9_1788076116` !empty ; `UF_CRM_9_1788076140` !empty ; `UF_CRM_9_1788076150` !empty ; `UF_CRM_9_1788076164` !empty ; `UF_CRM_9_1788076178` !empty ; `UF_CRM_9_1788076212` !empty ; `UF_CRM_9_1788077013` !empty ; `UF_CRM_9_1789662424167` = Урилга |
| 61 | SPA 1042 Хэлний бэлтгэл | Виз гараагүй | `DT1042_21:FAIL` ВИЗ ГАРААГҮЙ | `UF_CRM_9_1790878470090` | `UF_CRM_9_1790878470090` = ВИЗ ГАРААГҮЙ |
| 55 | SPA 1042 Хэлний бэлтгэл | Зуучлалын төлбөр тодорхой болсон | `DT1042_21:PREPARATION` 2.3. ЗУУЧЛАЛЫН ХӨЛС | `UF_CRM_9_1787908663068` `UF_CRM_9_1790878221624` `UF_CRM_9_1788077676` | `UF_CRM_9_1787908663068` !empty ; `UF_CRM_9_1790878221624` = ТИЙМ; `UF_CRM_9_1788077676` = Тийм |
| 59 | SPA 1042 Хэлний бэлтгэл | Виз гарсан | `DT1042_21:SUCCESS` ВИЗ ГАРСАН | `UF_CRM_9_1790878470090` | `UF_CRM_9_1790878470090` = ВИЗ ГАРСАН |
| 51 | SPA 1042 Хэлний бэлтгэл | Визний материал бүрэн болсон | `DT1042_21:UC_41LF8J` 2.2. ҮЛ ХӨДЛӨХ ГЭРЭЭ ХҮЛЭЭГДЭЖ БАЙГАА | `UF_CRM_9_1790878221624` | `UF_CRM_9_1790878221624` = ТИЙМ |
| 57 | SPA 1042 Хэлний бэлтгэл | Зуучлалын төлбөр төлсөн | `DT1042_21:UC_DKSYXZ` 2.4. ВИЗ МЭДҮҮЛЭХ | `UF_CRM_9_1790883872247` | `UF_CRM_9_1790883872247` = ТИЙМ |
| 63 | SPA 1042 Хэлний бэлтгэл | Солонгос дугаар авна | `DT1042_41:CLIENT` 3.2.2. СИМ КАРТ ХОЛБОХ | `UF_CRM_9_1790891565250` | `UF_CRM_9_1790891565250` = ТИЙМ; `STAGE_ID` != 3.1. НИСЛЭГИЙН ӨДӨР |
| 67 | SPA 1042 Хэлний бэлтгэл | Солонгос явахаа больсон | `DT1042_41:FAIL` Явахаа больсон | `UF_CRM_9_1790891881935` | `UF_CRM_9_1790891881935` = ҮГҮЙ |
| 65 | SPA 1042 Хэлний бэлтгэл | Солонгос явсан | `DT1042_41:SUCCESS` Солонгос явсан | `UF_CRM_9_1790891881935` | `UF_CRM_9_1790891881935` = ТИЙМ |
| 167 | SPA 1042 Хэлний бэлтгэл | Статус: Монголд ирсэн | `DT1042_43:FAIL` МОНГОЛД ИРСЭН | `UF_CRM_9_1790892467346` | `UF_CRM_9_1790892467346` = ❌ МОНГОЛД ИРСЭН |
| 73 | SPA 1042 Хэлний бэлтгэл | 3-р улирлын дүн ирсэн | `DT1042_43:UC_75D61X` 4-р улирал | `UF_CRM_9_1790893353362` | `UF_CRM_9_1790893353362` !empty  |
| 165 | SPA 1042 Хэлний бэлтгэл | Статус: Анхаарах шаардлагатай | `DT1042_43:UC_95DQXS` Анхаарах шаардлагатай | `UF_CRM_9_1790892467346` | `UF_CRM_9_1790892467346` = ⬤ АНХААРАХ ШААРДЛАГАТАЙ |
| 69 | SPA 1042 Хэлний бэлтгэл | 1-р улирлын дүн ирсэн | `DT1042_43:UC_B2PLD6` 2-р улирал | `UF_CRM_9_1790892204605` `UF_CRM_9_1790892224280` `UF_CRM_9_1790892234779` | `UF_CRM_9_1790892204605` !empty ; `UF_CRM_9_1790892224280` !empty ; `UF_CRM_9_1790892234779` !empty  |
| 75 | SPA 1042 Хэлний бэлтгэл | 4-р улирлын дүн ирсэн | `DT1042_43:UC_F7CJBG` 5-р улирал | `UF_CRM_9_1790893422358` | `UF_CRM_9_1790893422358` !empty  |
| 71 | SPA 1042 Хэлний бэлтгэл | 2-р улирлын дүн ирсэн | `DT1042_43:UC_NO8FO5` 3-р улирал | `UF_CRM_9_1790893239889` | `UF_CRM_9_1790893239889` !empty  |
| 163 | SPA 1042 Хэлний бэлтгэл | Дугаар холбогдож, төлбөр бөглөгдсөн | `DT1042_47:SUCCESS` ТӨЛСӨН | `UF_CRM_9_KR_NUMBER` `UF_CRM_9_KR_NUM_FEE` | `UF_CRM_9_KR_NUMBER` !empty ; `UF_CRM_9_KR_NUM_FEE` !empty  |
| 119 | SPA 1046 Үндсэн анги (mn) | Тэнцээгүй | `DT1046_25:FAIL` АМЖИЛТГҮЙ | `UF_CRM_11_1788692381632` | `UF_CRM_11_1788692381632` = ТЭНЦЭЭГҮЙ |
| 111 | SPA 1046 Үндсэн анги (mn) | Материал бүрэн болсон | `DT1046_25:PREPARATION` 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ | `UF_CRM_11_1792007956428` | `UF_CRM_11_1792007956428` = Тийм |
| 127 | SPA 1046 Үндсэн анги (mn) | Дотуур байрны бүртгэл хийгдсэн | `DT1046_25:SUCCESS` СОНГОСОН СУРГУУЛЬ | `UF_CRM_11_1792013433652` | `UF_CRM_11_1792013433652` = Тийм |
| 125 | SPA 1046 Үндсэн анги (mn) | Тэнцсэн - Сонгосон | `DT1046_25:UC_1NFBPZ` 1.5.1. ТЭНЦСЭН | `UF_CRM_11_1788692381632` `UF_CRM_11_1792220886542` | `UF_CRM_11_1788692381632` = ТЭНЦСЭН; `UF_CRM_11_1792220886542` !empty  |
| 143 | SPA 1046 Үндсэн анги (mn) | Үл хөдлөх гэрээ байгуулсан | `DT1046_25:UC_3V444Z` 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ | `UF_CRM_11_1792220306710` | `UF_CRM_11_1792220306710` = Тийм |
| 121 | SPA 1046 Үндсэн анги (mn) | СОНГООГҮЙ | `DT1046_25:UC_4RXEOX` СОНГООГҮЙ | `UF_CRM_11_1785668237` | `UF_CRM_11_1788692381632` = ТЭНЦСЭН; `UF_CRM_11_1785668237` = Сонгоогүй |
| 113 | SPA 1046 Үндсэн анги (mn) | Онлайн бүртгэл хийхэд бэлэн болсон | `DT1046_25:UC_67QD00` 1.2.2. ОНЛАЙН БҮРТГЭЛ | `UF_CRM_11_1792007986355` | `UF_CRM_11_1792007986355` = Хийхэд бэлэн болсон |
| 129 | SPA 1046 Үндсэн анги (mn) | Төлбөр төлсөн | `DT1046_25:UC_BKCXGD` 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ | `UF_CRM_11_1792013597956` | `UF_CRM_11_1792013597956` = Тийм |
| 131 | SPA 1046 Үндсэн анги (mn) | Төлбөр төлсөн - Оюутан | `DT1046_25:UC_BKCXGD` 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ | `UF_CRM_11_1792013666372` | `UF_CRM_11_1792013666372` !empty  |
| 115 | SPA 1046 Үндсэн анги (mn) | Материал шууданд илгээсэн | `DT1046_25:UC_D3WEKG` 1.3. ШУУДАНД ИЛГЭЭСЭН | `UF_CRM_11_1792008430332` | `UF_CRM_11_1792008430332` = Тийм; `UF_CRM_11_1792008453819` !empty  |
| 123 | SPA 1046 Үндсэн анги (mn) | Ярилцлаганд орсон | `DT1046_25:UC_EP0QW9` 1.5. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | `UF_CRM_11_1792008011254` | `UF_CRM_11_1792008011254` = Орсон |
| 117 | SPA 1046 Үндсэн анги (mn) | Тэнцсэн - Сонгосон | `DT1046_25:UC_N5RWDO` 1.6. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ | `UF_CRM_11_1785668237` | `UF_CRM_11_1788692381632` = ТЭНЦСЭН; `UF_CRM_11_1785668237` = Сонгосон; `STAGE_ID` = 1.5.1. ТЭНЦСЭН |
| 141 | SPA 1046 Үндсэн анги (mn) | ВИЗ ГАРААГҮЙ | `DT1046_31:FAIL` ВИЗ ТАТГАЛЗСАН | `UF_CRM_11_1792017834774` | `UF_CRM_11_1792017834774` = ВИЗ ГАРААГҮЙ |
| 133 | SPA 1046 Үндсэн анги (mn) | Төлбөр төлсөн | `DT1046_31:UC_1U747V` 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | `UF_CRM_11_1792015589588` `UF_CRM_11_1792015603677` `UF_CRM_11_1792017834774` | `UF_CRM_11_1792015603677` !empty ; `UF_CRM_11_1792015589588` !empty ; `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН |
| 169 | SPA 1046 Үндсэн анги (mn) | Виз гарсан | `DT1046_31:PREPARATION` 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР | `UF_CRM_11_1792017834774` | `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН |
| 139 | SPA 1046 Үндсэн анги (mn) | АМЖИЛТТАЙ | `DT1046_31:SUCCESS` ВИЗ ГАРСАН | `UF_CRM_11_1792016893294` `UF_CRM_11_1792015603677` `UF_CRM_11_1792017834774` `UF_CRM_11_1792016967010` | `UF_CRM_11_1792015603677` !empty ; `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН; `UF_CRM_11_1792016967010` = Үгүй; `UF_CRM_11_1792015603677` !empty ; `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН; `UF_CRM_11_1792016967010` = Тийм; `STAGE_ID` = 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ |
| 137 | SPA 1046 Үндсэн анги (mn) | Тийз захиална | `DT1046_31:UC_1U747V` 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ | `UF_CRM_11_1792016967010` `UF_CRM_11_1792016893294` `UF_CRM_11_1792015603677` `UF_CRM_11_1792017834774` | `UF_CRM_11_1792016967010` = Тийм; `UF_CRM_11_1792016893294` = Тийм; `UF_CRM_11_1792015603677` !empty ; `UF_CRM_11_1792017834774` = ВИЗ ГАРСАН |
| 135 | SPA 1046 Үндсэн анги (mn) | Материал бүрэн болсон | `DT1046_31:UC_N7DNTQ` 2.2. ВИЗ МЭДҮҮЛЭХ | `UF_CRM_11_1792016893294` | `UF_CRM_11_1792016893294` = Тийм |
| 151 | SPA 1046 Үндсэн анги (mn) | Дугаар холбогдож, төлбөр бөглөгдсөн | `DT1046_37:SUCCESS` ТӨЛСӨН | `UF_CRM_11_KR_NUMBER` `UF_CRM_11_KR_NUM_FEE` | `UF_CRM_11_KR_NUMBER` !empty ; `UF_CRM_11_KR_NUM_FEE` !empty  |
| 93 | SPA 1050 Үндсэн анги (kr) | Онлайн бүртгэл хийгдсэн | `DT1050_27:CLIENT` 2.3.1 ЯРИЛЦЛАГАД ОРОХ | `UF_CRM_13_1791991270094` | `UF_CRM_13_1791991270094` = Тийм |
| 99 | SPA 1050 Үндсэн анги (kr) | Сургуулийн хариу ТЭНЦЭЭГҮЙ | `DT1050_27:FAIL` ТЭНЦЭЭГҮЙ | `UF_CRM_13_1791991306425` | `UF_CRM_13_1791991306425` = Тэнцээгүй |
| 101 | SPA 1050 Үндсэн анги (kr) | Сонгосон сургууль | `DT1050_27:SUCCESS` СОНГОСОН СУРГУУЛЬ | `UF_CRM_13_1791996847059` | `UF_CRM_13_1791991306425` = Тэнцсэн; `UF_CRM_13_1791996847059` = Тийм |
| 109 | SPA 1050 Үндсэн анги (kr) | Ярилцлаганд орсон | `DT1050_27:UC_658QFR` 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ | `UF_CRM_13_1792002447043` | `UF_CRM_13_1792002447043` = Тийм |
| 95 | SPA 1050 Үндсэн анги (kr) | Бүрдүүлэх материал болсон | `DT1050_27:UC_LCDFHV` 2.2.1. ОНЛАЙН БҮРТГЭЛИЙН МЭДЭЭЛЭЛ | `UF_CRM_13_1791989696842` | `UF_CRM_13_1791989696842` = Бүрэн |
| 97 | SPA 1050 Үндсэн анги (kr) | Сургуулийн хариу ТЭНЦСЭН | `DT1050_27:UC_ME3XE2` 2.4.1. ТЭНЦСЭН СУРГУУЛЬ | `UF_CRM_13_1791991306425` | `UF_CRM_13_1791991306425` = Тэнцсэн |
| 103 | SPA 1050 Үндсэн анги (kr) | Сонгоогүй сургууль | `DT1050_27:UC_OW1CBD` СОНГООГҮЙ СУРГУУЛЬ | `UF_CRM_13_1791996847059` | `UF_CRM_13_1791996847059` = Үгүй; `UF_CRM_13_1791991306425` = Тэнцсэн |
| 105 | SPA 1050 Үндсэн анги (kr) | Төлбөр төлсөн | `DT1050_35:CLIENT` 3.2. ВИЗ АНГИЛАЛ ӨӨРЧЛӨХ | `UF_CRM_13_1792000384759` | `UF_CRM_13_1792000384759` = Төлсөн |
| 107 | SPA 1050 Үндсэн анги (kr) | Элсэн орсон | `DT1050_35:SUCCESS` АМЖИЛТТАЙ | `UF_CRM_13_1792000467223` | `UF_CRM_13_1792000467223` = Тийм |
| 83 | SPA 1062 СУРГАЛТЫН АНГИ | Бүртгүүлсэн сурагчийн тоо өөрчлөгдсөн | `DT1062_59:NEW` Бэлтгэл | `UF_CRM_17_1791222955` | `UF_CRM_17_1791222955` > 0 |
| 79 | SPA 1062 СУРГАЛТЫН АНГИ | Суудлын тоо дүүрсэн | `DT1062_59:PREPARATION` Дүүрсэн | `UF_CRM_17_1791222978` | `UF_CRM_17_1791222978` = 0 |
| 81 | SPA 1062 СУРГАЛТЫН АНГИ | Идэвхтэй элсэлт | `DT1062_59:UC_EX0C6B` Элсэлт явагдаж байна | `UF_CRM_17_1791222978` | `UF_CRM_17_1791222978` > 0 |

## 8. Integrations, forms, apps and roles

### Outbound webhooks in robots (masked)

| Template · stage | Robot | URL (secrets masked) | Active |
| --- | --- | --- | --- |
| 237 · `C1:PREPARATION` ШИНЭ ЧАТ | Outbound webhook | `https://eduline-forms.cyberiomn.workers.dev/issue?deal={=Document:ID}&form=seoul&key=***` | yes |
| 237 · `C1:PREPARATION` ШИНЭ ЧАТ | Outbound webhook | `https://eduline-forms.cyberiomn.workers.dev/issue?deal={=Document:ID}&form=undsen&key=***` | yes |
| 297 · `DT1038_15:NEW` 1А ИДЭВХИГҮЙ | Outbound webhook | `https://script.google.com/macros/s/***/exec?action=import&token=***&spaId={=Document:ID}` | yes |
| 301 · `DT1038_15:CLIENT` 1B ИДЭВХИГҮЙ | Outbound webhook  (Copy) | `https://script.google.com/macros/s/***/exec?action=import&token=***&spaId={=Document:ID}` | yes |
| 407 · `C9:NEW` 1.1. ШИНЭ БҮРТГЭЛ | Сөүл бүртгэлийн холбоос үүсгэх (чат) | `https://eduline-forms.cyberiomn.workers.dev/issue?deal={=Document:ID}&form=seoul&key=***` | yes |
| 413 · `C9:EXECUTING` 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ | Гэрээ баталгаажуулах холбоос үүсгэх | `https://eduline-forms.cyberiomn.workers.dev/contract/issue?deal={=Document:ID}&key=***&contract={=A14035_31387_10309_66316:DocumentUrl}` | yes |

### eduline-forms worker *(handoff + memory)*

Cloudflare Worker `https://eduline-forms.cyberiomn.workers.dev`, repo `C:\Dev\Github\eduline-forms`. It is the existing backend that writes into Bitrix, so a new app should reuse its patterns or extend it.

| Endpoint | Called by | Writes in Bitrix |
| --- | --- | --- |
| `/issue?deal=&form=seoul\|undsen\|d4&key=***` | C1 ШИНЭ ЧАТ and C9 NEW robots | Personal form link `UF_CRM_1795011715`; on submit closes C1 (`C1:WON`) and creates/updates the deal in C9/C7/C5 |
| `/contract/issue?deal=&contract=&key=***` | C9 4.1 robot after "Create document" | Confirmation link `UF_CRM_1795160647816`, contract link `UF_CRM_1795160679776`, clears the old answer; then starts workflow 727 |
| `/c/<token>` | Student, from the e-mail button | `UF_CRM_1795160621745` = Тийм (2757) or Цуцалсан (2759), date `UF_CRM_1795160668496`, timeline note; Цуцалсан moves to `C9:UC_2V8BP4` |
| `/fees?deal=&key=***` | Not wired yet | Would replace the C9 product robots with one fee table |

Also present: a Google Apps Script web app called from SPA 1038 level 1 (`action=import&token=***&spaId=`), and the staff dashboard `edulineteam` *(handoff)*, which reads field metadata from a generated JSON. If fields are renamed, that JSON needs regenerating; `portal-schema.json` here can be the source.

### CRM web forms

Form field codes are `<ENTITY>_<FIELD>`, so they show where each answer lands.

- **Сургалтын бүртгэл**: `CONTACT_LAST_NAME` Овог (кириллээр бичнэ үү), `CONTACT_NAME` Нэр (кириллээр бичнэ үү), `CONTACT_BIRTHDATE` Төрсөн өдөр, `CONTACT_HONORIFIC` Хүйс, `CONTACT_PHONE` Өөрийн утасны дугаар, `CONTACT_EMAIL` E-mail (жич: зөв бичнэ үү), `COMPANY_TITLE` Асран хамгаалагчийн утасны дугаар , `DEAL_UF_CRM_1779886465` Суралцах түвшин, `DEAL_UF_CRM_1782113193` Суралцах боломжтой салбар, `DEAL_UF_CRM_1779886547` Суралцах боломжтой хичээлийн цаг, `DEAL_UF_CRM_1781508962` Солонгос хэл сурч байсан эсэх, `DEAL_UF_CRM_1781509502` Хаана сурч байсан бэ?, `DEAL_UF_CRM_1781509526` Суралцсан хугацаа, `DEAL_UF_CRM_6A98C41D66BDC` 6+6 хөтөлбөрийн хичээллэх боломжтой салбар, `DEAL_UF_CRM_1788397256834` 6+6 хөтөлбөрийн хичээллэх цаг
- **Хэлний бэлтгэлийн бүртгэл**: `CONTACT_LAST_NAME` Овог, `CONTACT_NAME` Нэр, `CONTACT_UF_CRM_1788404690` Хүйс, `CONTACT_BIRTHDATE` Төрсөн огноо, `CONTACT_PHONE` Утас, `CONTACT_EMAIL` И-мэйл, `DEAL_UF_CRM_1785636873` Ажил эрхлэлтийн байдал, `DEAL_UF_CRM_1779886499` Мэдээллийн эх сурвалж
- **Үндсэн анги**: `CONTACT_LAST_NAME` Таны овог, `CONTACT_NAME` Таны нэр, `CONTACT_BIRTHDATE` Төрсөн огноо, `CONTACT_UF_CRM_1788404690` Хүйс, `CONTACT_PHONE` Утасны дугаар, `CONTACT_EMAIL` И-мэйл, `COMPANY_PHONE` Эцэг/эхийн утасны дугаар, `DEAL_UF_CRM_1785636873` Ажил эрхлэлтийн байдал, `DEAL_UF_CRM_1779886499` Мэдээллийн эх сурвалж, `DEAL_UF_CRM_1779949968` Д2 - Хэлний оноотой эсэх (ашиглалтаас гарах)), `DEAL_UF_CRM_1785636278` Хэлний оноо, `DEAL_UF_CRM_1785636401` Хэлний оноогүй, `DEAL_UF_CRM_1779950008` Сурч байсан KR сургалтын төв
- **Сөүл салбарын FORMS**: `CONTACT_LAST_NAME` Таны овог, `CONTACT_NAME` Таны нэр, `CONTACT_BIRTHDATE` Таны төрсөн он сар өдөр, `CONTACT_UF_CRM_1788404690` Хүйс, `CONTACT_PHONE` Утасны дугаар, `CONTACT_EMAIL` Таны E-mail, `DEAL_UF_CRM_1779951164` Анх ирэхдээ зуучлуулсан компани, `DEAL_UF_CRM_1779951046` Сурч буй хэлний бэлтгэлийн сургуулийн нэр, `DEAL_UF_CRM_1779951119` Хэлний бэлтгэлийн одоо сурч буй лэвэл, `DEAL_UF_CRM_1779950437` Хэлний оноотой эсэх (ашиглалтаас гарах), `DEAL_UF_CRM_1785636278` Хэлний оноо, `DEAL_UF_CRM_1785636401` Хэлний оноогүй
- **Contact info of September 24**: `CONTACT_NAME` First Name, `CONTACT_LAST_NAME` Last Name, `CONTACT_PHONE` Phone, `CONTACT_EMAIL` E-mail
- **Contact information with comment**: `CONTACT_NAME` Name, `CONTACT_PHONE` Phone, `DEAL_COMMENTS` Comment
- **Сургалтын төвийн шинэ формс**: `CONTACT_LAST_NAME` Суралцагчийн овог /Латинаар/, `CONTACT_NAME` Суралцагчийн нэр /Латинаар/, `CONTACT_UF_CRM_1779882720` Регистрийн дугаар, `CONTACT_UF_CRM_1788404690` Суралцагчийн хүйс, `CONTACT_EMAIL` И-мейл хаяг, `CONTACT_PHONE` Суралцагчийн утасны дугаар, `CONTACT_BIRTHDATE` Төрсөн он, сар, өдөр, `CONTACT_UF_CRM_1779882699` Суралцаж буй сургууль, `DEAL_UF_CRM_1779887818` Хувийн байдал, `COMPANY_TITLE` Асран хамгаалагчийн нэр, `COMPANY_EMAIL` Асран хамгаалагчийн мейл, `COMPANY_PHONE` Асран хамгаалагчийн дугаар

### Installed REST apps

`Mkh.1300`, `Mkh.eduline`, `alaio.bic_abcanalysis`, `alaio.bic_abcsku`, `alaio.bic_actual_time`, `alaio.bic_bizproc`, `alaio.bic_bizproc_param`, `alaio.bic_catdeal`, `alaio.bic_cohort`, `alaio.bic_deal_activity`, `alaio.bic_deals`, `alaio.bic_deals_complex`, `alaio.bic_emp_season`, `alaio.bic_flow`, `alaio.bic_lead_generation`, `alaio.bic_perkpi`, `alaio.bic_retention`, `alaio.bic_seasonsales`, `alaio.bic_smartproc`, `alaio.bic_sum_eff_crm`, `alaio.bic_taskdeadline`, `alaio.bic_taskeff_param`, `alaio.bic_telephony`, `alaio.empty_template`, `bitrix.empty_template`, `bitrix.kraytinsurancecompany_en`, `vebstudiya_redham.resthooks_wom`. Scopes are not in the export. `Mkh.eduline` and `Mkh.1300` look like local apps; check which one (if any) your backend should use. `vebstudiya_redham.resthooks_wom` is flagged in the review as unknown.

### CRM roles

The API user's role decides what REST can see. Roles in the export: 1 Хэлний бэлтгэл, 3 Supervisor, 5 Deputy supervisor, 7 Observer, 9 Administrator, 13 Employee, 15 Employee, 17 Supervisor, 19 Supervisor, 21 Deputy supervisor, 23 Deputy supervisor, 25 Administrator, 27 Administrator, 39 Сөүл салбар, 41 Сургалтын төв, 43 Үндсэн анги, 45 Forms Integration. The 24 Nov review found roles 39, 41 and 43 grant no CRM access, and role 1 can't read contacts. Full permission rows are in the export (`CRM_ROLE/`), not repeated here.

## 9. Gotchas for developers

- **List options: ID for writes, XML_ID for robot conditions.** REST writes and filters take the numeric option ID (`2757`). Robot and trigger conditions match the XML_ID (`6ee89a95…`); a condition written with the number is shown as "not set" and never fires. Both are in `enum-options.csv`. Option IDs differ between fields even when the label is the same (Тийм/Үгүй exists many times).
- **School fields are iblock element IDs, and each slot has its own list**, so "Hanyang" in slot 1 has a different ID from "Hanyang" in slot 3. "Бусад" (other) has a separate free-text name field per slot.
- **Stage names are not unique and the number in a name is not the order.** Use stage IDs; order by `sort`.
- **Writing a stage or a watched field runs automation.** E-mails go to real students, documents are generated, SPA items are created. Most stage-entry robots have no "already done" guard, so moving a record back and forward again repeats them (review finding 2). Test on a dummy deal and contact.
- **Robot delays on cloud run 10 to 20 minutes late.** Don't build app logic that expects a robot result at an exact time; poll or listen for the field change.
- **A webhook robot followed by a robot that reads the webhook's result needs a delay** (1 minute here) so the workflow reloads the deal.
- **Deals and SPA items are joined by the contact**, not by `parentId2`. SPA items point to the university record with `parentId1056`.
- **The company on a deal is the guardian/parent**, and `COMPANY_TYPE` holds the relationship (Ээж, Аав, Ах, Эгч …). Contracts print it as `{CompanyPhone}`.
- **Contract and confirmation fields are owned by eduline-forms** (`UF_CRM_1795160647816`, `…668496`, `…679776`, `…621745`, `UF_CRM_1795011715`). Don't overwrite them from another service.
- **Some phone-like fields are numbers** (e.g. contact `UF_CRM_1795502935` Солонгос утасны дугаар is `double`), which drops leading zeros and `+`. Store phones in the standard multi-field `PHONE` where you can, and send these as digits only.
- **Several fields are being retired** (labels with "ашиглалтаас гарах"). Don't build on them.
- **SPA 1068 ДОКТОРЫН category still has default stages**, and 1072 is gone. The default deal pipeline (category 0) still runs English demo robots.
- **Sensitive data**: visa and immigration history, parents' status, G1, registration and passport numbers, bank details, school login passwords and ethnicity must not reach student-facing tools. They are marked ⚠ in section 6 (keyword guess; review the list).
- **Secrets**: every export zip contains the eduline-forms `ISSUE_KEY` and the Apps Script token in plain text. Don't commit exports to a repo. Rotate the inbound webhook before giving it to a new app.
- **Never import a configuration zip** into the portal. Importing can delete deals.

## 10. Reference lists and status dictionaries

Read with `crm.status.list {filter:{ENTITY_ID:"<list>"}}`.

- **CALL_LIST** (Call statuses): `IN_WORK` Scheduled, `SUCCESS` Success, `WRONG_NUMBER` Invalid number, `STOP_CALLING` Do not call
- **COMPANY_TYPE** (Company Type): `CUSTOMER` Бусад, `UC_VFSHM0` Аав, `SUPPLIER` Ээж, `COMPETITOR` Ах, `PARTNER` Эгч, `OTHER` Өвөө, `UC_E8EEF3` Эмээ, `UC_L643PD` Найз, `UC_WB23JG` Төрөл садан
- **CONTACT_TYPE** (Contact Type): `CLIENT` Clients, `SUPPLIER` Suppliers, `PARTNER` Partners, `OTHER` Other
- **DEAL_TYPE** (Deal Type): `SALE` Лавлагаа, `COMPLEX` Гомдол, `GOODS` Санал хүсэлт
- **EMPLOYEES** (Employees): `EMPLOYEES_1` less than 50, `EMPLOYEES_2` 50 to 250, `EMPLOYEES_3` 250 to 500, `EMPLOYEES_4` over 500
- **HONORIFIC** (Salutations): `HNR_EN_1` Эр, `HNR_EN_2` Эм
- **INDUSTRY** (Industry): `IT` Information Technology, `TELECOM` Telecommunication, `MANUFACTURING` Manufacturing, `BANKING` Banking Services, `CONSULTING` Consulting, `FINANCE` Finance, `GOVERNMENT` Government, `DELIVERY` Delivery, `ENTERTAINMENT` Entertainment, `NOTPROFIT` Non-profit, `OTHER` Other
- **QUOTE_STATUS** (Estimate stages): `DRAFT` New, `SENT` Sent to client, `APPROVED` Accepted, `DECLAINED` Declined, `APOLOGY` Analyze decline
- **SMART_DOCUMENT_STAGE_13** (Document stages, entityTypeId 36): `DT36_13:DRAFT` Draft, `DT36_13:PROCESSING` Under review, `DT36_13:SENT` Sent, `DT36_13:SEMISIGNED` Partially signed, `DT36_13:SIGNED` Signed, `DT36_13:ARCHIVE` Archived, `DT36_13:NOTSIGNED` Not signed
- **SMART_INVOICE_STAGE_11** (Invoice stages, entityTypeId 31): `DT31_11:N` ТӨЛБӨР БАТАЛГААЖУУЛАХ ХҮСЭЛТ, `DT31_11:S` ҮЙЛЧЛҮҮЛЭГЧИД МЭДЭЭЛЛЭХ, `DT31_11:P` Paid, `DT31_11:D` Unpaid
- **SOURCE** (Sources): `CALL` Call, `EMAIL` E-Mail, `WEB` Website, `ADVERTISING` Advertising, `PARTNER` Existing Client, `RECOMMENDATION` By Recommendation, `TRADE_SHOW` Show/Exhibition, `WEBFORM` CRM form, `CALLBACK` Callback, `RC_GENERATOR` Sales boost, `STORE` Online Store, `3|FACEBOOK` Facebook - Eduline SEOUL - Openchannel, `3|FBINSTAGRAMDIRECT` Instagram Direct - Eduline SEOUL - Openchannel, `3|FACEBOOKCOMMENTS` Facebook: Comments - Eduline SEOUL - Openchannel, `5|FACEBOOK` Facebook - Eduline Language Center - Open channel, `OTHER` Other, `BOOKING` Booking, `REPEAT_SALE` Eduline LLC - Open channel, `1|FACEBOOK` Eduline SEOUL - Openchannel, `1|FACEBOOKCOMMENTS` Eduline Language Center - Open channel
- **STATUS** (Lead stages): `NEW` Unassigned, `IN_PROCESS` In Progress, `PROCESSED` Processed, `CONVERTED` Good Lead, `JUNK` Junk Lead

`SOURCE_ID` values like `3|FACEBOOK` are open-channel sources (`<line>|<connector>`).


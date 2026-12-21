# Pipeline robots

Bitrix24's automation robots, one file per pipeline, run by our app's robot engine (`../../../bizproc.go`).
**Generated: don't edit by hand.** Rebuild from a fresh portal export (see `AGENTS.md`, Bitrix24):

```
python3 -I docs/bitrix-architecture/tools/robots_from_export.py docs/bitrix-exports
```

File names are `<entity type>-<category>-<name>.json`: the first two numbers are the pipeline's key (the switch in
Settings → Automation), the name is from `PIPELINES` in the script. Deals are entity type 2, smart processes (SPA)
1042 and up. The Сургалт course (SPA 1038) is `../course.json`, written by hand.

## Reading a file

- `pipeline`, `entityTypeId`, `categoryId`: which pipeline. `entity`, `name`: as Bitrix24 shows them. `about`: what it is.
- `templates`: one per stage that has robots. `id` is the Bitrix24 robot template (`template_id` in
  `docs/bitrix-architecture/automation-robots.csv`), `stage`/`stageName` the stage it belongs to.
- `stays`: the stage keeps running in Bitrix24, and why. Without it, our app can run the stage once its pipeline is On.
- `tree`: the robots, in order. Each step has its Bitrix24 `title` and a `type`:
  - `seq` steps one after another; `par` parallel lines (run in order here); `if` with `branches`, each with `when`
    (groups of conditions: any group, all conditions in it; none = otherwise);
  - `set` fields; `move` to a stage; `email` (its `key` in `crm/data/emails/robots.json`); `wait` (`after` a length
    or `until` a time); `create` a new item; `todo` for staff (Bitrix24's notify, task and to-do robots);
    `responsible` person.
  - Values may hold `{=Document:FIELD}` (the record's field), `{=Document:CONTACT.NAME}` and formulas
    (`=dateadd(...)`, `=settime(...)`, `=if(...)`). List values are option ids (`enum-options.csv`).

## Pipelines


| File | Bitrix24 | What it is | Stages here |
|---|---|---|---|
| `2-0-deal-default.json` | Deal · Default pipeline | Deals, Default pipeline: unused (Bitrix24's own English demo robots). | 0 of 6 |
| `2-1-deal-customer-center.json` | Deal · CUSTOMER CENTER | Deals, C1 CUSTOMER CENTER: every inquiry starts here (Customer Center team). | 1 of 5 |
| `2-3-deal-academy.json` | Deal · СУРГАЛТ | Deals, C3 СУРГАЛТ: Сургалт (academy) course sales; won → a course item (SPA 1038). | 0 of 3 |
| `2-5-deal-d4-language.json` | Deal · ХЭЛНИЙ БЭЛТГЭЛ | Deals, C5 ХЭЛНИЙ БЭЛТГЭЛ: D4 language-course sales (D4 Mongolia team); won → SPA 1042. | 3 of 7 |
| `2-7-deal-d2-mn.json` | Deal · ҮНДСЭН АНГИ (mn) | Deals, C7 ҮНДСЭН АНГИ (mn): D2 degree sales in Mongolia (D2 Mongolia team); won → SPA 1046. | 3 of 8 |
| `2-9-deal-d2-kr.json` | Deal · ҮНДСЭН АНГИ (kr) | Deals, C9 ҮНДСЭН АНГИ (kr): D2 degree sales via Seoul (D2 Korea team); won → SPA 1050. | 5 of 8 |
| `1042-19-d4-1-school.json` | SPA 1042 Хэлний бэлтгэл · 1. СУРГУУЛЬ | SPA 1042 Хэлний бэлтгэл (D4 students), 1. СУРГУУЛЬ: school application and admission. | 11 of 15 |
| `1042-21-d4-2-visa.json` | SPA 1042 Хэлний бэлтгэл · 2. VISA | SPA 1042 Хэлний бэлтгэл, 2. VISA: visa documents and filing. | 5 of 8 |
| `1042-41-d4-3-going.json` | SPA 1042 Хэлний бэлтгэл · 3. СОЛОНГОС ЯВАХ | SPA 1042 Хэлний бэлтгэл, 3. СОЛОНГОС ЯВАХ: tickets and departure. | 3 of 5 |
| `1042-43-d4-4-in-korea.json` | SPA 1042 Хэлний бэлтгэл · 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД | SPA 1042 Хэлний бэлтгэл, 4. СОЛОНГОСТ БАЙГАА ОЮУТНУУД: students in Korea. | 3 of 3 |
| `1042-47-d4-5-phone.json` | SPA 1042 Хэлний бэлтгэл · 5. СОЛОНГОС ДУГААР | SPA 1042 Хэлний бэлтгэл, 5. СОЛОНГОС ДУГААР: Korean phone number (KT team). | 2 of 2 |
| `1046-25-d2mn-1-school.json` | SPA 1046 Үндсэн анги (mn) · 1. СУРГУУЛЬ | SPA 1046 Үндсэн анги (mn, D2 students from Mongolia), 1. СУРГУУЛЬ: applications and admission. | 11 of 13 |
| `1046-31-d2mn-2-visa.json` | SPA 1046 Үндсэн анги (mn) · 2. ВИЗ МЭДҮҮЛЭХ | SPA 1046 Үндсэн анги (mn), 2. ВИЗ МЭДҮҮЛЭХ: visa filing. | 6 of 6 |
| `1046-37-d2mn-3-phone.json` | SPA 1046 Үндсэн анги (mn) · 3. СОЛОНГОС ДУГААР | SPA 1046 Үндсэн анги (mn), 3. СОЛОНГОС ДУГААР: Korean phone number (KT team). | 1 of 1 |
| `1050-27-d2kr-2-korea.json` | SPA 1050 Үндсэн анги (kr) · 2. СОЛОНГОС | SPA 1050 Үндсэн анги (kr, D2 via Seoul), 2. СОЛОНГОС: the Seoul side of each application. | 7 of 8 |
| `1050-33-d2kr-1-mongolia.json` | SPA 1050 Үндсэн анги (kr) · 1. МОНГОЛ | SPA 1050 Үндсэн анги (kr), 1. МОНГОЛ: the Mongolia side of each application. | 1 of 2 |
| `1050-35-d2kr-3-chosen-school.json` | SPA 1050 Үндсэн анги (kr) · 3. СОНГОСОН СУРГУУЛЬ | SPA 1050 Үндсэн анги (kr), 3. СОНГОСОН СУРГУУЛЬ: the school the student chose. | 3 of 3 |
| `1062-59-academy-classes.json` | SPA 1062 СУРГАЛТЫН АНГИ · Default pipeline | SPA 1062 СУРГАЛТЫН АНГИ: academy classes and their seat counts. | 3 of 3 |
| `1080-71-refunds.json` | SPA 1080 Буцаалт, цуцлалт · Буцаалт | SPA 1080 Буцаалт, цуцлалт: refund and cancellation requests (manager and accountant to-dos). | 2 of 2 |

## Stage by stage

### `2-0-deal-default.json`

| Template | Stage | Where it runs |
|---|---|---|
| 1 | New (`NEW`) | Bitrix24: moves the deal to another pipeline; notifies the responsible person's head |
| 3 | Deal lost (`LOSE`) | Bitrix24: notifies the responsible person's head |
| 5 | Create papers (`PREPARATION`) | Bitrix24: notifies the responsible person's head |
| 7 | Invoice (`PREPAYMENT_INVOICE`) | Bitrix24: notifies the responsible person's head; plans a call |
| 9 | In progress (`EXECUTING`) | Bitrix24: notifies the responsible person's head |
| 11 | Final invoice (`FINAL_INVOICE`) | Bitrix24: plans a call |

### `2-1-deal-customer-center.json`

| Template | Stage | Where it runs |
|---|---|---|
| 235 | ШИНЭ ДУУДЛАГА (`C1:NEW`) | Our app |
| 237 | ШИНЭ ЧАТ (`C1:PREPARATION`) | Bitrix24: calls a webhook |
| 463 | KR ШИЛЖҮҮЛЭХ (`C1:UC_VYB9IX`) | Bitrix24: copies the deal |
| 635 | D4 (`C1:UC_Z57UA5`) | Bitrix24: copies the deal |
| 637 | D2 (`C1:UC_FIUPZ1`) | Bitrix24: copies the deal |

### `2-3-deal-academy.json`

| Template | Stage | Where it runs |
|---|---|---|
| 249 | ШИНЭ ЭЛСЭЛТ (`C3:NEW`) | Bitrix24: reads another item's fields |
| 255 | ГЭРЭЭ БАЙГУУЛСАН (`C3:WON`) | Bitrix24: CRM_WON_ITEMS makes its course items; changes another item; reads another item's fields |
| 555 | ТӨЛБӨР НЭХЭМЖЛЭХ (`C3:UC_OQQN2T`) | Bitrix24: CRM_CONTRACTS and CRM_INVOICES make its contract, fee rows and invoice; adds product rows; converts the deal (smart invoice); makes a Bitrix24 document |

### `2-5-deal-d4-language.json`

| Template | Stage | Where it runs |
|---|---|---|
| 261 | 4.1. ГЭРЭЭНИЙ ШАТ (`C5:PREPARATION`) | Bitrix24: CRM_CONTRACTS makes its contract and fee rows; adds product rows; makes a Bitrix24 document; removes product rows |
| 263 | 4.2. ҮЙЛЧИЛГЭЭНИЙ ХУРААМЖ НЭХЭМЖЛЭХ (`C5:PREPAYMENT_INVOICE`) | Bitrix24: CRM_INVOICES makes its invoice; converts the deal (smart invoice) |
| 265 | БАТАЛГААЖСАН (`C5:WON`) | Bitrix24: CRM_WON_ITEMS makes its course item |
| 267 | ДАРАА БҮРТГЭХ БОЛОМЖТОЙ (`C5:LOSE`) | Our app |
| 327 | 3. БҮРТГЭХ БОЛОМЖТОЙ (`C5:UC_ACIQ3T`) | Our app |
| 495 | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ АВАХ (`C5:UC_8O3XVR`) | Our app |
| 595 | ҮНДСЭН АНГИД ШИЛЖҮҮЛЭХ (`C5:UC_EZBU1X`) | Bitrix24: copies the deal; sets observers |

### `2-7-deal-d2-mn.json`

| Template | Stage | Where it runs |
|---|---|---|
| 345 | 1.1 ШИНЭ БҮРТГЭЛ (`C7:NEW`) | Bitrix24: moves the deal to another pipeline |
| 347 | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ (`C7:PREPARATION`) | Our app |
| 349 | 4.1 ГЭРЭЭ БАЙГУУЛАХ (`C7:PREPAYMENT_INVOICE`) | Bitrix24: CRM_CONTRACTS makes its contract and fee rows; adds product rows; makes a Bitrix24 document; removes product rows |
| 351 | 4.2 ХУРААМЖ ТӨЛӨХ (`C7:EXECUTING`) | Bitrix24: CRM_INVOICES makes its invoice; converts the deal (smart invoice) |
| 355 | БАТАЛГААЖСАН (`C7:WON`) | Bitrix24: CRM_WON_ITEMS makes its school items |
| 357 | ХЭЛНИЙ БЭЛТГЭЛД ШИЛЖҮҮЛЭХ (`C7:LOSE`) | Bitrix24: copies the deal; sets observers |
| 557 | 3. БҮРТГЭХ БОЛОМЖТОЙ (`C7:UC_5TDJ46`) | Our app |
| 587 | 1.2 EDULINE- СУРАГЧ (`C7:UC_CRYD6T`) | Our app |

### `2-9-deal-d2-kr.json`

| Template | Stage | Where it runs |
|---|---|---|
| 407 | 1.1. ШИНЭ БҮРТГЭЛ (`C9:NEW`) | Bitrix24: calls a webhook |
| 409 | 2. ЗӨВЛӨГӨӨ МЭДЭЭЛЭЛ ӨГӨХ (`C9:PREPARATION`) | Our app |
| 411 | 4.2. ХУРААМЖ ТӨЛӨХ (`C9:PREPAYMENT_INVOICE`) | Our app |
| 413 | 4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ (`C9:EXECUTING`) | Bitrix24: CRM_CONTRACTS makes its contract, fee rows and confirmation link; adds product rows; an e-mail not in crm/data/emails/robots.json (deal-413-0); calls a webhook; makes a Bitrix24 document; removes product rows |
| 415 | БАТАЛГААЖСАН (`C9:WON`) | Bitrix24: CRM_WON_ITEMS makes its school items |
| 417 | ЭРГЭН ХОЛБОГДОХ (`C9:LOSE`) | Our app |
| 597 | 1.2. ЭДҮЛАЙН ХЭЛНИЙ БЭЛТГЭЛИЙН ОЮУТНУУД (`C9:UC_GUHVWY`) | Our app |
| 603 | 3. БҮРТГЭХ БОЛОМЖТОЙ (`C9:UC_2V8BP4`) | Our app |

### `1042-19-d4-1-school.json`

| Template | Stage | Where it runs |
|---|---|---|
| 361 | 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТАН (`DT1042_19:NEW`) | Our app |
| 363 | 1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ (`DT1042_19:PREPARATION`) | Our app |
| 365 | 1.3. ЯРИЛЦЛАГАД ОРОХ (`DT1042_19:CLIENT`) | Our app |
| 367 | 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ (`DT1042_19:UC_0CK6X6`) | Our app |
| 369 | 1.8. ТҮВШИН ТОГТООХ ШАЛГАЛТ (`DT1042_19:UC_0NQF10`) | Our app |
| 371 | 1.5. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ (`DT1042_19:UC_SA20MK`) | Our app |
| 373 | 1.9. ДОТУУР БАЙРНЫ ТӨЛБӨР (`DT1042_19:UC_C8L9ZE`) | Our app |
| 375 | АМЖИЛТТАЙ (`DT1042_19:SUCCESS`) | Bitrix24: copies the item |
| 493 | 1.4. СУРГУУЛИЙН ХАРИУ (`DT1042_19:UC_T9JOE9`) | Our app |
| 497 | ТЭНЦЭЭГҮЙ (`DT1042_19:UC_NNSZ2P`) | Our app |
| 529 | 1.6.2 САЙН ЦАХИМ - ҮЛ ХӨДЛӨХ (`DT1042_19:UC_IVPHZN`) | Bitrix24: makes a Bitrix24 document |
| 591 | 1.4.1 ТЭНЦСЭН (`DT1042_19:UC_4C7R12`) | Our app |
| 593 | 1.1 МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1042_19:UC_RSS1BZ`) | Bitrix24: reads another item's fields |
| 643 | ХУГАЦАА ЗАСВАРЛАХ (`DT1042_19:UC_ZEAZOL`) | Bitrix24: reads another item's fields |
| 645 | 1.6.1 ҮЛ ХӨДЛӨХ ХҮЛЭЭГДЭЖ БАЙГАА (`DT1042_19:UC_JJ0W19`) | Our app |

### `1042-21-d4-2-visa.json`

| Template | Stage | Where it runs |
|---|---|---|
| 477 | 2.1. ВИЗИЙН МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1042_21:NEW`) | Our app |
| 479 | 2.3. ЗУУЧЛАЛЫН ХӨЛС (`DT1042_21:PREPARATION`) | Bitrix24: CRM_INVOICES makes its invoice; adds product rows; removes product rows |
| 481 | 2.2.1. ЦАХИМ БУС - ҮЛ ХӨДЛӨХ (`DT1042_21:CLIENT`) | Bitrix24: makes a Bitrix24 document |
| 483 | 2.4. ВИЗ МЭДҮҮЛЭХ (`DT1042_21:UC_DKSYXZ`) | Our app |
| 485 | ВИЗ ГАРСАН (`DT1042_21:SUCCESS`) | Bitrix24: copies the item |
| 487 | ВИЗ ГАРААГҮЙ (`DT1042_21:FAIL`) | Our app |
| 511 | 2.5. ОНГОЦНЫ ТИЙЗ ЗАХИАЛГА (`DT1042_21:UC_PPYECO`) | Our app |
| 647 | 2.2. ҮЛ ХӨДЛӨХ ГЭРЭЭ ХҮЛЭЭГДЭЖ БАЙГАА (`DT1042_21:UC_41LF8J`) | Our app |

### `1042-41-d4-3-going.json`

| Template | Stage | Where it runs |
|---|---|---|
| 515 | Солонгос явсан (`DT1042_41:SUCCESS`) | Bitrix24: copies the item |
| 531 | 3.1. НИСЛЭГИЙН ӨДӨР (`DT1042_41:PREPARATION`) | Our app |
| 533 | 3.2.2. СИМ КАРТ ХОЛБОХ (`DT1042_41:CLIENT`) | Bitrix24: copies the item |
| 535 | 3.3. ТОСОХ ҮЙЛЧИЛГЭЭНД ХАМРАГДАХ (`DT1042_41:NEW`) | Our app |
| 649 | 3.2.1 ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ (`DT1042_41:UC_605N4R`) | Our app |

### `1042-43-d4-4-in-korea.json`

| Template | Stage | Where it runs |
|---|---|---|
| 517 | 1-р улирал (`DT1042_43:NEW`) | Our app |
| 519 | Анхаарах шаардлагатай (`DT1042_43:UC_95DQXS`) | Our app |
| 539 | 2-р улирал (`DT1042_43:UC_B2PLD6`) | Our app |

### `1042-47-d4-5-phone.json`

| Template | Stage | Where it runs |
|---|---|---|
| 703 | 5.1. ШИНЭ ДУГААР (`DT1042_47:NEW`) | Our app |
| 705 | ТӨЛСӨН (`DT1042_47:SUCCESS`) | Our app |

### `1046-25-d2mn-1-school.json`

| Template | Stage | Where it runs |
|---|---|---|
| 379 | 1.0. ГЭРЭЭ БАЙГУУЛСАН ОЮУТНУУД (`DT1046_25:NEW`) | Our app |
| 381 | 1.2.1 ОНЛАЙН БҮРТГЭЛ МЭДЭЭЛЭЛ (`DT1046_25:PREPARATION`) | Our app |
| 383 | 1.4. ЯРИЛЦЛАГАД ОРОХ (`DT1046_25:CLIENT`) | Our app |
| 385 | СОНГОСОН СУРГУУЛЬ (`DT1046_25:SUCCESS`) | Bitrix24: copies the item |
| 387 | АМЖИЛТГҮЙ (`DT1046_25:FAIL`) | Our app |
| 443 | 1.7. ДОТУУР БАЙРНЫ БҮРТГЭЛ (`DT1046_25:UC_3V444Z`) | Our app |
| 447 | 1.5. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ (`DT1046_25:UC_EP0QW9`) | Our app |
| 449 | 1.6. СУРГАЛТЫН ТӨЛБӨР ТӨЛӨХ (`DT1046_25:UC_N5RWDO`) | Our app |
| 489 | 1.3. ШУУДАНД ИЛГЭЭСЭН (`DT1046_25:UC_D3WEKG`) | Bitrix24: makes a Bitrix24 document |
| 589 | 1.2.2. ОНЛАЙН БҮРТГЭЛ (`DT1046_25:UC_67QD00`) | Our app |
| 665 | 1.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1046_25:UC_DGBEVJ`) | Our app |
| 675 | 1.5.1. ТЭНЦСЭН (`DT1046_25:UC_1NFBPZ`) | Our app |
| 677 | 1.6.1. SOONGSIL ҮЛ ХӨДЛӨХ (`DT1046_25:UC_BKCXGD`) | Our app |

### `1046-31-d2mn-2-visa.json`

| Template | Stage | Where it runs |
|---|---|---|
| 465 | 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1046_31:NEW`) | Our app |
| 467 | 2.3. ВИЗ ГАРСАН: ЗУУЧЛАЛЫН ТӨЛБӨР (`DT1046_31:PREPARATION`) | Our app |
| 469 | 2.2. ВИЗ МЭДҮҮЛЭХ (`DT1046_31:UC_N7DNTQ`) | Our app |
| 471 | 2.4. ТИКЕТ, ХИЛЭЭР ГАРАХ ЗӨВЛӨГӨӨ (`DT1046_31:UC_1U747V`) | Our app |
| 473 | ВИЗ ГАРСАН (`DT1046_31:SUCCESS`) | Our app |
| 475 | ВИЗ ТАТГАЛЗСАН (`DT1046_31:FAIL`) | Our app |

### `1046-37-d2mn-3-phone.json`

| Template | Stage | Where it runs |
|---|---|---|
| 717 | ШИНЭ ДУГААР (`DT1046_37:NEW`) | Our app |

### `1050-27-d2kr-2-korea.json`

| Template | Stage | Where it runs |
|---|---|---|
| 419 | 2.1. МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1050_27:NEW`) | Our app |
| 421 | 2.2.2. ONLINE БҮРТГЭЛ (`DT1050_27:PREPARATION`) | Our app |
| 423 | 2.3.1 ЯРИЛЦЛАГАД ОРОХ (`DT1050_27:CLIENT`) | Our app |
| 437 | СОНГОСОН СУРГУУЛЬ (`DT1050_27:SUCCESS`) | Bitrix24: copies the item |
| 439 | ТЭНЦЭЭГҮЙ (`DT1050_27:FAIL`) | Our app |
| 601 | 2.2.1. ОНЛАЙН БҮРТГЭЛИЙН МЭДЭЭЛЭЛ (`DT1050_27:UC_LCDFHV`) | Our app |
| 623 | 2.4.1. ТЭНЦСЭН СУРГУУЛЬ (`DT1050_27:UC_ME3XE2`) | Our app |
| 671 | 2.4. СУРГУУЛИЙН ХАРИУ ХҮЛЭЭХ (`DT1050_27:UC_658QFR`) | Our app |

### `1050-33-d2kr-1-mongolia.json`

| Template | Stage | Where it runs |
|---|---|---|
| 453 | МАТЕРИАЛ ИЛГЭЭСЭН (`DT1050_33:SUCCESS`) | Bitrix24: changes another item |
| 605 | МАТЕРИАЛ БҮРДҮҮЛЭЛТ (`DT1050_33:NEW`) | Our app |

### `1050-35-d2kr-3-chosen-school.json`

| Template | Stage | Where it runs |
|---|---|---|
| 613 | 3.1. ТӨЛБӨР ТӨЛӨХ (`DT1050_35:NEW`) | Our app |
| 617 | 3.2. ВИЗ АНГИЛАЛ ӨӨРЧЛӨХ (`DT1050_35:CLIENT`) | Our app |
| 619 | АМЖИЛТТАЙ (`DT1050_35:SUCCESS`) | Our app |

### `1062-59-academy-classes.json`

| Template | Stage | Where it runs |
|---|---|---|
| 653 | Бэлтгэл (`DT1062_59:NEW`) | Our app |
| 655 | Дүүрсэн (`DT1062_59:PREPARATION`) | Our app |
| 663 | Элсэлт явагдаж байна (`DT1062_59:UC_EX0C6B`) | Our app |

### `1080-71-refunds.json`

| Template | Stage | Where it runs |
|---|---|---|
| 733 | 3. Менежер батлах (`DT1080_71:CLIENT`) | Our app |
| 735 | 4. Нягтлан буцаах (`DT1080_71:UC_ACCOUNT`) | Our app |

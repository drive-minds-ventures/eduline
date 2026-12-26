# User flows: what staff do, what the student sees

Written 2026-12-21 by driving every stage after the contract on the demo portal (`eduline-verify walk`, below) and
reading the portal export for the robots. The demo portal has made-up students and only the robots that make or move
records; e-mails and the live portal's timers were read, not run.

**The one rule.** Staff move the student in Bitrix24 or the dashboard. The app only shows it. A student never moves a
stage: they fill in, upload and sign, and staff act on it.

## 1. Before the contract

The student's five steps follow **what the student did in the app**, not the deal's stage. The two meet at step 5.

| Step in the app | The student does | Staff do | Deal stage (D4 · D2 Монгол · D2 Солонгос) |
|---|---|---|---|
| 1 Бүртгэл | Signs up, consents, picks a programme | Nothing yet: "Зөвлөхтэй холбогдох" shows until someone picks the deal up. If only the phone matches a student we have, staff say whether it is them first (below) | 1.1 |
| 2 Сургууль сонгох | Chooses schools | Move to "2. Зөвлөгөө": the consultant's name appears | 2 |
| 3 Мэдээлэл | Fills the form, uploads papers | Read the form, tick papers as received | 2 → 3 |
| 4 Зөвлөгөө | Visa papers, books a meeting | Meet, decide the schools with the student | 3 |
| 5 Гэрээ | Reads and signs; under 18, a parent signs too | Move to **4.1**: this opens the contract in the app | 4.1 |
| After | Transfers the fee to the company account the app shows, with the contract number and name as the description (D2 Солонгос: the KRW account), then presses «Төлбөр төлсөн»: the fee shows as «Төлсөн гэсэн» to accounting, no stage moves | 4.2 fee: accounting or a manager (never for their own student) checks the transfer, then **БАТАЛГААЖСАН** (WON): the school records are made and the app switches to section 2 | 4.2 → WON |

Сургалт differs: placement test → class → contract and payment → lessons, run in the dashboard's `Сургалт` section.

To confirm a contract the dashboard asks staff for: D4 term, year, consultant, fee type, advice date · D2 Монгол
programme, first school's major and language, fee type, past visa, parents' stay · D2 Солонгос contract type ·
Сургалт class start date.

**When a stage is replaced in Bitrix24.** The app goes by stage IDs, so a new stage in place of "2. Зөвлөгөө" or "4.1" is
unknown to it. An admin picks the new one in the dashboard, Тохиргоо → Шат: from then on it sends
the same push, opens the contract there and asks staff for the contract's details. Until then the app goes by the usual stage if it
still exists. If the contract one doesn't, nobody can sign, and Тохиргоо → Шат shows a warning. A
renamed stage needs nothing. Making the contract file, its e-mails, the invoice and the fee step still go by the stage IDs
in the code: replacing 4.1 or 4.2 needs a developer too.

### The customer centre: before anyone has a consultant

People who wrote on Facebook, called or walked in wait in CUSTOMER CENTER (`C1`) and show on **Харилцагч**, as two lists.
Nothing here reaches the student's app until the deal is in a team's pipeline.

| List | Who comes in | Goes to |
|---|---|---|
| Монгол | "Eduline LLC", "Eduline Language Center", phone calls, walk-ins, and any channel nobody has set | D2 Монгол, D4, Сургалт |
| Сөүл | "Eduline SEOUL", and callers registered by hand | D2 Солонгос |

Once a page is connected (`docs/FACEBOOK_INSTAGRAM.md`), people who write to it on Facebook or Instagram come to the list
from the page itself, not through Bitrix24, and staff answer in the dashboard. They have no deal in C1: a consultation makes
the contact and deal in the team's pipeline, and the chat goes to that consultant, who goes on answering. If the phone is
already a student's with a programme under way, the chat goes to that student's consultant and no deal is made. When every
programme of theirs has ended without success, their next message brings them back to the centre with the same card.

1. Someone presses «Би авъя» (ours only: `app.customer_intakes`; no stage moves).
2. They note the service or level, the goal and a note. The words go to the deal's comment.
3. «Зөвлөгөө авна»: team and consultant. The deal moves to the C1 transfer stage and is copied to the team's pipeline with
   that consultant. Сургалт has no transfer stage in C1, so its deal is made directly and the C1 deal is closed as won.
   «Зөвхөн асуулт байсан»: closed with a reason, as won or lost.

Over 60 office minutes without an answer turns red. After 7 quiet days a chat moves to «Хуучин чат»; its stage in Bitrix24
stays. ХҮЛЭЭЛГЭ and ТОДРУУЛГА have no working robots and nobody has to use them; deals in them show with the stage's name.

**Харилцагч** is on the menu of the Customer Center and of the D2 Korea manager, who works Seoul's list. Which other team
sees it, everyone or managers only, is ticked in Тохиргоо → Дүрэм → Эрх → «Аль баг аль цэсийг харах» (admins and
directors). The same table places KT (only the KT workspace), parcels, arrivals, university lists, files and training.

### Who the app links to a card

- A new account is linked to the card with the same **e-mail**, because the student proved it with a code. With no such
  card, a new contact and deal are made.
- A card that only has the same **phone** (or an e-mail from an old app build, which asks for no code) isn't linked:
  anyone can type a number. The deal's consultant gets a to-do, and the card's App section and Апп → Хэрэглэгчид ask
  «Энэ нэг хүн мөн үү?». "Мөн" links it, "Өөр хүн" makes a new card. Until then the student uses the app as someone
  without a card, and Home says their details are being checked.
- **Birth date:** a student can correct theirs, except from under 18 to 18 or older. Staff do that in Апп → Хэрэглэгчид.

### What the contract stage needs

A deal can't enter its contract stage in the dashboard, or skip past it, until all of these are filled in. Deals already
there aren't stopped. Moves made in Bitrix24 itself aren't checked.

A **manager** can go past this check, and any other the dashboard makes: it says what is missing and asks for a reason,
which the card's history keeps with their name. For a contract signed on paper, the Seoul contract step has
«Цаасан гэрээтэй, үргэлжлүүлэх», which records it and goes on to the fee. Neither changes a signed PDF, a confirmed
payment or approved payroll.

| | D2 Seoul (C9) | D2 Mongolia (C7) | D4 (C5) | Academy (C3) |
|---|---|---|---|---|
| Surname, first name, phone | ✓ | ✓ | ✓ | ✓ |
| E-mail | ✓ | ✓ | ✓ | |
| Facebook | asked, may be left empty | ✓ | ✓ | |
| Register number | | ✓ | ✓ | ✓ |
| Passport number | ✓ | | | |
| Address | | ✓ | ✓ | |
| Second phone | | ✓ | ✓ | ✓ |
| Parents | | two phones, Facebook | two phones, Facebook | one phone (emergency) |
| Visa history (3 questions), language centre | | ✓ | ✓ | |
| School, intake year and season, contract type (staff) | ✓ | ✓ | ✓ | |
| Class type and class, level, schedule, branch, teacher, start date (staff) | | | | ✓ |

- **The student** fills in `Гэрээний мэдээлэл` in `Материал ба анкет`; it is under `Одоо хэрэгтэй` while the contract is
  their next stage. Nothing reaches the contract until a consultant approves it. A form the student never sent goes away
  once the contract is made (Сургалт: signed); one they sent stays readable.
  What they already wrote in another form (register number, parents' phones, address, passport number) is filled in for
  them, in both directions. The consultant gets a to-do when a form arrives.
- **Staff** fill in what is missing on the stage card, or press `Сурагчаас асуух` there. The card shows each value as the
  contract will print it. `Засах` corrects one, and the corrected phone or e-mail is what the contract prints. The
  register and passport numbers aren't shown on the card, only in the student's form (`Сурагчийн хариуг харах`), which
  staff can send back until the contract is made.
- The contract also waits, with everything filled in, while:

  | Why | Who clears it |
  |---|---|
  | The student's school choices aren't answered yet | Consultant, on the same card |
  | The student's contract form isn't checked, or was sent back and hasn't returned | Consultant, or the student |
  | The contract form and the admission form have different register or passport numbers | Consultant |
  | A parent stays illegally in Korea now, or asked for G-1 (D2 Mongolia, D4) | Nobody: such a student is never registered. A wrong answer can be corrected |
  | Another visa answer is a risk: a refused visa, or an illegal stay that has ended (D2 Mongolia, D4) | A manager, with a written reason (kept in the change log) |

- The lists: `backend/internal/modules/crm/contract_stops.go` (what stops it), `contract_info.go` (student and parents) and `CONTRACT_FIELDS` in
  `apps/admin/shared/portal.ts` (the deal's own fields, besides Bitrix24's required ones).

### When the contract is signed in the app

- **Who hears:** the person responsible for the deal gets a to-do on their dashboard home page, and a pop-up within about
  30 seconds while the dashboard is open (a desktop notification when they are looking at something else and have alerts
  on). If nobody is responsible, or that person has no active dashboard account, the managers of that deal's team get
  it; without any, the admins. One of them doing it is enough. A student's form tells staff the same way.
- **When:** as the student signs. Under 18, once the parent has signed too; until then the card says it waits for them.
- **Until:** the deal leaves the contract stage, someone ticks it off, or the signature is voided.
- The deal's card shows that it was signed, when, and what comes next. `Гэрээ нээх` opens the signed PDF there, at this
  stage and every later one. A line warns staff when the name the student typed isn't the one on the contract (the app
  warns the student before they sign, and lets them).
- **D2 Seoul (C9):** the signature is the confirmation. Once everyone has signed, the app sets
  `Гэрээ баталгаажсан эсэх` = Тийм and its time, and trigger 149 moves the deal to 4.2. The link in the e-mail stays for
  students who don't use the app; either one is enough. For a contract signed in the app before this rule, staff press
  `Баталгаажсан гэж тэмдэглэх` on the card. Code: `backend/internal/modules/crm/confirm_signed.go`.
- **Signed is valid** (Cyberio, 25 Dec 2026): once everyone has signed, the app says `Баталгаажсан`, paid or not. Under 18, D2 Монгол and D4 contracts want the payment from the
  parent's account, and the app says so.
- **A class contract (Сургалт)** is made by the app from the class, not from a deal: the company's own text (template 63)
  word for word, with the class's monthly fee (or the student's own training deal's price) less the deal's discount, and
  "-" where we know nothing (the school year). Before signing, the app asks for the
  register number and a parent's phone unless the student, staff, the admission form or a parent's invitation already
  gave them; what the student types also reaches the consultant as `Гэрээний мэдээлэл`. An
  app that can't ask (1.4 and older) shows the same text with a dotted line where a detail is missing. A class with no price
  has nothing to sign yet: enter its monthly fee. Its number is
  `СТ-` and the place in class. Code: `backend/internal/modules/contracts/training.go`, `crm/training_details.go`.
- Training centre contracts don't make a to-do: their own page lists them. Code: `backend/internal/modules/crm/staff_todos.go`.

### What staff hear of a student's actions in the app

The same people as for a signed contract hear of it (a meeting: whoever's calendar it is in). The **bell** in the
dashboard's top bar lists what their students did, with a count of what is new and a pop-up for each new line. What
needs an answer is also a to-do on the home page.

| The student | Bell | To-do | The to-do goes away when |
|---|---|---|---|
| Chooses, removes or reorders universities | Yes, from what to what | Names what waits for an answer | All are approved or declined |
| Sends papers | One line for papers within 30 minutes of each other | One for all of them | All are accepted or taken back |
| Books a meeting | Yes | Yes | It is moved, cancelled or over |
| Cancels a meeting | Yes | Yes | The time has passed |
| Sends a form | Yes | Yes | It is approved or sent back |
| Signs the contract | Yes | Yes | See above |
| Writes in the chat | One line per chat until it is read | No | |

- The bell's tabs: Бүгд, Сургууль (universities), Баримт (papers, forms, signed contracts), Уулзалт, Чат, each with how many are new.
- Anyone can also tick a to-do off. Opening the bell marks all its lines read, whatever the tab.
- The card's "Тэмдэглэл, түүх" shows the student's actions between staff's notes and changes, papers taken back too.
  It starts from the day this was released: earlier actions weren't recorded.
- Not in the bell: tuition receipts (Finance), level tests and KT requests (their own menu counts).
- Code: `backend/internal/modules/crm/activity.go`, `apps/admin/web/activity.ts`.

## 2. After the contract

One card per school. "Whose turn" is what the tag on the card says. 📄 = the record has a document list, 📅 = staff
have a date field the student sees.

### Хэлний бэлтгэл (1042)

| Staff stage | Student sees | Whose turn | |
|---|---|---|---|
| 1.0 Гэрээ байгуулсан | Бүртгэл эхэлсэн | Eduline | |
| 1.1 Материал | Бичиг баримт бүрдүүлэх | Student | 📅 no 📄, gap 2 |
| 1.2 Online бүртгэл | Сургуульд онлайн бүртгүүлж байна | Eduline | 📅 |
| 1.3 Ярилцлага | Ярилцлагад орох | Student | 📅 |
| 1.4 Хариу | Сургуулийн хариу хүлээж байна | School | |
| 1.4.1 Тэнцсэн | Сургуульд тэнцлээ 🎉 | Eduline | |
| 1.5 Сургалтын төлбөр | Сургалтын төлбөр төлөх | Student | 📅 📄 receipt |
| 1.6.1 → 1.6.2 → 1.7 | Дотуур байрны бүртгэлд бэлдэж байна → Дотуур байранд бүртгүүлж байна | Eduline | property, on paper |
| 1.8 Түвшин | Түвшин тогтоох шалгалт өгөх | Student | 📅 |
| 1.9 Байрны төлбөр | Дотуур байрны төлбөр төлөх | Student | 📅 📄 receipt |
| Амжилттай → **2.1** (robot) | Визийн бичиг баримт бүрдүүлэх | Student | 📄 10 |
| 2.2 → 2.2.1 | Визийн материал бэлтгэж байна | Eduline | property, on paper |
| 2.3 Зуучлалын хөлс | Зуучлалын хөлс төлөх (while the fee type is empty, or it is free or paid: Зуучлалын төлбөрийн төлөв шалгаж байна, Eduline) | Student | 📄 receipt |
| 2.4 Виз мэдүүлэх | Виз мэдүүлсэн, хариу хүлээж байна | Embassy | |
| 2.5 Тийз (the visa is granted by then) | Виз гарлаа, онгоцны тийз захиалж байна | Eduline | |
| Виз гарсан → **3.1** (robot) | Нислэгийн өдөр товлогдлоо | Eduline | 📅 |
| 3.2.1 → 3.2.2 → 3.3 | Хилээр гарах зөвлөгөө → сим карт → тосох | Student → Eduline | 📅 |
| Солонгос явсан → **4** (robot) | 1-р … 8-р улирал | Eduline | attendance per term, and a degree after any term: see below |
| 5 Солонгос дугаар | a card on Нүүр while the number's fee is not paid, without an amount: the fee is known only once it is paid | | |

### Үндсэн анги · Монголоос (1046)

| Staff stage | Student sees | Whose turn | |
|---|---|---|---|
| 1.0 → 1.1 | Бүртгэл эхэлсэн → Бичиг баримт бүрдүүлэх | Eduline → Student | no 📄, gap 2 |
| 1.2.1 → 1.2.2 | Онлайн бүртгэлийн мэдээлэл өгөх → бүртгүүлж байна | Student → Eduline | |
| 1.3 Шуудан | Материал шуудангаар илгээсэн | School | 📅 |
| 1.4 Ярилцлага | Ярилцлагад орох | Student | 📅 |
| 1.5 → 1.5.1 | Хариу хүлээж байна → Сургуульд тэнцлээ 🎉 | School → Eduline | |
| 1.6 Төлбөр | Сургалтын төлбөр төлөх | Student | 📄 receipt |
| 1.6.1 Soongsil үл хөдлөх | Дотуур байрны бүртгэлд бэлдэж байна | Eduline | property, on paper |
| 1.7 Байр | Дотуур байранд бүртгүүлж байна | Eduline | |
| Сонгосон сургууль → **2.1** (robot) | Визийн бичиг баримт бүрдүүлэх | Student | 📄 10 |
| 2.2 | Виз мэдүүлсэн, хариу хүлээж байна | Embassy | |
| 2.3 | Виз гарлаа: зуучлалын төлбөр төлөх (the same rule as D4 2.3) | Student | 📄 receipt |
| 2.4 → Виз гарсан | Онгоцны тийз, зөвлөгөө → Виз гарлаа 🎉 | Eduline | journey ends, gap 7 |

### Үндсэн анги · Солонгосоос (1050)

Two records per school run side by side: "1. МОНГОЛ" (papers from Mongolia, 📄 1) and "2. СОЛОНГОС" (the application,
📄 12). The card shows both, each with its own step and turn. Builds up to 1.4 show one: the one the student must act
on, else the application. The school's answer, yes or no, always wins.

| Staff stage | Student sees | Whose turn | |
|---|---|---|---|
| 2.1 → 2.2.1 → 2.2.2 | Бичиг баримт → онлайн бүртгэлийн мэдээлэл → бүртгүүлж байна | Student → Eduline | 📄 |
| 2.3.1 / 2.3.2 | Ярилцлагад орох / Шалгалт өгөх | Student | 📅 |
| 2.4 → 2.4.1 | Хариу хүлээж байна → Сургуульд тэнцлээ 🎉 | School → Eduline | |
| Сонгосон сургууль → **3.1** (robot) | Сургалтын төлбөр төлөх | Student | 📄 receipt |
| 3.2 → Амжилттай | Визийн ангилал өөрчилж байна → Элсэлт баталгаажлаа 🎉 | Immigration | |

### Сургалт (1038)

Levels 1–6, each A → B → exam; a passed level moves to the next one by robot. **None of it reaches the student.** The
dashboard's classes own a training student's level (Bel, 25 Dec 2026): the app and the parent's view show the class, and the
pushes come from what staff do on the class page (`backend/internal/modules/training/notify.go`):

| Staff, on the class page | The student is told |
|---|---|
| Mark the last chapter before the "… шалгалт" step done | Only the level exam is left (once per class) |
| Mark the exam passed | Level finished, and which level's class to choose next |
| Mark the exam failed | The result, and to choose a class to repeat the level |

**Paying for each class** (owner, 25 Dec 2026; `training/periods.go`, `finance/class_invoice.go`). A class is 28 days (or
one month) and is paid before it starts, at the latest on its first day. Every active student has one row per class length:

| When | What happens | The student sees |
|---|---|---|
| 21 days after the class started | The next class's payment is recorded, with an invoice where QPay can make one | "Pay for the next class" and the day it is due |
| The due day passes unpaid | Staff see them as `Зогссон` on the class's `Төлбөр` tab and the training home; the enrollment is `paused` | Their class is paused |
| A teacher presses `Төлсөн`, or the payment comes in | The student is back in the class | The class again |
| A teacher presses `Үргэлжлүүлэх` with a reason | Back in the class, still unpaid | The class again |
| A teacher presses `Ангиас гаргах` | Leaves the class | No class |

Lengths and days are settings (`times.academy_*`). A class with no start date has no payments. Students already in a class
when this was added were not stopped for the class they were in.

### Refunds (1080)

The amount comes from the contract's clause (`crm/refund_rules.go`, setting `refunds.rules`): staff open the refund, say what
happened and answer only what that clause needs (paid, dates, work already done, hours taught). The card shows the working
line by line; another amount needs a reason. Saving writes `Буцаах дүн` and its currency to the record and moves nothing.
Stage 3 is approved by Seoul's approver for the Seoul service fee and by Mongolia's for everything else
(`refunds.approvers`); each one's lists show only their own side, unless Seoul's is marked away (`refunds.seoul_away`). A
consultant may approve their own student's refund. The accountant of that side pays it at stage 4.

### What staff keep beside the stages

None of this reaches the student's app; consultants tell their students. Kept in our database
(`backend/internal/modules/crm/journey*.go`, `student_services.go`, `pickups.go`, `translations.go`, `paper_batches.go`).

| What | Who does it | Where |
|---|---|---|
| D2 Монгол 1.1 papers, 1.2 online application, scans | Consultant. The documents team reads these cards, and keeps translation and shipping | The card |
| Translation: Ирж уулзсан → Материал хүлээж байна → Орчуулж байна → Бэлэн болсон → Солонгос явуулсан | Documents team | Their home page and the sheet's translation tab: one value (`OWN_TR_STATUS`, `OWN_TRANSLATE`) |
| Parcel to Seoul → `Ирсэн` → each university's papers `Сургууль руу илгээсэн` | Documents or D2 Монгол sends, D2 Солонгос receives and sends on | `Илгээмж` |
| Scholarship %, essay, embassy form, notary, extra papers | Consultant | The card, `Энэ шатанд`: only what the stage needs, the rest folded |
| University application fee | Consultant records it and attaches the receipt → accounting confirms (₩ Seoul, ₮ Mongolia) → the director marks it paid to the university | The card, then the home pages. To verify with the director |
| Visa through Seoul (D2 Монгол): a contract of its own, ₩100,000 up front | Consultant records, Seoul's accountant confirms | The same. To verify with the director |
| Online course, flight, airport pickup, tuition refund | Consultant | The card, `Нэмэлт үйлчилгээ`. Never counted as contract fees |
| Whether a car goes, and the driver | Foreign relations, managers, directors | `Тосолт`: landings close together are one group. Free for D4 to Seoul and Gyeonggi |
| D4 terms 1 to 8: attendance, passed or not, grade | Consultant | The card, `Улирал, ирц` |
| D4 to a degree, after any term | Consultant, when the student decides | `Их сургууль руу шилжих` on the card makes the D2 Солонгос deal. Nothing makes it by itself: robot 539 must be off in Bitrix24 |
| "Contact again" before the contract | Consultant of any of the three teams | `Одоохондоо болохгүй, дараа холбогдох`; back on the home page on the day |

- **The translation status is the truth; the Bitrix24 stage follows it.** Setting a status moves the D2 Солонгос "1. МОНГОЛ"
  card (1050/33) forward to the matching stage, never back. Moving that card in the dashboard sets the status. A move made
  in Bitrix24 itself doesn't.
- **Warnings** on the consultant's and the manager's home page: attendance under 80% (red under 75%; a visa extension may be
  refused under 70%) until someone presses `Холбогдсон` or the figure changes, and the registration fee's year from 60 days
  before it ends. The numbers are settings (`times.d4_attendance_*`, `times.registration_fee_*`).

### Which papers are asked for, and when

- `Одоо хэрэгтэй` holds only what the current stage needs (`backend/internal/modules/documents/phase.go`). Once papers have gone to
  the school or the embassy, the ones never sent leave the student's list; staff still see them, marked "Энэ шатанд
  хэрэггүй", and can ask for one. Papers for after admission are due once the student is admitted.
- The same paper in several lists (passport, ARC, photo, language score, study plan, portfolio, birth record, the bank
  guarantee for after admission) is asked for once, and one upload counts everywhere (`documents/twins.go`). Parents' papers are
  separate.
- At "Онлайн бүртгэлийн мэдээлэл өгөх" (D2, 1.2.1 and 2.2.1) the personal, education, family and language forms are
  due, and the step opens that page.
- **Property** (D4 1.6.1, 1.6.2, 2.2, 2.2.1, Soongsil 1.6.1, and its release at the end) is a paper process at the office: the
  app asks for nothing, sends no push and doesn't mention it. Consultants tell the student.
- **The school's registration** (its number, when it was sent, the interview, exam and result dates) is staff's to fill in, on
  the application's card in the dashboard, under "Сургуулийн бүртгэл". The student sees it on the application's card and
  isn't asked for it (`crm/registration.go`). At an interview or exam step without a date, the card says the consultant will add it.
- **Visa refused or stayed illegally** is asked once: in the contract form (D4, D2 Монгол), or in "Виз, өмнөх түүх" for
  D2 Солонгос, whose contract form doesn't ask.
- **What is known about each school** (postal address, visa type, interview, links, order of steps, D4 rounds) is in
  `app.school_info`, edited in the dashboard under Сургуулийн мэдээлэл (`/schools`); the robots, to-dos and e-mails read it
  through `internal/schoolinfo`. Nothing about a school is fixed in the code any more except Soongsil's property stage
  (`crm/schoolonly.go`). Managers edit, consultants suggest, and a D4 school's visa type and interview need an admin.
  A known D4 visa type is set on new students, so their papers e-mail goes out by itself.
- **Mediation fee.** Only a student who applies through the Seoul office (and their parents) sees it on the university
  pages. For everyone else, and while the programme isn't known, the server sends null and the app shows "-".
- **One school twice.** A student may apply to a school in two rounds or for two majors: the University lists and the
  student's Үйл явц show two applications, told apart by round or major (`crm/twice.go`).
- **Сургалт students** get the contract form only, not the forms for schools and visas.

### Which moves send a push

A move is pushed when the student has something to do, gets an answer, or couldn't know the news otherwise. Every other
move only changes what the app shows. `TestWhichStagesPush` lists all the silent stages.

| | Pushed | Silent |
|---|---|---|
| Before the contract, each in its own words | "2. Зөвлөгөө" (a consultant took them on), contract, fee, БАТАЛГААЖСАН | New, Eduline's own student, "Бүртгэх боломжтой", call back later, moved to another programme, can't register, lost |
| School | Student's turn, sent to or waiting on the school, accepted, chosen, rejected, postponed, Mongolia's papers complete and sent | Registration started, online registration, dorm registration, property steps, papers ready to send, another school chosen, gave up, contract cancelled |
| Visa, travel | Student's turn, visa filed, granted or refused, D4 2.5 (visa granted, ticket; "ВИЗ ГАРСАН" after it then says nothing new), D2 Монгол ticket and advice, flight day, airport pickup, arrived | Contract check, SIM card, gave up, contract cancelled |
| In Korea | | Property released, terms 1–8, "Анхаарах шаардлагатай", went home, ХАРЛАСАН |
| Сургалт (1038) | Nothing: the dashboard's classes send the exam and level news | Every stage |

A record a robot makes sends nothing, except when it opens a new phase with something for the student to do: the visa
papers (D4, D2 Монгол 2.1) and the tuition (D2 Солонгос 3.1).

The lists are `dealPushes` (`backend/internal/modules/journey/events.go`) and `quiet` (`crm/spa_steps.go`). A new deal
stage in Bitrix24 is silent until it is added, or picked as the consultation or contract stage in Тохиргоо → Шат.

**A refusal is told by a person** (`crm/result_talks.go`). When a record reaches a refused visa, a school's rejection or
a similar "no", the push and the inbox only say that the consultant would like to talk with them. The app shows "Зөвлөх тань тантай ярилцана" at the
step before the answer, the refusal's e-mail waits, and the consultant gets a to-do. After calling or writing they press
**Ярилцсан** on the card: then the app shows the real status and the e-mail goes out. Records refused before this
began show as they are. Bitrix24's own refusal e-mails still go if its robots run. The refused record's document lines
and dates go away at once, as before.

**When a push arrives** (`platform/alerts`). The inbox row is there at once. The phone's alert comes at once for the
urgent kinds and in working hours for the rest, by the student's office (Ulaanbaatar or Seoul time). A waiting alert is
dropped when its step has moved on. Both the hours and the urgent kinds are in Тохиргоо → Дүрэм → Сурагчид очих
мэдэгдэл.

**What a step says and whose turn it is** can be changed there too ("Сурагчид апп дээрээ юу уншдаг вэ"), stage by stage. The application
fee, dormitory, flight and ticket steps, where the e-mails ask the student to act, are the student's turn by default. A
step an admin makes the student's turn sends a push.

### Under 18: a parent agrees first

A student under 18 can't send an identity document (passport, ID or residence card, birth certificate) until a parent
has joined them in the app, or staff wrote down the parent's agreement (`modules/consent`). The server refuses the
upload; an installed app only shows "couldn't send", so the reason is on the document's line and in a message. Their
consultant gets a to-do, and the home page lists who waits. Those who had sent such a document before the rule go on,
and are listed. No birth date on file: not blocked. Files sent in the chat aren't checked.

### Whose turn, on the staff's side

The dashboard's tags follow the same table: "Сурагчаас хүлээж байна" where the app says "Таны ээлж", "Хүлээж буй" where the
school or the embassy has to answer, "Таны ээлж" where it is Eduline's work (`apps/admin/shared/turns.ts`, checked against
`crm/spa_steps.go` by `TestTurnsMatchTheApp`). After too many days in
a stage the tag is "Удааширсан" whoever it waits for: 7, or the stage's own number (Тохиргоо → Дүрэм,
`times.stage_days`; 0 = never, for stages where students stay for months).

## 3. Key dates (Чухал огноо)

Home shows the five soonest dates, and a linked parent sees the same under Явц; a passed deadline stays 14 days as late. When a date is missing, one of these is
why:

1. **Nobody filled the field.** The card is hidden when there are no dates at all.
2. **The stage passed.** A date shows only while its record is at the stages it belongs to
   (`apps/admin/shared/dates.ts`): an interview date goes once the interview stage is over.
3. **Bitrix24 has no such field.** D2 Солонгос records have none, so staff keep the interview, exam and result dates in
   the dashboard ("Сургуулийн бүртгэл"); the staff calendar (Хуваарь) doesn't show those yet. D2 Монгол has two (post
   arrival, interview), plus the exam and result dates kept the same way: no payment, visa or flight date. D4 has fourteen.
4. **It went in the wrong field.** Confirming a Сургалт contract requires "Хичээл эхлэх **хугацаа**"
   (`UF_CRM_1783302755`), but robot 255 gives the student's record "Хичээл эхлэх **өдөр**" (`UF_CRM_1791265298`) for
   levels 1A–4A. Staff fill in the one they are asked for and the student sees no date.

The school's own dates (record type 1056) are copied to D4 students by robots 593 and 643 when school, term and shift
all match. A wrong term means no dates.

**Reminders.** 3 days before a payment deadline or key date (Тохиргоо → Дүрэм; 0 = none) the student gets one alert, and so
does a parent joined in the app. Nothing is sent for a step that is done or a deadline that moved. KT bills have their
own reminders. Invoices have no due date in Bitrix24, so there is none for them (`crm.reminders` job).

**Parents** see dates and payments, never chats. `GET /v1/guardian/children/{id}/payments` gives a linked parent the
child's payments; builds up to 1.4 have no screen for it, so today a parent sees only the dates.

### Paying after the contract

Төлбөр opens from each "pay" step (`crm/step_payment.go`):

- **Eduline's agency fee** (D4 2.3, D2 Монгол 2.3): the amount of the fee type staff chose, the programme's account,
  and what to write in the transfer.
- **The school's tuition and dormitory** (D4 1.5 and 1.9, D2 Монгол 1.6, D2 Солонгос 3.1): the deadline when Bitrix24
  has one. The amount and account are on the school's invoice.
- **The receipt** is a line of the document box, so builds before the pay card take it too. When staff accept the file
  it goes into the record's own receipt field, and Bitrix24's trigger moves the student on. D2 Солонгос 3.1 and the
  agency fees have no such field: staff move those themselves.
- **What to write in the transfer**, here and for the contract's fee, is the contract's number and the student's name, as
  the contract asks ("2026/12345 Бат Болд"). Accounting finds the transfer by them.
  A training class's contract has its own number ("2026/СТ-12"). Builds up to 1.4 have "write your e-mail" in their own text above the note, which can't change without a release.

### The contract's money

- **Two states of a fee.** «Төлсөн гэсэн» (the student pressed it in the app, or the consultant did it for them) and
  confirmed by accounting. Accounting can answer «Дансанд алга»: the consultant hears of it and the student can press again.
- **Going on unpaid** (D2 Солонгос, D2 Монгол, D4) is every consultant's to decide. The card keeps «Хураамж төлөгдөөгүй»,
  and the team's managers and that side's accountants get a to-do and a list on their home page.
- **The agency fee** is due three working days after a school accepts (D2 Монгол) or the visa code or invitation arrives
  (D4). Its packages and prices are in Үнэ; a new price counts for contracts signed after it.
- **Discount.** Consultants may type one only while their team's managers have it open (off by default, with an optional last
  day). Managers may at any time; after the contract, with a reason.
- **Number of schools.** Three from Mongolia, five in Korea. A manager may add one more with a reason.

### Changing a school (D2 Солонгос)

- **Before any online application is submitted:** `Сургууль солих` on the card. It shows the new fee, what is paid and the
  difference the student pays or gets back. The old contract is void, the deal goes back to 3 and the student signs a new one.
  Accounting confirms only the difference; money given back goes into Санхүү as a refund.
- **From the first submitted application the deal is locked:** no change of schools and no refund. A manager can correct a school
  typed wrong, with a reason.
- **When every school says no**, `Өөр сургуульд шинэ гэрээ` opens a separate deal at 3 with its own contract and fee. The first deal
  stays as it is, and the student's app follows the new one.
- Code: `backend/internal/modules/crm/school_change.go`.

## 4. Gaps, most serious first

**Fixed 2026-12-25** (numbers 4, 9, 10 and 12 are gone from the table): a new phase pushes · every deal push says what
happened · Home hides the schools after the contract · parents see the dates · Нүүр, Үйл явц and the parent's screens count
the same step · Сургалт's level comes only from the dashboard's classes (what is left of gap 3 is staff's) · a refused visa reads "Виз татгалзсан", not "Тэнцээгүй".

**Fixed 2026-12-21:** a school that rejected the student kept saying "Таны ээлж" while papers were open in
Mongolia · dates didn't name their school · dates were hidden for Сургалт · training pushes were titled "Элсэлтийн явц" · when every application was turned down or
stopped, Нүүр and Үйл явц still said "Одоо хийж байна" and hid the answer in a closed list (now "Өргөдлийн хариу", with a
button to the consultant) · a finished journey still said "Одоо сургууль, виз…".

| # | Gap | What happens | Suggested fix | Decide |
|---|---|---|---|---|
| 1 | **The school's fee has no amount in the app** | The "pay" steps show how to pay and take the receipt (see below). For tuition and dormitory the app only says to follow the school's invoice, and D2 Монгол and Солонгос have no deadline | A field for the invoice's amount and deadline, then show them | Bitrix24 admin |
| 2 | **"Collect papers" with no list** | D4 1.1 and D2 Монгол 1.1 say it is the student's turn, but Bitrix24 has no list there. The card has no link; D2 sees a general list in the document box, D4 only its own papers | Link the step to the document box; staff give the D4 school list | D4 team |
| 3 | **Training levels are kept twice by staff** | The student now sees and hears only the dashboard's class. A level moved in Bitrix24 1038 alone tells the student nothing, and the dashboard doesn't move 1038 | Stop using the 1038 levels, or move them from the dashboard | Training team |
| 5 | **D2 Солонгос has no payment dates** | The interview, exam and result days are in the app once staff fill them in; when to pay the tuition is not | A payment date beside the others | Finance |
| 6 | **News is worded as routine** | A rejection arrives as "Элсэлтийн явц шинэчлэгдлээ" | A title for a rejection, with what happens next | Product |
| 7 | **D2 Монгол ends at the visa** | No flight, arrival or in-Korea steps, unlike D4 | Decided 2026-12-25: Eduline does look after them. Make flight and in-Korea pipelines in 1046 like D4's 41 and 43, then add them to `crm/spa_steps.go` | Bitrix24 admin |
| 8 | **Pushes don't name the school** | With five schools, "Ярилцлагад орох" doesn't say which | Put the school first in the text | Product |
| 11 | **Dates can pile up** | Several schools' dates share one list of five | A full list on Үйл явц, or each date on its school's card | Product |

**Obvious to a new student?** Mostly: one step at a time, whose turn it is, and what comes next. It breaks down where
the app says "your turn" and gives no way to act. Gap 2 covers two of the stages above and should come first.

**Obvious to staff?** The work is: a record shows every phase, the next step and what to fill in first. The effect on
the student is not. The record page doesn't say that a move sends a push, that a date is shown to the student, or what
the student's screen says now. "3. Бүртгэх боломжтой" changes nothing in the app. And a required file (the
real-estate contract at 2.4) says "Bitrix24-д бөглөнө" on the next-step card, sending staff out of the dashboard.

## 5. Checking it

```bash
V=.claude/skills/verify-eduline/bin/eduline-verify
$V up --no-web && $V walk all      # every stage: what the student sees, whose turn, papers, push, what staff must fill
$V move 1046 1100 DT1046_25:CLIENT # one move, as staff make it
```

`TestStudentSeesEveryStageAfterTheContract` does the same in CI. Recipe:
`.claude/skills/verify-eduline/features/staff/after-contract.md`.

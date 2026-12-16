# Eduline Mobile — Build Plan

Source of truth: the design canvas **"Eduline Student Journey Platform — Screen-by-screen UI mockup"**
(https://claude.ai/artifact/BTi2gNRBjXHHFpPgFoks6K). A copy of every mobile artboard lives in
[`docs/design-spec/`](./design-spec/) — **read the matching `Mxx-*.dc.html` file before building a screen.**

Scope: the **mobile app (iOS & Android)** — 49 screens, M01–M49. The responsive web app (W01–W03) and the
admin portal (A01–A09) are out of scope for now.

---

## 0. How to work on this plan (read first, every agent)

1. Read `AGENTS.md` (Expo SDK 58 — check versioned docs, never trust memory for Expo APIs).
2. Read [`docs/DESIGN_SYSTEM.md`](./DESIGN_SYSTEM.md) and use only components from `src/ui/` and tokens from
   `src/theme/`. **No raw hex colors, font sizes or radii in screens.** If a screen needs something the design
   system lacks, add it to `src/ui/` (and to the gallery screen) instead of styling inline.
3. Open the artboard file(s) for your screen in `docs/design-spec/`. They are HTML with inline styles; the
   visible text is the exact Mongolian copy to use. `{{…}}` holes are filled by the `<script data-dc-script>`
   at the bottom of the file (look there for lists/states). `[огноо]`, `[үнэ]`, `₮ [дүн]`, `[N]` are
   placeholders → keep them as mock-data fields, don't invent values.
4. All data comes from the mock layer (`src/data/`) through hooks — no backend exists yet. Never hardcode
   records in a screen.
5. Done = `npx tsc --noEmit` and `npx expo lint` pass, screen renders on iOS + Android (+ web is a nice-to-have),
   navigation links from the artboard work, and the phase checklist below is ticked in this file.

### Conventions

| Topic | Decision |
|---|---|
| Navigation | Expo Router, routes in `src/app/` (see §2). Back buttons use `goBack(fallback)` from `src/features/navigation.ts`, never bare `router.back()` |
| Styling | `StyleSheet` + tokens from `src/theme` (no NativeWind/Tamagui) |
| Fonts | Montserrat 700/800 (headings), Inter 400/500/600/700 (UI) via `@expo-google-fonts/*` |
| Icons | `lucide-react-native` (the mockup's icons are Lucide paths), via `<Icon icon={Bell} />` from `src/ui` |
| Theme | Light only (the design has no dark mode). Force light status bar style per screen as needed |
| Copy | Mongolian, verbatim from the artboards, inline in screens for now (i18n later) |
| State | `zustand` store for session/user/group (`src/state/`), persisted with `expo-secure-store` (token) + AsyncStorage-like storage for prefs |
| Data | `src/data/types.ts` (domain types), `src/data/mock/*.ts` (fixtures), `src/data/hooks.ts` (`useUniversities()`, … returning `{data, isLoading}` so an API can drop in later) |
| Screen sizes | Artboards are 390pt wide. Screens are vertically scrollable; artboard heights >844 just mean "scrolls" |
| Touch targets | ≥ 44pt (the design already follows this) |

---

## 1. Product model (what every agent must know)

Three **groups**, each with its own mascot, colors and content. Everything outside the student's group is hidden.

| Group id | Name (mn) | Where | Mascot | Soft bg | Kicker color | Choose tab label | Choose tab target |
|---|---|---|---|---|---|---|---|
| `academy` | Сургалтын төв | Mongolia (Eduline courses, UB) | `dino-egg-academy.png` | `#FBF1D9` eggshell | `#7A4E00` | Хөтөлбөр | M12 |
| `language` | Хэлний бэлтгэл | Korea (university language centres) | `dino-young-language.png` | `#EAF4EB` | `#1F6A2B` | Сургуулиуд | M14 |
| `higher` | Үндсэн анги | Bachelor / Master / PhD | `dino-graduate-higher.png` | `#E6ECF2` | `#06284B` | Сургуулиуд | M16 (from Mongolia) / M17 (from Korea) |

`higher` also has `applyFrom: 'mn' | 'kr'` and `degree: 'ba' | 'ma' | 'phd'`. Applying from Korea hides all visa info.

**Five journey steps for every student** (labels differ per group):

| # | academy | language | higher |
|---|---|---|---|
| 1 | Бүртгэл | Бүртгэл | Бүртгэл |
| 2 | Хөтөлбөр | Сургууль | Сургууль |
| 3 | Мэдээлэл | Мэдээлэл | Мэдээлэл |
| 4 | Түвшин (level test) | Виз | Зөвлөгөө |
| 5 | Гэрээ | Гэрээ | Гэрээ |

Step states: `done` (Дууссан, green), `now` (Одоо хийж байна, navy), `next` (Дараагийнх, amber), `locked` (Түгжээтэй, grey).
Principle: **the next step is always visible** — on Home (hero card), in the Journey tab, and at the foot of screens.

Delivery phases from the design: **MVP** = sections 1, 2, 3, 4, 6, 9, 10. **Phase 2** = quiz (5), consultation (7), contract & payment (8).

---

## 2. Route map (Expo Router)

```
src/app/
  _layout.tsx                 root Stack: fonts, providers, auth/onboarding gate
  (auth)/
    welcome.tsx               M01
    sign-up.tsx               M02
    verify.tsx                M03
    login.tsx                 M04
    reset.tsx                 M05
    consent.tsx               M06
  (onboarding)/
    choose-group.tsx          M07
    profile.tsx               M08
  (tabs)/
    _layout.tsx               custom <TabBar/> (Нүүр · Choose · Үйл явц · Зөвлөх · Профайл)
    index.tsx                 Home → renders M09 | M10 | M11 by group
    choose.tsx                → M12 | M14 | M16 | M17 by group/applyFrom
    journey.tsx               M24
    chat.tsx                  M30
    profile.tsx               M45
  academy/[id].tsx            M13
  language-schools/[id].tsx   M15
  universities/[id].tsx       M19
  programs/[id].tsx           M20
  filters.tsx                 M18 (modal presentation)
  quiz/index.tsx              M21
  quiz/[step].tsx             M22
  quiz/results.tsx            M23
  step3/form.tsx              M25 | M26 | M27 by group
  step3/documents.tsx         M28
  step3/submitted.tsx         M29
  consult/booking.tsx         M31
  consult/appointment.tsx     M32
  faq.tsx                     M33
  contract/index.tsx          M34 (contract text + agree; package summary still to add)
  contract/sign.tsx           typed name + drawn signature (no artboard)
  contract/plan.tsx           M35
  contract/qpay.tsx           M36
  contract/done.tsx           M37
  payments.tsx                M38
  notifications.tsx           M39
  news/index.tsx              M40
  news/[id].tsx               M41
  partners/kt/index.tsx       M42
  partners/kt/[offerId].tsx   M43
  jobs.tsx                    M44
  profile/switch-group.tsx    M46
  profile/personal-info.tsx   M47
  saved.tsx                   M48
  settings.tsx                M49
  dev/design-system.tsx       component gallery (dev only)
```

Gate logic in root `_layout`: no session → `(auth)/welcome`; session but no group → `(onboarding)/choose-group`; else `(tabs)`.
Note M42/M44 show the TabBar with nothing active — they're pushed on the stack above tabs; render them with the
tab bar hidden (simpler) unless the user asks otherwise.

---

## 3. Phases

Each phase is sized for one agent run. Phases 2+ can run in parallel once Phases 0 and 1 are merged.
Tick boxes as you finish.

### Phase 0 — Design system & foundation  ✅ *(see DESIGN_SYSTEM.md)*
Goal: every token and reusable component the screens need, plus a gallery screen to eyeball them.
- [x] Remove Expo template screens/components; app.json → name Eduline, light mode, navy splash
- [x] Install `@expo-google-fonts/inter`, `@expo-google-fonts/montserrat`, `lucide-react-native`, `react-native-svg`; fonts load in root `_layout.tsx`
- [x] `src/app/index.tsx` temporarily redirects to the gallery — Phase 1 replaces it with the gate
- [x] `src/theme/` tokens: colors, typography, spacing, radii, shadows, group themes
- [x] `src/ui/` primitives + domain components (full list in DESIGN_SYSTEM.md)
- [x] Mascot assets in `assets/images/mascots/`
- [x] `src/app/dev/design-system.tsx` gallery

### Phase 1 — App shell, state, mock data  🟡 mostly done (demo slice)
- [x] `src/data/types.ts` — User, DemoAccount, AcademyCourse, LanguageSchool, University, NewsItem.
      **Add the rest as each phase needs them** (JourneyStep, UniProgram, DocumentItem, ChatMessage, Appointment, …)
- [x] `src/data/mock/users.ts` — 3 demo profiles: academy · Тэмүүлэн, language · Номин, higher · Анужин (password `demo1234`); `mock/home.ts` home content
- [x] `src/data/hooks.ts` async-shaped hooks
- [x] `src/state/session.ts` (zustand, in-memory): `user`, sign-up `draft`, `signIn`, `signInDemo`, `startSignUp`, `completeSignUp`, `signOut`
- [x] `src/features/group.ts`: per-group home copy, quick actions, journey labels, choose label
- [x] Route groups `(auth)`, `(onboarding)`, `(tabs)` each guard themselves with `<Redirect>`; `/soon?title=…` placeholder for links to unbuilt screens (`openSoon()` in `src/features/home/navigation.ts`)
- [x] `(tabs)/_layout.tsx` with `<TabBar/>` via `expo-router/js-tabs` (`navigateToTab(route.key)`); choose label by group; chat badge
- [x] Profile tab: demo-profile switcher + sign out (temporary until Phase 7)
- [ ] Persist session (expo-secure-store) — not needed for the demo
- [ ] Remaining route skeleton from §2 (add routes as phases build them; replace `openSoon` calls)

### Phase 2 — Onboarding & account (MVP) — M01–M08  ✅ (M08 skipped for now)
| Screen | Route | Notes |
|---|---|---|
| M01 Welcome | `(auth)/welcome` | navy hero with rounded bottom (36), 3 mascots, green pill, 2 buttons |
| M02 Sign up | `(auth)/sign-up` | SegmentedControl Монголд +976 / Солонгост +82 switches PhoneInput prefix; email optional; PasswordStrength |
| M03 Verify | `(auth)/verify` | OtpInput (6), resend countdown 0:42 |
| M04 Login | `(auth)/login` | phone + password, links to reset and sign-up → after login go to tabs |
| M05 Reset | `(auth)/reset` | 3-step flow (phone → code → new password); artboard shows step 3/3 with rule checklist |
| M06 Consent | `(auth)/consent` | 3 info rows, required + optional Checkbox; CTA disabled until required ticked |
| M07 Choose group | `(onboarding)/choose-group` | 3 GroupRadioCards; if `higher`, show applyFrom options + degree chips |
| M08 Profile | `(onboarding)/profile` | name, birth year, TOPIK chips, departure chips → `setGroup` → tabs |
- [x] Form validation (phone length, password rules) with inline errors
- [x] Keyboard-avoiding layout, sticky bottom CTA
- [x] Login has a "Демо профайл" picker for the 3 profiles (not in the mockup — for demos)
- [x] Demo: any 6-digit code is accepted on verify / reset
- [ ] M08 profile (name, birth year, TOPIK, departure) — **skipped by request**; choose-group completes registration and new users are greeted without a name

### Phase 3 — Home, one per group (MVP) — M09, M10, M11  ✅
Shared shape: header (Logo + notifications IconButton with dot + avatar mascot) → **NextStepHero** (navy card,
group tag, greeting, mascot, NextStepCard "ДАРААГИЙН АЛХАМ · 2/5") → **JourneyStepper** card → 4 QuickActionTiles
→ group section (horizontal cards) → promo banner → news row.
- [x] M09 academy: course cards carousel, free level-test banner (eggshell)
- [x] M10 language: city chip row (Сөүл, Пусан, Тэжон, Инчон, Тэгү — filters the school list), school cards, KT partner banner
- [x] M11 higher: intake notice, matching universities, quiz promo; applying from Korea swaps the visa shortcut for "ask advisor"
- [x] One `HomeScreen` (`src/app/(tabs)/index.tsx`) + `src/features/home/` sections per group
- [ ] Links to screens from later phases open `/soon` — replace with real routes as they're built

### Phase 4 — Step 2 "Choose" (MVP) — M12–M20, M48  ✅ (UI on static data)
- [x] M12 Academy programs (`src/features/academy/`): level segmented, search, promo banner, quick chips, course cards ("Танд тохирно" from TOPIK)
- [x] M13 Course detail (`/academy/[id]`): facts, time-slot radios (full = disabled), included checklist, sticky price; CTA → `choose({kind:"course"})` → Journey
- [x] M14 Language schools (`src/features/languageSchools/`): city avatar row (tap again = all cities), chips, school cards; "Сонгох" picks the open intake → Journey. Filter button skipped (M18 is university-only)
- [x] M15 School detail (`/language-schools/[id]`): cover placeholder + photo counter, UnderlineTabs, selectable intake terms, fee rows, dorm, D-4 checklist; CTA → `choose({kind:"school"})`
- [x] M16/M17 Universities (`src/features/universities/UniversitiesScreen.tsx`): **real data from University Finder, served by the backend** (79 university pages, 3,695 programs — see "University data" below). Search (name, Korean name, campus, program names), level segmented Бакалавр / Магистр, доктор / Коллеж, visa / no-visa banner, quick chips, banner + logo cards with live admission status, 15 per page
- [x] M18 Filters (`/filters`, modal): sort, admission status, my TOPIK, field category, region (with counts), tuition ≤, scholarship %, interview, gender, TOPIK-free route, English track, dorm fees, free agency fee. Accredited filter dropped (not in the data); tuition uses chips instead of a range slider
- [x] M19 University detail (`/universities/[id]`, `?tab=overview|programs|tuition|scholarship|dorm`): banner + logo, status, map links, 6 fact tiles, link to the other-level page, language routes, rounds, guide text in collapsibles, searchable program list (track filter), tuition groups, scholarships by section (track filter), dorms; D-2 link (mn only); Бичиг баримт tab: the documents the university asks for (bachelor's list for undergrad and college pages, master's for grad), live from `GET /v1/school-documents`, shown only when the university has a list
- [x] M20 Program detail (`/programs/[id]`, id = `<universityId>~<index>`): requirements vs the student (TOPIK from profile), program admission facts, field info (about, example courses, careers), language routes, rounds, scholarships; CTA → `choose({kind:"program"})` → journey step 3
- [x] Миний сургуулиуд (`/my-schools`, `src/features/schoolChoices/`): the student chooses up to 5 universities (a university, or one of its programmes) with «Сонгох» on the university and programme pages, reorders or removes them; each waits for the consultant, who approves it (written into the deal's school slot in Bitrix24) or declines it with a reason (push → `/my-schools`). Approved ones can't be removed by the student. Saved by `GET/PUT /v1/school-choices` (demo profiles: on the phone only). Linked from the Choose tab; the Documents step shows each chosen university's list. The first programme chosen still sets step 2's `choice`
- [x] M48 Saved (`/saved`): higher-ed = Сургууль · n / Хөтөлбөр · n segmented; academy = courses; language = schools; heart removes
- [x] Save/bookmark: `src/state/saved.ts` (kinds university · program · course · school), `SaveButton` + `SavedHeaderButton` in `src/features/saved/`; cleared on profile switch
- [ ] Static example data in `src/data/mock/{academy,languageSchools}.ts` → replace with API (university pages already come from the API) (keep the types in `src/data/types.ts` as the contract)

**University data** — read from the backend: `GET /v1/universities` (every page's summary), `/v1/universities/{id}` (one page, loaded when opened) and `/v1/study-fields`, through `src/data/universityData.ts` (zustand store) and the hooks in `src/data/hooks.ts`. The last copy is kept in AsyncStorage, so pages open offline; the list refreshes once per launch and, after a failure, again 30 s later or on "Дахин оролдох". Staff keep the data in the database (`app.schools`, `app.school_pages`, `app.study_fields`, seeded once by migration 00025 from the University Finder data compiled 2026-10-22; see `docs/requirements/README.md`). Only hidden (unpublished) schools' pages are left out. Logos and banners stay bundled: `node scripts/import-universities.mjs` (University Finder repo cloned at the repo root as `University-Finder/`, git-ignored) writes `src/data/universities/images.ts` and resized images to `assets/universities/` (macOS `sips`); `--json <dir>` also writes the old JSON for comparison. Admission status (open / upcoming / closed) is computed from today's date. Not ported: the Major finder page and the "Present" slideshow.

### Phase 5 — Journey & Step 3 Information (MVP) — M24–M29
- [x] M24 Journey tab: progress ring hero + JourneyTimeline per group (`src/features/journey.ts`); now-step action → step 2 opens Choose, step 3 opens the form, step 4+ opens `/soon`
- [x] M25 / M26 / M27 (`/step3/form`): sections declared as data in `src/features/step3/definitions.ts`; one open section, done = summary + "Засах", 4-bar progress, prefilled from profile + step 2 choice; Journey shows "n/4 хэсэг". Store: `src/state/step3.ts`. No validation yet
- [x] M28 Documents (`/step3/documents`): per-group checklist (D-2 / D-4 / from Korea), statuses, real file pick via `expo-document-picker`, **upload is simulated** (progress → Шалгаж байна) until the backend exists. Academy skips M28; under the checklist, a program choice's university list ("Таны сонгосон сургууль", the same `GET /v1/school-documents` list as its page's Бичиг баримт tab, reference only; hidden when the university has none)
- [x] M29 Submitted (`/step3/submitted`): `completeStep3()` → journey step 4; advisor card, next step, chat / journey buttons
- [x] Journey advances: choosing a program sets step 2 done (dated) and step 3 now; Home "next step" card follows `currentStep(user)`. `session.choose(choice)` covers all three groups (`Choice` union in types.ts); `completeStep3()` moves to step 4

### Phase 6 — Notifications, news, partners (MVP) — M39–M44
- [x] M39 Notifications: segmented filters, grouped by day, unread dot, each item deep-links. Push: `features/notifications` (token → `PUT /v1/devices` after sign-in, tap opens `data.route`); sources so far: staff announcements, consultant chat
- [x] M40 News list (`/news`): newest "news" post as the navy ЗАРЛАЛ banner, kind chips (Бүгд · Мэдээ · Блог · KT — the backend has kinds, not the artboard's topics), featured card, ArticleRow list, pull to refresh. Live from `GET /v1/feed`; Home news row shows the newest post. No cover images yet (placeholders)
- [x] M41 Article (`/news/[id]`): hero placeholder, kind tag, byline with reading time, markdown body (headings, numbered points, bullets, paragraphs), share, CTA card → schools tab. Live from `GET /v1/posts/{id}`
- [x] M42 KT partner (`/partners/kt`): offer cards with pills, "KT сайт" opens `expo-web-browser`. **Demo content** in `src/data/partners/kt.ts`: no prices, all links → KT Global Shop until Eduline gives the partner link. Home KT banners (language, higher) open it. Tap counting (A08) not done
- [x] M43 KT offer detail (`/partners/kt/[offerId]`): fact tiles, required docs, numbered how-to steps, external CTA
- [ ] M44 Jobs (coming soon): feature list + "notify me" button

### Phase 7 — Profile & settings (MVP) — M45–M47, M49
- [ ] M45 Profile tab: avatar + group card with "Солих", MenuRow list with badges ("2", "1 удахгүй", "Удахгүй")
- [ ] M46 Switch group: GroupRadioCards, "what is kept" checklist, confirm → reset journey per group
- [ ] M47 Personal info: editable fields, verified/encrypted tags, Хадгалах in header
- [ ] M49 Settings: Switch rows (notifications), language row, privacy links, delete account (destructive), sign out → M01

### Phase 8 — Career quiz (Phase 2 product) — M21–M23
- [ ] M21 intro (gradient-free light blue hero with mascot), M22 question (progress 6/15, OptionRows A–D, Prev/Next), M23 results (navy header, match bars, program rows, retake / talk to advisor)
- [ ] Rule-based scoring in `src/features/quiz.ts` from mock rules; save result to profile

### Phase 9 — Consultation (Phase 2) — M30–M33
- [x] M30 Chat: consultant header, message groups, stored history, real-time messages and attachments.
- [x] M30 Chat: consultant action cards for training registration, language schools, degree-specific university selection, saved choices, forms and document checklists.
- [ ] M31 Booking: topic chips, format cards (office/online), day strip, time grid, summary + submit
- [ ] M32 Appointment confirmed: details card, add to calendar (`expo-calendar`, check docs), reschedule/cancel
- [ ] M33 FAQ: category chips + accordion (`Collapsible` from `src/ui`)

### Phase 10 — Contract & payment (Phase 2) — M34–M38
- [ ] M34 Package & contract: service summary, included checklist, contract PDF row (Унших), agree Checkbox
  - [x] Contract signing (`/contract`, `/contract/sign`, backend `modules/contracts`): journey step 5 opens it; the DRAFT text (`template.go`) shows once the deal is at 4.1 ГЭРЭЭ; agree → typed name + drawn signature → signed snapshot in `app.student_contracts`. Still to do: approved text, service summary/price, guardian co-signing, Bitrix24 notice
- [ ] M35 Payment plan: plan cards (full / installments), schedule rows, payment-method cards (QPay, card…), sticky total + Төлөх
- [ ] M36 QPay: QR placeholder, expiry countdown, bank app shortcuts (Linking to bank deep links later), "Төлсөн — шалгах"
- [ ] M37 Payment done: receipt rows, download receipt, next installment note
- [ ] M38 Payments: paid summary + progress, installment schedule, contract row, transaction history

### Phase 11 — Polish
- [ ] Empty/loading/error states for every list
- [ ] Accessibility pass (labels on icon buttons — the artboards provide `aria-label` text, reuse it)
- [ ] Android back behaviour, safe areas, small-screen (≤360pt) check
- [ ] Replace mock hooks with real API when backend exists

---

## 4. Screen → artboard → components cheat-sheet

| ID | Title (mn) | Key components |
|---|---|---|
| M01 | Тавтай морил | Logo, Mascot, Tag, Button primary/outline |
| M02 | Бүртгүүлэх | ScreenHeader(back), SegmentedControl, PhoneInput, TextField, PasswordStrength, Button |
| M03 | Утас баталгаажуулах | OtpInput, Button |
| M04 | Нэвтрэх | Logo, TextField, Button |
| M05 | Нууц үг сэргээх | ProgressSegments, TextField, RuleChecklist |
| M06 | Мэдээллийн зөвшөөрөл | InfoRow (icon tile), Checkbox, Button |
| M07 | Бүлгээ сонгох | ProgressSegments, GroupRadioCard, OptionCard, Chip |
| M08 | Танилцъя | TextField, Chip (choice) |
| M09–M11 | Нүүр | NextStepHero, JourneyStepper, QuickActionTile, SectionHeader, ProgramCard/SchoolCard/UniversityCard, PromoBanner, ArticleRow, TabBar |
| M12 | Академийн хөтөлбөрүүд | Chip, PromoBanner, ProgramCard, FactTile, Button md |
| M13 | Дунд шат | FactTile, SlotRow, CheckItem, StickyFooter |
| M14 | Хэлний сургуулиуд | CityAvatar, Chip, SchoolCard |
| M15 | Хэлний төв | ImagePlaceholder, Tabs, TermTile, KeyValueRow, CheckItem |
| M16/M17 | Их сургуулиуд | SegmentedControl, InfoBanner, Chip, UniversityCard |
| M18 | Шүүлтүүр | Chip groups, TextField, Switch |
| M19 | Их сургууль | ImagePlaceholder, FactTile, Tabs, ListRow, KeyValueRow |
| M20 | Хөтөлбөр | FactTile, RequirementRow, Tag |
| M21–M23 | Тест | OptionRow, ProgressBar, MatchBar |
| M24 | Үйл явц | ProgressRing, JourneyTimeline, StepStateTag |
| M25–M27 | Мэдээлэл | FormSection, TextField, Chip, UploadField |
| M28 | Бичиг баримт | DocumentRow, ProgressBar |
| M29 | Илгээгдлээ | SuccessIcon, AdvisorCard |
| M30 | Чат | ChatBubble, Chip(quick reply), Composer |
| M31–M32 | Уулзалт | Chip, OptionCard, DayPicker, TimeGrid, KeyValueRow |
| M33 | FAQ | Chip(solid), Collapsible |
| M34–M38 | Гэрээ, төлбөр | CheckItem, OptionCard, InstallmentRow, KeyValueRow, StickyFooter |
| M39 | Мэдэгдэл | SegmentedControl, NotificationRow |
| M40–M41 | Мэдээ | PromoBanner, Chip(solid), ArticleRow |
| M42–M44 | KT, Ажил | OfferCard, Pill, NumberedStep, FeatureRow |
| M45–M49 | Профайл | Avatar, MenuRow, Switch, TextField, GroupRadioCard |

### Advisor-requested forms

A chat card opens `/advisor-form?key=…` for an existing request. GET and PUT
`/v1/advisor-forms/{key}` load and save the student's response. Save drafts
explicitly before leaving. Submission locks editing until a correction
request. Templates have no required-field flags, so the counter shows
answered questions and staff check completeness. The separate Step 3
form does not share these answers.

- [x] Split consultation, placement and university forms into sections. Save
  changed drafts when advancing and allow explicit saves before leaving.
- [x] Offer profile prefill for matching empty fields. Students can edit the
  values before saving. Never infer a passport name or Korean phone number.
- [x] Use API field conditions for yes/no follow-ups. Exam forms require the
  attendance choice. The source templates provide no general mandatory-field
  list, so advisors still verify completeness.

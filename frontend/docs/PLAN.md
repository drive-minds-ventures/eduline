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
| Navigation | Expo Router, routes in `src/app/` (see §2) |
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
| `academy` | Хэлний бэлтгэл академи | Mongolia (Eduline courses, UB) | `dino-egg-academy.png` | `#FBF1D9` eggshell | `#7A4E00` | Хөтөлбөр | M12 |
| `language` | Хэлний сургууль | Korea (university language centres) | `dino-young-language.png` | `#EEF8E4` | `#2F6B12` | Сургуулиуд | M14 |
| `higher` | Үндсэн хөтөлбөр | Bachelor / Master / PhD | `dino-graduate-higher.png` | `#E8EEF9` | `#17357F` | Сургуулиуд | M16 (from Mongolia) / M17 (from Korea) |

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
  academy/[courseId].tsx      M13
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
  contract/package.tsx        M34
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

### Phase 1 — App shell, state, mock data
- [ ] `src/data/types.ts`: `User`, `Group`, `JourneyStep`, `AcademyCourse`, `CourseSlot`, `LanguageSchool`,
      `University`, `UniProgram`, `QuizQuestion`, `QuizResult`, `DocumentItem` (status: verified/reviewing/uploading/missing),
      `Advisor`, `ChatMessage`, `Appointment`, `ServicePackage`, `PaymentInstallment`, `Notification`, `Article`, `PartnerOffer`
- [ ] `src/data/mock/*` fixtures using the artboards' names (Анужин, Зөвлөх Сараа, Ёнсэй, Кёнхи, Ханян …) and placeholders
- [ ] `src/data/hooks.ts` async-shaped hooks
- [ ] `src/state/session.ts` (zustand): `user`, `group`, `applyFrom`, `degree`, `journey`, `signIn/signOut/setGroup`
- [ ] `src/features/group.ts`: helpers `groupTheme(group)`, `journeyLabels(group)`, `chooseRoute(user)`, `homeVariant(user)`
- [ ] Route skeleton from §2 with placeholder screens (title + back) so every link resolves
- [ ] `(tabs)/_layout.tsx` using `<TabBar/>` from `src/ui`; choose-tab label from group; chat badge from unread count
- [ ] Root gate (auth → onboarding → tabs). A dev toggle in the gallery to switch group/applyFrom quickly

### Phase 2 — Onboarding & account (MVP) — M01–M08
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
- [ ] Form validation (phone length, password rules) with inline errors
- [ ] Keyboard-avoiding layout, sticky bottom CTA

### Phase 3 — Home, one per group (MVP) — M09, M10, M11
Shared shape: header (Logo + notifications IconButton with dot + avatar mascot) → **NextStepHero** (navy card,
group tag, greeting, mascot, NextStepCard "ДАРААГИЙН АЛХАМ · 2/5") → **JourneyStepper** card → 4 QuickActionTiles
→ group section (horizontal cards) → promo banner → news row.
- [ ] M09 academy: course cards carousel, free level-test banner (eggshell)
- [ ] M10 language: city chip row (Сөүл, Пусан, Тэжон, Инчон, Тэгү), school cards, KT partner banner → M42
- [ ] M11 higher: intake notice, matching universities, quiz promo → M21
- [ ] Build one `HomeScreen` with group-specific sections, not three copies

### Phase 4 — Step 2 "Choose" (MVP) — M12–M20, M48
- [ ] M12 Academy programs: SegmentedControl/chips (Бүгд, Анхан, Дунд, TOPIK), intro banner, ProgramCard with FactTiles + 2 buttons
- [ ] M13 Course detail: facts grid, time-slot radio list (seats / Дүүрсэн disabled), included checklist, sticky price + CTA → M25
- [ ] M14 Language schools: city avatars row, toggle chips, SchoolCard → M15
- [ ] M15 School detail: photo carousel placeholder, Tabs (Ерөнхий/Төлбөр/Дотуур байр/Виз), intake terms, fee rows, D-4 checklist → M26
- [ ] M16/M17 Universities (from Mongolia / from Korea): degree segmented, info banner (visa vs no-visa), chips, UniversityCard → M19
- [ ] M18 Filters (modal): chip groups, price range inputs, toggles; "accredited" only for applyFrom=mn
- [ ] M19 University detail: header image, facts, Tabs, program rows → M20, intake schedule, D-2 link (mn only)
- [ ] M20 Program detail: requirements vs "your status" checklist (✓ / ! ), scholarship rows, CTA → sets choice, journey step 2 done → M27
- [ ] M48 Saved: segmented (Сургууль · 2 / Хөтөлбөр · 1), saved rows with remove (heart) button
- [ ] Save/bookmark toggle wired to store

### Phase 5 — Journey & Step 3 Information (MVP) — M24–M29
- [ ] M24 Journey tab: progress ring hero (2/5) + vertical JourneyTimeline (done/now/next/locked) with "Үргэлжлүүлэх" → form
- [ ] M25 / M26 / M27 group forms: numbered FormSection cards (done/collapsed "Засах", open with fields), autosave badge "Хадгалагдсан"
- [ ] M28 Documents: checklist counter "5-аас 3 нь бэлэн", DocumentRow statuses (Шалгагдсан / Шалгаж байна / upload % / Дутуу + Оруулах). Use `expo-document-picker` / `expo-image-picker` (check SDK 58 docs)
- [ ] M29 Submitted: success state, AdvisorCard, next step → chat
- [ ] Journey state machine in store: completing step N unlocks N+1

### Phase 6 — Notifications, news, partners (MVP) — M39–M44
- [ ] M39 Notifications: segmented filters, grouped by day, unread dot, each item deep-links (see artboard links)
- [ ] M40 News list: featured promo, category chips, ArticleRow list
- [ ] M41 Article: hero placeholder, numbered key points, CTA card → universities
- [ ] M42 KT partner: offer cards with pills, "KT сайт" opens `expo-web-browser`
- [ ] M43 KT offer detail: fact tiles, required docs, numbered how-to steps, external CTA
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
- [ ] M30 Chat: advisor header, step-4 banner, ChatBubbles (in/out), inline appointment proposal card (Батлах / Өөр цаг), quick-reply chips, composer. Mock replies for now
- [ ] M31 Booking: topic chips, format cards (office/online), day strip, time grid, summary + submit
- [ ] M32 Appointment confirmed: details card, add to calendar (`expo-calendar`, check docs), reschedule/cancel
- [ ] M33 FAQ: category chips + accordion (`Collapsible` from `src/ui`)

### Phase 10 — Contract & payment (Phase 2) — M34–M38
- [ ] M34 Package & contract: service summary, included checklist, contract PDF row (Унших), agree Checkbox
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

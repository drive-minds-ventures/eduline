# Eduline Design System

Everything screens need lives in two folders:

- `src/theme/` — tokens (`import { colors, palette, typography, space, radius, size, shadow, groupThemes } from '@/theme'`)
- `src/ui/` — components (`import { Button, Text, Card, … } from '@/ui'`)

See them all rendered at **`/dev/design-system`** (the app currently opens there; `src/app/dev/design-system.tsx`).
When you add a component, add an example to that gallery too.

**Rules**
1. No raw hex / font sizes / font families in screens. Use `Text variant`, `colors.*`/`palette.*`, `radius.*`.
2. Icons: `import { Bell } from 'lucide-react-native'` then `<Icon icon={Bell} />` or pass to `IconButton`/`Button`.
   Find the icon whose shape matches the artboard SVG (they are Lucide paths) at https://lucide.dev/icons.
3. Every icon-only control needs `accessibilityLabel` (copy the artboard's `aria-label`).
4. Missing a pattern used on ≥2 screens? Add it to `src/ui/`. Used on one screen only? Keep it inside that
   screen's feature folder (`src/features/<feature>/components/`) but still built from tokens.

---

## Tokens

### Colour (`src/theme/colors.ts`)
| Token | Hex | Use |
|---|---|---|
| `palette.navy` / `colors.primary` | #06284B | brandbook dark blue: headings, primary buttons, active tab, links |
| `palette.navyPressed` | #031B33 | pressed primary |
| `palette.forest` | #2E8B3A | brandbook forest green: selection borders, progress, step lines (shapes only, not small text) |
| `palette.lime` / `colors.accent` | #C5E600 | brandbook lime: done dots, badges, accent buttons, always with navy on top; never text on white |
| `palette.limePressed` | #B2D000 | pressed accent button |
| `palette.greenText` / `colors.success` | #1F6A2B | green text on light bg (forest darkened to pass AA) |
| `palette.greenSoft` | #EAF4EB | selected chip fill, success tag, Хэлний бэлтгэл group |
| `palette.greenWash` | #F5FAF5 | selected option row |
| `palette.greenOnNavy` | #C5E600 | lime text on navy |
| `palette.eggshell` | #FBF1D9 | Сургалтын төв group, free/promo banners |
| `palette.eggshellText` | #7A4E00 | text on eggshell / amber |
| `palette.ink` / `colors.text` | #1B2433 | body text |
| `palette.slate` / `colors.textMuted` | #5B6475 | secondary text, inactive tab |
| `palette.slateLight` | #6B7487 | placeholders |
| `palette.ground` / `colors.background` | #F5F7FA | screen background |
| `palette.line` / `colors.border` | #E3E8F0 | card border |
| `palette.lineStrong` / `colors.borderStrong` | #D5DCE8 | inputs, chips, outline buttons |
| `palette.divider` | #EEF1F5 | list dividers, neutral tag |
| `palette.track` | #E9EDF4 | segmented control track |
| `palette.dotIdle` | #C3CBD9 | idle step dots, dashed locked card |
| `palette.blueSoft` | #E6ECF2 | info tiles, Үндсэн анги group, icon tiles |
| `palette.onNavyMuted` | #C9D6E3 | secondary text on navy |
| `palette.amberSoft` | #FFF1D6 | "next" / warning tag |
| `palette.red` / `redDeep` / `redSoft` | #D93025 / #B3261E / #FDECEA | badges, errors, destructive |
| `palette.purple` / `purpleSoft` | #5B2A86 / #F3E8FF | level test, Phase-2 tag |

### Typography (`src/theme/typography.ts`)
Montserrat ExtraBold for headings (navy by default), Inter for UI. Use `<Text variant="…">`.

| Variant | Font / size | Use |
|---|---|---|
| `display` | Montserrat 800 / 28 | auth screen titles |
| `h1` | 26 | tab-screen titles, home greeting |
| `h2` | 22 | detail hero titles |
| `h3` | 20 | titles on navy cards |
| `h4` | 18 | section headers, compact header title |
| `h5` | 16 | group / option card titles |
| `title` | Inter 700 / 16 | card titles |
| `bodyLg` / `bodyLgStrong` | 15 | paragraphs, list rows |
| `body` / `bodyStrong` / `bodyBold` | 14 | default |
| `label` | Inter 600 / 13 | form labels |
| `caption` / `captionStrong` | 13 | meta, links |
| `small` / `smallStrong` | 12 | tags, tiles |
| `kicker` | Inter 700 / 11 uppercase, tracked | eyebrows "ДАРААГИЙН АЛХАМ · 2/5" |
| `tab` / `tabActive` | 11 | tab bar |
| `button` / `buttonMd` / `buttonSm` | 16 / 15 / 14 bold | inside buttons |

### Layout (`src/theme/layout.ts`)
- `space[1..14]` 4-pt scale. Screen gutters: `screen.paddingX` 20 (tabs, lists), `screen.paddingXForm` 24 (auth, forms). Section gap 18.
- `radius`: `md` 10 · `lg` 12 (inputs, icon buttons) · `xl` 14 (primary button) · `card` 16 · `lgCard` 18 · `hero` 24 · `sheet` 36 · `pill`.
- `size`: buttonLg 52 · buttonMd 46 · buttonSm 40 · buttonXs 36 · input 48 · chip 36/40 · iconButton 44 · tag 24 · tabBar 84.
- `shadow.segment`, `shadow.fab`, `shadow.knob`. Cards are flat (border, no shadow).

### Groups (`src/theme/groups.ts`)
`groupThemes[group]` → `{ title, kicker, description, mascot, soft, accentText, softText, chooseLabel, steps[5] }`.
`mascots.academy | language | higher` are the dino PNGs. Use these instead of branching on group in screens.

---

## Components (`src/ui/`)

### Text & icons
- **`Text`** `variant`, `color` (token name or hex), `align`. Headings default to navy and get `accessibilityRole="header"`.
- **`Icon`** `icon` (Lucide component), `size` 20, `color` token/hex, `strokeWidth` 2.

### Actions
- **`Button`** `label`, `variant`: `primary` · `secondary` (navy outline) · `outline` (light outline) · `accent` (green) · `soft` · `ghost` · `danger`; `size`: `lg` 52 · `md` 46 · `sm` 40 · `xs` 36; `iconLeft`/`iconRight`, `loading`, `disabled`, `flex` (share a row), `inline` (shrink to content).
- **`IconButton`** 44×44, `variant`: `outlined` (default header button) · `plain` · `ghost` · `onPrimary`; `dot` for unread; `accessibilityLabel` required.
- **`Chip`** `variant`: `choice` (selected = green-soft + green border) · `solid` (selected = navy); `size` md 36 / lg 40; `flex`.

### Inputs
- **`TextField`** `label`, `optional` ("(заавал биш)"), `prefix` ("+976"), `password` (eye toggle), `hint`, `error`, `left` (eg. search icon), `right`. Passes through TextInput props.
- **`OtpInput`** `value`, `onChange`, `length` 6. SMS autofill enabled.
- **`SegmentedControl`** `options[{value,label}]`, `value`, `onChange`, `height` 38/40.
- **`Switch`** 46×28 navy. **`Checkbox`** with `label` (string or node) and `required` star. **`RadioDot`** green check circle.
- **`PasswordStrength`** `score` 0–3.

### Selection cards
- **`GroupRadioCard`** `group`, `selected`, `badge?` — M07, M46.
- **`OptionCard`** title + subtitle, navy border when selected — apply-from, booking format, payment plan.
- **`OptionRow`** lettered quiz answer — M22.

### Content
- **`Card`** `variant`: `default` (border) · `highlight` (2px navy) · `dashed` (locked) · `soft` (+ `tint`); `onPress`, `padding`, `radius`.
- **`Tag`** `tone`: `success` · `accent` · `primary` · `info` · `warning` · `neutral` · `danger` · `purple` · `onPrimary`; `size` sm/md/lg; `icon`.
- **`CountBadge`**, **`Dot`**, **`Avatar`** (`initial` or `group` mascot, `ring`), **`IconTile`** (rounded square icon).
- **`ListRow`** menu/settings row: `icon` (+`iconTile`), `title`, `subtitle`, `value`, `right`, chevron automatic when `onPress`, `destructive`.
- **`KeyValueRow`** label ↔ value (fees, receipts). **`FactTile`** label + bold value, `tone` outlined/soft/ground or any `tint`; `size` md / sm (list cards).
- **`UnderlineTabs`** text tabs with a navy underline (M15, M19).
- Text safety: `CheckItem` children, `KeyValueRow` value and `Checkbox` label wrap non-element content in `<Text>` automatically — `"Label: {value}"` is safe.
- **`CheckItem`** green-tick line. **`NumberBadge`** numbered circle `state` idle/active/done/soft.
- **`SectionHeader`** title, subtitle, action link. **`InfoBanner`** tinted notice. **`ImagePlaceholder`**. **`Divider`**.
- **`ProgressBar`**, **`ProgressSegments`** (onboarding "▬▬ 1/2").
- **`Logo`** (`inverse` on navy), **`Mascot`** (`group`, `height`).

### Journey (Eduline-specific)
- **`StepStateTag`** `state`: `done` · `now` · `next` · `locked`.
- **`NextStepCard`** white card in the navy home hero: `step`, `title`, `icon`, `onPress`.
- **`JourneyStepper`** horizontal 5-dot tracker: `labels` (use `groupThemes[g].steps`), `current` (1-based).
- **`JourneyTimeline`** vertical M24 list: `steps[{n,title,description,state,meta?,progress?,action?}]`.
- **`ProgressRing`** donut for navy hero: `value`, `total`.
- **`QuickActionTile`** + **`QuickActions`** row — home shortcuts.

### Screen scaffolding
- **`Screen`** safe-area + scroll + background. `header`, `footer` (sticky, safe-area aware), `padding` `list`|`form`|`none`, `gap`, `keyboard`, `inTabs`, `safeTop`.
- **`ScreenHeader`** `variant` `compact` (back + title row) or `large` (back on top, h1 below); `right` slot.
- **`StickyFooter`** white bar with top border; used by `Screen footer`.
- **`Collapsible`** accordion row (FAQ, form sections).
- **`TabBar`** presentational 5-tab bar with raised Journey button: `active`, `onPress`, `chooseLabel`, `chatBadge`. Phase 1 wires it as `tabBar` in `(tabs)/_layout.tsx`.

### Not built yet (build in the phase that first needs them)
Feature-local for now (promote to `src/ui/` when a second screen needs them): UniversityCard / ProgramRow / UniBanner / UniLogo (`src/features/universities/components.tsx`), LanguageGlance / Rounds / ScholarshipList / TuitionList / DormList (`features/universities/detailSections.tsx`), CourseCard (`features/academy`), SchoolCard + city avatars (`features/languageSchools`), SaveButton / SavedHeaderButton (`features/saved`), SectionCard / UploadTile (`features/step3/components.tsx`), DocumentRow (`app/step3/documents.tsx`).
Still to build:
ChatBubble & Composer, DayPicker & TimeGrid (Phase 9), InstallmentRow (Phase 10), NotificationRow & ArticleRow (Phase 6).
Promote any of them to `src/ui/` once a second screen needs it.

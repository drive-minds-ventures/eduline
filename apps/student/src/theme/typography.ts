import type { TextStyle } from 'react-native';

/**
 * Fonts: Montserrat ExtraBold for titles, Inter for UI text.
 * Both cover Mongolian Cyrillic (Ө, Ү). Loaded in src/app/_layout.tsx via `fontAssets`.
 */
export const fontFamily = {
  headingBold: 'Montserrat_700Bold',
  heading: 'Montserrat_800ExtraBold',
  regular: 'Inter_400Regular',
  medium: 'Inter_500Medium',
  semibold: 'Inter_600SemiBold',
  bold: 'Inter_700Bold',
} as const;

const heading = (size: number, lineHeight: number): TextStyle => ({
  fontFamily: fontFamily.heading,
  fontSize: size,
  lineHeight,
  letterSpacing: -0.01 * size,
});

/**
 * Type scale (pt). Names map to how the artboards use each size:
 * display  28  M01/M02 screen titles
 * h1       26  tab-screen titles, home greeting
 * h2       22  hero titles on detail screens
 * h3       20  card titles on navy heroes
 * h4       18  section headers ("Eduline академийн хөтөлбөр")
 * h5       16  group/option card titles (Montserrat)
 * title    16  Inter bold card titles, list emphasis
 * bodyLg   15  intro paragraphs, list rows
 * body     14  default UI text
 * label    13  form labels (semibold)
 * caption  13  meta text, links ("Дэлгэрэнгүй ›")
 * small    12  tags, tile labels
 * kicker   11  UPPERCASE eyebrow ("ДАРААГИЙН АЛХАМ · 2/5")
 * tab      11  tab-bar labels
 */
export const typography = {
  display: heading(28, 34),
  h1: heading(26, 32),
  h2: heading(22, 28),
  h3: heading(20, 26),
  h4: heading(18, 24),
  h5: heading(16, 21),

  title: { fontFamily: fontFamily.bold, fontSize: 16, lineHeight: 22 },
  bodyLg: { fontFamily: fontFamily.regular, fontSize: 15, lineHeight: 23 },
  bodyLgStrong: { fontFamily: fontFamily.semibold, fontSize: 15, lineHeight: 22 },
  body: { fontFamily: fontFamily.regular, fontSize: 14, lineHeight: 20 },
  bodyStrong: { fontFamily: fontFamily.semibold, fontSize: 14, lineHeight: 20 },
  bodyBold: { fontFamily: fontFamily.bold, fontSize: 14, lineHeight: 20 },
  label: { fontFamily: fontFamily.semibold, fontSize: 13, lineHeight: 18 },
  caption: { fontFamily: fontFamily.regular, fontSize: 13, lineHeight: 18 },
  captionStrong: { fontFamily: fontFamily.semibold, fontSize: 13, lineHeight: 18 },
  small: { fontFamily: fontFamily.regular, fontSize: 12, lineHeight: 16 },
  smallStrong: { fontFamily: fontFamily.bold, fontSize: 12, lineHeight: 16 },
  kicker: {
    fontFamily: fontFamily.bold,
    fontSize: 11,
    lineHeight: 14,
    letterSpacing: 0.66,
    textTransform: 'uppercase',
  },
  tab: { fontFamily: fontFamily.medium, fontSize: 11, lineHeight: 14 },
  tabActive: { fontFamily: fontFamily.bold, fontSize: 11, lineHeight: 14 },

  button: { fontFamily: fontFamily.bold, fontSize: 16, lineHeight: 20 },
  buttonMd: { fontFamily: fontFamily.bold, fontSize: 15, lineHeight: 20 },
  buttonSm: { fontFamily: fontFamily.bold, fontSize: 14, lineHeight: 18 },
} satisfies Record<string, TextStyle>;

export type TypographyVariant = keyof typeof typography;

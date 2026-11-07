/**
 * Eduline colour tokens — extracted from the design canvas (docs/design-spec).
 * Screens must use these names, never raw hex values.
 */
export const palette = {
  // Brand
  navy: '#17357F', // "Deep blue" — headings, primary buttons, active states
  navyPressed: '#0F2459',
  green: '#8BD449', // "Mascot green" — highlight, selection, progress
  greenText: '#2F6B12', // green text on light backgrounds
  greenSoft: '#EEF8E4',
  greenWash: '#F7FCF2', // selected option row background
  greenOnNavy: '#C9F0A6', // green text on navy
  greenTint: 'rgba(139,212,73,0.22)', // tag background on navy
  eggshell: '#FBF1D9', // Academy group
  eggshellText: '#7A4E00',
  eggshellTextDeep: '#4A3A12',

  // Neutrals
  ink: '#1B2433', // body text
  inkSoft: '#2A3346', // long-form article text
  slate: '#5B6475', // secondary text
  slateLight: '#6B7487', // placeholder
  ground: '#F5F7FA', // app background
  white: '#FFFFFF',
  line: '#E3E8F0', // card borders
  lineStrong: '#D5DCE8', // input / chip / outline button borders
  divider: '#EEF1F5', // list dividers, neutral soft fill
  track: '#E9EDF4', // segmented control track
  dotIdle: '#C3CBD9', // unfilled step dots, dashed locked border

  // Blue family
  blueSoft: '#E8EEF9',
  blueRing: '#D9E2F5',
  blueMuted: '#7B8BB0', // placeholder icon on blueSoft
  onNavyMuted: '#C9D3EA', // secondary text on navy

  // Status
  amberSoft: '#FFF1D6',
  amberText: '#7A4E00',
  red: '#D93025',
  redDeep: '#B3261E',
  redSoft: '#FDECEA',
  purple: '#5B2A86',
  purpleSoft: '#F3E8FF',
} as const;

/** Semantic aliases — prefer these in components. */
export const colors = {
  primary: palette.navy,
  primaryPressed: palette.navyPressed,
  onPrimary: palette.white,
  onPrimaryMuted: palette.onNavyMuted,
  accent: palette.green,
  onAccent: palette.navy,

  background: palette.ground,
  surface: palette.white,
  text: palette.ink,
  textMuted: palette.slate,
  textPlaceholder: palette.slateLight,
  heading: palette.navy,
  link: palette.navy,

  border: palette.line,
  borderStrong: palette.lineStrong,
  divider: palette.divider,

  success: palette.greenText,
  successSoft: palette.greenSoft,
  warning: palette.amberText,
  warningSoft: palette.amberSoft,
  danger: palette.red,
  dangerSoft: palette.redSoft,
  info: palette.navy,
  infoSoft: palette.blueSoft,

  overlay: 'rgba(15,27,56,0.45)',
} as const;

export type ColorToken = keyof typeof colors;

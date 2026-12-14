/**
 * Eduline colour tokens. Brand colours follow the Eduline brandbook (logo C, Dec 2026):
 * dark blue #06284B, forest green #2E8B3A, lime #C5E600.
 * Screens must use these names, never raw hex values.
 */
export const palette = {
  // Brand: the three brandbook colours (dark blue leads, forest green, lime accent)
  navy: '#06284B', // "Dark blue": headings, primary buttons, active states
  navyPressed: '#031B33',
  forest: '#2E8B3A', // "Forest green": progress, selected borders, done states (shapes, not small text)
  lime: '#C5E600', // "Lime green": accent fills with navy text or icons on top; never text on white
  limePressed: '#B2D000',
  greenText: '#1F6A2B', // green text on light backgrounds (forest green darkened for AA contrast)
  greenSoft: '#EAF4EB',
  greenWash: '#F5FAF5', // selected option row background
  greenOnNavy: '#C5E600', // lime text on navy
  greenTint: 'rgba(197,230,0,0.22)', // tag background on navy
  eggshell: '#FBF1D9', // Сургалтын төв group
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
  blueSoft: '#E6ECF2',
  blueRing: '#D3DEE8',
  blueMuted: '#6F849A', // placeholder icon on blueSoft
  onNavyMuted: '#C9D6E3', // secondary text on navy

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
  accent: palette.lime,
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

  overlay: 'rgba(3,27,51,0.45)',
} as const;

export type ColorToken = keyof typeof colors;

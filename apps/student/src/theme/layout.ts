import type { ViewStyle } from 'react-native';

/** 4-pt spacing scale. Artboard screens use 20–24 side padding and 12–18 gaps. */
export const space = {
  0: 0,
  1: 4,
  2: 8,
  3: 12,
  4: 16,
  5: 20,
  6: 24,
  7: 28,
  8: 32,
  10: 40,
  12: 48,
  14: 56,
} as const;

/** Standard screen gutters. */
export const screen = {
  paddingX: 20, // tab screens and lists
  paddingXForm: 24, // auth / form screens
  sectionGap: 18,
  width: 390, // artboard width
} as const;

export const radius = {
  xs: 4,
  sm: 8,
  md: 10, // segments, small tiles, icon tiles 36–40
  lg: 12, // inputs, icon buttons, fact tiles, md buttons
  xl: 14, // primary buttons, slots
  card: 16, // cards
  lgCard: 18, // banners, group cards
  hero: 24, // home hero
  sheet: 36, // welcome hero bottom corners
  pill: 999,
} as const;

/** Control heights. */
export const size = {
  buttonLg: 52,
  buttonMd: 46,
  buttonSm: 40,
  buttonXs: 36,
  input: 48,
  chip: 36,
  chipLg: 40,
  iconButton: 44,
  tag: 24,
  tabBar: 84,
  tabFab: 56,
} as const;

export const shadow = {
  /** selected segment */
  segment: {
    shadowColor: '#000',
    shadowOpacity: 0.08,
    shadowRadius: 3,
    shadowOffset: { width: 0, height: 1 },
    elevation: 1,
  },
  /** raised Journey button in the tab bar */
  fab: {
    shadowColor: '#17357F',
    shadowOpacity: 0.28,
    shadowRadius: 16,
    shadowOffset: { width: 0, height: 6 },
    elevation: 6,
  },
  /** switch knob */
  knob: {
    shadowColor: '#000',
    shadowOpacity: 0.2,
    shadowRadius: 3,
    shadowOffset: { width: 0, height: 1 },
    elevation: 2,
  },
} satisfies Record<string, ViewStyle>;

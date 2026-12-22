import type { LookPrefs } from './look';
const one = <T,>(xs: readonly T[]) => xs[Math.floor(Math.random() * xs.length)];
/** A random look that still reads well: only tested themes, and never text size, spacing or anything a person needs. */
export const surprise = (): Partial<LookPrefs> => ({
  theme: one(['ocean', 'forest', 'blossom', 'lavender', 'steppe', 'white', 'eduline'] as const), accent: undefined, seasonal: undefined,
  mode: one(['light', 'light', 'dark'] as const), background: one(['plain', 'gradient', 'paper', 'ulzii'] as const),
  side: one(['theme', 'light', 'dark', 'accent'] as const), corners: one(['sharp', 'normal', 'round'] as const),
  cards: one(['normal', 'flat', 'outline', 'raised'] as const), font: one(['inter', 'rounded', 'book'] as const),
});

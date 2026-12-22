export type ThemeId = 'eduline' | 'ocean' | 'forest' | 'blossom' | 'lavender' | 'steppe' | 'white' | 'contrast';
export interface ThemeColours { page: string; card: string; side: string; accent: string }
export interface LookPrefs {
  theme?: ThemeId | 'custom';
  /** The person's own theme ("Build your own"). */
  custom?: ThemeColours & { name?: string };
  /** Overrides the theme's accent. */
  accent?: string;
  mode?: 'light' | 'dark' | 'evening';
  /** Themes that follow the season; the chosen theme otherwise. */
  seasonal?: boolean;
  background?: 'plain' | 'gradient' | 'paper' | 'ulzii' | 'photo';
  /** An id from me.photos. Never sent to a colleague: only its owner can open it. */
  photo?: string;
  side?: 'theme' | 'light' | 'dark' | 'accent' | 'glass';
  corners?: 'sharp' | 'normal' | 'round';
  cards?: 'normal' | 'flat' | 'outline' | 'raised';
  glass?: boolean;
  safeColours?: boolean;
  font?: 'inter' | 'rounded' | 'book' | 'easy' | 'system' | 'mono';
  bold?: boolean;
  text?: 'small' | 'normal' | 'large' | 'xl';
  zoom?: 90 | 100 | 110 | 120 | 130;
  spacing?: 'roomy' | 'normal' | 'tight';
  rows?: 'low' | 'normal' | 'high';
  width?: 'narrow' | 'normal' | 'full';
  motion?: 'off' | 'calm' | 'normal' | 'lively';
}

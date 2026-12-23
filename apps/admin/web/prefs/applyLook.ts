// Turns a person's look into the page's design tokens. styles.css has the standard ones in :root; what differs is set
// on <html>, so a person who changed nothing gets exactly the standard page.
import type { LookPrefs, ThemeColours, ThemeId } from './look';
import { photoUrl } from './photos';

type RGB = [number, number, number];
export const isHex = (c: unknown): c is string => typeof c === 'string' && /^#[0-9a-f]{6}$/i.test(c);
const rgb = (h: string): RGB => { const n = parseInt(h.slice(1), 16); return [n >> 16, (n >> 8) & 255, n & 255]; };
const hex = (c: RGB) => `#${c.map((x) => Math.round(Math.max(0, Math.min(255, x))).toString(16).padStart(2, '0')).join('')}`;
/** a with share k of b in it */
export const mix = (a: string, b: string, k: number) => { const x = rgb(a), y = rgb(b); return hex([0, 1, 2].map((i) => x[i] + (y[i] - x[i]) * k) as RGB); };
export function luminance(h: string) {
  const [r, g, b] = rgb(h).map((v) => { const s = v / 255; return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
/** White is easier to read on it than black. */
export const isNight = (h: string) => luminance(h) < 0.18;
export function contrast(a: string, b: string) { const x = luminance(a), y = luminance(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); }
/** The colour, moved toward black or white only as far as it takes to be read on every background given. */
export function readable(c: string, on: string[], min = 4.5) {
  const to = isNight(on[0]) ? '#ffffff' : '#000000';
  for (let k = 0; k <= 1; k += 0.05) { const x = mix(c, to, k); if (on.every((b) => contrast(x, b) >= min)) return x; }
  return to;
}

export const THEMES: Record<ThemeId, ThemeColours> = {
  eduline: { page: '#f5efe4', card: '#fffcf6', side: '#fffcf6', accent: '#06284b' },
  ocean: { page: '#e8f1f7', card: '#fbfdff', side: '#f3f9fd', accent: '#0b5c8a' },
  forest: { page: '#eaf1e6', card: '#fbfdf8', side: '#f2f8ee', accent: '#25663a' },
  blossom: { page: '#fbecf1', card: '#fffafc', side: '#fff3f7', accent: '#a3295f' },
  lavender: { page: '#efebf8', card: '#fdfcff', side: '#f6f3fd', accent: '#5a3ea6' },
  steppe: { page: '#f6edd8', card: '#fffcf3', side: '#fdf5e2', accent: '#8a4b12' },
  white: { page: '#f6f7f9', card: '#ffffff', side: '#ffffff', accent: '#1f4fbf' },
  contrast: { page: '#ffffff', card: '#ffffff', side: '#ffffff', accent: '#0000b8' },
};
const SEASON: ThemeId[] = ['ocean', 'ocean', 'blossom', 'blossom', 'blossom', 'forest', 'forest', 'forest', 'steppe', 'steppe', 'steppe', 'ocean'];

export const FONTS: Record<NonNullable<LookPrefs['font']>, string> = {
  inter: '',
  rounded: "'Nunito Variable', 'Noto Sans KR Variable', 'Malgun Gothic', 'Apple SD Gothic Neo', sans-serif",
  book: "'Literata Variable', Georgia, 'Noto Serif', 'Noto Sans KR Variable', serif",
  easy: "Verdana, 'DejaVu Sans', 'Noto Sans KR Variable', 'Malgun Gothic', 'Apple SD Gothic Neo', sans-serif",
  system: "system-ui, -apple-system, 'Segoe UI', 'Malgun Gothic', 'Apple SD Gothic Neo', sans-serif",
  mono: "'JetBrains Mono Variable', Consolas, 'Noto Sans KR Variable', Menlo, monospace",
};
const TEXT = { small: 0.92, normal: 1, large: 1.12, xl: 1.25 } as const;
const pick = <T extends string>(v: unknown, all: Record<T, unknown>): T | undefined => (typeof v === 'string' && Object.hasOwn(all, v) ? (v as T) : undefined);

export function isDark(look: LookPrefs, now = new Date()) {
  const h = now.getHours();
  return look.mode === 'dark' || (look.mode === 'evening' && (h >= 18 || h < 7));
}

/** The four colours a look starts from (before dark mode). */
export function coloursOf(look: LookPrefs, now = new Date()): ThemeColours {
  let t: ThemeColours = THEMES[pick(look.theme, THEMES) || 'eduline'];
  const c = look.custom;
  if (look.theme === 'custom' && c && [c.page, c.card, c.side, c.accent].every(isHex)) t = c;
  if (look.seasonal) t = THEMES[SEASON[now.getMonth()]];
  return isHex(look.accent) ? { ...t, accent: look.accent } : t;
}

/** Every token a look changes. Empty for the standard theme in light mode: styles.css stays as written. */
export function tokensOf(look: LookPrefs, now = new Date()): Record<string, string> {
  const dark = isDark(look, now);
  const c = coloursOf(look, now);
  const standard = !dark && c === THEMES.eduline;
  const v: Record<string, string> = {};
  if (!standard) {
    const black = look.theme === 'contrast' && !look.seasonal;
    // A page darker than its card's text would allow (a custom theme's dark page) is treated as a dark theme
    const night = dark || isNight(c.card);
    // Text has one colour everywhere, so a page or sidebar on the other side of dark than the cards is brought over
    const same = (x: string) => (isNight(x) === isNight(c.card) ? x : mix(c.card, x, 0.12));
    const page = dark ? (black ? '#000000' : mix('#131518', c.accent, 0.07)) : same(c.page);
    const card = dark ? (black ? '#0b0b0b' : mix('#1d2025', c.accent, 0.08)) : c.card;
    const side = dark ? (black ? '#000000' : mix('#191c20', c.accent, 0.08)) : same(c.side);
    const ink = night ? '#f0ece4' : black ? '#000000' : '#2a2721';
    const text = readable(ink, [card, page], 7);
    const accent = readable(c.accent, [card, page, mix(card, c.accent, night ? 0.22 : 0.1)], 4.6);
    const line = black ? 0.45 : night ? 0.14 : 0.11;
    Object.assign(v, {
      '--bg': page, '--surface': card, '--side': side,
      '--surface-2': mix(card, page, 0.45), '--surface-3': mix(night ? card : page, text, night ? 0.09 : 0.03), '--hover': mix(card, text, 0.04),
      '--border': mix(card, text, line), '--border-strong': mix(card, text, line * 2), '--border-hover': mix(card, text, line * 2.8),
      '--text': text, '--text-2': readable(mix(text, card, 0.2), [card, page], 6), '--text-3': readable(mix(text, card, 0.34), [card, page], 4.6),
      '--brand': accent, '--brand-600': mix(accent, night ? '#ffffff' : '#000000', 0.22), '--brand-ink': accent,
      '--brand-50': mix(card, accent, night ? 0.16 : 0.09), '--brand-100': mix(card, accent, night ? 0.28 : 0.19), '--brand-light': mix(accent, '#ffffff', 0.35),
      '--brand-rgb': rgb(accent).join(', '), '--on-brand': contrast('#ffffff', accent) >= 4.5 ? '#ffffff' : '#000000',
    });
    if (night) Object.assign(v, NIGHT);
    else Object.assign(v, STATUS);
  }
  if (look.safeColours) Object.assign(v, isNight(v['--surface'] || '#fffcf6') ? SAFE_NIGHT : SAFE);
  if (!standard) for (const k of Object.keys(STATUS)) v[k] = readable(v[k], [v['--surface'], v['--bg']], 4.5);
  const font = FONTS[pick(look.font, FONTS) || 'inter'];
  if (font) v['--font'] = font;
  const fs = TEXT[pick(look.text, TEXT) || 'normal'];
  if (fs !== 1) v['--fs'] = String(fs);
  return v;
}

const STATUS = { '--success': '#0f8a56', '--warning': '#b54708', '--danger': '#c01f2f', '--violet': '#6e3fd1' };
const NIGHT: Record<string, string> = {
  '--success': '#4cc38a', '--success-50': '#17342a', '--success-200': '#2b5d47', '--success-ink': '#a4e6c5',
  '--warning': '#f2ab66', '--warning-50': '#382a1b', '--warning-200': '#6d4d2b', '--warning-ink': '#fbd3a8',
  '--danger': '#f78a94', '--danger-50': '#3c2226', '--danger-200': '#743a41', '--danger-ink': '#ffc4c9',
  '--violet': '#b79bf5', '--violet-50': '#2c2641', '--on-status': '#15130f', '--stale': '#e08a2c',
  '--good-bg': '#17342a', '--good-ink': '#a4e6c5', '--bad-bg': '#3c2226', '--bad-ink': '#ffc4c9', '--wait-bg': '#382a1b', '--wait-ink': '#fbd3a8',
  '--toast-bg': '#ece7dc', '--toast-ink': '#23201a', '--ink-rgb': '0, 0, 0', '--ess': '#ff9166',
  '--phase-deal': '#7d80f5', '--phase-deal-50': '#25264a', '--phase-deal-ink': '#b9bbff', '--phase-spa': '#2ba89c', '--phase-spa-50': '#163533', '--phase-spa-ink': '#8fdcd4',
};
/** Blue, amber and magenta-red stay apart for the common kinds of colour blindness; badges also get a sign. */
const SAFE: Record<string, string> = {
  '--success': '#00639c', '--success-50': '#e3f0f9', '--success-200': '#a5cfe8', '--success-ink': '#004a75', '--good-bg': '#d9ecf8', '--good-ink': '#004a75',
  '--warning': '#8a5300', '--warning-50': '#fff1d2', '--warning-200': '#eec77a', '--warning-ink': '#6b4000', '--wait-bg': '#ffeabd', '--wait-ink': '#6b4000',
  '--danger': '#a8123e', '--danger-50': '#fbe6ec', '--danger-200': '#eeb0c2', '--danger-ink': '#7d0c2d', '--bad-bg': '#f9d9e2', '--bad-ink': '#7d0c2d',
};
const SAFE_NIGHT: Record<string, string> = {
  '--success': '#6cbcf0', '--success-50': '#15303f', '--success-200': '#2a5873', '--success-ink': '#b5defa', '--good-bg': '#15303f', '--good-ink': '#b5defa',
  '--warning': '#f3bd4f', '--warning-50': '#372b14', '--warning-200': '#6b5323', '--warning-ink': '#fbe0a6', '--wait-bg': '#372b14', '--wait-ink': '#fbe0a6',
  '--danger': '#ff8fb0', '--danger-50': '#40202b', '--danger-200': '#7a3a4e', '--danger-ink': '#ffc9d8', '--bad-bg': '#40202b', '--bad-ink': '#ffc9d8',
};

/** Keys of prefs.data that are a person's own work, not settings: kept when the tab is reset, never in a look. */
export const PRIVATE = ['stars', 'pins', 'tags', 'studentTags', 'notes', 'checks', 'studentNotes', 'reports'];

const DATA = ['dark', 'bg', 'side', 'corners', 'cards', 'glass', 'safe', 'bold', 'spacing', 'rows', 'width', 'motion', 'textsize', 'zoom'] as const;
const LAST = 'et_last_look';
let was: string[] = [];

/** Puts a look on the page. */
export function applyLook(look: LookPrefs, photos: string[] = []) {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  const v = tokensOf(look);
  const dark = isNight(v['--surface'] || '#fffcf6');
  const photo = look.background === 'photo' && look.photo && photos.includes(look.photo) ? look.photo : '';
  if (photo) v['--page-photo'] = `url("${photoUrl(photo)}")`;
  const zoom = Number(look.zoom);
  if ([90, 110, 120, 130].includes(zoom)) v['--zoom'] = String(zoom / 100);
  const data: Record<(typeof DATA)[number], string | undefined> = {
    dark: dark ? '1' : undefined, bg: look.background === 'photo' && !photo ? undefined : look.background,
    side: look.side, corners: look.corners, cards: look.cards, glass: look.glass ? '1' : undefined, safe: look.safeColours ? '1' : undefined,
    bold: look.bold ? '1' : undefined, spacing: look.spacing, rows: look.rows, width: look.width, motion: look.motion,
    textsize: v['--fs'] ? look.text : undefined, zoom: v['--zoom'] ? '1' : undefined,
  };
  put(root, v, data);
  try { localStorage.setItem(LAST, JSON.stringify({ v, data })); } catch { /* private mode */ }
  window.dispatchEvent(new Event('et-look'));
}

function put(root: HTMLElement, v: Record<string, string>, data: Record<string, string | undefined>) {
  for (const k of was) if (!(k in v)) root.style.removeProperty(k);
  for (const [k, x] of Object.entries(v)) root.style.setProperty(k, x);
  was = Object.keys(v);
  for (const k of DATA) { const x = data[k]; if (typeof x === 'string' && x !== 'normal' && x !== 'plain' && x !== 'theme') root.dataset[k] = x; else delete root.dataset[k]; }
  root.style.colorScheme = data.dark ? 'dark' : 'light';
}

/** Before React starts: the last look used in this browser, so a dark page doesn't flash white. */
export function paintLastLook() {
  try { const x = JSON.parse(localStorage.getItem(LAST) || 'null'); if (x?.v && x?.data) put(document.documentElement, x.v, x.data); } catch { /* standard look */ }
}
/** The sign-in page is nobody's: standard, and the next person doesn't see the last one's look. */
export function forgetLastLook() {
  try {
    localStorage.removeItem(LAST);
    // Student names in stars, pins and notes don't stay behind on a shared computer
    for (const k of Object.keys(localStorage)) if (k.startsWith('et_prefs_')) {
      const p = JSON.parse(localStorage.getItem(k) || '{}');
      if (p?.data) { for (const x of PRIVATE) delete p.data[x]; localStorage.setItem(k, JSON.stringify(p)); }
    }
  } catch { /* ignore */ }
  if (typeof document !== 'undefined') put(document.documentElement, {}, {});
}

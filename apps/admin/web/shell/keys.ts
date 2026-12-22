// The person's own keyboard shortcuts. A shortcut only opens a page: nothing is approved, paid, sent or published by a key.
// Stored by the key's place on the keyboard (KeyboardEvent.code), so it works with a Mongolian or Korean layout too.
const COMBO = /^(g |alt\+)(Key[A-Z]|Digit[0-9])$/;
/** Alt with these opens a browser's own menus. */
const TAKEN = ['alt+KeyD', 'alt+KeyE', 'alt+KeyF'];

export const goodCombo = (c: string) => COMBO.test(c) && !TAKEN.includes(c);
export const keyLabel = (code: string) => code.replace(/^(Key|Digit)/, '');
/** "g KeyS" as ["G", "S"], "alt+Digit1" as ["Alt", "1"]. */
export const comboParts = (c: string) => { const m = COMBO.exec(c); return m ? [m[1] === 'g ' ? 'G' : 'Alt', keyLabel(m[2])] : []; };

/** Only good shortcuts to places inside the dashboard. */
export function cleanKeys(v: unknown): Record<string, string> {
  if (!v || typeof v !== 'object' || Array.isArray(v)) return {};
  return Object.fromEntries(Object.entries(v).filter(([k, p]) => goodCombo(k) && typeof p === 'string' && p.startsWith('/')));
}

interface Press { code: string; altKey: boolean; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }
/** The shortcut a key press makes. `afterG`: G was pressed just before. */
export function comboOf(e: Press, afterG: boolean): string | null {
  if (e.ctrlKey || e.metaKey || e.shiftKey) return null;
  const c = e.altKey ? `alt+${e.code}` : afterG ? `g ${e.code}` : '';
  return goodCombo(c) ? c : null;
}

/** Give a page its shortcut: a page has one, and a shortcut opens one page. */
export function withKey(keys: Record<string, string>, combo: string | null, path: string): Record<string, string> {
  const out = Object.fromEntries(Object.entries(keys).filter(([k, p]) => p !== path && k !== combo));
  if (combo) out[combo] = path;
  return out;
}

/** Keys belong to what the person is typing in, or to an open dialog. */
export function isTyping(target: EventTarget | null, doc: Document = document): boolean {
  const el = target as HTMLElement | null;
  if (el?.closest?.('input, textarea, select, [contenteditable=""], [contenteditable="true"], .grid-wrap')) return true;
  return !!doc.querySelector('[role="dialog"][aria-modal="true"]');
}

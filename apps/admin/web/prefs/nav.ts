// The sidebar and getting around. All of it can be sent to a colleague, so a student's name or page never goes in here
// (pinned students are in data.pins).
export type NavSize = 'icons' | 'normal' | 'wide';
export type NavPlace = 'left' | 'right' | 'top';
export type TabArea = 'finance' | 'kt' | 'training' | 'app';
/** A person's own name, icon (a key of ICONS or an emoji) and colour (a key of COLOURS) for a sidebar button. */
export interface NavLook { name?: string; icon?: string; colour?: string }
export interface NavPrefs {
  /** Ids of buttons and headings, top to bottom (web/shell/items.tsx). */
  order?: string[];
  /** Buttons moved under "More". */
  hidden?: string[];
  looks?: Record<string, NavLook>;
  /** Headings the person added. No name = a thin line. */
  heads?: { id: string; name: string }[];
  /** Folded headings. */
  folded?: string[];
  size?: NavSize;
  place?: NavPlace;
  /** The page that opens first; the home page when missing. */
  start?: string;
  tabs?: Partial<Record<TabArea, { order?: string[]; first?: string }>>;
  /** Buttons in the top bar: an action's id or a page's path. */
  quick?: string[];
  /** Keys to a page's path: "g KeyS" (G, then S) or "alt+Digit1". */
  keys?: Record<string, string>;
}

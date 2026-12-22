// What each person may change about their own dashboard ("Make it yours"), one interface per area. The server keeps
// one JSON object per person with these keys (backend/internal/modules/crm/staff_prefs.go) and never looks inside.
//
// Rules for every setting:
//  - optional: a missing value means the standard look, so a new setting needs no migration;
//  - read defensively: a value may come from a colleague's look or an older version of the dashboard;
//  - it can hide what a person may see, never show what they may not; warnings, money and status meanings stay.
// Each area's interface lives in its own file, next to nothing else, so work on one area doesn't touch the others.
import type { LookPrefs } from './look';
import type { HomePrefs } from './home';
import type { NavPrefs } from './nav';
import type { DataPrefs } from './data';
import type { AlertPrefs } from './alerts';
import type { FunPrefs } from './fun';
import type { MePrefs } from './me';

export interface Prefs {
  /** Colours, font, text size, spacing. */
  look: LookPrefs;
  /** The home picture and the blocks of the home page. */
  home: HomePrefs;
  /** Sidebar, start page, tab order, quick buttons. */
  nav: NavPrefs;
  /** Tables, lists, calendar, student card; private stars, tags and notes. */
  data: DataPrefs;
  /** Sounds, quiet hours, chat. */
  alerts: AlertPrefs;
  /** Pet, garden, celebrations, background sound. */
  fun: FunPrefs;
  /** Avatar and status (colleagues see these two), my photos, setup done. */
  me: MePrefs;
}
export type Area = keyof Prefs;
export const AREAS: Area[] = ['look', 'home', 'nav', 'data', 'alerts', 'fun', 'me'];
/** What "Copy my look" sends: never anything private. The server refuses the rest. */
export const LOOK_AREAS = ['look', 'home', 'nav'] as const;

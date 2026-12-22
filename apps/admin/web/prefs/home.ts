// The Home tab's settings: the picture at the top of the home page, and the blocks under it. Everything here can go to
// a colleague with "Copy my look", so nothing personal: a person's nickname, birthday and own photos are in me, the
// text of notes and checklists in data.
export type PlaceId = 'seoul' | 'ub' | 'steppe' | 'busan' | 'jeju' | 'gobi' | 'campus';
export type ScenePart = 'morning' | 'afternoon' | 'sunset' | 'night';
export type SeasonId = 'spring' | 'summer' | 'autumn' | 'winter';
export type Mover = 'boat' | 'birds' | 'plane' | 'walkers' | 'clouds' | 'eagle' | 'train' | 'lanterns' | 'kites' | 'fireworks';
export type Weather = 'none' | 'snow' | 'rain' | 'petals' | 'fog' | 'aurora';
export type HeroSize = 'full' | 'half' | 'slim' | 'off';
export type HolidayId = 'tsagaanSar' | 'seollal' | 'naadam' | 'chuseok' | 'christmas' | 'newYear' | 'birthday';

/** Which home page: each has its own blocks, and its own tabs. */
export type PageKind = 'consultant' | 'manager' | 'queue' | 'overview';
/** Small = a third of the page, half, or the full width. */
export type BlockWidth = 's' | 'h' | 'f';
/** One block where the person put it. `k` tells two blocks of the same kind apart (two spreadsheet views). */
export interface Placed {
  k: string; b: string; w?: BlockWidth; tall?: boolean;
  /** 'view': the saved view's number. */
  view?: number;
  /** 'today': how many to-dos. */
  count?: 3 | 5 | 10;
  /** 'stats': which numbers, and how they look. */
  numbers?: string[]; shape?: 'number' | 'bar' | 'ring';
}
/** One home page of a person: "Morning", "Deadlines"… Without blocks it is the standard page. */
export interface HomeTab { id: string; name?: string; blocks?: Placed[]; /** standard blocks the person took off */ off?: string[] }

export interface HomePrefs {
  place?: PlaceId | 'photo';
  time?: 'auto' | ScenePart;
  season?: 'auto' | SeasonId;
  moving?: Partial<Record<Mover, boolean>>;
  speed?: 'still' | 'calm' | 'normal' | 'lively';
  weather?: Weather | 'real';
  weatherCity?: 'seoul' | 'ulaanbaatar';
  size?: HeroSize;
  /** The full picture on the first visit of the day (standard), or on every visit. */
  every?: 'day' | 'visit';
  photoZoom?: boolean;
  quotes?: boolean;
  clocks?: boolean;
  holidays?: boolean;
  pages?: Partial<Record<PageKind, HomeTab[]>>;
  /** ₮ for 1 ₩, typed by the person in the converter block. */
  rate?: number;
}

// The guided tours under «Тусламж»: which element each step points at, and where its card goes.
// The words are in tourText.ts; the overlay that shows them is components/Tour.tsx.
//
// A step points at an element marked data-tour="…" (or any CSS selector). A step whose element isn't on the
// screen (another team's menu, a phone's hidden sidebar) is skipped, so one tour fits every team.

export type TourId = 'start' | 'student' | 'process';

export interface TourStep {
  /** Key of the step's words in tourText.ts (`${tour}.${id}`). */
  id: string;
  /** What to point at. Several selectors (comma) = the first one that is visible. No target = a card in the middle. */
  target?: string;
  /** Go here first (it may depend on the team's home page). */
  route?: string | ((c: TourCtx) => string);
  /** The person clicks the element to go on (no «Next» button). */
  click?: boolean;
  /** Go on once this appears (e.g. the student card after a click). Without a target, waits for it with a small card. */
  until?: string;
}

export interface TourCtx {
  name: string;
  home: string;
  /** The team works in a student journey (deal → school records). */
  journey: boolean;
}

export interface TourDef {
  id: TourId;
  steps: TourStep[];
  /** Offered at the end: the next tour to take. */
  next?: TourId;
  /** Shown in Help only when this holds. */
  when?: (c: TourCtx) => boolean;
}

const nav = (name: string) => `[data-tour="${name}"]`;

export const TOURS: TourDef[] = [
  {
    id: 'start',
    next: 'student',
    steps: [
      { id: 'welcome' },
      { id: 'team', target: nav('team') },
      { id: 'home', target: nav('home') },
      { id: 'students', target: nav('students') },
      { id: 'classes', target: nav('classes') },
      { id: 'calendar', target: nav('calendar') },
      { id: 'journey', target: nav('journey') },
      { id: 'sheet', target: nav('sheet') },
      { id: 'search', target: nav('search') },
      { id: 'mode', target: nav('mode') },
      { id: 'files', target: nav('files') },
      { id: 'finance', target: nav('finance') },
      { id: 'kt', target: nav('kt') },
      { id: 'training', target: nav('training') },
      { id: 'app', target: nav('app') },
      { id: 'help', target: nav('help') },
      { id: 'user', target: nav('user') },
      { id: 'done' },
    ],
  },
  {
    id: 'student',
    next: 'process',
    steps: [
      { id: 'open', route: (c) => (c.home === 'consultant' || c.home === 'manager' ? '/students' : '/'), target: '.today-row, .wrow, .students-list .today-row', click: true, until: nav('record-head') },
      { id: 'head', target: nav('record-head') },
      { id: 'track', target: nav('track') },
      { id: 'next', target: nav('nextstep') },
      { id: 'other', target: nav('other-stage') },
      { id: 'tabs', target: nav('tabs') },
      { id: 'chat', target: nav('chat') },
      { id: 'done' },
    ],
  },
  {
    id: 'process',
    when: (c) => c.journey,
    steps: [
      { id: 'intro' },
      { id: 'deal', target: nav('phase-deal'), click: true },
      { id: 'lanes', route: '/flow/deal', target: '.lane' },
      { id: 'appSteps' },
      { id: 'contract' },
      { id: 'payment' },
      { id: 'spa', target: nav('phase-spa'), click: true },
      { id: 'cards', route: '/flow/spa', target: '.lane' },
      { id: 'dates', target: nav('calendar') },
      { id: 'done' },
    ],
  },
];

export const tourById = (id: string) => TOURS.find((t) => t.id === id);

export const routeOf = (step: TourStep, c: TourCtx) => (typeof step.route === 'function' ? step.route(c) : step.route);

// Which tours the person has finished, kept in the browser.
export const TOURS_KEY = 'et_tours_done';

export function parseDone(raw: string | null): Set<string> {
  if (!raw) return new Set();
  try {
    const v: unknown = JSON.parse(raw);
    return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []);
  } catch {
    return new Set();
  }
}

export const serializeDone = (done: Set<string>) => JSON.stringify([...done].sort());

// Where the card goes next to the highlighted element.

export interface Box { top: number; left: number; width: number; height: number }
export type Side = 'right' | 'bottom' | 'left' | 'top' | 'center';

const MARGIN = 12;

/** The card's top-left corner: beside the target on the first side with room, else in the middle of the screen. */
export function placeCard(target: Box | null, card: { w: number; h: number }, vp: { w: number; h: number }, gap = 14): { top: number; left: number; side: Side } {
  const clampX = (x: number) => Math.max(MARGIN, Math.min(x, vp.w - card.w - MARGIN));
  const clampY = (y: number) => Math.max(MARGIN, Math.min(y, vp.h - card.h - MARGIN));
  if (!target) return { top: clampY((vp.h - card.h) / 2), left: clampX((vp.w - card.w) / 2), side: 'center' };
  const midY = target.top + target.height / 2 - card.h / 2;
  const midX = target.left + target.width / 2 - card.w / 2;
  const right = target.left + target.width + gap;
  const below = target.top + target.height + gap;
  const left = target.left - gap - card.w;
  const above = target.top - gap - card.h;
  if (right + card.w + MARGIN <= vp.w) return { top: clampY(midY), left: right, side: 'right' };
  if (below + card.h + MARGIN <= vp.h) return { top: below, left: clampX(midX), side: 'bottom' };
  if (left >= MARGIN) return { top: clampY(midY), left, side: 'left' };
  if (above >= MARGIN) return { top: above, left: clampX(midX), side: 'top' };
  // A target as big as the screen (a whole page): the card sits over its lower part.
  return { top: clampY(vp.h - card.h - MARGIN * 2), left: clampX(midX), side: 'center' };
}

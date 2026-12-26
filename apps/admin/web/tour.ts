// The guided tours: which element each step points at, and where its card goes. Three tours walk through the
// whole dashboard (TOURS); every page also has its own short one (PAGE_TOURS), shown the first time the page opens
// and again from its «Заавар» button. The words are in tourText.ts; the overlay is components/Tour.tsx.
//
// A step points at an element marked data-tour="…" (or any CSS selector). A step whose element isn't on the
// screen (another team's menu, a phone's hidden sidebar) is skipped, so one tour fits every team.

export type TourId = string;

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
  /** If the element isn't there, show the card in the middle instead of skipping the step. */
  orCenter?: boolean;
}

export interface TourCtx {
  name: string;
  home: string;
  /** The team works in a student journey (deal → school records). */
  journey: boolean;
  /** The Сургалт (academy) workspace, whose pages differ. */
  training?: boolean;
}

export interface TourDef {
  id: TourId;
  steps: TourStep[];
  /** Offered at the end: the next tour to take. */
  next?: TourId;
  /** Shown in Help only when this holds. */
  when?: (c: TourCtx) => boolean;
  /** A page's own tour: the pages (paths) it is for. */
  page?: (path: string, c: TourCtx) => boolean;
  /** Where Help opens it. */
  route?: string;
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
      // The menu's first group, work with students, then its lines
      { id: 'modeStudents', target: nav('mode-students') },
      { id: 'sheet', target: nav('sheet') },
      { id: 'students', target: nav('students') },
      { id: 'journey', target: nav('journey') },
      { id: 'classes', target: nav('classes') },
      { id: 'calendar', target: nav('calendar') },
      { id: 'kt', target: nav('kt') },
      // The second group, Eduline's own work
      { id: 'modeEduline', target: nav('mode-eduline') },
      { id: 'tasks', target: nav('tasks') },
      { id: 'finance', target: nav('finance') },
      { id: 'files', target: nav('files') },
      { id: 'training', target: nav('training') },
      { id: 'app', target: nav('app') },
      { id: 'search', target: nav('search') },
      { id: 'mode', target: nav('mode') },
      { id: 'teamchat', target: nav('teamchat') },
      { id: 'help', target: nav('help') },
      { id: 'user', target: nav('user') },
      { id: 'done' },
    ],
  },
  {
    id: 'student',
    next: 'process',
    // Сургалт's student card is another one (its own page guides explain it)
    when: (c) => !c.training,
    steps: [
      { id: 'open', route: (c) => (c.home === 'consultant' || c.home === 'manager' ? '/students' : '/'), target: '.today-row, .wrow, .students-list .today-row', click: true, until: nav('record-head') },
      { id: 'head', target: nav('record-head') },
      { id: 'track', target: nav('track') },
      { id: 'next', target: nav('nextstep') },
      { id: 'other', target: nav('other-stage') },
      { id: 'more', target: nav('more') },
      { id: 'tabs', target: nav('tabs') },
      { id: 'chat', target: nav('chat') },
      { id: 'done' },
    ],
  },
  {
    id: 'process',
    when: (c) => c.journey && !c.training,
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

// ---------------------------------------------------------------- one short tour per page

/** The page's title and what it is for: every page tour starts here. */
const HEAD: TourStep = { id: 'head', target: '.main .page-header, .main .sheet-head', orCenter: true };
const at = (...paths: string[]) => (p: string) => paths.some((x) => (x.endsWith('*') ? p === x.slice(0, -2) || p.startsWith(x.slice(0, -1)) : p === x));
const QUEUES = ['payments', 'documents', 'phones', 'intake', 'schools', 'collateral', 'approvals'];

export const PAGE_TOURS: TourDef[] = [
  {
    id: 'page.today', route: '/',
    page: (p, c) => !c.training && ((p === '/' && c.home === 'consultant') || p === '/mine'),
    steps: [HEAD, { id: 'start', target: '.main .page-actions .btn-primary' }, { id: 'list', target: '.main .home-students' }, { id: 'work', target: '.main .home-eduline' }, { id: 'folds', target: '.main .folds' }],
  },
  {
    id: 'page.manager', route: '/',
    page: (p, c) => !c.training && ((p === '/' && c.home === 'manager') || p === '/team'),
    steps: [HEAD, { id: 'work', target: '.main .home-eduline' }, { id: 'stats', target: '.main .stats' }, { id: 'list', target: '.main .table' }, { id: 'folds', target: '.main .folds' }],
  },
  {
    id: 'page.queue', route: '/',
    page: (p, c) => !c.training && p === '/' && QUEUES.includes(c.home),
    steps: [HEAD, { id: 'summary', target: '.main .queue-summary' }, { id: 'list', target: '.main .today-list:not(.home-eduline *), .main .wlist, .main .table' }],
  },
  {
    id: 'page.overview', route: '/',
    page: (p, c) => (p === '/' && c.home === 'director') || p === '/overview',
    steps: [HEAD, { id: 'teams', target: '.main .overview-table' }, { id: 'where', target: '.main .journey-table' }],
  },
  {
    id: 'page.trainingHome', route: '/',
    page: (p, c) => !!c.training && (p === '/' || p === '/mine' || p === '/team'),
    steps: [HEAD, { id: 'kpi', target: '.main .tr-kpi-strip' }, { id: 'next', target: '.main .tr-upnext, .main .fin-todo' }, { id: 'list', target: '.main .today-list:not(.home-eduline *), .main .tr-class-list' }],
  },
  {
    id: 'page.students', route: '/students',
    page: at('/students'),
    steps: [HEAD, { id: 'chips', target: '.main .card-chips, .main .tr-chips' }, { id: 'find', target: '.main .students-find' }, { id: 'new', target: '.main .page-actions .btn' }, { id: 'list', target: '.main .students-list, .main .students-sections' }],
  },
  {
    id: 'page.calendar', route: '/calendar',
    page: at('/calendar'),
    steps: [HEAD, { id: 'chips', target: '.main .card-chips, .main .tr-chips' }, { id: 'list', target: '.main .today-list, .main .fc' }],
  },
  {
    id: 'page.flow', route: '/flow/deal',
    page: at('/flow/*'),
    steps: [{ id: 'phases', target: '.main .jtabs, .main .jtab', orCenter: true }, HEAD, { id: 'who', target: '.main .page-actions' }, { id: 'lanes', target: '.main .lane' }, { id: 'list', target: '.main .wlist, .main .list-tools' }],
  },
  {
    id: 'page.sheet', route: '/sheet',
    page: at('/sheet'),
    steps: [HEAD, { id: 'views', target: '.main .views-rail, .main .sheet-tabs' }, { id: 'find', target: '.main .tb-find, .main .toolbar-search' }, { id: 'filters', target: '.main .tb-filters' }, { id: 'download', target: '.main .tb-download' }, { id: 'grid', target: '.main .grid' }],
  },
  {
    id: 'page.teamchat', route: '/messages',
    page: at('/messages'),
    steps: [HEAD, { id: 'tabs', target: '.main .msgr-tabs' }, { id: 'list', target: '.main .app-convs' }],
  },
  {
    id: 'page.files', route: '/files',
    page: at('/files/*'),
    steps: [HEAD, { id: 'crumbs', target: '.main .fs-crumbs' }, { id: 'search', target: '.main .fs-search' }, { id: 'toolbar', target: '.main .fs-toolbar' }, { id: 'table', target: '.main .fs-table' }],
  },
  {
    id: 'page.finance', route: '/finance',
    page: at('/finance/*'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }, { id: 'todo', target: '.main .fin-todo' }, { id: 'quick', target: '.main .fin-quick' }],
  },
  {
    id: 'page.kt', route: '/kt',
    page: at('/kt/*'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }, { id: 'search', target: '.main .kt-search' }, { id: 'table', target: '.main .table' }],
  },
  {
    id: 'page.app', route: '/app',
    page: at('/app/*'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }, { id: 'search', target: '.main .app-search' }, { id: 'list', target: '.main .xlist' }],
  },
  {
    id: 'page.training', route: '/training',
    page: at('/training/*'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }],
  },
  {
    id: 'page.classes', route: '/classes',
    page: at('/classes'),
    steps: [HEAD, { id: 'filters', target: '.main .tr-filters, .main .tr-chips' }, { id: 'grid', target: '.main .tr-class-grid' }],
  },
  {
    id: 'page.curriculum', route: '/curriculum',
    page: at('/curriculum'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }],
  },
  {
    id: 'page.settings', route: '/settings',
    page: at('/settings/*'),
    steps: [HEAD, { id: 'tabs', target: '.main .tabs-nav' }],
  },
  {
    id: 'page.search', route: '/search',
    page: at('/search'),
    steps: [{ id: 'box', target: '.main .bigsearch', orCenter: true }],
  },
  {
    id: 'page.record',
    page: at('/r/*'),
    steps: [
      { id: 'head', target: nav('record-head'), orCenter: true },
      { id: 'track', target: nav('track') },
      { id: 'next', target: nav('nextstep') },
      { id: 'other', target: nav('other-stage') },
      { id: 'more', target: nav('more') },
      { id: 'tabs', target: nav('tabs') },
      { id: 'chat', target: nav('chat') },
    ],
  },
  {
    id: 'page.help', route: '/help',
    page: at('/help'),
    steps: [HEAD, { id: 'guides', target: nav('guides') }, { id: 'pages', target: nav('page-guides') }, { id: 'auto', target: nav('guide-auto') }, { id: 'teamGuide', target: nav('team-guide') }],
  },
];

const ALL = [...TOURS, ...PAGE_TOURS];

export const tourById = (id: string) => ALL.find((t) => t.id === id);

/** The home page has a guide per view (components/HomeTop.tsx), under the address the view had before. */
const HOME_VIEWS: Record<string, string> = { mine: '/mine', team: '/team', company: '/overview' };
export const tourPath = (loc: { pathname: string; search: string }) => (loc.pathname === '/' && HOME_VIEWS[new URLSearchParams(loc.search).get('view') ?? '']) || loc.pathname;

/** The current page's own tour. */
export const pageTourFor = (path: string, c: TourCtx) => PAGE_TOURS.find((t) => t.page!(path, c));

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

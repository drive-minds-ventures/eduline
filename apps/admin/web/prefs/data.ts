/** A student (or other record) the person starred. The name is kept so the list shows without asking the server. */
export interface Star {
  et: number; id: number; name: string;
  /** The student behind the record (see whoOf in data/marks.ts), so a star holds on all of a student's records. */
  who?: string;
}
/** A place in the dashboard kept in the sidebar: a student, a spreadsheet view, a report, a folder. */
export interface Pin { path: string; label: string; kind: 'student' | 'view' | 'report' | 'folder' | 'page' }

/** The six row and label colours. */
export type Tint = 'green' | 'yellow' | 'red' | 'blue' | 'purple' | 'grey';
/** My own label for students. */
export interface StudentTag { id: string; name: string; tint: Tint }

export type RuleOp = 'is' | 'contains' | 'empty' | 'filled' | 'within' | 'more' | 'less';
/** "When <column> <is / contains / …> then colour the row or the cell." */
export interface ColourRule { id: string; col: string; op: RuleOp; value?: string; tint: Tint; scope: 'row' | 'cell' }

/** What I changed on one spreadsheet view, laid over it: the saved view itself stays as it is. */
export interface ViewLayer {
  layout?: 'full' | 'compact' | 'summary';
  sort?: { key: string; dir: 1 | -1 };
  /** '' = not grouped, on a view that is grouped by itself. */
  group?: string;
}
export interface SheetPrefs {
  /** Which view opens first, per team: 'last', or a view's key ("preset:mine", "view:12", "all:2"). */
  open?: Record<string, string>;
  last?: Record<string, string>;
  /** Keys are "<team>/<view key>". */
  views?: Record<string, ViewLayer>;
  /** Saved views in my order, and the ones I keep on top (ids). */
  order?: number[];
  top?: number[];
  faces?: Record<string, { icon?: string; tint?: Tint }>;
  stripes?: boolean;
  lines?: 'rows' | 'all' | 'none';
  avatars?: boolean;
  numbers?: boolean;
  /** How many columns after the name stay in place when scrolling sideways. */
  freeze?: number;
}

export type ExtraLine = 'phone' | 'school' | 'days' | 'owner';
export type MineKind = 'meeting' | 'busy' | 'note';
export interface CalendarPrefs {
  view?: 'list' | 'month' | 'week' | 'days3';
  /** Hours the week shows, 0 to 24. */
  from?: number;
  to?: number;
  hide?: string[];
  sunday?: boolean;
  colours?: Partial<Record<MineKind, Tint>>;
}
export interface SavedReport { id: string; name: string; at: ReportChoice }
export interface ReportChoice { kind: string; period: string; from?: string; to?: string; branch?: string; team?: string; source?: string }
export interface CardPrefs {
  open?: 'narrow' | 'wide' | 'page';
  /** Fields at the top of every card, by "<team>:<entity type>". */
  fields?: Record<string, string[]>;
  /** The sections that start open. Missing: as I left them on the last card. */
  sections?: string[];
  /** My order of the information sections, and of the groups inside "Information". */
  order?: string[];
  groups?: string[];
}

export interface DataPrefs {
  /** Private: never part of a look (see PRIVATE in applyLook.ts). */
  stars?: Star[];
  pins?: Pin[];
  notes?: import('../home/marks').HomeNote[];
  checks?: import('../home/marks').Check[];
  tags?: StudentTag[];
  /** Student (whoOf) -> ids of my labels. */
  studentTags?: Record<string, string[]>;
  studentNotes?: Record<string, string>;
  sheet?: SheetPrefs;
  rules?: ColourRule[];
  /** false: filters, tabs and folds start fresh every time. */
  keep?: boolean;
  /** What useRemembered keeps, newest last. */
  kept?: Record<string, unknown>;
  students?: { as?: 'list' | 'cards' | 'board'; extra?: ExtraLine[] };
  calendar?: CalendarPrefs;
  reports?: SavedReport[];
  card?: CardPrefs;
}

// The school list of Settings → Prices → D2 Korea as the screen shows it: a school's two columns worked out from what a
// contract charges per programme (backend crm/school_prices.go), the filters and their counts.
import type { PricePackage, SchoolPriceLine, SchoolPriceRow, SchoolPriceTable } from '@eduline/api';

export type Level = 'ug' | 'grad';
export const LEVELS: Level[] = ['ug', 'grad'];
export type PackageId = PricePackage['id'];
type Program = SchoolPriceTable['programs'][number];

/** One column of one school. */
export interface PriceCell {
  /** The level's main programme (bachelor's, master's): what the switch shows */
  main: SchoolPriceLine;
  /** The package it is on; null with a price: an amount from before that is no package's */
  pack: PackageId | null;
  /** The level's other programmes that a contract charges differently */
  rest: SchoolPriceLine[];
}

export const packageAt = (packages: PricePackage[], line: SchoolPriceLine): PackageId | null =>
  (line.set && !line.parts.length && packages.find((p) => p.amount === line.price)?.id) || null;

const MAIN = { ug: 'bachelor', grad: 'master' } as const;

/** null: the portal has no programme of this level. */
export function cellOf(table: Pick<SchoolPriceTable, 'packages' | 'programs'>, school: Pick<SchoolPriceRow, 'lines'>, level: Level): PriceCell | null {
  const of = table.programs.map((p, i) => ({ p, line: school.lines[i] })).filter((x) => x.p.level === level && x.line);
  const main = (of.find((x) => x.p.degree === MAIN[level]) ?? of[0])?.line;
  if (!main) return null;
  return { main, pack: packageAt(table.packages, main), rest: of.map((x) => x.line).filter((l) => l !== main && (l.price !== main.price || !!l.parts.length)) };
}

export type PriceFilter = 'all' | PackageId | 'unset' | 'odd' | 'mixed' | 'sheet';

/** The team's own spreadsheet says another amount for our fee. */
export const sheetSays = (school: SchoolPriceRow, level: Level, cell: PriceCell): number | null => {
  const v = level === 'ug' ? school.sheetUg : school.sheetGrad;
  return v !== null && (v !== cell.main.price || !cell.main.set) ? v : null;
};

function cellIs(filter: PriceFilter, school: SchoolPriceRow, level: Level, c: PriceCell): boolean {
  switch (filter) {
    case 'all': return true;
    case 'unset': return !c.main.set || c.main.parts.some((p) => !p.set);
    case 'odd': return c.main.set && !c.pack;
    case 'mixed': return c.rest.length > 0;
    case 'sheet': return sheetSays(school, level, c) !== null;
    default: return c.pack === filter;
  }
}
const plain = (s: string) => s.normalize('NFKC').toLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();

/** The schools a filter and a search leave: a school is in when one of its columns is. */
export const filterSchools = (table: SchoolPriceTable, filter: PriceFilter, find: string): SchoolPriceRow[] => {
  const words = plain(find).split(' ').filter(Boolean);
  return table.schools.filter((s) => words.every((w) => plain(s.name).includes(w))
    && (filter === 'all' || LEVELS.some((l) => { const c = cellOf(table, s, l); return !!c && cellIs(filter, s, l, c); })));
};

/** How many schools have this package in that column ("Бусад" is no school). */
export const countOn = (table: SchoolPriceTable, id: PackageId, level: Level) => table.schools.filter((s) => !s.other && cellOf(table, s, level)?.pack === id).length;

/** The programmes of a level as the server's press takes them, shown at once while it is being saved. */
export function pressed(table: SchoolPriceTable, keys: string[], what: { level?: Level | 'all'; program?: string }, id: PackageId): SchoolPriceTable {
  const pack = table.packages.find((p) => p.id === id)!;
  const hit = table.programs.map((p) => (what.program ? p.id === what.program : !!p.level && (what.level === 'all' || p.level === what.level)));
  return { ...table, schools: table.schools.map((s) => (!keys.includes(s.key) ? s : { ...s, lines: s.lines.map((l, i) => (hit[i] ? { ...l, price: pack.amount, set: true, parts: [] } : l)) })) };
}

const DEGREE_WORDS: Record<string, string> = { бакалавр: 'bachelor', коллеж: 'college', магистр: 'master', доктор: 'doctor' };
/** Bitrix24 names the programmes in Mongolian; a plain degree is said in the reader's language. */
export const programName = (p: Program, degrees: Record<string, string>) => degrees[p.name ? DEGREE_WORDS[p.name.trim().toLowerCase()] : p.degree] || p.name || `#${p.id}`;

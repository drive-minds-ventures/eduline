// What a school's information says, as lines to read, and the pieces the forms share. No screen here.
import type { SchoolInfoText } from './schoolInfoText';

export const S = '/api/app/school-info';
export const TEAMS = ['d2kr', 'd2mn', 'd4mn'] as const;
/** The degrees a school's answer can differ by; "*" is all of them. */
export const DEGREES = ['bachelor', 'master', 'doctor', 'college'] as const;
export const MOVES = ['online', 'interview', 'exam'] as const;
/** The dates of a language course's round people use most; the others are behind "more". */
export const MAIN_DATES = ['documents', 'online', 'interview', 'tuition', 'classes'] as const;
export const MORE_DATES = ['dormPayment', 'pickup', 'dormMoveIn', 'entry', 'levelTest'] as const;

export const VISA: Record<string, string[]> = { d2mn: ['top', 'paper', 'evisa'], d4mn: ['code', 'group', 'invite'] };

export type ByDegree = Record<string, string>;
export interface D4Round { intake: string; n: number; dates?: Record<string, string>; key?: string; fromBitrix?: boolean }
export interface PageRound { n: number; start: string | null; end: string | null; closed: boolean; otherIntake: boolean; app?: string; doc?: string; res?: string }
export interface RoundsPage { id: string; level: string; intake: string; rounds: PageRound[] }
/** Any section's value; each section uses its own keys (backend internal/schoolinfo). */
export interface InfoValue {
  office?: string; address?: string; phone?: string; degrees?: string[]; text?: string;
  order?: string[]; interview?: ByDegree; exam?: ByDegree; online?: string; links?: ByDegree; types?: ByDegree; pay?: string; room?: string;
  rounds?: D4Round[]; pages?: RoundsPage[];
}
export interface Line { label: string; text: string; link?: boolean }

/** A title for a section: a language school has only the interview, the visa type is one team's. */
export const sectionTitle = (w: SchoolInfoText, part: string, section: string) =>
  (section === 'steps' && part === 'd4mn' ? w.interviewOnly : section === 'visa' && part === 'd2mn' ? w.visaMN : w.sections[section] ?? section);

const byDegree = (w: SchoolInfoText, label: string, m: ByDegree | undefined, say: (v: string) => string, link?: boolean): Line[] => {
  const keys = ['*', ...DEGREES, 'language'].filter((k) => m?.[k]);
  // The same answer for several levels is one line
  const groups = new Map<string, string[]>();
  for (const k of keys) groups.set(m![k], [...(groups.get(m![k]) ?? []), k]);
  return [...groups].map(([v, ks]) => ({ label: ks.includes('*') && groups.size === 1 ? label : `${label} · ${ks.map((k) => w.degree[k]).join(', ')}`, text: say(v), link }));
};

const span = (r: PageRound) => [r.start, r.end].filter(Boolean).join(' → ');

/** A section as lines, in the person's language. Empty when nobody filled it in. */
export function schoolLines(w: SchoolInfoText, part: string, section: string, value: unknown): Line[] {
  const v = (value ?? {}) as InfoValue;
  const plain = (keys: ('office' | 'address' | 'phone' | 'text')[]) => keys.filter((k) => v[k]).map((k) => ({ label: w.f[k], text: v[k]! }));
  const yesNo = (x: string) => (x === 'yes' ? w.yes : w.no);
  switch (section) {
    case 'address': return plain(['office', 'address', 'phone']);
    case 'notes': return plain(['text']);
    case 'programs': return v.degrees?.length ? [{ label: w.f.degrees, text: v.degrees.map((d) => w.degree[d] ?? d).join(', ') }] : [];
    case 'steps': return [
      ...(v.order?.length ? [{ label: w.f.order, text: v.order.map((s) => w.steps[s] ?? s).join(' → ') }] : []),
      ...byDegree(w, w.f.interview, v.interview, yesNo), ...byDegree(w, w.f.exam, v.exam, yesNo),
    ];
    case 'online': return [...(v.online ? [{ label: w.f.online, text: yesNo(v.online) }] : []), ...byDegree(w, w.f.link, v.links, (x) => x, true)];
    case 'visa': return byDegree(w, w.f.visa, v.types, (x) => w.visa[x] ?? x);
    case 'payment': return [...(v.pay ? [{ label: w.f.pay, text: w.pay[v.pay] ?? v.pay }] : []), ...(v.room ? [{ label: w.f.room, text: w.room[v.room] ?? v.room }] : [])];
    case 'rounds': return part === 'd2'
      ? (v.pages ?? []).flatMap((p) => p.rounds.map((r) => ({
        label: `${w.levels[p.level] ?? p.level} · ${w.roundN(r.n)}${r.otherIntake ? ` (${w.otherIntake})` : ''}`,
        text: [span(r) || w.none, r.closed && w.closed].filter(Boolean).join(' · '),
      })))
      : (v.rounds ?? []).map((r) => ({
        label: `${r.intake} · ${w.roundN(r.n)}`,
        text: [...MAIN_DATES, ...MORE_DATES].filter((k) => r.dates?.[k]).map((k) => `${w.dates[k]}: ${r.dates![k]}`).join(' · ') || w.none,
      }));
  }
  return [];
}

export interface LineChange { label: string; was?: string; now?: string }
/** What a change does, line by line; the lines that stay are left out. */
export function lineChanges(before: Line[], after: Line[]): LineChange[] {
  const labels = [...new Set([...before, ...after].map((l) => l.label))];
  const of = (ls: Line[], label: string) => ls.filter((l) => l.label === label).map((l) => l.text).join('\n') || undefined;
  return labels.map((label) => ({ label, was: of(before, label), now: of(after, label) })).filter((c) => c.was !== c.now);
}

/** Moves one of the steps by one place. */
export function movedBy(order: string[], key: string, by: -1 | 1): string[] {
  const out = [...order];
  const i = out.indexOf(key);
  if (i < 0 || !out[i + by]) return out;
  [out[i], out[i + by]] = [out[i + by], out[i]];
  return out;
}

export const isOpenRound = (last: string | null | undefined, today: string) => !!last && last >= today;

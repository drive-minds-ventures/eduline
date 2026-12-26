// What the student chats are narrowed by: the choice itself, its query for the API, and the ones a person saved under a
// name in this browser. The component is components/chat/ChatFilters.tsx; what each word means is in
// docs/app-backend-api.md, "Inbox filters".
import type { StaffChatFilters } from '@eduline/api';

export type ChatPhase = 'deal' | 'spa';

export interface ChatFilter {
  unread: boolean;
  /** Has the student picked a school. '' = either. */
  picked: '' | 'yes' | 'no';
  /** Everyone before (deal) or after (spa) the contract. Not set together with stages. */
  phase: '' | ChatPhase;
  /** Stage ids: students at any of them. */
  stages: string[];
  /** A school's id, and its name for the chip while the list of schools isn't loaded. */
  school: string;
  schoolName: string;
  program: string;
}

export const emptyFilter: ChatFilter = { unread: false, picked: '', phase: '', stages: [], school: '', schoolName: '', program: '' };

/** The part of the query string for /chat/conversations, '' when nothing is chosen: "unread=1&stage=C9%3ANEW". */
export function filterQuery(f: ChatFilter): string {
  const q = new URLSearchParams();
  if (f.unread) q.set('unread', '1');
  if (f.picked) q.set('picked', f.picked);
  if (f.phase) q.set('phase', f.phase);
  for (const s of f.stages) q.append('stage', s);
  if (f.school) q.set('school', f.school);
  if (f.program) q.set('program', f.program);
  return q.toString();
}

export const isEmptyFilter = (f: ChatFilter) => filterQuery(f) === '';

/** How many choices made in the sheet (the quick chips show their own). */
export const sheetCount = (f: ChatFilter) => (f.phase ? 1 : 0) + f.stages.length + (f.school ? 1 : 0) + (f.program ? 1 : 0);

/** A stage is chosen or let go. "Everyone before the contract" gives way to one of its stages. */
export const toggleStage = (f: ChatFilter, id: string): ChatFilter =>
  ({ ...f, phase: '', stages: f.stages.includes(id) ? f.stages.filter((s) => s !== id) : [...f.stages, id] });

export const togglePhase = (f: ChatFilter, phase: ChatPhase): ChatFilter =>
  ({ ...f, stages: [], phase: f.phase === phase ? '' : phase });

export const toggleSchool = (f: ChatFilter, id: string, name: string): ChatFilter => {
  if (f.school === id) return { ...f, school: '', schoolName: '' };
  return { ...f, school: id, schoolName: name, picked: f.picked === 'no' ? '' : f.picked };
};

export const togglePicked = (f: ChatFilter, picked: 'yes' | 'no'): ChatFilter =>
  ({ ...f, picked: f.picked === picked ? '' : picked, ...(picked === 'no' ? { school: '', schoolName: '' } : {}) });

/** Another programme: stages of the one before would leave nothing. */
export const chooseProgram = (f: ChatFilter, program: string, stages: StaffChatFilters['stages']): ChatFilter =>
  ({ ...f, program, stages: program ? f.stages.filter((id) => stages.some((s) => s.id === id && s.program === program)) : f.stages });

/** The half of the journey a stage is in, as the API has it: a won deal ("C9:WON") is signed and paid. */
export const phaseOfStage = (id: string): ChatPhase => (id.startsWith('DT') || id.endsWith(':WON') ? 'spa' : 'deal');

/** The stages of one half of the journey, by pipeline, in order. The pipeline is the stage id's part before the colon
 *  ("C9:NEW" → "C9", "DT1050_27:CLIENT" → "DT1050_27"). */
export function stageGroups(stages: StaffChatFilters['stages'], phase: ChatPhase, program: string) {
  const out: { pipeline: string; entityTypeId: number; categoryId: number; stages: StaffChatFilters['stages'] }[] = [];
  for (const s of stages) {
    if (s.phase !== phase || (program && s.program !== program)) continue;
    const pipeline = s.id.split(':')[0];
    let g = out.find((x) => x.pipeline === pipeline);
    if (!g) {
      const m = pipeline.match(/^(?:C(\d+)|DT(\d+)_(\d+))$/);
      g = { pipeline, entityTypeId: m?.[2] ? Number(m[2]) : 2, categoryId: Number(m?.[1] ?? m?.[3] ?? 0), stages: [] };
      out.push(g);
    }
    g.stages.push(s);
  }
  return out;
}

/** The schools to list: the ones whose name has every word typed, the most students first. */
export function findSchools(schools: StaffChatFilters['schools'], typed: string, chosen = '', limit = 5) {
  const words = typed.normalize('NFKC').toLowerCase().split(/\s+/).filter(Boolean);
  const hits = schools.filter((s) => { const n = s.name.normalize('NFKC').toLowerCase(); return words.every((w) => n.includes(w)); });
  const shown = hits.slice(0, limit);
  const on = !words.length && chosen && !shown.some((s) => s.id === chosen) ? schools.find((s) => s.id === chosen) : undefined;
  if (on) shown.unshift(on);
  return { shown, more: hits.length - shown.length };
}

/* ───────────── Saved under a name, in this browser ───────────── */

export interface SavedFilter { name: string; filter: ChatFilter }
const KEY = 'eduline.chatFilters';
export const MAX_SAVED = 8;

const text = (v: unknown) => (typeof v === 'string' ? v : '');

/** What was kept, read carefully: it may be from an older version of the dashboard. */
export function readSaved(raw: string | null): SavedFilter[] {
  try {
    const list: unknown = JSON.parse(raw || '[]');
    if (!Array.isArray(list)) return [];
    return list.flatMap((x: Partial<SavedFilter> | null) => {
      const f = x?.filter as Partial<ChatFilter> | undefined;
      if (!f || !text(x?.name)) return [];
      const filter: ChatFilter = {
        unread: f.unread === true,
        picked: f.picked === 'yes' || f.picked === 'no' ? f.picked : '',
        phase: f.phase === 'deal' || f.phase === 'spa' ? f.phase : '',
        stages: Array.isArray(f.stages) ? f.stages.filter((s) => typeof s === 'string') : [],
        school: text(f.school), schoolName: text(f.schoolName), program: text(f.program),
      };
      return isEmptyFilter(filter) ? [] : [{ name: text(x?.name), filter }];
    }).slice(0, MAX_SAVED);
  } catch {
    return [];
  }
}

/** The same name replaces the one before; the oldest goes when there are too many. */
export const withSaved = (list: SavedFilter[], name: string, filter: ChatFilter): SavedFilter[] =>
  [...list.filter((s) => s.name !== name), { name, filter }].slice(-MAX_SAVED);

export const loadSaved = (): SavedFilter[] => { try { return readSaved(localStorage.getItem(KEY)); } catch { return []; } };
export const storeSaved = (list: SavedFilter[]) => { try { localStorage.setItem(KEY, JSON.stringify(list)); } catch { /* private window: kept until the page closes */ } };

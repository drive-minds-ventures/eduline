// Groups of fields for the field browser (filters, columns, grouping): by the stage that first needs them,
// or by topic. Every group has a colour so people learn where things are.
import { BASIC, CONTACT_BASIC, colInfo, teamColumns, visibleFields, visibleContactFields, type Col, type Dataset } from './sheet';
import { stageColor, type Me } from './lib';
import { requiredAt, pipelineOf, type Portal } from '../shared/portal';
import { TOPICS, OTHER_TOPIC, topicOf, choiceSlot, subgroupOf, subOrder, type Topic } from '../shared/fieldmeta';
import { nice } from '../shared/text';

export interface SubGroup { id: string; label: string; n?: number; color?: string; cols: Col[] }
export interface FieldGroup { id: string; section: 'basic' | 'required' | 'optional' | 'parent'; label: string; hint?: string; color: string; cols: Col[]; subs: SubGroup[] }

// ---------- essential fields: required by Bitrix24 from some stage of the journey (not only when closing as lost)
export interface Essential { stage: string; pipe: string; color: string }
const essentialCache = new WeakMap<Portal, Map<number, Map<string, Essential>>>();

/** The first stage, in journey order, from which a field must be filled in. */
export function essentialOf(portal: Portal | undefined, et: number, code: string): Essential | undefined {
  if (!portal) return undefined;
  if (code.startsWith('PARENT.')) { et = 2; code = code.slice(7); }
  let byEt = essentialCache.get(portal);
  if (!byEt) essentialCache.set(portal, (byEt = new Map()));
  let m = byEt.get(et);
  if (!m) {
    m = new Map();
    for (const pipe of portal.pipelines.filter((p) => p.entityTypeId === et)) {
      for (const st of [...pipe.stages].filter((x) => x.semantics !== 'failure').sort((a, b) => a.sort - b.sort)) {
        for (const c of requiredAt(portal, et, pipe.categoryId, st.id)) {
          if (!m.has(c)) m.set(c, { stage: nice(st.name), pipe: nice(pipe.name), color: stageColor(st.color) });
        }
      }
    }
    byEt.set(et, m);
  }
  return m.get(code);
}

const GENERIC_SECTIONS = /^(about item|more|ерөнхий мэдээлэл|оюутны мэдээлэл|оюутны үндсэн мэдээлэл)$/i;

export interface Split<T> { id: string; label: string; n?: number; items: T[] }

/** Split a topic's fields into sub-groups: university choice cards, TOPIK, semesters… then the Bitrix24 card section
 *  they share. Groups of one go back to the topic's general fields. */
export function splitSubs<T>(items: T[], o: {
  topicId: string; labelOf: (x: T) => string; sectionOf: (x: T) => string; lang: 'mn' | 'en' | 'ko'; general: string; sort?: (a: T[]) => T[];
}): Split<T>[] {
  const sort = o.sort || ((a: T[]) => a);
  const m = new Map<string, Split<T> & { order: number }>();
  const rest: T[] = [];
  for (const x of items) {
    const sg = subgroupOf(o.labelOf(x), o.topicId);
    if (!sg) { rest.push(x); continue; }
    const g = m.get(sg.id) || { id: sg.id, label: sg.name[o.lang], n: sg.n, items: [], order: subOrder(o.topicId, sg.id) };
    g.items.push(x);
    m.set(sg.id, g);
  }
  const bySection = new Map<string, T[]>();
  for (const x of rest) { const raw = o.sectionOf(x).trim(); const k = raw && !GENERIC_SECTIONS.test(raw) ? nice(raw) : ''; bySection.set(k, [...(bySection.get(k) || []), x]); }
  const left: T[] = [];
  for (const [title, list] of bySection) {
    if (title && list.length >= 2 && (bySection.size > 1 || m.size > 0)) m.set(`sec-${title}`, { id: `sec-${title}`, label: title, items: list, order: 60 });
    else left.push(...list);
  }
  const subs = [...m.values()].sort((a, b) => a.order - b.order).map(({ order: _o, ...g }) => ({ ...g, items: sort(g.items) }));
  const tiny = subs.filter((g) => g.items.length < 2 && g.n === undefined);
  const keep = subs.filter((g) => !tiny.includes(g));
  const general = sort([...left, ...tiny.flatMap((g) => g.items)]);
  if (!keep.length) return [{ id: 'all', label: '', items: general }];
  return [...(general.length ? [{ id: 'general', label: o.general, items: general }] : []), ...keep];
}

function subsFor(topic: Topic, cols: Col[], portal: Portal | undefined, d: Dataset, lang: 'mn' | 'en' | 'ko', general: string): SubGroup[] {
  const sectionOf = (c: Col) => {
    if (!c.key.startsWith('UF_')) return '';
    for (const cat of d.categoryIds) for (const s of portal?.cards[`${d.entityTypeId}:${cat}`] || []) if (s.fields.includes(c.key)) return s.title;
    return '';
  };
  return splitSubs(cols, { topicId: topic.id, labelOf: (c) => c.def?.label || c.label, sectionOf, lang, general, sort: sortCols })
    .map(({ items, ...g }) => ({ ...g, cols: items }));
}

const BASIC_COLOR = '#334155';
const STUDENT_COLOR = '#0f766e';
const TEAM_COLOR = '#b45309';

/** Sort fields the way people think of them: 1st choice before 2nd, then by name. */
function sortCols(cols: Col[]) {
  return cols.sort((a, b) => {
    const sa = choiceSlot(a.def?.label || ''), sb = choiceSlot(b.def?.label || '');
    if (sa && sb) return sa.n - sb.n || ['school', 'major', 'lang'].indexOf(sa.part) - ['school', 'major', 'lang'].indexOf(sb.part);
    if (sa) return -1; if (sb) return 1;
    return a.label.localeCompare(b.label, 'mn', { numeric: true });
  });
}

export function fieldColor(portal: Portal | undefined, et: number, key: string): string {
  if (key.startsWith('CONTACT.')) return STUDENT_COLOR;
  if (!key.startsWith('UF_') && !key.startsWith('PARENT.UF_')) return BASIC_COLOR;
  const code = key.startsWith('PARENT.') ? key.slice(7) : key;
  const def = portal?.fields[key.startsWith('PARENT.') ? '2' : String(et)]?.[code];
  return def ? topicOf(def.label, def.type).color : OTHER_TOPIC.color;
}

/** For each field: the first stage (in pipeline order) from which Bitrix24 requires it. */
export function firstRequired(portal: Portal | undefined, d: Dataset) {
  const out = new Map<string, { stageId: string; name: string; color: string; pipe: string; order: number }>();
  if (!portal) return out;
  d.categoryIds.forEach((cat, ci) => {
    const pipe = pipelineOf(portal, d.entityTypeId, cat);
    if (!pipe) return;
    const rank = { process: 0, success: 1, failure: 2 } as const;
    [...pipe.stages].sort((a, b) => rank[a.semantics] - rank[b.semantics] || a.sort - b.sort).forEach((s, si) => {
      for (const code of requiredAt(portal, d.entityTypeId, cat, s.id)) {
        if (!out.has(code)) out.set(code, { stageId: s.id, name: nice(s.name), color: stageColor(s.color), pipe: nice(pipe.name), order: ci * 1000 + si });
      }
    });
  });
  return out;
}

export function fieldGroups(o: {
  portal?: Portal; me: Me; dataset: Dataset; mode: 'stage' | 'topic'; lang: 'mn' | 'en' | 'ko';
  t: { cols: Record<string, string>; groupBasic: string; groupTeam: string; groupParent: string; requiredFrom: (s: string) => string; optionalFields: string; general: string; studentFields: string };
}): FieldGroup[] {
  const { portal, me, dataset, mode, lang, t } = o;
  const et = dataset.entityTypeId;
  const basic = [...BASIC, ...(et === 2 ? ['COMMENTS'] : [])].map((k) => colInfo(portal, et, k, t.cols));
  const student = [...CONTACT_BASIC, ...visibleContactFields(portal, me).map(([c]) => `CONTACT.${c}`)].map((k) => colInfo(portal, et, k, t.cols));
  const groups: FieldGroup[] = [
    { id: 'basic', section: 'basic', label: t.groupBasic, color: BASIC_COLOR, cols: basic, subs: [{ id: 'all', label: '', cols: basic }] },
    { id: 'student', section: 'basic', label: t.studentFields, color: STUDENT_COLOR, cols: student, subs: [{ id: 'all', label: '', cols: student }] },
  ];
  const team = teamColumns(dataset).map((k) => colInfo(portal, et, k, t.cols));
  if (team.length) groups.push({ id: 'team', section: 'basic', label: t.groupTeam, color: TEAM_COLOR, cols: team, subs: [{ id: 'all', label: '', cols: team }] });
  const fields = visibleFields(portal, me, et).map(([code]) => colInfo(portal, et, code, t.cols));

  const byTopic = (cols: Col[], section: FieldGroup['section'], prefix = '') => {
    const m = new Map<string, Col[]>();
    for (const c of cols) { const tp = topicOf(c.def?.label || c.label, c.type); m.set(tp.id, [...(m.get(tp.id) || []), c]); }
    return [...TOPICS, OTHER_TOPIC].filter((tp) => m.has(tp.id)).map((tp) => {
      const list = sortCols(m.get(tp.id)!);
      return { id: `${section}-${tp.id}`, section, label: `${prefix}${tp.name[lang]}`, color: tp.color, cols: list, subs: subsFor(tp, list, portal, dataset, lang, t.general) };
    });
  };

  if (mode === 'stage') {
    const first = firstRequired(portal, dataset);
    const multi = dataset.categoryIds.length > 1;
    const req = new Map<string, FieldGroup & { order: number }>();
    const rest: Col[] = [];
    for (const c of fields) {
      const f = first.get(c.key);
      if (!f) { rest.push(c); continue; }
      const g = req.get(f.stageId) || { id: `req-${f.stageId}`, section: 'required' as const, label: f.name, hint: multi ? f.pipe : undefined, color: f.color, cols: [], subs: [], order: f.order };
      g.cols.push(c);
      req.set(f.stageId, g);
    }
    // Inside a stage, fields sit by topic, in that topic's colour
    const byTopicSubs = (cols: Col[]): SubGroup[] => {
      const m = new Map<string, Col[]>();
      for (const c of cols) { const tp = topicOf(c.def?.label || c.label, c.type); m.set(tp.id, [...(m.get(tp.id) || []), c]); }
      const list = [...TOPICS, OTHER_TOPIC].filter((tp) => m.has(tp.id));
      return list.length < 2 ? [{ id: 'all', label: '', cols: sortCols(cols) }] : list.map((tp) => ({ id: tp.id, label: tp.name[lang], color: tp.color, cols: sortCols(m.get(tp.id)!) }));
    };
    groups.push(...[...req.values()].sort((a, b) => a.order - b.order).map(({ order: _o, ...g }) => ({ ...g, cols: sortCols(g.cols), subs: byTopicSubs(g.cols) })));
    groups.push(...byTopic(rest, 'optional'));
  } else {
    groups.push(...byTopic(fields, 'optional'));
  }

  if (et !== 2) {
    const parent = [colInfo(portal, et, 'PARENT.STAGE', t.cols), ...visibleFields(portal, me, 2).map(([code]) => colInfo(portal, et, `PARENT.${code}`, t.cols))];
    const [stageCol, ...rest] = parent;
    const pg = byTopic(rest, 'parent', `${t.cols.DEAL} · `);
    groups.push({ id: 'parent-basic', section: 'parent', label: `${t.cols.DEAL} · ${t.groupBasic}`, color: BASIC_COLOR, cols: [stageCol], subs: [{ id: 'all', label: '', cols: [stageCol] }] }, ...pg);
  }
  return groups.filter((g) => g.cols.length);
}

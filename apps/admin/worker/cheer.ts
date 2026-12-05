// The warm bits of the home screen: this week's wins (students who reached a big milestone) and a gentle count of
// the students someone helped move forward. Never a ranking: the count is only ever about the person (or, for a
// manager, the whole team together), and nobody else's number is sent.
import type { Env } from './env';
import type { Portal } from '../shared/portal';
import type { Persona } from '../shared/perms';
import { TEAMS, type Team, type Scope } from '../shared/teams';
import { MILESTONES, SCHOOL_FIELDS, milestoneOf, shortSchool, destinationOf, type Milestone } from '../shared/milestones';
import { otherNameFor, isOtherOption } from '../shared/fieldmeta';
import { batch, listItems } from './bitrix/client';
import { listOptions } from './lists';
import { stageOf } from '../shared/portal';

export interface Win { key: string; first: string; school: string | null; milestone: Milestone; at: string; mine: boolean; dest: 'KR' | 'MN' }
export interface Cheer { wins: Win[]; helped: { count: number; scope: 'me' | 'team' | 'all' } }

const WEEK = 7 * 864e5;
const MAX_WINS = 12;

const journeyTeams = () => TEAMS.filter((t) => t.workspace === 'consultant');

/** Whose wins a person sees: their consultant team's, or everyone's for the queue teams, Customer Center and the director. */
function winTeams(team?: Team): Team[] {
  return team && team.workspace === 'consultant' ? [team] : journeyTeams();
}

export async function cheer(env: Env, portal: Portal, persona: Persona, teamId?: string): Promise<Cheer> {
  const team = TEAMS.find((t) => t.id === teamId && (persona.role === 'admin' || persona.teams.includes(t.id)));
  const key = `cheer:v1:${team?.id || '-'}:${persona.role}:${persona.bitrixUserId ?? '-'}:${persona.email}`;
  const hit = await env.CACHE.get(key, 'json').catch(() => null);
  if (hit) return hit as Cheer;
  const since = new Date(Date.now() - WEEK).toISOString();
  const [wins, helped] = await Promise.all([weekWins(env, portal, persona, winTeams(team), since), helpedCount(env, portal, persona, team, since)]);
  const out = { wins, helped };
  await env.CACHE.put(key, JSON.stringify(out), { expirationTtl: 120 }).catch(() => undefined);
  return out;
}

// ---------- wins
async function weekWins(env: Env, portal: Portal, persona: Persona, teams: Team[], since: string): Promise<Win[]> {
  const pipes = new Set(teams.flatMap((t) => t.scopes.map((s) => `${s.entityTypeId}:${s.categoryId}`)));
  const byType = new Map<number, string[]>();
  for (const stageId of Object.values(MILESTONES).flat()) {
    const pipe = portal.pipelines.find((p) => p.stages.some((s) => s.id === stageId));
    if (!pipe || !pipes.has(`${pipe.entityTypeId}:${pipe.categoryId}`)) continue;
    byType.set(pipe.entityTypeId, [...(byType.get(pipe.entityTypeId) || []), stageId]);
  }
  if (!byType.size) return [];
  const cmds: Record<string, [string, Record<string, unknown>]> = {};
  for (const [et, stages] of byType) {
    cmds[`w${et}`] = ['crm.item.list', {
      entityTypeId: et, filter: { '@stageId': stages, '>=movedTime': since }, order: { movedTime: 'DESC' }, useOriginalUfNames: 'Y',
      select: ['id', 'stageId', 'categoryId', 'assignedById', 'movedTime', 'contactId', 'parentId2', ...schoolCodes(et)],
    }];
  }
  const { results } = await batch(env, cmds);
  const items: (Record<string, any> & { et: number })[] = [];
  for (const et of byType.keys()) for (const it of (results[`w${et}`] as any)?.items || []) items.push({ ...it, et });
  items.sort((a, b) => String(b.movedTime).localeCompare(String(a.movedTime)));

  // One win per student and milestone (a Seoul student admitted to two schools shows once), and a mix of
  // milestones: a week of many contracts still shows its visas and departures
  const seen = new Set<string>();
  const groups = new Map<Milestone, typeof items>();
  for (const it of items) {
    const m = milestoneOf(it.stageId);
    const who = it.contactId || `${it.et}:${it.id}`;
    if (!m || seen.has(`${who}:${m}`)) continue;
    seen.add(`${who}:${m}`);
    groups.set(m, [...(groups.get(m) || []), it]);
  }
  const picked: typeof items = [];
  for (let i = 0; picked.length < MAX_WINS && [...groups.values()].some((g) => g.length > i); i++) {
    for (const g of groups.values()) if (g[i] && picked.length < MAX_WINS) picked.push(g[i]);
  }
  // (kept in that mixed order, so the first few on screen are not all the same kind)
  if (!picked.length) return [];

  // First names, and the parent deal's school for items that don't carry their own
  const contactIds = [...new Set(picked.map((x) => Number(x.contactId)).filter(Boolean))];
  const parentIds = [...new Set(picked.filter((x) => x.et !== 2 && !schoolValue(x, x.et) && x.parentId2).map((x) => Number(x.parentId2)))];
  const more: Record<string, [string, Record<string, unknown>]> = {};
  if (contactIds.length) more.contacts = ['crm.contact.list', { filter: { '@ID': contactIds }, select: ['ID', 'NAME'] }];
  if (parentIds.length) more.parents = ['crm.item.list', { entityTypeId: 2, filter: { '@id': parentIds }, select: ['id', ...schoolCodes(2)], useOriginalUfNames: 'Y' }];
  const extra = Object.keys(more).length ? (await batch(env, more)).results : {};
  const names = new Map<number, string>(((extra.contacts as any[]) || []).map((c) => [Number(c.ID), String(c.NAME || '').trim()]));
  const parents = new Map<number, any>((((extra.parents as any)?.items) || []).map((d: any) => [Number(d.id), d]));

  const schoolName = await schoolResolver(env, portal);
  return picked.map((it) => {
    const own = schoolValue(it, it.et);
    const parent = !own && it.parentId2 ? parents.get(Number(it.parentId2)) : null;
    const school = own ? schoolName(it.et, own.code, own.value, it) : parent ? (() => { const p = schoolValue(parent, 2); return p ? schoolName(2, p.code, p.value, parent) : null; })() : null;
    return {
      key: `${it.et}:${it.id}`,
      first: names.get(Number(it.contactId)) || '',
      school,
      milestone: milestoneOf(it.stageId)!,
      at: String(it.movedTime),
      mine: !!persona.bitrixUserId && Number(it.assignedById) === persona.bitrixUserId,
      dest: destinationOf(it.et, Number(it.categoryId)),
    };
  }).filter((w) => w.first);
}

const schoolCodes = (et: number) => {
  const codes = SCHOOL_FIELDS[String(et)] || [];
  return [...codes, ...codes.map(otherNameFor).filter(Boolean) as string[]];
};

function schoolValue(it: Record<string, any>, et: number) {
  for (const code of SCHOOL_FIELDS[String(et)] || []) {
    const v = Array.isArray(it[code]) ? it[code][0] : it[code];
    if (v !== undefined && v !== null && v !== '' && v !== '0' && v !== 0) return { code, value: String(v) };
  }
  return null;
}

/** School list value → its short name; "Бусад" → the typed name. Lists that can't be read give no name. */
async function schoolResolver(env: Env, portal: Portal) {
  const ids = new Set<number>();
  for (const [et, codes] of Object.entries(SCHOOL_FIELDS)) for (const c of codes) { const id = portal.fields[et]?.[c]?.iblockId; if (id) ids.add(id); }
  const lists = new Map<number, Map<string, string>>();
  await Promise.all([...ids].map(async (id) => {
    try { lists.set(id, new Map((await listOptions(env, id)).map((o) => [o.id, o.value]))); } catch { /* no name, no problem */ }
  }));
  return (et: number, code: string, value: string, it: Record<string, any>): string | null => {
    const def = portal.fields[String(et)]?.[code];
    const label = def?.iblockId ? lists.get(def.iblockId)?.get(value) : def?.items?.find((x) => x.id === value)?.value;
    if (!label) return null;
    if (isOtherOption(label)) {
      const typed = String(it[otherNameFor(code) || ''] || '').trim();
      return typed ? shortSchool(typed) : null;
    }
    return shortSchool(label);
  };
}

// ---------- "You helped N students move forward this week"
async function helpedCount(env: Env, portal: Portal, persona: Persona, team: Team | undefined, since: string): Promise<Cheer['helped']> {
  const students = new Set<string>();
  const failed = (stageId: string) => stageOf(portal, stageId)?.semantics === 'failure';
  let scope: Cheer['helped']['scope'] = 'me';
  let scopes: Scope[] = [];
  let mine = false;
  if (team && team.workspace === 'consultant') {
    scopes = team.scopes.filter((s) => s.access === 'edit');
    if (persona.role === 'manager' || persona.role === 'admin') scope = 'team';
    else mine = true;
  } else if (!team && persona.role === 'admin') {
    scopes = journeyTeams().flatMap((t) => t.scopes.filter((s) => s.access === 'edit'));
    scope = 'all';
  }
  if (mine && !persona.bitrixUserId) scopes = [];
  const seenPipe = new Set<string>();
  const lists = await Promise.all(scopes.filter((s) => !seenPipe.has(`${s.entityTypeId}:${s.categoryId}`) && seenPipe.add(`${s.entityTypeId}:${s.categoryId}`)).map((s) =>
    listItems(env, s.entityTypeId, { categoryId: s.categoryId, '>=movedTime': since, ...(mine ? { assignedById: persona.bitrixUserId } : {}) },
      ['id', 'stageId', 'contactId', 'parentId2'], { max: 500, order: { movedTime: 'DESC' } })
      .then((r) => r.items.map((it: any) => ({ ...it, et: s.entityTypeId })))
      .catch(() => [] as any[])));
  const studentOf = new Map<string, string>();
  for (const it of lists.flat()) {
    const k = it.contactId ? `c${it.contactId}` : it.parentId2 ? `d${it.parentId2}` : `${it.et}:${it.id}`;
    studentOf.set(`${it.et}:${it.id}`, k);
    if (!failed(String(it.stageId))) students.add(k);
  }
  // What the person moved here themselves (accountants confirming payments, documents ticked through…)
  if (scope === 'me') {
    const since2 = since.slice(0, 19).replace('T', ' ');
    const r = await env.DB.prepare(`SELECT DISTINCT entity_type_id AS et, item_id AS id FROM audit_log
      WHERE actor_email = ? AND action = 'stage' AND ok = 1 AND at >= ? AND item_id IS NOT NULL`).bind(persona.email, since2).all<{ et: number; id: number }>().catch(() => ({ results: [] as { et: number; id: number }[] }));
    for (const x of r.results) students.add(studentOf.get(`${x.et}:${x.id}`) || `${x.et}:${x.id}`);
  }
  return { count: students.size, scope };
}

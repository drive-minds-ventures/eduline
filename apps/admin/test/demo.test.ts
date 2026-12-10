// The demo portal must give every team member something to look at: at least DEMO_MIN_PER_VIEW students in each
// ready-made view, hand-off list and queue view, and DEMO_MIN_PER_STAGE in each single-stage view. Counted the way
// the Хүснэгт page does: the same /api/records call, then the view's own filters (web/sheet.ts).
import { describe, it, expect, beforeAll } from 'vitest';
import { app } from '../worker/index';
import { FakeBitrix, DEMO_STAFF, DEMO_MIN_PER_VIEW, DEMO_MIN_PER_STAGE } from '../worker/bitrix/fake';
import { useTestPortal } from '../worker/bitrix/client';
import { makeEnv, H } from './helpers';
import { SNAPSHOT } from '../shared/snapshot';
import { TEAMS, type Role } from '../shared/teams';
import { datasetsFor, presetsFor, serverColumns, colInfo, matches, type Ctx } from '../web/sheet';
import { requiredAt, pipelineOf } from '../shared/portal';
import type { Env } from '../worker/env';

let env: Env;
beforeAll(() => {
  env = makeEnv();
  useTestPortal(new FakeBitrix());
});

const req = (path: string, init: RequestInit = {}) => app.request(`http://localhost${path}`, init, env);

/** Everyone in the demo staff list, with the team and role they stand for (the Seoul manager also runs Customer Center). */
const people = TEAMS.flatMap((team) => DEMO_STAFF
  .filter((u) => u.team === team.id || (team.id === 'cc' && u.id === 33))
  .map((u) => ({ team, role: (team.id === 'cc' && u.id === 33 ? 'manager' : u.role) as Role, user: u })));

describe('demo students', () => {
  it('every team and role has someone in the demo staff list', () => {
    for (const t of TEAMS) for (const role of t.roles) expect(people.some((p) => p.team.id === t.id && p.role === role), `${t.id} ${role}`).toBe(true);
  });

  it.each(people.map((p) => [`${p.team.id} ${p.role} ${p.user.name}`, p] as const))('%s sees enough students in every view', async (_, p) => {
    const set = await req('/api/admin/view-as', { method: 'POST', headers: H, body: JSON.stringify({ teams: [p.team.id], role: p.role, bitrixUserId: p.user.id, label: p.user.name }) });
    const cookie = (set.headers.get('set-cookie') || '').split(';')[0];
    const me = (await (await req('/api/me', { headers: { cookie } })).json()) as any;
    const datasets = datasetsFor(p.team, me);
    const presets = presetsFor(p.team, SNAPSHOT, datasets);
    expect(presets.length).toBeGreaterThan(0);
    const ctx: Ctx = { portal: SNAPSHOT, users: [], options: {}, meId: p.user.id };
    const short: string[] = [];
    for (const v of presets) {
      const d = datasets.find((x) => x.id === v.dataset)!;
      const { columns, parentColumns, contactColumns } = serverColumns(v, [...v.columns, ...(v.wide || [])]);
      const need = new Set<string>();
      for (const c of d.categoryIds) for (const st of pipelineOf(SNAPSHOT, d.entityTypeId, c)?.stages || []) for (const code of requiredAt(SNAPSHOT, d.entityTypeId, c, st.id)) if (code.startsWith('UF_')) need.add(code);
      const qs = new URLSearchParams({ team: p.team.id, entityTypeId: String(d.entityTypeId), categoryIds: d.categoryIds.join(','),
        columns: [...new Set([...columns, ...v.filters.map((f) => f.field).filter((f) => f.startsWith('UF_')), ...need])].slice(0, 80).join(','),
        parentColumns: parentColumns.join(','), contactColumns: contactColumns.join(',') });
      if (d.readOnly) qs.set('readonly', '1');
      if (v.closed) qs.set('active', '0');
      const body = (await (await req(`/api/records?${qs}`, { headers: { cookie } })).json()) as any;
      const n = (body.rows as any[]).filter((r) => v.filters.every((f) => matches(r, f, colInfo(SNAPSHOT, d.entityTypeId, f.field, {}), ctx))).length;
      const min = v.kind === 'stage' ? DEMO_MIN_PER_STAGE : DEMO_MIN_PER_VIEW;
      if (n < min) short.push(`${v.id} (${v.name.en}): ${n}`);
    }
    expect(short).toEqual([]);
  });
});

// The demo students follow the journeys in the specs (kr-student-journey.md, mn-d2-journey.md, d4-journey.md):
// school items only once the contract is confirmed, one step at a time, and the side-by-side parts only where the
// spec has them (Seoul documents next to the application, the Korean number next to the visa or departure).
describe('demo students follow the journeys', () => {
  const portal = new FakeBitrix();
  const deals = [...portal.items.get(2)!.values()].filter((d) => [5, 7, 9].includes(Number(d.categoryId)));
  const kids = (d: { id: number }) => [1042, 1046, 1050].flatMap((et) => [...(portal.items.get(et)?.values() || [])]).filter((x) => Number(x.parentId2) === d.id);
  const sem = (stageId: unknown) => SNAPSHOT.pipelines.flatMap((p) => p.stages).find((s) => s.id === stageId)!.semantics;
  const open = (x: { stageId: unknown }) => sem(x.stageId) === 'process';
  const at = (items: any[], cat: number) => items.filter((x) => x.categoryId === cat);

  it('has school items only after the contract is confirmed, and every confirmed contract has them', () => {
    const bad: string[] = [];
    for (const d of deals) {
      const items = kids(d);
      const won = String(d.stageId).endsWith(':WON');
      // Seoul exceptions: a swap in progress (deal back at 3 – 4.2, the dropped school at Сургууль солих) and a
      // cancelled contract (every application at Гэрээ цуцлалт)
      const swapping = d.categoryId === 9 && ['C9:UC_2V8BP4', 'C9:EXECUTING', 'C9:PREPAYMENT_INVOICE'].includes(String(d.stageId)) && items.some((x) => x.stageId === 'DT1050_27:UC_OLUV5K');
      const cancelled = d.categoryId === 9 && at(items, 27).length > 0 && at(items, 27).every((x) => x.stageId === 'DT1050_27:UC_9RTVKX');
      if (items.length && !won && !swapping && !cancelled) bad.push(`${d.id} ${d.stageId} has ${items.length} items`);
      if (won && !items.length) bad.push(`${d.id} ${d.stageId} has no items`);
    }
    expect(bad).toEqual([]);
  });

  it('moves one step at a time', () => {
    const bad: string[] = [];
    const done = (items: any[], cat: number) => items.some((x) => x.categoryId === cat && sem(x.stageId) === 'success');
    for (const d of deals) {
      const items = kids(d);
      const why = (s: string) => bad.push(`${d.id} (${d.stageId}): ${s} — ${items.map((x) => x.stageId).join(', ')}`);
      if (d.categoryId === 5) {
        if (at(items, 19).length > 1) why('more than one school item');
        if (items.filter((x) => [19, 21, 41, 43].includes(x.categoryId) && open(x)).length > 1) why('two D4 steps open at once');
        for (const [c, prev] of [[21, 19], [41, 21], [43, 41]]) if (at(items, c).length && !done(items, prev)) why(`${c} before ${prev} succeeded`);
        if (at(items, 47).length && !items.some((x) => ['DT1042_41:CLIENT', 'DT1042_41:NEW', 'DT1042_41:SUCCESS'].includes(x.stageId))) why('number before the SIM step');
      }
      if (d.categoryId === 7) {
        const chosen = at(items, 25).filter((x) => ['DT1046_25:UC_N5RWDO', 'DT1046_25:UC_BKCXGD', 'DT1046_25:UC_3V444Z', 'DT1046_25:SUCCESS'].includes(x.stageId));
        if (chosen.length > 1) why('two chosen schools');
        if (chosen.length && at(items, 25).some((x) => open(x) && !chosen.includes(x))) why('other schools still open after one was chosen');
        if (at(items, 31).length && !done(items, 25)) why('visa before a school was chosen');
        if (at(items, 37).length && !at(items, 31).length) why('Korean number without a visa item');
      }
      if (d.categoryId === 9) {
        const school = (x: any) => x.UF_CRM_13_1786430297;
        for (const k of at(items, 27)) if (!at(items, 33).some((m) => school(m) === school(k))) why(`application ${k.id} has no documents item`);
        if (at(items, 27).filter((x) => x.stageId === 'DT1050_27:SUCCESS').length > 1) why('two chosen schools');
        if (done(items, 27) && at(items, 27).some(open)) why('other schools still open after one was chosen');
        if (at(items, 35).length !== (done(items, 27) ? 1 : 0)) why('chosen school and pipeline 35 disagree');
      }
    }
    expect(bad).toEqual([]);
  });

  it('nobody waits at D2 4.2 with a 0 ₮ fee (it confirms itself)', () => {
    expect(deals.filter((d) => ['C7:EXECUTING', 'C9:PREPAYMENT_INVOICE'].includes(String(d.stageId)) && !Number(d.opportunity)).map((d) => d.id)).toEqual([]);
  });
});

describe('the demo runs the "contract confirmed" robots', () => {
  const won = async (cat: number, fields: Record<string, unknown>) => {
    const p = new FakeBitrix();
    const deal = [...p.items.get(2)!.values()].find((d) => d.categoryId === cat && !String(d.stageId).endsWith('WON'))!;
    await p.call({ method: 'crm.item.update', params: { entityTypeId: 2, id: deal.id, fields: { ...fields, stageId: `C${cat}:WON` } } });
    const kids = (et: number) => [...(p.items.get(et)?.values() || [])].filter((x) => Number(x.parentId2) === deal.id);
    return { p, deal, kids };
  };
  it('D2 Mongolia: one school item per chosen school', async () => {
    const { kids, deal, p } = await won(7, { UF_CRM_1785406192: '3701', UF_CRM_1785639619: '3702', UF_CRM_AUTO_SLOT1_ITEMS: null, UF_CRM_AUTO_SLOT2_ITEMS: null });
    const before = kids(1046).length;
    expect(kids(1046).filter((x) => x.stageId === 'DT1046_25:NEW').length).toBeGreaterThanOrEqual(2);
    // Moving again does not make them twice
    await p.call({ method: 'crm.item.update', params: { entityTypeId: 2, id: deal.id, fields: { stageId: 'C7:EXECUTING' } } });
    await p.call({ method: 'crm.item.update', params: { entityTypeId: 2, id: deal.id, fields: { stageId: 'C7:WON' } } });
    expect(kids(1046).length).toBe(before);
  });
  it('D4: the chosen school item', async () => {
    const { kids } = await won(5, { UF_CRM_1787655271: '5501', UF_CRM_AUTO_WON_RAN: null });
    expect(kids(1042).some((x) => x.stageId === 'DT1042_19:NEW')).toBe(true);
  });
  it('Сургалт: the class of the student\'s level', async () => {
    const { kids } = await won(3, { UF_CRM_1781515601: '697', UF_CRM_AUTO_WON_RAN: null }); // 2-B
    expect(kids(1038).some((x) => x.stageId === 'DT1038_29:CLIENT')).toBe(true);
  });
});

import { afterEach, describe, expect, it, vi } from 'vitest';
import { nextStage, pipelineOf, type Portal } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';
import { ApiError } from '../web/api';
import type { Row } from '../web/lib';
import { isStageChanged, moveProblem, moveRecord } from '../web/moves';
import { describe as stepOf, kindOf } from '../web/nextStep';
import { forResponsible } from '../web/screens/Students';
import type { UXText } from '../web/uxText';

const row = (over: Partial<Row> = {}): Row => ({ key: '1042:1', entityTypeId: 1042, id: 1, title: '', stageId: '', categoryId: 43, assignedById: 10, updatedTime: '', contactId: 5, canEdit: true, ...over });

describe('students in Korea (D4, 4. СОЛОНГОСТ БАЙГАА)', () => {
  const pipe = pipelineOf(SNAPSHOT, 1042, 43)!;
  it('goes from term to term', () => {
    expect(nextStage(pipe, 'DT1042_43:NEW')?.name).toBe('2-р улирал');
    expect(nextStage(pipe, 'DT1042_43:UC_5XGBMF')?.id).toBe('DT1042_43:UC_ZRMNIE');
  });
  it('suggests nothing after term 8 or "needs attention"', () => {
    expect(nextStage(pipe, 'DT1042_43:UC_ZRMNIE')).toBeUndefined();
    expect(nextStage(pipe, 'DT1042_43:UC_95DQXS')).toBeUndefined();
    expect(nextStage(pipe, 'DT1042_43:UC_95DQXS', new Set())).toBeUndefined();
  });
  it('keeps a student who needs attention on the to-do list, to open the card', () => {
    const ux = { doAttention: 'open the card', doQuiet: 'nothing', whenIdle: () => '' } as unknown as UXText;
    const r = row({ stageId: 'DT1042_43:UC_95DQXS', next: null } as Partial<Row>);
    expect(stepOf(r, SNAPSHOT, ux)).toMatchObject({ kind: 'move', text: 'open the card' });
    expect(kindOf({ ...r, canEdit: false })).toBe('quiet');
    expect(kindOf({ ...r, stageId: 'DT1042_43:UC_ZRMNIE' })).toBe('quiet');
  });
});

describe('a move', () => {
  afterEach(() => vi.unstubAllGlobals());
  it('says which stage the person was looking at', async () => {
    const sent = vi.fn(async (_path: string, _init: RequestInit) => new Response('{"ok":true}'));
    vi.stubGlobal('fetch', sent);
    await moveRecord({ entityTypeId: 2, id: 7 }, 'C7:NEW', 'C7:LOSE', { UF_A: '1' });
    expect(sent.mock.calls[0][0]).toBe('/admin/v1/crm/record/2/7/stage');
    expect(JSON.parse(String(sent.mock.calls[0][1].body))).toEqual({ stageId: 'C7:LOSE', fromStageId: 'C7:NEW', fields: { UF_A: '1' } });
  });
  it('tells where the student is when the screen was old', () => {
    const t = { stageChanged: (s: string) => `now at ${s}` };
    const e = new ApiError(409, 'stage_changed', 'moved', { stageId: 'C7:WON' });
    expect(isStageChanged(e)).toBe(true);
    expect(moveProblem(e, SNAPSHOT as Portal, t).toLowerCase()).toBe('now at баталгаажсан');
    expect(isStageChanged(new ApiError(409, 'visa_risk', 'x'))).toBe(false);
    expect(moveProblem(new Error('offline'), SNAPSHOT as Portal, t)).toBe('offline');
  });
});

it('lists only the students nobody is responsible for', () => {
  const rows = [row({ id: 1 }), row({ id: 2, assignedById: null }), row({ id: 3, assignedById: 0 })];
  expect(forResponsible(rows, true).map((r) => r.id)).toEqual([2, 3]);
  expect(forResponsible(rows, false)).toHaveLength(3);
});

// The D2 Korea student card: the fee rules, the dashboard's own extras, and per-university settings.
import { describe, it, expect, beforeEach } from 'vitest';
import { app } from '../worker/index';
import { FakeBitrix } from '../worker/bitrix/fake';
import { useTestPortal } from '../worker/bitrix/client';
import { makeEnv, H } from './helpers';
import type { Env } from '../worker/env';
import { KR, ITEM } from '../shared/krflow';
import { stepsFor, currentStep, cleanPrefs, EXAM } from '../shared/krflow';
import { cleanAdmissions } from '../shared/admissions';

let env: Env;
let portal: FakeBitrix;
const as = (p: object) => `et_view_as=${encodeURIComponent(JSON.stringify(p))}`;
const consultant = as({ teams: ['d2kr'], role: 'staff', bitrixUserId: 31, label: 'KR' });
const accountant = as({ teams: ['acc_kr'], role: 'accountant', bitrixUserId: 52, label: 'ACC' });
const docs = as({ teams: ['docs'], role: 'staff', bitrixUserId: 71, label: 'DOCS' });
const req = (path: string, init: RequestInit = {}, cookie?: string) =>
  app.request(`http://localhost${path}`, { ...init, headers: { ...H, ...(cookie ? { cookie } : {}), ...(init.headers || {}) } }, env);
const json = async (r: Response) => ({ status: r.status, body: await r.json() as any });

beforeEach(() => {
  env = makeEnv();
  portal = new FakeBitrix();
  useTestPortal(portal);
});

/** A D2 Korea deal of consultant 31 waiting for the fee, with a school chosen and a fee to pay. */
function feeDeal() {
  const d = [...portal.items.get(2)!.values()].find((x) => x.categoryId === 9 && Number(x.assignedById) === 31)!;
  Object.assign(d, { stageId: KR.FEE, opportunity: 330000, UF_CRM_1785406192: '3702', UF_CRM_1785654583: '4701', UF_CRM_1785654620: '4901', UF_CRM_1785657202: '6101', UF_CRM_1790518341559: '2009', UF_CRM_1785639619: null, UF_CRM_1785639651: null, UF_CRM_1785639689: null, UF_CRM_1785639714: null });
  for (const [id, it] of portal.items.get(1050)!) if (Number(it.parentId2) === d.id) portal.items.get(1050)!.delete(id);
  for (let n = 1; n <= 5; n++) delete d[`UF_CRM_AUTO_SLOT${n}_ITEMS`];
  return d;
}

describe('the fee', () => {
  it('a Seoul consultant confirms the fee with a plain stage move (process map CP-006 to-be)', async () => {
    const d = feeDeal();
    const r = await json(await req(`/api/record/2/${d.id}/stage`, { method: 'POST', body: JSON.stringify({ stageId: KR.WON }) }, consultant));
    expect(r.status).toBe(200);
    expect(d.stageId).toBe(KR.WON);
  });

  it('someone outside the Seoul team, accounting and management cannot confirm the fee', async () => {
    const d = feeDeal();
    expect((await req(`/api/flow/deal/${d.id}/fee-paid`, { method: 'POST' }, docs)).status).toBe(403);
    expect(d.stageId).toBe(KR.FEE);
  });

  it('a consultant can go ahead unpaid: the deal is confirmed, items are created and a reminder stays', async () => {
    const d = feeDeal();
    expect((await req(`/api/flow/deal/${d.id}/defer-fee`, { method: 'POST', body: JSON.stringify({ note: '' }) }, consultant)).status).toBe(400);
    const r = await req(`/api/flow/deal/${d.id}/defer-fee`, { method: 'POST', body: JSON.stringify({ note: 'Deadline Friday', due: '2026-12-15' }) }, consultant);
    expect(r.status).toBe(200);
    expect(d.stageId).toBe(KR.WON);
    const items = [...portal.items.get(1050)!.values()].filter((x) => Number(x.parentId2) === d.id);
    expect(items.map((x) => x.categoryId).sort()).toEqual([27, 33]);
    const ex = await json(await req(`/api/flow/extras/2/${d.id}`, {}, consultant));
    expect(ex.body.fee).toMatchObject({ deferred: true, note: 'Deadline Friday', due: '2026-12-15' });
    // Accounting, a manager or the Seoul consultant clears it; nobody else
    expect((await req(`/api/flow/deal/${d.id}/fee-paid`, { method: 'POST' }, docs)).status).toBe(403);
    expect((await req(`/api/flow/deal/${d.id}/fee-paid`, { method: 'POST', body: '{}' }, consultant)).status).toBe(200);
    expect((await json(await req(`/api/flow/extras/2/${d.id}`, {}, consultant))).body.fee.deferred).toBe(false);
  });

  it('accounting confirms a fee waiting at 4.2', async () => {
    const d = feeDeal();
    const r = await req(`/api/flow/deal/${d.id}/fee-paid`, { method: 'POST', body: JSON.stringify({ date: '2026-11-24' }) }, accountant);
    expect(r.status).toBe(200);
    expect(d.stageId).toBe(KR.WON);
    expect(d.UF_CRM_1789181770267).toBe('2026-11-24');
  });

  it('"contact later" needs a reason and keeps it', async () => {
    const d = feeDeal();
    d.stageId = KR.CONSULT;
    Object.assign(d, { UF_CRM_1785654583: '4701', UF_CRM_1785654620: '4901', UF_CRM_1785657202: '6101' });
    expect((await req(`/api/flow/deal/${d.id}/later`, { method: 'POST', body: JSON.stringify({ reason: ' ' }) }, consultant)).status).toBe(400);
    expect((await req(`/api/flow/deal/${d.id}/later`, { method: 'POST', body: JSON.stringify({ reason: 'Next intake' }) }, consultant)).status).toBe(200);
    expect(d.stageId).toBe(KR.LATER);
    expect((await json(await req(`/api/flow/extras/2/${d.id}`, {}, consultant))).body.later.reason).toBe('Next intake');
  });
});

describe('university items', () => {
  const kids = () => {
    const d = feeDeal();
    d.stageId = KR.WON; d.UF_CRM_1785639619 = '3901';
    (portal as any).robots(2, d);
    return [...portal.items.get(1050)!.values()].filter((x) => Number(x.parentId2) === d.id);
  };

  it('admissions details: sensitive fields are kept from roles that may not see them, and copy skips per-university fields', async () => {
    const items = kids();
    const kr = items.filter((x) => x.categoryId === 27);
    const mn = items.find((x) => x.categoryId === 33)!;
    const put = await req(`/api/flow/extras/1050/${kr[0].id}/admissions`, { method: 'PUT', body: JSON.stringify({ value: { lastNameLatin: 'BOLD', passportNo: 'E1234567', portalPassword: 'secret', portalId: 'bold01', nope: 'x' } }) }, consultant);
    expect(put.status).toBe(200);
    const mine = await json(await req(`/api/flow/extras/1050/${kr[0].id}`, {}, consultant));
    expect(mine.body.admissions).toMatchObject({ lastNameLatin: 'BOLD', passportNo: 'E1234567', portalPassword: 'secret' });
    expect(mine.body.admissions.nope).toBeUndefined();
    // The documents team sees identity fields but not portal passwords; the MN item is theirs
    const copy = await json(await req(`/api/flow/admissions/${kr[0].id}/copy`, { method: 'POST', body: JSON.stringify({ to: [kr[1].id, mn.id] }) }, consultant));
    expect(copy.body.copied.sort()).toEqual([kr[1].id, mn.id].sort());
    const theirs = await json(await req(`/api/flow/extras/1050/${mn.id}`, {}, docs));
    expect(theirs.body.admissions).toMatchObject({ lastNameLatin: 'BOLD', passportNo: 'E1234567' });
    expect(theirs.body.admissions.portalPassword).toBeUndefined();
    expect(theirs.body.admissions.portalId).toBeUndefined();
    // The documents team can't open the Seoul pipeline's items
    expect((await req(`/api/flow/extras/1050/${kr[0].id}`, {}, docs)).status).toBe(403);
  });

  it('the exam step and the per-university order', async () => {
    const [item] = kids().filter((x) => x.categoryId === 27);
    expect((await req(`/api/flow/extras/1050/${item.id}/exam`, { method: 'PUT', body: JSON.stringify({ value: { fromStage: item.stageId } }) }, consultant)).status).toBe(200);
    expect((await json(await req(`/api/flow/extras/1050/${item.id}`, {}, consultant))).body.exam.fromStage).toBe(item.stageId);
    expect((await req('/api/flow/school/3701', { method: 'PUT', body: JSON.stringify({ steps: { order: ['exam', 'online', 'interview'], skip: ['interview', 'online'] } }) }, consultant)).status).toBe(200);
    const s = await json(await req('/api/flow/school/3701', {}, consultant));
    expect(s.body.steps).toEqual({ order: ['exam', 'online', 'interview'], skip: ['interview'] });
    expect((await req('/api/flow/school/3701', { method: 'PUT', body: JSON.stringify({ steps: {} }) }, accountant)).status).toBe(403);
  });
});

describe('when plans change', () => {
  /** A confirmed deal with two schools: Hanyang (slot 1) and Inha (slot 2), two items each. */
  const confirmed = () => {
    const d = feeDeal();
    d.UF_CRM_1785639619 = '3903'; // Inha in slot 2's list
    d.stageId = KR.WON;
    (portal as any).robots(2, d);
    const kids = () => [...portal.items.get(1050)!.values()].filter((x) => Number(x.parentId2) === d.id);
    return { d, kids };
  };
  const kr = (kids: any[]) => kids.filter((x) => x.categoryId === 27);
  const mn = (kids: any[]) => kids.filter((x) => x.categoryId === 33);

  it('the БАТАЛГААЖСАН robot sets each slot’s flag and only creates items for empty flags', () => {
    const { d, kids } = confirmed();
    expect(kids().length).toBe(4);
    expect([d.UF_CRM_AUTO_SLOT1_ITEMS, d.UF_CRM_AUTO_SLOT2_ITEMS]).toEqual(['Y', 'Y']);
    d.stageId = KR.POSSIBLE; d.stageId = KR.WON;
    (portal as any).robots(2, d);
    expect(kids().length).toBe(4);
  });

  it('cancel moves every item at once, and is blocked once an application is submitted', async () => {
    const { d, kids } = confirmed();
    expect((await req(`/api/flow/deal/${d.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: '' }) }, consultant)).status).toBe(400);
    const sub = kr(kids())[0];
    sub.stageId = ITEM.INTERVIEW;
    const blocked = await json(await req(`/api/flow/deal/${d.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: 'Changed mind' }) }, consultant));
    expect(blocked.status).toBe(409);
    expect(blocked.body.error).toBe('too_late');
    expect(d.stageId).toBe(KR.WON);
    sub.stageId = ITEM.ONLINE;
    sub.UF_CRM_13_1791991270094 = '2329'; // online application marked done
    expect((await req(`/api/flow/deal/${d.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: 'Changed mind' }) }, consultant)).status).toBe(409);
    sub.UF_CRM_13_1791991270094 = '2331';
    const ok = await req(`/api/flow/deal/${d.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: 'Changed mind' }) }, consultant);
    expect(ok.status).toBe(200);
    expect(d.stageId).toBe(KR.FAILED);
    expect(kr(kids()).map((x) => x.stageId)).toEqual([ITEM.CANCELLED, ITEM.CANCELLED]);
    // The Mongolia items belong to the documents team; they close too
    expect(mn(kids()).map((x) => x.stageId)).toEqual(['DT1050_33:FAIL', 'DT1050_33:FAIL']);
  });

  it('cancel with "may come back" goes to contact later with the date', async () => {
    const { d } = confirmed();
    const r = await req(`/api/flow/deal/${d.id}/cancel`, { method: 'POST', body: JSON.stringify({ reason: 'Next year', outcome: 'later', date: '2027-03-01' }) }, consultant);
    expect(r.status).toBe(200);
    expect(d.stageId).toBe(KR.LATER);
    expect(d.UF_CRM_RECONTACT_DATE).toBe('2027-03-01');
    expect(d.UF_CRM_RECONTACT_REASON).toBe('Next year');
  });

  it('swap drops only the ticked school, clears its slot and flag, and the new school gets items', async () => {
    const { d, kids } = confirmed();
    const inha = kr(kids()).find((x) => x.UF_CRM_13_1786430297 === '3704')!;
    const keep = kr(kids()).find((x) => x !== inha)!;
    keep.stageId = ITEM.INTERVIEW; // kept and already submitted: untouched
    const r = await json(await req(`/api/flow/deal/${d.id}/swap`, { method: 'POST', body: JSON.stringify({ items: [inha.id], reason: 'Prefers Seoul' }) }, consultant));
    expect(r.status).toBe(200);
    expect(r.body.slots).toEqual([2]);
    expect(d.stageId).toBe(KR.POSSIBLE);
    expect(d.UF_CRM_1785639619).toBe('');
    expect(d.UF_CRM_AUTO_SLOT2_ITEMS).toBe('');
    expect(d.UF_CRM_AUTO_SLOT1_ITEMS).toBe('Y');
    expect(inha.stageId).toBe(ITEM.SWAPPED);
    expect(keep.stageId).toBe(ITEM.INTERVIEW);
    expect(mn(kids()).filter((x) => x.stageId === 'DT1050_33:FAIL').map((x) => x.UF_CRM_13_1786430297)).toEqual(['3704']);
    // A submitted school can't be swapped
    d.stageId = KR.WON;
    expect((await req(`/api/flow/deal/${d.id}/swap`, { method: 'POST', body: JSON.stringify({ items: [keep.id], reason: 'x' }) }, consultant)).status).toBe(409);
    // New school in the free slot: the new contract confirmed → items only for it
    d.UF_CRM_1785639619 = '3901'; d.stageId = KR.POSSIBLE;
    d.stageId = KR.WON; (portal as any).robots(2, d);
    expect(kids().length).toBe(6);
  });

  it('all rejected: the student shows in "Needs a decision"; Apply again or Not this season', async () => {
    const { d, kids } = confirmed();
    for (const k of kr(kids())) k.stageId = ITEM.REJECTED;
    const f = await json(await req('/api/flow/kr/followups', {}, consultant));
    expect(f.body.decisions.find((x: any) => x.id === d.id)?.kind).toBe('rejected');
    const r = await json(await req(`/api/flow/deal/${d.id}/reapply`, { method: 'POST', body: JSON.stringify({ reason: 'Try spring' }) }, consultant));
    expect(r.status).toBe(200);
    expect(r.body.slots.sort()).toEqual([1, 2]);
    expect(d.stageId).toBe(KR.POSSIBLE);
    expect(d.UF_CRM_AUTO_SLOT1_ITEMS).toBe('');
    expect((await json(await req('/api/flow/kr/followups', {}, consultant))).body.decisions.some((x: any) => x.id === d.id)).toBe(false);
  });

  it('turning down every offer, and choosing one school', async () => {
    const { d, kids } = confirmed();
    const [a, b] = kr(kids());
    a.stageId = ITEM.PASSED; b.stageId = ITEM.PASSED;
    const r = await json(await req(`/api/flow/deal/${d.id}/decline-offers`, { method: 'POST', body: JSON.stringify({ reason: 'Going abroad elsewhere' }) }, consultant));
    expect(r.status).toBe(200);
    expect(r.body.decision).toBe('declined');
    expect([a.stageId, b.stageId]).toEqual([ITEM.NOT_CHOSEN, ITEM.NOT_CHOSEN]);
    a.stageId = ITEM.PASSED; b.stageId = ITEM.PASSED;
    expect((await req(`/api/flow/item/${a.id}/choose`, { method: 'POST' }, consultant)).status).toBe(200);
    expect([a.stageId, b.stageId]).toEqual([ITEM.CHOSEN, ITEM.NOT_CHOSEN]);
  });

  it('contact later keeps a date; Revive brings the student back to 3', async () => {
    const d = feeDeal();
    d.stageId = KR.CONSULT;
    expect((await req(`/api/flow/deal/${d.id}/later`, { method: 'POST', body: JSON.stringify({ reason: 'Next intake', date: '2027-01-10' }) }, consultant)).status).toBe(200);
    expect(d.UF_CRM_RECONTACT_DATE).toBe('2027-01-10');
    // Changing the date re-enters the stage so the reminder is set again
    expect((await req(`/api/flow/deal/${d.id}/later`, { method: 'POST', body: JSON.stringify({ reason: 'Next intake', date: '2027-02-01' }) }, consultant)).status).toBe(200);
    expect(d.stageId).toBe(KR.LATER);
    expect(d.UF_CRM_RECONTACT_DATE).toBe('2027-02-01');
    const f = await json(await req('/api/flow/kr/followups', {}, consultant));
    expect(f.body.later.find((x: any) => x.id === d.id)).toMatchObject({ date: '2027-02-01', reason: 'Next intake' });
    expect((await req(`/api/flow/deal/${d.id}/revive`, { method: 'POST', body: '{}' }, consultant)).status).toBe(200);
    expect(d.stageId).toBe(KR.POSSIBLE);
    expect(d.UF_CRM_RECONTACT_DATE).toBe('');
  });

  it('fee paid on a deal that went ahead unpaid starts the "payment confirmed" e-mail', async () => {
    const d = feeDeal();
    await req(`/api/flow/deal/${d.id}/defer-fee`, { method: 'POST', body: JSON.stringify({ note: 'Deadline' }) }, consultant);
    const r = await json(await req(`/api/flow/deal/${d.id}/fee-paid`, { method: 'POST', body: JSON.stringify({ date: '2026-11-25' }) }, accountant));
    expect(r.body.emailSent).toBe(true);
    expect(portal.workflows).toEqual([[77, d.id]]);
    expect(d.UF_CRM_1789181770267).toBe('2026-11-25');
  });
});

describe('step order helpers', () => {
  it('builds the flow in the university order and finds the exam step', () => {
    const steps = stepsFor(cleanPrefs({ order: [EXAM, 'online'], skip: ['interview'] }));
    expect(steps.map((s) => s.key)).toEqual(['materials', 'info', EXAM, 'online', 'result', 'passed', 'chosen']);
    // The exam is a Bitrix24 stage now
    expect(currentStep(steps, 'DT1050_27:UC_O5ALGL')).toBe(EXAM);
    expect(currentStep(steps, 'DT1050_27:UC_LCDFHV', { fromStage: 'DT1050_27:UC_LCDFHV' })).toBe(EXAM);
    expect(currentStep(steps, 'DT1050_27:PREPARATION', { fromStage: 'DT1050_27:UC_LCDFHV' })).toBe('online');
    // A skipped step's stage still shows where the item is
    expect(currentStep(steps, 'DT1050_27:CLIENT')).toBe('interview');
  });
  it('drops unknown admissions fields and fields the role may not see', () => {
    expect(cleanAdmissions({ email: 'a@b', passportNo: 'X', bad: 1 }, [])).toEqual({ email: 'a@b' });
  });
});

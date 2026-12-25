import { createElement as h } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { ApiError } from '../web/api';
import { tourCtx } from '../web/components/Tour';
import type { FinMe } from '../web/finance';
import { I18nProvider } from '../web/i18n';
import type { Me, Row } from '../web/lib';
import { fieldNames, moveGaps } from '../web/nextStep';
import { VIEWS } from '../web/screens/CalendarGrid';
import { ApproversWarning } from '../web/screens/Finance';
import { focusQueue, isRefund, type Item } from '../web/screens/Homes';
import { feeTotals } from '../web/screens/Overview';
import { startChoice } from '../web/screens/postExtras';
import { studentsPerGroup } from '../web/screens/Students';
import { staffError, staffProblem, type StaffRow } from '../web/staff';
import type { Portal } from '../shared/portal';

const row = (id: number, et: number, contactId: number, over: Partial<Row> = {}): Row =>
  ({ key: `${et}:${id}`, entityTypeId: et, id, title: '', stageId: '', categoryId: et === 2 ? 7 : 25, assignedById: 10, updatedTime: '', contactId, canEdit: true, ...over });

describe('what a move still lacks', () => {
  const portal = { fields: { 2: { UF_A: { label: 'Элсэлтийн улирал', type: 'string' }, UF_B: { label: 'Төлсөн өдөр', type: 'date' }, UF_C: { label: 'Зөвшөөрсөн', type: 'boolean' } } }, pipelines: [] } as unknown as Portal;
  const rec = { entityTypeId: 2, values: { UF_A: '', UF_B: null, UF_C: 'N' }, required: { WON: ['UF_A', 'UF_B', 'UF_C'], NEXT: [] } };
  it('lists every required empty field, not only the ones the trigger waits for', () => expect(moveGaps(portal, rec, 'WON', {}, ['UF_B'])).toEqual(['UF_A', 'UF_C']));
  it('leaves out what goes along with the move and what the record has', () => {
    expect(moveGaps(portal, rec, 'WON', { UF_C: 'Y' }, ['UF_B'])).toEqual(['UF_A']);
    expect(moveGaps(portal, { ...rec, values: { UF_A: 'x', UF_B: '2026-12-01', UF_C: 'Y' } }, 'WON', {})).toEqual([]);
    expect(moveGaps(portal, rec, 'NEXT', {})).toEqual([]);
  });
  it('names them, and the contract details once', () => expect(fieldNames(portal, 2, ['UF_A', 'lastName', 'phone'], 'гэрээний мэдээлэл')).toBe('Элсэлтийн улирал, Гэрээний мэдээлэл'));
});

it('knows a refund from a payment', () => {
  expect(isRefund({ entityTypeId: 1080 })).toBe(true);
  expect(isRefund({ entityTypeId: 2 })).toBe(false);
});

it('counts students in a group, not their applications', () => {
  const m = studentsPerGroup([row(1, 1046, 501), row(2, 1046, 501), row(3, 1046, 502), row(4, 2, 501)]);
  expect([...m]).toEqual([['1046:25', 2], ['deal', 1]]);
});

it('moves the calendar list by the two weeks it shows', () => expect(VIEWS.list14.dateIncrement).toEqual(VIEWS.list14.duration));

it('starts exactly the records on the list, each once', () => {
  const item = (o: Partial<Item>): Item => ({ key: '', name: '', text: '', rank: 0, urgency: 0, ...o });
  const q = focusQueue([item({ row: row(1, 2, 501) }), item({ href: 'https://x' }), item({ rec: { entityTypeId: 2, id: 1 } }), item({ rec: { entityTypeId: 1046, id: 9 } })]);
  expect(q.map((r) => `${r.entityTypeId}:${r.id}`)).toEqual(['2:1', '1046:9']);
});

it('never adds won to tugrik', () => {
  const signed = [row(1, 2, 1, { opportunity: 300_000, currencyId: 'KRW' }), row(2, 2, 2, { opportunity: 1_500_000, currencyId: 'MNT' }), row(3, 2, 3, { opportunity: 200_000, currencyId: 'KRW' })];
  expect(feeTotals(signed)).toBe('500,000 ₩ · 1,500,000 ₮');
  expect(feeTotals([])).toBe('');
});

it('does not push a new post unless someone ticks it', () => {
  expect(startChoice(null)).toEqual({ notify: false, at: null });
  expect(startChoice({ notify: true }).notify).toBe(true);
});

it('greets by the name, not the initial', () => {
  const me = { actual: { name: 'Б. Анужин' }, persona: { role: 'staff', teams: ['d2mn'] } } as unknown as Me;
  expect(tourCtx(me).name).toBe('Анужин');
});

describe('the staff form', () => {
  const s = (o: Partial<StaffRow>): StaffRow => ({ id: '', email: 'a@b.mn', name: 'X', teams: 'd2mn', role: 'staff', bitrix_user_id: null, active: 1, lang: 'mn', appRole: 'consultant', ...o });
  it('wants a real e-mail and a team', () => {
    expect(staffProblem(s({}))).toBeNull();
    expect(staffProblem(s({ email: 'bat' }))).toBe('badEmail');
    expect(staffProblem(s({ teams: '' }))).toBe('pickTeam');
  });
  it('lets a director have no team, and a person with no team be switched off', () => {
    expect(staffProblem(s({ teams: '', role: 'admin' }))).toBeNull();
    expect(staffProblem(s({ id: 'x', email: '', teams: '', active: 0 }))).toBeNull();
  });
  it('says the refusals in the dashboard’s language', () => {
    expect(staffError(new ApiError(400, 'bad_request', 'enter a valid e-mail'))).toBe('badEmail');
    expect(staffError(new ApiError(409, 'student_account', 'x'))).toBe('studentEmail');
    expect(staffError(new Error('x'))).toBeNull();
  });
});

describe('no budget approver', () => {
  const html = (o: object, approversSet = false) => renderToStaticMarkup(h(I18nProvider, null, h(MemoryRouter, null,
    h(ApproversWarning, { me: { access: { admin: false, director: false, manager: false, ...o }, canRequestBudget: false, approversSet, budgetApprovers: { mn: { ids: [], names: [], from: '' } } } as unknown as FinMe }))));
  it('warns managers, directors and admins, and nobody once it is set', () => {
    for (const who of [{ manager: true }, { director: true }, { admin: true }]) expect(html(who)).toContain('тохируулаагүй');
    expect(html({ manager: true })).not.toContain('<button');
    expect(html({})).toBe('');
    expect(html({ manager: true }, true)).toBe('');
  });
});

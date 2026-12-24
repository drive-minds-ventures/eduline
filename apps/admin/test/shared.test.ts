import { describe, it, expect } from 'vitest';
import { encode, decode } from '../demo/qs';
import { requiredAt, missingFor, nextStage, pipelineOf } from '../shared/portal';
import { SNAPSHOT } from '../shared/snapshot';
import { appAccess, canEdit, canRead, peekScopes, sensitiveGroupsFor, type Persona } from '../shared/perms';
import { sensitiveGroup } from '../shared/sensitive';

const P = (teams: string[], role: Persona['role'] = 'staff'): Persona => ({ email: 'a@b.c', name: 'A', teams, role, bitrixUserId: 5 });

describe('batch query strings', () => {
  it('round-trips nested params the way Bitrix24 reads them', () => {
    const p = { entityTypeId: 2, filter: { '@stageId': ['C9:NEW', 'C9:WON'], '%title': 'Бат' }, select: ['id', 'title'], start: 50 };
    const s = encode(p);
    expect(s).toContain('filter%5B%40stageId%5D%5B0%5D=C9%3ANEW');
    expect(decode(s)).toEqual({ entityTypeId: '2', filter: { '@stageId': ['C9:NEW', 'C9:WON'], '%title': 'Бат' }, select: ['id', 'title'], start: '50' });
  });
});

describe('required fields by stage (from the export)', () => {
  it('ҮНДСЭН АНГИ (kr): school, year, season, program and contract type from 4.1', () => {
    expect(requiredAt(SNAPSHOT, 2, 9, 'C9:NEW')).toEqual([]);
    expect(requiredAt(SNAPSHOT, 2, 9, 'C9:EXECUTING').sort()).toEqual(['UF_CRM_1785406192', 'UF_CRM_1785654583', 'UF_CRM_1785654620', 'UF_CRM_1785657202', 'UF_CRM_1790518341559']);
  });
  it('failure stages only use failure ranges', () => {
    expect(requiredAt(SNAPSHOT, 2, 9, 'C9:LOSE').sort()).toEqual(['UF_CRM_1785654583', 'UF_CRM_1785654620', 'UF_CRM_1785657202']);
    expect(requiredAt(SNAPSHOT, 2, 9, 'C9:UC_3PNRTD')).toEqual([]);
  });
  it('missingFor ignores filled fields and treats unchecked boxes as empty', () => {
    const item = { categoryId: 9, UF_CRM_1785406192: '3701', UF_CRM_1785654583: '4701', UF_CRM_1785654620: null, UF_CRM_1785657202: '', UF_CRM_1790518341559: '2009' };
    expect(missingFor(SNAPSHOT, 2, item, 'C9:EXECUTING').sort()).toEqual(['UF_CRM_1785654620', 'UF_CRM_1785657202']);
  });
  it('next stage follows sort order and skips failure stages', () => {
    const pipe = pipelineOf(SNAPSHOT, 2, 9)!;
    expect(nextStage(pipe, 'C9:UC_2V8BP4')?.id).toBe('C9:EXECUTING');
    expect(nextStage(pipe, 'C9:EXECUTING')?.id).toBe('C9:PREPAYMENT_INVOICE');
    expect(nextStage(pipe, 'C9:WON')).toBeUndefined();
  });
});

describe('permissions', () => {
  it('consultants see and change only their own students, as in Bitrix24 (SELF)', () => {
    const p = P(['d2kr']);
    expect(canEdit(p, { entityTypeId: 2, categoryId: 9, stageId: 'C9:NEW', assignedById: 5 })).toBe(true);
    expect(canRead(p, { entityTypeId: 2, categoryId: 9, assignedById: 6 })).toBe(false);
    expect(canRead(p, { entityTypeId: 1050, categoryId: 27, assignedById: 6 })).toBe(false);
    expect(canRead(p, { entityTypeId: 2, categoryId: 9, assignedById: null })).toBe(false);
  });
  it('only managers look at other teams, and correct their students too', () => {
    expect(canRead(P(['d2kr']), { entityTypeId: 2, categoryId: 7, assignedById: 5 })).toBe(false);
    const m = P(['d2kr'], 'manager');
    expect(canEdit(m, { entityTypeId: 2, categoryId: 9, stageId: 'C9:NEW', assignedById: 6 })).toBe(true);
    expect(canRead(m, { entityTypeId: 2, categoryId: 7, assignedById: 6 })).toBe(true);
    expect(canEdit(m, { entityTypeId: 2, categoryId: 7, stageId: 'C7:NEW', assignedById: 6 })).toBe(true);
    expect(canRead(m, { entityTypeId: 1046, categoryId: 25 })).toBe(true);
  });
  it('a manager in two teams does not get their own pipelines twice as read-only', () => {
    const m = P(['cc', 'd2kr'], 'manager');
    expect(peekScopes(m).some((s) => s.entityTypeId === 2 && [1, 9].includes(s.categoryId))).toBe(false);
  });
  it('queue teams are not limited to their own records', () => {
    expect(canEdit(P(['acc_kr'], 'accountant'), { entityTypeId: 2, categoryId: 9, stageId: 'C9:PREPAYMENT_INVOICE', assignedById: 99 })).toBe(true);
  });
  it('accountants edit only at their payment stages', () => {
    const p = P(['acc_kr'], 'accountant');
    expect(canEdit(p, { entityTypeId: 2, categoryId: 9, stageId: 'C9:PREPAYMENT_INVOICE' })).toBe(true);
    expect(canEdit(p, { entityTypeId: 2, categoryId: 9, stageId: 'C9:EXECUTING' })).toBe(false);
    expect(canRead(p, { entityTypeId: 2, categoryId: 9 })).toBe(true);
  });
  it('season records: everyone reads, managers edit', () => {
    expect(canEdit(P(['d4mn']), { entityTypeId: 1056, categoryId: 57, stageId: 'DT1056_57:NEW' })).toBe(false);
    expect(canEdit(P(['d4mn'], 'manager'), { entityTypeId: 1056, categoryId: 57, stageId: 'DT1056_57:NEW' })).toBe(true);
  });
  it('passport numbers are identity data, however "пасспорт" is spelled', () => {
    expect(sensitiveGroup('UF_CRM_1779882735', 'Гадаад пасспортын дугаар', 'string')).toBe('identity');
    expect(sensitiveGroup('UF_X', 'Гадаад пасспортын дугаар', 'string')).toBe('identity');
    expect(sensitiveGroup('UF_Y', 'Гадаад паспортын дугаар', 'string')).toBe('identity');
  });
  it('sensitive groups follow the team', () => {
    expect(sensitiveGroupsFor(P(['acc_mn'], 'accountant'))).toEqual(['financial']);
    expect(sensitiveGroupsFor(P(['kt']))).toEqual(['identity']);
    expect(sensitiveGroup('UF_CRM_1792212830688')).toBe('immigration');
    expect(sensitiveGroup('UF_X', 'Паспортын дугаар', 'string')).toBe('identity');
    expect(sensitiveGroup('UF_Y', 'Гадаад пасспорт /Эцэг, эх/', 'boolean')).toBeNull();
  });
  it('training workspace access includes surgalt staff (teachers), surgalt managers, and admins', () => {
    expect(appAccess(P(['surgalt'], 'staff')).training).toBe(true);
    expect(appAccess(P(['surgalt'], 'staff')).menu).toBe(false);
    expect(appAccess(P(['d2mn', 'surgalt'], 'staff')).training).toBe(true);
    expect(appAccess(P(['surgalt'], 'manager')).training).toBe(true);
    expect(appAccess(P([], 'admin')).training).toBe(true);
    expect(appAccess(P(['d2mn'], 'manager')).training).toBe(false);
    expect(appAccess(P(['d2mn'], 'staff')).training).toBe(false);
    expect(appAccess(P(['acc_mn'], 'accountant')).training).toBe(false);
  });
});

import { isOtherOption, otherNamesMissing, otherNameFor } from '../shared/fieldmeta';
describe('"Бусад" schools', () => {
  it('recognises the other-school option, not schools that merely contain the word', () => {
    expect(isOtherOption('Бусад / Сургуулийн нэр бичих/')).toBe(true);
    expect(isOtherOption('БУСАД СУРГУУЛЬ')).toBe(true);
    expect(isOtherOption('Korea University')).toBe(false);
    expect(isOtherOption(undefined)).toBe(false);
  });
  it('asks for the name only while the school is "Бусад"', () => {
    const other = (_c: string, v: unknown) => v === '217';
    expect(otherNamesMissing(2, { UF_CRM_1785406192: '217' }, other)).toEqual(['UF_CRM_1795444427']);
    expect(otherNamesMissing(2, { UF_CRM_1785406192: '217', UF_CRM_1795444427: 'Sogang' }, other)).toEqual([]);
    expect(otherNamesMissing(2, { UF_CRM_1785406192: '151' }, other)).toEqual([]);
    expect(otherNamesMissing(2, { UF_CRM_1785639714: '217' }, other)).toEqual(['UF_CRM_1795444477']);
    expect(otherNamesMissing(1050, { UF_CRM_13_1786430340: '217' }, other)).toEqual(['UF_CRM_13_1795444548']);
    expect(otherNameFor('UF_CRM_9_1787655637')).toBe('UF_CRM_9_1795444592');
  });
});

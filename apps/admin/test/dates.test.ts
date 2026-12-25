import { describe, it, expect } from 'vitest';
import { collectDates, dateFields, dateColumns, bucketOf, isUrgent, todayIn, DATE_FIELDS, type DateField, type DatedRow } from '../shared/dates';
import { SNAPSHOT } from '../shared/snapshot';
import type { Portal } from '../shared/portal';

const row = (et: number, stageId: string, values: Record<string, unknown>, contact?: Record<string, unknown>): DatedRow & { id: number } => ({
  key: `${et}:${Math.random()}`, id: 1, entityTypeId: et, categoryId: Number(stageId.split('_')[1]?.split(':')[0] || 0), stageId, values,
  contact: contact ? { values: contact } : null,
});
const TODAY = '2026-12-05';

describe('dates staff act on (shared/dates.ts)', () => {
  it('every listed field is a date field in the portal snapshot', () => {
    for (const f of DATE_FIELDS) {
      const def = SNAPSHOT.fields[String(f.et)]?.[f.code];
      expect(def, `${f.et} ${f.code}`).toBeTruthy();
      expect(['date', 'datetime']).toContain(def!.type);
    }
    expect(dateFields(SNAPSHOT).length).toBeGreaterThanOrEqual(DATE_FIELDS.length);
  });

  it('shows upcoming dates soonest first, with the time of day', () => {
    const r = row(1042, 'DT1042_19:CLIENT', { UF_CRM_9_1789392244584: '2026-12-07T14:00:00+08:00', UF_CRM_9_1789396642927: '2026-12-06T00:00:00+08:00' });
    const out = collectDates([r], DATE_FIELDS, TODAY);
    expect(out.map((x) => [x.field.code, x.days, x.time])).toEqual([
      ['UF_CRM_9_1789396642927', 1, undefined],
      ['UF_CRM_9_1789392244584', 2, '14:00'],
    ]);
  });

  it('keeps a passed deadline as late, but drops a passed interview', () => {
    const r = row(1042, 'DT1042_19:CLIENT', { UF_CRM_9_1789392244584: '2026-12-01T10:00:00+08:00', UF_CRM_9_1789396642927: '2026-12-02' });
    const out = collectDates([r], DATE_FIELDS, TODAY);
    expect(out).toHaveLength(1);
    expect(out[0]).toMatchObject({ days: -3, late: true });
    expect(bucketOf(out[0].days)).toBe('late');
    expect(isUrgent(out[0])).toBe(true);
  });

  it('ignores a deadline once the student is past that step', () => {
    // Tuition deadline passed, but the student is already registering for the dorm (after paying)
    const r = row(1042, 'DT1042_19:UC_0CK6X6', { UF_CRM_9_1789396642927: '2026-12-02' });
    expect(collectDates([r], DATE_FIELDS, TODAY)).toHaveLength(0);
    // A flight date once the student is in Korea is history
    const k = row(1042, 'DT1042_43:NEW', { UF_CRM_9_1788082672: '2026-12-08T09:00:00+08:00' });
    expect(collectDates([k], DATE_FIELDS, TODAY)).toHaveLength(0);
  });

  it('stays inside the window', () => {
    const r = row(1046, 'DT1046_25:CLIENT', { UF_CRM_11_INTERVIEW_AT: '2026-12-30T10:00:00+08:00' });
    expect(collectDates([r], DATE_FIELDS, TODAY)).toHaveLength(0);
    expect(collectDates([r], DATE_FIELDS, TODAY, { ahead: 30 })).toHaveLength(1);
  });

  it('finds expiring-document fields by name once they exist, and counts a bank statement 20 days from issue', () => {
    const portal: Portal = JSON.parse(JSON.stringify(SNAPSHOT));
    portal.fields['3'].UF_CRM_PASSPORT_EXP = { label: 'Паспортын хүчинтэй хугацаа', type: 'date', multiple: false, mandatory: false };
    portal.fields['1042'].UF_CRM_9_BANK_DATE = { label: 'Дансны хуулгын огноо', type: 'date', multiple: false, mandatory: false };
    const fields = dateFields(portal);
    const exp = fields.filter((f) => f.kind === 'expiry');
    expect(exp.map((f) => [f.et, f.code, f.validDays])).toEqual([[3, 'UF_CRM_PASSPORT_EXP', undefined], [1042, 'UF_CRM_9_BANK_DATE', 20]]);
    expect(dateFields(portal, 45).find((f) => f.code === 'UF_CRM_9_BANK_DATE')?.validDays).toBe(45);
    expect(dateColumns(fields).contactColumns).toEqual(['UF_CRM_PASSPORT_EXP']);
    const r = row(1042, 'DT1042_21:NEW', { UF_CRM_9_BANK_DATE: '2026-11-18' }, { UF_CRM_PASSPORT_EXP: '2026-12-10' });
    const out = collectDates([r], fields, TODAY);
    expect(out.map((x) => [x.field.code, x.date, x.days, isUrgent(x)])).toEqual([
      ['UF_CRM_9_BANK_DATE', '2026-12-08', 3, true],
      ['UF_CRM_PASSPORT_EXP', '2026-12-10', 5, false],
    ]);
  });

  it('knows today in each office', () => {
    const now = new Date('2026-12-05T16:30:00Z');
    expect(todayIn('Asia/Ulaanbaatar', now)).toBe('2026-12-06');
    expect(todayIn('Asia/Seoul', now)).toBe('2026-12-06');
    expect(todayIn('UTC', now)).toBe('2026-12-05');
  });

  it('a field list entry is well formed', () => {
    const f: DateField = DATE_FIELDS[0];
    expect(f.openAt?.length).toBeGreaterThan(0);
  });
});

import { countBySteps, stepOf } from '../shared/journey';
import { TEAMS } from '../shared/teams';

describe('one journey for the director (shared/journey.ts)', () => {
  it('every student pipeline of a consultant team has a step', () => {
    for (const t of TEAMS.filter((x) => x.workspace === 'consultant')) {
      for (const s of t.scopes) if (s.entityTypeId !== 1062 && s.entityTypeId !== 1080 && !['1042:47', '1046:37'].includes(`${s.entityTypeId}:${s.categoryId}`)) expect(stepOf(s), `${t.id} ${s.entityTypeId}:${s.categoryId}`).not.toBeNull();
    }
  });
  it('counts a student once, at the furthest step', () => {
    const rows = [
      { k: 'a', entityTypeId: 2, categoryId: 7 }, { k: 'a', entityTypeId: 1046, categoryId: 25 }, { k: 'a', entityTypeId: 1046, categoryId: 25 },
      { k: 'b', entityTypeId: 1042, categoryId: 19 }, { k: 'b', entityTypeId: 1042, categoryId: 21 },
      { k: 'c', entityTypeId: 2, categoryId: 5 },
      { k: 'd', entityTypeId: 1062, categoryId: 59 },
    ];
    expect(countBySteps(rows, (r) => r.k)).toEqual({ consult: 1, school: 1, visa: 1, going: 0, korea: 0, training: 0 });
  });
});

import { describe, expect, it } from 'vitest';
import portalJson from '../shared/portal.generated.json';
import { amountQuestion, contractNumber, optionAmount, payFacts } from '../web/payQueue';
import type { Portal } from '../shared/portal';
import type { Row } from '../web/lib';

const portal = portalJson as unknown as Portal;
const row = (et: number, cat: number, over: Partial<Row> = {}): Row =>
  ({ key: 'x', entityTypeId: et, id: 1, title: '', stageId: '', categoryId: cat, assignedById: 1, updatedTime: '', contactId: null, values: {}, canEdit: true, ...over });

describe("the accountants' list", () => {
  it('names the currency when the record has none', () => {
    expect(payFacts(portal, row(2, 9, { opportunity: 770000 }))).toMatchObject({ amount: 770000, currency: 'KRW' });
    expect(payFacts(portal, row(2, 5, { opportunity: 550000 }))).toMatchObject({ amount: 550000, currency: 'MNT' });
    expect(payFacts(portal, row(2, 9, { opportunity: 100, currencyId: 'USD' })).currency).toBe('USD');
  });

  it('reads the agency fee from its type', () => {
    expect(payFacts(portal, row(1042, 21, { values: { UF_CRM_9_1787908663068: '1707' } }))).toMatchObject({ amount: 850000, currency: 'MNT', free: false });
    expect(payFacts(portal, row(1046, 31, { values: { UF_CRM_11_1792015589588: 2589 } }))).toMatchObject({ amount: 0, free: true });
    expect(payFacts(portal, row(1046, 31))).toMatchObject({ amount: 0, free: false });
  });

  it('knows a full discount from a missing amount', () => {
    expect(payFacts(portal, row(2, 9, { values: { UF_CRM_1795152770637: 100 } }))).toMatchObject({ free: true, discount: 100 });
    expect(payFacts(portal, row(2, 9, { values: { UF_CRM_1795152770637: 50 } })).free).toBe(false);
  });

  it('finds the amount at the end of every agency fee type', () => {
    for (const [et, code] of [['1042', 'UF_CRM_9_1787908663068'], ['1046', 'UF_CRM_11_1792015589588']]) {
      for (const o of portal.fields[et][code].items!) expect(optionAmount(o.value), o.value).not.toBeNull();
    }
    expect(optionAmount('Төлбөртэй')).toBeNull();
  });

  it("numbers a contract as the app's transfer note does", () => {
    expect(contractNumber(row(2, 3, { id: 1020, createdTime: '2026-12-01T10:00:00' }))).toBe('2026/1020');
    expect(contractNumber(row(2, 3, { id: 90_000_012, createdTime: '2026-12-01T10:00:00' }))).toBe('');
    expect(contractNumber(row(2, 9, { contractCode: 'D2KR2709-000001' }))).toBe('D2KR2709-000001');
    expect(contractNumber(row(1042, 21, { createdTime: '2026-12-01T10:00:00' }))).toBe('');
  });

  it('asks for what is missing', () => {
    expect(amountQuestion(row(2, 5))).toBe('OPPORTUNITY');
    expect(amountQuestion(row(1042, 21))).toBe('UF_CRM_9_1787908663068');
    expect(amountQuestion(row(1080, 71))).toBeNull();
  });
});

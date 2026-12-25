import { expect, it } from 'vitest';
import { cashByMethod, cfoBranches, cfoRows, cfoTotals } from '../web/cfo';
import type { Payment, FinMe } from '../web/finance';
import type { QPayList } from '@eduline/api';

const december = ['2026-12-01', '2026-12-31'] as const;
const fee: Payment = {
  id: 42, branch: 'mn', direction: 'in', kind: 'fee', currency: 'MNT', amount: 385000,
  paidOn: '2026-12-01', method: 'bank', reference: 'DEP-42', description: 'Registration',
  bitrixDealId: null, budgetRequestId: null, payrollRunId: null, note: '', createdBy: null,
  createdAt: '2026-12-02T01:00:00Z', voidedAt: null, voidReason: '',
};
const invoice: QPayList['invoices'][number] = {
  id: '1', currency: 'MNT', amount: 385000, email: 'student@example.com', reference: 'INV-1',
  description: 'Registration', createdAt: '2026-11-30T15:30:00Z', paidAt: null, paymentId: null,
};
it('counts a prior-month invoice once on its booking date and uses the actual method', () => {
  const paid = { ...invoice, paidAt: fee.createdAt, ledgerId: 42 };
  const rows = cfoRows(...december, ['mn'], [fee], [paid]);
  expect(rows).toHaveLength(1);
  expect(rows[0]).toMatchObject({ method: 'bank', email: invoice.email, invoice: invoice.reference, date: fee.paidOn });
  expect(cfoRows('2026-11-01', '2026-11-30', ['mn'], [fee], [paid])).toEqual([]);
});
it('uses branch-local issue dates for unpaid invoices, including the Seoul month boundary', () => {
  const kr = { ...invoice, currency: 'KRW' as const };
  expect(cfoRows(...december, ['kr','mn'], [], [invoice, kr]).map(r => r.branch)).toEqual(['kr']);
  expect(cfoRows(...december, ['mn'], [], [kr])).toEqual([]);
  expect(cfoRows('2026-11-01', '2026-11-30', ['mn'], [], [invoice])[0].date).toBe('2026-11-30');
});
it('excludes voids, unrelated spending, other branches and other months', () => {
  expect(cfoRows(...december, ['mn'], [
    { ...fee, voidedAt: fee.createdAt }, { ...fee, kind: 'budget' }, { ...fee, branch: 'kr' },
    { ...fee, paidOn: '2027-01-01' },
  ], [{ ...invoice, createdAt: fee.createdAt, voided: true }])).toEqual([]);
});
it('keeps manual fees, refunds and open amounts separate by branch and currency', () => {
  const rows = cfoRows(...december, ['mn','kr'], [fee,
    { ...fee, id: 43, direction: 'out', kind: 'refund', amount: 5000 },
    { ...fee, id: 44, currency: 'USD', amount: 12.75 },
  ], [{ ...invoice, currency: 'KRW', amount: 300000 }]);
  expect(cfoTotals(rows)).toEqual([
    { branch: 'mn', currency: 'MNT', paid: 385000, refund: 5000, open: 0 },
    { branch: 'mn', currency: 'USD', paid: 12.75, refund: 0, open: 0 },
    { branch: 'kr', currency: 'KRW', paid: 0, refund: 0, open: 300000 },
  ]);
});
it('does not grant a payroll approver access to student invoice details', () => {
  const me: Pick<FinMe, 'branches' | 'access'> = { branches: ['mn','kr'], access: {
    accountId: 'staff', name: 'Staff', teams: [], branch: 'mn', admin: false, director: false,
    manager: false, readOnly: true, accountant: [], budgetApprover: [], payrollApprover: ['mn'],
  } };
  expect(cfoBranches(me)).toEqual([]);
  me.access.accountant = ['kr'];
  expect(cfoBranches(me)).toEqual(['kr']);
  me.access.director = true;
  expect(cfoBranches(me)).toEqual(['mn','kr']);
});
it('adds fractional amounts in cents', () => {
  const rows = cfoRows(...december, ['mn'], [{ ...fee, amount: 0.1 }, { ...fee, id: 43, amount: 0.2 }], []);
  expect(cfoTotals(rows)[0].paid).toBe(0.3);
});
it('uses inclusive custom dates for booked fees and branch-local unpaid invoices', () => {
  const rows = cfoRows('2026-12-01', '2026-12-02', ['mn'], [fee, { ...fee, paidOn: '2026-12-03' }], [
    { ...invoice, createdAt: '2026-12-02T15:59:59Z' },
    { ...invoice, createdAt: '2026-12-02T16:00:00Z' },
  ]);
  expect(rows.map(r => r.date)).toEqual(['2026-12-02', '2026-12-01']);
});
it('counts all cash categories in method totals without including voided items or combining currencies', () => {
  expect(cashByMethod([fee, { ...fee, amount: 2000, direction: 'out', kind: 'budget' },
    { ...fee, voidedAt: fee.createdAt }, { ...fee, currency: 'KRW', amount: 10000 }])).toEqual([
    { currency: 'MNT', in: 385000, out: 2000, net: 383000 },
    { currency: 'KRW', in: 10000, out: 0, net: 10000 },
  ]);
});

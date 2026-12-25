import type { QPayList } from '@eduline/api';
import { branchToday, type Branch, type Currency, type FinMe, type Payment } from './finance';

export function cfoBranches(me: Pick<FinMe, 'branches' | 'access'>) {
  const a = me.access;
  return me.branches.filter(b => a.admin || a.director || a.accountant.includes(b));
}

export type CfoRow = {
  branch: Branch;
  currency: Currency;
  status: 'paid' | 'open' | 'refund';
  date: string;
  amount: number;
  email: string;
  deal?: number;
  description: string;
  invoice: string;
  method: Payment['method'];
  reference: string;
  ledger?: number;
};

// Cash is authoritative for completed transactions. An invoice only adds identity
// to that entry. Open balances are a snapshot of the selected issue period.
export function cfoRows(from: string, to: string, branches: Branch[], payments: Payment[], invoices: QPayList['invoices']) {
  const rows: CfoRow[] = [];
  const linked = new Map<number, QPayList['invoices'][number]>();
  for (const i of invoices) {
    const branch = i.currency === 'KRW' ? 'kr' : 'mn';
    if (!branches.includes(branch) || i.voided) continue;
    if (i.ledgerId != null) linked.set(i.ledgerId, i);
    if (i.paidAt || i.ledgerId != null) continue;
    const date = branchToday(branch, new Date(i.createdAt));
    if (date < from || date > to) continue;
    rows.push({ branch, currency: i.currency, status: 'open', date, amount: i.amount,
      email: i.email || '', deal: i.dealId, description: i.description, invoice: i.reference,
      method: '', reference: '' });
  }
  for (const p of payments) {
    if (p.voidedAt || !branches.includes(p.branch) || p.paidOn < from || p.paidOn > to) continue;
    const refund = p.kind === 'refund' && p.direction === 'out';
    if (!refund && !(p.kind === 'fee' && p.direction === 'in')) continue;
    const invoice = linked.get(p.id);
    rows.push({ branch: p.branch, currency: p.currency, status: refund ? 'refund' : 'paid',
      date: p.paidOn, amount: p.amount, email: invoice?.email || '', deal: p.bitrixDealId ?? invoice?.dealId,
      description: p.description, invoice: p.invoiceRef || invoice?.reference || '',
      method: p.method, reference: p.reference, ledger: p.id });
  }
  return rows.sort((a, b) => b.date.localeCompare(a.date));
}

export function cfoTotals(rows: CfoRow[]) {
  const totals = new Map<string, { branch: Branch; currency: Currency; paid: number; refund: number; open: number }>();
  for (const { branch, currency, status, amount } of rows) {
    const key = branch + currency;
    const group = totals.get(key) ?? { branch, currency, paid: 0, refund: 0, open: 0 };
    group[status] += Math.round(amount * 100);
    totals.set(key, group);
  }
  return [...totals.values()].map(g => ({
    ...g, paid: g.paid / 100, refund: g.refund / 100, open: g.open / 100,
  })).sort((a, b) => b.branch.localeCompare(a.branch) || a.currency.localeCompare(b.currency));
}

// Recalculate the cash summary for the method-filtered rows, including all cash categories.
export function cashByMethod(rows: Payment[]) {
  const byCurrency = new Map<Currency, { currency: Currency; in: number; out: number }>();
  for (const p of rows) {
    if (p.voidedAt) continue;
    const total = byCurrency.get(p.currency) ?? { currency: p.currency, in: 0, out: 0 };
    total[p.direction] += Math.round(p.amount * 100);
    byCurrency.set(p.currency, total);
  }
  return [...byCurrency.values()].map(t => ({
    currency: t.currency, in: t.in / 100, out: t.out / 100, net: (t.in - t.out) / 100,
  }));
}

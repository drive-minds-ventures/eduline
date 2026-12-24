// The accounting side of the dashboard (Санхүү): types of the Go API's /admin/v1/finance answers, the hooks that
// read them, and the Excel files the reports page writes. Everything here is our own Postgres, not Bitrix24.
import { useQuery } from '@tanstack/react-query';
import { api, qs } from './api';
import { buildXlsx, download } from './xlsx';
import { todayIn } from '../shared/dates';

import type {
  FinAccess, FinBonusPart, FinBonusPlan, FinBranch, FinBudgetRequest, FinContract, FinCurrency, FinDeduction, FinEmployee, FinInbox,
  FinLedgerRow, FinMe as FinMeApi, FinPartResult, FinPayLine, FinPayRule, FinPlanVersion, FinReportRow, FinReversalLine, FinRuleVersion,
  FinRun, FinRunAnswer, FinSettings as FinSettingsApi, FinSummary, FinTier, FinTierLine, FinTimesheet, FinTotal,
  FinPayment, FinPaymentTotal, FinPayMethod, FinMonthClose,
} from '@eduline/api';

// The shapes come from the API contract (backend/api/openapi.yaml → @eduline/api); these are the dashboard's names for them.
export type Branch = FinBranch;
export type Currency = FinCurrency;
export type { FinAccess };
export type FinMe = FinMeApi;
export type Inbox = FinInbox;
export type BudgetRequest = FinBudgetRequest;
export type BudgetStatus = FinBudgetRequest['status'];
export type BudgetAction = FinBudgetRequest['can'][number];
export type Tier = FinTier;
export type BonusPart = FinBonusPart;
export type BonusPlan = FinBonusPlan;
export type Deduction = FinDeduction;
export type PayRule = FinPayRule;
export type RuleVersion = FinRuleVersion;
export type PlanVersion = FinPlanVersion;
export type Employee = FinEmployee;
export type Timesheet = FinTimesheet;
export const EMPTY_SHEET: Timesheet = { regularHours: 0, overtimeHours: 0, lateMinutes: 0, lateCount: 0, absentDays: 0, otherAdditions: 0, otherDeductions: 0, note: '' };
export type TierLine = FinTierLine;
export type PartResult = FinPartResult;
export type ReversalLine = FinReversalLine;
export type PayLine = FinPayLine;
export type Total = FinTotal;
export type RunStatus = FinRun['status'];
export type Run = FinRun;
export type RunAnswer = FinRunAnswer;
export type ContractRow = FinContract;
export type LedgerRow = FinLedgerRow;
export type Payment = FinPayment;
export type PaymentTotal = FinPaymentTotal;
export type MonthClose = FinMonthClose;
export type PayMethod = FinPayMethod;
export const PAY_METHODS: readonly PayMethod[] = ['', 'bank', 'cash', 'card', 'qpay', 'other'];
export type ReportRow = FinReportRow;
export type Summary = FinSummary;
export type FinSettings = FinSettingsApi;

export interface Person { id: string; name: string; email: string; teams: string[]; role: string; bitrixUserId: number | null }

export const F = '/api/finance';

export const useFinMe = () => useQuery({ queryKey: ['fin', 'me'], queryFn: () => api.get<FinMe>(`${F}/me`), staleTime: 60_000, retry: false });
export const useInbox = (enabled = true) => useQuery({ queryKey: ['fin', 'inbox'], queryFn: () => api.get<Inbox>(`${F}/inbox`), enabled, refetchInterval: 120_000 });
export const useEmployees = (branch?: Branch, month?: string) => useQuery({
  queryKey: ['fin', 'employees', branch, month],
  queryFn: () => api.get<{ employees: Employee[] }>(`${F}/employees?${qs({ branch, month })}`).then((r) => r.employees),
});
export const usePeople = (enabled = true) => useQuery({
  queryKey: ['fin', 'people'], enabled, staleTime: 300_000,
  queryFn: () => api.get<{ people: Person[] }>(`${F}/people`).then((r) => r.people),
});

/* ───────────── Months and money ───────────── */

export const monthOf = (d = new Date()) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
export const addMonths = (m: string, n: number) => {
  const [y, mo] = m.split('-').map(Number);
  return monthOf(new Date(y, mo - 1 + n, 1));
};
export const monthStart = (m: string) => `${m}-01`;
export const monthEnd = (m: string) => {
  const [y, mo] = m.split('-').map(Number);
  return `${m}-${String(new Date(y, mo, 0).getDate()).padStart(2, '0')}`;
};
export const SYMBOL: Record<string, string> = { MNT: '₮', KRW: '₩', USD: '$' };
export const fmt = (n: number, cur?: string) => `${Math.round(n).toLocaleString('en-US')}${cur ? ` ${SYMBOL[cur] || cur}` : ''}`;
export const branchCurrency = (b: Branch): Currency => (b === 'kr' ? 'KRW' : 'MNT');
/** A number pasted from Excel, as people here write it: «8,5» and «8.5» are eight and a half, «1,234», «1 234» and
 *  «1,234.5» are thousands. A single comma before exactly three digits is a thousands separator. Not a number: 0. */
export function pastedNumber(cell: string | undefined): number {
  const s = (cell ?? '').replace(/[^\d.,]/g, '').replace(/[.,]+$/, '');
  const last = Math.max(s.lastIndexOf(','), s.lastIndexOf('.'));
  if (last < 0) return Number(s) || 0;
  const mark = s[last];
  const other = mark === ',' ? '.' : ',';
  const repeated = s.indexOf(mark) !== last;
  const thousands = repeated || (mark === ',' && !s.includes(other) && /^[1-9]\d{0,2},\d{3}$/.test(s));
  if (thousands) return Number(s.replace(/[.,]/g, '')) || 0;
  return Number(`${s.slice(0, last).replace(/[.,]/g, '')}.${s.slice(last + 1)}`) || 0;
}

/** Today in the branch's own time (YYYY-MM-DD): before 8 or 9 in the morning the UTC date is still yesterday there. */
export const branchToday = (b: Branch, at = new Date()) => todayIn(b === 'kr' ? 'Asia/Seoul' : 'Asia/Ulaanbaatar', at);

/* ───────────── Ready-made plans (the form starts from one of these) ───────────── */

const pct = (n: number | null) => n;
export const PLAN_PRESETS: Record<'consultant' | 'marketing' | 'simple', (cur: Currency, teams: string[]) => BonusPlan> = {
  // Seoul's example: 50k up to 80% of the quota, 70k from 80 to 100%, 100k above.
  consultant: (currency) => ({ currency, parts: [{ id: 'own', label: '', basis: 'own', teams: [], quota: 10, mode: 'marginal',
    tiers: [{ upToPct: pct(80), amount: currency === 'KRW' ? 50_000 : 50_000 }, { upToPct: pct(100), amount: 70_000 }, { upToPct: null, amount: 100_000 }] }] }),
  // One part per team the marketer works for.
  marketing: (currency, teams) => ({ currency, parts: (teams.length ? teams : ['d2mn']).map((t) => ({ id: t, label: '', basis: 'teams' as const, teams: [t], quota: 20, mode: 'marginal' as const,
    tiers: [{ upToPct: pct(100), amount: 10_000 }, { upToPct: null, amount: 20_000 }] })) }),
  // 50k each until the quota, 100k each after.
  simple: (currency) => ({ currency, parts: [{ id: 'own', label: '', basis: 'own', teams: [], quota: 10, mode: 'marginal',
    tiers: [{ upToPct: pct(100), amount: 50_000 }, { upToPct: null, amount: 100_000 }] }] }),
};

/** Mongolia's НДШ and ХХОАТ for a month: 11.5% of gross up to ten minimum wages, then 10% of what is left. From 2027 the
 *  minimum wage is 1,000,000₮ (792,000₮ before) and the first 792,000₮ a month isn't taxed. Only a starting point:
 *  the accountant checks them and saves the rule. */
export const mnDeductions = (month: string): Deduction[] => [
  { name: 'НДШ', pct: 11.5, base: 'gross', cap: month >= '2027-01' ? 1_150_000 : 910_800, free: 0 },
  { name: 'ХХОАТ', pct: 10, base: 'remaining', cap: 0, free: month >= '2027-01' ? 792_000 : 0 },
];

export const blankRule = (currency: Currency, month = monthOf()): PayRule => ({
  currency, hourlyWage: 0, monthlyBase: 0, overtimeMultiplier: 1.5, latePerMinute: 0, latePerTime: 0, absencePerDay: 0,
  // Seoul's are set by the accountant.
  deductions: currency === 'MNT' ? mnDeductions(month) : [],
});

/** Students per tier at a given count, for the plan editor's live example. */
export function tierExample(part: BonusPart, count: number) {
  const tierOf = (n: number) => {
    if (part.quota <= 0) return 0;
    const p = (n * 100) / part.quota;
    const i = part.tiers.findIndex((t) => t.upToPct === null || p <= t.upToPct + 1e-9);
    return i < 0 ? part.tiers.length - 1 : i;
  };
  const per = part.tiers.map(() => 0);
  if (part.mode === 'flat') { if (count > 0) per[tierOf(count)] = count; } else for (let n = 1; n <= count; n++) per[tierOf(n)]++;
  return { per, total: per.reduce((s, k, i) => s + k * part.tiers[i].amount, 0) };
}

/* ───────────── Excel ───────────── */

export function saveXlsx(file: string, title: string, subtitle: string, table: (string | number)[][]) {
  const numeric = table[0].map((_, i) => table.slice(1).every((r) => typeof r[i] === 'number' || r[i] === ''));
  const data = buildXlsx({ title, table: table.map((r) => r.map((v) => (typeof v === 'number' ? String(v) : v ?? ''))), numeric }, subtitle);
  download(file.endsWith('.xlsx') ? file : `${file}.xlsx`, data, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
}

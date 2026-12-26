// The KT section of the dashboard (the KT agent's workspace): types of the Go API's /admin/v1/kt answers, the hooks
// that read them, and small helpers for won, Seoul days and Ulaanbaatar visit times. Everything here is our own
// Postgres; Bitrix24 is written to by the server, never from the browser.
//
// The paths are the Go API's own (/admin/v1/kt/...), which goPath() passes through unchanged.
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { api, qs } from './api';
import { todayIn } from '../shared/dates';
import type { StaffChatMessage } from '@eduline/api';
import type {
  KtBill, KtConversation, KtDeal, KtImport, KtMe, KtOffer, KtPayTo, KtPayToChange, KtPlan, KtQueueRow, KtSettings,
} from '@eduline/api';

export type {
  KtBill, KtConversation, KtDeal, KtDealRef, KtImport, KtMe, KtOffer, KtPayTo, KtPayToChange, KtPlan, KtPlanInput, KtPlanSnapshot, KtQueueRow,
  KtReview, KtRow, KtSettings, KtColumnMap, KtBillChange, KtBackfillResult,
} from '@eduline/api';

export const K = '/admin/v1/kt';

export type QueueTab = 'requested' | 'visit_booked' | 'signed' | 'sim_handed' | 'cancelled' | 'ending_soon';
export const QUEUE_TABS: readonly QueueTab[] = ['requested', 'visit_booked', 'signed', 'sim_handed', 'ending_soon', 'cancelled'];
export type DealStatus = KtDeal['status'];
export type PlanKind = KtPlan['kind'];
export const PLAN_KINDS: readonly PlanKind[] = ['sim', 'esim', 'rental', 'purchase'];
export type BillState = KtBill['state'];

export interface PayToAnswer {
  current: KtPayTo | null;
  changedAt: string | null;
  pending: KtPayToChange | null;
  history: KtPayToChange[];
  admins: number;
  canRequest: boolean;
  canCancel: boolean;
  canApprove: boolean;
}
export interface CommissionItem {
  dealId: string; student: string; koreanNumber: string | null; plan: string | null; status: string; signedOn: string;
  amount: number | null; currency: 'KRW' | 'MNT' | 'USD' | null;
}
export interface CommissionReport {
  from: string; to: string; items: CommissionItem[]; totals: { currency: string; amount: number; deals: number }[]; missing: number;
}
export interface BillsAnswer { items: KtBill[]; totals: Record<string, number> }

/* ───────────── Reads ───────────── */

export const useKtMe = (enabled = true) => useQuery({
  // Staff outside KT get 403: no retries and no polling then, so the menu stays quiet.
  queryKey: ['kt', 'me'], enabled, staleTime: 60_000, retry: false, refetchOnWindowFocus: (q) => !q.state.error,
  refetchInterval: (q) => (q.state.error ? false : 120_000),
  queryFn: () => api.get<KtMe>(`${K}/me`),
});
export const useKtQueue = (tab: QueueTab, q: string) => useQuery({
  queryKey: ['kt', 'queue', tab, q], refetchInterval: 60_000,
  queryFn: () => api.get<{ counts: Record<string, number>; items: KtQueueRow[] }>(`${K}/queue?${qs({ tab, q })}`),
});
export const useKtDeal = (id: string | null) => useQuery({
  queryKey: ['kt', 'deal', id], enabled: !!id,
  queryFn: () => api.get<KtDeal>(`${K}/deals/${id}`),
});
export const useKtDeals = (status: string, q: string, enabled = true) => useQuery({
  queryKey: ['kt', 'deals', status, q], enabled,
  queryFn: () => api.get<{ items: KtDeal[] }>(`${K}/deals?${qs({ status, q })}`).then((r) => r.items),
});
export const useKtPlans = (enabled = true) => useQuery({
  queryKey: ['kt', 'plans'], enabled,
  queryFn: () => api.get<{ items: KtPlan[] }>(`${K}/plans`).then((r) => r.items),
});
export const useKtOffers = () => useQuery({
  queryKey: ['kt', 'offers'],
  queryFn: () => api.get<{ items: KtOffer[] }>(`${K}/offers`).then((r) => r.items),
});
export const useKtSettings = () => useQuery({ queryKey: ['kt', 'settings'], queryFn: () => api.get<KtSettings>(`${K}/settings`) });
export const useKtPayTo = (enabled = true) => useQuery({ queryKey: ['kt', 'payto'], enabled, queryFn: () => api.get<PayToAnswer>(`${K}/pay-to`) });
export const useKtImports = (month: string) => useQuery({
  queryKey: ['kt', 'imports', month],
  queryFn: () => api.get<{ items: KtImport[] }>(`${K}/imports?${qs({ month })}`).then((r) => r.items),
});
export const useKtBills = (month: string, state: string, q: string) => useQuery({
  queryKey: ['kt', 'bills', month, state, q], refetchInterval: 60_000,
  queryFn: () => api.get<BillsAnswer>(`${K}/bills?${qs({ month, state, q })}`),
});
export const useKtCommission = (from: string, to: string, enabled = true) => useQuery({
  queryKey: ['kt', 'commission', from, to], enabled,
  queryFn: () => api.get<CommissionReport>(`${K}/commission?${qs({ from, to })}`),
});

export const useKtChats = (q: string, unanswered: boolean) => useInfiniteQuery({
  queryKey: ['kt', 'chats', q, unanswered], initialPageParam: '', refetchInterval: 30_000,
  queryFn: ({ pageParam }) => api.get<{ items: KtConversation[]; nextCursor: string | null }>(
    `${K}/chats?${qs({ q, unanswered: unanswered || undefined, cursor: pageParam, limit: 50 })}`),
  getNextPageParam: (page) => page.nextCursor || undefined,
});
export const useKtChat = (id: string, live: boolean, enabled: boolean) => useQuery({
  queryKey: ['kt', 'chat', id], enabled, refetchInterval: live ? false : 15_000,
  queryFn: () => api.get<{ conversation: KtConversation; items: StaffChatMessage[]; nextCursor: string }>(`${K}/chats/${id}/messages`),
});

/* ───────────── Days, months, money ───────────── */

/** Bills, due dates and contracts are Seoul days. */
export const seoulToday = () => todayIn('Asia/Seoul');
export const seoulMonth = () => seoulToday().slice(0, 7);
export const shiftMonth = (m: string, n: number) => {
  const [y, mo] = m.split('-').map(Number);
  const d = new Date(Date.UTC(y, mo - 1 + n, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`;
};
export const isMonth = (m: string) => /^\d{4}-(0[1-9]|1[0-2])$/.test(m);

/** Whole won, as "₩45,000". Null or undefined reads as a dash. */
export const won = (n: number | null | undefined) => (n === null || n === undefined ? '-' : `₩${Math.round(n).toLocaleString('en-US')}`);
/** A fee in its own currency; 0 is free. */
export const feeText = (n: number | null | undefined, cur: string | null | undefined, free: string) => {
  if (n === null || n === undefined) return '-';
  if (n === 0) return free;
  return cur === 'MNT' ? `${Math.round(n).toLocaleString('en-US')} ₮` : won(n);
};
export const money = (n: number, cur: string | null) => {
  const s = n.toLocaleString('en-US', { maximumFractionDigits: 2 });
  return cur === 'KRW' ? `₩${s}` : cur === 'MNT' ? `${s} ₮` : cur === 'USD' ? `$${s}` : s;
};

/** "+821012345678" reads as "010-1234-5678", as the agent and KT write it. */
export const localNumber = (n: string | null | undefined) => {
  if (!n) return '';
  const m = /^\+8210(\d{4})(\d{4})$/.exec(n);
  return m ? `010-${m[1]}-${m[2]}` : n;
};

const MN_DAYS: Record<string, string> = { Mon: 'Даваа', Tue: 'Мягмар', Wed: 'Лхагва', Thu: 'Пүрэв', Fri: 'Баасан', Sat: 'Бямба', Sun: 'Ням' };
/** A Mongolian date: "2026 оны 12-р сарын 24, Пүрэв 14:30". Browsers without Mongolian print "2026 M12 24" for mn-MN. */
export const mnDate = (iso: string, o: { timeZone?: string; year?: boolean; weekday?: boolean; time?: boolean } = {}) => {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: o.timeZone, year: 'numeric', month: 'numeric', day: 'numeric', weekday: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(iso));
  const get = (t: string) => parts.find((p) => p.type === t)?.value || '';
  const day = `${o.year ? `${get('year')} оны ` : ''}${get('month')}-р сарын ${get('day')}`;
  const rest = [o.weekday && MN_DAYS[get('weekday')], o.time && `${get('hour')}:${get('minute')}`].filter(Boolean).join(' ');
  return rest ? `${day}, ${rest}` : day;
};

/** Visits are booked in Ulaanbaatar time (UTC+8 all year, no summer time since 2017), wherever the browser is. */
const UB = 'Asia/Ulaanbaatar';
export const visitText = (iso: string | null | undefined, lang: string) => {
  if (!iso) return '';
  if (lang === 'mn') return mnDate(iso, { timeZone: UB, weekday: true, time: true });
  return new Intl.DateTimeFormat(lang === 'ko' ? 'ko-KR' : 'en-GB', {
    timeZone: UB, month: 'short', day: 'numeric', weekday: 'short', hour: '2-digit', minute: '2-digit', hour12: false,
  }).format(new Date(iso));
};
/** The value of a datetime-local input for an instant, in Ulaanbaatar time. */
export const toUbInput = (iso: string | null | undefined) => {
  if (!iso) return '';
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: UB, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
  }).formatToParts(new Date(iso));
  const get = (t: string) => parts.find((p) => p.type === t)?.value || '';
  return `${get('year')}-${get('month')}-${get('day')}T${get('hour') === '24' ? '00' : get('hour')}:${get('minute')}`;
};
/** The day of an instant in Ulaanbaatar (flights are booked from there). */
export const ubDay = (iso: string | null | undefined) => {
  if (!iso) return '';
  return new Intl.DateTimeFormat('en-CA', { timeZone: UB, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(iso));
};
/** A datetime-local value read as Ulaanbaatar time. */
export const fromUbInput = (v: string) => (v ? `${v}:00+08:00` : '');

/** A day or an instant as a short local date (YYYY-MM-DD stays as it is: it is already a Seoul day). */
export const dayText = (s: string | null | undefined) => (s ? s.slice(0, 10) : '-');
export const whenText = (iso: string | null | undefined, lang: string) => {
  if (!iso) return '-';
  if (lang === 'mn') return mnDate(iso, { year: true, time: true });
  return new Intl.DateTimeFormat(lang === 'ko' ? 'ko-KR' : 'en-GB', {
    dateStyle: 'medium', timeStyle: 'short',
  }).format(new Date(iso));
};
/** The day of an instant, in words. */
export const dayInWords = (iso: string, lang: string) => (lang === 'mn' ? mnDate(iso, { year: true })
  : new Intl.DateTimeFormat(lang === 'ko' ? 'ko-KR' : 'en-GB', { dateStyle: 'medium' }).format(new Date(iso)));
/** Whole days from an instant until now. */
export const daysSinceIso = (iso: string) => Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
/** Whole days from today (Seoul) until a day; negative when it has passed. */
export const daysUntil = (day: string | null | undefined) => {
  if (!day) return null;
  const t = Date.parse(`${seoulToday()}T00:00:00Z`);
  const d = Date.parse(`${day.slice(0, 10)}T00:00:00Z`);
  return Number.isNaN(d) ? null : Math.round((d - t) / 86_400_000);
};

/** The plan's name as the student chose it, else today's. */
export const planOf = (d: Pick<KtDeal, 'planSnapshot'>, plans?: KtPlan[], planId?: string | null) =>
  d.planSnapshot?.nameMn || plans?.find((p) => p.id === planId)?.nameMn || '';

import type { KtBill, KtPlan, KtPlanSnapshot, KtRequestInfo, KtStudentDeal, KtStudentHome } from '@eduline/api';
import { getDocumentAsync, type DocumentPickerAsset } from 'expo-document-picker';
import * as WebBrowser from 'expo-web-browser';
import { CardSim, QrCode, ShoppingCart, Smartphone, type LucideIcon } from 'lucide-react-native';
import { Linking, Platform, Share } from 'react-native';

import { api, ApiError } from '@/lib/api';
import { useGet } from '@/lib/useGet';
import { palette } from '@/theme';
import { metaFor } from '@/lib/known';

/**
 * The student's KT screen (/v1/kt): plans before a request, a four-step tracker while it is open, then their
 * number and this month's bill. The server decides what the student may see and do; this file only words it.
 */

export type KtPlanKind = KtPlan['kind'];
export type KtDealStatus = KtStudentDeal['status'];

export const ktKind: Record<KtPlanKind, { icon: LucideIcon; bg: string; fg: string; label: string }> = {
  sim: { icon: CardSim, bg: palette.greenSoft, fg: palette.greenText, label: 'SIM карт' },
  esim: { icon: QrCode, bg: palette.purpleSoft, fg: palette.purple, label: 'eSIM' },
  rental: { icon: Smartphone, bg: palette.blueSoft, fg: palette.navy, label: 'Утас түрээс' },
  purchase: { icon: ShoppingCart, bg: palette.eggshell, fg: palette.eggshellText, label: 'Утас худалдан авах' },
};

/** Requested, visit booked or signed: the tracker shows. */
export const openStatuses: KtDealStatus[] = ['requested', 'visit_booked', 'signed'];

// The guards narrow by status, not to the whole deal type, so a false answer
// still leaves a cancelled or ended deal in the type (not only null).
type OpenDeal = KtStudentDeal & { status: 'requested' | 'visit_booked' | 'signed' };
type NumberedDeal = KtStudentDeal & { status: 'sim_handed' };

export function isOpen(deal: KtStudentDeal | null | undefined): deal is OpenDeal {
  return !!deal && openStatuses.includes(deal.status);
}

export function hasNumber(deal: KtStudentDeal | null | undefined): deal is NumberedDeal {
  return !!deal && deal.status === 'sim_handed';
}

const codeText: Record<string, string> = {
  consent_needed: 'Мэдээллээ KT-д дамжуулахыг зөвшөөрч тэмдэглэнэ үү.',
  plan_unavailable: 'Энэ багц одоо худалдаанд байхгүй байна. Өөр багц сонгоно уу.',
  cannot_request: 'Одоогоор хүсэлт илгээх боломжгүй байна.',
  no_request: 'Цуцлах хүсэлт олдсонгүй.',
  ask_agent: 'Уулзалт товлогдсон тул KT-ийн агентаар дамжуулж цуцална уу.',
  nothing_to_pay: 'Энэ сард төлөх зүйл алга.',
  undo_closed: 'Тэмдэглэснээ буцаах хугацаа дууссан байна.',
  file_too_large: 'Файл 20MB-аас их байна.',
  unsupported_file: 'Зөвхөн зураг (JPG, PNG, HEIC, WebP) эсвэл PDF файл илгээнэ үү.',
};

export function errorText(e: unknown): string {
  if (e instanceof ApiError) return codeText[e.code] ?? (e.status === 404 ? 'Олдсонгүй.' : e.message || 'Хүсэлт амжилтгүй боллоо.');
  return 'Сервертэй холбогдож чадсангүй. Дахин оролдоно уу.';
}

/** The whole KT screen. Every write below answers with the same shape, so callers swap it in. */
export function useKtHome(enabled = true) {
  return useGet<KtStudentHome>(enabled ? '/v1/kt' : null, { formatError: errorText });
}

export function useKtPlan(id: string | undefined) {
  return useGet<KtPlan>(id ? `/v1/kt/plans/${encodeURIComponent(id)}` : null, {
    notFound: 'Энэ багц одоо худалдаанд байхгүй байна.',
  });
}

export function requestNumber(input: { planId: string; simType?: 'sim' | 'esim'; note?: string; consent: boolean }) {
  return api<KtStudentHome>('/v1/kt/requests', { method: 'POST', body: input });
}

export function cancelRequest() {
  return api<KtStudentHome>('/v1/kt/requests/current', { method: 'DELETE' });
}

export function markPaid(billId: string) {
  return api<KtStudentHome>(`/v1/kt/bills/${encodeURIComponent(billId)}/paid`, { method: 'POST' });
}

export function undoPaid(billId: string) {
  return api<KtStudentHome>(`/v1/kt/bills/${encodeURIComponent(billId)}/paid`, { method: 'DELETE' });
}

export function setOffersMuted(offersMuted: boolean) {
  return api<{ offersMuted: boolean }>('/v1/kt/preferences', { method: 'PUT', body: { offersMuted } });
}

const RECEIPT_MAX = 20 * 1024 * 1024;

/**
 * Picks a photo or PDF of the transfer and sends it; the server marks the bill paid. Returns the new KT screen,
 * null when the student closed the picker, or a message to show.
 */
export async function sendReceipt(billId: string): Promise<KtStudentHome | string | null> {
  let file: DocumentPickerAsset | undefined;
  try {
    const res = await getDocumentAsync({ type: ['image/*', 'application/pdf'], copyToCacheDirectory: true });
    file = res.canceled ? undefined : res.assets?.[0];
  } catch {
    return 'Файл сонгогчийг нээж чадсангүй. Дахин оролдоно уу.';
  }
  if (!file) return null;
  if (file.size && file.size > RECEIPT_MAX) return codeText.file_too_large;
  const form = new FormData();
  if (Platform.OS === 'web' && file.file) {
    form.append('file', file.file, file.name);
  } else {
    form.append('file', { uri: file.uri, name: file.name, type: file.mimeType ?? 'application/octet-stream' } as unknown as Blob);
  }
  try {
    return await api<KtStudentHome>(`/v1/kt/bills/${encodeURIComponent(billId)}/receipt`, { method: 'POST', body: form });
  } catch (e) {
    return errorText(e);
  }
}

/* ───────────── Words and numbers ───────────── */

/** 45000 → "45,000" (no Intl: Hermes builds may not have it). */
export function groupDigits(n: number): string {
  const neg = n < 0;
  const s = String(Math.round(Math.abs(n)));
  return `${neg ? '-' : ''}${s.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}`;
}

export function won(n: number | null | undefined): string {
  return n == null ? '-' : `${groupDigits(n)}₩`;
}

/** A connection fee: null = not set, 0 = free. */
export function fee(n: number | null | undefined, currency: 'KRW' | 'MNT'): string {
  if (n == null) return '-';
  if (n === 0) return 'Үнэгүй';
  return currency === 'MNT' ? `${groupDigits(n)}₮` : won(n);
}

/** "2026-12" → "12-р сар"; with the year when it isn't this year's. */
export function monthLabel(month: string, now = new Date()): string {
  const [y, m] = month.split('-').map(Number);
  return y === now.getFullYear() ? `${m}-р сар` : `${y} оны ${m}-р сар`;
}

/** "2026-12-20" → "12-р сарын 20". */
export function dayLabel(iso: string | null | undefined, withYear = false): string {
  if (!iso) return '-';
  const [y, m, d] = iso.slice(0, 10).split('-').map(Number);
  return `${withYear ? `${y} оны ` : ''}${m}-р сарын ${d}`;
}

const pad2 = (n: number) => String(n).padStart(2, '0');

/** A date-time in the phone's own time: "12-р сарын 20, 14:30". */
export function whenLabel(iso: string | null | undefined): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '-';
  return `${d.getMonth() + 1}-р сарын ${d.getDate()}, ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/** A visit's date-time in Ulaanbaatar, where the office is (UTC+8 all year), whatever zone the phone is in. */
export function visitLabel(iso: string | null | undefined): string {
  const d = new Date(iso ?? '');
  if (Number.isNaN(d.getTime())) return '-';
  const ub = new Date(d.getTime() + 8 * 3_600_000);
  return `${ub.getUTCMonth() + 1}-р сарын ${ub.getUTCDate()}, ${pad2(ub.getUTCHours())}:${pad2(ub.getUTCMinutes())} (УБ цагаар)`;
}

/** "+821012345678" → "010-1234-5678", as it is dialled in Korea. */
export function koreanNumber(n: string | null | undefined): string {
  if (!n) return '-';
  const m = /^\+8210(\d{4})(\d{4})$/.exec(n);
  return m ? `010-${m[1]}-${m[2]}` : n;
}

/** What is still owed on a bill: after its amount went up, only what the student hasn't marked paid yet. */
export function toPay(b: KtBill): number {
  return b.state === 'due' ? Math.max(0, b.amountKrw - (b.paidBeforeKrw ?? 0)) : 0;
}

/** Every bill the student can pay now, the oldest first. */
export function unpaidBills(home: KtStudentHome): KtBill[] {
  return [...home.earlierUnpaid, ...(home.bill ? [home.bill] : [])]
    .filter((b) => b.state === 'due' && !b.nothingToPay)
    .sort((a, b) => a.billMonth.localeCompare(b.billMonth));
}

/** The date part of a date-time, in the phone's own time. */
export function localDay(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function planName(p: Pick<KtPlan, 'nameMn' | 'nameOriginal'> | KtPlanSnapshot): string {
  return p.nameMn || p.nameOriginal;
}

/** One line under a plan's name: monthly price · contract length. */
export function planSummary(p: Pick<KtPlan, 'monthlyKrw' | 'contractMonths' | 'kind'>): string {
  const parts = [p.monthlyKrw != null ? `Сард ${won(p.monthlyKrw)}` : metaFor(ktKind, p.kind, ktKind.sim).label];
  if (p.contractMonths) parts.push(`${p.contractMonths} сарын гэрээ`);
  return parts.join(' · ');
}

/** Staff write documents and steps one item a line, with or without a bullet or number. */
export function lines(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.replace(/^\s*(?:[-•*]|\d+[.)])\s*/, '').trim())
    .filter(Boolean);
}

export function requestReason(info: KtRequestInfo): string {
  switch (info.reason) {
    case 'open_request':
      return 'Таны хүсэлт явагдаж байна.';
    case 'closed':
      return 'KT дугаарын хүсэлт одоогоор хаалттай байна. Багцуудтай танилцаж болно.';
    case 'no_contract':
      return 'Eduline-тэй гэрээ байгуулсны дараа KT дугаарын хүсэлт илгээх боломжтой.';
    case 'stage':
      return 'Виз гарсны дараа KT дугаарын хүсэлт нээгдэнэ. Одоохондоо багцуудтай танилцаарай.';
    case 'from_korea':
      return 'Солонгосоос бүртгүүлж буй бол KT-ийн агенттай шууд холбогдоно уу.';
    case 'ask_agent':
      return 'Дахин хүсэлт илгээхийн тулд KT-ийн агенттай холбогдоно уу.';
    default:
      return '';
  }
}

export type TrackerStep = { label: string; date: string; done: boolean };

/** The four steps of a request, with the date each one happened. */
export function trackerSteps(deal: KtStudentDeal): TrackerStep[] {
  const rank: Record<KtDealStatus, number> = { requested: 0, visit_booked: 1, signed: 2, sim_handed: 3, ended: 3, cancelled: -1 };
  const at = metaFor(rank, deal.status, 0); // a status this build does not know: still a request
  const handed = deal.simHandedOn ?? deal.esimSentOn;
  return [
    { label: 'Хүсэлт илгээсэн', date: dayLabel(localDay(deal.requestedAt)), done: at >= 0 },
    { label: at >= 1 ? 'Уулзалт товлосон' : 'KT-ийн агент уулзалт товлоно', date: deal.visitAt ? visitLabel(deal.visitAt) : '', done: at >= 1 },
    { label: at >= 2 ? 'Гэрээ байгуулсан' : 'Уулзалт дээр гэрээ байгуулна', date: deal.signedOn ? dayLabel(deal.signedOn) : '', done: at >= 2 },
    { label: deal.simType === 'esim' ? (at >= 3 ? 'eSIM илгээсэн' : 'eSIM авна') : at >= 3 ? 'SIM гардуулсан' : 'SIM картаа авна', date: handed ? dayLabel(handed) : '', done: at >= 3 },
  ];
}

export type BillLook = { label: string; tone: 'success' | 'warning' | 'danger' | 'neutral' };

export function billLook(b: KtBill): BillLook {
  if (b.nothingToPay) return { label: 'Төлөх зүйлгүй', tone: 'success' };
  if (b.state === 'marked_paid') return { label: 'Төлсөн гэж мэдэгдсэн', tone: 'success' };
  if (b.state === 'withdrawn') return { label: 'Хүчингүй', tone: 'neutral' };
  if (b.overdue) return { label: 'Хугацаа хэтэрсэн', tone: 'danger' };
  return { label: 'Төлөх', tone: 'warning' };
}

/** Copies on the web; on a phone opens the share sheet (the app has no clipboard module). */
export async function copyText(text: string): Promise<'copied' | 'shared' | 'failed'> {
  if (Platform.OS === 'web') {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) return 'failed';
    return navigator.clipboard.writeText(text).then(
      () => 'copied' as const,
      () => 'failed' as const,
    );
  }
  return Share.share({ message: text }).then(
    () => 'shared' as const,
    () => 'failed' as const,
  );
}

export function callAgent(phone: string) {
  const digits = phone.replace(/[^\d+]/g, '');
  if (digits) Linking.openURL(`tel:${digits}`).catch(() => undefined);
}

/** The agent's Facebook, when staff gave a link to it; anything else is only shown. */
export function facebookLink(value: string): string | null {
  const v = value.trim();
  return /^https:\/\/([a-z0-9-]+\.)*(facebook\.com|fb\.com|m\.me)\/\S+$/i.test(v) ? v : null;
}

export async function openLink(url: string) {
  try {
    await WebBrowser.openBrowserAsync(url, { dismissButtonStyle: 'close' });
  } catch (e) {
    console.warn('[kt] could not open browser', e);
  }
}

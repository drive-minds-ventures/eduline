// KT: the KT agent's workspace (the "Eduline KT section: design" doc). Requests come in from the student app and
// move through a visit, signing and the SIM handover; KT's monthly sheet becomes students' bills; plans and offers
// are what students see in the app. Who sees which tab comes from /admin/v1/kt/me (mirrors ktAccess in shared/perms.ts):
//   - admins: everything, and only they change settings and the pay-to account
//   - the KT agent (team kt): requests, bills, plans, offers; enters commission but doesn't read it back
//   - accounting: bills (no receipts) and the commission report
import { useEffect, useState, type ReactNode } from 'react';
import { NavLink, Navigate, Route, Routes, useNavigate } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, CalendarClock, Check, ExternalLink, IdCard, MessageCircle, Plus, RefreshCw, Search, Smartphone, X } from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { Avatar, Badge, Callout, Card, Drawer, EmptyState, ErrorBox, Modal, PageHeader, Skeleton, useMode, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { useTyped } from '../searchShow';
import { useT } from '../i18n';
import { useKtT, type KtText } from '../ktText';
import {
  K, QUEUE_TABS, dayInWords, dayText, daysSinceIso, daysUntil, feeText, fromUbInput, localNumber, money, seoulToday, toUbInput, ubDay, visitText, won,
  useKtDeal, useKtMe, useKtQueue, useKtSettings,
  type KtBackfillResult, type KtDeal, type KtMe, type KtPlanSnapshot, type KtQueueRow, type QueueTab,
} from '../kt';
import type { AppStudent, Page } from '../../shared/appapi';
import { BillsTab } from './KtBills';
import { openKtChat } from './KtChat';
import { OldChatLink } from './Messages';
import { CommissionTab, OffersTab, PlansTab, SettingsTab } from './KtSetup';

type Tab = 'queue' | 'chat' | 'bills' | 'plans' | 'offers' | 'commission' | 'settings';

export function ktTabs(me: KtMe): Tab[] {
  const c = me.can;
  const out: Tab[] = [];
  if (c.deals) out.push('queue', 'chat');
  if (c.bills) out.push('bills');
  if (c.deals) out.push('plans', 'offers');
  if (c.commissionRead) out.push('commission');
  if (c.deals) out.push('settings'); // the agent reads them (help contacts, the pay-to account); admins change them
  return out;
}

export function KtScreen() {
  const k = useKtT();
  const me = useKtMe();
  const nav = useNavigate();
  if (me.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (me.error || !me.data) return <div className="page"><ErrorBox error={me.error} /></div>;
  const tabs = ktTabs(me.data);
  const first = tabs[0] || 'bills';
  return (
    <div className="page kt">
      <PageHeader title={k.title} subtitle={k.sub} />
      <nav className="tabs tabs-nav" aria-label={k.title}>
        {tabs.map((t) => (
          <NavLink key={t} to={`/kt/${t}`}>
            {k.tabs[t]}{t === 'queue' && !!me.data.newRequests && <span className="nav-count">{me.data.newRequests}</span>}
            {t === 'chat' && !!me.data.unreadChats && <span className="nav-count">{me.data.unreadChats}</span>}
          </NavLink>
        ))}
      </nav>
      {me.data.access.readOnly && <Callout tone="info">{k.readOnly}</Callout>}
      {me.data.pendingPayToChange && (
        <Callout tone="warning" title={k.payToPending}
          action={tabs.includes('settings') ? <button className="btn btn-sm" onClick={() => nav('/kt/settings')}>{k.openSettings}</button> : undefined}>
          {k.payToPendingHint}
        </Callout>
      )}
      <Routes>
        <Route index element={<Navigate to={`/kt/${first}`} replace />} />
        {tabs.includes('queue') && <Route path="queue" element={<QueueTab me={me.data} />} />}
        {tabs.includes('chat') && <Route path="chat" element={<OldChatLink source="kt" />} />}
        {tabs.includes('bills') && <Route path="bills" element={<BillsTab me={me.data} />} />}
        {tabs.includes('plans') && <Route path="plans" element={<PlansTab me={me.data} />} />}
        {tabs.includes('offers') && <Route path="offers" element={<OffersTab me={me.data} />} />}
        {tabs.includes('commission') && <Route path="commission" element={<CommissionTab />} />}
        {tabs.includes('settings') && <Route path="settings" element={<SettingsTab me={me.data} />} />}
        <Route path="*" element={<Navigate to={`/kt/${first}`} replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Shared bits ───────────── */

/** An API error in the KT agent's words when the API names it, else the usual error box. */
export function KtError({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const k = useKtT();
  if (error instanceof ApiError && k.err[error.code]) {
    const who = error.code === 'number_taken' && typeof error.data?.student === 'string' ? ` (${error.data.student})` : '';
    return <Callout tone="danger">{k.err[error.code]}{who}</Callout>;
  }
  return <ErrorBox error={error} onRetry={onRetry} />;
}

/** A label above a field. */
export function Field({ label, children, hint, wide }: { label: ReactNode; children: ReactNode; hint?: ReactNode; wide?: boolean }) {
  return (
    <label className={`form-row ${wide ? 'kt-wide' : ''}`}>
      <span className="form-label">{label}</span>
      {children}
      {hint && <span className="muted small">{hint}</span>}
    </label>
  );
}

export function StatusBadge({ status }: { status: string }) {
  const k = useKtT();
  const tone = status === 'sim_handed' || status === 'signed' ? 'success' : status === 'cancelled' || status === 'ended' ? 'neutral'
    : status === 'visit_booked' ? 'info' : 'warning';
  return <Badge tone={tone}>{k.status[status] || status}</Badge>;
}

export const planLine = (k: KtText, p: KtPlanSnapshot | null | undefined) => {
  if (!p) return '';
  const parts = [k.kind[p.kind] || p.kind];
  if (p.monthlyKrw !== null) parts.push(`${won(p.monthlyKrw)}/${k.month.toLowerCase()}`);
  if (p.connectionFee !== null) parts.push(`${k.fFee}: ${feeText(p.connectionFee, p.connectionFeeCurrency, k.free)}`);
  if (p.contractMonths) parts.push(k.months(p.contractMonths));
  return parts.join(' · ');
};

/** Who a student is and how to reach them. KT agents have no right to the full student card, so only admins get
 *  the button to it. */
export function StudentInfo({ studentId, admin, onClose }: { studentId: string; admin: boolean; onClose: () => void }) {
  const k = useKtT();
  const openRec = useOpenRecord();
  const student = useQuery({
    queryKey: ['app', 'student', studentId],
    queryFn: () => api.get<AppStudent>(`/api/app/students/${encodeURIComponent(studentId)}`),
  });
  const s = student.data;
  const dealId = s?.bitrixDealId;
  return (
    <Modal size="sm" title={s ? studentName(s) : k.openStudent} onClose={onClose} footer={
      <>
        {admin && dealId && <button className="btn" onClick={() => { onClose(); openRec({ entityTypeId: 2, id: dealId }); }}><ExternalLink size={14} />{k.openCard}</button>}
        <span className="grow" /><button className="btn btn-primary" onClick={onClose}>{k.close}</button>
      </>
    }>
      {student.isLoading ? <Skeleton lines={3} /> : student.error || !s ? <KtError error={student.error} onRetry={() => student.refetch()} /> : (
        <dl className="fin-dl">
          <dt>{k.fPhone}</dt><dd>{s.phone ? <a href={`tel:${s.phone}`}>{localNumber(s.phone)}</a> : '-'}</dd>
          <dt>{k.fEmail}</dt><dd>{s.email ? <a href={`mailto:${s.email}`}>{s.email}</a> : '-'}</dd>
        </dl>
      )}
    </Modal>
  );
}

const studentName = (s: Pick<AppStudent, 'firstName' | 'lastName' | 'email' | 'phone'>) =>
  `${s.lastName} ${s.firstName}`.trim() || s.email || s.phone || '-';

/** Find one student of the app by name, phone or e-mail. */
export function OneStudent({ value, onChange }: { value: { id: string; name: string } | null; onChange: (v: { id: string; name: string } | null) => void }) {
  const k = useKtT();
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const found = useQuery({
    queryKey: ['app', 'students', 'pick', q], enabled: q.length > 0 && !value,
    queryFn: () => api.get<Page<AppStudent>>(`/api/app/students?${qs({ q, limit: 20 })}`),
  });
  if (value) {
    return (
      <div className="chips-row">
        <span className="chip chip-on xchip">{value.name}
          <button type="button" aria-label={k.cancel} onClick={() => onChange(null)}><X size={13} /></button>
        </span>
      </div>
    );
  }
  return (
    <div className="stack-sm">
      <label className="xsearch">
        <Search size={15} aria-hidden />
        <input value={text} onChange={(e) => setText(e.target.value)} placeholder={k.pickStudent} aria-label={k.pickStudent} autoFocus />
      </label>
      <p className="muted small">{k.pickOnly}</p>
      {q && found.isLoading && <Skeleton lines={2} />}
      {q && found.error && <KtError error={found.error} />}
      {q && found.data && (found.data.items.length === 0 ? <p className="muted small">{k.noStudents}</p> : (
        <ul className="xlist xpick-list">
          {found.data.items.map((s) => (
            <li key={s.id}>
              <button type="button" className="xpick-row" onClick={() => onChange({ id: s.id, name: studentName(s) })}>
                <Avatar name={studentName(s)} size={28} />
                <span className="xrow-text"><span className="xrow-name">{studentName(s)}</span><span className="xrow-sub">{s.phone || s.email || ''}</span></span>
                <Plus size={16} className="muted" />
              </button>
            </li>
          ))}
        </ul>
      ))}
    </div>
  );
}

/* ───────────── Requests (the queue) ───────────── */

function QueueTab({ me }: { me: KtMe }) {
  const k = useKtT();
  const { lang } = useT();
  const [tab, setTab] = useState<QueueTab>('requested');
  const [text, setText] = useState('');
  useTyped(setText); // from the search
  const [q, setQ] = useState('');
  useEffect(() => { const h = setTimeout(() => setQ(text.trim()), 300); return () => clearTimeout(h); }, [text]);
  const [open, setOpen] = useState<KtQueueRow | null>(null);
  const [adding, setAdding] = useState(false);
  const [backfilling, setBackfilling] = useState(false);
  const queue = useKtQueue(tab, q);
  const counts = queue.data?.counts || {};
  const rows = queue.data?.items || [];
  const work = me.can.work;
  const showVisit = tab === 'visit_booked';
  const showNumber = tab === 'signed' || tab === 'sim_handed' || tab === 'ending_soon';
  return (
    <div className="stack">
      <div className="row-actions">
        <div className="xchips" role="tablist" aria-label={k.tabs.queue}>
          {QUEUE_TABS.map((t) => (
            <button key={t} type="button" role="tab" aria-selected={tab === t} className={`chip ${tab === t ? 'chip-on' : ''}`} onClick={() => setTab(t)}>
              {k.status[t]}{counts[t] !== undefined && <span className="chip-n">{counts[t]}</span>}
            </button>
          ))}
        </div>
        <span className="grow" />
        <label className="xsearch kt-search">
          <Search size={15} aria-hidden />
          <input value={text} onChange={(e) => setText(e.target.value)} placeholder={k.search} aria-label={k.search} />
        </label>
        {work && <button className="btn" onClick={() => setAdding(true)}><Plus size={16} />{k.addNumber}</button>}
        {work && <button className="btn btn-ghost" onClick={() => setBackfilling(true)}><RefreshCw size={16} />{k.backfill}</button>}
      </div>
      <Card flush>
        {queue.isLoading ? <div className="card-note"><Skeleton lines={4} /></div> : queue.error ? <KtError error={queue.error} onRetry={() => queue.refetch()} />
          : rows.length === 0 ? <EmptyState icon={<Smartphone size={22} />} title={k.queueEmpty}>{tab === 'requested' ? k.queueEmptyHint.requested : k.queueEmptyHint.other}</EmptyState> : (
            <table className="table table-click">
              <thead><tr>
                <th>{k.colStudent}</th><th>{k.colPlan}</th><th>{k.colSim}</th><th>{k.colFlight}</th>
                {showVisit && <th>{k.colVisit}</th>}
                {showNumber && <th>{k.colNumber}</th>}
                {tab === 'ending_soon' && <th>{k.colEnds}</th>}
                {tab === 'cancelled' && <th>{k.colReason}</th>}
                <th>{k.colConsultant}</th><th>{k.colWaiting}</th>
              </tr></thead>
              <tbody>
                {rows.map((r) => {
                  const flightIn = daysUntil(ubDay(r.flightAt));
                  return (
                    <tr key={r.id} className={r.flightSoon ? 'kt-row-urgent' : ''} onClick={() => setOpen(r)}>
                      <td>
                        <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setOpen(r); }}><b>{r.studentName}</b></button>
                        {r.process === 'resident' && <div><Badge tone="info" title={k.residentHint}>{k.resident}</Badge></div>}
                        {r.flightSoon && <div className="kt-urgent small"><AlertTriangle size={13} aria-hidden /> {k.flightSoon}</div>}
                      </td>
                      <td>{r.planSnapshot?.nameMn || '-'}{r.planNow && <div><Badge tone="warning">{k.priceChanged}</Badge></div>}</td>
                      <td>{r.simType ? k.sim[r.simType] : '-'}</td>
                      <td className="kt-nowrap">{r.flightAt ? <>{ubDay(r.flightAt)}{flightIn !== null && flightIn >= 0 && <div className="muted small">{k.days(flightIn)}</div>}</> : '-'}</td>
                      {showVisit && <td className="kt-nowrap">{visitText(r.visitAt, lang)}</td>}
                      {showNumber && <td className="kt-nowrap tnum">{localNumber(r.koreanNumber) || '-'}</td>}
                      {tab === 'ending_soon' && <td className="kt-nowrap">{dayText(r.contractEndsOn)}</td>}
                      {tab === 'cancelled' && <td>{r.cancelReason || (r.cancelledBy ? k.cancelledBy[r.cancelledBy] : '')}</td>}
                      <td>{r.consultant || '-'}</td>
                      <td className="kt-nowrap">{k.days(daysSinceIso(r.createdAt))}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
      </Card>
      {open && <DealDrawer me={me} id={open.id} planNow={open.planNow} onClose={() => setOpen(null)} />}
      {adding && <AddNumber onClose={() => setAdding(false)} onAdded={(d) => { setAdding(false); setOpen({ ...d, flightSoon: false, planNow: null, consultant: '' }); }} />}
      {backfilling && <Backfill onClose={() => setBackfilling(false)} />}
    </div>
  );
}

function Backfill({ onClose }: { onClose: () => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [done, setDone] = useState<KtBackfillResult | null>(null);
  const run = async () => {
    setBusy(true); setErr(null);
    try {
      setDone(await api.post<KtBackfillResult>(`${K}/deals/backfill`));
      qc.invalidateQueries({ queryKey: ['kt'] });
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={k.backfill} onClose={onClose} footer={done ? <button className="btn btn-primary" onClick={onClose}>{k.close}</button> : (
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button><button className="btn btn-primary" disabled={busy} onClick={run}>{k.run}</button></>
    )}>
      <div className="stack">
        {!done && <p>{k.backfillConfirm}</p>}
        {done && (
          <>
            <Callout tone="success">{k.backfillDone(done)}</Callout>
            <p className="muted small">{k.backfillSkipped(done)}</p>
            {done.problems.length > 0 && (
              <ul className="kt-problems small">{done.problems.slice(0, 30).map((p) => <li key={`${p.entityType}-${p.itemId}`}>{p.title || `#${p.itemId}`} · <span className="tnum">{p.number || '-'}</span> · {k.problem[p.problem] || p.problem}</li>)}</ul>
            )}
          </>
        )}
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

function AddNumber({ onClose, onAdded }: { onClose: () => void; onAdded: (d: KtDeal) => void }) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [student, setStudent] = useState<{ id: string; name: string } | null>(null);
  const [x, setX] = useState({ koreanNumber: '', status: 'sim_handed' as 'requested' | 'visit_booked' | 'signed' | 'sim_handed', simType: 'sim', signedOn: '', simHandedOn: '', note: '' });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const needsNumber = x.status === 'signed' || x.status === 'sim_handed';
  const ok = !!student && (!needsNumber || x.koreanNumber.trim().length >= 9);
  const save = async () => {
    if (!student) return;
    setBusy(true); setErr(null);
    try {
      const d = await api.post<KtDeal>(`${K}/deals`, {
        studentId: student.id, status: x.status, note: x.note,
        ...(x.koreanNumber.trim() ? { koreanNumber: x.koreanNumber.trim() } : {}),
        ...(needsNumber ? { simType: x.simType, signedOn: x.signedOn || null, simHandedOn: x.status === 'sim_handed' ? (x.simHandedOn || null) : null } : {}),
      });
      toast(k.added);
      qc.invalidateQueries({ queryKey: ['kt'] });
      onAdded(d);
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={k.addTitle} onClose={onClose} footer={
      <><span className="grow" /><button className="btn" onClick={onClose}>{k.cancel}</button><button className="btn btn-primary" disabled={!ok || busy} onClick={save}>{k.save}</button></>
    }>
      <div className="stack">
        <OneStudent value={student} onChange={setStudent} />
        <div className="form-grid">
          <Field label={k.addStatus}>
            <select value={x.status} onChange={(e) => setX({ ...x, status: e.target.value as typeof x.status })}>
              {(['requested', 'visit_booked', 'signed', 'sim_handed'] as const).map((s) => <option key={s} value={s}>{k.status[s]}</option>)}
            </select>
          </Field>
          <Field label={k.signNumber}><input value={x.koreanNumber} placeholder={k.signNumberHint} inputMode="tel" onChange={(e) => setX({ ...x, koreanNumber: e.target.value })} /></Field>
          {needsNumber && <Field label={k.fSimType}><select value={x.simType} onChange={(e) => setX({ ...x, simType: e.target.value })}><option value="sim">{k.sim.sim}</option><option value="esim">{k.sim.esim}</option></select></Field>}
          {needsNumber && <Field label={k.signOn}><input type="date" value={x.signedOn} onChange={(e) => setX({ ...x, signedOn: e.target.value })} /></Field>}
          {x.status === 'sim_handed' && <Field label={k.handOn}><input type="date" value={x.simHandedOn} onChange={(e) => setX({ ...x, simHandedOn: e.target.value })} /></Field>}
        </div>
        <Field label={k.fNote}><textarea rows={2} value={x.note} onChange={(e) => setX({ ...x, note: e.target.value })} /></Field>
        {!!err && <KtError error={err} />}
      </div>
    </Modal>
  );
}

/* ───────────── The deal drawer ───────────── */

type Act = 'visit' | 'sign' | 'hand' | 'cancel' | 'commission' | 'edit' | 'bitrix';

function DealDrawer({ me, id, planNow, onClose }: { me: KtMe; id: string; planNow: KtPlanSnapshot | null; onClose: () => void }) {
  const k = useKtT();
  const { lang } = useT();
  const deal = useKtDeal(id);
  const [about, setAbout] = useState(false);
  const nav = useNavigate();
  const toast = useToast();
  const writeTo = async (studentId: string) => {
    try { nav(`/kt/chat?c=${(await openKtChat(studentId)).id}`); } catch (e) { toast((e as Error).message, 'error'); }
  };
  const advanced = useMode().mode === 'advanced';
  const [act, setAct] = useState<Act | null>(null);
  const d = deal.data;
  const work = me.can.work;
  const open = d && (d.status === 'requested' || d.status === 'visit_booked');
  const warnDays = useKtSettings().data?.requests.flightWarnDays ?? 7;
  const flightIn = d ? daysUntil(ubDay(d.flightAt)) : null;
  return (
    <Drawer onClose={onClose} label={k.dealTitle}>
      <div className="kt-drawer-head">
        <div>
          <div className="eyebrow">{k.dealTitle}</div>
          <h2>{d?.studentName || '…'}</h2>
          {d && <div className="row-actions"><StatusBadge status={d.status} />{d.koreanNumber && <span className="tnum">{localNumber(d.koreanNumber)}</span>}</div>}
        </div>
        <button className="icon-btn" onClick={onClose} aria-label={k.close}><X size={18} /></button>
      </div>
      <div className="kt-drawer-body stack">
        {deal.isLoading ? <Skeleton lines={5} /> : deal.error || !d ? <KtError error={deal.error} onRetry={() => deal.refetch()} /> : (
          <>
            {act ? (
              <DealAction act={act} deal={d} me={me} onDone={() => setAct(null)} onStale={() => { setAct(null); deal.refetch(); }} />
            ) : (
              work && d.status !== 'cancelled' && d.status !== 'ended' && (
                <div className="kt-actions">
                  {open && <button className={`btn ${d.status === 'requested' ? 'btn-primary' : ''}`} onClick={() => setAct('visit')}><CalendarClock size={16} />{d.status === 'visit_booked' ? k.aMoveVisit : k.aVisit}</button>}
                  {open && <button className={`btn ${d.status === 'visit_booked' ? 'btn-primary' : ''}`} onClick={() => setAct('sign')}><Check size={16} />{k.aSign}</button>}
                  {d.status === 'signed' && <button className="btn btn-primary" onClick={() => setAct('hand')}><Smartphone size={16} />{k.aHand}</button>}
                  {me.can.commissionEnter && (d.status === 'signed' || d.status === 'sim_handed') && <button className="btn" onClick={() => setAct('commission')}>{k.aCommission}</button>}
                  <button className="btn btn-ghost" onClick={() => setAct('edit')}>{k.aEdit}</button>
                  {(open || d.status === 'signed') && <button className="btn btn-danger-soft" onClick={() => setAct('cancel')}>{k.aCancel}</button>}
                </div>
              )
            )}
            {d.process === 'resident' && <Callout title={k.resident}>{k.residentHint}</Callout>}
            {!d.visitAt && open && warnDays > 0 && flightIn !== null && flightIn >= 0 && flightIn <= warnDays && <Callout tone="danger">{k.flightSoon}</Callout>}
            <dl className="fin-dl">
              <dt>{k.fPlan}</dt><dd>{d.planSnapshot ? <><b>{d.planSnapshot.nameMn}</b><div className="muted small">{planLine(k, d.planSnapshot)}</div></> : '-'}</dd>
              {planNow && <><dt>{k.fPlanNow}</dt><dd><Badge tone="warning">{k.priceChanged}</Badge><div className="muted small">{planLine(k, planNow)}</div></dd></>}
              {d.simType && <><dt>{k.fSimType}</dt><dd>{k.sim[d.simType]}</dd></>}
              {d.flightAt && <><dt>{k.fFlight}</dt><dd>{ubDay(d.flightAt)}</dd></>}
              {d.visitAt && <><dt>{k.fVisit}</dt><dd>{visitText(d.visitAt, lang)}{d.visitPlace && <div className="muted small">{d.visitPlace}</div>}</dd></>}
              {d.koreanNumber && <><dt>{k.fNumber}</dt><dd className="tnum">{localNumber(d.koreanNumber)}</dd></>}
              {(d.connectionFee !== null || d.feeWaived) && <><dt>{k.fFee}</dt><dd>{d.feeWaived ? k.free : feeText(d.connectionFee, d.connectionFeeCurrency, k.free)}</dd></>}
              {d.signedOn && <><dt>{k.fSigned}</dt><dd>{d.signedOn}</dd></>}
              {d.simHandedOn && <><dt>{k.fHanded}</dt><dd>{d.simHandedOn}</dd></>}
              {d.esimSentOn && <><dt>{k.fEsimSent}</dt><dd>{d.esimSentOn}</dd></>}
              {d.contractMonths && <><dt>{k.fContract}</dt><dd>{k.months(d.contractMonths)}{d.contractEndsOn && <span className="muted"> · {k.fEnds} {d.contractEndsOn}</span>}</dd></>}
              {(me.can.commissionEnter || me.can.commissionRead) && (d.status === 'signed' || d.status === 'sim_handed' || d.hasCommission) && (
                <><dt>{k.fCommission}</dt><dd>{d.commissionAmount != null ? money(d.commissionAmount, d.commissionCurrency ?? null) : d.hasCommission ? k.commissionEntered : k.commissionNone}</dd></>
              )}
              {d.status === 'cancelled' && <><dt>{k.fCancel}</dt><dd>{d.cancelReason || '-'}{d.cancelledBy && <div className="muted small">{k.cancelledBy[d.cancelledBy]}</div>}</dd></>}
              {d.requestNote && <><dt>{k.fRequestNote}</dt><dd className="kt-pre">{d.requestNote}</dd></>}
              {d.note && <><dt>{k.fNote}</dt><dd className="kt-pre">{d.note}</dd></>}
              <dt>{k.fSource}</dt><dd>{k.source[d.source] || d.source} · {dayInWords(d.createdAt, lang)}</dd>
              {d.consentAt && <><dt>{k.fConsent}</dt><dd>{dayInWords(d.consentAt, lang)}</dd></>}
              {!!d.pastNumbers?.length && <><dt>{k.fPast}</dt><dd>{d.pastNumbers.map((p) => <div key={p.number} className="tnum">{localNumber(p.number)} <span className="muted small">{[p.fromOn, p.toOn].filter(Boolean).join(' – ')}</span></div>)}</dd></>}
              {(d.bitrixSync !== 'none' || advanced) && (
                <><dt>{k.fBitrix}</dt><dd>
                  <Badge tone={d.bitrixSync === 'failed' ? 'danger' : d.bitrixSync === 'done' ? 'success' : 'neutral'}>{k.bitrixSync[d.bitrixSync]}</Badge>
                  {d.bitrixItemId && <span className="muted small"> #{d.bitrixItemId}</span>}
                  {d.bitrixError && <div className="muted small">{d.bitrixError}</div>}
                </dd></>
              )}
            </dl>
            <div className="row-actions">
              <button className="btn btn-sm" onClick={() => setAbout(true)}><IdCard size={14} />{k.openStudent}</button>
              {work && <button className="btn btn-sm" onClick={() => { void writeTo(d.studentId); }}><MessageCircle size={14} />{k.chatWrite}</button>}
              {work && d.bitrixSync === 'failed' && <RetryBitrix deal={d} onStale={() => deal.refetch()} />}
              {work && advanced && !act && <button className="btn btn-sm btn-ghost" onClick={() => setAct('bitrix')}>{k.bitrixLink}</button>}
            </div>
            {about && <StudentInfo studentId={d.studentId} admin={me.canEditSettings} onClose={() => setAbout(false)} />}
          </>
        )}
      </div>
    </Drawer>
  );
}

/** Sends one step of a deal; a "stale" answer reloads the deal so nobody saves over someone else's change. */
function useDealStep(deal: KtDeal, onDone: () => void, onStale: () => void) {
  const k = useKtT();
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const send = async (path: string, body: Record<string, unknown>, method: 'post' | 'patch' = 'post') => {
    setBusy(true); setErr(null);
    try {
      const url = path ? `${K}/deals/${deal.id}/${path}` : `${K}/deals/${deal.id}`;
      const next = await (method === 'post' ? api.post<KtDeal>(url, { version: deal.version, ...body }) : api.patch<KtDeal>(url, { version: deal.version, ...body }));
      qc.setQueryData(['kt', 'deal', deal.id], next);
      qc.invalidateQueries({ queryKey: ['kt'] });
      toast(k.saved);
      onDone();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'stale') { toast(k.reloaded, 'error'); onStale(); return; }
      setErr(e);
    } finally { setBusy(false); }
  };
  return { busy, err, send };
}

function RetryBitrix({ deal, onStale }: { deal: KtDeal; onStale: () => void }) {
  const k = useKtT();
  const { busy, err, send } = useDealStep(deal, () => undefined, onStale);
  return (
    <>
      <button className="btn btn-sm" disabled={busy} onClick={() => send('bitrix', {})}><RefreshCw size={14} />{k.bitrixRetry}</button>
      {!!err && <KtError error={err} />}
    </>
  );
}

function DealAction({ act, deal, me, onDone, onStale }: { act: Act; deal: KtDeal; me: KtMe; onDone: () => void; onStale: () => void }) {
  const k = useKtT();
  const settings = useKtSettings();
  const { busy, err, send } = useDealStep(deal, onDone, onStale);
  const plan = deal.planSnapshot;
  const [visit, setVisit] = useState({ at: toUbInput(deal.visitAt), place: deal.visitPlace });
  const [sign, setSign] = useState({
    koreanNumber: localNumber(deal.koreanNumber),
    fee: deal.connectionFee !== null ? String(deal.connectionFee) : plan?.connectionFee != null ? String(plan.connectionFee) : '',
    currency: (deal.connectionFeeCurrency || plan?.connectionFeeCurrency || 'KRW') as 'KRW' | 'MNT',
    waived: deal.feeWaived,
    signedOn: seoulToday(),
    months: deal.contractMonths ? String(deal.contractMonths) : plan?.contractMonths ? String(plan.contractMonths) : '',
    simType: (deal.simType || (plan?.kind === 'esim' ? 'esim' : 'sim')) as 'sim' | 'esim',
    handOver: false,
    handedOn: seoulToday(),
  });
  const [hand, setHand] = useState({ simType: (deal.simType || 'sim') as 'sim' | 'esim', handedOn: seoulToday() });
  const reasons = settings.data?.requests.cancelReasons || [];
  const [cancel, setCancel] = useState({ reason: '', note: '' });
  const [com, setCom] = useState({ amount: deal.commissionAmount != null ? String(deal.commissionAmount) : '', currency: (deal.commissionCurrency || 'KRW') as 'KRW' | 'MNT' | 'USD' });
  const [edit, setEdit] = useState({
    status: deal.status, koreanNumber: localNumber(deal.koreanNumber), note: deal.note, contractEndsOn: deal.contractEndsOn || '', cancelReason: deal.cancelReason,
  });
  const [bx, setBx] = useState({ entityType: deal.bitrixEntityType || 1042, itemId: deal.bitrixItemId ? String(deal.bitrixItemId) : '' });

  const feeMissing = sign.fee.trim() === '' && !sign.waived;
  const footer = (label: string, ok: boolean, run: () => void, danger = false) => (
    <div className="row-actions">
      <button className="btn" onClick={onDone}>{k.cancel}</button>
      <span className="grow" />
      <button className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`} disabled={busy || !ok} onClick={run}>{label}</button>
    </div>
  );
  return (
    <div className="fin-act stack">
      {act === 'visit' && (
        <>
          <h3 className="fin-h3">{deal.status === 'visit_booked' ? k.aMoveVisit : k.aVisit}</h3>
          <div className="form-grid">
            <Field label={k.visitWhen}><input type="datetime-local" value={visit.at} onChange={(e) => setVisit({ ...visit, at: e.target.value })} autoFocus /></Field>
            <Field label={k.fPlace}><input value={visit.place} maxLength={300} placeholder={k.visitPlaceHint} onChange={(e) => setVisit({ ...visit, place: e.target.value })} /></Field>
          </div>
          <p className="muted small">{k.visitTold}</p>
          {footer(k.save, !!visit.at && !!visit.place.trim(), () => send('visit', { visitAt: fromUbInput(visit.at), place: visit.place.trim() }))}
        </>
      )}
      {act === 'sign' && (
        <>
          <h3 className="fin-h3">{sign.handOver ? k.aSignHand : k.aSign}</h3>
          <div className="form-grid">
            <Field label={k.signNumber}><input value={sign.koreanNumber} inputMode="tel" placeholder={k.signNumberHint} onChange={(e) => setSign({ ...sign, koreanNumber: e.target.value })} autoFocus /></Field>
            <Field label={k.signFee}><input type="number" min={0} value={sign.fee} disabled={sign.waived} onChange={(e) => setSign({ ...sign, fee: e.target.value })} /></Field>
            <Field label={k.signCurrency}>
              <select value={sign.currency} disabled={sign.waived} onChange={(e) => setSign({ ...sign, currency: e.target.value as 'KRW' | 'MNT' })}><option value="KRW">₩ KRW</option><option value="MNT">₮ MNT</option></select>
            </Field>
            <Field label={k.signOn}><input type="date" value={sign.signedOn} onChange={(e) => setSign({ ...sign, signedOn: e.target.value })} /></Field>
            <Field label={k.signMonths}><input type="number" min={1} max={60} value={sign.months} onChange={(e) => setSign({ ...sign, months: e.target.value })} /></Field>
            <Field label={k.fSimType}>
              <select value={sign.simType} onChange={(e) => setSign({ ...sign, simType: e.target.value as 'sim' | 'esim' })}><option value="sim">{k.sim.sim}</option><option value="esim">{k.sim.esim}</option></select>
            </Field>
          </div>
          <label className="check-row"><input type="checkbox" checked={sign.waived} onChange={(e) => setSign({ ...sign, waived: e.target.checked, fee: e.target.checked ? '' : sign.fee })} /> {k.signWaived}</label>
          {feeMissing && <p className="muted small">{k.signWaivedHint}</p>}
          <label className="check-row"><input type="checkbox" checked={sign.handOver} onChange={(e) => setSign({ ...sign, handOver: e.target.checked })} /> {k.handNow}</label>
          {sign.handOver && <div className="form-grid"><Field label={k.handOn}><input type="date" value={sign.handedOn} onChange={(e) => setSign({ ...sign, handedOn: e.target.value })} /></Field></div>}
          {sign.simType === 'esim' && <p className="muted small">{k.esimNote}</p>}
          {footer(sign.handOver ? k.aSignHand : k.aSign, sign.koreanNumber.trim().length >= 9 && !feeMissing, () => send('sign', {
            koreanNumber: sign.koreanNumber.trim(),
            connectionFee: sign.waived || sign.fee.trim() === '' ? null : Number(sign.fee),
            connectionFeeCurrency: sign.currency,
            feeWaived: sign.waived,
            signedOn: sign.signedOn || null,
            contractMonths: sign.months ? Number(sign.months) : null,
            simType: sign.simType,
            handOver: sign.handOver,
            handedOn: sign.handOver ? sign.handedOn || null : null,
          }))}
        </>
      )}
      {act === 'hand' && (
        <>
          <h3 className="fin-h3">{k.aHand}</h3>
          <div className="form-grid">
            <Field label={k.fSimType}>
              <select value={hand.simType} onChange={(e) => setHand({ ...hand, simType: e.target.value as 'sim' | 'esim' })}><option value="sim">{k.sim.sim}</option><option value="esim">{k.sim.esim}</option></select>
            </Field>
            <Field label={hand.simType === 'esim' ? k.fEsimSent : k.handOn}><input type="date" value={hand.handedOn} onChange={(e) => setHand({ ...hand, handedOn: e.target.value })} /></Field>
          </div>
          {hand.simType === 'esim' && <p className="muted small">{k.esimNote}</p>}
          {footer(k.save, !!hand.handedOn, () => send('handover', { simType: hand.simType, handedOn: hand.handedOn }))}
        </>
      )}
      {act === 'cancel' && (
        <>
          <h3 className="fin-h3">{k.aCancel}</h3>
          {settings.isLoading ? <Skeleton lines={2} /> : (
            <div className="fin-choices" role="radiogroup" aria-label={k.cancelReason}>
              {reasons.map((r) => (
                <button key={r} type="button" role="radio" aria-checked={cancel.reason === r} className={`chip ${cancel.reason === r ? 'chip-on' : ''}`} onClick={() => setCancel({ ...cancel, reason: r })}>{r}</button>
              ))}
            </div>
          )}
          <Field label={k.cancelNote}><textarea rows={2} maxLength={500} value={cancel.note} onChange={(e) => setCancel({ ...cancel, note: e.target.value })} /></Field>
          <p className="muted small">{k.cancelTold}</p>
          {footer(k.aCancel, !!cancel.reason, () => send('cancel', { reason: cancel.reason, note: cancel.note.trim() }), true)}
        </>
      )}
      {act === 'commission' && (
        <>
          <h3 className="fin-h3">{k.aCommission}</h3>
          <div className="form-grid">
            <Field label={k.commissionAmount}><input type="number" min={0} step="0.01" value={com.amount} onChange={(e) => setCom({ ...com, amount: e.target.value })} autoFocus /></Field>
            <Field label={k.commissionCurrency}>
              <select value={com.currency} onChange={(e) => setCom({ ...com, currency: e.target.value as typeof com.currency })}>
                <option value="KRW">₩ KRW</option><option value="MNT">₮ MNT</option><option value="USD">$ USD</option>
              </select>
            </Field>
          </div>
          {!me.can.commissionRead && <p className="muted small">{k.commissionHint}</p>}
          <div className="row-actions">
            <button className="btn" onClick={onDone}>{k.cancel}</button>
            {deal.hasCommission && <button className="btn btn-ghost" disabled={busy} onClick={() => send('', { commissionAmount: null, commissionCurrency: null }, 'patch')}>{k.commissionClear}</button>}
            <span className="grow" />
            <button className="btn btn-primary" disabled={busy || !(Number(com.amount) > 0)} onClick={() => send('', { commissionAmount: Number(com.amount), commissionCurrency: com.currency }, 'patch')}>{k.save}</button>
          </div>
        </>
      )}
      {act === 'edit' && (
        <>
          <h3 className="fin-h3">{k.aEdit}</h3>
          <div className="form-grid">
            <Field label={k.fStatus}>
              <select value={edit.status} onChange={(e) => setEdit({ ...edit, status: e.target.value as typeof edit.status })}>
                {(['requested', 'visit_booked', 'signed', 'sim_handed', 'cancelled', 'ended'] as const).map((s) => <option key={s} value={s}>{k.status[s]}</option>)}
              </select>
            </Field>
            <Field label={k.signNumber} hint={k.editNumberHint}><input value={edit.koreanNumber} inputMode="tel" placeholder={k.signNumberHint} onChange={(e) => setEdit({ ...edit, koreanNumber: e.target.value })} /></Field>
            <Field label={k.editEnds}><input type="date" value={edit.contractEndsOn} onChange={(e) => setEdit({ ...edit, contractEndsOn: e.target.value })} /></Field>
            {edit.status === 'cancelled' && deal.status !== 'cancelled' && (
              <Field label={k.cancelReason}>
                <select value={edit.cancelReason} onChange={(e) => setEdit({ ...edit, cancelReason: e.target.value })}>
                  <option value="" />{reasons.map((r) => <option key={r} value={r}>{r}</option>)}
                </select>
              </Field>
            )}
          </div>
          <Field label={k.editNote}><textarea rows={3} value={edit.note} onChange={(e) => setEdit({ ...edit, note: e.target.value })} /></Field>
          {deal.status === 'sim_handed' && edit.status === 'cancelled' && <p className="muted small">{k.handedNoCancel}</p>}
          {footer(k.save, !(edit.status === 'cancelled' && deal.status !== 'cancelled' && !edit.cancelReason) && !(deal.status === 'sim_handed' && edit.status === 'cancelled'), () => {
            const body: Record<string, unknown> = {};
            if (edit.status !== deal.status) body.status = edit.status;
            if (edit.koreanNumber.trim() !== localNumber(deal.koreanNumber)) body.koreanNumber = edit.koreanNumber.trim() || null;
            if (edit.note !== deal.note) body.note = edit.note;
            if ((edit.contractEndsOn || null) !== deal.contractEndsOn) body.contractEndsOn = edit.contractEndsOn || null;
            if (edit.status === 'cancelled' && edit.cancelReason !== deal.cancelReason) body.cancelReason = edit.cancelReason;
            if (Object.keys(body).length === 0) { onDone(); return; }
            send('', body, 'patch');
          })}
        </>
      )}
      {act === 'bitrix' && (
        <>
          <h3 className="fin-h3">{k.bitrixLink}</h3>
          <div className="form-grid">
            <Field label={k.bitrixType}>
              <select value={bx.entityType} onChange={(e) => setBx({ ...bx, entityType: Number(e.target.value) as 1042 | 1046 })}>
                <option value={1042}>{k.bitrixTypes[1042]}</option><option value={1046}>{k.bitrixTypes[1046]}</option>
              </select>
            </Field>
            <Field label={k.bitrixItem}><input type="number" min={1} value={bx.itemId} onChange={(e) => setBx({ ...bx, itemId: e.target.value })} /></Field>
          </div>
          {footer(k.save, Number(bx.itemId) > 0, () => send('bitrix-item', { entityType: bx.entityType, itemId: Number(bx.itemId) }))}
        </>
      )}
      {!!err && <KtError error={err} />}
    </div>
  );
}

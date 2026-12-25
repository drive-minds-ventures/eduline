// The academy's class payments: what each student owes for each class, "Paid" in one press, and the teacher's decision
// about a student who was stopped for not paying (go on, or out, with a reason). Backend: training/periods.go.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { ClassPayment } from '@eduline/api';
import { api, ApiError } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useClassPay } from '../classPayText';
import { useTrainingError } from '../trainingText';
import { Badge, Card, Modal, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { RuleButton } from '../components/RuleButton';
import { todayUlatYmd } from './trainingHelpers';

const TONE: Record<string, 'success' | 'warning' | 'danger' | 'neutral'> = { paid: 'success', waiting: 'neutral', late: 'warning', stopped: 'danger', allowed: 'warning' };
type Act = 'paid' | 'unpaid' | 'continue' | 'stop';

export function PaymentRow({ p, showClass, onOpen }: { p: ClassPayment; showClass?: boolean; onOpen?: () => void }) {
  const w = useClassPay();
  const { lang } = useT();
  const [act, setAct] = useState<Act | null>(null);
  const day = (d: string) => shortDate(d, lang);
  const note = p.state === 'paid' ? (p.byInvoice ? `${w.byInvoice} · ${day(p.paidAt!)}` : p.paidAt ? w.paidOn(day(p.paidAt), p.paidBy) : '')
    : p.state === 'allowed' ? w.decided(p.decidedBy, p.reason) : [w.due(day(p.dueOn)), p.hasInvoice && w.invoiceSent].filter(Boolean).join(' · ');
  return (
    <li className="pay-row">
      <div className="pay-who">
        <span>{onOpen ? <button type="button" className="link-btn" onClick={onOpen}><b>{p.fullName}</b></button> : <b>{p.fullName}</b>} <Badge tone={TONE[p.state]}>{w.state[p.state] || p.state}</Badge></span>
        <span className="muted small">{showClass && `${p.className} · `}{w.period(day(p.startsOn), day(p.endsOn))}{p.amount != null && ` · ${p.amount.toLocaleString('en-US')} ₮`}{note && ` · ${note}`}</span>
      </div>
      {p.canOperate && (
        <div className="row-actions">
          {p.state !== 'paid' && <button type="button" className="btn btn-sm btn-primary" onClick={() => setAct('paid')}>{w.markPaid}</button>}
          {p.state === 'stopped' && <button type="button" className="btn btn-sm" onClick={() => setAct('continue')}>{w.goOn}</button>}
          {p.state === 'stopped' && <button type="button" className="btn btn-sm btn-ghost" onClick={() => setAct('stop')}>{w.out}</button>}
          {p.state === 'paid' && !p.byInvoice && p.paidBy && <button type="button" className="btn btn-sm btn-ghost" onClick={() => setAct('unpaid')}>{w.undo}</button>}
        </div>
      )}
      {act && <PaymentDialog p={p} act={act} onClose={() => setAct(null)} />}
    </li>
  );
}

function PaymentDialog({ p, act, onClose }: { p: ClassPayment; act: Act; onClose: () => void }) {
  const w = useClassPay();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [paidOn, setPaidOn] = useState(todayUlatYmd());
  const [reason, setReason] = useState('');
  const go = useMutation({
    mutationFn: () => api.post(`/api/app/training/payments/${p.id}/${act}`, act === 'paid' ? { paidOn } : act === 'unpaid' ? {} : { reason }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['training'] }); toast(w.saved); onClose(); },
    onError: (e) => toast((e instanceof ApiError && w.errors[e.code]) || errText(e), 'error'),
  });
  const words = { paid: [w.markPaidTitle(p.fullName), w.markPaidText, w.markPaid], unpaid: [w.undoTitle(p.fullName), w.undoText, w.undo], continue: [w.goOnTitle(p.fullName), w.goOnText, w.goOn], stop: [w.outTitle(p.fullName), w.outText, w.out] }[act];
  const why = act === 'continue' || act === 'stop';
  return (
    <Modal size="sm" title={words[0]} onClose={onClose} footer={<><button type="button" className="btn" onClick={onClose}>{w.cancel}</button>
      <button type="button" className={`btn ${act === 'stop' || act === 'unpaid' ? 'btn-danger' : 'btn-primary'}`} disabled={go.isPending || (why && !reason.trim())} onClick={() => go.mutate()}>{words[2]}</button></>}>
      <div className="stack">
        <p>{words[1]}{act === 'paid' && p.hasInvoice && ` ${w.markPaidInvoice}`}</p>
        {act === 'paid' && <label className="form-row"><span className="form-label">{w.paidDay}</span><input type="date" max={todayUlatYmd()} value={paidOn} onChange={(e) => setPaidOn(e.target.value)} /></label>}
        {why && <label className="form-row"><span className="form-label">{w.reason}</span><input autoFocus value={reason} placeholder={act === 'continue' ? w.reasonPh : ''} onChange={(e) => setReason(e.target.value)} /></label>}
      </div>
    </Modal>
  );
}

/** A class's payments: who has to pay or be decided about first, then who has paid, older classes behind a fold. */
export function ClassPayments({ classId, onOpenStudent }: { classId: string; onOpenStudent: (id: string) => void }) {
  const w = useClassPay();
  const q = useQuery({ queryKey: ['training', 'payments', classId], queryFn: () => api.get<{ items: ClassPayment[] }>(`/api/app/training/classes/${classId}/payments`).then((r) => r.items) });
  if (q.isLoading) return <Skeleton lines={3} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const list = q.data!;
  const newest = new Map<string, number>();
  for (const p of list) if (!newest.has(p.studentId)) newest.set(p.studentId, p.id); // newest first
  const rank = (p: ClassPayment) => ['stopped', 'late', 'allowed', 'waiting', 'paid'].indexOf(p.state);
  const now = list.filter((p) => p.state !== 'paid' || newest.get(p.studentId) === p.id).sort((x, y) => rank(x) - rank(y));
  const old = list.filter((p) => !now.includes(p));
  return (
    <div className="stack">
      <div className="row-actions"><span className="muted small">{w.waitingHint}</span><span className="grow" /><RuleButton setting="times.academy_invoice_day" /></div>
      {now.length === 0 ? <p className="muted">{w.noneYet}</p> : <ul className="pay-list">{now.map((p) => <PaymentRow key={p.id} p={p} onOpen={() => onOpenStudent(p.studentId)} />)}</ul>}
      {old.length > 0 && <details><summary>{w.more(old.length)}</summary><ul className="pay-list">{old.map((p) => <PaymentRow key={p.id} p={p} />)}</ul></details>}
    </div>
  );
}

/** On the training team's first screen: whose payment is waiting, the stopped ones first. Nothing when nobody's is. */
export function WaitingPayments({ onOpen }: { onOpen: (studentId: string, classId: string) => void }) {
  const w = useClassPay();
  const { t } = useT();
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['training', 'payments', 'waiting'], queryFn: () => api.get<{ items: ClassPayment[] }>('/api/app/training/payments').then((r) => r.items), refetchInterval: 120_000 });
  const list = q.data || [];
  if (q.error) return <Card title={w.waiting}><AppError error={q.error} onRetry={() => q.refetch()} /></Card>;
  if (!list.length) return null;
  return (
    <Card title={w.waiting} count={list.length}>
      <ul className="pay-list">{(all ? list : list.slice(0, 5)).map((p) => <PaymentRow key={p.id} p={p} showClass onOpen={() => onOpen(p.studentId, p.classId)} />)}</ul>
      {!all && list.length > 5 && <button type="button" className="btn btn-sm btn-ghost" onClick={() => setAll(true)}>{t.showAll(list.length)}</button>}
    </Card>
  );
}

// A registration fee on its way: "the student says they paid" is one thing, "accounting confirmed it" another
// (backend crm/fee_state.go). The badge and buttons here are the same on the card, the accountants' list and the homes.
import { useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, Check, Clock, Wallet } from 'lucide-react';
import { api } from '../api';
import { useFeeText } from '../feeText';
import { useFT } from '../flowText';
import { useT } from '../i18n';
import { money, shortDate, usePortal, type Me, type Row } from '../lib';
import { moveProblem } from '../moves';
import { canConfirmFeeOn } from '../../shared/perms';
import { todayIn } from '../../shared/dates';
import { Badge, Callout, Modal, useToast } from './ui';
import { useOpenRecord } from './RecordView';

export interface FeeNote { saidAt?: string; saidBy?: string; deferred?: boolean; due?: string | null; note?: string; since?: string; credit?: number }

export const FEE_STAGES: Record<number, { fee: string; won: string }> = {
  5: { fee: 'C5:PREPAYMENT_INVOICE', won: 'C5:WON' }, 7: { fee: 'C7:EXECUTING', won: 'C7:WON' }, 9: { fee: 'C9:PREPAYMENT_INVOICE', won: 'C9:WON' },
};

/** A small label for lists: the student says they paid, or went ahead unpaid. */
export function FeeBadge({ fee }: { fee?: FeeNote }) {
  const w = useFeeText();
  const ft = useFT();
  const { lang } = useT();
  if (fee?.saidAt) return <Badge tone="info" title={fee.saidBy ? w.saidBy(fee.saidBy, shortDate(fee.saidAt, lang)) : w.saidApp(shortDate(fee.saidAt, lang))}><Wallet size={12} /> {w.said}</Badge>;
  return fee?.deferred ? <Badge tone="danger" title={fee.note}><Wallet size={12} /> {ft.unpaid}</Badge> : null;
}

function useFeeAction(id: number) {
  const qc = useQueryClient();
  const toast = useToast();
  const { t } = useT();
  const portal = usePortal().data;
  const [busy, setBusy] = useState(false);
  const run = async (path: string, body: unknown, ok: string) => {
    setBusy(true);
    try {
      await api.post(`/api/flow/deal/${id}/${path}`, body);
      toast(ok);
      for (const k of [['record', 2, id], ['extras', 2, id], ['records'], ['fee-unpaid']]) qc.invalidateQueries({ queryKey: k });
      setBusy(false);
      return true;
    } catch (e) { toast(moveProblem(e, portal, t), 'error'); setBusy(false); return false; }
  };
  return { busy, run };
}

/** "Not in the account": the consultant hears of it and the student can say it again. */
export function NotFoundButton({ id }: { id: number }) {
  const w = useFeeText();
  const [ask, setAsk] = useState(false);
  const [note, setNote] = useState('');
  const { busy, run } = useFeeAction(id);
  return <>
    <button className="btn btn-sm btn-ghost" onClick={(e) => { e.stopPropagation(); setAsk(true); }}>{w.notFound}</button>
    {ask && <Modal title={w.notFound} size="sm" onClose={() => setAsk(false)} footer={<>
      <button className="btn" onClick={() => setAsk(false)}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={busy} onClick={async () => { if (await run('fee-said', { said: false, note }, w.notFoundDone)) setAsk(false); }}>{w.send}</button></>}>
      <div className="stack"><p>{w.notFoundAsk}</p>
        <label className="form-row"><span className="form-label">{w.notFoundWhy}</span><textarea rows={2} autoFocus value={note} onChange={(e) => setNote(e.target.value)} /></label></div>
    </Modal>}
  </>;
}

/** Who said it and what happens now, with "the student says they paid" for a student without the app. */
export function FeeSaid({ r, me, fee }: { r: { id: number; canEdit: boolean; assignedById?: number | null }; me: Me; fee?: FeeNote }) {
  const w = useFeeText();
  const { lang } = useT();
  const { busy, run } = useFeeAction(r.id);
  const [ask, setAsk] = useState(false);
  const confirms = canConfirmFeeOn(me.persona, r);
  if (fee?.saidAt) {
    return (
      <Callout tone="info" icon={<Wallet size={18} />} title={w.said}
        action={confirms ? <NotFoundButton id={r.id} /> : r.canEdit && <button className="link-btn" disabled={busy} onClick={() => run('fee-said', { said: false }, w.takenBack)}>{w.takeBack}</button>}>
        {fee.saidBy ? w.saidBy(fee.saidBy, shortDate(fee.saidAt, lang)) : w.saidApp(shortDate(fee.saidAt, lang))}. {confirms ? w.saidYou : w.saidWait}
      </Callout>
    );
  }
  return (
    <>
      {!confirms && <p className="muted small">{w.waitingHint}</p>}
      {r.canEdit && me.persona.role !== 'accountant' && <button className="btn" disabled={busy} onClick={() => setAsk(true)}>{w.sayPaid}</button>}
      {ask && <Modal title={w.sayPaid} size="sm" onClose={() => setAsk(false)} footer={<>
        <button className="btn" onClick={() => setAsk(false)}>{w.cancel}</button>
        <button className="btn btn-primary" disabled={busy} onClick={async () => { if (await run('fee-said', { said: true }, w.saidDone)) setAsk(false); }}>{w.send}</button></>}>
        <p>{w.sayPaidAsk}</p>
      </Modal>}
    </>
  );
}

/** Going on before the student pays: any consultant may, with what they agreed. */
export function DeferDialog({ id, onClose, onDone }: { id: number; onClose: () => void; onDone?: () => void }) {
  const ft = useFT();
  const w = useFeeText();
  const { t } = useT();
  const { busy, run } = useFeeAction(id);
  const [note, setNote] = useState('');
  const [due, setDue] = useState('');
  return (
    <Modal title={ft.continueUnpaidTitle} onClose={onClose} size="md" footer={<>
      <button className="btn" onClick={onClose}>{t.cancel}</button>
      <button className="btn btn-primary" disabled={busy || !note.trim()} onClick={async () => { if (await run('defer-fee', { note, due }, ft.unpaid)) { onClose(); onDone?.(); } }}>{ft.continueBtn}</button></>}>
      <div className="stack">
        <p>{ft.continueUnpaidHint}</p>
        <label className="form-row"><span className="form-label">{ft.agreement}</span><textarea rows={3} value={note} onChange={(e) => setNote(e.target.value)} autoFocus /></label>
        <label className="form-row"><span className="form-label">{ft.payBy}</span><input type="date" value={due} onChange={(e) => setDue(e.target.value)} /></label>
        <Callout tone="warning">{w.tellsThem}</Callout>
      </div>
    </Modal>
  );
}

function PaidButton({ id }: { id: number }) {
  const w = useFeeText();
  const [ask, setAsk] = useState(false);
  const { busy, run } = useFeeAction(id);
  return <>
    <button className="btn btn-sm btn-primary" onClick={(e) => { e.stopPropagation(); setAsk(true); }}><Check size={14} /> {w.confirm}</button>
    {ask && <Modal title={w.confirm} size="sm" onClose={() => setAsk(false)} footer={<>
      <button className="btn" onClick={() => setAsk(false)}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={busy} onClick={async () => { if (await run('fee-paid', { date: todayIn('Asia/Ulaanbaatar') }, w.confirmed)) setAsk(false); }}>{w.confirm}</button></>}>
      <p>{w.confirmAsk}</p></Modal>}
  </>;
}

/** The fee on a D2 Mongolia or D4 card (Seoul's is in StudentFlow.tsx). */
export function FeePanel({ r, me, fee }: { r: { id: number; entityTypeId: number; categoryId: number; stageId: string; canEdit: boolean; assignedById?: number | null }; me: Me; fee?: FeeNote }) {
  const ft = useFT();
  const w = useFeeText();
  const [defer, setDefer] = useState(false);
  const at = FEE_STAGES[r.categoryId];
  if (r.entityTypeId !== 2 || !at || r.categoryId === 9) return null;
  if (r.stageId === at.won) {
    return fee?.deferred ? (
      <Callout tone="danger" icon={<Wallet size={18} />} title={ft.unpaid} action={canConfirmFeeOn(me.persona, r) && <PaidButton id={r.id} />}>
        {ft.unpaidSince(fee.since || '', fee.due)}{fee.note ? ` · ${fee.note}` : ''}
        <FeeSaid r={r} me={me} fee={fee} />
      </Callout>
    ) : null;
  }
  if (r.stageId !== at.fee) return null;
  return (
    <section className="fee-panel">
      {!fee?.saidAt && <b><Clock size={15} /> {w.waiting}</b>}
      <FeeSaid r={r} me={me} fee={fee} />
      {r.canEdit && me.persona.role !== 'accountant' && <button className="btn btn-ghost" onClick={() => setDefer(true)}>{ft.continueUnpaid} <ArrowRight size={14} /></button>}
      {defer && <DeferDialog id={r.id} onClose={() => setDefer(false)} />}
    </section>
  );
}

/** Students who went on before paying, on the managers' and accountants' home. Nothing when there are none. */
export function UnpaidList({ me }: { me: Me }) {
  const w = useFeeText();
  const { lang } = useT();
  const open = useOpenRecord();
  const q = useQuery({ queryKey: ['fee-unpaid', `${me.persona.bitrixUserId}:${me.persona.viewAs?.label || ''}`], queryFn: () => api.get<{ rows: (Row & { fee?: FeeNote })[] }>('/api/flow/unpaid'), refetchInterval: 300_000 });
  const rows = q.data?.rows || [];
  if (!rows.length) return null;
  const today = todayIn('Asia/Ulaanbaatar');
  const amount = (r: Row): ReactNode => Number(r.opportunity) > 0 && <b className="tnum">{money(`${r.opportunity}|${r.currencyId || ''}`)}</b>;
  return (
    <section className="home-sec" aria-labelledby="sec-unpaid">
      <header className="home-sec-head"><h2 id="sec-unpaid"><Wallet size={16} /> {w.unpaidTitle} <span className="count">{rows.length}</span></h2><p>{w.unpaidHint}</p></header>
      <div className="home-sec-body">
        {rows.map((r) => (
          <div key={r.key} className="fu-row">
            <div className="fu-main"><button type="button" className="fu-name" onClick={() => open(r)}>{r.title}</button>
              {r.fee?.note && <span className="muted small" title={r.fee.note}>{r.fee.note}</span>}</div>
            {amount(r)}
            {r.fee?.saidAt ? <FeeBadge fee={r.fee} /> : r.fee?.due && <Badge tone={r.fee.due < today ? 'danger' : 'neutral'}>{r.fee.due < today ? w.late(shortDate(r.fee.due, lang)) : w.due(shortDate(r.fee.due, lang))}</Badge>}
            {canConfirmFeeOn(me.persona, r) ? <PaidButton id={r.id} /> : <button className="btn btn-sm" onClick={() => open(r)}>{w.open}</button>}
          </div>
        ))}
      </div>
    </section>
  );
}

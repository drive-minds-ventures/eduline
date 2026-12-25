// A service beside the contract (course, flight, pick-up, refund, visa through Seoul, application fee): its line, its form
// and the money steps on it. Used on the student's card and on the pages of those who handle the money.
import { useRef, useState, type ReactNode } from 'react';
import { useMutation } from '@tanstack/react-query';
import { Banknote, Check, Paperclip, Pencil, Undo2 } from 'lucide-react';
import type { StudentServiceInput } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { money, shortDate } from '../lib';
import { errText, isoToday, receiptHref, useJourneyRefresh, type Service } from '../journey';
import { useJT } from '../journeyText';
import { Badge, Modal, useToast } from './ui';

export type Kind = Service['kind'];
const TONE = { wanted: 'warning', doing: 'brand', done: 'success', cancelled: 'neutral' } as const;
export const sumOf = (s: Service) => (s.amount === null ? '' : money(`${s.amount}|${s.currency}`));
/** A landing as Seoul reads it: "2027-02-20 14:35". */
export const landing = (iso: string) => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Seoul', dateStyle: 'short', timeStyle: 'short' }).format(new Date(iso));

/** One question before something that money or other people depend on, with what follows from it. */
export function AskDialog({ title, text, ok, danger, busy, blocked, onOk, onClose, children }: {
  title: string; text?: ReactNode; ok: string; danger?: boolean; busy?: boolean; blocked?: boolean; onOk: () => void; onClose: () => void; children?: ReactNode;
}) {
  const j = useJT();
  return (
    <Modal title={title} size="sm" onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{j.cancel}</button><button className={`btn ${danger ? 'btn-danger' : 'btn-primary'}`} disabled={busy || blocked} onClick={onOk}>{ok}</button></>}>
      <div className="stack">{text && <p>{text}</p>}{children}</div>
    </Modal>
  );
}

/** Runs one change, says how it went, and shows it everywhere. */
export function useChange(done?: string) {
  const toast = useToast();
  const refresh = useJourneyRefresh();
  return useMutation({ mutationFn: (run: () => Promise<unknown>) => run(), onSuccess: () => { if (done) toast(done); refresh(); }, onError: (e) => { toast(errText(e), 'error'); refresh(); } });
}

export interface Rights { canEdit: boolean; canConfirm: string[]; ownStudent: boolean; canPay: boolean; money: boolean }

/** A service's line: what it is, where it stands, its money, and the one thing this person can do next. */
export function ServiceLine({ s, rights, title, onEdit }: { s: Service; rights: Rights; title?: ReactNode; onEdit?: () => void }) {
  const j = useJT();
  const change = useChange(j.saved);
  const { lang } = useT();
  const file = useRef<HTMLInputElement>(null);
  const [ask, setAsk] = useState<'confirm' | 'back' | 'pay' | null>(null);
  const [why, setWhy] = useState('');
  const [on, setOn] = useState(isoToday());
  const run = (path: string, body: unknown) => change.mutate(() => api.post(`/api/services/${s.id}/${path}`, body), { onSettled: () => setAsk(null) });
  const attach = (f?: File) => { if (!f) return; const b = new FormData(); b.append('file', f); change.mutate(() => api.post(`/api/services/${s.id}/receipt`, b)); };
  const live = s.status !== 'cancelled';
  const mayConfirm = rights.canConfirm.includes(s.currency) && !rights.ownStudent;
  const hasMoney = rights.money && !!s.amount;
  const facts = [s.arrivesAt && landing(s.arrivesAt), s.flightNo, shortDate(s.onDate, lang), s.paidOutOn && j.paidUni(shortDate(s.paidOutOn, lang)), s.note].filter(Boolean);
  const receipt = rights.money && live && s.kind !== 'pickup';
  return (
    <div className={`jsvc ${live ? '' : 'jsvc-off'}`}>
      <div className="jsvc-main">
        <span className="jsvc-name"><b>{title ?? j.kind[s.kind]}</b> <Badge tone={TONE[s.status]}>{j.status[s.status]}</Badge>{s.free && <Badge tone="success">{j.free}</Badge>}</span>
        {facts.length > 0 && <span className="muted small">{facts.join(' · ')}</span>}
        {rights.money && live && s.kind !== 'pickup' && (
          <span className="jsvc-money small">
            {hasMoney ? <b className="tnum">{sumOf(s)}</b> : <span className="muted">{j.noAmount}</span>}
            {hasMoney && (s.confirmedAt ? <span className="text-success"><Check size={13} /> {j.confirmed(s.confirmedBy)}</span> : <span className="muted">{j.waitsMoney}</span>)}
            {s.kind === 'app_fee' && s.confirmedAt && !s.paidOutOn && <span className="muted">{j.waitsPay}</span>}
            {s.receipt && <a className="link-btn" href={receiptHref(s)} target="_blank" rel="noreferrer"><Paperclip size={13} /> {j.receipt}</a>}
            {receipt && (rights.canEdit || mayConfirm || rights.canPay) && <button type="button" className="link-btn" disabled={change.isPending} onClick={() => file.current?.click()}>{!s.receipt && <Paperclip size={13} />} {s.receipt ? j.replaceReceipt : j.addReceipt}</button>}
          </span>
        )}
      </div>
      <div className="row-actions">
        {live && hasMoney && !s.confirmedAt && mayConfirm && <button className="btn btn-sm btn-primary" onClick={() => setAsk('confirm')}><Banknote size={14} /> {s.kind === 'refund' ? j.confirmRefund : j.confirm}</button>}
        {live && s.kind === 'app_fee' && s.confirmedAt && !s.paidOutOn && rights.canPay && <button className="btn btn-sm btn-primary" onClick={() => setAsk('pay')}>{j.payUni}</button>}
        {live && s.confirmedAt && !s.paidOutOn && mayConfirm && <button className="icon-btn" title={j.unconfirm} aria-label={j.unconfirm} onClick={() => setAsk('back')}><Undo2 size={16} /></button>}
        {onEdit && rights.canEdit && <button className="icon-btn" title={j.edit} aria-label={`${j.edit}: ${j.kind[s.kind]}`} onClick={onEdit}><Pencil size={16} /></button>}
      </div>
      <input ref={file} type="file" hidden accept="application/pdf,image/*" onChange={(e) => { attach(e.target.files?.[0]); e.target.value = ''; }} />
      {ask === 'confirm' && <AskDialog title={j.confirmTitle} text={j.confirmText(s.student || j.kind[s.kind], sumOf(s))} ok={s.kind === 'refund' ? j.confirmRefund : j.confirm} busy={change.isPending} onClose={() => setAsk(null)} onOk={() => run('confirm', { confirmed: true })} />}
      {ask === 'back' && <AskDialog title={j.unconfirm} ok={j.unconfirm} danger busy={change.isPending} blocked={!why.trim()} onClose={() => setAsk(null)} onOk={() => run('confirm', { confirmed: false, reason: why })}>
        <label className="form-row"><span className="form-label">{j.why}</span><textarea rows={2} autoFocus value={why} onChange={(e) => setWhy(e.target.value)} /></label></AskDialog>}
      {ask === 'pay' && <AskDialog title={j.payUniTitle} text={j.payUniText} ok={j.payUni} busy={change.isPending} blocked={!on} onClose={() => setAsk(null)} onOk={() => run('paid-out', { date: on })}>
        <label className="form-row"><span className="form-label">{j.date}</span><input type="date" value={on} onChange={(e) => setOn(e.target.value)} /></label></AskDialog>}
    </div>
  );
}

const KINDS: Kind[] = ['pickup', 'flight', 'course', 'refund', 'visa_seoul', 'other'];
const AREAS = ['seoul', 'gyeonggi', 'other'] as const;
const STATUSES = ['wanted', 'doing', 'done'] as const;
/** The money a kind is usually in: what is paid in Mongolia in tögrög, in Korea in won. */
const currencyOf = (k: Kind): Service['currency'] => (k === 'visa_seoul' || k === 'app_fee' || k === 'refund' ? 'KRW' : 'MNT');

/** Add a service (first the kind, then only what that kind needs), or change one. */
export function ServiceForm({ at, s, kind: given, kinds = KINDS, rights, fee, d4, onClose }: {
  at: { entityTypeId: number; id: number }; s?: Service; kind?: Kind; kinds?: Kind[]; rights: Rights; fee?: number; d4?: boolean; onClose: () => void;
}) {
  const j = useJT();
  const change = useChange(j.saved);
  const [kind, setKind] = useState<Kind | undefined>(s?.kind || given);
  const [status, setStatus] = useState<Service['status']>(s?.status || 'wanted');
  const [amount, setAmount] = useState(s?.amount != null ? String(s.amount) : given === 'visa_seoul' && fee ? String(fee) : '');
  const [currency, setCurrency] = useState<Service['currency']>(s?.currency || currencyOf(given || 'course'));
  const [onDate, setOnDate] = useState(s?.onDate || '');
  const [note, setNote] = useState(s?.note || '');
  const [flightNo, setFlightNo] = useState(s?.flightNo || '');
  const [arrives, setArrives] = useState(s?.arrivesAt ? landing(s.arrivesAt).replace(' ', 'T') : '');
  const [area, setArea] = useState<Service['area']>(s?.area || '');
  const [cancelling, setCancelling] = useState(false);
  const pickup = kind === 'pickup';
  const sum = Number(amount.replace(/[\s,]/g, ''));
  const badSum = amount.trim() !== '' && (Number.isNaN(sum) || sum < 0);
  const locked = !!s?.confirmedAt;
  const choose = (k: Kind) => { setKind(k); setCurrency(currencyOf(k)); setAmount(k === 'visa_seoul' && fee ? String(fee) : ''); };
  const save = (next?: Service['status']) => {
    const body: StudentServiceInput = { status: next || status, note };
    if (pickup) Object.assign(body, { flightNo, arrivesAt: arrives ? `${arrives}:00+09:00` : '', area });
    else {
      body.onDate = onDate;
      if (rights.money && !locked) Object.assign(body, amount.trim() ? { amount: sum, currency } : { clearAmount: true, currency });
    }
    change.mutate(() => (s ? api.patch(`/api/services/${s.id}`, body) : api.post('/api/services', { ...body, kind, entityTypeId: at.entityTypeId, itemId: at.id })), { onSuccess: onClose });
  };
  if (!kind) {
    return (
      <Modal title={j.addTitle} size="sm" onClose={onClose}>
        <div className="jkinds">
          {kinds.map((k) => <button key={k} type="button" className="jkind" onClick={() => choose(k)}><b>{j.kind[k]}</b><span className="muted small">{j.kindHint[k]}</span></button>)}
        </div>
      </Modal>
    );
  }
  if (cancelling) return <AskDialog title={`${j.cancelService}: ${j.kind[kind]}`} text={j.cancelText} ok={j.cancelService} danger busy={change.isPending} onClose={() => setCancelling(false)} onOk={() => save('cancelled')} />;
  return (
    <Modal title={j.kind[kind]} size="sm" onClose={onClose}
      footer={<>
        {s && s.status !== 'cancelled' && !locked && <button className="btn btn-ghost" onClick={() => setCancelling(true)}>{j.cancelService}</button>}
        <button className="btn" onClick={onClose}>{j.cancel}</button><button className="btn btn-primary" disabled={change.isPending || badSum} onClick={() => save()}>{j.save}</button></>}>
      <div className="stack">
        {pickup ? (
          <>
            <label className="form-row"><span className="form-label">{j.arrives}</span><input type="datetime-local" value={arrives} onChange={(e) => setArrives(e.target.value)} /><span className="muted small">{j.later}</span></label>
            <label className="form-row"><span className="form-label">{j.flightNo}</span><input value={flightNo} maxLength={40} placeholder="OM301" onChange={(e) => setFlightNo(e.target.value)} /></label>
            <div className="form-row"><span className="form-label">{j.area}</span>
              <div className="chips-pick">{AREAS.map((a) => <button key={a} type="button" aria-pressed={area === a} className={`choice-btn ${area === a ? 'on' : ''}`} onClick={() => setArea(area === a ? '' : a)}>{j.areas[a]}</button>)}</div>
              {d4 && <span className="muted small">{j.areaHint}</span>}
            </div>
          </>
        ) : (
          <>
            {rights.money && (
              <div className="form-row"><span className="form-label" id="svc-amount">{j.amount}</span>
                <div className="jsum"><input inputMode="decimal" aria-labelledby="svc-amount" aria-invalid={badSum} disabled={locked} value={amount} onChange={(e) => setAmount(e.target.value)} />
                  <select aria-label={j.amount} disabled={locked} value={currency} onChange={(e) => setCurrency(e.target.value as Service['currency'])}><option value="MNT">₮</option><option value="KRW">₩</option></select></div>
                {locked && <span className="muted small">{j.confirmed(s!.confirmedBy)}</span>}
              </div>
            )}
            <label className="form-row"><span className="form-label">{j.date}</span><input type="date" value={onDate} onChange={(e) => setOnDate(e.target.value)} /></label>
          </>
        )}
        {s && !(pickup && s.runId) && (
          <div className="form-row"><span className="form-label">{j.statusLabel}</span>
            <div className="chips-pick">{STATUSES.map((x) => <button key={x} type="button" aria-pressed={status === x} className={`choice-btn ${status === x ? 'on' : ''}`} onClick={() => setStatus(x)}>{j.status[x]}</button>)}</div>
          </div>
        )}
        <label className="form-row"><span className="form-label">{j.note}</span><textarea rows={2} value={note} onChange={(e) => setNote(e.target.value)} /></label>
      </div>
    </Modal>
  );
}

/** What each person's own lists allow: everything on the pages for the money is theirs to confirm or pay. */
export const MONEY_PAGE: Rights = { canEdit: false, canConfirm: ['KRW', 'MNT'], ownStudent: false, canPay: true, money: true };

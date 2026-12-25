// Changing a Seoul student's schools once the contract is out. Before any application is sent the student pays or gets
// back the difference; after that the deal is locked, and other schools need a separate contract
// (backend crm/school_change.go works out the money and refuses the rest).
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, FilePlus2, Lock, Shuffle } from 'lucide-react';
import { api } from '../api';
import { DEAL_SLOTS } from '../../shared/krflow';
import { fieldDef, money, usePortal } from '../lib';
import { useSwapText } from '../swapText';
import { FieldInput } from './Field';
import { useOpenRecord, useRefresh, type Rec } from './RecordView';
import { Callout, Modal, Skeleton, useToast } from './ui';

interface Plan { schools: { slot: number; itemId: number; name: string; sent: boolean }[]; locked: boolean; fee: number; paid: number }
interface Money { fee: number; paid: number; difference: number }

const won = (n: number) => money(`${n}|KRW`);

/** What is paid already against a changed contract's fee: what is left to pay, or goes back. */
export function feeLeft(total: number, credit = 0) {
  return { due: Math.max(0, total - credit), back: Math.max(0, credit - total) };
}

export function FeeCredit({ total, credit }: { total: number; credit?: number }) {
  const w = useSwapText();
  if (!credit) return null;
  const { due, back } = feeLeft(total, credit);
  return <dl className="swap-money"><div><dt>{w.paidBefore}</dt><dd>{won(credit)}</dd></div>
    <div className="swap-sum"><dt>{back ? w.giveBack : w.left}</dt><dd>{won(back || due)}</dd></div></dl>;
}

export function ChangeSchoolButton({ r }: { r: Rec }) {
  const w = useSwapText();
  const [open, setOpen] = useState(false);
  if (!r.canEdit) return null;
  return <>
    <button className="btn btn-sm" onClick={() => setOpen(true)}><Shuffle size={14} /> {w.change}</button>
    {open && <ChangeSchool r={r} onClose={() => setOpen(false)} />}
  </>;
}

function ChangeSchool({ r, onClose }: { r: Rec; onClose: () => void }) {
  const w = useSwapText();
  const portal = usePortal().data;
  const toast = useToast();
  const refresh = useRefresh(r);
  const qc = useQueryClient();
  const url = `/api/flow/deal/${r.id}/swap`;
  const q = useQuery({ queryKey: ['swap', r.id], queryFn: () => api.get<Plan>(url), gcTime: 0 });
  const [pick, setPick] = useState<Record<string, string>>({}); // the row → the school that comes instead ('' = later)
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const plan = q.data;
  const key = (s: Plan['schools'][number]) => `${s.slot}:${s.itemId}`;
  const picked = plan?.schools.filter((s) => key(s) in pick) || [];
  const body = {
    slots: picked.filter((s) => s.slot).map((s) => s.slot), items: picked.filter((s) => !s.slot).map((s) => s.itemId),
    schools: Object.fromEntries(picked.filter((s) => s.slot && pick[key(s)]).map((s) => [String(s.slot), pick[key(s)]])),
  };
  const cost = useQuery({ queryKey: ['swap', r.id, body], enabled: picked.length > 0 && !plan?.locked, gcTime: 0, placeholderData: (old) => old,
    queryFn: () => api.post<Money>(url, { ...body, preview: true }) });
  const toggle = (k: string) => setPick((p) => { const { [k]: was, ...rest } = p; return was === undefined ? { ...p, [k]: '' } : rest; });
  const submit = async () => {
    setBusy(true);
    try {
      await api.post(url, { ...body, reason });
      toast(w.done); refresh();
      qc.invalidateQueries({ queryKey: ['extras', 2, r.id] }); qc.invalidateQueries({ queryKey: ['kr-followups'] });
      onClose();
    } catch (e) { toast((e as Error).message, 'error'); setBusy(false); }
  };
  const m = cost.data;
  return (
    <Modal title={w.title} size="md" onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{plan?.locked ? w.close : w.cancel}</button>
      {plan && !plan.locked && plan.schools.length > 0 && <button className="btn btn-primary" disabled={busy || !picked.length || !reason.trim() || cost.isFetching || !m} onClick={submit}>{w.change}</button>}</>}>
      {q.isLoading ? <Skeleton lines={3} /> : q.error || !plan ? <Callout tone="danger">{(q.error as Error)?.message}</Callout> : (
        <div className="stack">
          {plan.locked && <Callout tone="warning" icon={<Lock size={18} />} title={w.lockedTitle}>{w.locked}<p className="small">{w.lockedNext}</p></Callout>}
          {!plan.schools.length ? <p className="muted">{w.none}</p> : <>
            {!plan.locked && <span className="form-label">{w.pick}</span>}
            <ul className="swap-list">
              {plan.schools.map((s) => {
                const k = key(s);
                const on = k in pick;
                const def = s.slot ? fieldDef(portal, 2, DEAL_SLOTS[s.slot - 1].school) : undefined;
                return (
                  <li key={k} className={on ? 'on' : ''}>
                    {plan.locked ? <div className="swap-row"><span>{s.name}</span>{s.sent && <span className="badge badge-neutral">{w.sent}</span>}</div>
                      : <button type="button" className="swap-row" aria-pressed={on} onClick={() => toggle(k)}><span className="check-box">{on && <Check size={13} strokeWidth={3} />}</span><span>{s.name}</span></button>}
                    {on && def && <div className="form-row"><span className="form-label">{w.instead}</span>
                      <FieldInput def={def} at={{ et: 2, code: DEAL_SLOTS[s.slot - 1].school, category: r.categoryId }} value={pick[k]} onChange={(v) => setPick({ ...pick, [k]: String((Array.isArray(v) ? v[0] : v) ?? '') })} />
                      {!pick[k] && <span className="muted small">{w.insteadHint}</span>}</div>}
                  </li>
                );
              })}
            </ul>
            {picked.length > 0 && <>
              {cost.error ? <Callout tone="danger">{(cost.error as Error).message}</Callout> : !m ? <Skeleton lines={2} /> : (
                <dl className="swap-money" aria-live="polite">
                  <div><dt>{w.fee}</dt><dd>{won(m.fee)}</dd></div>
                  {m.paid > 0 && <div><dt>{w.paid}</dt><dd>{won(m.paid)}</dd></div>}
                  <div className="swap-sum"><dt>{m.difference > 0 ? (m.paid ? w.pays : w.owes) : m.difference < 0 ? w.back : w.same}</dt><dd>{m.difference ? won(Math.abs(m.difference)) : ''}</dd></div>
                  {picked.some((s) => !pick[key(s)]) && <p className="muted small">{w.notFinal}</p>}
                </dl>
              )}
              <label className="form-row"><span className="form-label">{w.why}</span><textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} /></label>
              <Callout tone="warning">{w.after}</Callout>
            </>}
          </>}
        </div>
      )}
    </Modal>
  );
}

/** Every school said no, or the student turned the offers down: other schools need a separate deal and contract. */
export function NewContractButton({ r }: { r: Rec }) {
  const w = useSwapText();
  const toast = useToast();
  const refresh = useRefresh(r);
  const open = useOpenRecord();
  const qc = useQueryClient();
  const [ask, setAsk] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    try {
      const { id } = await api.post<{ id: number }>(`/api/flow/deal/${r.id}/new-contract`, { reason });
      toast(w.opened); refresh();
      qc.invalidateQueries({ queryKey: ['extras', 2, r.id] }); qc.invalidateQueries({ queryKey: ['kr-followups'] });
      setAsk(false);
      open({ entityTypeId: 2, id });
    } catch (e) { toast((e as Error).message, 'error'); setBusy(false); }
  };
  return <>
    <button className="btn btn-sm btn-primary" onClick={() => setAsk(true)}><FilePlus2 size={14} /> {w.newContract}</button>
    {ask && <Modal title={w.newTitle} size="sm" onClose={() => setAsk(false)} footer={<>
      <button className="btn" onClick={() => setAsk(false)}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={busy} onClick={submit}>{w.open}</button></>}>
      <div className="stack"><p>{w.newBody}</p>
        <label className="form-row"><span className="form-label">{w.note}</span><textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} /></label></div>
    </Modal>}
  </>;
}

/** The two deals of a student who applied again point at each other. */
export function OtherContract({ next, from }: { next?: number; from?: number }) {
  const w = useSwapText();
  const open = useOpenRecord();
  const id = next || from;
  if (!id) return null;
  return <Callout tone="info" icon={<FilePlus2 size={18} />} title={next ? w.hasNext : w.hasFrom}
    action={<button className="btn btn-sm" onClick={() => open({ entityTypeId: 2, id })}>{next ? w.goNext : w.goFrom}</button>} />;
}

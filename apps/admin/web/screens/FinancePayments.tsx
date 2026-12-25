// The cash report (Орсон, гарсан мөнгө): money that actually moved, by the day it moved, beside the income report
// (which stays by signing date). Fees confirmed in the dashboard, paid budget requests and paid payrolls land here by
// themselves; accountants record the rest (fees paid in Mongolia, refunds, other) and void wrong lines with a reason.
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Ban, Plus } from 'lucide-react';
import { api, qs } from '../api';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Segmented, Skeleton, useToast } from '../components/ui';
import { useFin } from '../financeText';
import { cashByMethod } from '../cfo';
import { F, PAY_METHODS, branchCurrency, branchToday, fmt, saveXlsx, type Branch, type PayMethod, type FinMe, type Payment, type PaymentTotal } from '../finance';

function useRun() {
  const qc = useQueryClient();
  const toast = useToast();
  const f = useFin();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true); setErr(null);
    try { await fn(); qc.invalidateQueries({ queryKey: ['fin'] }); toast(f.done); return true; } catch (e) { setErr(e); return false; } finally { setBusy(false); }
  };
  return { busy, err, run };
}

export function CashReport({ method, me, from, to, branch, subtitle }: { method: string; me: FinMe; from: string; to: string; branch: string; subtitle: string }) {
  const f = useFin();
  const [voided, setVoided] = useState(false);
  const [adding, setAdding] = useState(false);
  const [voiding, setVoiding] = useState<Payment | null>(null);
  const books = (b: string) => me.access.admin || me.access.accountant.includes(b as Branch);
  const canAdd = me.access.admin || me.access.accountant.length > 0;
  const q = useQuery({
    refetchInterval: 15000,
    queryKey: ['fin', 'payments', from, to, branch, voided],
    queryFn: () => api.get<{ rows: Payment[]; totals: PaymentTotal[]; names: Record<string, string> }>(`${F}/payments?${qs({ from, to, branch, voided: voided ? '1' : undefined })}`),
  });
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const rows = (q.data?.rows || []).filter(p => !method || p.method === method);
  const totals = method ? cashByMethod(rows) : q.data?.totals || [];
  const names = q.data?.names || {};
  const who = (id: string | null) => (id ? names[id] || '' : '');
  const signed = (p: Payment) => (p.direction === 'out' ? -p.amount : p.amount);
  const download = () => saveXlsx(`cash-${from}-${to}`, f.rep.cash, subtitle, [
    [f.colDate, f.colBranch, f.colDirection, f.colCategory, f.colDesc, f.payMethod, f.payRef, '№', 'Bitrix24', f.colAmount, f.colCurrency, f.payBy, f.payVoided],
    ...rows.map((p) => [p.paidOn, f.branch[p.branch], p.direction === 'in' ? f.payIn : f.payOut, f.payKind[p.kind] || p.kind, p.description, f.pm[p.method] || p.method,
      p.reference, p.invoiceRef ?? '', p.bitrixDealId ?? '', signed(p), p.currency, who(p.createdBy), p.voidedAt ? `${p.voidedAt.slice(0, 10)} ${p.voidReason}` : '']),
  ]);
  return (
    <div className="stack">
      <p className="muted">{f.cashSub}</p>
      <div className="stats stats-3">
        {totals.map((t) => (
          <div key={t.currency} className="stat"><div className="stat-top"><span className="stat-label">{f.payNet} · {t.currency}</span></div>
            <div className={`stat-value ${t.net < 0 ? 'fin-neg' : ''}`}>{fmt(t.net, t.currency)}</div>
            <div className="stat-hint">{f.payIn} {fmt(t.in, t.currency)} · {f.payOut} {fmt(t.out, t.currency)}</div></div>
        ))}
      </div>
      <div className="row-actions">
        <label className="check-row small"><input type="checkbox" checked={voided} onChange={(e) => setVoided(e.target.checked)} /> {f.payShowVoided}</label>
        <span className="grow" />
        {canAdd && <button className="btn" onClick={() => setAdding(true)}><Plus size={16} />{f.payAdd}</button>}
        <button className="btn btn-primary" disabled={!rows.length} onClick={download}>{f.download}</button>
      </div>
      <Card flush>
        {!rows.length ? <EmptyState /> : (
          <div className="table-wrap fin-scroll">
            <table className="table">
              <thead><tr><th>{f.colDate}</th><th>{f.colCategory}</th><th>{f.colDesc}</th><th>{f.payMethod}</th><th className="num">{f.colAmount}</th><th /></tr></thead>
              <tbody>{rows.map((p) => (
                <tr key={p.id} className={p.voidedAt ? 'muted fin-void' : ''}>
                  <td>{p.paidOn}</td>
                  <td>{f.payKind[p.kind] || p.kind}{p.branch && me.branches.length > 1 ? <span className="muted small"> · {f.branch[p.branch]}</span> : null}</td>
                  <td>{p.description}{p.bitrixDealId ? <span className="muted small"> · #{p.bitrixDealId}</span> : null}
                    {p.voidedAt && <div className="muted small">{f.payVoided}: {p.voidReason}</div>}</td>
                  <td className="small">{f.pm[p.method] || p.method}{p.invoiceRef && <div>№ {p.invoiceRef}</div>}{p.reference ? <span className="muted"> · {p.reference}</span> : null}</td>
                  <td className={`num ${p.direction === 'out' ? 'fin-neg' : ''}`}>{p.direction === 'out' ? '−' : ''}{fmt(p.amount, p.currency)}</td>
                  <td>{p.voidedAt ? <Badge>{f.payVoided}</Badge> : books(p.branch) && (
                    <button className="btn btn-sm btn-ghost" onClick={() => setVoiding(p)} aria-label={`${f.payVoid}: ${p.description}`}><Ban size={14} />{f.payVoid}</button>)}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </Card>
      {adding && <AddPayment me={me} onClose={() => setAdding(false)} />}
      {voiding && <VoidPayment p={voiding} onClose={() => setVoiding(null)} />}
    </div>
  );
}

function AddPayment({ me, onClose }: { me: FinMe; onClose: () => void }) {
  const f = useFin();
  const s = useRun();
  const branches: Branch[] = me.access.admin ? ['mn', 'kr'] : me.access.accountant;
  const [x, setX] = useState({
    branch: branches[0], direction: 'in' as 'in' | 'out', kind: 'fee' as 'fee' | 'refund' | 'other', amount: '', currency: branchCurrency(branches[0]) as string,
    paidOn: branchToday(branches[0]), method: 'bank' as PayMethod, reference: '', description: '', bitrixDealId: '', note: '',
  });
  const ok = Number(x.amount) > 0 && x.paidOn !== '';
  const save = async () => {
    const body = { ...x, amount: Number(x.amount), bitrixDealId: x.bitrixDealId ? Number(x.bitrixDealId) : null };
    if (await s.run(() => api.post(`${F}/payments`, body))) onClose();
  };
  return (
    <Modal title={f.payAdd} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={s.busy || !ok} onClick={save}>{f.save}</button></>}>
      <div className="stack">
        <Segmented value={x.direction} onChange={(d) => setX({ ...x, direction: d, kind: d === 'in' ? 'fee' : 'refund' })}
          options={[{ value: 'in', label: f.payIn }, { value: 'out', label: f.payOut }]} />
        <div className="form-grid">
          <label className="form-row"><span className="form-label">{f.colCategory}</span>
            <select value={x.kind} onChange={(e) => setX({ ...x, kind: e.target.value as typeof x.kind })}>
              {(['fee', 'refund', 'other'] as const).map((k) => <option key={k} value={k}>{f.payKind[k]}</option>)}</select></label>
          <label className="form-row"><span className="form-label">{f.colAmount}</span><input type="number" min={0} value={x.amount} onChange={(e) => setX({ ...x, amount: e.target.value })} /></label>
          <label className="form-row"><span className="form-label">{f.fCurrency}</span>
            <select value={x.currency} onChange={(e) => setX({ ...x, currency: e.target.value })}><option>MNT</option><option>KRW</option><option>USD</option></select></label>
          <label className="form-row"><span className="form-label">{f.colDate}</span><input type="date" value={x.paidOn} onChange={(e) => setX({ ...x, paidOn: e.target.value })} /></label>
          <label className="form-row"><span className="form-label">{f.payMethod}</span>
            <select value={x.method} onChange={(e) => setX({ ...x, method: e.target.value as typeof x.method })}>
              {PAY_METHODS.filter(Boolean).map((m) => <option key={m} value={m}>{f.pm[m]}</option>)}</select></label>
          <label className="form-row"><span className="form-label">{f.payRef}</span><input value={x.reference} onChange={(e) => setX({ ...x, reference: e.target.value })} /></label>
          {x.kind !== 'other' && <label className="form-row"><span className="form-label">{f.payDeal}</span>
            <input type="number" min={1} value={x.bitrixDealId} onChange={(e) => setX({ ...x, bitrixDealId: e.target.value })} /></label>}
          {branches.length > 1 && <label className="form-row"><span className="form-label">{f.colBranch}</span>
            <select value={x.branch} onChange={(e) => { const b = e.target.value as Branch; setX({ ...x, branch: b, currency: branchCurrency(b) }); }}>
              {branches.map((b) => <option key={b} value={b}>{f.branch[b]}</option>)}</select></label>}
        </div>
        <label className="form-row"><span className="form-label">{f.colDesc}</span><input value={x.description} onChange={(e) => setX({ ...x, description: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{f.payNote}</span><input value={x.note} onChange={(e) => setX({ ...x, note: e.target.value })} /></label>
        {!!s.err && <ErrorBox error={s.err} />}
      </div>
    </Modal>
  );
}

function VoidPayment({ p, onClose }: { p: Payment; onClose: () => void }) {
  const f = useFin();
  const s = useRun();
  const [reason, setReason] = useState('');
  return (
    <Modal title={f.payVoidTitle} size="sm" onClose={onClose} footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-danger" disabled={s.busy || !reason.trim()}
        onClick={async () => { if (await s.run(() => api.post(`${F}/payments/${p.id}/void`, { reason }))) onClose(); }}>{f.payVoid}</button></>}>
      <div className="stack">
        <p><b>{p.paidOn}</b> · {p.description} · <b className="tnum">{fmt(p.amount, p.currency)}</b></p>
        <label className="form-row"><span className="form-label">{f.payVoidReason}</span>
          <textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus /></label>
        <Callout tone="info">{f.payOwnHint}</Callout>
        {!!s.err && <ErrorBox error={s.err} />}
      </div>
    </Modal>
  );
}

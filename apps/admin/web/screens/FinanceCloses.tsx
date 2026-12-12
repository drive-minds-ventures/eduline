// Month close (Сар хаах), on the Reports tab. The branch's accountant closes the month after the newest closed one,
// once it has ended; only an admin reopens the newest closed month, with a reason. The server does the checks
// (month ended, in order, no draft payroll) and answers with the new state.
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Lock, LockOpen } from 'lucide-react';
import { api } from '../api';
import { Callout, Card, ErrorBox, Modal, Skeleton, useToast } from '../components/ui';
import { useFin } from '../financeText';
import { F, type MonthClose } from '../finance';

type Closes = { closes: MonthClose[]; names: Record<string, string> };

export function MonthCloses() {
  const f = useFin();
  const [acting, setActing] = useState<{ c: MonthClose; reopen: boolean } | null>(null);
  const q = useQuery({ queryKey: ['fin', 'closes'], queryFn: () => api.get<Closes>(`${F}/closes`) });
  if (q.isLoading) return <Skeleton lines={1} />;
  if (q.error) return <ErrorBox error={q.error} />;
  const closes = q.data?.closes || [];
  if (!closes.length) return null;
  const names = q.data?.names || {};
  return (
    <Card title={f.closeTitle}>
      <div className="stack">
        {closes.map((c) => (
          <div key={c.branch} className="row-actions">
            <span><b>{f.branch[c.branch]}</b> · {c.closedThrough ? f.closedThrough(c.closedThrough) : f.notClosed}
              {c.closedAt && <span className="muted small"> · {c.closedBy ? names[c.closedBy] || '' : ''} {c.closedAt.slice(0, 10)}</span>}</span>
            <span className="grow" />
            {c.canReopen && c.closedThrough && (
              <button className="btn btn-sm" onClick={() => setActing({ c, reopen: true })}><LockOpen size={14} />{f.reopenBtn(c.closedThrough)}</button>)}
            {c.canClose && (
              <button className="btn btn-sm btn-primary" onClick={() => setActing({ c, reopen: false })}><Lock size={14} />{f.closeBtn(c.nextToClose)}</button>)}
          </div>
        ))}
      </div>
      {acting && <CloseDialog c={acting.c} reopen={acting.reopen} onClose={() => setActing(null)} />}
    </Card>
  );
}

function CloseDialog({ c, reopen, onClose }: { c: MonthClose; reopen: boolean; onClose: () => void }) {
  const f = useFin();
  const qc = useQueryClient();
  const toast = useToast();
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const month = reopen ? c.closedThrough || '' : c.nextToClose;
  const go = async () => {
    setBusy(true); setErr(null);
    try {
      if (reopen) await api.post(`${F}/closes/${c.branch}/${month}/reopen`, { reason });
      else await api.post(`${F}/closes/${c.branch}/${month}`, {});
      qc.invalidateQueries({ queryKey: ['fin'] }); toast(f.done); onClose();
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <Modal title={reopen ? f.reopenConfirm(month, f.branch[c.branch]) : f.closeConfirm(month, f.branch[c.branch])} size="sm" onClose={onClose}
      footer={<><button className="btn" onClick={onClose}>{f.cancel}</button>
        <button className={`btn ${reopen ? 'btn-danger' : 'btn-primary'}`} disabled={busy || (reopen && !reason.trim())} onClick={go}>
          {reopen ? f.reopenBtn(month) : f.closeBtn(month)}</button></>}>
      <div className="stack">
        <Callout tone="info">{reopen ? f.reopenHint : f.closeHint}</Callout>
        {reopen && <label className="form-row"><span className="form-label">{f.reopenReason}</span>
          <textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} autoFocus /></label>}
        {!!err && <ErrorBox error={err} />}
      </div>
    </Modal>
  );
}

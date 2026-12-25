// Settings → Approvals: changes consultants suggested. A manager sees the old and the new value side by side and decides
// with one press; the person who asked sees here what became of it.
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Check, ClipboardCheck, X } from 'lucide-react';
import type { ChangeRequest } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useChangeRequests } from '../rules';
import { useRulesText } from '../rulesText';
import { CHANGE_VIEWS } from '../rules/editors';
import { Badge, EmptyState, ErrorBox, Modal, Skeleton, useToast } from '../components/ui';

const TONE: Record<string, 'success' | 'danger' | 'neutral' | 'warning'> = { approved: 'success', declined: 'danger', withdrawn: 'neutral', pending: 'warning' };
const read = (v: unknown): string => (v === null || v === undefined || v === '' ? '–' : typeof v === 'object' ? JSON.stringify(v) : String(v));

function Difference({ r }: { r: ChangeRequest }) {
  const w = useRulesText();
  const View = CHANGE_VIEWS[r.kind];
  if (View) return <View before={r.before} after={r.after} target={r.target} />;
  const a = (typeof r.after === 'object' && r.after ? r.after : { '': r.after }) as Record<string, unknown>;
  const b = (typeof r.before === 'object' && r.before ? r.before : { '': r.before }) as Record<string, unknown>;
  const keys = Object.keys(a).filter((k) => read(a[k]) !== read(b[k]));
  return (
    <dl className="change-diff">{keys.map((k) => (
      <div key={k}>{k && <dt>{k}</dt>}<dd><span className="muted small">{w.was}</span> <s>{read(b[k])}</s> → <span className="muted small">{w.becomes}</span> <b>{read(a[k])}</b></dd></div>
    ))}</dl>
  );
}

export function ApprovalsScreen({ decides }: { decides: boolean }) {
  const w = useRulesText();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const q = useChangeRequests();
  const [declining, setDeclining] = useState<ChangeRequest | null>(null);
  const [note, setNote] = useState('');
  const decide = useMutation({
    mutationFn: (x: { id: string; decision: 'approve' | 'decline' | 'withdraw'; note?: string }) => api.post(`/api/change-requests/${x.id}/decision`, { decision: x.decision, note: x.note ?? '' }),
    onSuccess: (_d, x) => { toast(x.decision === 'approve' ? w.approved : x.decision === 'decline' ? w.declined : w.withdrawn); setDeclining(null); setNote(''); },
    onError: (e) => toast((e as Error).message, 'error'),
    onSettled: () => qc.invalidateQueries(),
  });
  if (q.isLoading) return <Skeleton lines={5} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const waiting = q.data!.filter((r) => r.status === 'pending');
  const decided = q.data!.filter((r) => r.status !== 'pending').slice(0, 50);
  return (
    <div className="stack">
      <p className="page-sub">{decides ? w.approvalsIntro : w.mineOnly}</p>
      {!waiting.length && <EmptyState icon={<ClipboardCheck size={22} />} title={w.none}>{w.noneHint}</EmptyState>}
      {waiting.map((r) => (
        <article key={r.id} className="change-card">
          <header><b>{r.title}</b><span className="muted small">{w.askedBy(r.requestedBy ?? '–', shortDate(r.createdAt, lang))}</span></header>
          <Difference r={r} />
          {r.note && <p>«{r.note}»</p>}
          <div className="row-actions">
            {r.canDecide && <button className="btn btn-primary btn-sm" disabled={decide.isPending} onClick={() => decide.mutate({ id: r.id, decision: 'approve' })}><Check size={15} /> {w.approve}</button>}
            {r.canDecide && <button className="btn btn-sm" disabled={decide.isPending} onClick={() => setDeclining(r)}><X size={15} /> {w.decline}</button>}
            {r.mine && <button className="btn btn-sm btn-ghost" disabled={decide.isPending} onClick={() => decide.mutate({ id: r.id, decision: 'withdraw' })}>{w.withdraw}</button>}
          </div>
        </article>
      ))}
      {decided.length > 0 && (
        <details><summary>{w.decidedTitle} · {decided.length}</summary>
          <ul className="rule-list">{decided.map((r) => (
            <li key={r.id} className="rule-row"><div className="rule-text"><b>{r.title}</b><span className="muted small">{[r.requestedBy, r.decidedBy, r.decidedAt && shortDate(r.decidedAt, lang), r.decisionNote].filter(Boolean).join(' · ')}</span></div>
              <Badge tone={TONE[r.status]}>{w.status[r.status]}</Badge></li>
          ))}</ul>
        </details>
      )}
      {declining && (
        <Modal title={declining.title} size="sm" onClose={() => setDeclining(null)} footer={(
          <>
            <button className="btn" onClick={() => setDeclining(null)}>{w.cancel}</button>
            <button className="btn btn-primary" disabled={!note.trim() || decide.isPending} onClick={() => decide.mutate({ id: declining.id, decision: 'decline', note })}>{w.decline}</button>
          </>
        )}>
          <label className="form-row"><span className="form-label">{w.whyDecline}</span><textarea rows={3} autoFocus value={note} onChange={(e) => setNote(e.target.value)} /></label>
        </Modal>
      )}
    </div>
  );
}

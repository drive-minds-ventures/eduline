// Complaints and thanks (backend crm/feedback.go): written down at reception in a few seconds, counted for managers.
import { useState, type ReactElement, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, ThumbsUp } from 'lucide-react';
import type { FeedbackList } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useCustomersText } from '../customersText';
import { Badge, ErrorBox, Modal, Segmented, Skeleton, useToast } from './ui';

export const useFeedback = () => useQuery({ queryKey: ['feedback'], queryFn: () => api.get<FeedbackList>('/api/feedback'), refetchInterval: 300_000 });

export function FeedbackDialog({ onClose }: { onClose: () => void }) {
  const x = useCustomersText();
  const toast = useToast();
  const qc = useQueryClient();
  const people = useQuery({ queryKey: ['feedback-people'], queryFn: () => api.get<{ items: { id: number; name: string; team: string }[] }>('/api/feedback/people'), staleTime: 300_000 });
  const [kind, setKind] = useState<'complaint' | 'thanks'>('thanks');
  const [consultantId, setConsultant] = useState(0);
  const [student, setStudent] = useState('');
  const [body, setBody] = useState('');
  const [bad, setBad] = useState(false);
  const save = useMutation({
    mutationFn: () => api.post('/api/feedback', { kind, body, student, consultantId }),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['feedback'] }); toast(x.fb.saved); onClose(); },
    onError: (e) => toast(e.message, 'error'),
  });
  return (
    <Modal title={x.fb.add} size="sm" onClose={onClose} footer={(
      <>
        <button className="btn" onClick={onClose}>{x.cancel}</button>
        <button className="btn btn-primary" disabled={save.isPending} onClick={() => (body.trim() ? save.mutate() : setBad(true))}>{x.fb.save}</button>
      </>
    )}>
      <div className="stack">
        {people.error && <ErrorBox error={people.error} onRetry={() => people.refetch()} />}
        <div className="form-row"><span className="form-label">{x.fb.which}</span>
          <Segmented value={kind} onChange={setKind} options={[{ value: 'thanks', label: x.fb.thanks }, { value: 'complaint', label: x.fb.complaint }]} /></div>
        <label className="form-row"><span className="form-label">{x.fb.about}</span>
          <select value={consultantId} onChange={(e) => setConsultant(Number(e.target.value))}>
            <option value={0}>{x.fb.company}</option>
            {(people.data?.items || []).map((p) => <option key={p.id} value={p.id}>{p.name} · {x.teams[p.team]}</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{x.fb.student}</span><input value={student} maxLength={200} onChange={(e) => setStudent(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{x.fb.body}</span>
          <textarea rows={3} value={body} maxLength={2000} aria-invalid={bad} onChange={(e) => { setBody(e.target.value); setBad(false); }} />
          {bad && <span className="form-error small" role="alert">{x.fb.needBody}</span>}
        </label>
        <p className="muted small">{x.fb.whoSees}</p>
      </div>
    </Modal>
  );
}

/** What this person may see, folded; nothing shows while there is none, except where people write them down (record). */
export function FeedbackFold({ Fold, record }: { Fold: (p: { title: ReactNode; hint?: ReactNode; children: ReactNode }) => ReactElement; record?: boolean }) {
  const x = useCustomersText();
  const { lang } = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const q = useFeedback();
  const handled = useMutation({ mutationFn: (id: string) => api.post(`/api/feedback/${id}/handled`, {}), onSuccess: () => qc.invalidateQueries({ queryKey: ['feedback'] }), onError: (e) => toast(e.message, 'error') });
  const [adding, setAdding] = useState(false);
  const add = record && q.data?.canRecord ? <button className="btn" onClick={() => setAdding(true)}><ThumbsUp size={16} aria-hidden /> {x.fb.add}</button> : null;
  const dialog = adding && <FeedbackDialog onClose={() => setAdding(false)} />;
  if (!q.data?.items.length) return add && <div className="row-actions">{add}{dialog}</div>;
  const { items, counts, manages, openComplaints } = q.data;
  const mineOnly = !manages && items.every((f) => f.kind === 'thanks');
  return (
    <Fold title={mineOnly ? x.fb.mine : x.fb.title} hint={openComplaints && manages ? x.fb.open(openComplaints) : String(items.length)}>
      {q.isLoading ? <Skeleton lines={2} /> : (
        <div className="stack fb">
          {add && <div className="row-actions">{add}</div>}{dialog}
          {counts.length > 0 && (
            <table className="table fb-counts">
              <thead><tr><th>{x.fb.person}</th><th>{x.fb.month}</th><th className="num">{x.fb.complaint}</th><th className="num">{x.fb.thanks}</th></tr></thead>
              <tbody>{counts.map((c) => <tr key={`${c.consultantId}:${c.month}`}><td>{c.name || x.fb.company}</td><td className="tnum">{c.month}</td><td className="num">{c.complaints || '-'}</td><td className="num">{c.thanks || '-'}</td></tr>)}</tbody>
            </table>
          )}
          <ul className="fb-list">
            {items.slice(0, 20).map((f) => (
              <li key={f.id}>
                <div className="row-actions"><Badge tone={f.kind === 'complaint' ? 'warning' : 'success'}>{f.kind === 'complaint' ? x.fb.complaint : x.fb.thanks}</Badge><b>{f.consultantName || x.fb.company}</b><span className="muted small">{shortDate(f.createdAt, lang)}</span></div>
                <p>{f.body}</p>
                <div className="row-actions muted small">
                  {f.student && <span>{f.student}</span>}{f.createdBy && <span>{x.fb.by(f.createdBy)}</span>}{f.handledAt && <span>{x.fb.handledBy(f.handledBy)}</span>}
                  {f.canHandle && !f.handledAt && <button className="btn btn-sm" disabled={handled.isPending} onClick={() => handled.mutate(f.id)}><Check size={14} aria-hidden /> {x.fb.handled}</button>}
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Fold>
  );
}

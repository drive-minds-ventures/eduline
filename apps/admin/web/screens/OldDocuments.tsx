// Settings → Old documents (admins): whose document files are old enough to delete, before and after the deletion is
// turned on, and what was deleted (backend crm/doc_retention.go).
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { FileClock } from 'lucide-react';
import type { DocumentRetention as Retention } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { useMessageText } from '../messageText';
import { useOrgSettings } from '../rules';
import { Badge, Callout, Card, EmptyState, ErrorBox, Modal, Skeleton, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { RuleDialog } from './Rules';

type Row = Retention['items'][number];

export function OldDocumentsScreen() {
  const all = useMessageText();
  const w = all.old;
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const open = useOpenRecord();
  const q = useQuery({ queryKey: ['old-documents'], queryFn: () => api.get<Retention>('/api/document-retention') });
  const rule = useOrgSettings().data?.items.find((s) => s.key === 'privacy.delete_documents');
  const [editing, setEditing] = useState(false);
  const [keeping, setKeeping] = useState<Row | null>(null);
  const [reason, setReason] = useState('');
  const keep = useMutation({
    mutationFn: (x: { contactId: number; keep: boolean; reason: string }) => api.put<Retention>(`/api/document-retention/${x.contactId}`, { keep: x.keep, reason: x.reason }),
    onSuccess: (d) => { qc.setQueryData(['old-documents'], d); toast(w.saved); setKeeping(null); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (q.isLoading) return <Skeleton lines={6} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const d = q.data!;
  return (
    <div className="stack-lg">
      <p className="page-sub">{w.intro(d.years)} {w.stays}</p>
      <Callout tone={d.on ? 'warning' : 'neutral'} title={d.on ? w.on : w.off} action={rule && <button type="button" className="btn btn-sm" onClick={() => setEditing(true)}>{w.change}</button>}>
        {d.on ? w.onBody(d.waitDays) : w.offBody}
      </Callout>
      {d.on && !d.ready && <Callout tone="warning">{w.behind}</Callout>}
      <Card title={w.list} count={d.items.length} flush>
        {!d.items.length ? <EmptyState icon={<FileClock size={22} />} title={w.none}>{w.noneHint}</EmptyState> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>{w.student}</th><th>{w.ended}</th><th className="num">{w.files}</th><th>{w.when}</th><th /></tr></thead>
            <tbody>
              {d.items.map((x) => (
                <tr key={x.contactId}>
                  <td>{x.dealId ? <button type="button" className="link-btn" onClick={() => open({ entityTypeId: 2, id: x.dealId! })}>{x.name}</button> : x.name}</td>
                  <td className="nowrap">{shortDate(x.endedOn, lang)}</td>
                  <td className="num">{x.files}</td>
                  <td>{x.keep ? <><Badge tone="success">{w.kept}</Badge>{x.keepReason && <div className="muted small">{x.keepReason}</div>}</>
                    : !d.on ? <span className="muted">{w.notYet}</span> : x.deletesOn ? <b>{shortDate(x.deletesOn, lang)}</b> : <span className="muted">{w.soon}</span>}</td>
                  <td className="num">
                    {x.keep ? <button type="button" className="btn btn-sm" disabled={keep.isPending} onClick={() => { if (window.confirm(w.putBackAsk(x.name, d.waitDays))) keep.mutate({ contactId: x.contactId, keep: false, reason: '' }); }}>{w.putBack}</button>
                      : <button type="button" className="btn btn-sm" onClick={() => { setReason(''); setKeeping(x); }}>{w.keep}</button>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table></div>
        )}
      </Card>
      <Card title={w.deleted} count={d.deletedCount} flush>
        {!d.deleted.length ? <p className="muted small msg-pad">{w.deletedNone}</p> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>{w.student}</th><th>{w.what}</th><th>{w.ended}</th><th>{w.date}</th></tr></thead>
            <tbody>{d.deleted.map((x, i) => (
              <tr key={i}><td>{x.name}</td><td>{x.label} <span className="muted small">{w.from[x.source]}</span></td><td className="nowrap">{shortDate(x.endedOn, lang)}</td><td className="nowrap">{shortDate(x.deletedAt, lang)}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </Card>
      {editing && rule && <RuleDialog setting={rule} onClose={() => { setEditing(false); void q.refetch(); }} />}
      {keeping && (
        <Modal title={w.keepTitle} size="sm" onClose={() => setKeeping(null)} footer={(
          <>
            <button type="button" className="btn" onClick={() => setKeeping(null)}>{all.cancel}</button>
            <button type="button" className="btn btn-primary" disabled={keep.isPending} onClick={() => keep.mutate({ contactId: keeping.contactId, keep: true, reason })}>{w.keep}</button>
          </>
        )}>
          <div className="stack">
            <p>{w.keepBody(keeping.name)}</p>
            <label className="form-row"><span className="form-label">{w.keepReason}</span><textarea rows={2} maxLength={500} autoFocus value={reason} onChange={(e) => setReason(e.target.value)} /></label>
          </div>
        </Modal>
      )}
    </div>
  );
}

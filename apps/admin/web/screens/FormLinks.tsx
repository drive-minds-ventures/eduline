// Settings → Form links: the registration forms (backend crm/forms.go) and consultants' own links
// (crm/forms_consultants.go), in place of eduline-forms' /admin page. A short list; changes open a small pop-up.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Copy, Plus } from 'lucide-react';
import type { FormConsultant, FormLinks } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { useUsers } from '../lib';
import { useFormLinksText } from '../formLinksText';
import { Skeleton, ErrorBox, EmptyState, Modal, Callout, useToast, Card, Badge } from '../components/ui';

function useCopy() {
  const f = useFormLinksText();
  const { t } = useT();
  const toast = useToast();
  return async (link: string) => {
    try { await navigator.clipboard.writeText(link); toast(f.copied); } catch { toast(t.copyFailed, 'error'); }
  };
}

export function FormLinksScreen() {
  const f = useFormLinksText();
  const copy = useCopy();
  const [adding, setAdding] = useState(false);
  const [edit, setEdit] = useState<FormConsultant | null>(null);
  const q = useQuery({ queryKey: ['form-links'], queryFn: () => api.get<FormLinks>('/api/form-links') });
  if (q.isLoading) return <Skeleton lines={6} />;
  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const data = q.data!;
  const title = (slug: string) => data.forms.find((x) => x.slug === slug)?.title || slug;
  return (
    <div className="stack-lg">
      <p className="page-sub">{f.intro}</p>
      {!data.enabled && <Callout tone="warning" title={f.closed}>{f.closedHint}</Callout>}
      <Card title={f.general} flush>
        <p className="muted small card-note">{f.generalHint}</p>
        <table className="table">
          <tbody>
            {data.forms.map((x) => (
              <tr key={x.slug}>
                <td>{x.title}</td>
                <td className="small muted">{data.general[x.slug]}</td>
                <td><button className="btn btn-ghost btn-sm" onClick={() => copy(data.general[x.slug])}><Copy size={14} /> {f.copy}</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <Card title={f.consultants} count={data.consultants.length} flush
        actions={<button className="btn btn-primary btn-sm" onClick={() => setAdding(true)}><Plus size={15} /> {f.add}</button>}>
        <p className="muted small card-note">{f.consultantsHint}</p>
        {data.consultants.length === 0 ? <EmptyState title={f.empty} /> : (
          <table className="table">
            <tbody>
              {data.consultants.map((c) => (
                <tr key={c.code} className={c.active ? undefined : 'muted'}>
                  <td>{c.name}{!c.active && <> <Badge title={f.offHint}>{f.off}</Badge></>}</td>
                  <td>
                    <div className="row-actions">
                      {c.forms.map((slug) => (
                        <button key={slug} className="btn btn-ghost btn-sm" title={c.links[slug]} onClick={() => copy(c.links[slug])}>
                          <Copy size={14} /> {title(slug)}
                        </button>
                      ))}
                    </div>
                  </td>
                  <td><button className="btn btn-ghost btn-sm" onClick={() => setEdit(c)}>{f.edit}</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {adding && <AddConsultant forms={data.forms} taken={data.consultants.map((c) => c.userId)} onClose={() => setAdding(false)} />}
      {edit && <EditConsultant c={edit} forms={data.forms} onClose={() => setEdit(null)} />}
    </div>
  );
}

type FormInfo = FormLinks['forms'][number];

function FormChecks({ forms, value, onChange }: { forms: FormInfo[]; value: string[]; onChange: (v: string[]) => void }) {
  return (
    <div className="stack-sm">
      {forms.map((x) => (
        <label key={x.slug} className="check-row">
          <input type="checkbox" checked={value.includes(x.slug)}
            onChange={(e) => onChange(e.target.checked ? [...value, x.slug] : value.filter((s) => s !== x.slug))} /> {x.title}
        </label>
      ))}
    </div>
  );
}

function AddConsultant({ forms, taken, onClose }: { forms: FormInfo[]; taken: number[]; onClose: () => void }) {
  const f = useFormLinksText();
  const toast = useToast();
  const qc = useQueryClient();
  const users = (useUsers().data || []).filter((u) => !taken.includes(u.id));
  const [userId, setUserId] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const add = useMutation({
    mutationFn: () => api.post<FormConsultant>('/api/form-links', { userId: Number(userId), forms: picked }),
    onSuccess: () => { toast(f.added); qc.invalidateQueries({ queryKey: ['form-links'] }); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal title={f.addTitle} onClose={onClose} size="sm" footer={<>
      <button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={!userId || picked.length === 0 || add.isPending} onClick={() => add.mutate()}>{f.save}</button>
    </>}>
      <div className="stack">
        <label className="form-row">
          <span className="form-label">{f.person}</span>
          <select value={userId} onChange={(e) => setUserId(e.target.value)}>
            <option value="">{f.pickPerson}</option>
            {users.map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}
          </select>
        </label>
        <div className="form-row"><span className="form-label">{f.forms}</span><FormChecks forms={forms} value={picked} onChange={setPicked} /></div>
      </div>
    </Modal>
  );
}

function EditConsultant({ c, forms, onClose }: { c: FormConsultant; forms: FormInfo[]; onClose: () => void }) {
  const f = useFormLinksText();
  const toast = useToast();
  const qc = useQueryClient();
  const [picked, setPicked] = useState<string[]>(c.forms);
  const done = () => { toast(f.saved); qc.invalidateQueries({ queryKey: ['form-links'] }); onClose(); };
  const fail = (e: unknown) => toast((e as Error).message, 'error');
  const patch = useMutation({ mutationFn: (body: Record<string, unknown>) => api.patch<FormConsultant>(`/api/form-links/${c.code}`, body), onSuccess: done, onError: fail });
  const remove = useMutation({ mutationFn: () => api.del(`/api/form-links/${c.code}`), onSuccess: done, onError: fail });
  const busy = patch.isPending || remove.isPending;
  return (
    <Modal title={c.name} onClose={onClose} size="sm" footer={<>
      <button className="btn btn-danger-soft" style={{ marginRight: 'auto' }} disabled={busy}
        onClick={() => window.confirm(f.confirmRemove(c.name)) && remove.mutate()}>{f.remove}</button>
      <button className="btn" onClick={onClose}>{f.cancel}</button>
      <button className="btn btn-primary" disabled={busy || picked.length === 0} onClick={() => patch.mutate({ forms: picked })}>{f.save}</button>
    </>}>
      <div className="stack">
        <div className="form-row"><span className="form-label">{f.forms}</span><FormChecks forms={forms} value={picked} onChange={setPicked} /></div>
        <div className="row-actions">
          <button className="btn btn-sm" disabled={busy} onClick={() => patch.mutate({ active: !c.active })}>{c.active ? f.turnOff : f.turnOn}</button>
          <button className="btn btn-sm" disabled={busy} onClick={() => window.confirm(f.confirmNewLink(c.name)) && patch.mutate({ rotate: true })}>{f.newLink}</button>
        </div>
        {!c.active && <p className="muted small">{f.offHint}</p>}
      </div>
    </Modal>
  );
}

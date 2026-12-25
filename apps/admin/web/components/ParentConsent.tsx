// Someone under 18 can't send a passport or another identity document until a parent has agreed (backend modules/consent).
// This says so on the student's card and in the list of app users, lets staff write down a parent's agreement, and lists
// on the home page who is waiting.
import { useState, type ComponentType, type ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ShieldCheck, UserCheck } from 'lucide-react';
import type { ParentConsent as Consent } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate, useMe } from '../lib';
import { useMessageText } from '../messageText';
import { useAppLink } from './AppPanel';
import { useOpenRecord } from './RecordView';
import { Badge, Callout, Modal, useToast } from './ui';

type Waiting = Consent & { studentId: string; name: string; phone: string | null; birthDate: string; dealId: number | null };

/** Under 18 on that day. */
export function minor(birthDate: string | null | undefined, now = new Date()): boolean {
  if (!birthDate) return false;
  const d = new Date(`${birthDate}T00:00:00`);
  return new Date(d.getFullYear() + 18, d.getMonth(), d.getDate()) > now;
}

const url = (id: string) => `/api/app/parent-consents/${id}`;

/** The state and the button. birthDate: skip the request for an adult; left out = ask the server. urgent: only when something waits (the top of the card). */
export function ParentConsent({ studentId, birthDate, urgent = false }: { studentId: string; birthDate?: string | null; urgent?: boolean }) {
  const w = useMessageText().consent;
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [adding, setAdding] = useState(false);
  const q = useQuery({ queryKey: ['app', 'consent', studentId], enabled: birthDate === undefined || minor(birthDate), retry: false, queryFn: () => api.get<Consent>(url(studentId)) });
  const undo = useMutation({
    mutationFn: () => api.del<Consent>(url(studentId)),
    onSuccess: () => { toast(w.undone); qc.invalidateQueries({ queryKey: ['app', 'consent'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const c = q.data;
  if (!c?.needed || (urgent && (c.given || !c.askedAt))) return null;
  if (c.given) {
    const who = [c.parentName, c.by === 'app' ? w.inApp : w.hows[c.how as 'paper'], c.at && shortDate(c.at, lang)].filter(Boolean).join(' · ');
    return (
      <p className="small msg-consent"><ShieldCheck size={15} className="text-success" aria-hidden /> {w.given(who)}
        {c.by === 'staff' && <button type="button" className="link-btn" disabled={undo.isPending} onClick={() => { if (window.confirm(w.undoAsk)) undo.mutate(); }}>{w.undo}</button>}
      </p>
    );
  }
  return (
    <>
      <Callout tone="warning" title={w.needs} action={<button type="button" className="btn btn-primary btn-sm" onClick={() => setAdding(true)}><UserCheck size={14} /> {w.button}</button>}>
        <p>{c.earlier ? w.earlier : w.needsBody} {c.invited ? w.invited : w.help}</p>
      </Callout>
      {adding && <ConsentForm studentId={studentId} onClose={() => setAdding(false)} />}
    </>
  );
}

export function ParentConsentOnCard({ et, id }: { et: number; id: number }) {
  const s = useAppLink(et, id).data?.student;
  return s ? <ParentConsent studentId={s.id} urgent /> : null;
}

function ConsentForm({ studentId, onClose }: { studentId: string; onClose: () => void }) {
  const all = useMessageText();
  const w = all.consent;
  const toast = useToast();
  const qc = useQueryClient();
  const [v, setV] = useState({ parentName: '', relation: 'mother', how: 'phone', note: '' });
  const save = useMutation({
    mutationFn: () => api.put<Consent>(url(studentId), v),
    onSuccess: () => { toast(w.saved); qc.invalidateQueries({ queryKey: ['app', 'consent'] }); onClose(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const pick = (key: 'relation' | 'how', label: string, options: Record<string, string>) => (
    <fieldset className="msg-pick"><legend className="form-label">{label}</legend>
      {Object.entries(options).map(([id, text]) => <label key={id} className="check-row"><input type="radio" name={key} checked={v[key] === id} onChange={() => setV({ ...v, [key]: id })} /> {text}</label>)}
    </fieldset>
  );
  return (
    <Modal title={w.title} size="sm" onClose={onClose} footer={(
      <>
        <button type="button" className="btn" onClick={onClose}>{all.cancel}</button>
        <button type="button" className="btn btn-primary" disabled={!v.parentName.trim() || save.isPending} onClick={() => save.mutate()}>{w.save}</button>
      </>
    )}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{w.name}</span><input autoFocus maxLength={200} value={v.parentName} onChange={(e) => setV({ ...v, parentName: e.target.value })} /></label>
        {pick('relation', w.relation, w.relations)}
        {pick('how', w.how, w.hows)}
        <label className="form-row"><span className="form-label">{w.note}</span><textarea rows={2} maxLength={500} value={v.note} onChange={(e) => setV({ ...v, note: e.target.value })} /></label>
        <p className="muted small">{w.effect}</p>
      </div>
    </Modal>
  );
}

/** Home: the person's students who wait for a parent. Nothing when none do. */
export function ParentWaiting({ Fold }: { Fold: ComponentType<{ title: ReactNode; hint?: ReactNode; children: ReactNode }> }) {
  const w = useMessageText().consent;
  const { lang } = useT();
  const open = useOpenRecord();
  const me = useMe().data;
  const q = useQuery({ queryKey: ['app', 'consent', 'waiting', me?.persona.viewAs?.label || ''], staleTime: 5 * 60_000, retry: false, queryFn: () => api.get<{ items: Waiting[] }>('/api/app/parent-consents') });
  const [adding, setAdding] = useState<string | null>(null);
  const items = q.data?.items || [];
  if (!items.length) return null;
  return (
    <Fold title={w.list(items.length)} hint={w.listHint}>
      <ul className="today-list today-list-plain">
        {items.map((x) => (
          <li key={x.studentId} className="msg-wait">
            <span><b>{x.name}</b> <span className="muted small">{[x.phone, x.askedAt && `${w.since}: ${shortDate(x.askedAt, lang)}`].filter(Boolean).join(' · ')}</span>{x.invited && <> <Badge>{w.invited}</Badge></>}</span>
            <span className="row-actions">
              {x.dealId && <button type="button" className="btn btn-sm" onClick={() => open({ entityTypeId: 2, id: x.dealId! })}>{w.open}</button>}
              <button type="button" className="btn btn-sm btn-primary" onClick={() => setAdding(x.studentId)}>{w.button}</button>
            </span>
          </li>
        ))}
      </ul>
      {adding && <ConsentForm studentId={adding} onClose={() => setAdding(null)} />}
    </Fold>
  );
}

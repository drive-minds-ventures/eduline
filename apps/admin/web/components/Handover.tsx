// Handing a student over between two consultants, without a manager (backend crm/handovers.go). Three places:
// GiveStudentButton on the student's card (offer them to a colleague), HandoversButton on the Students page (find a
// student by phone and request them; what waits and the history), and HandoverHost in the layout, which asks the other
// person on any page and tells the one who asked how it ended.
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { createPortal } from 'react-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeftRight, Search } from 'lucide-react';
import type { Handover, HandoverInput, HandoverList, HandoverMatch, HandoverOptions } from '@eduline/api';
import { api, ApiError } from '../api';
import { shortDate, useMe, type Me } from '../lib';
import { useT } from '../i18n';
import { useHandoverText } from '../handoverText';
import { useNewStudentText } from '../newStudentText';
import { countLabel } from './AppPanel';
import { ktOutsider } from '../../shared/perms';
import { useOpenRecord } from './RecordView';
import { Avatar, Badge, Callout, ErrorBox, Modal, Skeleton, useToast } from './ui';

const PROGRAMMES = [3, 5, 7, 9]; // deal pipelines of the consultant teams
const POLL_MS = 30_000;

export function useHandovers(me: Me | undefined, on = true) {
  const p = me?.persona;
  return useQuery({
    queryKey: ['handovers', p?.bitrixUserId, p?.viewAs?.label, p?.role], enabled: on && !!p,
    queryFn: () => api.get<HandoverList>('/api/handovers'), refetchInterval: POLL_MS, refetchIntervalInBackground: true,
  });
}

/** Messages for a refused action, and everything that shows a student's consultant read again after one that worked. */
function useHandoverAction() {
  const x = useHandoverText();
  const toast = useToast();
  const qc = useQueryClient();
  const refresh = () => {
    for (const key of ['handovers', 'handover-deal', 'record', 'records', 'mywork', 'todos', 'search']) void qc.invalidateQueries({ queryKey: [key] });
  };
  const failed = (e: unknown) => {
    toast((e instanceof ApiError && x.errors[e.code]) || x.failed, 'error');
    refresh();
  };
  return { refresh, failed, toast, x };
}

const canUse = (me: Me) => !ktOutsider(me.persona) && (me.persona.role === 'staff' || me.persona.role === 'manager' || me.persona.role === 'admin');

// ---------------- the card: give the student to a colleague
export function GiveStudentButton({ dealId, categoryId, name }: { dealId?: number; categoryId?: number; name: string }) {
  const me = useMe().data;
  const x = useHandoverText();
  const [open, setOpen] = useState(false);
  if (!dealId || !me || !canUse(me) || me.actual.appRole === 'viewer' || (categoryId !== undefined && !PROGRAMMES.includes(categoryId))) return null;
  return (
    <>
      <button type="button" className="icon-btn" onClick={() => setOpen(true)} title={x.give} aria-label={x.give}><ArrowLeftRight size={18} /></button>
      {open && <GiveStudent dealId={dealId} name={name} me={me} onClose={() => setOpen(false)} />}
    </>
  );
}

function GiveStudent({ dealId, name, me, onClose }: { dealId: number; name: string; me: Me; onClose: () => void }) {
  const { x, refresh, failed, toast } = useHandoverAction();
  const q = useQuery({ queryKey: ['handover-deal', dealId], queryFn: () => api.get<HandoverOptions>(`/api/handovers/deal/${dealId}`) });
  const [to, setTo] = useState(0);
  const [note, setNote] = useState('');
  const o = q.data;
  const person = o?.colleagues.find((c) => c.id === to);
  const send = useMutation({
    mutationFn: (kind: 'offer' | 'direct') => api.post('/api/handovers', { kind, dealId, toUser: to, note } satisfies HandoverInput),
    onSuccess: (_r, kind) => { toast(kind === 'direct' ? x.changed(person?.name || '') : x.sent(person?.name || '')); refresh(); onClose(); },
    onError: failed,
  });
  const wait = o?.pending;
  return (
    <Modal title={x.giveTitle(name)} onClose={onClose} size="sm" footer={o && !wait && o.colleagues.length > 0 ? <>
      <button className="btn" onClick={onClose}>{x.cancel}</button>
      {o.direct && <button className="btn" disabled={!to || send.isPending} onClick={() => send.mutate('offer')}>{x.askFirst}</button>}
      <button className="btn btn-primary" disabled={!to || send.isPending} onClick={() => send.mutate(o.direct ? 'direct' : 'offer')}>
        {o.direct ? (send.isPending ? x.changing : x.change) : send.isPending ? x.sending : x.send}
      </button>
    </> : undefined}>
      {q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !o ? <Skeleton lines={3} /> : wait ? (
        <HandoverLine h={wait} me={me} onDone={onClose} />
      ) : !o.colleagues.length ? <Callout>{x.nobody}</Callout> : (
        <div className="stack">
          <p className="muted">{o.direct ? x.giveTextManager : x.giveText}</p>
          <label className="form-row">
            <span className="form-label">{x.to}</span>
            <select value={to || ''} onChange={(e) => setTo(Number(e.target.value))}>
              <option value="" disabled>{x.pick}</option>
              {o.colleagues.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
          </label>
          <label className="form-row">
            <span className="form-label">{x.note} <span className="muted">({x.optional})</span></span>
            <input value={note} maxLength={500} placeholder={x.notePlaceholder} onChange={(e) => setNote(e.target.value)} />
          </label>
          {o.signed && <Callout tone="warning" title={x.signed}>{x.signedText('')}</Callout>}
        </div>
      )}
    </Modal>
  );
}

// ---------------- one handover: who, whom, and the buttons this person may press
function ask(h: Handover, x: ReturnType<typeof useHandoverText>) {
  return h.kind === 'request' ? x.requestAsk(h.to.name) : x.offerAsk(h.from.name);
}

function Answer({ h, me, onDone }: { h: Handover; me: Me; onDone?: () => void }) {
  const { x, refresh, failed, toast } = useHandoverAction();
  const openRecord = useOpenRecord();
  const [declining, setDeclining] = useState(false);
  const [reply, setReply] = useState('');
  const accept = useMutation({
    mutationFn: () => api.post<{ dealId: number }>(`/api/handovers/${h.id}/accept`),
    onSuccess: (r) => {
      refresh();
      onDone?.();
      if (h.to.id !== me.persona.bitrixUserId) { toast(x.given(h.student, h.to.name)); return; }
      toast(x.accepted(h.student));
      openRecord({ entityTypeId: 2, id: r.dealId });
    },
    onError: failed,
  });
  const decline = useMutation({
    mutationFn: () => api.post(`/api/handovers/${h.id}/decline`, { reply }),
    onSuccess: () => { toast(x.declined); refresh(); onDone?.(); }, onError: failed,
  });
  const busy = accept.isPending || decline.isPending;
  if (declining) {
    return (
      <form className="handover-why" onSubmit={(e) => { e.preventDefault(); decline.mutate(); }}>
        <label className="form-row">
          <span className="form-label">{x.why} <span className="muted">({x.optional})</span></span>
          <input value={reply} maxLength={500} autoFocus onChange={(e) => setReply(e.target.value)} />
        </label>
        <div className="row-actions">
          <button className="btn btn-primary btn-sm" disabled={busy}>{x.confirmDecline}</button>
          <button type="button" className="btn btn-sm" onClick={() => setDeclining(false)}>{x.back}</button>
        </div>
      </form>
    );
  }
  return (
    <div className="row-actions">
      <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => accept.mutate()}>{h.kind === 'request' ? x.acceptRequest : x.acceptOffer}</button>
      <button type="button" className="btn btn-sm" disabled={busy} onClick={() => setDeclining(true)}>{h.kind === 'request' ? x.declineRequest : x.declineOffer}</button>
    </div>
  );
}

function Question({ h }: { h: Handover }) {
  const x = useHandoverText();
  const ns = useNewStudentText();
  return (
    <div className="handover-who">
      <Avatar name={h.student || '?'} size={36} />
      <div>
        <b>{h.student}</b>
        <div className="muted small">{[h.phone, ns.programmes[h.categoryId]].filter(Boolean).join(' · ')}</div>
        {h.note && <div className="small">«{h.note}»</div>}
        {h.signed && <div className="small text-warning">{x.signed}. {x.signedText(h.from.name)}</div>}
      </div>
    </div>
  );
}

function HandoverLine({ h, me, onDone }: { h: Handover; me: Me; onDone?: () => void }) {
  const { x, refresh, failed, toast } = useHandoverAction();
  const mine = me.persona.bitrixUserId === (h.kind === 'request' ? h.to.id : h.from.id);
  const back = useMutation({
    mutationFn: () => api.post(`/api/handovers/${h.id}/cancel`),
    onSuccess: () => { toast(x.tookBack); refresh(); onDone?.(); }, onError: failed,
  });
  return (
    <div className="handover-line">
      <div className="handover-ask">{mine ? <>{h.from.name} → {h.to.name} <Badge>{x.waits}</Badge></> : ask(h, x)}</div>
      <Question h={h} />
      {h.canAnswer && !mine ? <Answer h={h} me={me} onDone={onDone} />
        : mine && <div className="row-actions"><button type="button" className="btn btn-sm" disabled={back.isPending} onClick={() => back.mutate()}>{x.takeBack}</button></div>}
    </div>
  );
}

// ---------------- the window: find and request, what waits, history
export function HandoversButton({ me }: { me: Me }) {
  const x = useHandoverText();
  const [open, setOpen] = useState(false);
  if (!canUse(me)) return null;
  return (
    <>
      <button className="btn" onClick={() => setOpen(true)}><ArrowLeftRight size={16} aria-hidden /> {me.persona.role === 'staff' ? x.button : x.buttonManager}</button>
      {open && <Handovers me={me} onClose={() => setOpen(false)} />}
    </>
  );
}

function Handovers({ me, onClose }: { me: Me; onClose: () => void }) {
  const x = useHandoverText();
  const q = useHandovers(me);
  const d = q.data;
  return (
    <Modal title={x.title} onClose={onClose}>
      <div className="stack">
        {!!d?.incoming.length && <section className="stack"><h3 className="handover-h">{x.forYou}</h3>{d.incoming.map((h) => <HandoverLine key={h.id} h={h} me={me} onDone={onClose} />)}</section>}
        <FindStudent me={me} onClose={onClose} />
        {!!d?.outgoing.length && <section className="stack"><h3 className="handover-h">{x.yours}</h3>{d.outgoing.map((h) => <HandoverLine key={h.id} h={h} me={me} />)}</section>}
        {q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !d ? <Skeleton lines={2} /> : (
          <details className="handover-history">
            <summary>{x.history}{d.history.length > 0 && <span className="muted"> · {d.history.length}</span>}</summary>
            {d.history.length ? <ul>{d.history.map((h) => <HistoryRow key={h.id} h={h} me={me} onClose={onClose} />)}</ul> : <p className="muted small">{x.noHistory}</p>}
          </details>
        )}
      </div>
    </Modal>
  );
}

function HistoryRow({ h, me, onClose }: { h: Handover; me: Me; onClose: () => void }) {
  const { lang } = useT();
  const x = useHandoverText();
  const openRecord = useOpenRecord();
  return (
    <li>
      <div className="handover-past">
        <div>
          {h.canOpen ? <button type="button" className="link-btn" onClick={() => { onClose(); openRecord({ entityTypeId: 2, id: h.dealId }); }}>{h.student}</button> : <b>{h.student}</b>}
          <div className="small muted">{h.from.name} → {h.to.name} · {x.kinds[h.kind] || h.kind}{h.reply && ` · «${h.reply}»`}</div>
          {h.signed && h.status === 'accepted' && <div className="small text-warning">{x.bonusStays(h.from.name)}</div>}
        </div>
        <div className="handover-when">
          <Badge tone={h.status === 'accepted' ? 'success' : h.status === 'pending' ? 'warning' : 'neutral'}>{x.status[h.status] || h.status}</Badge>
          <span className="small muted">{shortDate(h.decidedAt || h.createdAt, lang)}</span>
        </div>
      </div>
      {h.status === 'pending' && h.canAnswer && <Answer h={h} me={me} />}
    </li>
  );
}

function FindStudent({ me, onClose }: { me: Me; onClose: () => void }) {
  const { x, refresh, failed, toast } = useHandoverAction();
  const ns = useNewStudentText();
  const openRecord = useOpenRecord();
  const [contact, setContact] = useState('');
  const [note, setNote] = useState('');
  const [problem, setProblem] = useState('');
  const find = useMutation({
    mutationFn: (c: string) => api.post<{ matches: HandoverMatch[] }>('/api/handovers/find', { contact: c }),
    onError: (e) => { if (e instanceof ApiError && e.code === 'bad_contact') setProblem(x.errors.bad_contact); else failed(e); },
  });
  const request = useMutation({
    mutationFn: (m: HandoverMatch) => api.post('/api/handovers', { kind: 'request', dealId: m.dealId, contact: find.variables, note } satisfies HandoverInput),
    onSuccess: () => { toast(x.requested); refresh(); onClose(); }, onError: failed,
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (find.isPending) return;
    setProblem('');
    if (!contact.trim()) { setProblem(x.errors.bad_contact); return; }
    find.mutate(contact.trim());
  };
  const list = find.data?.matches;
  return (
    <section className="stack">
      <form className="stack" onSubmit={submit} noValidate>
        <div><h3 className="handover-h">{x.findTitle}</h3><p className="muted small">{x.findText}</p></div>
        <div className="form-row">
          <label className="form-label" htmlFor="handover-contact">{x.contact}</label>
          <div className="handover-find">
            <input id="handover-contact" value={contact} autoComplete="off" aria-invalid={!!problem} aria-describedby={problem ? 'handover-problem' : undefined}
              onChange={(e) => { setContact(e.target.value); setProblem(''); find.reset(); }} />
            <button className="btn btn-primary" disabled={find.isPending}><Search size={16} aria-hidden /> {find.isPending ? x.finding : x.find}</button>
          </div>
          {problem && <span id="handover-problem" className="form-error small" role="alert">{problem}</span>}
        </div>
      </form>
      <div aria-live="polite" className="stack">
        {list && !list.length && <p className="muted">{x.none}</p>}
        {list?.map((m) => {
          const mine = m.consultant.id === me.persona.bitrixUserId;
          return (
            <div key={m.dealId} className="handover-line">
              <div className="handover-who">
                <Avatar name={m.student || '?'} size={36} />
                <div><b>{m.student}</b><div className="muted small">{ns.programmes[m.categoryId]} · {mine ? x.mine : m.consultant.id ? x.has(m.consultant.name) : x.noOwner}</div></div>
              </div>
              {m.canRequest && !m.pending && !m.canOpen && (
                <label className="form-row">
                  <span className="form-label">{x.note} <span className="muted">({x.optional})</span></span>
                  <input value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
                </label>
              )}
              {m.signed && !mine && <Callout tone="warning" title={x.signed}>{x.signedText(m.consultant.name)}</Callout>}
              <div className="row-actions">
                {m.canOpen ? <button type="button" className="btn btn-sm" onClick={() => { onClose(); openRecord({ entityTypeId: 2, id: m.dealId }); }}>{x.openCard}</button>
                  : m.pending ? <Badge tone="warning">{x.waits}</Badge>
                    : m.canRequest ? <button type="button" className="btn btn-primary btn-sm" disabled={request.isPending} onClick={() => request.mutate(m)}>{x.request}</button>
                      : <span className="muted small">{x.otherTeam}</span>}
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}

// ---------------- every page: the question for the other person, and the answer for the one who asked
export function HandoverHost({ me, desktop }: { me: Me; desktop: boolean }) {
  const { x, refresh } = useHandoverAction();
  const list = useHandovers(me, canUse(me)).data;
  const openRecord = useOpenRecord();
  const [open, setOpen] = useState(false);
  const [later, setLater] = useState<string[]>([]);
  const told = useRef<Set<string> | null>(null);
  const popUps = !me.persona.viewAs; // an admin looking as someone else isn't asked in their place
  const answers = popUps ? list?.answers || [] : [];
  const incoming = list?.incoming || [];
  const asks = popUps ? incoming.filter((h) => !later.includes(h.id)) : [];
  const waiting = incoming.length + (list?.outgoing.length || 0);
  const answerText = (h: Handover) => h.status === 'outdated' ? x.outdated(h.student) : h.kind === 'direct' ? x.directGiven(h.student)
    : h.kind === 'request' ? (h.status === 'accepted' ? x.requestAccepted(h.student) : x.requestDeclined(h.from.name, h.student))
      : h.status === 'accepted' ? x.offerAccepted(h.to.name, h.student) : x.offerDeclined(h.to.name, h.student);

  // A desktop notification when the page isn't in front, with the same switch as chat alerts
  useEffect(() => {
    if (!list) return;
    const now = [...list.incoming.map((h) => [h.id, ask(h, x)]), ...list.answers.map((h) => [`${h.id}:${h.status}`, answerText(h)])];
    const before = told.current;
    told.current = new Set([...(before || []), ...now.map(([id]) => id)]);
    if (!before || !popUps || !desktop || (document.visibilityState === 'visible' && document.hasFocus())) return;
    for (const [id, text] of now) {
      if (before.has(id)) continue;
      const n = new Notification(x.title, { body: text, tag: `eduline-handover-${id}` });
      n.onclick = () => { window.focus(); n.close(); };
    }
  }, [list]); // eslint-disable-line react-hooks/exhaustive-deps

  const read = (h: Handover) => api.post(`/api/handovers/${h.id}/seen`).then(refresh, refresh);
  const answer = answers[0];
  const question = asks[0];
  return (
    <>
      {waiting > 0 && (
        <button type="button" className="icon-btn bell" onClick={() => setOpen(true)} title={x.open(waiting)} aria-label={x.open(waiting)}>
          <ArrowLeftRight size={20} aria-hidden />
          {incoming.length > 0 && <span className="bell-count" aria-hidden>{countLabel(incoming.length)}</span>}
        </button>
      )}
      {open && <Handovers me={me} onClose={() => setOpen(false)} />}
      {!open && (answer || question) && createPortal( // the top bar's blur would keep a fixed box inside it
        <aside className="handover-pop" role="status" aria-label={x.title}>
          {answer ? (
            <>
              <b>{answerText(answer)}</b>
              {answer.reply && <p className="small">«{answer.reply}»</p>}
              {answer.signed && answer.status === 'accepted' && <p className="small text-warning">{x.bonusStays(answer.from.name)}</p>}
              <div className="row-actions">
                {answer.canOpen && answer.status === 'accepted' && <button type="button" className="btn btn-primary btn-sm" onClick={() => { void read(answer); openRecord({ entityTypeId: 2, id: answer.dealId }); }}>{x.openCard}</button>}
                <button type="button" className="btn btn-sm" onClick={() => void read(answer)}>{x.ok}</button>
              </div>
            </>
          ) : (
            <>
              <div className="handover-pop-head">
                <b>{ask(question, x)}</b>
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => setLater((l) => [...l, question.id])}>{x.later}</button>
              </div>
              <Question h={question} />
              <Answer key={question.id} h={question} me={me} />
              {asks.length > 1 && <button type="button" className="link-btn small" onClick={() => setOpen(true)}>{x.more(asks.length - 1)}</button>}
            </>
          )}
        </aside>, document.body,
      )}
    </>
  );
}

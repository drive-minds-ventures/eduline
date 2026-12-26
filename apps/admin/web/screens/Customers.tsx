// The customer centre: people who wrote, called or walked in and have no consultant yet. Pick someone up, answer and note
// the basics, then hand them to a consultant or close. Mongolia and Seoul are two lists (backend crm/customers.go).
import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, ExternalLink, MessageCircle, MoreHorizontal, Phone, PhoneIncoming, Search, Settings } from 'lucide-react';
import type { Customer, CustomerAnswers, CustomerOptions, CustomerRegister, NewStudentMatch, NewStudentResult } from '@eduline/api';
import { api, ApiError, qs } from '../api';
import { useT } from '../i18n';
import { shortDate, stageInfo, useLocalState, usePortal, type Me } from '../lib';
import { useCustomersText } from '../customersText';
import { useNewStudentText } from '../newStudentText';
import { EMPTY, endingGap, GOALS, NO_ENDING, PARKED, SERVICES, samePhone, split, teamFor, useCustomerOptions, useCustomers, useOldCustomers, waitText, type Ending, type Side } from '../customers';
import { editsAll } from '../../shared/perms';
import type { Team } from '../../shared/teams';
import { Avatar, Badge, Callout, Card, ErrorBox, Modal, PageHeader, Popover, Segmented, Skeleton, plainStage, useToast } from '../components/ui';
import { useOpenRecord } from '../components/RecordView';
import { CaughtUp } from '../components/Cheer';
import { HomeTop } from '../components/HomeTop';
import { FeedbackFold } from '../components/Feedback';
import { SocialThread } from '../components/social/SocialThread';
import { DemoChat } from '../components/social/SocialChats';
import { splitName, useSocialThread } from '../social';
import { useSocialText } from '../socialText';
import { Fold, MyTasks } from './Homes';

export function CustomersScreen({ me, team }: { me: Me; team?: Team }) {
  const x = useCustomersText();
  const toast = useToast();
  const qc = useQueryClient();
  const sides = me.customerSides.length ? me.customerSides : (['mn'] as Side[]);
  const [saved, setSide] = useLocalState<Side>(`et_cc_side_${me.actual.email}`, sides[0]);
  const side = sides.includes(saved) ? saved : sides[0];
  const q = useCustomers(side, me.config.social);
  const [open, setOpen] = useState<Customer | null>(null);
  const [calling, setCalling] = useState(false);
  const refresh = () => { qc.invalidateQueries({ queryKey: ['customers'] }); qc.invalidateQueries({ queryKey: ['customers-old'] }); };
  const take = useMutation({
    mutationFn: ({ c, force }: { c: Customer; force?: boolean }) => api.post(`/api/customers/${c.id}/take`, { force: !!force }),
    onSuccess: (_, { c }) => { refresh(); setOpen({ ...c, mine: true }); },
    onError: (e) => { refresh(); toast(e instanceof ApiError && e.code === 'already_taken' ? x.alreadyTaken : e instanceof ApiError && e.code === 'already_done' ? x.alreadyDone : e.message, 'error'); },
  });
  const { waiting, mine, others } = split(q.data?.items || []);
  const late = waiting.filter((c) => c.late).length;
  const limit = q.data?.replyMinutes || 60;
  const row = (c: Customer, action: ReactNode) => <CustomerRow key={c.id} c={c} action={action} />;
  return (
    <div className="page home-focus">
      <HomeTop me={me} team={team} />
      <PageHeader title={x.title} subtitle={x.sub[side]} actions={(
        <>
          {sides.length > 1 && <Segmented value={side} onChange={setSide} options={sides.map((s) => ({ value: s, label: x.side[s] }))} />}
          {me.config.social && me.config.demo && <DemoChat side={side} />}
          <button className="btn btn-primary" onClick={() => setCalling(true)}><PhoneIncoming size={16} aria-hidden /> {x.newCall}</button>
        </>
      )} />
      {q.isLoading ? <Skeleton lines={5} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : (
        <>
          {mine.length > 0 && (
            <Card title={x.mine} count={mine.length} flush>
              <ul className="cc-list">{mine.map((c) => row(c, <button className="btn btn-primary btn-sm" onClick={() => setOpen(c)}>{x.go} <ArrowRight size={14} aria-hidden /></button>))}</ul>
            </Card>
          )}
          <Card title={x.waiting} count={waiting.length} flush>
            {late > 0 && <p className="cc-late">{x.late(late, waitText(limit, x))}</p>}
            {waiting.length ? (
              <ul className="cc-list">{waiting.map((c) => row(c, <button className="btn btn-sm cc-take" disabled={take.isPending} onClick={() => take.mutate({ c })}>{x.take}</button>))}</ul>
            ) : <CaughtUp>{x.waitingEmpty}</CaughtUp>}
          </Card>
          {q.data!.truncated && <p className="muted small">{x.truncated}</p>}
          <div className="folds">
            {others.length > 0 && (
              <Fold title={x.others(others.length)}>
                <ul className="cc-list">{others.map((c) => row(c, <button className="btn btn-sm" disabled={take.isPending} onClick={() => take.mutate({ c, force: true })}>{x.takeOver}</button>))}</ul>
              </Fold>
            )}
            {q.data!.old > 0 && (
              <Fold title={x.old(q.data!.old)} hint={x.oldHint(q.data!.oldAfterDays)}>
                <OldChats side={side} onTake={(c) => take.mutate({ c, force: true })} />
              </Fold>
            )}
            <FeedbackFold Fold={Fold} record />
          </div>
        </>
      )}
      <MyTasks me={me} />
      {editsAll(me.persona) && <div className="row-actions"><Link className="btn btn-ghost" to="/settings/rules?group=customers"><Settings size={16} aria-hidden /> {x.settings}</Link></div>}
      {open && <CustomerPanel key={open.id} c={open} side={side} sides={sides} portalUrl={me.config.portalUrl} onClose={() => { setOpen(null); refresh(); }} />}
      {calling && <CallDialog side={side} listed={q.data?.items || []} onTake={(c) => { setCalling(false); if (c.mine) setOpen(c); else take.mutate({ c, force: true }); }} onClose={() => { setCalling(false); refresh(); }} />}
    </div>
  );
}

function CustomerRow({ c, action, when }: { c: Customer; action: ReactNode; when?: ReactNode }) {
  const x = useCustomersText();
  const so = useSocialText();
  const portal = usePortal().data;
  const Kind = c.kind === 'call' ? Phone : MessageCircle;
  const name = c.name || x.unnamed;
  return (
    <li className="cc-row">
      <Avatar name={name} size={36} />
      <div className="cc-who">
        <b>{name}</b>
        <span className="muted small"><Kind size={13} aria-label={c.kind === 'call' ? x.call : x.chat} /> {[c.social && so.channel[c.social.channel], c.channel || (c.kind === 'call' ? x.call : x.chat), c.phone].filter(Boolean).join(' · ')}</span>
        {c.social?.lastText && <span className={`small social-last ${c.social.unread ? 'new' : 'muted'}`}>{c.social.lastText}</span>}
        {c.twin && <span className="row-actions"><Badge tone="warning" title={so.twinHint}>{so.twin}</Badge></span>}
        {(c.unknownSource || PARKED.includes(c.stageId)) && (
          <span className="row-actions">
            {c.unknownSource && <Badge tone="warning" title={x.unknownHint(c.unknownSource)}>{x.unknown}</Badge>}
            {PARKED.includes(c.stageId) && <Badge>{plainStage(stageInfo(portal, c.stageId).name)}</Badge>}
          </span>
        )}
      </div>
      <span className={`cc-wait ${c.late ? 'today-late' : ''}`}>{when ?? (c.takenAt ? (c.mine ? '' : x.takenBy(c.takenBy)) : (c.waitedMinutes < 1 ? x.now : x.waited(waitText(c.waitedMinutes, x))))}</span>
      {action}
    </li>
  );
}

function OldChats({ side, onTake }: { side: Side; onTake: (c: Customer) => void }) {
  const x = useCustomersText();
  const { lang } = useT();
  const [text, setText] = useState('');
  const [q, setQ] = useState('');
  useEffect(() => { const id = setTimeout(() => setQ(text.trim().length >= 2 ? text.trim() : ''), 300); return () => clearTimeout(id); }, [text]);
  const old = useOldCustomers(side, q, true);
  return (
    <div className="stack cc-old">
      <label className="app-search"><Search size={16} aria-hidden /><input value={text} onChange={(e) => setText(e.target.value)} placeholder={x.oldSearch} aria-label={x.oldSearch} /></label>
      {old.isLoading ? <Skeleton lines={3} /> : old.error ? <ErrorBox error={old.error} onRetry={() => old.refetch()} /> : !old.data!.items.length ? <p className="muted">{x.oldNone}</p> : (
        <>
          <ul className="cc-list">{old.data!.items.map((c) => <CustomerRow key={c.id} c={c} when={shortDate(c.lastActivity, lang)} action={<button className="btn btn-sm" onClick={() => onTake(c)}>{x.take}</button>} />)}</ul>
          {old.data!.total > old.data!.items.length && <p className="muted small">{x.oldMore(old.data!.items.length, old.data!.total)}</p>}
        </>
      )}
    </div>
  );
}

/* ───────────── the talk ───────────── */

function Chips<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: { value: T; label: string }[]; onChange: (v: T) => void }) {
  return (
    <div className="form-row" role="group" aria-label={label}>
      <span className="form-label">{label}</span>
      <div className="cc-chips">{options.map((o) => <button key={o.value} type="button" className={`cc-chip ${value === o.value ? 'on' : ''}`} aria-pressed={value === o.value} onClick={() => onChange(o.value)}>{o.label}</button>)}</div>
    </div>
  );
}

/** What they want (service, goal, when, note), then how it ends. The same form for a chat, a caller and a walk-in. */
function TalkForm({ side, a, setA, end, setEnd, options, problem, person }: {
  person?: ReactNode; side: Side; a: CustomerAnswers; setA: (a: CustomerAnswers) => void; end: Ending; setEnd: (e: Ending) => void; options?: CustomerOptions; problem: string;
}) {
  const x = useCustomersText();
  const consultants = options?.teams.find((t) => t.team === end.team)?.consultants || [];
  const toTeam = (team: string) => {
    const list = options?.teams.find((t) => t.team === team)?.consultants || [];
    setEnd({ ...end, outcome: 'consult', team, consultantId: list.some((c) => c.id === end.consultantId) ? end.consultantId : list.length === 1 ? list[0].id : 0 });
  };
  return (
    <div className="stack">
      <Chips label={side === 'mn' ? x.service : x.level} value={a.service} options={SERVICES[side].map((s) => ({ value: s, label: x.services[s] }))}
        onChange={(service) => { setA({ ...a, service }); const team = teamFor(service, options); if (end.outcome === 'consult' && team) toTeam(team); }} />
      <Chips label={x.goal} value={a.goal} options={GOALS.map((g) => ({ value: g, label: x.goals[g] }))} onChange={(goal) => setA({ ...a, goal })} />
      {a.goal === 'school' && <label className="form-row"><span className="form-label">{x.byWhen}</span><input value={a.byWhen} maxLength={100} placeholder={x.byWhenPh} onChange={(e) => setA({ ...a, byWhen: e.target.value })} /></label>}
      <label className="form-row"><span className="form-label">{x.note}</span><textarea rows={2} value={a.note} maxLength={2000} placeholder={x.notePh} onChange={(e) => setA({ ...a, note: e.target.value })} /></label>
      <div className="cc-next">
        <div className="form-row">
          <span className="form-label">{x.decide}</span>
          <div className="cc-ends">
            <button type="button" className={`cc-end ${end.outcome === 'consult' ? 'on' : ''}`} aria-pressed={end.outcome === 'consult'} onClick={() => toTeam(end.team || teamFor(a.service, options))}>{x.consult}</button>
            <button type="button" className={`cc-end ${end.outcome === 'question' ? 'on' : ''}`} aria-pressed={end.outcome === 'question'} onClick={() => setEnd({ ...end, outcome: 'question' })}>{x.question}</button>
          </div>
        </div>
        {end.outcome === 'consult' && (
          <>
            {(options?.teams.length || 0) > 1 && <Chips label={x.team} value={end.team} options={options!.teams.map((t) => ({ value: t.team, label: x.teams[t.team] }))} onChange={toTeam} />}
            {end.team && (consultants.length ? (
              <label className="form-row"><span className="form-label">{x.consultant}</span>
                <select value={end.consultantId || ''} onChange={(e) => setEnd({ ...end, consultantId: Number(e.target.value) })}>
                  <option value="">{x.pick}</option>
                  {consultants.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </select>
              </label>
            ) : <Callout tone="warning">{x.noConsultants}</Callout>)}
            {person}
          </>
        )}
        {end.outcome === 'question' && <Chips label={x.reason} value={end.reason} options={(options?.reasons || []).map((r) => ({ value: r, label: r }))} onChange={(reason) => setEnd({ ...end, reason })} />}
        {problem && <span className="form-error small" role="alert" ref={(el) => el?.scrollIntoView({ block: 'nearest' })}>{problem}</span>}
      </div>
    </div>
  );
}

/** The people a phone already belongs to. One with a consultant gets the chat; a person says so, nothing is joined by itself. */
function KnownPeople({ matches, busy, onGive, onThem, onOther }: {
  matches: NewStudentMatch[]; busy: boolean; onGive: (contactId: number, categoryId: number) => void; onThem?: (contactId: number) => void; onOther?: () => void;
}) {
  const x = useSocialText();
  const s = useNewStudentText();
  const active = matches.flatMap((m) => m.programmes).find((p) => p.open);
  return (
    <Callout tone="warning" title={x.already(active?.consultant || '')}>
      <p>{x.alreadySub}</p>
      {matches.map((m) => {
        const open = m.programmes.find((p) => p.open);
        return (
          <div key={m.contactId} className="ns-match">
            <b>{m.name || s.hidden}</b>
            <ul className="small muted">
              {m.programmes.map((p, i) => <li key={i}>{s.programmes[p.categoryId]} · {p.open ? s.active : s.ended}{p.consultant && ` · ${s.with(p.consultant)}`}</li>)}
              {!m.programmes.length && <li>{s.noProgramme}</li>}
            </ul>
            <div className="row-actions">
              {open ? <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => onGive(m.contactId, open.categoryId)}>{x.giveTo}</button>
                : onThem && <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => onThem(m.contactId)}>{x.sameNew}</button>}
            </div>
          </div>
        );
      })}
      {onOther && <button type="button" className="btn btn-sm" disabled={busy} onClick={onOther}>{x.different}</button>}
    </Callout>
  );
}

type FinishResult = { ok: boolean; matches: NewStudentMatch[] };

/** A chat of a page (c.social) has the messages beside the form, and asks who the person is; the others are Bitrix24's. */
function CustomerPanel({ c, side, sides, portalUrl, onClose }: { c: Customer; side: Side; sides: Side[]; portalUrl: string; onClose: () => void }) {
  const x = useCustomersText();
  const toast = useToast();
  const options = useCustomerOptions(side);
  const [a, setA] = useState<CustomerAnswers>(c.answers);
  const [end, setEnd] = useState<Ending>(NO_ENDING);
  const [problem, setProblem] = useState('');
  const [more, setMore] = useState(false);
  const so = useSocialText();
  const s = useNewStudentText();
  const chat = useSocialThread(c.social?.threadId ?? 0, !!c.social).data;
  const [tab, setTab] = useState<'chat' | 'form'>('chat');
  const [who, setWho] = useState({ ...splitName(c.name), phoneCountry: (side === 'kr' ? '82' : '976') as Country, phone: '' });
  const [matches, setMatches] = useState<NewStudentMatch[]>([]);
  const found = c.social?.hasCard ? undefined : chat?.phones[0];
  const written = useQuery({
    queryKey: ['customer-lookup', found?.country, found?.phone], enabled: !!found, staleTime: 60_000, retry: false,
    queryFn: () => api.get<{ matches: NewStudentMatch[] }>(`/api/customers/lookup?${qs({ phoneCountry: found!.country, phone: found!.phone })}`),
  }).data?.matches.filter((m) => m.programmes.some((p) => p.open)) || [];
  const fail = (e: Error) => {
    const gone = e instanceof ApiError && (e.code === 'already_done' ? x.alreadyDone : e.code === 'already_taken' ? x.alreadyTaken : '');
    const mine = e instanceof ApiError && c.social ? (e.code === 'bad_phone' ? x.needPhone : e.code === 'bad_name' ? x.needName : e.code === 'already_open' ? x.alreadyOpen : s.errors[e.code]) : '';
    if (mine) { setProblem(mine); return; }
    toast(gone || e.message, 'error');
    if (gone) onClose(); // a colleague has them now: nothing here can be saved any more
  };
  const finish = useMutation({
    mutationFn: (choice: { contactId?: number; separate?: boolean }) => api.post<FinishResult>(`/api/customers/${c.id}/finish`, c.social ? { ...a, ...end, ...who, ...choice } : { ...a, ...end }),
    onSuccess: (r) => {
      if (!r.ok) { setMatches(r.matches); setTab('form'); return; }
      toast(end.outcome === 'consult' ? x.handed(options.data?.teams.flatMap((t) => t.consultants).find((p) => p.id === end.consultantId)?.name || '') : x.closed);
      onClose();
    },
    onError: fail,
  });
  const give = useMutation({
    mutationFn: ({ phoneCountry, phone, contactId, categoryId }: { phoneCountry: string; phone: string; contactId: number; categoryId: number }) => api.post(`/api/customers/${c.id}/link`, { phoneCountry, phone, contactId, categoryId }),
    onSuccess: () => { toast(so.given); onClose(); },
    onError: fail,
  });
  const act = useMutation({ mutationFn: ({ what, body }: { what: string; body?: unknown }) => api.post(`/api/customers/${c.id}/${what}`, body || {}), onSuccess: onClose, onError: fail });
  // What was typed is kept whichever way the window closes
  const keep = useMutation({ mutationFn: () => api.put(`/api/customers/${c.id}/answers`, a), onSuccess: onClose, onError: fail });
  const leave = () => (JSON.stringify(a) === JSON.stringify(c.answers) ? onClose() : keep.mutate());
  const busy = finish.isPending || act.isPending || keep.isPending || give.isPending;
  const submit = () => {
    const gap = c.social && end.outcome === 'consult' && !who.firstName.trim() ? 'needName' : endingGap(end);
    setProblem(gap ? x[gap] : '');
    if (!gap) finish.mutate({}); else setTab('form');
  };
  const other: Side = side === 'mn' ? 'kr' : 'mn';
  const person = c.social && (
    <div className="stack social-who">
      {c.social.hasCard && <p className="muted small">{so.hadCard}</p>}
      <div className="ns-two">
        <label className="form-row"><span className="form-label">{x.lastName}</span><input value={who.lastName} maxLength={80} autoComplete="off" onChange={(e) => setWho({ ...who, lastName: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{x.firstName}</span><input value={who.firstName} maxLength={80} autoComplete="off" onChange={(e) => { setWho({ ...who, firstName: e.target.value }); setProblem(''); }} /></label>
      </div>
      <div className="form-row">
        <label className="form-label" htmlFor="social-phone">{x.phone} <span className="muted">({s.optional})</span></label>
        <div className="ns-phone">
          <select value={who.phoneCountry} aria-label={s.country} onChange={(e) => setWho({ ...who, phoneCountry: e.target.value as Country })}>
            <option value="976">+976</option><option value="82">+82</option><option value="other">{s.other}</option>
          </select>
          <input id="social-phone" type="tel" autoComplete="off" value={who.phone} onChange={(e) => { setWho({ ...who, phone: e.target.value }); setMatches([]); setProblem(''); }} />
        </div>
        {found && !who.phone ? <button type="button" className="btn btn-sm social-use" onClick={() => setWho({ ...who, phoneCountry: found.country, phone: found.phone })}>{so.phoneFound}: {found.phone} · {so.use}</button>
          : <small className="muted">{so.phoneMissing}</small>}
      </div>
    </div>
  );
  const form = (
    <div className="stack">
      {matches.length > 0 ? <KnownPeople matches={matches} busy={busy} onGive={(contactId, categoryId) => give.mutate({ ...who, contactId, categoryId })} onThem={(contactId) => finish.mutate({ contactId })} onOther={() => finish.mutate({ separate: true })} />
        : written.length > 0 && <KnownPeople matches={written} busy={busy} onGive={(contactId, categoryId) => give.mutate({ phoneCountry: found!.country, phone: found!.phone, contactId, categoryId })} />}
      {options.error ? <ErrorBox error={options.error} onRetry={() => options.refetch()} /> : <TalkForm side={side} a={a} setA={setA} end={end} setEnd={(e) => { setEnd(e); setProblem(''); }} options={options.data} problem={problem} person={person} />}
    </div>
  );
  return (
    <Modal size={c.social ? 'xl' : 'md'} title={c.social ? `${c.name || x.unnamed} · ${so.channel[c.social.channel]}` : c.name || x.unnamed} onClose={leave} footer={(
      <>
        <button className="btn" disabled={busy} onClick={leave}>{x.later}</button>
        {end.outcome && <button className="btn btn-primary" disabled={busy} onClick={submit}>{busy ? x.working : end.outcome === 'consult' ? x.handOver : x.close}</button>}
      </>
    )}>
      <div className={`stack ${c.social ? 'social-window' : ''}`}>
        <div className="cc-contact">
          {c.phone && <a className="btn btn-sm" href={`tel:${c.phone}`}><Phone size={14} aria-hidden /> {c.phone}</a>}
          {c.kind === 'chat' && !c.social && portalUrl && <a className="btn btn-sm" href={`${portalUrl}/crm/deal/details/${c.id}/`} target="_blank" rel="noreferrer noopener"><ExternalLink size={14} aria-hidden /> {x.openChat}</a>}
          <Popover align="right" open={more} setOpen={setMore} trigger={<button type="button" className="icon-btn" aria-label={x.more} title={x.more} aria-expanded={more} onClick={() => setMore(!more)}><MoreHorizontal size={18} /></button>}>
            <button className="menu-item" disabled={busy} onClick={() => act.mutate({ what: 'release' })}>{x.release}</button>
            <button className="menu-item" disabled={busy} onClick={() => act.mutate({ what: 'side', body: { side: other } })}>{x.toSide(x.side[other])}</button>
          </Popover>
        </div>
        {c.unknownSource && sides.length > 0 && <Callout tone="warning">{x.unknownHint(c.unknownSource)}</Callout>}
        {c.social ? (
          <>
            <div className="social-tabs"><Segmented value={tab} onChange={setTab} options={[{ value: 'chat', label: so.chat }, { value: 'form', label: <>{so.form}{(written.length > 0 || matches.length > 0) && <> <span className="count count-alert" title={so.already('')}>!</span></>}</> }]} /></div>
            <div className={`social-panel show-${tab}`}>
              <section aria-label={so.chat}><SocialThread id={c.social.threadId} onDeleted={onClose} /></section>
              <section aria-label={so.form}>{form}</section>
            </div>
          </>
        ) : form}
      </div>
    </Modal>
  );
}

/* ───────────── a caller or a walk-in ───────────── */

type Country = CustomerRegister['phoneCountry'];

/** The phone first (who is it, who has them), then the same talk as a chat; saved when it is over. */
function CallDialog({ side, listed, onTake, onClose }: { side: Side; listed: Customer[]; onTake: (c: Customer) => void; onClose: () => void }) {
  const x = useCustomersText();
  const s = useNewStudentText();
  const toast = useToast();
  const openRecord = useOpenRecord();
  const options = useCustomerOptions(side);
  const [channel, setChannel] = useState<'call' | 'walk_in'>('call');
  const [phoneCountry, setCountry] = useState<Country>(side === 'kr' ? '82' : '976');
  const [phone, setPhone] = useState('');
  const [found, setFound] = useState<{ matches: NewStudentMatch[]; complete: boolean } | null>(null);
  const [who, setWho] = useState<{ contactId?: number; separate?: boolean } | null>(null);
  const [lastName, setLastName] = useState('');
  const [firstName, setFirstName] = useState('');
  const [a, setA] = useState<CustomerAnswers>(EMPTY);
  const [end, setEnd] = useState<Ending>(NO_ENDING);
  const [problem, setProblem] = useState('');
  // Bitrix24 makes a deal for a phone call by itself, so the caller is often in the list already
  const [waiting, setWaiting] = useState<Customer | null>(null);
  const look = useMutation({
    mutationFn: async () => {
      const here = samePhone(listed, phone) || samePhone((await api.get<{ items: Customer[] }>(`/api/customers/old?${qs({ side, q: phone.replace(/\D/g, '') })}`)).items, phone);
      const r = await api.get<{ matches: NewStudentMatch[]; complete: boolean }>(`/api/customers/lookup?${qs({ phoneCountry, phone })}`);
      return { ...r, here: here || null };
    },
    onSuccess: (r) => { setWaiting(r.here); setFound(r); setWho(r.matches.length || r.here ? null : {}); },
    onError: (e) => setProblem(e instanceof ApiError && e.code === 'bad_phone' ? x.needPhone : e.message),
  });
  const save = useMutation({
    mutationFn: () => api.post<NewStudentResult>('/api/customers', { ...a, ...end, side, channel, phoneCountry, phone, firstName, lastName, ...who }),
    onSuccess: (r) => {
      if (!r.created) { setFound({ matches: r.matches || [], complete: true }); setWho(null); return; }
      toast(x.registered);
      onClose();
    },
    onError: (e) => setProblem(e instanceof ApiError && e.code === 'already_open' ? x.alreadyOpen : e instanceof ApiError && e.code === 'bad_name' ? x.needName : (e instanceof ApiError && s.errors[e.code]) || e.message),
  });
  const check = (e: FormEvent) => {
    e.preventDefault();
    if (phone.replace(/\D/g, '').length < 6) { setProblem(x.needPhone); return; }
    setProblem('');
    look.mutate();
  };
  const submit = () => {
    const gap = end.outcome === 'consult' && !firstName.trim() ? 'needName' : endingGap(end);
    setProblem(gap ? x[gap] : '');
    if (!gap) save.mutate();
  };
  const pick = (m: NewStudentMatch) => {
    setWho({ contactId: m.contactId });
    const [last, ...first] = m.name.split(' ');
    setLastName(first.length ? last : ''); setFirstName(first.join(' ') || last);
  };

  if (!found || !who) {
    return (
      <Modal title={x.newCall} size="sm" onClose={onClose} footer={found ? (
        <>
          <button className="btn" onClick={() => setFound(null)}>{x.back}</button>
          <button className="btn" onClick={() => setWho({ separate: true })}>{x.isOther}</button>
        </>
      ) : (
        <>
          <button className="btn" onClick={onClose}>{x.cancel}</button>
          <button className="btn btn-primary" type="submit" form="cc-phone" disabled={look.isPending}>{look.isPending ? x.checking : x.check}</button>
        </>
      )}>
        {found ? (
          <div className="stack">
            {waiting && (
              <div className="ns-match">
                <b>{waiting.name || x.unnamed}</b><p>{waiting.takenAt && !waiting.mine ? x.takenBy(waiting.takenBy) : x.inList}</p>
                <div className="row-actions"><button className="btn btn-primary btn-sm" onClick={() => onTake(waiting)}>{waiting.mine ? x.go : waiting.takenAt ? x.takeOver : x.take}</button></div>
              </div>
            )}
            {(!waiting || found.matches.some((m) => m.programmes.length)) && <p><b>{x.known}</b></p>}
            {(waiting ? found.matches.filter((m) => m.programmes.length) : found.matches).map((m) => {
              const active = m.programmes.find((p) => p.open);
              const card = m.programmes.find((p) => p.dealId)?.dealId;
              return (
                <div key={m.contactId} className="ns-match">
                  <b>{m.name || s.hidden}</b>
                  {active?.consultant ? <p>{x.knownWith(active.consultant)}</p> : null}
                  <ul className="small muted">
                    {m.programmes.map((p, i) => <li key={i}>{s.programmes[p.categoryId]} · {p.open ? s.active : s.ended}{p.consultant && ` · ${s.with(p.consultant)}`}</li>)}
                    {!m.programmes.length && <li>{s.noProgramme}</li>}
                  </ul>
                  <div className="row-actions">
                    <button className={`btn btn-sm ${waiting ? '' : 'btn-primary'}`} onClick={() => pick(m)}>{x.isThem}</button>
                    {card && <button className="btn btn-sm" onClick={() => { onClose(); openRecord({ entityTypeId: 2, id: card }); }}>{x.open}</button>}
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <form id="cc-phone" className="stack" onSubmit={check} noValidate>
            <p className="muted">{x.phoneFirst}</p>
            <div className="form-row">
              <label className="form-label" htmlFor="cc-phone-input">{x.phone}</label>
              <div className="ns-phone">
                <select value={phoneCountry} aria-label={s.country} onChange={(e) => setCountry(e.target.value as Country)}>
                  <option value="976">+976</option><option value="82">+82</option><option value="other">{s.other}</option>
                </select>
                <input id="cc-phone-input" type="tel" autoFocus autoComplete="off" value={phone} aria-invalid={!!problem} onChange={(e) => { setPhone(e.target.value); setProblem(''); }} />
              </div>
              {problem && <span className="form-error small" role="alert">{problem}</span>}
            </div>
          </form>
        )}
      </Modal>
    );
  }
  return (
    <Modal title={x.newCall} onClose={onClose} footer={(
      <>
        <button className="btn" onClick={() => { setFound(null); setWho(null); setProblem(''); }}>{x.back}</button>
        {end.outcome && <button className="btn btn-primary" disabled={save.isPending} onClick={submit}>{save.isPending ? x.working : end.outcome === 'consult' ? x.register : x.registerClose}</button>}
      </>
    )}>
      <div className="stack">
        <p className="muted">{phone}{!found.matches.length && ` · ${x.isNew}`}{!found.complete && ` ${x.incomplete}`}</p>
        <Chips label={x.how} value={channel} options={[{ value: 'call', label: x.called }, { value: 'walk_in', label: x.walkedIn }]} onChange={setChannel} />
        <div className="ns-two">
          <label className="form-row"><span className="form-label">{x.lastName}</span><input value={lastName} maxLength={80} autoComplete="off" onChange={(e) => setLastName(e.target.value)} /></label>
          <label className="form-row"><span className="form-label">{x.firstName}</span><input value={firstName} maxLength={80} autoComplete="off" onChange={(e) => { setFirstName(e.target.value); setProblem(''); }} /></label>
        </div>
        <TalkForm side={side} a={a} setA={setA} end={end} setEnd={(e) => { setEnd(e); setProblem(''); }} options={options.data} problem={problem} />
      </div>
    </Modal>
  );
}

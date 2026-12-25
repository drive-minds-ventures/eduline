// Цаг бүртгэл (/hours): your own hours, the hours of the people you look after (what needs a look first), and, for
// admins, the places where people may clock in. The button itself is in the top bar (components/ClockButton).
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { NavLink, Navigate, Route, Routes } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Download, ExternalLink, LocateFixed, MapPin, Pencil, Plus } from 'lucide-react';
import { api } from '../api';
import {
  C, counted, fmtDistance, fmtMinutes, hhmm, mapLink, metresBetween, officeTime, parseCoords, useClockMe, useShifts, whereAmI,
  type ClockMark, type ClockPerson, type ClockPlace, type ClockShift,
} from '../clock';
import { useClockT } from '../clockText';
import { ClockError } from '../components/ClockButton';
import { Badge, Callout, Card, EmptyState, Modal, PageHeader, Segmented, Skeleton, useToast } from '../components/ui';
import { monthOf } from '../finance';
import { MonthPicker } from './FinancePayroll';

export function ClockScreen() {
  const t = useClockT();
  const q = useClockMe();
  if (q.isLoading) return <div className="page"><Skeleton lines={4} /></div>;
  if (!q.data) return <div className="page"><ClockError error={q.error} /></div>;
  const me = q.data;
  const tabs = (['mine', 'team', 'places'] as const).filter((x) => (x === 'mine' ? true : x === 'team' ? me.team : me.admin));
  return (
    <div className="page">
      <PageHeader title={t.nav} subtitle={t.sub} />
      {tabs.length > 1 && (
        <nav className="tabs tabs-nav" aria-label={t.nav}>
          {tabs.map((x) => <NavLink key={x} to={`/hours/${x}`}>{t.tabs[x]}{x === 'team' && me.toCheck > 0 && ` (${me.toCheck})`}</NavLink>)}
        </nav>
      )}
      <Routes>
        <Route path="mine" element={<Mine />} />
        {me.team && <Route path="team" element={<Team startWithCheck={me.toCheck > 0} />} />}
        {me.admin && <Route path="places" element={<Places />} />}
        <Route path="*" element={<Navigate to="/hours/mine" replace />} />
      </Routes>
    </div>
  );
}

/* ───────────── Entries ───────────── */

function Status({ s }: { s: ClockShift }) {
  const t = useClockT();
  if (s.removed) return <Badge>{t.st.removed}</Badge>;
  if (s.forgotten) return <Badge tone="danger">{t.st.forgotten}</Badge>;
  if (s.needsCheck) return <Badge tone="warning">{t.st.check}</Badge>;
  if (!s.endedAt) return <Badge tone="success">{t.st.working}</Badge>;
  if (s.changes.some((c) => c.action === 'edit' || c.action === 'add')) return <Badge tone="info">{t.st.edited}</Badge>;
  return <Badge>{t.st.ok}</Badge>;
}

function useMarkText() {
  const t = useClockT();
  return (k: ClockMark) => t.mark[k.status](k.place || '', fmtDistance(k.distanceM || 0, t), fmtDistance(k.accuracyM || 0, t));
}

/** Why an entry needs a look, in a line: the sides that aren't plainly at an office, with the person's reason. */
function Why({ s }: { s: ClockShift }) {
  const text = useMarkText();
  const odd = [s.start, s.end].filter((k): k is ClockMark => !!k && k.status !== 'ok');
  const lines = [...new Set(odd.map((k) => [text(k), k.reason && `“${k.reason}”`].filter(Boolean).join(' · ')))];
  return <>{lines.map((l) => <div key={l} className="muted small">{l}</div>)}</>;
}

const times = (s: ClockShift) => `${hhmm(s.startedAt, s.branch)}–${s.endedAt ? hhmm(s.endedAt, s.branch) : '…'}`;

function ShiftTable({ list, people, onOpen, onConfirm }: { list: ClockShift[]; people?: boolean; onOpen: (s: ClockShift) => void; onConfirm?: (s: ClockShift) => void }) {
  const t = useClockT();
  return (
    <Card flush>
      <div className="table-wrap">
        <table className="table table-click clock-table">
          <thead><tr>{people && <th>{t.colPerson}</th>}<th>{t.colDay}</th><th>{t.colTime}</th><th className="num">{t.colHours}</th><th>{t.colStatus}</th>{onConfirm && <th />}</tr></thead>
          <tbody>
            {list.map((s) => (
              <tr key={s.id} className={s.removed ? 'clock-removed' : ''} onClick={() => onOpen(s)}>
                {people && <td><b>{s.name}</b></td>}
                <td><button type="button" className="link-btn" title={t.details} onClick={(e) => { e.stopPropagation(); onOpen(s); }}>{s.workDate}</button></td>
                <td className="tnum">{times(s)}{onConfirm && <Why s={s} />}</td>
                <td className="num">{s.endedAt ? fmtMinutes(s.minutes) : ''}</td>
                <td><Status s={s} /></td>
                {onConfirm && (
                  <td className="clock-actions" onClick={(e) => e.stopPropagation()}>
                    {s.endedAt && <button className="btn btn-sm" onClick={() => onConfirm(s)}><Check size={15} />{t.confirm}</button>}
                    <button className="btn btn-sm btn-ghost" onClick={() => onOpen(s)}><Pencil size={15} />{t.correct}</button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

function Mine() {
  const t = useClockT();
  const [month, setMonth] = useState(() => monthOf());
  const [open, setOpen] = useState<ClockShift | null>(null);
  const q = useShifts('mine', month);
  const list = q.data || [];
  const waiting = list.filter((s) => s.needsCheck && s.endedAt).reduce((n, s) => n + s.minutes, 0);
  return (
    <div className="stack">
      <div className="row-actions"><MonthPicker month={month} setMonth={setMonth} /></div>
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <ClockError error={q.error} /> : list.length === 0 ? <Card><EmptyState title={t.none} /></Card> : (
        <>
          <div className="stats stats-3">
            <div className="stat"><div className="stat-top"><span className="stat-label">{t.total}</span></div><div className="stat-value">{fmtMinutes(list.reduce((n, s) => n + counted(s), 0))}</div></div>
            {waiting > 0 && <div className="stat"><div className="stat-top"><span className="stat-label">{t.waiting}</span></div><div className="stat-value">{fmtMinutes(waiting)}</div><div className="stat-hint">{t.waitingHint}</div></div>}
          </div>
          <ShiftTable list={list} onOpen={setOpen} />
        </>
      )}
      {open && <ShiftModal shift={open} onClose={() => setOpen(null)} />}
    </div>
  );
}

type View = 'check' | 'people' | 'all';

function Team({ startWithCheck }: { startWithCheck: boolean }) {
  const t = useClockT();
  const qc = useQueryClient();
  const toast = useToast();
  const [view, setView] = useState<View>(startWithCheck ? 'check' : 'people');
  const [month, setMonth] = useState(() => monthOf());
  const [who, setWho] = useState('');
  const [open, setOpen] = useState<ClockShift | null>(null);
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const q = useShifts(view === 'check' ? 'check' : 'team', month);
  const all = useMemo(() => q.data || [], [q.data]);
  const people = useMemo(() => {
    const by = new Map<string, { id: string; name: string; days: Set<string>; minutes: number; waiting: number }>();
    for (const s of all) {
      if (s.removed) continue;
      const p = by.get(s.accountId) || { id: s.accountId, name: s.name, days: new Set<string>(), minutes: 0, waiting: 0 };
      p.days.add(s.workDate); p.minutes += counted(s); p.waiting += s.needsCheck || s.forgotten ? 1 : 0;
      by.set(s.accountId, p);
    }
    return [...by.values()].sort((a, b) => a.name.localeCompare(b.name));
  }, [all]);
  const list = view === 'all' && who ? all.filter((s) => s.accountId === who) : all;
  const ready = list.filter((s) => s.endedAt);
  const confirm = async (l: ClockShift[]) => {
    setBusy(true); setErr(null);
    try {
      await api.post(`${C}/confirm`, { ids: l.map((s) => s.id) });
      toast(t.saved);
    } catch (e) { setErr(e); } finally { setBusy(false); void qc.invalidateQueries({ queryKey: ['clock'] }); }
  };
  const file = useExport(true); // the accountant works pay out from it
  const excel = () => file.save(`hours-${month}`, `${t.nav} · ${month}`, '', [
    [t.colPerson, t.colDay, t.start, t.end, t.colHours, t.colStatus],
    ...list.filter((s) => !s.removed).map((s) => [s.name, s.workDate, hhmm(s.startedAt, s.branch), s.endedAt ? hhmm(s.endedAt, s.branch) : '', Math.round((s.minutes / 60) * 100) / 100,
      s.forgotten ? t.st.forgotten : s.needsCheck ? t.st.check : s.endedAt ? t.st.ok : t.st.working]),
  ]);
  return (
    <div className="stack">
      <div className="row-actions">
        <Segmented value={view} onChange={(v) => { setView(v); setWho(''); }} options={(['check', 'people', 'all'] as View[]).map((v) => ({ value: v, label: t.view[v] }))} />
        {view !== 'check' && <MonthPicker month={month} setMonth={setMonth} />}
        {view === 'all' && people.length > 1 && (
          <select className="clock-who" value={who} onChange={(e) => setWho(e.target.value)} aria-label={t.colPerson}>
            <option value="">{t.everyone}</option>{people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        )}
        <span className="grow" />
        {file.allowed && view === 'all' && list.length > 0 && <button className="btn" onClick={excel}><Download size={16} />{t.excel}</button>}
        {view === 'check' && ready.length > 1 && <button className="btn" disabled={busy} onClick={() => confirm(ready)}><Check size={16} />{t.confirmAll(ready.length)}</button>}
        <button className="btn" onClick={() => setAdding(true)}><Plus size={16} />{t.add}</button>
      </div>
      {!!err && <ClockError error={err} />}
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <ClockError error={q.error} />
        : list.length === 0 ? <Card><EmptyState title={view === 'check' ? t.allChecked : t.nonePeople}>{view === 'check' ? t.allCheckedHint : undefined}</EmptyState></Card>
          : view === 'people' ? (
            <Card flush>
              <div className="table-wrap">
                <table className="table table-click">
                  <thead><tr><th>{t.colPerson}</th><th className="num">{t.colDays}</th><th className="num">{t.colHours}</th><th>{t.waiting}</th></tr></thead>
                  <tbody>
                    {people.map((p) => (
                      <tr key={p.id} onClick={() => { setWho(p.id); setView('all'); }}>
                        <td><button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setWho(p.id); setView('all'); }}><b>{p.name}</b></button></td>
                        <td className="num">{p.days.size}</td><td className="num">{fmtMinutes(p.minutes)}</td>
                        <td>{p.waiting > 0 && <Badge tone="warning">{p.waiting}</Badge>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          ) : <ShiftTable list={list} people onOpen={setOpen} onConfirm={view === 'check' ? (s) => void confirm([s]) : undefined} />}
      {open && <ShiftModal shift={open} onClose={() => setOpen(null)} />}
      {adding && <AddModal onClose={() => setAdding(false)} />}
    </div>
  );
}

/** Saves a correction, and closes with a word when it worked. */
function useSave(onClose: () => void) {
  const t = useClockT();
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const save = async (fn: () => Promise<unknown>, done = t.saved) => {
    setBusy(true); setErr(null);
    try { await fn(); void qc.invalidateQueries({ queryKey: ['clock'] }); toast(done); onClose(); } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return { busy, err, save };
}

/** One entry: where it was clocked and what changed since; whoever looks after the person corrects it here. */
function ShiftModal({ shift: s, onClose }: { shift: ClockShift; onClose: () => void }) {
  const t = useClockT();
  const text = useMarkText();
  const { busy, err, save } = useSave(onClose);
  const was = { start: officeTime(s.startedAt, s.branch), end: s.endedAt ? officeTime(s.endedAt, s.branch) : '' };
  const [x, setX] = useState(was);
  const [reason, setReason] = useState('');
  const changed = x.start !== was.start || x.end !== was.end;
  const footer = s.canEdit ? (
    <>
      <button className="btn btn-ghost clock-remove" disabled={busy || !reason.trim()} title={reason.trim() ? undefined : t.why} onClick={() => save(() => api.post(`${C}/shifts/${s.id}/remove`, { reason }))}>{t.remove}</button>
      <span className="grow" />
      <button className="btn" onClick={onClose}>{t.cancel}</button>
      <button className="btn btn-primary" disabled={busy || !changed || !reason.trim() || !x.start} onClick={() => save(() => api.patch(`${C}/shifts/${s.id}`, { ...x, reason }))}>{t.save}</button>
    </>
  ) : <button className="btn" onClick={onClose}>{t.close}</button>;
  const mark = (label: string, at: string, k: ClockMark | null) => k && (
    <tr><td>{label}</td><td className="tnum">{at}</td><td>{text(k)}{k.reason && <div className="muted small">“{k.reason}”</div>}</td></tr>
  );
  return (
    <Modal title={`${s.name} · ${s.workDate}`} onClose={onClose} footer={footer}>
      <div className="stack">
        <table className="table"><tbody>
          {mark(t.start, was.start.slice(11), s.start)}
          {mark(t.end, was.end.slice(11), s.end)}
        </tbody></table>
        {s.locked && <Callout tone="info">{t.locked}</Callout>}
        {s.canEdit && (
          <>
            <TimeFields x={x} setX={setX} branch={s.branch} openEnd={!s.endedAt} />
            <ReasonField reason={reason} setReason={setReason} />
          </>
        )}
        {!!err && <ClockError error={err} />}
        {s.changes.length > 0 && (
          <div>
            <div className="form-label">{t.history}</div>
            <ul className="fin-list">
              {s.changes.map((c, i) => (
                <li key={i}><b>{c.by}</b> {t.act[c.action]} <span className="muted small">{officeTime(c.at, s.branch).replace('T', ' ')}
                  {c.oldStarted && c.action === 'edit' && ` · ${t.was} ${hhmm(c.oldStarted, s.branch)}–${c.oldEnded ? hhmm(c.oldEnded, s.branch) : '…'}`}{c.reason && ` · “${c.reason}”`}</span></li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </Modal>
  );
}

function TimeFields({ x, setX, branch, openEnd }: { x: { start: string; end: string }; setX: (x: { start: string; end: string }) => void; branch: 'mn' | 'kr'; openEnd?: boolean }) {
  const t = useClockT();
  return (
    <div className="ns-two">
      <label className="form-row"><span className="form-label">{t.start}</span><input type="datetime-local" value={x.start} onChange={(e) => setX({ ...x, start: e.target.value })} /></label>
      <label className="form-row"><span className="form-label">{t.end}</span><input type="datetime-local" value={x.end} onChange={(e) => setX({ ...x, end: e.target.value })} /></label>
      <span className="muted small">{t.zone[branch]}{openEnd && `. ${t.endOpen}`}</span>
    </div>
  );
}

function ReasonField({ reason, setReason }: { reason: string; setReason: (r: string) => void }) {
  const t = useClockT();
  return (
    <label className="form-row"><span className="form-label">{t.why} <span className="muted">{t.whyHint}</span></span>
      <input value={reason} maxLength={300} onChange={(e) => setReason(e.target.value)} /></label>
  );
}

function AddModal({ onClose }: { onClose: () => void }) {
  const t = useClockT();
  const { busy, err, save } = useSave(onClose);
  const people = useQuery({ queryKey: ['clock', 'people'], queryFn: () => api.get<{ people: ClockPerson[] }>(`${C}/people`).then((r) => r.people) });
  const [id, setId] = useState('');
  const [x, setX] = useState({ start: '', end: '' });
  const [reason, setReason] = useState('');
  const p = people.data?.find((y) => y.id === id);
  return (
    <Modal title={t.addTitle} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{t.cancel}</button>
      <button className="btn btn-primary" disabled={busy || !id || !x.start || !x.end || !reason.trim()} onClick={() => save(() => api.post(`${C}/shifts`, { accountId: id, ...x, reason }))}>{t.add}</button></>}>
      <div className="stack">
        {!!people.error && <ClockError error={people.error} />}
        <label className="form-row"><span className="form-label">{t.colPerson}</span>
          <select value={id} onChange={(e) => setId(e.target.value)}><option value="">{t.choose}</option>{people.data?.map((y) => <option key={y.id} value={y.id}>{y.name}</option>)}</select></label>
        <TimeFields x={x} setX={(n) => setX(!x.start && n.start && !n.end ? { ...n, end: n.start } : n)} branch={p?.branch || 'mn'} />
        <ReasonField reason={reason} setReason={setReason} />
        {!!err && <ClockError error={err} />}
      </div>
    </Modal>
  );
}

/* ───────────── Places ───────────── */

const VAGUE = 1000; // the server doesn't accept a less exact location either (clock.go vagueM)

function Places() {
  const t = useClockT();
  const { busy, err, save } = useSave(() => undefined);
  const [edit, setEdit] = useState<ClockPlace | 'new' | null>(null);
  const [test, setTest] = useState<{ id: string; ok: boolean; text: string } | null>(null);
  const [testing, setTesting] = useState('');
  const q = useQuery({ queryKey: ['clock', 'places'], queryFn: () => api.get<{ places: ClockPlace[] }>(`${C}/places`).then((r) => r.places) });
  const tryIt = async (p: ClockPlace) => {
    setTesting(p.id); setTest(null);
    const h = await whereAmI();
    setTesting('');
    if (h.lat === undefined || h.lng === undefined) { setTest({ id: p.id, ok: false, text: h.problem === 'denied' ? t.deniedHelp : t.problem.no_location() }); return; }
    const d = metresBetween({ lat: h.lat, lng: h.lng }, p), ok = d <= p.radiusM && (h.accuracy || 0) <= VAGUE;
    setTest({ id: p.id, ok, text: (ok ? t.testOk : t.testNo)(fmtDistance(d, t), fmtDistance(h.accuracy || 0, t)) });
  };
  return (
    <div className="stack">
      <div className="row-actions"><span className="muted">{t.placesHint}</span><span className="grow" /><button className="btn btn-primary" onClick={() => setEdit('new')}><Plus size={16} />{t.addPlace}</button></div>
      {!!err && <ClockError error={err} />}
      {q.isLoading ? <Skeleton lines={2} /> : q.error ? <ClockError error={q.error} /> : !q.data?.length ? <Card><EmptyState icon={<MapPin size={22} />} title={t.noPlaces}>{t.setUpHint}</EmptyState></Card> : q.data.map((p) => (
        <Card key={p.id}>
          <div className="stack"><div className="row-actions">
            <MapPin size={18} aria-hidden /><b>{p.name}</b><span className="muted">{t.within(fmtDistance(p.radiusM, t))}</span>{!p.active && <Badge>{t.stopped}</Badge>}
            <span className="grow" />
            <a className="btn btn-sm btn-ghost" href={mapLink(p)} target="_blank" rel="noreferrer"><ExternalLink size={15} />{t.seeMap}</a>
            {p.active && <button className="btn btn-sm btn-ghost" disabled={testing === p.id} onClick={() => tryIt(p)}><LocateFixed size={15} />{testing === p.id ? t.locating : t.test}</button>}
            <button className="btn btn-sm" onClick={() => setEdit(p)}><Pencil size={15} />{t.correct}</button>
            <button className="btn btn-sm btn-ghost" disabled={busy} onClick={() => save(() => api.patch(`${C}/places/${p.id}`, { active: !p.active }))}>{p.active ? t.stop : t.use}</button>
          </div>
          {test?.id === p.id && <Callout tone={test.ok ? 'success' : 'warning'}>{test.text}</Callout>}</div>
        </Card>
      ))}
      {edit && <PlaceModal place={edit === 'new' ? null : edit} onClose={() => setEdit(null)} />}
    </div>
  );
}

function PlaceModal({ place, onClose }: { place: ClockPlace | null; onClose: () => void }) {
  const t = useClockT();
  const { busy, err, save } = useSave(onClose);
  const [name, setName] = useState(place?.name || '');
  const [where, setWhere] = useState(place ? `${place.lat}, ${place.lng}` : '');
  const [radius, setRadius] = useState(place ? String(place.radiusM) : '');
  const [here, setHere] = useState('');
  const [busyHere, setBusyHere] = useState(false);
  const at = parseCoords(where);
  const r = Number(radius);
  const ok = name.trim() && at && Number.isInteger(r) && r >= 20 && r <= 5000;
  const useHere = async () => {
    setBusyHere(true); setHere('');
    const h = await whereAmI();
    setBusyHere(false);
    if (h.lat === undefined || h.lng === undefined) { setHere(h.problem === 'denied' ? t.deniedHelp : t.problem.no_location()); return; }
    setWhere(`${h.lat.toFixed(6)}, ${h.lng.toFixed(6)}`);
    setHere(t.hereVague(fmtDistance(h.accuracy || 0, t)));
  };
  const body = { name: name.trim(), lat: at?.lat, lng: at?.lng, radiusM: r };
  return (
    <Modal title={place ? t.editPlace : t.addPlace} onClose={onClose} footer={<><button className="btn" onClick={onClose}>{t.cancel}</button>
      <button className="btn btn-primary" disabled={busy || !ok} onClick={() => save(() => (place ? api.patch(`${C}/places/${place.id}`, body) : api.post(`${C}/places`, body)))}>{t.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{t.placeName}</span><input value={name} maxLength={80} placeholder={t.placeNameHint} onChange={(e) => setName(e.target.value)} /></label>
        <div className="form-row">
          <span className="form-label">{t.where}</span>
          <div className="row-actions">
            <button type="button" className="btn" disabled={busyHere} onClick={useHere}><LocateFixed size={16} />{busyHere ? t.locating : t.useHere}</button>
            {at && <a href={mapLink(at)} target="_blank" rel="noreferrer">{t.seeMap}</a>}
          </div>
          <input value={where} aria-label={t.where} placeholder={t.or} onChange={(e) => { setWhere(e.target.value); setHere(''); }} />
          {here && <span className="muted small">{here}</span>}
          {where.trim() && !at && <span className="form-error small">{t.badCoords}</span>}
        </div>
        <label className="form-row"><span className="form-label">{t.radius}</span><input type="number" min={20} max={5000} value={radius} onChange={(e) => setRadius(e.target.value)} /><span className="muted small">{t.radiusHint}</span></label>
        {!!err && <ClockError error={err} />}
      </div>
    </Modal>
  );
}

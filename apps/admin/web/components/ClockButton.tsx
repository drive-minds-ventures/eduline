// The clock in the top bar: one button that says whether you are working, and a small window to start or finish.
// The browser is asked for the location only after that button is pressed. When it isn't clear the person is at an
// office they write why and go on; their manager checks it (backend/internal/modules/finance/clock.go).
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { Clock, Loader2, LogIn, LogOut, MapPin } from 'lucide-react';
import { api, ApiError } from '../api';
import { C, fmtDistance, fmtMinutes, hhmm, officeTime, useClockMe, whereAmI, type ClockMe, type Here } from '../clock';
import { useClockT } from '../clockText';
import { Callout, ErrorBox, Modal, useToast } from './ui';

/** Known refusals in the person's own language; anything else as usual. */
export function ClockError({ error }: { error: unknown }) {
  const t = useClockT();
  const text = error instanceof ApiError ? t.err[error.code] : undefined;
  return text ? <Callout tone="warning">{text}</Callout> : <ErrorBox error={error} />;
}

const minutesSince = (iso: string, now: number) => Math.max(0, Math.floor((now - Date.parse(iso)) / 60_000));

/** The time now, renewed every half minute while something on screen counts. */
function useNow(on: boolean) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!on) return;
    setNow(Date.now());
    const h = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(h);
  }, [on]);
  return now;
}

export function ClockButton() {
  const t = useClockT();
  const me = useClockMe().data;
  const [open, setOpen] = useState(false);
  const now = useNow(!!me?.open);
  if (!me || (me.on ? !me.canClock && !me.team : !me.admin)) return null; // nobody can clock in until an admin sets a place
  const working = me.open && !me.open.forgotten;
  return (
    <>
      <button className={`btn clock-btn ${working ? 'on' : ''}`} data-tour="clock" onClick={() => setOpen(true)} title={working ? t.inSince(hhmm(me.open!.startedAt, me.branch)) : t.nav}>
        {working ? <span className="clock-dot" aria-hidden /> : <Clock size={16} aria-hidden />}
        {working && <b>{fmtMinutes(me.todayMinutes + minutesSince(me.open!.startedAt, now))}</b>}
        <span className="clock-label">{working ? t.st.working : me.on && me.canClock ? t.clockIn : t.nav}</span>
        {me.toCheck > 0 && <span className="nav-count" aria-label={t.toCheck(me.toCheck)}>{me.toCheck}</span>}
      </button>
      {open && <ClockModal me={me} now={now} onClose={() => setOpen(false)} />}
    </>
  );
}

function ClockModal({ me, now, onClose }: { me: ClockMe; now: number; onClose: () => void }) {
  const t = useClockT();
  const nav = useNavigate();
  const go = (to: string) => { onClose(); nav(to); };
  const footer = (
    <>
      <button className="btn btn-ghost" onClick={() => go('/hours/mine')}>{t.myHours}</button>
      {me.team && <button className={me.toCheck ? 'btn' : 'btn btn-ghost'} onClick={() => go('/hours/team')}>{me.toCheck ? t.toCheck(me.toCheck) : t.tabs.team}</button>}
    </>
  );
  return (
    <Modal title={t.nav} onClose={onClose} size="sm" footer={me.on ? footer : undefined}>
      {!me.on
        ? <Callout tone="info" title={t.setUp} action={<button className="btn btn-sm btn-primary" onClick={() => go('/hours/places')}>{t.setUpGo}</button>}>{t.setUpHint}</Callout>
        : !me.canClock ? <p className="muted">{t.sub}</p>
          : me.open?.forgotten ? <Forgotten me={me} />
            : <Press key={me.open ? 'out' : 'in'} me={me} now={now} onDone={onClose} />}
    </Modal>
  );
}

function Press({ me, now, onDone }: { me: ClockMe; now: number; onDone: () => void }) {
  const t = useClockT();
  const qc = useQueryClient();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [here, setHere] = useState<Here | null>(null);
  const [ask, setAsk] = useState<{ status: 'outside' | 'unsure' | 'no_location'; place?: string; distanceM?: number } | null>(null);
  const [reason, setReason] = useState('');
  const [err, setErr] = useState<unknown>(null);
  const out = !!me.open;

  const send = async (loc: Here, why: string) => {
    const { problem: _, ...location } = loc;
    const next = await api.post<ClockMe>(`${C}/${out ? 'out' : 'in'}`, { ...location, ...(why ? { reason: why } : {}) });
    qc.setQueryData(['clock', 'me'], next);
    void qc.invalidateQueries({ queryKey: ['clock'] });
    toast(why ? t.doneCheck : out ? t.doneOut : t.doneIn);
    onDone();
  };
  const run = async (fn: () => Promise<void>) => {
    setBusy(true); setErr(null);
    try { await fn(); } catch (e) {
      if (e instanceof ApiError && e.code === 'reason_needed') setAsk(e.data);
      else { setErr(e); void qc.invalidateQueries({ queryKey: ['clock'] }); }
    } finally { setBusy(false); }
  };
  const press = () => run(async () => {
    const loc = await whereAmI();
    setHere(loc); setAsk(null);
    await send(loc, '');
  });

  const problem = ask && (here?.problem === 'denied' ? t.problem.denied() : t.problem[ask.status](ask.place || '', fmtDistance(ask.distanceM || 0, t)));
  return (
    <div className="stack">
      <div className="clock-now">
        <b>{out ? t.inSince(hhmm(me.open!.startedAt, me.branch)) : t.notIn}</b>
        <span className="muted">{t.today}: {fmtMinutes(me.todayMinutes + (out ? minutesSince(me.open!.startedAt, now) : 0))}</span>
      </div>
      {problem ? (
        <>
          <Callout tone="warning" title={problem} icon={<MapPin size={18} />}>{here?.problem === 'denied' ? `${t.deniedHelp} ` : ''}{t.stillOk}</Callout>
          <label className="form-row"><span className="form-label">{t.reason}</span>
            <textarea rows={2} maxLength={300} value={reason} placeholder={t.reasonHint} onChange={(e) => setReason(e.target.value)} autoFocus /></label>
          <div className="row-actions">
            <button className="btn btn-primary" disabled={busy || !reason.trim()} onClick={() => run(() => send(here || {}, reason.trim()))}>{t.withReason}</button>
            <button className="btn" disabled={busy} onClick={press}>{busy && <Loader2 size={16} className="spin" />}{t.retry}</button>
          </div>
        </>
      ) : (
        <>
          <button className="btn btn-lg btn-primary clock-big" disabled={busy} onClick={press}>
            {busy ? <><Loader2 size={18} className="spin" />{t.locating}</> : out ? <><LogOut size={18} />{t.clockOut}</> : <><LogIn size={18} />{t.clockIn}</>}
          </button>
          <p className="muted small">{t.privacy}</p>
        </>
      )}
      {!!err && <ClockError error={err} />}
    </div>
  );
}

/** Yesterday was never finished: ask when it ended before today starts. */
function Forgotten({ me }: { me: ClockMe }) {
  const t = useClockT();
  const qc = useQueryClient();
  const s = me.open!;
  const started = officeTime(s.startedAt, s.branch);
  const [time, setTime] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  // A time before the start is the next morning
  const full = time ? `${time > started.slice(11) ? started.slice(0, 10) : nextDay(started.slice(0, 10))}T${time}` : '';
  const save = async () => {
    setBusy(true); setErr(null);
    try {
      qc.setQueryData(['clock', 'me'], await api.post<ClockMe>(`${C}/forgotten`, { end: full }));
      void qc.invalidateQueries({ queryKey: ['clock'] });
    } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return (
    <form className="stack" onSubmit={(e) => { e.preventDefault(); if (full) void save(); }}>
      <Callout tone="warning" title={t.forgotTitle(s.workDate)}>{t.start}: {started.slice(11)}</Callout>
      <label className="form-row"><span className="form-label">{t.forgotAsk}</span>
        <input type="time" value={time} onChange={(e) => setTime(e.target.value)} autoFocus /></label>
      <p className="muted small">{t.forgotNote}</p>
      <button className="btn btn-primary" disabled={busy || !full}>{t.save}</button>
      {!!err && <ClockError error={err} />}
    </form>
  );
}

const nextDay = (d: string) => new Date(Date.parse(`${d}T00:00:00Z`) + 864e5).toISOString().slice(0, 10);

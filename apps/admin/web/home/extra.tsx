// The blocks a person can add to a home page. Each reads what the person may already see elsewhere in the dashboard
// (the same routes, so the server's rules hold), or their own private notes.
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft, ChevronRight, FileBarChart, Folder, MessageCircle, Pin as PinIcon, Plus, Star as StarIcon, Table2, Trash2, UserRound, Wallet } from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { usePortal, useUsers, type Me, type Row } from '../lib';
import { Avatar, Card, ErrorBox, Segmented, Skeleton } from '../components/ui';
import { useAppAccess } from '../components/AppPanel';
import { useOpenRecord } from '../components/RecordView';
import { useZonedNow } from '../components/Cheer';
import { useFinMe, useInbox } from '../finance';
import { useFin } from '../financeText';
import { DateRow, fieldLabel, useTeamDates } from '../screens/Calendar';
import { usePins, useStars } from '../prefs/mine';
import { usePrefs } from '../prefs/store';
import type { Placed } from '../prefs/home';
import type { Pin } from '../prefs/data';
import { BASIC, colInfo, CONTACT_BASIC, datasetsFor, matches, serverColumns, sortValue, text, useOptions, visibleContactFields, visibleFields, type Cond, type Ctx, type SheetConfig } from '../sheet';
import { rowConds, UNIVERSITY } from '../sheetPanel';
import { universityColumns, useUniversityOf } from '../university';
import { DUES, dueRule, INTAKE, INTAKE_FIELDS, intakeOk, OUTSTANDING, owes, quickColumns } from '../quickFields';
import type { AppConversation, Page } from '../../shared/appapi';
import { studentKey } from '../components/WorkList';
import { todayIn } from '../../shared/dates';
import { timeZoneFor } from '../../shared/milestones';
import type { Team } from '../../shared/teams';
import { birthdaysIn, isFlight, monthGrid } from './days';
import { cleanRate, daysBetween, MAX_CHECKS, MAX_NOTES, newId, NOTE_COLOURS, NOTE_LENGTH, useChecks, useNotes, type HomeNote } from './marks';
import { useHomeText } from './text';

interface Props { p: Placed; me: Me; team?: Team; teams: Team[]; mine: boolean }

export default function Extra(x: Props) {
  switch (x.p.b) {
    case 'calendar': return <SmallCalendar {...x} />;
    case 'flights': return <Flights {...x} />;
    case 'birthdays': return x.team ? <Birthdays team={x.team} mine={x.mine} /> : null;
    case 'chats': return <Chats />;
    case 'approvals': return <Approvals />;
    case 'stars': return <Stars />;
    case 'pins': return <Pins />;
    case 'view': return x.team ? <View p={x.p} me={x.me} team={x.team} /> : null;
    case 'notes': return <Notes />;
    case 'checks': return <Checks />;
    case 'countdown': return <Countdown />;
    case 'clocks': return <Clocks />;
    case 'rate': return <Rate />;
    default: return null;
  }
}

function useName(id: string) { return useHomeText().blocks[id]?.[0] || id; }
const Quiet = ({ children }: { children: ReactNode }) => <p className="muted small home-quiet">{children}</p>;
const Go = ({ to, children }: { to: string; children: ReactNode }) => <Link className="btn btn-ghost btn-sm" to={to}>{children} <ChevronRight size={15} /></Link>;

// ---------- dates
function SmallCalendar({ team, teams, mine }: Props) {
  const h = useHomeText();
  const { lang } = useT();
  const d = useTeamDates(teams, { ahead: 60, mine });
  const today = todayIn(timeZoneFor(team?.id));
  const [month, setMonth] = useState(today.slice(0, 7));
  const [day, setDay] = useState('');
  const by = useMemo(() => { const m = new Map<string, number>(); for (const x of d.items) m.set(x.date, (m.get(x.date) || 0) + 1); return m; }, [d.items]);
  const [y, mo] = month.split('-').map(Number);
  const go = (n: number) => { const t = new Date(Date.UTC(y, mo - 1 + n, 1)); setMonth(t.toISOString().slice(0, 7)); setDay(''); };
  // Overdue dates come first in the list, as in the calendar
  const list = day ? d.items.filter((x) => x.date === day) : d.items.filter((x) => x.days <= 7).slice(0, 6);
  return (
    <Card title={useName('calendar')} actions={<Go to="/calendar">{h.openCalendar}</Go>}>
      <div className="mini-cal">
        <div className="mini-cal-head">
          <button type="button" className="icon-btn icon-btn-xs" aria-label={h.prevMonth} title={h.prevMonth} disabled={month <= today.slice(0, 7)} onClick={() => go(-1)}><ChevronLeft size={16} /></button>
          <b>{lang === 'mn' ? `${y} оны ${mo}-р сар` : new Date(y, mo - 1, 1).toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'long', year: 'numeric' })}</b>
          <button type="button" className="icon-btn icon-btn-xs" aria-label={h.nextMonth} title={h.nextMonth} onClick={() => go(1)}><ChevronRight size={16} /></button>
        </div>
        <div className="mini-cal-grid">
          {h.monthDays.map((x) => <small key={x}>{x}</small>)}
          {monthGrid(month).map((x, i) => {
            if (!x) return <span key={i} />;
            const n = by.get(x) || 0;
            return <button key={x} type="button" disabled={!n} className={`${x === today ? 'now' : ''} ${day === x ? 'on' : ''}`} aria-pressed={n ? day === x : undefined} aria-label={`${x}${n ? `, ${h.onDay(n)}` : ''}`} title={n ? h.onDay(n) : undefined} onClick={() => setDay(day === x ? '' : x)}>{Number(x.slice(8))}{n > 0 && <i aria-hidden />}</button>;
          })}
        </div>
      </div>
      {d.error ? <ErrorBox error={d.error} onRetry={d.refetch} /> : d.loading && teams.length && !d.items.length ? <Skeleton lines={2} height={44} />
        : list.length ? <ul className="today-list today-list-plain">{list.map((x) => <DateRow key={x.key} x={x} showTeam={teams.length > 1} />)}</ul> : <Quiet>{h.noEvents}</Quiet>}
    </Card>
  );
}

function Flights({ teams, mine }: Props) {
  const h = useHomeText();
  const portal = usePortal().data;
  const d = useTeamDates(teams, { ahead: 7, mine });
  const list = d.items.filter((x) => x.days >= 0 && isFlight(x.field.code, fieldLabel(portal, x.field)));
  return (
    <Card title={useName('flights')} count={list.length || undefined}>
      {d.error ? <ErrorBox error={d.error} onRetry={d.refetch} /> : d.loading && teams.length ? <Skeleton lines={2} height={44} />
        : list.length ? <ul className="today-list today-list-plain">{list.map((x) => <DateRow key={x.key} x={x} showTeam={teams.length > 1} />)}</ul> : <Quiet>{h.noFlights}</Quiet>}
    </Card>
  );
}

function Birthdays({ team, mine }: { team: Team; mine: boolean }) {
  const h = useHomeText();
  const { lang } = useT();
  const open = useOpenRecord();
  const [days, setDays] = useState<'7' | '30'>('7');
  const query = qs({ team: team.id, mine, contactColumns: 'BIRTHDATE' });
  const q = useQuery({ queryKey: ['records', query], queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`), refetchInterval: 600_000 });
  const today = todayIn(timeZoneFor(team.id));
  const list = useMemo(() => birthdaysIn(q.data?.rows || [], today, Number(days), studentKey), [q.data, today, days]);
  const show = (iso: string) => (lang === 'mn' ? `${Number(iso.slice(5, 7))}-р сарын ${Number(iso.slice(8))}` : new Date(`${iso}T00:00:00`).toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { month: 'short', day: 'numeric' }));
  return (
    <Card title={useName('birthdays')} count={list.length || undefined} actions={<Segmented size="sm" value={days} onChange={setDays} options={[{ value: '7', label: h.birthWeek }, { value: '30', label: h.birthMonth }]} />}>
      {q.isLoading ? <Skeleton lines={2} height={44} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !list.length ? <Quiet>{h.noBirthdays}</Quiet> : (
        <ul className="home-lines">{list.map((x) => (
          <li key={x.key}><button type="button" onClick={() => open(x.row)}><span aria-hidden>🎂</span><span className="home-two"><b>{x.row.contact?.name || x.row.title}</b><small>{[show(x.date), x.age ? h.turns(x.age) : ''].filter(Boolean).join(' · ')}</small></span></button></li>
        ))}</ul>
      )}
    </Card>
  );
}

// ---------- waiting for me
function Chats() {
  const h = useHomeText();
  const name = useName('chats');
  const access = useAppAccess().data;
  // The sidebar's own count, so both always agree
  const q = useQuery({ queryKey: ['app', 'convs', 'unread-count'], enabled: !!access?.chatInbox, retry: false, refetchInterval: 60_000, queryFn: () => api.get<Page<AppConversation>>(`/api/app/conversations?${qs({ unread: true, limit: 100 })}`) });
  if (!access?.chatInbox) return null;
  const list = q.data?.items || [];
  return (
    <Card title={name} count={list.length || undefined} actions={<Go to="/app/chat">{h.openChats}</Go>}>
      {q.isLoading ? <Skeleton lines={2} height={40} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !list.length ? <Quiet>{h.noChats}</Quiet> : (
        <ul className="home-lines">{list.slice(0, 8).map((c) => (
          <li key={c.id}><Link to={`/app/chat?c=${encodeURIComponent(c.id)}`}><MessageCircle size={16} aria-hidden /><span className="home-two"><b>{c.studentName}</b><small>{c.lastMessage || h.attachment}</small></span><span className="home-dot" aria-hidden /></Link></li>
        ))}</ul>
      )}
    </Card>
  );
}

function Approvals() {
  const h = useHomeText();
  const f = useFin();
  const name = useName('approvals');
  const fin = useFinMe().data;
  const q = useInbox(!!fin);
  if (!fin) return null;
  const n = q.data;
  const books = fin.access.admin || fin.access.accountant.length > 0;
  const list: [string, string, boolean][] = [];
  if (n?.toApprove) list.push([f.toApprove(n.toApprove), '/finance/budget?view=needs', true]);
  if (n?.toPay && books) list.push([f.toPay(n.toPay), '/finance/budget?view=needs', true]);
  if (n?.payrollToApprove) list.push([f.payrollToApprove(n.payrollToApprove), '/finance/payroll', true]);
  if (n?.myOpen) list.push([f.myOpen(n.myOpen), '/finance/budget?view=mine', false]);
  return (
    <Card title={name} actions={<Go to="/finance">{h.openFinance}</Go>}>
      {q.isLoading ? <Skeleton lines={2} height={40} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !list.length ? <Quiet>{h.noApprovals}</Quiet> : (
        <ul className="home-lines">{list.map(([label, to, hot]) => <li key={label}><Link to={to}><Wallet size={16} className={hot ? 'text-warning' : 'muted'} aria-hidden /><b>{label}</b><ChevronRight size={16} className="muted" aria-hidden /></Link></li>)}</ul>
      )}
    </Card>
  );
}

// ---------- my students and places
function Stars() {
  const h = useHomeText();
  const { stars, toggle } = useStars();
  const open = useOpenRecord();
  return (
    <Card title={useName('stars')} count={stars.length || undefined}>
      {!stars.length ? <Quiet>{h.noStars}</Quiet> : (
        <ul className="home-lines">{stars.map((s) => (
          <li key={`${s.et}:${s.id}`}><button type="button" onClick={() => open({ entityTypeId: s.et, id: s.id })}><Avatar name={s.name} size={26} /><b>{s.name}</b></button>
            <button type="button" className="icon-btn icon-btn-xs home-line-act home-star" title={h.unstar} aria-label={`${h.unstar}: ${s.name}`} onClick={() => toggle(s)}><StarIcon size={15} fill="currentColor" /></button></li>
        ))}</ul>
      )}
    </Card>
  );
}

const PIN_ICON: Record<Pin['kind'], ReactNode> = { student: <UserRound size={16} />, view: <Table2 size={16} />, report: <FileBarChart size={16} />, folder: <Folder size={16} />, page: <PinIcon size={16} /> };
function Pins() {
  const h = useHomeText();
  const { pins } = usePins();
  return (
    <Card title={useName('pins')} count={pins.length || undefined}>
      {!pins.length ? <Quiet>{h.noPins}</Quiet> : <ul className="home-lines">{pins.map((x) => <li key={x.path}><Link to={x.path}>{PIN_ICON[x.kind] || PIN_ICON.page}<b>{x.label}</b></Link></li>)}</ul>}
    </Card>
  );
}

// ---------- a saved spreadsheet view: its first rows, with the view's own filters, order and columns
interface SavedView { id: number; name: string; config: SheetConfig }
const VIEW_ROWS = 12, VIEW_COLS = 5;

function View({ p, me, team }: { p: Placed; me: Me; team: Team }) {
  const h = useHomeText();
  const name = useName('view');
  const views = useQuery({ queryKey: ['views', team.id], queryFn: () => api.get<SavedView[]>(`/api/views?team=${team.id}`) });
  const v = views.data?.find((x) => x.id === p.view);
  if (!p.view) return <Card title={name}><Quiet>{h.chooseView}</Quiet></Card>;
  if (views.isLoading) return <Card title={name}><Skeleton lines={3} height={36} /></Card>;
  if (views.error) return <Card title={name}><ErrorBox error={views.error} onRetry={() => views.refetch()} /></Card>;
  if (!v) return <Card title={name}><Quiet>{h.noView}</Quiet></Card>;
  return <ViewRows key={v.id} v={v} me={me} team={team} />;
}

function ViewRows({ v, me, team }: { v: SavedView; me: Me; team: Team }) {
  const h = useHomeText();
  const { t } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const open = useOpenRecord();
  const cfg = v.config;
  const datasets = useMemo(() => datasetsFor(team, me), [team, me]);
  const ds = datasets.find((d) => d.id === cfg.dataset) || datasets.find((d) => d.id === `${cfg.dataset}:ro`);
  const et = ds?.entityTypeId ?? 2;
  // Only fields this person may see, as in the spreadsheet
  const allowed = useMemo(() => {
    const ok = new Set<string>([...BASIC, 'NAME', 'COMMENTS', 'PARENT.STAGE', ...CONTACT_BASIC]);
    for (const [c] of visibleFields(portal, me, et)) ok.add(c);
    for (const [c] of visibleContactFields(portal, me)) ok.add(`CONTACT.${c}`);
    if (et !== 2) for (const [c] of visibleFields(portal, me, 2)) ok.add(`PARENT.${c}`);
    return ok;
  }, [portal, me, et]);
  const filters = cfg.filters || [];
  const keys = (cfg.wide?.length ? cfg.wide : cfg.columns || []).filter((k) => k !== 'NAME' && allowed.has(k) && (k !== 'COMMENTS' || et === 2)).slice(0, VIEW_COLS);
  const need = serverColumns({ ...cfg, filters }, keys);
  const special = filters.some((f) => [UNIVERSITY, INTAKE, OUTSTANDING].includes(f.field)) ? [...universityColumns(et), ...quickColumns(et).filter((k) => allowed.has(k))] : [];
  const query = qs({
    team: team.id, entityTypeId: et, categoryIds: ds?.categoryIds.join(','), readonly: ds?.readOnly ? 1 : undefined, active: cfg.closed ? '0' : undefined,
    columns: [...new Set([...need.columns, ...special])].slice(0, 80).join(','), parentColumns: need.parentColumns.join(','), contactColumns: need.contactColumns.join(','),
  });
  const q = useQuery({ queryKey: ['records', query], enabled: !!ds && !!portal, refetchInterval: 300_000, queryFn: () => api.get<{ rows: Row[] }>(`/api/records?${query}`) });
  const info = (field: string, type = et) => colInfo(portal, type, field, t.cols);
  const cols = keys.map((k) => info(k));
  const options = useOptions([...cols, ...filters.filter((f) => ![UNIVERSITY, INTAKE, OUTSTANDING].includes(f.field)).map((f) => info(f.field)), ...(cfg.sort ? [info(cfg.sort.key)] : [])]);
  const ctx: Ctx = { portal, users, options, meId: me.persona.bitrixUserId };
  const { universityOf } = useUniversityOf(portal);
  const has = (f: Cond, ok: (id: string) => boolean) => ((f.value as string[]) || []).some((x) => ok(String(x)));
  const rows = (q.data?.rows || []).filter((r) => rowConds(filters).every((f) => {
    if (f.field === UNIVERSITY) return !universityColumns(r.entityTypeId).length || has(f, (id) => id === universityOf(r)?.key);
    if (f.field === INTAKE) return !INTAKE_FIELDS[et] || has(f, (id) => intakeOk(r, id));
    if (f.field === OUTSTANDING) return has(f, (id) => { const due = DUES.find((d) => d.id === id); const rule = due && dueRule(portal, due); return !!rule && owes(r, rule); });
    return matches(r, f, info(f.field, r.entityTypeId), ctx);
  }));
  if (cfg.sort) {
    const sc = info(cfg.sort.key), dir = cfg.sort.dir;
    rows.sort((a, b) => { const x = sortValue(a, sc, ctx), y = sortValue(b, sc, ctx); return (x < y ? -1 : x > y ? 1 : 0) * dir; });
  }
  return (
    <Card title={v.name} className="home-view" actions={<Go to={`/sheet?view=${v.id}`}>{h.openSheet}</Go>}>
      {!ds ? <Quiet>{h.noView}</Quiet> : q.isLoading || !portal ? <Skeleton lines={3} height={36} /> : q.error ? <ErrorBox error={q.error} onRetry={() => q.refetch()} /> : !rows.length ? <Quiet>{h.noRows}</Quiet> : (
        <>
          <div className="home-view-scroll" tabIndex={0} role="group" aria-label={v.name}>
            <table className="table table-click">
              <thead><tr><th>{h.student}</th>{cols.map((c) => <th key={c.key}>{c.label}</th>)}</tr></thead>
              <tbody>{rows.slice(0, VIEW_ROWS).map((r) => (
                <tr key={r.key} onClick={() => open(r)}><td><button type="button" className="home-view-name" onClick={(e) => { e.stopPropagation(); open(r); }}>{r.contact?.name || r.title}</button></td>{cols.map((c) => <td key={c.key}>{text(r, c, ctx)}</td>)}</tr>
              ))}</tbody>
            </table>
          </div>
          <Quiet>{h.rowsOf(Math.min(VIEW_ROWS, rows.length), rows.length)}</Quiet>
        </>
      )}
    </Card>
  );
}

// ---------- my own words (private)
/** Text that saves itself a moment after typing stops, and when the field is left. */
function useTyped(saved: string, save: (v: string) => void) {
  const [value, set] = useState(saved);
  const wait = useRef<{ id?: ReturnType<typeof setTimeout>; v: string } | null>(null);
  const keep = useRef(save);
  keep.current = save;
  const flush = () => { const w = wait.current; if (!w) return; clearTimeout(w.id); wait.current = null; keep.current(w.v); };
  useEffect(() => { if (!wait.current) set(saved); }, [saved]);
  useEffect(() => flush, []);
  return { value, onBlur: flush, type: (v: string) => { set(v); clearTimeout(wait.current?.id); wait.current = { v, id: setTimeout(flush, 700) }; } };
}

function NoteCard({ n, change }: { n: HomeNote; change: ReturnType<typeof useNotes>['change'] }) {
  const h = useHomeText();
  const typed = useTyped(n.text, (text) => change((now) => now.map((x) => (x.id === n.id ? { ...x, text } : x))));
  const paint = (colour: HomeNote['colour']) => change((now) => now.map((x) => (x.id === n.id ? { ...x, colour } : x)));
  return (
    <div className={`note note-${n.colour || 'yellow'}`}>
      <textarea value={typed.value} maxLength={NOTE_LENGTH} aria-label={h.blocks.notes[0]} placeholder={h.notePlaceholder} onChange={(e) => typed.type(e.target.value)} onBlur={typed.onBlur} rows={3} />
      <div className="note-foot">
        <span role="radiogroup" aria-label={h.noteColour}>{NOTE_COLOURS.map((c) => <button key={c} type="button" role="radio" aria-checked={(n.colour || 'yellow') === c} className={`note-dot note-${c}`} title={h.colours[c]} aria-label={h.colours[c]} onClick={() => paint(c)} />)}</span>
        <button type="button" className="icon-btn icon-btn-xs" title={h.deleteNote} aria-label={h.deleteNote} onClick={() => change((now) => now.filter((x) => x.id !== n.id))}><Trash2 size={14} /></button>
      </div>
    </div>
  );
}
function Notes() {
  const h = useHomeText();
  const { notes, change } = useNotes();
  const add = () => change((now) => [...now, { id: newId(), text: '', colour: NOTE_COLOURS[notes.length % NOTE_COLOURS.length] }]);
  return (
    <Card title={useName('notes')} actions={notes.length < MAX_NOTES && <button type="button" className="btn btn-ghost btn-sm" onClick={add}><Plus size={15} /> {h.addNote}</button>}>
      {notes.length ? <div className="notes">{notes.map((n) => <NoteCard key={n.id} n={n} change={change} />)}</div> : <Quiet>{h.blocks.notes[1]}</Quiet>}
    </Card>
  );
}

function Checks() {
  const h = useHomeText();
  const { checks, change } = useChecks();
  const [typing, setTyping] = useState('');
  const left = checks.filter((c) => !c.done).length;
  return (
    <Card title={useName('checks')} count={left || undefined} actions={checks.some((c) => c.done) && <button type="button" className="btn btn-ghost btn-sm" onClick={() => change((now) => now.filter((c) => !c.done))}>{h.clearDone}</button>}>
      {!checks.length && <Quiet>{h.noChecks}</Quiet>}
      <ul className="my-checks">{checks.map((c) => (
        <li key={c.id}><label className={c.done ? 'done' : ''}><input type="checkbox" checked={!!c.done} onChange={() => change((now) => now.map((x) => (x.id === c.id ? { ...x, done: !x.done } : x)))} /><span>{c.text}</span></label>
          <button type="button" className="icon-btn icon-btn-xs" title={h.deleteCheck} aria-label={`${h.deleteCheck}: ${c.text}`} onClick={() => change((now) => now.filter((x) => x.id !== c.id))}><Trash2 size={14} /></button></li>
      ))}</ul>
      {checks.length < MAX_CHECKS && (
        <form className="home-form" onSubmit={(e) => { e.preventDefault(); const v = typing.trim(); if (!v) return; change((now) => [...now, { id: newId(), text: v }]); setTyping(''); }}>
          <input value={typing} maxLength={200} aria-label={h.addCheck} placeholder={h.addCheck} onChange={(e) => setTyping(e.target.value)} /><button type="submit" className="btn btn-sm">{h.addCheckBtn}</button>
        </form>
      )}
    </Card>
  );
}

function Countdown() {
  const h = useHomeText();
  const { lang } = useT();
  const { day, change } = useNotes();
  const [form, setForm] = useState<{ text: string; date: string } | null>(null);
  const seoul = todayIn('Asia/Seoul');
  const save = (x: { text: string; date: string }) => { change((now) => [...now.filter((n) => !n.date), { id: day?.id || newId(), text: x.text.trim().slice(0, 80), date: x.date }]); setForm(null); };
  if (!day || form) {
    const x = form || { text: '', date: '' };
    return (
      <Card title={nameIn(h, 'countdown')}>
        <form className="home-form home-form-wrap" onSubmit={(e) => { e.preventDefault(); if (x.date) save(x); }}>
          <label>{h.countLabel}<input value={x.text} maxLength={80} onChange={(e) => setForm({ ...x, text: e.target.value })} /></label>
          <label>{h.countDate}<input type="date" required value={x.date} onChange={(e) => setForm({ ...x, date: e.target.value })} /></label>
          <button type="submit" className="btn btn-sm" disabled={!x.date}>{h.saveDay}</button>
        </form>
      </Card>
    );
  }
  const n = daysBetween(seoul, day.date!);
  return (
    <Card title={day.text || nameIn(h, 'countdown')} actions={<button type="button" className="btn btn-ghost btn-sm" onClick={() => setForm({ text: day.text, date: day.date! })}>{h.changeDay}</button>}>
      <p className="home-count">{n !== 0 && <b>{Math.abs(n)}</b>} <span>{h.daysLeft(n)}</span><small>{new Date(`${day.date}T00:00:00`).toLocaleDateString(lang === 'ko' ? 'ko-KR' : lang === 'mn' ? 'sv-SE' : 'en-GB', lang === 'mn' ? undefined : { day: 'numeric', month: 'long', year: 'numeric' })}</small></p>
    </Card>
  );
}
const nameIn = (h: ReturnType<typeof useHomeText>, id: string) => h.blocks[id][0];

// ---------- small tools
function Clocks() {
  const h = useHomeText();
  const { lang } = useT();
  const s = useZonedNow('Asia/Seoul'), u = useZonedNow('Asia/Ulaanbaatar');
  const wd = (d: Date) => (lang === 'mn' ? h.monthDays[(d.getDay() + 6) % 7] : d.toLocaleDateString(lang === 'ko' ? 'ko-KR' : 'en-GB', { weekday: 'long' }));
  const city = { mn: ['Сөүл', 'Улаанбаатар'], en: ['Seoul', 'Ulaanbaatar'], ko: ['서울', '울란바토르'] }[lang];
  return (
    <Card title={useName('clocks')}>
      <div className="clocks">{[s, u].map((c, i) => (
        <div key={i}>
          <svg viewBox="0 0 48 48" aria-hidden><circle cx="24" cy="24" r="22" /><path d="M24 24V13" transform={`rotate(${(c.local.getHours() % 12) * 30 + c.local.getMinutes() / 2} 24 24)`} className="clock-h" /><path d="M24 24V7" transform={`rotate(${c.local.getMinutes() * 6} 24 24)`} /></svg>
          <span><small>{city[i]}</small><b>{c.time}</b><small>{wd(c.local)}</small></span>
        </div>
      ))}</div>
      <Quiet>{h.ahead(Math.round((s.local.getTime() - u.local.getTime()) / 36e5))}</Quiet>
    </Card>
  );
}

function Rate() {
  const h = useHomeText();
  const [home, set] = usePrefs('home');
  const rate = cleanRate(home.rate);
  const typedRate = useTyped(rate ? String(rate) : '', (v) => set({ rate: cleanRate(v) }));
  // The side typed last stays as typed; the other follows it and the rate
  const [from, setFrom] = useState<{ side: 'won' | 'tugrik'; v: string }>({ side: 'won', v: '100000' });
  const now = cleanRate(typedRate.value);
  const n = Number(from.v.replace(/[^\d.]/g, '')) || 0;
  const pretty = (x: number) => Math.round(x).toLocaleString('en-US');
  const show = (side: 'won' | 'tugrik') => (from.side === side ? from.v : now ? pretty(side === 'tugrik' ? n * now : n / now) : '');
  const amount = (side: 'won' | 'tugrik', label: string, sign: string) => (
    <label>{label}<span className="home-amount"><i aria-hidden>{sign}</i><input inputMode="decimal" value={show(side)} onChange={(e) => setFrom({ side, v: e.target.value })} onBlur={() => setFrom((f) => (f.side === side && n ? { side, v: pretty(n) } : f))} /></span></label>
  );
  return (
    <Card title={useName('rate')}>
      <div className="home-form home-form-wrap home-rate">{amount('won', h.won, '₩')}{amount('tugrik', h.tugrik, '₮')}
        <label>{h.rateIs}<input inputMode="decimal" value={typedRate.value} placeholder="2.5" onChange={(e) => typedRate.type(e.target.value)} onBlur={typedRate.onBlur} /></label></div>
      <Quiet>{now ? h.rateNote : h.rateNeeded}</Quiet>
    </Card>
  );
}

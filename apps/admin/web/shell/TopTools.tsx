// What a person adds to the top bar: quick buttons, a pin for the open page, the team's statuses, and the way to stop a sound.
import { lazy, Suspense, useState } from 'react';
import { useLocation, useNavigate } from 'react-router';
import { CalendarPlus, HandCoins, MessageCircle, Pin as PinIcon, PinOff, Square, UsersRound, Volume2 } from 'lucide-react';
import type { Me } from '../lib';
import type { Team } from '../../shared/teams';
import { usePrefs } from '../prefs/store';
import { usePins } from '../prefs/mine';
import { useFaces, type Face } from '../prefs/faces';
import { Avatar, Popover, useToast } from '../components/ui';
import { NewStudentButton } from '../components/NewStudent';
import { AskBudget } from '../screens/Finance';
import { useFinMe } from '../finance';
import { useAppAccess } from '../components/AppPanel';
import { ItemIcon } from './icons';
import { placeFor, type NavItem, type Place } from './items';
import { strings } from './order';
import { pinKind, placeOf } from './places';
import { stopAmbient, useAmbient } from './ambient';
import { liveMood, untilText } from './mood';
import { useT } from '../i18n';
import { useShell } from './text';

const NewEvent = lazy(() => import('./NewEvent')); // with the calendar's code, only when used

export const ACTIONS = ['new-student', 'ask-budget', 'open-chat', 'new-event'] as const;
export type Action = (typeof ACTIONS)[number];
export const MAX_QUICK = 5;

/** Which of the actions this person may do. The API checks again. */
export function useActions(me: Me, team: Team | undefined, items: NavItem[]): Action[] {
  const access = useAppAccess().data;
  const fin = useFinMe().data;
  const writes = me.actual.appRole !== 'viewer';
  const can: Record<Action, boolean> = {
    'new-student': !!team && team.kind === 'consultant' && writes,
    'ask-budget': !!fin?.canRequestBudget && !fin.access.readOnly,
    'open-chat': !!access?.chatInbox,
    'new-event': items.some((x) => x.id === 'calendar') && writes,
  };
  return ACTIONS.filter((a) => can[a]);
}

export function QuickBar({ me, team, items, places }: { me: Me; team?: Team; items: NavItem[]; places: Place[] }) {
  const s = useShell().navPanel;
  const nav = useNavigate();
  const can = useActions(me, team, items);
  const fin = useFinMe().data;
  const [asking, setAsking] = useState(false);
  const [adding, setAdding] = useState(false);
  const want = strings(usePrefs('nav')[0].quick);
  if (!want.length) return null;
  const all = want.map((id) => {
    if ((ACTIONS as readonly string[]).includes(id)) {
      const a = id as Action;
      if (!can.includes(a)) return null;
      if (a === 'new-student') return <NewStudentButton key={a} me={me} team={team!} />;
      const [Icon, run] = a === 'ask-budget' ? [HandCoins, () => setAsking(true)] as const : a === 'open-chat' ? [MessageCircle, () => nav('/app/chat')] as const : [CalendarPlus, () => setAdding(true)] as const;
      return <button key={a} type="button" className="btn" title={s.act[a]} onClick={run}><Icon size={16} aria-hidden /> <span>{s.act[a]}</span></button>;
    }
    const p = placeFor(id, places, items);
    return p && <button key={id} type="button" className="btn" title={p.label} onClick={() => nav(p.path)}><ItemIcon icon={p.look.icon} colour={p.look.colour} usual={p.icon} size={16} /> <span>{p.label}</span></button>;
  }).filter(Boolean).slice(0, MAX_QUICK);
  return <div className="quickbar" data-n={all.length}>{all}{asking && fin && <AskBudget me={fin} onClose={() => setAsking(false)} />}{adding && <Suspense fallback={null}><NewEvent onClose={() => setAdding(false)} /></Suspense>}</div>;
}

/** The open page in words: its title, and the tab when it has tabs. */
function pageName(items: NavItem[], path: string) {
  const plain = (el: Element | null | undefined) => [...(el?.childNodes || [])].filter((n) => n.nodeType === Node.TEXT_NODE || (n as Element).matches?.('.record-name')).map((n) => n.textContent).join(' ').replace(/\s+/g, ' ').trim();
  const main = document.querySelector('.main');
  const tab = plain(main?.querySelector('.tabs-nav a.active'));
  const item = items.filter((x) => path.split('?')[0].startsWith(x.to)).sort((a, b) => b.to.length - a.to.length)[0];
  const title = path === '/' || path.startsWith('/flow/') ? item?.label : plain(main?.querySelector('h1')) || item?.label;
  return [title, tab].filter(Boolean).join(': ').slice(0, 60) || path;
}

export function PinButton({ items }: { items: NavItem[] }) {
  const s = useShell().nav;
  const toast = useToast();
  const { pins, has, toggle } = usePins();
  const path = placeOf(useLocation());
  const on = has(path);
  const press = () => { toggle({ path, label: on ? '' : pageName(items, path), kind: pinKind(path) }); toast(on ? s.pinGone : s.pinDone); };
  // Quiet until someone uses it: it shows when the pointer or the keyboard is in the top bar
  return <button type="button" className={`icon-btn pin-btn ${on ? 'on' : ''} ${pins.length ? 'used' : ''}`} aria-pressed={on} title={on ? s.unpin : s.pin} aria-label={on ? s.unpin : s.pin} onClick={press}>{on ? <PinOff size={17} /> : <PinIcon size={17} />}</button>;
}

export function TeamToday({ onSet }: { onSet: () => void }) {
  const s = useShell().mood;
  const { lang } = useT();
  const [open, setOpen] = useState(false);
  const faces = (useFaces().data || []).map((f) => ({ ...f, mood: liveMood(f.mood) })).filter((f): f is Face & { mood: NonNullable<Face['mood']> } => !!f.mood);
  if (!faces.length) return null; // nobody shares a status: nothing to show
  return (
    <Popover open={open} setOpen={setOpen} width={290} align="right" portal
      trigger={<button type="button" className="team-today" aria-expanded={open} title={s.teamHint(faces.length)} aria-label={`${s.team}. ${s.teamHint(faces.length)}`} onClick={() => setOpen(!open)}><UsersRound size={16} aria-hidden /><span aria-hidden>{faces.slice(0, 3).map((f) => f.mood.emoji || '💬').join('')}</span></button>}>
      <div className="menu">
        <div className="menu-label">{s.team}</div>
        <ul className="mood-list">
          {faces.map((f) => (
            <li key={f.accountId}><Avatar name={f.name} staff={f.accountId} size={32} /><span><b>{f.name}</b><small>{f.mood.emoji} {f.mood.text}{f.mood.until ? ` · ${s.till(untilText(f.mood.until, lang))}` : ''}</small></span></li>
          ))}
        </ul>
        <button type="button" className="menu-item menu-add" onClick={() => { setOpen(false); onSet(); }}>{s.set}</button>
      </div>
    </Popover>
  );
}

/** Always in sight while a sound plays. */
export function SoundStop() {
  const s = useShell().fun;
  const kind = useAmbient();
  if (!kind) return null;
  return <button type="button" className="btn btn-sm sound-stop" title={s.stop(s.ambients[kind])} aria-label={s.stop(s.ambients[kind])} onClick={stopAmbient}><Volume2 size={15} aria-hidden /> <span>{s.ambients[kind]}</span> <Square size={11} fill="currentColor" aria-hidden /></button>;
}

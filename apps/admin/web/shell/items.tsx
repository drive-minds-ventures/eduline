// Everything the sidebar can show this person, with fixed ids, and their own order, names and icons on top.
// Who sees what is decided here once; the person's settings only move, rename or tuck away what is on this list.
import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  CalendarClock, FileCheck, FolderOpen, GraduationCap, Inbox, Landmark, LayoutDashboard, LayoutGrid, LifeBuoy, Phone, School, Search, Settings, ShieldCheck,
  ClipboardCheck, Smartphone, Sun, Table2, TabletSmartphone, Users, Wallet, FileText, BarChart3, type LucideIcon,
} from 'lucide-react';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { useCal } from '../calendarText';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useFilesT } from '../filesText';
import { useFin } from '../financeText';
import { useKtT } from '../ktText';
import { api } from '../api';
import { homeFor, type Me } from '../lib';
import { useMode } from '../components/ui';
import { countLabel, useAppAccess, useUnreadChats } from '../components/AppPanel';
import { useStaff, needsTeam } from '../staff';
import { useFinMe, useInbox } from '../finance';
import { useKtMe } from '../kt';
import { useOpenAssessments } from '../screens/Training';
import { hasJourney } from '../../shared/flows';
import type { Team } from '../../shared/teams';
import { usePrefs } from '../prefs/store';
import type { NavLook, NavPrefs } from '../prefs/nav';
import type { Pin } from '../prefs/data';
import { inOrder, strings } from './order';
import { allowedPlace, rootOf } from './places';

export interface NavItem {
  id: string; to: string; end?: boolean; label: string; hint: string; icon: LucideIcon;
  count?: number; countText?: string; countLabel?: string; tour?: string;
  phase?: { n: 1 | 2; small: string };
  look: NavLook;
}
export interface NavHead { id: string; head: true; label: string; own: boolean; folded: boolean }
export type NavEntry = NavItem | NavHead;
export const isHead = (e: NavEntry): e is NavHead => 'head' in e;

const HOME_NAV = {
  consultant: { label: 'today', icon: Sun },
  manager: { label: 'overview', icon: LayoutDashboard },
  payments: { label: 'payments', icon: Wallet },
  documents: { label: 'documents', icon: FileCheck },
  phones: { label: 'phones', icon: Smartphone },
  intake: { label: 'intake', icon: Inbox },
  schools: { label: 'schools', icon: School },
  collateral: { label: 'collateral', icon: ShieldCheck },
  approvals: { label: 'approvals', icon: ClipboardCheck },
} as const;

/** The usual sidebar: what this person may open, in the usual order. */
function useUsual(me: Me, team?: Team): (Omit<NavItem, 'look'> | { id: string; head: true; label: string })[] {
  const { t } = useT();
  const ux = useUX();
  const cal = useCal();
  const a = useAppT();
  const tr = useTrainingT();
  const ft = useFilesT();
  const fin = useFin();
  const kt = useKtT();
  const advanced = useMode().mode === 'advanced';
  const isAdmin = me.actual.role === 'admin';
  // Admins see how many people can sign in but have no team yet (they see an empty page until one is picked)
  const noTeam = (useStaff(isAdmin).data?.staff || []).filter(needsTeam).length;
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const access = useAppAccess().data;
  const chats = useUnreadChats(!!access?.chatInbox);
  const assess = useOpenAssessments(!!access?.training).data?.items.length || 0;
  // Санхүү: for accountants, approvers, the director, team managers (budget requests), and anyone with an open request
  const finMe = useFinMe().data;
  const inbox = useInbox(!!finMe).data;
  const finWaiting = (inbox?.toApprove || 0) + (inbox?.toPay || 0) + (inbox?.payrollToApprove || 0);
  const ktMe = useKtMe().data;
  const home = homeFor(me, team);
  const H = HOME_NAV[home];
  const consultant = team?.workspace === 'consultant';
  const out: ReturnType<typeof useUsual> = [];
  const add = (on: unknown, x: Omit<NavItem, 'look' | 'hint'> & { hint?: string }) => { if (on) out.push({ hint: x.label, ...x }); };
  add(true, director ? { id: 'home', to: '/', end: true, label: ux.overviewAll, icon: LayoutGrid } : { id: 'home', to: '/', end: true, label: t[H.label], icon: H.icon, tour: 'home' });
  add(director && home === 'manager', { id: 'team', to: '/team', label: t.overview, icon: LayoutDashboard });
  add(home === 'manager' && !director, { id: 'mine', to: '/mine', label: t.myWork, icon: Sun });
  add(consultant, { id: 'students', to: '/students', label: ux.students, icon: Users, tour: 'students' });
  add(consultant || director, { id: 'calendar', to: '/calendar', label: cal.nav, icon: CalendarClock });
  add(isAdmin && !director, { id: 'overview', to: '/overview', label: ux.overviewAll, icon: LayoutGrid });
  if (hasJourney(team)) {
    out.push({ id: 'h:journey', head: true, label: t.journey });
    add(true, { id: 'flow-deal', to: '/flow/deal', label: advanced ? t.phaseDeal : ux.beforeContract, hint: `${t.phaseDeal} · ${t.phaseDealLong}`, icon: FileText, phase: { n: 1, small: t.phaseDealLong } });
    add(true, { id: 'flow-spa', to: '/flow/spa', label: advanced ? t.phaseSpa : ux.afterContract, hint: `${t.phaseSpa} · ${t.phaseSpaLong}`, icon: GraduationCap, phase: { n: 2, small: t.phaseSpaLong } });
    out.push({ id: 'h:1', head: true, label: '' });
  }
  add(team, { id: 'sheet', to: '/sheet', label: t.sheet, icon: Table2, tour: 'sheet' });
  add(true, { id: 'files', to: '/files', label: ft.nav, hint: ft.navHint, icon: FolderOpen });
  add(advanced, { id: 'search', to: '/search', label: t.search, icon: Search });
  add(!!finMe && (finMe.branches.length > 0 || finMe.canRequestBudget || !!inbox?.myOpen), { id: 'finance', to: '/finance', label: fin.nav, icon: Landmark, count: finWaiting });
  add(ktMe?.can.workspace, { id: 'kt', to: '/kt', label: kt.nav, hint: kt.title, icon: Phone, count: ktMe?.newRequests || 0 });
  add(access?.training, { id: 'training', to: '/training', label: tr.nav, hint: tr.navHint, icon: GraduationCap, count: assess });
  add(access?.menu, { id: 'app', to: '/app', label: a.menu, hint: a.menuHint, icon: TabletSmartphone, count: chats, countText: countLabel(chats), countLabel: a.unreadMsgs(chats) });
  add(isAdmin, { id: 'settings', to: '/settings', label: t.settings, hint: noTeam > 0 ? `${t.settings} · ${t.noTeamCallout(noTeam)}` : undefined, icon: Settings, count: noTeam, countLabel: t.noTeamCallout(noTeam) });
  out.push({ id: 'h:2', head: true, label: '' });
  add(true, { id: 'help', to: '/help', label: ux.help, icon: LifeBuoy });
  return out.map((x) => ('head' in x || x.hint ? x : { ...x, hint: x.label }));
}

const text = (v: unknown, max: number) => (typeof v === 'string' ? v.trim().slice(0, max) : '');
const lookOf = (nav: NavPrefs, id: string): NavLook => { const l = nav.looks?.[id]; return l && typeof l === 'object' ? l : {}; };
/** Settings can move but never leaves the sidebar. */
export const canHide = (id: string) => id !== 'settings';

/** The person's sidebar: `shown` top to bottom, `more` under "More", `items` every button they may open. */
export function useNavItems(me: Me, team?: Team) {
  const usual = useUsual(me, team);
  // While someone arranges, the panel shows their own settings also when the standard look is on
  const nav = usePrefs('nav')[0];
  return arrange(usual, nav);
}

export function arrange(usual: (Omit<NavItem, 'look'> | { id: string; head: true; label: string })[], nav: NavPrefs) {
  const folded = strings(nav.folded);
  const hidden = strings(nav.hidden).filter(canHide);
  const heads = (Array.isArray(nav.heads) ? nav.heads : []).filter((h) => h && typeof h.id === 'string' && h.id.startsWith('h:u'));
  const all = new Map<string, NavEntry>();
  for (const x of usual) {
    const look = lookOf(nav, x.id);
    const label = text(look.name, 40) || x.label;
    all.set(x.id, 'head' in x ? { id: x.id, head: true, label, own: false, folded: !!label && folded.includes(x.id) } : { ...x, label, look });
  }
  for (const h of heads) { const label = text(h.name, 40); all.set(h.id, { id: h.id, head: true, label, own: true, folded: !!label && folded.includes(h.id) }); }
  const list = inOrder([...all.keys()], nav.order).map((id) => all.get(id)!);
  return {
    list,
    shown: list.filter((e) => !hidden.includes(e.id)),
    more: list.filter((e): e is NavItem => !isHead(e) && hidden.includes(e.id)),
    items: list.filter((e): e is NavItem => !isHead(e)),
  };
}
export type Arranged = ReturnType<typeof arrange>;

export const sumCounts = (xs: NavItem[]) => xs.reduce((n, x) => n + (x.count || 0), 0);

/* ───────────── pages to pick from: start page, quick buttons, shortcuts ───────────── */

export interface Place { path: string; label: string; icon: LucideIcon; look: NavLook; kind: 'page' | 'view' }
interface View { id: number; name: string }

export function usePlaces(me: Me, team: Team | undefined, items: NavItem[], pins: Pin[] = []): Place[] {
  const views = useQuery({ queryKey: ['views', team?.id], enabled: !!team, queryFn: () => api.get<View[]>(`/api/views?team=${team!.id}`) }).data;
  return useMemo(() => {
    const out: Place[] = items.map((x) => ({ path: x.to, label: x.label, icon: x.icon, look: x.look, kind: 'page' }));
    if (team) for (const v of views || []) out.push({ path: `/sheet?view=${v.id}`, label: v.name, icon: Table2, look: {}, kind: 'view' });
    for (const p of pins) if (p.kind !== 'student' && allowedPlace(p.path, items) && !out.some((x) => x.path === p.path)) out.push({ path: p.path, label: p.label, icon: p.kind === 'report' ? BarChart3 : p.kind === 'folder' ? FolderOpen : FileText, look: {}, kind: 'page' });
    return out;
  }, [items, views, pins, team]);
}

/** A page that is saved in a setting but not on the list (a tab, someone else's view): its sidebar button's name. */
export const placeFor = (path: string, places: Place[], items: NavItem[]): Place | null => {
  const hit = places.find((p) => p.path === path);
  if (hit) return hit;
  if (!allowedPlace(path, items) || /[?&]view=/.test(path)) return null;
  const root = rootOf(path, items)!;
  return { path, label: root.label, icon: root.icon, look: root.look, kind: 'page' };
};


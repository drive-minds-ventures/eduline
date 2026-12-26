// Every page a person can open, in one list: the sidebar draws it, the search finds it. A page that isn't in this list
// for someone is not shown to them anywhere. Whether they may open it is checked by the routes (main.tsx) and, for the
// data, by the server.
//
// Which team has customers, KT, parcels, arrivals, university lists, files and training on its menu is a setting (Settings
// → Rules → Access, backend crm/team_pages.go), so a workspace shows an admin what that team sees. A page the person may
// open but this team doesn't have is here with `offMenu`: the search finds it, the sidebar leaves it out.
import {
  Sun, LayoutDashboard, Table2, Settings, Search, Wallet, FileCheck, Smartphone, Inbox, TabletSmartphone, Users, LayoutGrid, LifeBuoy, CalendarClock, School,
  ShieldCheck, ClipboardCheck, Landmark, GraduationCap, Phone, BookOpen, Clock, FolderOpen, ListChecks, Building2, Package, PlaneLanding, type LucideIcon,
} from 'lucide-react';
import { editsAll, ktAccess, ktOutsider } from '../shared/perms';
import { hasJourney } from '../shared/flows';
import { teamById, type Team } from '../shared/teams';
import { homeFor, type Me } from './lib';
import { useT } from './i18n';
import { useMode } from './components/ui';
import { useAppAccess } from './components/AppPanel';
import { useAppT } from './appText';
import { useCal } from './calendarText';
import { useClockMe } from './clock';
import { useClockT } from './clockText';
import { useCustomersText } from './customersText';
import { useFilesT } from './filesText';
import { useFinMe, useInbox } from './finance';
import { useFin } from './financeText';
import { seesArrivals, seesPapers } from './journey';
import { useJT } from './journeyText';
import { useKtMe } from './kt';
import { useKtT } from './ktText';
import { useChangeRequests } from './rules';
import { useRulesText } from './rulesText';
import { useSchoolInfoT } from './schoolInfoText';
import { meetingsWaiting, trainingPerms } from './screens/trainingHelpers';
import { useOpenAssessments, useUnmarkedSessions } from './screens/Training';
import { needsTeam, useStaff } from './staff';
import { useTaskAlerts } from './tasks';
import { useTaskT } from './tasksText';
import { useTrainingT } from './trainingText';
import { seesUni } from './uni';
import { useUni } from './uniText';
import { useUX } from './uxText';

/** home: the first page and overviews. students: work with students. eduline: the company's own work. help: last. */
export type PageGroup = 'home' | 'students' | 'eduline' | 'help';

export interface PageItem {
  id: string;
  to: string;
  /** Lit only on exactly this address */
  end?: boolean;
  label: string;
  hint?: string;
  icon: LucideIcon;
  group: PageGroup;
  /** Something waits there: the number on the menu line, and what it counts */
  count?: number;
  countHint?: string;
  /** Marks the line for the guided tour (tour.ts) */
  tour?: string;
  /** Opened now and then: folded away in a consultant's simple view */
  extra?: boolean;
  /** Before (deal) or after (spa) the contract: two different ways of working, always both on the menu, never joined */
  phase?: 'deal' | 'spa';
  sub?: string;
  /** Not on this workspace's menu, but the person may open it: for the search. `where`: the workspaces that have it. */
  offMenu?: boolean;
  where?: string;
  /** The spreadsheet: stands out from the other lines */
  strong?: boolean;
}

const HOME = {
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

/** The pages on this person's menu in this workspace, in menu order. Call it once (Layout): it also runs the task alerts. */
export function usePages(me: Me, team?: Team): PageItem[] {
  const { t, lang } = useT();
  const advanced = useMode().mode === 'advanced';
  const ux = useUX(); const cal = useCal(); const cc = useCustomersText(); const jt = useJT(); const uni = useUni();
  const si = useSchoolInfoT(); const ft = useFilesT(); const tt = useTaskT(); const fin = useFin(); const kt = useKtT();
  const tr = useTrainingT(); const a = useAppT(); const rules = useRulesText();
  const home = homeFor(me, team);
  const isAdmin = me.actual.role === 'admin';
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const access = useAppAccess().data;
  const training = team?.id === 'surgalt';
  const perms = trainingPerms(me);

  const suggested = useChangeRequests(!isAdmin).data || [];
  const toDecide = suggested.filter((r) => r.canDecide).length;
  // Admins see how many people can sign in but have no team yet (they see an empty page until one is picked)
  const noTeam = (useStaff(isAdmin).data?.staff || []).filter(needsTeam).length;
  const taskNews = useTaskAlerts(me.persona.viewAs?.label || me.actual.email, !me.persona.viewAs);
  const unmarked = useUnmarkedSessions(training && !!access?.training, !perms.canViewAll).data?.items.length || 0;
  const meet = meetingsWaiting(useOpenAssessments(training && !!access?.training && perms.canViewAll).data?.items || []);
  const meetings = meet.toSchedule.length + meet.toPlace.length;
  // Санхүү: for accountants, approvers, the director, team managers (budget requests), and anyone with an open request
  const outsider = ktOutsider(me.persona); // KT's own person: none of Eduline's finance or schools
  const finMe = useFinMe(!outsider).data;
  const inbox = useInbox(!!finMe).data;
  const finWaiting = (inbox?.toApprove || 0) + (inbox?.toPay || 0) + (inbox?.payrollToApprove || 0) + (inbox?.payrollToPay || 0);
  const menu = (team && me.menu?.[team.id]) || [];
  const ktMe = useKtMe(ktAccess(me.persona).workspace && menu.includes('kt')).data;
  const ct = useClockT(); const clock = useClockMe().data;

  const out: PageItem[] = [];
  const add = (on: unknown, p: PageItem) => { if (on) out.push(p); };
  /** A page of the setting access.pages: `can` is whether this person may open it at all. */
  const optional = (id: string, can: unknown, p: Omit<PageItem, 'id'>) => {
    if (menu.includes(id)) return add(can, { id, ...p });
    const where = me.teams.filter((x) => me.menu?.[x.id]?.includes(id)).map((x) => teamById(x.id)?.name[lang] || x.name[lang]).join(', ');
    add(can, { id, ...p, count: undefined, offMenu: true, where });
  };
  const consultant = team?.workspace === 'consultant';

  // home
  if (training && !director) add(true, { id: 'home', to: '/', end: true, group: 'home', tour: 'home', label: perms.canViewAll ? tr.ws.overview : tr.ws.today, icon: perms.canViewAll ? LayoutDashboard : Sun });
  else if (director) add(true, { id: 'home', to: '/', end: true, group: 'home', tour: 'home', label: ux.overviewAll, icon: LayoutGrid });
  else add(true, { id: 'home', to: '/', end: true, group: 'home', tour: 'home', label: t[HOME[home].label], icon: HOME[home].icon });
  // The director starts on all teams, so the team's own first page is a line of its own; the customer centre's is «customers»
  add(director && team && home !== 'intake', { id: 'team', to: '/team', group: 'home', label: training ? tr.ws.overview : t[HOME[home].label], icon: training ? LayoutDashboard : HOME[home].icon });
  add(!training && home === 'manager' && !director, { id: 'mine', to: '/mine', group: 'home', label: t.myWork, icon: Sun });
  add((isAdmin || me.persona.overview) && !director, { id: 'overview', to: '/overview', group: 'home', label: ux.overviewAll, icon: LayoutGrid });

  // students: the spreadsheet first and strongest (it is what the staff know best), then the day's work in order
  add(training && perms.canViewAll, { id: 'sheet', to: '/sheet', group: 'students', tour: 'sheet', strong: true, label: t.sheet, hint: tr.ws.sheetTitle, icon: Table2 });
  add(!training && team, { id: 'sheet', to: '/sheet', group: 'students', tour: 'sheet', strong: true, label: t.sheet, icon: Table2 });
  if (home !== 'intake' || director) optional('customers', me.customerSides.length, { to: '/customers', group: 'students', label: cc.nav, hint: cc.title, icon: Inbox });
  if (training) {
    add(perms.canViewAll, { id: 'deal', to: '/flow/deal', group: 'students', tour: 'phase-deal', phase: 'deal', label: tr.ws.deals.navDeal, sub: tr.ws.deals.navDealSub, hint: tr.ws.deals.phaseDealTitle, icon: Users, count: meetings, countHint: tr.placementTest.meetingsWaiting(meetings) });
    add(perms.canViewAll, { id: 'spa', to: '/flow/spa', group: 'students', tour: 'phase-spa', phase: 'spa', label: tr.ws.deals.navSpa, sub: tr.ws.deals.navSpaSub, hint: tr.ws.deals.phaseSpaTitle, icon: Users });
    add(true, { id: 'classes', to: '/classes', group: 'students', tour: 'classes', label: tr.ws.classes, icon: GraduationCap, count: unmarked });
    add(!perms.canViewAll, { id: 'students', to: '/students', group: 'students', tour: 'students', label: tr.myStudentsTab, icon: Users });
    add(true, { id: 'calendar', to: '/calendar', group: 'students', tour: 'calendar', label: cal.nav, hint: tr.ws.calTitle, icon: CalendarClock });
    add(perms.canViewAll, { id: 'curriculum', to: '/curriculum', group: 'eduline', label: tr.ws.curriculum, icon: BookOpen });
  } else {
    add(consultant, { id: 'students', to: '/students', group: 'students', tour: 'students', label: ux.students, icon: Users });
    add(hasJourney(team), { id: 'deal', to: '/flow/deal', group: 'students', tour: 'phase-deal', phase: 'deal', label: advanced ? t.phaseDeal : ux.beforeContract, sub: t.phaseDealLong, hint: `${t.phaseDeal} · ${t.phaseDealLong}`, icon: Users });
    add(hasJourney(team), { id: 'spa', to: '/flow/spa', group: 'students', tour: 'phase-spa', phase: 'spa', label: advanced ? t.phaseSpa : ux.afterContract, sub: t.phaseSpaLong, hint: `${t.phaseSpa} · ${t.phaseSpaLong}`, icon: Users });
    add(consultant || director, { id: 'calendar', to: '/calendar', group: 'students', tour: 'calendar', label: cal.nav, icon: CalendarClock });
  }
  add(advanced && (!training || perms.canManage), { id: 'search', to: '/search', group: 'students', label: t.search, icon: Search });
  optional('shipping', team && seesPapers(me.persona), { to: '/shipping', group: 'students', extra: true, label: jt.shipNav, hint: jt.shipTitle, icon: Package });
  optional('arrivals', team && seesArrivals(me.persona), { to: '/arrivals', group: 'students', extra: true, label: jt.arrNav, hint: jt.arrTitle, icon: PlaneLanding });
  optional('universities', seesUni(me), { to: '/universities', group: 'students', extra: true, label: uni.nav, icon: Building2 });
  add(team && !outsider, { id: 'schools', offMenu: team?.id !== 'd4mn', to: '/schools', group: 'students', extra: true, label: si.navShort, hint: si.nav, icon: School });

  // eduline
  add(true, { id: 'tasks', to: '/tasks', group: 'eduline', tour: 'tasks', label: tt.nav, icon: ListChecks, count: taskNews, countHint: `${tt.unread}: ${taskNews}` });
  add(finMe && (finMe.branches.length > 0 || finMe.canRequestBudget || !!inbox?.myOpen), { id: 'finance', to: '/finance', group: 'eduline', tour: 'finance', label: fin.nav, icon: Landmark, count: finWaiting });
  add(!outsider && clock && (clock.on ? clock.canClock || clock.team : clock.admin), { id: 'hours', to: '/hours', group: 'eduline', label: ct.nav, icon: Clock, count: clock?.toCheck });
  optional('files', team, { to: '/files', group: 'eduline', tour: 'files', label: ft.nav, hint: ft.navHint, icon: FolderOpen });
  optional('training', access?.training && (!training || advanced), { to: '/training', group: 'eduline', tour: 'training', label: tr.nav, hint: tr.navHint, icon: GraduationCap });
  optional('kt', ktAccess(me.persona).workspace, { to: '/kt', group: 'students', tour: 'kt', label: kt.nav, hint: kt.title, icon: Phone, count: (ktMe?.newRequests ?? 0) + (ktMe?.unreadChats ?? 0), countHint: kt.navCount(ktMe?.newRequests ?? 0, ktMe?.unreadChats ?? 0) });
  add(access?.menu, { id: 'app', to: '/app', group: 'eduline', tour: 'app', label: a.menu, hint: a.menuHint, icon: TabletSmartphone });
  if (isAdmin) add(true, { id: 'settings', to: '/settings', group: 'eduline', label: t.settings, icon: Settings, count: noTeam, countHint: t.noTeamCallout(noTeam) });
  else if (editsAll(me.persona)) add(true, { id: 'settings', to: '/settings', group: 'eduline', label: t.settings, icon: Settings, count: toDecide });
  // A consultant who suggested a change reads here what became of it, and why
  else add(suggested.some((r) => r.mine), { id: 'approvals', to: '/settings', group: 'eduline', label: rules.approvals, hint: rules.mineOnly, icon: ClipboardCheck });

  add(true, { id: 'help', to: '/help', group: 'help', tour: 'help', label: ux.help, icon: LifeBuoy });
  return out;
}


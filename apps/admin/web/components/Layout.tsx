import { editsAll } from '../../shared/perms';
import { useChangeRequests } from '../rules';
import { useRulesText } from '../rulesText';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { NavLink, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Sun, LayoutDashboard, Table2, Settings, Search, Wallet, FileCheck, Smartphone, Inbox, ChevronDown, ChevronsUpDown, Check, Eye,
  Link2, LogOut, Languages, Loader2, Menu, X, TabletSmartphone, Users, LayoutGrid, LifeBuoy, CalendarClock, School, ShieldCheck, ClipboardCheck, Landmark, GraduationCap,
  BellRing, BellOff, Phone, BookOpen, FolderOpen, ListChecks, MessagesSquare, Building2, Package, PlaneLanding,
} from 'lucide-react';
import { countLabel, useAppAccess, useUnreadChats } from './AppPanel';
import { useAppT } from '../appText';
import logo from '../logo.svg';
import { useTrainingT } from '../trainingText';
import { useT, type Lang } from '../i18n';
import { Avatar, Popover, StageBadge, useToast, Badge, Segmented, useMode } from './ui';
import { useUX } from '../uxText';
import { useCal } from '../calendarText';
import { api } from '../api';
import { bitrixSignInHref, signOut } from '../backend';
import { homeFor, stageInfo, usePortal, type Me, type Row } from '../lib';
import { RecordDrawer, useOpenRecord } from './RecordView';
import { TrainingDrawerHost, TrainingFocusProvider, useOpenTraining } from './TrainingDrawerHost';
import type { AdminTrainingClass, Page, TrainingStudentOption } from '../../shared/appapi';
import { UnsentBar } from './Unsent';
import type { StudentActivity } from '@eduline/api';
import { TEAMS, type Team } from '../../shared/teams';
import { hasJourney } from '../../shared/flows';
import { useFinMe, useInbox } from '../finance';
import { useFin } from '../financeText';
import { useKtMe } from '../kt';
import { useKtT } from '../ktText';
import { useChatAlerts, type ChatAlerts } from '../useChatAlerts';
import { useActivity } from '../useActivity';
import { Bell } from './Bell';
import { ClockButton } from './ClockButton';
import { HandoverHost } from './Handover';
import { useStaff, needsTeam } from '../staff';
import { useOpenAssessments, useUnmarkedSessions } from '../screens/Training';
import { meetingsWaiting, trainingPerms } from '../screens/trainingHelpers';
import { useFilesT } from '../filesText';
import { useTaskAlerts } from '../tasks';
import { useTaskT } from '../tasksText';
import { useTeamChatLive, useTeamChatUnread } from '../teamChat';
import { useTeamChatT } from '../teamChatText';
import { useUni } from '../uniText';
import { useSchoolInfoT } from '../schoolInfoText';
import { seesArrivals, seesPapers } from '../journey';
import { useJT } from '../journeyText';
import { seesUni } from '../uni';
import { useCustomersText } from '../customersText';
import { TourHost, tourCtx } from './Tour';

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

export function Layout({ me, team, setTeam, children }: { me: Me; team?: Team; setTeam: (id: string) => void; children: ReactNode }) {
  const { t, lang, setLang } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const home = homeFor(me, team);
  const H = HOME_NAV[home];
  const isAdmin = me.actual.role === 'admin';
  const suggested = useChangeRequests(!isAdmin).data || [];
  const toDecide = suggested.filter((r) => r.canDecide).length;
  // Admins see how many people can sign in but have no team yet (they see an empty page until one is picked)
  const noTeam = (useStaff(isAdmin).data?.staff || []).filter(needsTeam).length;
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const access = useAppAccess().data;
  const appMenu = !!access?.menu;
  const trainingMenu = !!access?.training;
  const a = useAppT();
  const tr = useTrainingT();
  const ft = useFilesT();
  const tt = useTaskT();
  const taskNews = useTaskAlerts(me.persona.viewAs?.label || me.actual.email, !me.persona.viewAs);
  const unreadChats = useUnreadChats(!!access?.chatInbox);
  const alerts = useChatAlerts(!!access?.chatInbox, { title: a.alerts.title, attachment: a.alerts.attachment });
  // The staff's own chat is the signed-in person's, so it is off while an admin views the dashboard as someone else
  const tc = useTeamChatT();
  const ownView = !me.persona.viewAs;
  useTeamChatLive(ownView, alerts.on);
  const teamChatUnread = useTeamChatUnread(ownView);
  const ux = useUX();
  const jt = useJT();
  const uni = useUni();
  const schoolInfo = useSchoolInfoT();
  const cc = useCustomersText();
  const cal = useCal();
  const rulesText = useRulesText();
  const { mode, setMode } = useMode();
  const advanced = mode === 'advanced';
  const isTrainingWs = team?.id === 'surgalt';
  const { canManage: isTrainingManager, canViewAll } = trainingPerms(me);
  const unmarkedSess = useUnmarkedSessions(isTrainingWs && trainingMenu, !canViewAll);
  const unmarkedWaiting = unmarkedSess.data?.items.length || 0;
  const meetings = meetingsWaiting(useOpenAssessments(isTrainingWs && trainingMenu && canViewAll).data?.items || []);
  const meetingsCount = meetings.toSchedule.length + meetings.toPlace.length;
  // Санхүү: for accountants, approvers, the director, team managers (budget requests), and anyone with an open request
  const fin = useFin();
  const finMe = useFinMe().data;
  const finInbox = useInbox(!!finMe).data;
  const finWaiting = (finInbox?.toApprove || 0) + (finInbox?.toPay || 0) + (finInbox?.payrollToApprove || 0) + (finInbox?.payrollToPay || 0);
  const finMenu = !!finMe && (finMe.branches.length > 0 || finMe.canRequestBudget || !!finInbox?.myOpen);
  const ktMe = useKtMe().data;
  const ktText = useKtT();
  const ktMenu = !!ktMe?.can.workspace;
  const ktNew = (ktMe?.newRequests ?? 0) + (ktMe?.unreadChats ?? 0); // new requests and unanswered chats
  // On a phone the menu slides in from the left; it closes when you go somewhere
  const [navOpen, setNavOpen] = useState(false);
  const openRecord = useOpenRecord();
  const openActivity = (x: StudentActivity) => {
    if (x.dealId) openRecord({ entityTypeId: 2, id: x.dealId });
    else if (x.kind === 'chat' && access?.chatInbox) nav(`/app/chat?c=${encodeURIComponent(x.id.slice(1))}`);
    else if (x.kind.startsWith('meeting')) nav('/calendar');
    else if (x.kind.startsWith('placement_')) nav('/flow/deal');
  };
  const activity = useActivity(me.persona.bitrixUserId, !me.persona.viewAs, alerts.on, openActivity);
  const loc = useLocation();
  useEffect(() => { setNavOpen(false); }, [loc.pathname]);
  useEffect(() => {
    if (!navOpen) return;
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setNavOpen(false); };
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, [navOpen]);

  useEffect(() => {
    const b = params.get('bitrix');
    if (!b) return;
    if (b === 'connected') toast(t.connected); else toast(`${t.connectFailed}: ${params.get('why') || ''}`, 'error');
    params.delete('bitrix'); params.delete('why');
    setParams(params, { replace: true });
    qc.invalidateQueries();
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const stopViewAs = async () => { await api.del('/api/admin/view-as'); qc.invalidateQueries(); nav('/'); };

  // The pages a consultant opens now and then. In the simple view they are folded under one line, so the menu stays short.
  const extraPages = (
    <>
      {team && ['docs', 'd2mn', 'd2kr'].includes(team.id) && seesPapers(me.persona) && <NavLink to="/shipping" title={jt.shipTitle}><Package size={18} />{jt.shipNav}</NavLink>}
      {team && ['d2mn', 'd4mn', 'd2kr', 'fr', 'mgmt'].includes(team.id) && seesArrivals(me.persona) && <NavLink to="/arrivals" title={jt.arrTitle}><PlaneLanding size={18} />{jt.arrNav}</NavLink>}
      {seesUni(me) && <NavLink to="/universities" title={uni.nav}><Building2 size={18} />{uni.nav}</NavLink>}
      {!seesUni(me) && me.persona.teams.includes('d4mn') && <NavLink to="/schools" title={schoolInfo.nav}><School size={18} />{schoolInfo.navShort}</NavLink>}
      <NavLink to="/files" title={ft.navHint} data-tour="files"><FolderOpen size={18} />{ft.nav}</NavLink>
      {ktMenu && <NavLink to="/kt" title={ktText.title} data-tour="kt"><Phone size={18} />{ktText.nav}{ktNew > 0 && <span className="nav-count" title={ktText.navCount(ktMe?.newRequests ?? 0, ktMe?.unreadChats ?? 0)}>{ktNew}</span>}</NavLink>}
    </>
  );
  const foldExtras = !advanced && team?.workspace === 'consultant' && !isTrainingWs;
  const onExtra = ['/shipping', '/arrivals', '/universities', '/schools', '/files', '/kt'].some((x) => loc.pathname === x || loc.pathname.startsWith(`${x}/`));

  return (
    <TrainingFocusProvider>
    <div className="app">
      {me.persona.viewAs && (
        <div className="viewas-strip">
          <Eye size={16} /> {t.viewingAs(me.persona.viewAs.label)}
          <button className="btn btn-sm" onClick={stopViewAs}>{t.backToMe}</button>
        </div>
      )}
      <div className="shell">
        {navOpen && <div className="nav-backdrop" onClick={() => setNavOpen(false)} aria-hidden />}
        <aside className={`sidebar ${navOpen ? 'open' : ''}`} id="main-nav">
          <button className="icon-btn nav-close" onClick={() => setNavOpen(false)} aria-label={t.close}><X size={18} /></button>
          <div className="brand"><img className="brand-mark" src={logo} alt="" /><span>{t.appName}</span>{me.config.demo && <Badge tone="warning" title={t.demoHint}>{t.demo}</Badge>}</div>
          <TeamSwitcher me={me} team={team} setTeam={(id) => {
            setTeam(id);
            const next = TEAMS.find((x) => x.id === id);
            nav(director && next?.workspace === 'consultant' ? '/team' : '/');
          }} />
          <nav className="nav" aria-label="Main">
            {isTrainingWs ? (
              <>
                {director ? (
                  <>
                    <NavLink to="/" end title={ux.overviewAll} data-tour="home"><LayoutGrid size={18} />{ux.overviewAll}</NavLink>
                    <NavLink to="/team" title={tr.ws.overview}><LayoutDashboard size={18} />{tr.ws.overview}</NavLink>
                  </>
                ) : (
                  <NavLink to="/" end title={canViewAll ? tr.ws.overview : tr.ws.today} data-tour="home">
                    {canViewAll ? <LayoutDashboard size={18} /> : <Sun size={18} />}
                    {canViewAll ? tr.ws.overview : tr.ws.today}
                  </NavLink>
                )}
                {canViewAll ? (
                  <>
                    <div className="nav-group" data-tour="journey">
                    <div className="nav-label">{t.journey}</div>
                    <NavLink to="/flow/deal" className="nav-phase-link" title={tr.ws.deals.phaseDealTitle} data-tour="phase-deal">
                      <span className="nav-phase phase-deal">1</span>
                      <span className="nav-two"><b>{tr.ws.deals.navDeal}</b><small>{tr.ws.deals.navDealSub}</small></span>
                      {meetingsCount > 0 && <span className="nav-count" title={tr.placementTest.meetingsWaiting(meetingsCount)}>{meetingsCount}</span>}
                    </NavLink>
                    <NavLink to="/flow/spa" className="nav-phase-link" title={tr.ws.deals.phaseSpaTitle} data-tour="phase-spa">
                      <span className="nav-phase phase-spa">2</span>
                      <span className="nav-two"><b>{tr.ws.deals.navSpa}</b><small>{tr.ws.deals.navSpaSub}</small></span>
                    </NavLink>
                    </div>
                    <div className="nav-sep" />
                    <NavLink to="/classes" title={tr.ws.classes} data-tour="classes">
                      <GraduationCap size={18} />{tr.ws.classes}
                      {unmarkedWaiting > 0 && <span className="nav-count">{unmarkedWaiting}</span>}
                    </NavLink>
                    <NavLink to="/calendar" title={tr.ws.calTitle} data-tour="calendar">
                      <CalendarClock size={18} />{cal.nav}
                    </NavLink>
                    <NavLink to="/sheet" title={tr.ws.sheetTitle} data-tour="sheet">
                      <Table2 size={18} />{t.sheet}
                    </NavLink>
                    <NavLink to="/curriculum" title={tr.ws.curriculum}>
                      <BookOpen size={18} />{tr.ws.curriculum}
                    </NavLink>
                  </>
                ) : (
                  <>
                    <NavLink to="/classes" title={tr.ws.classes} data-tour="classes">
                      <GraduationCap size={18} />{tr.ws.classes}
                      {unmarkedWaiting > 0 && <span className="nav-count">{unmarkedWaiting}</span>}
                    </NavLink>
                    <NavLink to="/calendar" title={tr.ws.calTitle} data-tour="calendar">
                      <CalendarClock size={18} />{cal.nav}
                    </NavLink>
                    <NavLink to="/students" title={tr.myStudentsTab} data-tour="students">
                      <Users size={18} />{tr.myStudentsTab}
                    </NavLink>
                  </>
                )}
                {(isAdmin || me.persona.overview) && !director && <NavLink to="/overview" title={ux.overviewAll}><LayoutGrid size={18} />{ux.overviewAll}</NavLink>}
                {advanced && isTrainingManager && <NavLink to="/search" title={t.search}><Search size={18} />{t.search}</NavLink>}
              </>
            ) : (
              <>
                {director ? (
                  <>
                    <NavLink to="/" end title={ux.overviewAll} data-tour="home"><LayoutGrid size={18} />{ux.overviewAll}</NavLink>
                    {home === 'manager' && <NavLink to="/team" title={t.overview}><LayoutDashboard size={18} />{t.overview}</NavLink>}
                  </>
                ) : <NavLink to="/" end title={t[H.label]} data-tour="home"><H.icon size={18} />{t[H.label]}</NavLink>}
                {home === 'manager' && !director && <NavLink to="/mine" title={t.myWork}><Sun size={18} />{t.myWork}</NavLink>}
                {team?.workspace === 'consultant' && <NavLink to="/students" title={ux.students} data-tour="students"><Users size={18} />{ux.students}</NavLink>}
                {(team?.workspace === 'consultant' || director) && <NavLink to="/calendar" title={cal.nav} data-tour="calendar"><CalendarClock size={18} />{cal.nav}</NavLink>}
                {(isAdmin || me.persona.overview) && !director && <NavLink to="/overview" title={ux.overviewAll}><LayoutGrid size={18} />{ux.overviewAll}</NavLink>}
                {hasJourney(team) && (
                  <>
                    <div className="nav-group" data-tour="journey">
                    <div className="nav-label">{t.journey}</div>
                    <NavLink to="/flow/deal" className="nav-phase-link" title={`${t.phaseDeal} · ${t.phaseDealLong}`} data-tour="phase-deal"><span className="nav-phase phase-deal">1</span><span className="nav-two"><b>{advanced ? t.phaseDeal : ux.beforeContract}</b><small>{t.phaseDealLong}</small></span></NavLink>
                    <NavLink to="/flow/spa" className="nav-phase-link" title={`${t.phaseSpa} · ${t.phaseSpaLong}`} data-tour="phase-spa"><span className="nav-phase phase-spa">2</span><span className="nav-two"><b>{advanced ? t.phaseSpa : ux.afterContract}</b><small>{t.phaseSpaLong}</small></span></NavLink>
                    </div>
                    <div className="nav-sep" />
                  </>
                )}
                {team && <NavLink to="/sheet" title={t.sheet} data-tour="sheet"><Table2 size={18} />{t.sheet}</NavLink>}
                {advanced && <NavLink to="/search" title={t.search}><Search size={18} />{t.search}</NavLink>}
              </>
            )}
            {!foldExtras && extraPages}
            {!!me.customerSides.length && home !== 'intake' && <NavLink to="/customers" title={cc.title}><Inbox size={18} />{cc.nav}</NavLink>}
            <NavLink to="/tasks" title={tt.nav} data-tour="tasks"><ListChecks size={18} />{tt.nav}{taskNews > 0 && <span className="nav-count" aria-label={`${tt.unread}: ${taskNews}`}>{taskNews}</span>}</NavLink>
            {ownView && <NavLink to="/team-chat" title={tc.navHint} data-tour="teamchat"><MessagesSquare size={18} />{tc.nav}{teamChatUnread > 0 && <span className="nav-count" aria-label={tc.unreadChats(teamChatUnread)}>{countLabel(teamChatUnread)}</span>}</NavLink>}
            {finMenu && <NavLink to="/finance" title={fin.nav} data-tour="finance"><Landmark size={18} />{fin.nav}{finWaiting > 0 && <span className="nav-count">{finWaiting}</span>}</NavLink>}
            {trainingMenu && (!isTrainingWs || advanced) && <NavLink to="/training" title={tr.navHint} data-tour="training"><GraduationCap size={18} />{tr.nav}</NavLink>}
            {appMenu && <NavLink to="/app" title={a.menuHint} data-tour="app"><TabletSmartphone size={18} />{a.menu}{unreadChats > 0 && <span className="nav-count" aria-label={a.unreadMsgs(unreadChats)}>{countLabel(unreadChats)}</span>}</NavLink>}
            {foldExtras && (
              <details key={String(onExtra)} className="nav-more" open={onExtra}>
                <summary data-tour="files" title={ux.morePages}><ChevronDown size={18} />{ux.morePages}{ktMenu && ktNew > 0 && <span className="nav-count">{ktNew}</span>}</summary>
                {extraPages}
              </details>
            )}
            {isAdmin && <NavLink to="/settings" title={noTeam > 0 ? `${t.settings} · ${t.noTeamCallout(noTeam)}` : t.settings}><Settings size={18} />{t.settings}{noTeam > 0 && <span className="nav-count" aria-label={t.noTeamCallout(noTeam)}>{noTeam}</span>}</NavLink>}
            {!isAdmin && editsAll(me.persona) && <NavLink to="/settings" title={t.settings}><Settings size={18} />{t.settings}{toDecide > 0 && <span className="nav-count">{toDecide}</span>}</NavLink>}
            {/* A consultant who suggested a change reads here what became of it, and why */}
            {!isAdmin && !editsAll(me.persona) && suggested.some((r) => r.mine) && <NavLink to="/settings" title={rulesText.mineOnly}><ClipboardCheck size={18} />{rulesText.approvals}</NavLink>}
            <div className="nav-sep" />
            <NavLink to="/help" title={ux.help} data-tour="help"><LifeBuoy size={18} />{ux.help}</NavLink>
          </nav>
          <UserMenu me={me} lang={lang} setLang={setLang} alerts={alerts} />
        </aside>
        <div className="workarea">
          <header className="topbar">
            <button className="icon-btn menu-btn" onClick={() => setNavOpen(true)} aria-label={t.menu} aria-expanded={navOpen} aria-controls="main-nav"><Menu size={20} /></button>
            <CommandSearch me={me} team={team} trainingMenu={trainingMenu} />
            <div className="mode-switch" data-tour="mode" title={t.modeHint}>
              <Segmented size="sm" value={mode} onChange={setMode} options={[{ value: 'simple', label: t.simple }, { value: 'advanced', label: t.advanced }]} />
            </div>
            {!me.persona.viewAs && <ClockButton />}
            <HandoverHost me={me} desktop={alerts.on} />
            {!!me.persona.bitrixUserId && <ActivityBellHost list={activity} fallback={openActivity} />}
          </header>
          {alerts.ask && (
            <div className="alerts-bar" role="region" aria-label={a.alerts.menu}>
              <BellRing size={16} aria-hidden />
              <span>{a.alerts.ask}</span>
              <button className="btn btn-primary btn-sm" onClick={() => void alerts.enable()}>{a.alerts.turnOn}</button>
              <button className="btn btn-sm" onClick={alerts.dismiss}>{a.alerts.later}</button>
            </div>
          )}
          <UnsentBar open={openRecord} />
          <main className="main">{children}</main>
        </div>
      </div>
      <RecordDrawer me={me} />
      {trainingMenu && <TrainingDrawerHost me={me} />}
      <TourHost ctx={tourCtx(me, team)} autoStart={!!team && loc.pathname === '/'} />
    </div>
    </TrainingFocusProvider>
  );
}

function TeamSwitcher({ me, team, setTeam }: { me: Me; team?: Team; setTeam: (id: string) => void }) {
  const { t, lang } = useT();
  const [open, setOpen] = useState(false);
  if (!team) return null;
  const many = me.teams.length > 1;
  const body = (
    <>
      <span className="team-tile">{team.name.en.slice(0, 2).toUpperCase()}</span>
      <span className="team-text"><b>{team.name[lang]}</b><small>{t.roles[me.persona.role]}</small></span>
      {many && <ChevronsUpDown size={16} className="muted" />}
    </>
  );
  if (!many) return <div className="team-switch" data-tour="team">{body}</div>;
  return (
    <Popover open={open} setOpen={setOpen} width={240}
      trigger={<button className="team-switch" data-tour="team" onClick={() => setOpen(!open)} aria-label={t.workspace}>{body}</button>}>
      <div className="menu">
        <div className="menu-label">{t.workspace}</div>
        {me.teams.map((x) => (
          <button key={x.id} className="menu-item" onClick={() => { setOpen(false); setTeam(x.id); }}>
            <span className="team-tile team-tile-sm">{x.name.en.slice(0, 2).toUpperCase()}</span>{x.name[lang]}
            {x.id === team.id && <Check size={15} className="menu-check" />}
          </button>
        ))}
      </div>
    </Popover>
  );
}

function UserMenu({ me, lang, setLang, alerts }: { me: Me; lang: Lang; setLang: (l: Lang) => void; alerts: ChatAlerts }) {
  const { t } = useT();
  const a = useAppT();
  const [open, setOpen] = useState(false);
  const qc = useQueryClient();
  const toast = useToast();
  const disconnect = async () => { await api.post('/api/bitrix/disconnect'); toast(t.done); qc.invalidateQueries(); setOpen(false); };
  return (
    <Popover open={open} setOpen={setOpen} width={250}
      trigger={
        <button className="user-btn" data-tour="user" onClick={() => setOpen(!open)}>
          <Avatar name={me.actual.name} size={30} />
          <span className="user-text"><b>{me.actual.name}</b><small>{me.actual.email}</small></span>
        </button>
      }>
      <div className="menu menu-up">
        <div className="menu-label"><Languages size={13} /> {t.language}</div>
        {(['mn', 'en', 'ko'] as Lang[]).map((l) => (
          <button key={l} className="menu-item" onClick={() => { setLang(l); setOpen(false); }}>
            {l === 'mn' ? 'Монгол' : l === 'en' ? 'English' : '한국어'}{lang === l && <Check size={15} className="menu-check" />}
          </button>
        ))}
        {alerts.available && alerts.permission !== 'unsupported' && (
          <>
            <div className="menu-sep" />
            {alerts.permission === 'denied'
              ? <div className="menu-label" title={a.alerts.blockedHint}><BellOff size={13} /> {a.alerts.blocked}</div>
              : (
                <button className="menu-item" aria-pressed={alerts.on} onClick={() => void (alerts.on ? alerts.disable() : alerts.enable())}>
                  {alerts.on ? <BellRing size={15} /> : <BellOff size={15} />} {a.alerts.menu}
                  {alerts.on && <Check size={15} className="menu-check" />}
                </button>
              )}
          </>
        )}
        <div className="menu-sep" />
        {me.bitrix.connected
          ? <button className="menu-item" onClick={disconnect}><LogOut size={15} /> {t.bitrixConnected} · {t.disconnect}</button>
          : me.bitrix.oauthReady && <a className="menu-item" href={bitrixSignInHref()}><Link2 size={15} /> {t.connectBitrix}</a>}
        <button className="menu-item" onClick={() => void signOut()}><LogOut size={15} /> {t.signOut}</button>
      </div>
    </Popover>
  );
}

/** Search from anywhere: results appear as you type; Enter opens the first one. Ctrl/⌘ K focuses it. */
/** Bell wrapper mounted inside TrainingFocusProvider so placement events open the training drawer directly. */
function ActivityBellHost({ list, fallback }: { list: StudentActivity[]; fallback: (x: StudentActivity) => void }) {
  const { openStudent } = useOpenTraining();
  const handleOpen = (x: StudentActivity) => {
    if (x.kind.startsWith('placement_') && x.studentId) {
      openStudent(x.studentId);
      return;
    }
    fallback(x);
  };
  return <Bell list={list} open={handleOpen} />;
}

function CommandSearch({ me, team, trainingMenu }: { me: Me; team?: Team; trainingMenu: boolean }) {
  const { t } = useT();
  const tr = useTrainingT();
  const { mode } = useMode();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const { openClass, openStudent } = useOpenTraining();
  const nav = useNavigate();
  const ref = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState('');
  const [debounced, setDebounced] = useState('');
  const [focus, setFocus] = useState(false);
  const [sel, setSel] = useState(0);
  const { canManage, canViewAll } = trainingPerms(me);
  const isTrainingSearch = team?.id === 'surgalt' && trainingMenu;
  const showCrmSearch = !isTrainingSearch || (mode === 'advanced' && canManage);
  useEffect(() => { const h = setTimeout(() => setDebounced(q.trim()), 220); return () => clearTimeout(h); }, [q]);
  useEffect(() => setSel(0), [debounced]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); ref.current?.focus(); ref.current?.select(); } };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  const res = useQuery({
    queryKey: ['search', debounced],
    enabled: showCrmSearch && debounced.length >= 2,
    queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(debounced)}`),
  });
  const trStudentsQ = useQuery({
    queryKey: ['training', 'students', 'cmd', canViewAll ? 'all' : 'mine', debounced],
    enabled: isTrainingSearch && debounced.length >= 2,
    queryFn: () => api.get<Page<TrainingStudentOption>>(
      `/api/app/training/students?q=${encodeURIComponent(debounced)}&limit=6${canViewAll ? '' : '&mine=1'}`,
    ),
  });
  const trClassesQ = useQuery({
    queryKey: ['training', 'classes'],
    enabled: isTrainingSearch && focus,
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const needle = debounced.toLowerCase();
  const trStudents = isTrainingSearch && debounced.length >= 2 ? (trStudentsQ.data?.items || []) : [];
  const trClasses = isTrainingSearch && debounced.length >= 2
    ? (trClassesQ.data?.items || [])
      .filter((c) => canViewAll || c.isMine || !c.teacherId)
      .filter((c) => `${c.name} ${c.levelCode || ''} ${c.teacherName || ''}`.toLowerCase().includes(needle))
      .slice(0, 5)
    : [];
  const crmRows = showCrmSearch ? (res.data?.rows || []).slice(0, 6) : [];

  type CmdItem =
    | { kind: 'tr-student'; key: string; s: TrainingStudentOption }
    | { kind: 'tr-class'; key: string; c: AdminTrainingClass }
    | { kind: 'crm'; key: string; r: Row };
  const items: CmdItem[] = [
    ...trStudents.map((s) => ({ kind: 'tr-student' as const, key: `ts:${s.accountId}`, s })),
    ...trClasses.map((c) => ({ kind: 'tr-class' as const, key: `tc:${c.id}`, c })),
    ...crmRows.map((r) => ({ kind: 'crm' as const, key: r.key, r })),
  ];

  const pick = (item: CmdItem) => {
    if (item.kind === 'tr-student') openStudent(item.s.accountId, item.s.activeClassId || undefined);
    else if (item.kind === 'tr-class') openClass(item.c.id);
    else open(item.r);
    setFocus(false);
    ref.current?.blur();
  };
  const show = focus && q.trim().length > 0;
  const fetching = (isTrainingSearch && trStudentsQ.isFetching && !trStudentsQ.data) || (showCrmSearch && res.isFetching && !res.data);

  return (
    <div className="cmd" data-tour="search">
      <Search size={17} className="cmd-icon" />
      <input ref={ref} value={q} placeholder={isTrainingSearch ? tr.ws.cmdPlaceholder : t.searchPlaceholder} aria-label={t.search}
        onChange={(e) => setQ(e.target.value)} onFocus={() => setFocus(true)} onBlur={() => setTimeout(() => setFocus(false), 150)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') { e.preventDefault(); setSel((s) => Math.min(s + 1, Math.max(0, items.length - 1))); }
          if (e.key === 'ArrowUp') { e.preventDefault(); setSel((s) => Math.max(s - 1, 0)); }
          if (e.key === 'Enter') {
            if (items[sel]) pick(items[sel]);
            else if (showCrmSearch && q.trim()) nav(`/search?q=${encodeURIComponent(q.trim())}`);
          }
          if (e.key === 'Escape') ref.current?.blur();
        }} />
      <kbd className="cmd-kbd">Ctrl K</kbd>
      {show && (
        <div className="cmd-results">
          {q.trim().length < 2 ? <div className="cmd-empty">{t.typeMore}</div>
            : fetching ? <div className="cmd-empty"><Loader2 size={15} className="spin" /> {t.searching}</div>
              : items.length === 0 ? <div className="cmd-empty">{t.noResults}</div>
                : items.map((item, i) => (
                  <button key={item.key} className={`cmd-row ${i === sel ? 'sel' : ''}`} onMouseEnter={() => setSel(i)} onMouseDown={(e) => { e.preventDefault(); pick(item); }}>
                    {item.kind === 'tr-student' ? (
                      <>
                        <Avatar name={item.s.fullName} size={28} />
                        <span className="cmd-row-main">
                          <b>{item.s.fullName}</b>
                          <small>{[tr.ws.cmdStudents, item.s.eligibleLevelCode || tr.unplacedLabel, item.s.activeClassName].filter(Boolean).join(' · ')}</small>
                        </span>
                        <Badge tone={item.s.eligibleLevelCode ? 'brand' : 'warning'}>{item.s.eligibleLevelCode || tr.unplacedLabel}</Badge>
                      </>
                    ) : item.kind === 'tr-class' ? (
                      <>
                        <span className="team-tile team-tile-sm">{item.c.levelCode || '–'}</span>
                        <span className="cmd-row-main">
                          <b>{item.c.name}</b>
                          <small>{[tr.ws.cmdClasses, item.c.teacherName].filter(Boolean).join(' · ')}</small>
                        </span>
                        <Badge tone="neutral">{item.c.seatsTaken}{item.c.seats ? `/${item.c.seats}` : ''}</Badge>
                      </>
                    ) : (
                      <>
                        <Avatar name={item.r.contact?.name || item.r.title} size={28} />
                        <span className="cmd-row-main"><b>{item.r.contact?.name || item.r.title}</b><small>{item.r.contact?.phone || item.r.title}</small></span>
                        <StageBadge info={stageInfo(portal, item.r.stageId)} />
                      </>
                    )}
                  </button>
                ))}
          {showCrmSearch && debounced.length >= 2 && <button className="cmd-all" onMouseDown={(e) => { e.preventDefault(); nav(`/search?q=${encodeURIComponent(q.trim())}`); }}>{t.searchAll} →</button>}
        </div>
      )}
    </div>
  );
}

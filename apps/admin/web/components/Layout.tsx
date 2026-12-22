import { useEffect, useRef, useState, type ReactNode } from 'react';
import { NavLink, useLocation, useNavigate, useSearchParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Sun, LayoutDashboard, Table2, Settings, Search, Wallet, FileCheck, Smartphone, Inbox, ChevronsUpDown, Check, Eye,
  Link2, LogOut, Languages, Loader2, Menu, X, TabletSmartphone, Users, LayoutGrid, LifeBuoy, CalendarClock, School, ShieldCheck, ClipboardCheck, Landmark, GraduationCap,
  BellRing, BellOff, Phone, FolderOpen, Palette, SwatchBook,
} from 'lucide-react';
import { countLabel, useAppAccess, useUnreadChats } from './AppPanel';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT, type Lang } from '../i18n';
import { Avatar, Popover, StageBadge, useToast, Badge, Segmented, useMode } from './ui';
import { useUX } from '../uxText';
import { useCal } from '../calendarText';
import { api } from '../api';
import { bitrixSignInHref, signOut } from '../backend';
import { homeFor, stageInfo, usePortal, type Me, type Row } from '../lib';
import { RecordDrawer, useOpenRecord } from './RecordView';
import { UnsentBar } from './Unsent';
import { TEAMS, type Team } from '../../shared/teams';
import { hasJourney } from '../../shared/flows';
import { useFinMe, useInbox } from '../finance';
import { useFin } from '../financeText';
import { useKtMe } from '../kt';
import { useKtT } from '../ktText';
import { useChatAlerts, type ChatAlerts } from '../useChatAlerts';
import { useStaff, needsTeam } from '../staff';
import { useOpenAssessments } from '../screens/Training';
import { useFilesT } from '../filesText';
import { useCustomize } from '../prefs/Customize';
import { useCz } from '../prefs/text';
import { usePrefsStore } from '../prefs/store';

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
  // Admins see how many people can sign in but have no team yet (they see an empty page until one is picked)
  const noTeam = (useStaff(isAdmin).data?.staff || []).filter(needsTeam).length;
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const access = useAppAccess().data;
  const appMenu = !!access?.menu;
  const trainingMenu = !!access?.training;
  const a = useAppT();
  const tr = useTrainingT();
  const ft = useFilesT();
  const unreadChats = useUnreadChats(!!access?.chatInbox);
  const alerts = useChatAlerts(!!access?.chatInbox, { title: a.alerts.title, attachment: a.alerts.attachment });
  const ux = useUX();
  const cal = useCal();
  const { mode, setMode } = useMode();
  const advanced = mode === 'advanced';
  const openAssess = useOpenAssessments(trainingMenu);
  const trainingWaiting = openAssess.data?.items.length || 0;
  // Санхүү: for accountants, approvers, the director, team managers (budget requests), and anyone with an open request
  const fin = useFin();
  const finMe = useFinMe().data;
  const finInbox = useInbox(!!finMe).data;
  const finWaiting = (finInbox?.toApprove || 0) + (finInbox?.toPay || 0) + (finInbox?.payrollToApprove || 0);
  const finMenu = !!finMe && (finMe.branches.length > 0 || finMe.canRequestBudget || !!finInbox?.myOpen);
  const ktMe = useKtMe().data;
  const ktText = useKtT();
  const ktMenu = !!ktMe?.can.workspace;
  // On a phone the menu slides in from the left; it closes when you go somewhere
  const [navOpen, setNavOpen] = useState(false);
  const openRecord = useOpenRecord();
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

  return (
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
          <div className="brand"><span className="brand-mark">E</span><span>{t.appName}</span>{me.config.demo && <Badge tone="warning" title={t.demoHint}>{t.demo}</Badge>}</div>
          <TeamSwitcher me={me} team={team} setTeam={(id) => {
            setTeam(id);
            const next = TEAMS.find((x) => x.id === id);
            nav(director && next?.workspace === 'consultant' ? '/team' : '/');
          }} />
          <nav className="nav" aria-label="Main">
            {director ? (
              <>
                <NavLink to="/" end title={ux.overviewAll}><LayoutGrid size={18} />{ux.overviewAll}</NavLink>
                {home === 'manager' && <NavLink to="/team" title={t.overview}><LayoutDashboard size={18} />{t.overview}</NavLink>}
              </>
            ) : <NavLink to="/" end title={t[H.label]} data-tour="home"><H.icon size={18} />{t[H.label]}</NavLink>}
            {home === 'manager' && !director && <NavLink to="/mine" title={t.myWork}><Sun size={18} />{t.myWork}</NavLink>}
            {team?.workspace === 'consultant' && <NavLink to="/students" title={ux.students} data-tour="students"><Users size={18} />{ux.students}</NavLink>}
            {(team?.workspace === 'consultant' || director) && <NavLink to="/calendar" title={cal.nav}><CalendarClock size={18} />{cal.nav}</NavLink>}
            {isAdmin && !director && <NavLink to="/overview" title={ux.overviewAll}><LayoutGrid size={18} />{ux.overviewAll}</NavLink>}
            {hasJourney(team) && (
              <>
                <div className="nav-label">{t.journey}</div>
                <NavLink to="/flow/deal" className="nav-phase-link" title={`${t.phaseDeal} · ${t.phaseDealLong}`}><span className="nav-phase phase-deal">1</span><span className="nav-two"><b>{advanced ? t.phaseDeal : ux.beforeContract}</b><small>{t.phaseDealLong}</small></span></NavLink>
                <NavLink to="/flow/spa" className="nav-phase-link" title={`${t.phaseSpa} · ${t.phaseSpaLong}`}><span className="nav-phase phase-spa">2</span><span className="nav-two"><b>{advanced ? t.phaseSpa : ux.afterContract}</b><small>{t.phaseSpaLong}</small></span></NavLink>
                <div className="nav-sep" />
              </>
            )}
            {team && <NavLink to="/sheet" title={t.sheet} data-tour="sheet"><Table2 size={18} />{t.sheet}</NavLink>}
            <NavLink to="/files" title={ft.navHint}><FolderOpen size={18} />{ft.nav}</NavLink>
            {advanced && <NavLink to="/search" title={t.search}><Search size={18} />{t.search}</NavLink>}
            {finMenu && <NavLink to="/finance" title={fin.nav}><Landmark size={18} />{fin.nav}{finWaiting > 0 && <span className="nav-count">{finWaiting}</span>}</NavLink>}
            {ktMenu && <NavLink to="/kt" title={ktText.title}><Phone size={18} />{ktText.nav}{!!ktMe?.newRequests && <span className="nav-count">{ktMe.newRequests}</span>}</NavLink>}
            {trainingMenu && <NavLink to="/training" title={tr.navHint}><GraduationCap size={18} />{tr.nav}{trainingWaiting > 0 && <span className="nav-count">{trainingWaiting}</span>}</NavLink>}
            {appMenu && <NavLink to="/app" title={a.menuHint}><TabletSmartphone size={18} />{a.menu}{unreadChats > 0 && <span className="nav-count" aria-label={a.unreadMsgs(unreadChats)}>{countLabel(unreadChats)}</span>}</NavLink>}
            {isAdmin && <NavLink to="/settings" title={noTeam > 0 ? `${t.settings} · ${t.noTeamCallout(noTeam)}` : t.settings}><Settings size={18} />{t.settings}{noTeam > 0 && <span className="nav-count" aria-label={t.noTeamCallout(noTeam)}>{noTeam}</span>}</NavLink>}
            <div className="nav-sep" />
            <NavLink to="/help" title={ux.help}><LifeBuoy size={18} />{ux.help}</NavLink>
          </nav>
          <UserMenu me={me} lang={lang} setLang={setLang} alerts={alerts} />
        </aside>
        <div className="workarea">
          <header className="topbar">
            <button className="icon-btn menu-btn" onClick={() => setNavOpen(true)} aria-label={t.menu} aria-expanded={navOpen} aria-controls="main-nav"><Menu size={20} /></button>
            <CommandSearch />
            <div className="mode-switch" data-tour="mode" title={t.modeHint}>
              <Segmented size="sm" value={mode} onChange={setMode} options={[{ value: 'simple', label: t.simple }, { value: 'advanced', label: t.advanced }]} />
            </div>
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
    </div>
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
  if (!many) return <div className="team-switch">{body}</div>;
  return (
    <Popover open={open} setOpen={setOpen} width={240}
      trigger={<button className="team-switch" onClick={() => setOpen(!open)} aria-label={t.workspace}>{body}</button>}>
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
  const customize = useCustomize();
  const cz = useCz();
  const store = usePrefsStore();
  const disconnect = async () => { await api.post('/api/bitrix/disconnect'); toast(t.done); qc.invalidateQueries(); setOpen(false); };
  return (
    <Popover open={open} setOpen={setOpen} width={250}
      trigger={
        <button className="user-btn" onClick={() => setOpen(!open)}>
          <Avatar name={me.actual.name} size={30} />
          <span className="user-text"><b>{me.actual.name}</b><small>{me.actual.email}</small></span>
        </button>
      }>
      <div className="menu menu-up">
        <button className="menu-item menu-yours" onClick={() => { setOpen(false); customize(); }}><Palette size={15} /> {cz.menu}</button>
        <button className="menu-item" aria-pressed={store.standard} title={cz.standardHint} onClick={() => { store.setStandard(!store.standard); setOpen(false); }}>
          <SwatchBook size={15} /> {cz.standard}{store.standard && <Check size={15} className="menu-check" />}
        </button>
        <div className="menu-sep" />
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
function CommandSearch() {
  const { t } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const nav = useNavigate();
  const ref = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState('');
  const [debounced, setDebounced] = useState('');
  const [focus, setFocus] = useState(false);
  const [sel, setSel] = useState(0);
  useEffect(() => { const h = setTimeout(() => setDebounced(q.trim()), 250); return () => clearTimeout(h); }, [q]);
  useEffect(() => setSel(0), [debounced]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); ref.current?.focus(); ref.current?.select(); } };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
  const res = useQuery({ queryKey: ['search', debounced], enabled: debounced.length >= 2, queryFn: () => api.get<{ rows: Row[] }>(`/api/search?q=${encodeURIComponent(debounced)}`) });
  const rows = (res.data?.rows || []).slice(0, 8);
  const pick = (r: Row) => { open(r); setFocus(false); ref.current?.blur(); };
  const show = focus && q.trim().length > 0;
  return (
    <div className="cmd">
      <Search size={17} className="cmd-icon" />
      <input ref={ref} value={q} placeholder={t.searchPlaceholder} aria-label={t.search}
        onChange={(e) => setQ(e.target.value)} onFocus={() => setFocus(true)} onBlur={() => setTimeout(() => setFocus(false), 150)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') { e.preventDefault(); setSel((s) => Math.min(s + 1, rows.length - 1)); }
          if (e.key === 'ArrowUp') { e.preventDefault(); setSel((s) => Math.max(s - 1, 0)); }
          if (e.key === 'Enter') { if (rows[sel]) pick(rows[sel]); else if (q.trim()) nav(`/search?q=${encodeURIComponent(q.trim())}`); }
          if (e.key === 'Escape') ref.current?.blur();
        }} />
      <kbd className="cmd-kbd">Ctrl K</kbd>
      {show && (
        <div className="cmd-results">
          {q.trim().length < 2 ? <div className="cmd-empty">{t.typeMore}</div>
            : res.isFetching && !res.data ? <div className="cmd-empty"><Loader2 size={15} className="spin" /> {t.searching}</div>
              : rows.length === 0 ? <div className="cmd-empty">{t.noResults}</div>
                : rows.map((r, i) => (
                  <button key={r.key} className={`cmd-row ${i === sel ? 'sel' : ''}`} onMouseEnter={() => setSel(i)} onMouseDown={(e) => { e.preventDefault(); pick(r); }}>
                    <Avatar name={r.contact?.name || r.title} size={28} />
                    <span className="cmd-row-main"><b>{r.contact?.name || r.title}</b><small>{r.contact?.phone || r.title}</small></span>
                    <StageBadge info={stageInfo(portal, r.stageId)} />
                  </button>
                ))}
          {debounced.length >= 2 && <button className="cmd-all" onMouseDown={(e) => { e.preventDefault(); nav(`/search?q=${encodeURIComponent(q.trim())}`); }}>{t.searchAll} →</button>}
        </div>
      )}
    </div>
  );
}

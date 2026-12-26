import { useEffect, useState, type ReactNode } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { ChevronsUpDown, Check, Eye, Link2, LogOut, Languages, Menu, X, BellRing, BellOff } from 'lucide-react';
import { useAppAccess } from './AppPanel';
import { useAppT } from '../appText';
import logo from '../logo.svg';
import { useT, type Lang } from '../i18n';
import { Avatar, Popover, useToast, Badge, Segmented, useMode } from './ui';
import { api } from '../api';
import { bitrixSignInHref, signOut } from '../backend';
import { type Me } from '../lib';
import { RecordDrawer, useOpenRecord } from './RecordView';
import { TrainingDrawerHost, TrainingFocusProvider, useOpenTraining } from './TrainingDrawerHost';
import { UnsentBar } from './Unsent';
import type { StudentActivity } from '@eduline/api';
import { TEAMS, type Team } from '../../shared/teams';
import { useChatAlerts, type ChatAlerts } from '../useChatAlerts';
import { useActivity } from '../useActivity';
import { Bell } from './Bell';
import { ClockButton } from './ClockButton';
import { HandoverHost } from './Handover';
import { useTeamChatLive } from '../teamChat';
import { TourHost, tourCtx } from './Tour';
import { usePages } from '../pages';
import { CommandSearch } from './CommandSearch';
import { SidebarNav } from './SidebarNav';
import { ChatDock } from './ChatDock';

export function Layout({ me, team, setTeam, children }: { me: Me; team?: Team; setTeam: (id: string) => void; children: ReactNode }) {
  const { t, lang, setLang } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const access = useAppAccess().data;
  const trainingMenu = !!access?.training;
  const a = useAppT();
  const alerts = useChatAlerts(!!access?.chatInbox, { title: a.alerts.title, attachment: a.alerts.attachment });
  // The staff's own chat is the signed-in person's, so it is off while an admin views the dashboard as someone else
  useTeamChatLive(!me.persona.viewAs, alerts.on);
  const pages = usePages(me, team);
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const { mode, setMode } = useMode();
  const advanced = mode === 'advanced';
  const isTrainingWs = team?.id === 'surgalt';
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
          <SidebarNav pages={pages} fold={!advanced && team?.workspace === 'consultant' && !isTrainingWs} />
          <UserMenu me={me} lang={lang} setLang={setLang} alerts={alerts} />
        </aside>
        <div className="workarea">
          <header className="topbar">
            <button className="icon-btn menu-btn" onClick={() => setNavOpen(true)} aria-label={t.menu} aria-expanded={navOpen} aria-controls="main-nav"><Menu size={20} /></button>
            <CommandSearch me={me} team={team} trainingMenu={trainingMenu} pages={pages} />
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
      <ChatDock me={me} studentInbox={!!access?.chatInbox} />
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

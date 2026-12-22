import { lazy, Suspense, useEffect, useRef, useState, type ReactNode } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Search, ChevronsUpDown, Check, Eye, Link2, LogOut, Languages, Loader2, Menu, X, BellRing, BellOff, Palette, SwatchBook, ListOrdered, SmilePlus,
} from 'lucide-react';
import { useAppAccess } from './AppPanel';
import { useAppT } from '../appText';
import { useT, type Lang } from '../i18n';
import { Avatar, Popover, StageBadge, useToast, Badge, Segmented, useMode } from './ui';
import { api } from '../api';
import { bitrixSignInHref, signOut } from '../backend';
import { stageInfo, useNarrow, usePortal, type Me, type Row } from '../lib';
import { RecordDrawer, useOpenRecord } from './RecordView';
import { UnsentBar } from './Unsent';
import { TEAMS, type Team } from '../../shared/teams';
import { useChatAlerts, type ChatAlerts } from '../useChatAlerts';
import { useCustomize } from '../prefs/Customize';
import { useCz } from '../prefs/text';
import { usePrefs, usePrefsStore } from '../prefs/store';
import { ArrangeNav, SideNav } from '../shell/SideNav';
import { useNavItems, usePlaces } from '../shell/items';
import { PinButton, QuickBar, SoundStop, TeamToday } from '../shell/TopTools';
import { Keys } from '../shell/Shortcuts';
import { CountAlerts } from '../shell/CountAlerts';
import { Effects } from '../shell/Effects';
import { isPet } from '../shell/PetArt';
import { MyAvatar } from '../shell/faces';
import { useMyMood } from '../shell/mood';
import { forgetDrafts } from '../shell/drafts';
import { useStartPage } from '../shell/start';
import { useShell } from '../shell/text';

const Pet = lazy(() => import('../shell/Pet'));
const MoodModal = lazy(() => import('../shell/MoodModal'));
const SideGarden = lazy(() => import('../shell/Garden').then((m) => ({ default: m.SideGarden })));

export function Layout({ me, team, setTeam, children }: { me: Me; team?: Team; setTeam: (id: string) => void; children: ReactNode }) {
  const { t, lang, setLang } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const access = useAppAccess().data;
  const a = useAppT();
  const shell = useShell();
  const { mode, setMode } = useMode();
  const alerts = useChatAlerts(!!access?.chatInbox, { title: a.alerts.title, attachment: a.alerts.attachment, hidden: shell.alerts.hidden });
  // The person's own sidebar. Tablets and phones keep the usual place and size (css/shell.css), only order and names change.
  const nav0 = useNavItems(me, team);
  const places = usePlaces(me, team, nav0.items);
  const narrow = useNarrow(980);
  const rail = !useNarrow(640) && narrow; // a tablet: icons only
  const [navPrefs] = usePrefs('nav');
  const [fun] = usePrefs('fun');
  const place = !narrow && (navPrefs.place === 'right' || navPrefs.place === 'top') ? navPrefs.place : 'left';
  const size = !narrow && (navPrefs.size === 'icons' || navPrefs.size === 'wide') ? navPrefs.size : 'normal';
  const words = size !== 'icons';
  const [arranging, setArranging] = useState(false);
  const customize = useCustomize();
  const arrangeHere = arranging && words && !rail && place !== 'top';
  const [moodOpen, setMoodOpen] = useState(false);
  const pet = !narrow && isPet(fun.pet?.kind) ? fun.pet : null;
  const petInSide = pet && pet.place !== 'corner' && place !== 'top';
  useStartPage(me.actual.email, nav0.items);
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
      <Effects />
      <CountAlerts me={me} notify={alerts.notify} items={nav0.items} />
      <Keys items={nav0.items} places={places} />
      <div className="shell" data-navplace={place === 'left' ? undefined : place} data-navsize={size === 'normal' ? undefined : size}>
        {navOpen && <div className="nav-backdrop" onClick={() => setNavOpen(false)} aria-hidden />}
        <aside className={`sidebar ${navOpen ? 'open' : ''}`} id="main-nav">
          <button className="icon-btn nav-close" onClick={() => setNavOpen(false)} aria-label={t.close}><X size={18} /></button>
          <div className="brand"><span className="brand-mark">E</span><span>{t.appName}</span>{me.config.demo && <Badge tone="warning" title={t.demoHint}>{t.demo}</Badge>}</div>
          <TeamSwitcher me={me} team={team} alignRight={place === 'right'} setTeam={(id) => {
            setTeam(id);
            const next = TEAMS.find((x) => x.id === id);
            nav(director && next?.workspace === 'consultant' ? '/team' : '/');
          }} />
          {arrangeHere ? <ArrangeNav nav={nav0} onDone={() => setArranging(false)} /> : <SideNav nav={nav0} words={words} place={place} rail={rail} />}
          {!arrangeHere && fun.gardenInSide === true && words && place !== 'top' && !narrow && <Suspense fallback={null}><SideGarden /></Suspense>}
          {petInSide && <Suspense fallback={null}><Pet kind={pet.kind} name={typeof pet.name === 'string' ? pet.name : undefined} /></Suspense>}
          <UserMenu me={me} lang={lang} setLang={setLang} alerts={alerts} alignRight={place !== 'left'} onMood={() => setMoodOpen(true)}
            onArrange={() => { if (words && !rail && place !== 'top') setArranging(true); else customize('nav'); }} />
        </aside>
        <div className="workarea">
          <header className="topbar">
            <button className="icon-btn menu-btn" onClick={() => setNavOpen(true)} aria-label={t.menu} aria-expanded={navOpen} aria-controls="main-nav"><Menu size={20} /></button>
            <CommandSearch />
            <QuickBar me={me} team={team} items={nav0.items} places={places} />
            <div className="mode-switch" data-tour="mode" title={t.modeHint}>
              <Segmented size="sm" value={mode} onChange={setMode} options={[{ value: 'simple', label: t.simple }, { value: 'advanced', label: t.advanced }]} />
            </div>
            <SoundStop />
            <TeamToday onSet={() => setMoodOpen(true)} />
            <PinButton items={nav0.items} />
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
      {pet && !petInSide && <Suspense fallback={null}><Pet corner kind={pet.kind} name={typeof pet.name === 'string' ? pet.name : undefined} /></Suspense>}
      {moodOpen && <Suspense fallback={null}><MoodModal onClose={() => setMoodOpen(false)} /></Suspense>}
    </div>
  );
}

function TeamSwitcher({ me, team, setTeam, alignRight }: { me: Me; team?: Team; setTeam: (id: string) => void; alignRight: boolean }) {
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
    <Popover open={open} setOpen={setOpen} width={240} align={alignRight ? 'right' : 'left'}
      trigger={<button className="team-switch" title={team.name[lang]} onClick={() => setOpen(!open)} aria-label={t.workspace}>{body}</button>}>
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

function UserMenu({ me, lang, setLang, alerts, alignRight, onMood, onArrange }: {
  me: Me; lang: Lang; setLang: (l: Lang) => void; alerts: ChatAlerts; alignRight: boolean; onMood: () => void; onArrange: () => void;
}) {
  const { t } = useT();
  const a = useAppT();
  const [open, setOpen] = useState(false);
  const qc = useQueryClient();
  const toast = useToast();
  const customize = useCustomize();
  const cz = useCz();
  const store = usePrefsStore();
  const shell = useShell();
  const mood = useMyMood();
  const disconnect = async () => { await api.post('/api/bitrix/disconnect'); toast(t.done); qc.invalidateQueries(); setOpen(false); };
  return (
    <Popover open={open} setOpen={setOpen} width={250} align={alignRight ? 'right' : 'left'}
      trigger={
        <button className="user-btn" onClick={() => setOpen(!open)}>
          <MyAvatar size={30} usual={<Avatar name={me.actual.name} size={30} />} />
          <span className="user-text"><b>{me.actual.name}</b><small>{mood ? `${mood.emoji} ${mood.text}` : me.actual.email}</small></span>
        </button>
      }>
      <div className="menu menu-up">
        <button className="menu-item menu-yours" onClick={() => { setOpen(false); customize(); }}><Palette size={15} /> {cz.menu}</button>
        <button className="menu-item" aria-pressed={store.standard} title={cz.standardHint} onClick={() => { store.setStandard(!store.standard); setOpen(false); }}>
          <SwatchBook size={15} /> {cz.standard}{store.standard && <Check size={15} className="menu-check" />}
        </button>
        <button className="menu-item" onClick={() => { setOpen(false); onArrange(); }}><ListOrdered size={15} /> {shell.nav.arrange}</button>
        <button className="menu-item" onClick={() => { setOpen(false); onMood(); }}><SmilePlus size={15} /> {mood ? `${shell.mood.change} · ${mood.emoji}` : shell.mood.menu}</button>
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
        <button className="menu-item" onClick={() => { forgetDrafts(); void signOut(); }}><LogOut size={15} /> {t.signOut}</button>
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

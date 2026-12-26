import { ActiveTeam } from './components/StudentWorkspace';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter, Routes, Route, Navigate, useLocation, useParams } from 'react-router';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import '@fontsource-variable/inter';
import { I18nProvider, useT } from './i18n';
import { OverrideHost } from './components/Override';
import { ModeProvider, ToastProvider, Skeleton, EmptyState } from './components/ui';
import { Layout } from './components/Layout';
import { NoTeam } from './components/NoTeam';
import { useOrgSettings } from './rules';
import { setStageDays, type StageDays } from './stageDays';
import { useMe, useTeam, homeFor } from './lib';
import { ApiError } from './api';
import logo from './logo.svg';
import { BASE } from './backend';
import { SignIn } from './screens/SignIn';
import { CustomersScreen } from './screens/Customers';
import { ConsultantHome, ManagerHome, QueueHome } from './screens/Homes';
import { FlowScreen } from './screens/Flow';
import { SheetScreen } from './screens/Sheet';
import { RecordPage } from './screens/RecordPage';
import { SearchScreen } from './screens/Search';
import { AdminScreen, StaffSettings } from './screens/Admin';
import { editsAll } from '../shared/perms';
import { MobileAppScreen } from './screens/MobileApp';
import { StudentsScreen } from './screens/Students';
import { OverviewScreen } from './screens/Overview';
import { CalendarScreen } from './screens/Calendar';
import { HelpScreen } from './screens/Help';
import { tourCtx } from './components/Tour';
import { FinanceScreen } from './screens/Finance';
import { ClockScreen } from './screens/Clock';
import { KtScreen } from './screens/Kt';
import { TrainingScreen, TrainingCurriculumPage } from './screens/Training';
import { TrainingHome } from './screens/TrainingHome';
import { TrainingClassesPage } from './screens/TrainingClasses';
import { TrainingStudentsHub } from './screens/TrainingStudentsHub';
import { TrainingDealsScreen } from './screens/TrainingDeals';
import { TrainingSheetScreen } from './screens/TrainingSheet';
import { trainingPerms } from './screens/trainingHelpers';
import { TasksScreen } from './screens/Tasks';
import { FilesScreen } from './screens/Files';
import { MessagesScreen, OldChatLink } from './screens/Messages';
import { UniversitiesScreen } from './screens/Universities';
import { SchoolScreen, SchoolsScreen } from './screens/SchoolInfo';
import { seesUni } from './uni';
import { DocumentsHome } from './screens/Documents';
import { ShippingScreen } from './screens/Shipping';
import { ArrivalsScreen } from './screens/Arrivals';
import { seesArrivals, seesPapers } from './journey';
import { initErrorReporting } from './errorReporting';
import './styles.css';

initErrorReporting();

const client = new QueryClient({
  defaultOptions: {
    queries: { refetchOnWindowFocus: true, // 4xx and 501 ("not built yet") won't change on a retry: show them at once
    retry: (n, e) => !(e instanceof ApiError && (e.status < 500 || e.status === 501)) && n < 2 },
  },
});

function Gate() {
  const { t } = useT();
  const me = useMe();
  if (me.isLoading) return <div className="center"><div style={{ width: 320 }}><Skeleton lines={3} /></div></div>;
  const e = me.error as ApiError | null;
  const signedOut = e?.status === 401 || e?.code === 'not_staff';
  // A failed re-check of someone already signed in (a deploy, no network) keeps the page, and what they are typing.
  if (e && (signedOut || !me.data)) {
    if (signedOut) return <SignIn notStaff={e.code === 'not_staff'} />;
    return (
      <div className="center">
        <div className="signin-box">
          <img className="brand-mark brand-mark-lg" src={logo} alt="" />
          <h1>{t.appName}</h1>
          <p>{e.message}</p>
          {e.data?.email && <p className="muted small">{e.data.email}</p>}
        </div>
      </div>
    );
  }
  return <><App me={me.data!} /><OverrideHost /></>;
}

export function App({ me }: { me: NonNullable<ReturnType<typeof useMe>['data']> }) {
  const { t } = useT();
  // Days per stage are asked for all over (stageDays.ts), so they are here before the first screen
  const rules = useOrgSettings();
  setStageDays(rules.data?.items.find((s) => s.key === 'times.stage_days')?.value as StageDays | undefined);
  const [team, setTeam] = useTeam(me);
  const home = homeFor(me, team);
  const isAdmin = me.actual.role === 'admin';
  // The general director (an admin who belongs to no team) starts on the all-teams overview
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const isTrainingWs = team?.id === 'surgalt';
  // What the team itself starts on. The director reaches it as «/team», whichever workspace they switch to.
  const teamHome = !team ? <NoTeam me={me} />
    : isTrainingWs ? <TrainingHome key={team.id} me={me} team={team} />
    : home === 'manager' ? <ManagerHome key={team.id} me={me} team={team} />
      : home === 'consultant' ? <ConsultantHome key={team.id} me={me} team={team} />
      : home === 'documents' ? <DocumentsHome key={team.id} me={me} team={team} />
        : home === 'intake' ? <CustomersScreen me={me} />
        : <QueueHome key={team.id} me={me} team={team} />;
  const homeEl = director ? <OverviewScreen me={me} setTeam={setTeam} /> : teamHome;
  if (rules.isLoading) return <div className="center"><div style={{ width: 320 }}><Skeleton lines={3} /></div></div>;
  return (
    <ActiveTeam.Provider value={team}>
    <Layout me={me} team={team} setTeam={setTeam}>
      <Routes>
        <Route path="/" element={homeEl} />
        {team && <Route path="/mine" element={isTrainingWs ? <TrainingHome key={team.id} me={me} team={team} /> : <ConsultantHome me={me} team={team} />} />}
        {team && <Route path="/students" element={isTrainingWs ? (trainingPerms(me).canViewAll ? <TrainingStudentsRedirect /> : <TrainingStudentsHub key={team.id} me={me} team={team} />) : <StudentsScreen key={team.id} me={me} team={team} />} />}
        {team && (home === 'manager' || director) && <Route path="/team" element={director && home === 'intake' ? <Navigate to="/customers" replace /> : teamHome} />}
        {isTrainingWs && <Route path="/attendance" element={<Navigate to="/classes" replace />} />}
        {isTrainingWs && <Route path="/classes" element={<TrainingClassesPage me={me} />} />}
        {isTrainingWs && <Route path="/curriculum" element={<TrainingCurriculumPage me={me} />} />}
        {!!me.customerSides.length && <Route path="/customers" element={<CustomersScreen me={me} />} />}
        {(isAdmin || me.persona.overview) && <Route path="/overview" element={<OverviewScreen me={me} setTeam={setTeam} />} />}
        {(team?.workspace === 'consultant' || director) && <Route path="/calendar" element={<CalendarScreen key={team?.id || 'all'} me={me} team={isTrainingWs ? team : (director ? undefined : team)} />} />}
        {seesUni(me) && <Route path="/universities" element={<UniversitiesScreen me={me} />} />}
        <Route path="/schools" element={<SchoolsScreen />} />
        <Route path="/schools/:id" element={<SchoolScreen me={me} />} />
        {seesPapers(me.persona) && <Route path="/shipping" element={<ShippingScreen />} />}
        {seesArrivals(me.persona) && <Route path="/arrivals" element={<ArrivalsScreen />} />}
        <Route path="/help" element={<HelpScreen ctx={tourCtx(me, team)} teamId={team?.id} role={me.persona.role} />} />
        {team && <Route path="/sheet" element={isTrainingWs ? <TrainingSheetScreen key={team.id} me={me} team={team} /> : <SheetScreen key={team.id} me={me} team={team} />} />}
        {team && <Route path="/flow/spa" element={isTrainingWs ? <TrainingStudentsHub key={team.id} me={me} showPhaseTabs /> : <FlowScreen key={`${team.id}:spa`} phase="spa" me={me} team={team} />} />}
        {team && <Route path="/flow/deal" element={isTrainingWs ? (trainingPerms(me).canViewAll ? <TrainingDealsScreen key={team.id} me={me} team={team} /> : <Navigate to="/classes" replace />) : <FlowScreen key={`${team.id}:deal`} phase="deal" me={me} team={team} />} />}
        <Route path="/r/:et/:id" element={<RecordPage me={me} />} />
        <Route path="/search" element={<SearchScreen />} />
        <Route path="/settings/*" element={isAdmin ? <AdminScreen me={me} /> : <StaffSettings manager={editsAll(me.persona)} />} />
        {isAdmin && <Route path="/admin/*" element={<OldSettings />} />}
        <Route path="/app/*" element={<MobileAppScreen me={me} />} />
        <Route path="/training/*" element={<TrainingScreen me={me} />} />
        <Route path="/finance/*" element={<FinanceScreen />} />
        <Route path="/hours/*" element={<ClockScreen />} />
        <Route path="/kt/*" element={<KtScreen />} />
        <Route path="/tasks" element={<TasksScreen key={team?.id || 'all'} me={me} team={team} />} />
        <Route path="/messages" element={<MessagesScreen me={me} />} />
        <Route path="/team-chat" element={<OldChatLink source="staff" />} />
        <Route path="/files/*" element={<FilesScreen me={me} />} />
        <Route path="*" element={<div className="page"><EmptyState title={t.notFound} /></div>} />
      </Routes>
    </Layout>
    </ActiveTeam.Provider>
  );
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={client}>
      <I18nProvider>
        <ModeProvider>
          <ToastProvider>
            <BrowserRouter basename={BASE || undefined}>
              <Gate />
            </BrowserRouter>
          </ToastProvider>
        </ModeProvider>
      </I18nProvider>
    </QueryClientProvider>
  </StrictMode>,
);

// Settings used to live at /admin/admin/…; keep staff bookmarks working.
function OldSettings() {
  const rest = useParams()['*'];
  return <Navigate replace to={`/settings${rest ? `/${rest}` : ''}${useLocation().search}`} />;
}

// Managers/admins navigate training students via /flow/deal and /flow/spa; preserve old /students bookmarks.
function TrainingStudentsRedirect() {
  const loc = useLocation();
  const params = new URLSearchParams(loc.search);
  if (params.get('view') === 'appointments') return <Navigate replace to="/flow/deal?stage=account" />;
  if (params.get('filter') === 'unplaced') return <Navigate replace to="/flow/deal?stage=account" />;
  if (params.get('filter') === 'noClass') return <Navigate replace to="/flow/deal?stage=placed" />;
  return <Navigate replace to={`/flow/spa${loc.search}`} />;
}

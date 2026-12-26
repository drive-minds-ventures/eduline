// The home page (Нүүр): one line on everyone's menu, and what it shows depends on the person. A consultant gets their day,
// a manager their team, the accountants, translators and the others their queue, the director the whole company.
import type { ReactNode } from 'react';
import { Navigate } from 'react-router';
import type { Team } from '../../shared/teams';
import { HomeViewContext, homePath, homeViews, useHomeView, type HomeView } from '../components/HomeTop';
import { homeFor, type Me } from '../lib';
import { CustomersScreen } from './Customers';
import { DocumentsHome } from './Documents';
import { ConsultantHome, ManagerHome, QueueHome } from './Homes';
import { OverviewScreen } from './Overview';
import { TrainingHome } from './TrainingHome';

function TeamHome({ me, team }: { me: Me; team: Team }) {
  const home = homeFor(me, team);
  if (team.id === 'surgalt') return <TrainingHome key={team.id} me={me} team={team} />;
  if (home === 'manager') return <ManagerHome key={team.id} me={me} team={team} />;
  if (home === 'consultant') return <ConsultantHome key={team.id} me={me} team={team} />;
  if (home === 'documents') return <DocumentsHome key={team.id} me={me} team={team} />;
  if (home === 'intake') return <CustomersScreen me={me} team={team} />;
  return <QueueHome key={team.id} me={me} team={team} />;
}

export function HomePage({ me, team, setTeam, none }: { me: Me; team?: Team; setTeam: (id: string) => void; none: ReactNode }) {
  const view = useHomeView(me, team);
  if (!view) return none;
  return (
    <HomeViewContext.Provider value={view}>
      {view === 'company' ? <OverviewScreen me={me} team={team} setTeam={setTeam} /> : view === 'mine' ? <ConsultantHome key={`${team!.id}:mine`} me={me} team={team!} /> : <TeamHome me={me} team={team!} />}
    </HomeViewContext.Provider>
  );
}

/** The addresses these pages had while each was a line of the menu (/team, /mine, /overview): saved links still work. */
export function OldHomeLink({ me, team, view }: { me: Me; team?: Team; view: HomeView }) {
  return <Navigate to={homePath(view, homeViews(me, team))} replace />;
}

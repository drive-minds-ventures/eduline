// What every home page starts with: the picture with the greeting, and, for the few who look at more than one thing (a
// manager's team and their own students, a director's company and one team), the switch between them.
import { createContext, useContext } from 'react';
import { useSearchParams } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { Team } from '../../shared/teams';
import { api } from '../api';
import { useT } from '../i18n';
import { homeFor, type Me, type Row } from '../lib';
import { useUX } from '../uxText';
import { HomeHero, WinsStrip } from './Cheer';
import { Segmented } from './ui';

export type HomeView = 'company' | 'team' | 'mine';

/** What this person's home page can show in this workspace; the first is what it opens on. Company figures are for the
 *  director and whoever was given them (persona.overview): a team's own people get their team, a consultant their day. */
export function homeViews(me: Me, team?: Team): HomeView[] {
  const home = homeFor(me, team);
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const company = me.persona.role === 'admin' || !!me.persona.overview;
  // The customer centre's page is a line of its own on a director's menu
  if (director) return team && home !== 'intake' ? ['company', 'team'] : ['company'];
  const views: HomeView[] = team ? ['team'] : [];
  if (home === 'manager' && team?.id !== 'surgalt') views.push('mine');
  if (company) views.push('company');
  return views;
}

/** The address of one view of the home page. The first needs no name. */
export const homePath = (view: HomeView, views: HomeView[]) => (views[0] === view ? '/' : `/?view=${view}`);

export function useHomeView(me: Me, team?: Team): HomeView | undefined {
  const asked = useSearchParams()[0].get('view') as HomeView | null;
  const views = homeViews(me, team);
  return asked && views.includes(asked) ? asked : views[0];
}

/** Which view is open: set by the home page only, so a screen can tell whether it is the home page. */
export const HomeViewContext = createContext<HomeView | undefined>(undefined);

function HomeSwitch({ me, team, view }: { me: Me; team?: Team; view: HomeView }) {
  const { t, lang } = useT();
  const ux = useUX();
  const setParams = useSearchParams()[1];
  const all = homeViews(me, team);
  // A manager without students of their own has nothing to switch to
  const own = useQuery({ queryKey: ['mywork', me.persona.bitrixUserId, me.persona.viewAs?.label], enabled: all.includes('mine'), queryFn: () => api.get<{ rows: Row[] }>('/api/mywork'), staleTime: 60_000 });
  const views = all.filter((v) => v !== 'mine' || view === 'mine' || !!own.data?.rows.length);
  if (views.length < 2) return null;
  const director = me.persona.role === 'admin' && !me.persona.teams.length;
  const label = (v: HomeView) => (v === 'company' ? ux.homeCompany : v === 'mine' ? t.myWork : director ? team?.name[lang] : homeFor(me, team) === 'manager' ? ux.homeTeam : t.myWork);
  return (
    <div className="home-switch">
      <Segmented value={view} onChange={(v) => setParams(v === all[0] ? {} : { view: v })} options={views.map((v) => ({ value: v, label: label(v) }))} />
    </div>
  );
}

/** Nothing outside the home page: the same screens also open from the menu (Харилцагч). */
export function HomeTop({ me, team }: { me: Me; team?: Team }) {
  const view = useContext(HomeViewContext);
  if (!view) return null;
  return (
    <>
      <HomeHero me={me} team={view === 'company' ? undefined : team} />
      <HomeSwitch me={me} team={team} view={view} />
      <WinsStrip me={me} team={view === 'company' ? undefined : team} />
    </>
  );
}

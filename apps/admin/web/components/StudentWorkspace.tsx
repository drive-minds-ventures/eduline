import { createContext } from 'react';
import type { Team } from '../../shared/teams';
import { AppPanel } from './AppPanel';

export const ActiveTeam = createContext<Team | undefined>(undefined);

export function StudentWorkspace({ et, id, expanded }: { et: number; id: number; expanded: boolean }) {
  return <section className="student-workspace">
    <AppPanel et={et} id={id} inline paused={!expanded} />
  </section>;
}

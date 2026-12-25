// The dates a team shares (backend modules/calendar/teamdates.go): how one reads, and where it sits on the grid.
import { useQuery } from '@tanstack/react-query';
import type { TeamDate } from '@eduline/api';
import type { DateKind } from '../shared/dates';
import { api, qs } from './api';
import type { TeamDatesText } from './teamDatesText';

export const TEAM_DATE_KINDS: TeamDate['kind'][] = ['interview', 'exam', 'result', 'tuition', 'other'];
export const TEAM_DATES = '/api/app/calendar/team-dates';
export const TEAM_DATE_COLOR = '#be185d';
/** The calendar's kind button a team date answers to; other = only under "All". */
export const CAL_KIND: Record<TeamDate['kind'], DateKind | null> = { interview: 'interview', exam: 'class', result: 'documents', tuition: 'payment', other: null };

export const toTime = (min: number | null | undefined) => (min === null || min === undefined ? '' : `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`);
/** "" = all day, which the API takes as -1. */
export const toMinutes = (s: string) => { if (!s) return -1; const [h, m] = s.split(':').map(Number); return h * 60 + (m || 0); };
/** Times are on the team's own clock; neither office has daylight saving. */
export const dateStart = (x: TeamDate) => (x.atMin === null ? x.day : `${x.day}T${toTime(x.atMin)}:00${x.team === 'd2kr' ? '+09:00' : '+08:00'}`);

export const dateTitle = (x: TeamDate, w: TeamDatesText) =>
  `${w.kinds[x.kind]}: ${[x.hidden ? w.colleague : x.student, x.school, x.title].filter(Boolean).join(' · ')}`;

export const useTeamDateList = (from?: string, to?: string) => useQuery({
  queryKey: ['team-dates', from, to], enabled: !!from && !!to,
  queryFn: () => api.get<{ items: TeamDate[]; teams: string[] }>(`${TEAM_DATES}?${qs({ from, to })}`),
});
export const useStudentDates = (entityTypeId: number, itemId: number) => useQuery({
  queryKey: ['team-dates', 'student', entityTypeId, itemId],
  queryFn: () => api.get<{ items: TeamDate[]; teams: string[] }>(`${TEAM_DATES}?${qs({ entityTypeId, itemId })}`),
});

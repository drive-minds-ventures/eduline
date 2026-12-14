// The staff list (Тохиргоо → Ажилтнууд), shared by the Staff screen and the sidebar's count of people with no team.
import { useQuery } from '@tanstack/react-query';
import { api } from './api';
import type { Role } from '../shared/teams';

/** What the person may do in the API (viewers only read). Dashboard writes need consultant or editor. */
export type AppRole = 'admin' | 'consultant' | 'editor' | 'viewer';
export const APP_ROLES: AppRole[] = ['viewer', 'consultant', 'editor', 'admin'];

/** A staff member in the shape the screen uses. `id` is empty for a person who isn't saved yet. */
export interface StaffRow {
  id: string; email: string; name: string; teams: string; role: Role; bitrix_user_id: number | null;
  active: number; lang: string | null; appRole?: AppRole;
}

interface GoMember {
  id: string; email: string; name: string; role: AppRole; dashboardRole: Role; teams: string[];
  bitrixUserId: number | null; lang: string | null; active: boolean;
}

/** The staff list: the Go API's staff members (GET /admin/v1/staff, admins only). */
export async function loadStaff(): Promise<{ staff: StaffRow[] }> {
  const r = await api.get<{ staff: GoMember[] }>('/api/admin/staff');
  return {
    staff: r.staff.map((m) => ({
      id: m.id, email: m.email, name: m.name, teams: m.teams.join(','), role: m.dashboardRole, bitrix_user_id: m.bitrixUserId,
      active: m.active ? 1 : 0, lang: m.lang, appRole: m.role,
    })),
  };
}

/**
 * Someone who can sign in but sees nothing: active, in no team, and not an admin. An admin in no team is the
 * general director, who sees every team (crm/reads.go me, and the app's director view). Everyone else gets their
 * students, queues and pages only through a team, so a person who signed in with Bitrix24 for the first time
 * (added with no team, authn/staffweb.go addBitrixStaff) lands on an empty page until an admin picks one.
 */
export const needsTeam = (s: StaffRow) =>
  !!s.active && !s.teams.split(',').some(Boolean) && s.role !== 'admin' && s.appRole !== 'admin';

export const useStaff = (enabled = true) => useQuery({ queryKey: ['staff'], queryFn: loadStaff, enabled, staleTime: 60_000 });

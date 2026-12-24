// The staff guide (guide/*.md, Mongolian, one part per team), shown under Тусламж: the general part first, then the
// person's own team. The files are the guide's only copy; docs/staff-guide/README.md points here.
import type { Role } from '../shared/teams';

const files = import.meta.glob('./guide/*.md', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

/** Each part's markdown by its name (the file name without .md); README is the general part. */
export const GUIDE: Record<string, string> = Object.fromEntries(
  Object.entries(files).map(([path, md]) => [path.replace(/^.*\//, '').replace(/\.md$/, ''), md]),
);

export const GENERAL = 'README';

/** Each team's part (shared/teams.ts ids). */
export const TEAM_GUIDE: Record<string, string> = {
  cc: 'customer-center', d2mn: 'consultants', d2kr: 'consultants', d4mn: 'consultants', surgalt: 'surgalt',
  acc_mn: 'accounting', acc_kr: 'accounting', docs: 'documents', fr: 'foreign-relations', deposit: 'collateral',
  mgmt: 'managers', kt: 'kt',
};

/** A part's title: its first heading (the general part's is the whole guide's). */
export function guideTitle(name: string): string {
  if (name === GENERAL) return 'Бүх хүнд';
  const m = /^#\s+(.+)$/m.exec(GUIDE[name] ?? '');
  return m ? m[1].trim() : name;
}

/** What a person reads first: the general part, their team's, and the managers' part for a manager or admin. */
export function guidePartsFor(teamId: string | undefined, role: Role | string | undefined): string[] {
  const parts = [GENERAL];
  const team = teamId ? TEAM_GUIDE[teamId] : undefined;
  if (team && GUIDE[team]) parts.push(team);
  if ((role === 'manager' || role === 'admin') && !parts.includes('managers') && GUIDE.managers) parts.push('managers');
  return parts;
}

/** A link inside the guide to another part ("consultants.md"), as that part's name; null for any other link. */
export function guideLink(href: string | undefined): string | null {
  const m = /^(?:\.\/)?([a-z0-9-]+|README)\.md(?:#.*)?$/i.exec(href ?? '');
  return m && GUIDE[m[1]] ? m[1] : null;
}

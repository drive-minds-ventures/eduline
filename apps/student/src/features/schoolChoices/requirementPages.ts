import type { SchoolChoice } from '@eduline/api';

// A previous step-2 programme must not resurrect a removed or declined school.
export function requirementPages(choices: Pick<SchoolChoice, 'pageId' | 'status' | 'rank'>[]) {
  const active = choices.filter((c) => c.status !== 'declined' && c.pageId);
  return [...new Set(active.sort((a, b) => a.rank - b.rank).map((c) => c.pageId!))];
}

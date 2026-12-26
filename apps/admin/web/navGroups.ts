// How the menu splits into the two modes of work, and what stays in sight when one of them is folded.
import type { PageItem } from './pages';

export type WorkMode = 'students' | 'eduline';
export const MODES: WorkMode[] = ['students', 'eduline'];

export const isAt = (path: string, p: Pick<PageItem, 'to' | 'end'>) => path === p.to || (!p.end && path.startsWith(`${p.to}/`));

/** Never folded away: the page you are on, before and after the contract, and the spreadsheet. */
export const alwaysShown = (p: PageItem, path: string) => !!p.phase || !!p.strong || isAt(path, p);

export interface NavGroup {
  mode: WorkMode;
  main: PageItem[];
  /** Pages opened now and then, under one «More» line */
  more: PageItem[];
  current: boolean;
  /** Everything that waits in the group */
  count: number;
  /** What waits on the lines out of sight while the group is folded */
  hiddenCount: number;
}

/** foldExtra: a consultant's simple view puts the rarely used pages under «More» (one alone stays where it is). */
export function navGroups(pages: PageItem[], path: string, foldExtra: boolean): NavGroup[] {
  const sum = (list: PageItem[]) => list.reduce((n, p) => n + (p.count || 0), 0);
  return MODES.map((mode) => {
    const all = pages.filter((p) => p.group === mode);
    const extra = foldExtra ? all.filter((p) => p.extra) : [];
    const more = extra.length > 1 ? extra : [];
    return {
      mode, more, main: all.filter((p) => !more.includes(p)),
      current: all.some((p) => isAt(path, p)),
      count: sum(all),
      hiddenCount: sum(all.filter((p) => !alwaysShown(p, path))),
    };
  }).filter((g) => g.main.length + g.more.length > 0);
}

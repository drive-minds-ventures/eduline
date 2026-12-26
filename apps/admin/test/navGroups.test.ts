import { describe, expect, it } from 'vitest';
import { Table2 } from 'lucide-react';
import { alwaysShown, isAt, navGroups } from '../web/navGroups';
import { navDicts } from '../web/navText';
import type { PageItem } from '../web/pages';

const page = (id: string, group: PageItem['group'], more: Partial<PageItem> = {}): PageItem => ({ id, to: `/${id}`, label: id, icon: Table2, group, ...more });
const pages = [
  page('home', 'home', { to: '/', end: true }),
  page('sheet', 'students', { strong: true }),
  page('students', 'students'),
  page('deal', 'students', { to: '/flow/deal', phase: 'deal', count: 1 }),
  page('spa', 'students', { to: '/flow/spa', phase: 'spa' }),
  page('kt', 'students', { count: 4 }),
  page('shipping', 'students', { extra: true, count: 2 }),
  page('universities', 'students', { extra: true }),
  page('tasks', 'eduline', { count: 3 }),
  page('finance', 'eduline', { extra: true }),
  page('help', 'help'),
];
const ids = (l: PageItem[]) => l.map((p) => p.id);

describe('the menu in two modes of work', () => {
  it('puts each page in its group once, students first', () => {
    const g = navGroups(pages, '/', false);
    expect(g.map((x) => x.mode)).toEqual(['students', 'eduline']);
    expect(ids(g[0].main)).toEqual(['sheet', 'students', 'deal', 'spa', 'kt', 'shipping', 'universities']);
    expect(ids(g[1].main)).toEqual(['tasks', 'finance']);
    expect(g.some((x) => x.current)).toBe(false);
  });

  it('puts rarely used pages under «More», but not a single one alone', () => {
    const g = navGroups(pages, '/', true);
    expect(ids(g[0].more)).toEqual(['shipping', 'universities']);
    expect(g[1].more).toEqual([]);
    expect(ids(g[1].main)).toEqual(['tasks', 'finance']);
  });

  it('keeps both contract phases, the spreadsheet and the open page in sight when folded, and counts the rest', () => {
    expect(ids(pages.filter((p) => p.group === 'students' && alwaysShown(p, '/kt/chat')))).toEqual(['sheet', 'deal', 'spa', 'kt']);
    expect(navGroups(pages, '/', true)[0]).toMatchObject({ count: 7, hiddenCount: 6 });
    expect(navGroups(pages, '/kt/chat', true)[0]).toMatchObject({ current: true, hiddenCount: 2 });
  });

  it('knows the page you are on', () => {
    expect(isAt('/tasks/1', { to: '/tasks' })).toBe(true);
    expect(isAt('/tasksx', { to: '/tasks' })).toBe(false);
    expect(isAt('/tasks', { to: '/', end: true })).toBe(false);
  });

  it('leaves out a group with no pages', () => {
    expect(navGroups([page('tasks', 'eduline')], '/', false).map((x) => x.mode)).toEqual(['eduline']);
  });

  it('has different words for the two groups in every language', () => {
    for (const d of Object.values(navDicts)) expect(d.students).not.toBe(d.eduline);
  });
});

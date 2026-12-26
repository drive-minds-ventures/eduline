import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SearchResults } from '@eduline/api';
import type { Me } from '../web/lib';
import { addRecent, grouped, readRecent, recentHits, serverHits, suggestions, type Found } from '../web/search';
import { alike, fieldsOf, guideEntries, type CatalogItem } from '../web/searchCatalog';
import { parse, score } from '../web/searchMatch';
import { SAME, SEARCH_TEXT } from '../web/searchText';

const hit = (id: string, group: Found['group'], s: number, title = id): Found => ({ id, group, title, go: { to: `/${id}` }, score: s });
const me = (email: string, as?: string) => ({ actual: { email }, persona: { viewAs: as ? { label: as } : undefined } }) as unknown as Me;

describe('other names of the same thing', () => {
  it.each([['refund', 'Буцаалт'], ['환불', 'Буцаалтын хувь'], ['payroll', 'Цалин'], ['급여', 'Цалин'], ['цалин', 'Payroll'], ['visa', 'Виз мэдүүлэх'], ['interview', 'Ярилцлага']])('%s finds %s', (q, title) =>
    expect(score(parse(q), ...fieldsOf(title))).toBeGreaterThanOrEqual(0.8));
  it('does not tie unlike things together', () => { expect(alike('Сарнай')).toBe(''); expect(score(parse('refund'), ...fieldsOf('Цалин'))).toBe(0); });
  it('has no empty word', () => expect(SAME.flat().every((x) => x.trim())).toBe(true));
});

describe('the groups', () => {
  it('puts students above a page that fits a little better, and guesses out beside a sure hit', () => {
    const g = grouped([hit('p', 'pages', 1), hit('s', 'students', 0.88), hit('weak', 'files', 0.5)], 5, () => false);
    expect(g.map((x) => x.id)).toEqual(['students', 'pages']);
  });
  it('puts a sure page above a student who is only a guess', () => expect(grouped([hit('s', 'students', 0.7), hit('p', 'pages', 1)], 5, () => false)[0].id).toBe('pages'));
  it('cuts long groups and says so', () => {
    const [g] = grouped([1, 2, 3].map((n) => hit(`p${n}`, 'pages', 1)), 2, () => false);
    expect([g.items.length, g.more]).toEqual([2, true]);
  });
  it('shows no guesses before the server has answered', () => {
    expect(grouped([hit('p', 'pages', 0.5)], 5, () => false, true)).toEqual([]);
    expect(grouped([hit('p', 'pages', 0.5)], 5, () => false)).toHaveLength(1);
  });
});

describe('what the server found', () => {
  const none = { items: [], more: false };
  const res = { students: none, academy: none, tasks: none, files: none, failed: [], accounts: { more: false, items: [{ id: 'a', name: 'Bat', phone: null, email: 'b@example.com', contactId: null, score: 1 }] } } as SearchResults;
  const open = (...pages: string[]) => serverHits(res, SEARCH_TEXT.mn, 'mn', (p) => pages.includes(p)).map((x) => x.go);
  it('opens an app account where the person can, and leaves it out where they can’t', () => {
    expect(open('app', 'kt')).toEqual([{ to: '/app/users?q=b%40example.com' }]);
    expect(open('kt')).toEqual([{ to: '/kt/queue?q=Bat' }]);
    expect(open()).toEqual([]);
  });
});

describe('opened recently', () => {
  beforeEach(() => {
    const kept = new Map<string, string>();
    vi.stubGlobal('sessionStorage', { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => kept.set(k, v) });
  });
  it('is one person’s, and not theirs while viewing as another', () => {
    addRecent(me('a'), hit('student:1', 'students', 1));
    expect(readRecent(me('a'))).toHaveLength(1);
    expect(readRecent(me('b'))).toEqual([]);
    expect(readRecent(me('a', 'consultant'))).toEqual([]);
  });
  it('forgets pages the person no longer has', () => {
    addRecent(me('a'), hit('page:kt', 'pages', 1)); addRecent(me('a'), hit('page:files', 'pages', 1));
    const catalog = [{ ...hit('page:files', 'pages', 1), fields: [] }] as CatalogItem[];
    expect(recentHits(me('a'), catalog).map((x) => x.id)).toEqual(['page:files']);
  });
  it('suggests what can be started, then where something waits', () => {
    const c = [hit('page:files', 'pages', 1), hit('page:tasks', 'pages', 1), hit('new-task', 'actions', 1)] as unknown as CatalogItem[];
    expect(suggestions(c, new Set(['page:tasks']), new Set()).map((x) => x.id)).toEqual(['new-task', 'page:tasks', 'page:files']);
  });
});

it('the guide has points to jump to', () => {
  const all = guideEntries('consultants');
  expect(all.length).toBeGreaterThan(10);
  expect(all.every((x) => x.title && !/[*`]/.test(x.title))).toBe(true);
});

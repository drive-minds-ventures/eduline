import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { fullPages } from '../web/rules/teamPages';
import { TEAM_PAGES_WORDS } from '../web/teamPagesText';

describe('which team sees which page', () => {
  it('keeps what was saved and fills the rest from the default', () => {
    const fallback = { kt: { kt: 'all', acc_mn: '' }, files: { cc: 'all' } } as const;
    expect(fullPages({ kt: { acc_mn: 'managers' } } as never, fallback as never))
      .toEqual({ kt: { kt: 'all', acc_mn: 'managers' }, files: { cc: 'all' } });
  });

  it('has words for every page the server knows, in every language', () => {
    const go = readFileSync(new URL('../../../backend/internal/modules/crm/team_pages.go', import.meta.url), 'utf8');
    const order = /pageOrder = \[\]string\{(.*)\}/.exec(go)![1].split(', ').map((x) => (x.startsWith('"') ? x.slice(1, -1) : x.replace('page', '').toLowerCase()));
    for (const w of Object.values(TEAM_PAGES_WORDS)) expect(Object.keys(w.pages)).toEqual(order);
  });
});

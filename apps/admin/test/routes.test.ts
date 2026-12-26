import { createElement as h, type ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import type { Me } from '../web/lib';
import { I18nProvider } from '../web/i18n';
import { ModeProvider, ToastProvider } from '../web/components/ui';
import { FinanceScreen } from '../web/screens/Finance';
import { KtScreen } from '../web/screens/Kt';

// Static rendering never runs effects, so a redirect is written out as what it would do.
vi.mock('react-router', async (real) => {
  const rr = await real<typeof import('react-router')>();
  return { ...rr, Navigate: ({ to }: { to: string }) => h('i', { 'data-to': to }) };
});
vi.mock('react-dom/client', () => ({ createRoot: () => ({ render: () => {} }) }));
vi.mock('@sentry/react', () => ({ init: () => {} }));

const { Route, Routes, StaticRouter } = await import('react-router');
const me = {
  persona: { email: 'a@b.mn', name: 'Бат', teams: ['d2mn'], role: 'staff', bitrixUserId: 10 },
  actual: { email: 'a@b.mn', name: 'Бат', role: 'staff', appRole: 'consultant', isOwner: false, lang: 'mn' },
  bitrix: { connected: true, userId: 10, oauthReady: true },
  teams: [{ id: 'd2mn', name: { mn: 'D2', en: 'D2', ko: 'D2' }, kind: 'consultant' }],
  customerSides: [],
  config: { portalUrl: '', writeMode: 'on', demo: true, access: true },
} as unknown as Me;

function page(path: string, el: ReactElement, data: [unknown[], unknown][] = []) {
  const qc = new QueryClient();
  for (const [k, v] of data) qc.setQueryData(k, v);
  return renderToStaticMarkup(h(QueryClientProvider, { client: qc }, h(I18nProvider, null, h(ModeProvider, null, h(ToastProvider, null,
    h(StaticRouter, { location: path }, el))))));
}

describe('the two phase pages', () => {
  let App: (p: { me: Me }) => ReactElement;
  beforeAll(async () => {
    vi.stubGlobal('window', { innerWidth: 1280, innerHeight: 800 });
    vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {} });
    vi.stubGlobal('document', { getElementById: () => ({}), querySelectorAll: () => [], documentElement: {} });
    App = (await import('../web/main')).App as typeof App;
  }, 60_000); // it loads the whole dashboard, which takes a while on a busy machine
  const title = (path: string) => /<h1[^>]*>(.*?)<\/h1>/.exec(page(path, h(App, { me }), [[['org-settings'], { groups: [], items: [] }]]))?.[1];

  it('never shows one phase under the other: before the contract and after it are different pages', () => {
    const deal = title('/flow/deal'), spa = title('/flow/spa');
    expect(deal).toContain('Зөвлөгөө, гэрээ');
    expect(spa).toContain('Элсэлт, дагалт');
    expect(spa).not.toBe(deal);
  });
});

describe('an address that no tab has', () => {
  const to = (html: string) => /data-to="([^"]*)"/.exec(html)?.[1];
  const fin = { access: { admin: true, accountant: [], teams: [] }, branches: [], approversSet: true, canRequestBudget: true, budgetCategories: [] };
  const kt = { access: {}, can: { bills: true, workspace: true }, newRequests: 0, unreadChats: 0 };
  it('goes to a full address, not one added to the end of the wrong one', () => {
    const at = (path: string, base: string, el: ReactElement, data: [unknown[], unknown][]) =>
      to(page(path, h(Routes, null, h(Route, { path: `${base}/*`, element: el })), data));
    for (const p of ['/finance', '/finance/zzz', '/finance/reports']) expect(at(p, '/finance', h(FinanceScreen), [[['fin', 'me'], fin]])).toBe('/finance/todo');
    for (const p of ['/kt', '/kt/zzz']) expect(at(p, '/kt', h(KtScreen), [[['kt', 'me'], kt]])).toMatch(/^\/kt\/\w+$/);
  });
});

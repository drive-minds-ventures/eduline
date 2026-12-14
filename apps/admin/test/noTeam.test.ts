import { describe, expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nProvider } from '../web/i18n';
import { NoTeam } from '../web/components/NoTeam';
import type { Me } from '../web/lib';

const me = (o: { teams?: Me['teams']; viewAs?: boolean; email?: string } = {}): Me => ({
  persona: { email: 'u@example.com', name: 'Ундрах', teams: [], role: 'staff', bitrixUserId: 31, ...(o.viewAs ? { viewAs: { label: 'D2 Солонгос' } } : {}) },
  actual: { email: o.email ?? 'u@example.com', name: 'Ундрах', role: 'staff', isOwner: false, lang: null },
  bitrix: { connected: true, userId: 31, oauthReady: true },
  teams: o.teams ?? [],
  config: { portalUrl: '', writeMode: 'user-preferred', demo: false, access: true },
});

const html = (m: Me) => renderToStaticMarkup(
  createElement(QueryClientProvider, { client: new QueryClient() }, createElement(I18nProvider, null, createElement(NoTeam, { me: m }))));

// What someone the dashboard has no team for sees on their home page, instead of "Одоогоор юу ч алга."
describe('NoTeam', () => {
  it('tells a person with no team to ask an admin, with the e-mail to give', () => {
    const h = html(me());
    expect(h).toContain('Танд баг хараахан оноогоогүй байна');
    expect(h).toContain('Тохиргоо → Ажилтнууд');
    expect(h).toContain('<b>u@example.com</b>');
    expect(h).toContain('Дахин шалгах');
  });
  it('falls back to the name when the person has no e-mail', () => expect(html(me({ email: '' }))).toContain('<b>Ундрах</b>'));
  it('tells an admin viewing as someone with no team to pick one', () => {
    const h = html(me({ viewAs: true }));
    expect(h).toContain('Энэ харагдацад баг сонгоогүй байна');
    expect(h).not.toContain('Дахин шалгах');
  });
  it('asks for a reload when the API names a team this page does not know', () => {
    const h = html(me({ teams: [{ id: 'new_team', name: { mn: 'Шинэ', en: 'New', ko: '새' }, kind: 'consultant' }] }));
    expect(h).toContain('Хуудсаа дахин ачаална уу');
  });
});

import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { expect, it } from 'vitest';
import { I18nProvider } from '../web/i18n';
import { BothSides, type UnsentChange } from '../web/components/Unsent';

it('the conflict notice shows option names, not their ids', () => {
  const qc = new QueryClient();
  qc.setQueryData(['portal'], { pipelines: [], fields: { 2: { UF_CRM_X: { label: 'Хөтөлбөр', type: 'enumeration', items: [{ id: '1247', value: 'Бакалавр' }, { id: '1249', value: 'Магистр' }] } } } });
  const c = {
    id: 1, entityTypeId: 2, itemId: 5, title: '', status: 'refused', error: '', at: '', by: '', comment: '',
    changes: [{ code: 'UF_CRM_X', label: 'UF_CRM_X', before: '1245', after: '1249' }], theirs: { UF_CRM_X: 1247 },
  } as UnsentChange;
  const html = renderToStaticMarkup(createElement(QueryClientProvider, { client: qc },
    createElement(I18nProvider, null, createElement(BothSides, { c, there: 'There', yours: 'Yours' }))));
  expect(html).toContain('Хөтөлбөр');
  expect(html).toMatch(/There.*Бакалавр.*Yours.*Магистр/);
  expect(html).not.toMatch(/124[79]|UF_CRM/);
});

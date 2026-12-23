import { expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { I18nProvider } from '../web/i18n';
import { QPayTab } from '../web/screens/QPayTab';

function render(readOnly: boolean) {
  const client = new QueryClient();
  const base = { createdAt: '2026-12-21T05:00:00Z', amount: 385000, description: 'Fee' };
  client.setQueryData(['fin', 'qpay'], {
    mode: 'mock',
    invoices: [
      { ...base, id: '1', reference: 'MNT-001', currency: 'MNT', ledgerId: 91, paidAt: base.createdAt, paymentId: 'mock-1' },
      { ...base, id: '4', reference: 'QR-004', currency: 'MNT' },
      { ...base, id: '2', reference: 'KR-002', currency: 'KRW', transfer: { bank: 'Demo', account: 'FAKE' } },
    ],
    proofs: [{ ...base, id: '3', purpose: 'dorm', status: 'pending' }],
  });
  return renderToStaticMarkup(createElement(QueryClientProvider, {client},
    createElement(I18nProvider, null, createElement(QPayTab, {access: { readOnly, admin: false, accountant: ['kr','mn'] }}))));
}

it('shows the cash entry, both invoices and the statement control to accounting', () => {
  const html = render(false);
  expect(html.match(/name="transaction"/g)).toHaveLength(2);
  for (const text of ['MNT-001', 'KR-002', '#91', 'mock-1', 'Excel', 'name="transaction"']) expect(html).toContain(text);
});

it('hides statement entry and receipt decisions in read-only mode', () => {
  const html = render(true);
  expect(html).toContain('KR-002');
  expect(html).not.toContain('name="transaction"');
  expect(html).not.toContain('btn-primary');
});

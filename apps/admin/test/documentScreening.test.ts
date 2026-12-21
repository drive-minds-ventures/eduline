import { createElement } from "react";
import { renderToStaticMarkup } from 'react-dom/server';
import { expect, test } from 'vitest';
import type { StaffDocument } from '@eduline/api';
import { DocumentScreening } from '../web/components/DocumentScreening';

const file: StaffDocument = {
  id: 'test', filename: 'passport.pdf', requirement: 'app:passport', label: 'Passport',
  contentType: 'application/pdf', sizeBytes: null, uploadedAt: null, expiresOn: '2026-05-01',
};

test('shows expiry and review request only when flagged', () => {
  const render = (ocrReason?: string) => renderToStaticMarkup(
    createElement(DocumentScreening, { lang: "mn", file: { ...file, ocrReason } }),
  );
  expect(render('expired')).toContain('Гараар шалгана уу');
  expect(render('expired')).toContain('2026-05-01');
  expect(render('date_ok')).not.toContain('Гараар шалгана уу');
  expect(render('unknown')).toContain('Тусгай шаардлагыг');
  expect(render()).toBe('');
});

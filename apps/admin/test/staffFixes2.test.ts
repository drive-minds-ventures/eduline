// The second round of dashboard fixes: lists that aren't whole, error texts, the calendar's title, post templates and
// pasted hours.
import { createElement as h } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import FullCalendar from '@fullcalendar/react';
import breezyTheme from '@fullcalendar/react/themes/breezy';
import dayGrid from '@fullcalendar/react/daygrid';
import timeGrid from '@fullcalendar/react/timegrid';
import { describe, expect, it } from 'vitest';
import { ApiError } from '../web/api';
import { ErrorBox, errorKind, ListNote, type ListState } from '../web/components/ui';
import { pastedNumber } from '../web/finance';
import { I18nProvider } from '../web/i18n';
import { mnTitle } from '../web/screens/CalendarGrid';
import { blanksIn, postBlocks, postTemplates } from '../web/screens/postTemplates';

const html = (el: Parameters<typeof renderToStaticMarkup>[0]) => renderToStaticMarkup(h(I18nProvider, null, el));

describe('lists that are not whole', () => {
  const note = (...lists: (ListState | undefined)[]) => html(h(ListNote, { lists }));
  it('says so once, and nothing over a whole list', () => {
    expect(note(undefined, { truncated: false })).toBe('');
    expect(note({ truncated: true }, { truncated: true }).match(/эхний 1000/g)).toHaveLength(1);
    expect(note({ partial: true })).toContain('дутуу');
  });
});

describe('errors', () => {
  it('blames Bitrix24 only when it is the cause', () => {
    const bitrix = new ApiError(502, 'bitrix_unavailable', 'timeout');
    const ours = new ApiError(500, 'internal', '');
    expect(errorKind(bitrix)).toBe('bitrix');
    expect(errorKind(ours)).toBe('other');
    expect(errorKind(new ApiError(409, 'bitrix_item_taken', ''))).toBe('other');
    expect(html(h(ErrorBox, { error: bitrix }))).toContain('Bitrix24');
    expect(html(h(ErrorBox, { error: ours }))).toContain('Алдаа гарлаа');
    expect(html(h(ErrorBox, { error: ours }))).not.toContain('Bitrix24');
  });
});

describe('the calendar title in Mongolian', () => {
  const title = (initialView: string, initialDate: string) => renderToStaticMarkup(h(FullCalendar, {
    plugins: [breezyTheme, dayGrid, timeGrid], initialView, initialDate, firstDay: 1, timeZone: 'Asia/Ulaanbaatar', locale: 'en-gb', headerToolbar: { start: 'title' },
    titleFormat: (x: any) => mnTitle(x.start, x.end || x.start, initialView === 'dayGridMonth'),
  }));
  it('names the month, or the days with the last one included', () => {
    expect(title('dayGridMonth', '2026-12-24')).toContain('2026 оны 12-р сар<');
    expect(title('timeGridWeek', '2026-12-24')).toContain('2026 оны 12-р сарын 21–27<');
    expect(title('timeGridWeek', '2026-12-01')).toContain('2026 оны 11-р сарын 30 – 12-р сарын 6<');
    expect(title('timeGridWeek', '2027-01-01')).toContain('2026 оны 12-р сарын 28 – 2027 оны 1-р сарын 3<');
  });
});

describe('post templates', () => {
  it('state no facts: every one is a blank, and blanks are found', () => {
    for (const lang of ['mn', 'en']) {
      for (const x of postTemplates(lang)) {
        expect(`${x.title}\n${x.summary}\n${x.body}`.replace(/^\d+\. /gm, ''), x.id).not.toMatch(/\d/);
        expect(blanksIn(x).length, x.id).toBeGreaterThan(1);
      }
      for (const b of postBlocks(lang)) expect((b.md || '').replace(/^\d+\. /gm, ''), b.id).not.toMatch(/\d/);
    }
  });
  it('a filled-in post has none; links and the writer\'s own brackets are fine', () => {
    const post = { title: 'Бүртгэл', summary: '', body: 'Цаг: 14:00 [эндээс](https://eduline.mn) [1] [огноо](https://eduline.mn)' };
    expect(blanksIn(post)).toEqual([]);
    expect(blanksIn({ ...post, summary: '[огноо]', body: '[огноо] ба [цаг]' })).toEqual(['[огноо]', '[цаг]']);
  });
});

describe('hours pasted from Excel', () => {
  it.each([
    ['8,5', 8.5], ['8.5', 8.5], ['168', 168], ['0,25', 0.25], ['12,50', 12.5], [' 8,5 цаг ', 8.5], ['1,234', 1234], ['1 234,5', 1234.5],
    ['1,234.5', 1234.5], ['1.234,5', 1234.5], ['1,234,567', 1234567], ['0,125', 0.125], ['8,', 8], ['', 0], ['-', 0], [undefined, 0],
  ])('%s is %s', (cell, want) => expect(pastedNumber(cell)).toBe(want));
});

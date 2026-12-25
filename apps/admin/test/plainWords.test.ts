import { describe, expect, it } from 'vitest';
import { nextStage, pipelineOf, type Portal } from '../shared/portal';
import { pickable } from '../shared/fieldmeta';
import { nice } from '../shared/text';
import { mnMonth, mnTitle } from '../web/screens/calendarTitle';
import generated from '../shared/portal.generated.json';

const portal = generated as unknown as Portal;

describe('names from Bitrix24', () => {
  it('shows English words in Mongolian', () => {
    expect(nice('1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ')).toBe('1.2. Сургуулийн онлайн бүртгэл'); // the first О is Cyrillic
    expect(nice('2.2.2. ONLINE БҮРТГЭЛ')).toBe('2.2.2. Онлайн бүртгэл');
    expect(nice('Хэлний бэлтгэл (2. VISA)')).toBe('Хэлний бэлтгэл (2. Виз)');
  });
  it('leaves other names alone', () => {
    expect(nice('4.2 ХУРААМЖ ТӨЛӨХ')).toBe('4.2 Хураамж төлөх');
    expect(nice('KOREA UNIVERSITY')).toBe('Korea university');
  });
});

describe('a D4 student in Korea', () => {
  const pipe = pipelineOf(portal, 1042, 43)!;
  it('goes on to the released guarantee after the 8th term, not to "Анхаарах шаардлагатай"', () => {
    expect(nextStage(pipe, 'DT1042_43:UC_5XGBMF')?.id).toBe('DT1042_43:UC_ZRMNIE');
    expect(nextStage(pipe, 'DT1042_43:UC_ZRMNIE')?.id).toBe('DT1042_43:SUCCESS');
  });
  it('has no empty choice among the statuses, unless the record holds it', () => {
    const items = portal.fields['1042'].UF_CRM_9_1790892467346.items;
    const at = { et: 1042, code: 'UF_CRM_9_1790892467346' };
    expect(items!.some((o) => !o.value.trim())).toBe(true); // Bitrix24's list has one
    expect(pickable(items, at)!.map((o) => o.id)).toEqual(['2177', '2179', '2183']);
    expect(pickable(items, at, '2181')!.map((o) => o.id)).toContain('2181');
    expect(pickable(items, undefined)!.map((o) => o.id)).toEqual(['2177', '2179', '2183']);
  });
});

describe('the calendar title', () => {
  const day = (year: number, month: number, d: number) => ({ year, month: month - 1, day: d });
  it('is in Mongolian for a month', () => {
    expect(mnMonth({ date: day(2026, 12, 1) })).toBe('2026 оны 12-р сар');
  });
  it('is in Mongolian for a week, a week across months or years, and one day', () => {
    expect(mnTitle({ start: day(2026, 12, 21), end: day(2026, 12, 27) })).toBe('2026 оны 12-р сарын 21 – 27');
    expect(mnTitle({ start: day(2026, 11, 30), end: day(2026, 12, 6) })).toBe('2026 оны 11-р сарын 30 – 12-р сарын 6');
    expect(mnTitle({ start: day(2026, 12, 28), end: day(2027, 1, 3) })).toBe('2026 оны 12-р сарын 28 – 2027 оны 1-р сарын 3');
    expect(mnTitle({ start: day(2026, 12, 21) })).toBe('2026 оны 12-р сарын 21');
  });
});

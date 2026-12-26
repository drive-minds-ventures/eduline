import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { STRONG, digitMarks, field, marks, parse, rank, score, words } from '../web/searchMatch';

// The server's own cases (backend/internal/platform/find): both must answer alike
const cases = JSON.parse(readFileSync(new URL('../../../backend/internal/platform/find/testdata/cases.json', import.meta.url), 'utf8')) as Record<'strong' | 'found' | 'missed', [string, string][]>;
const of = (q: string, text: string) => score(parse(q), field(text));
const marked = (q: string, text: string) => marks(parse(q), text).map(([a, b]) => text.slice(a, b));

describe('the matcher', () => {
  it.each(cases.strong)('%s finds %s for certain', (q, text) => expect(of(q, text)).toBeGreaterThanOrEqual(STRONG));
  it.each(cases.found)('%s finds %s', (q, text) => { expect(of(q, text)).toBeGreaterThan(0); expect(of(q, text)).toBeLessThan(STRONG); });
  it.each(cases.missed)('%s does not find %s', (q, text) => expect(of(q, text)).toBe(0));

  it('spells Cyrillic and Latin alike', () => {
    expect(words('Мөнхбаяр')).toEqual(words('Munkhbayar').map((w) => w.replace('u', 'o')));
    expect(words('constructor __proto__')).toHaveLength(2);
  });

  it('puts the name before the hint, and leaves guesses out beside a sure hit', () => {
    const list = [{ t: 'Files', h: 'payroll sheets' }, { t: 'Payroll', h: '' }, { t: 'Patrol', h: '' }];
    expect(rank(list, parse('payroll'), (x) => [field(x.t), field(x.h, 0.75)]).map((x) => x.t)).toEqual(['Payroll', 'Files']);
  });
});

describe('the marked letters', () => {
  it.each([
    ['бат', 'Батболд Дорж', ['Бат']], ['bat', 'Батболд', ['Бат']], ['dorj bat', 'Батболд Дорж', ['Бат', 'Дорж']], ['болд', 'Батболд', ['болд']],
    ['dgm', 'Батаа', ['Бат']], ['Батблод', 'Батболд Дорж', ['Батболд']], ['batbold', 'Бат Болд', ['Бат', 'Болд']], ['oyun', 'Оюунчимэг', ['Оюун']],
    ['tsets', 'Цэцэг', ['Цэц']], ['김', '김민수', ['김']], ['zzz', 'Бат', []],
  ] as [string, string, string[]][])('%s in %s', (q, text, want) => expect(marked(q, text)).toEqual(want));

  it('marks a phone number however it is written', () => {
    const at = (q: string, text: string) => digitMarks(q, text).map(([a, b]) => text.slice(a, b));
    expect(at('99112233', '+976 9911-2233')).toEqual(['9911-2233']);
    expect(at('+976 99112233', '9911 2233')).toEqual(['9911 2233']);
    expect(at('2233', '+976 9911 2233')).toEqual(['2233']);
    expect(at('bat 2233', '9911 2233')).toEqual([]);
  });
});

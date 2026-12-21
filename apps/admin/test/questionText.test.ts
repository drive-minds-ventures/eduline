import { describe, it, expect } from 'vitest';
import { QUESTIONS, cleanLabel } from '../web/questionText';
import portal from '../shared/portal.generated.json';

const fields = (portal as unknown as { fields: Record<string, Record<string, unknown>> }).fields;

describe('plain questions', () => {
  it('only names fields that exist in the portal', () => {
    const unknown = Object.keys(QUESTIONS).filter((k) => { const [et, code] = k.split(':'); return !fields[et]?.[code]; });
    expect(unknown).toEqual([]);
  });
  it('takes the robot marks and suffixes off a label', () => {
    expect(cleanLabel(' ⭐ Материал илгээсэн эсэх')).toBe('Материал илгээсэн эсэх');
    expect(cleanLabel('❤️️ Ярилцлаганд орсон эсэх')).toBe('Ярилцлаганд орсон эсэх');
    expect(cleanLabel('⭐ Сургуулийн тэнцсэн бичиг - FILE')).toBe('Сургуулийн тэнцсэн бичиг');
  });
});

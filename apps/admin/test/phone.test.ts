import { describe, it, expect } from 'vitest';
import { phoneCore, phoneMatches } from '../shared/text';

describe('phone search', () => {
  it('drops the country code and the Korean leading 0', () => {
    expect(phoneCore('+976 9911-2233')).toBe('99112233');
    expect(phoneCore('99112233')).toBe('99112233');
    expect(phoneCore('010-1234-5678')).toBe('1012345678');
    expect(phoneCore('+82 10 1234 5678')).toBe('1012345678');
  });
  it('matches a number typed in any form, or part of it', () => {
    expect(phoneMatches('+976 9911 2233', '99112233')).toBe(true);
    expect(phoneMatches('99112233', '+976 99112233')).toBe(true);
    expect(phoneMatches('+82 10 1234 5678', '010-1234-5678')).toBe(true);
    expect(phoneMatches('+976 9911 2233', '2233')).toBe(true);
    expect(phoneMatches('+976 9911 2233', '9911 22')).toBe(true);
  });
  it('ignores names, short numbers and other numbers', () => {
    expect(phoneMatches('+976 9911 2233', 'Бат 9911')).toBe(false);
    expect(phoneMatches('+976 9911 2233', '991')).toBe(false);
    expect(phoneMatches('+976 9911 2233', '88112233')).toBe(false);
    expect(phoneMatches(undefined, '99112233')).toBe(false);
  });
});

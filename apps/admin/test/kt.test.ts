import { describe, it, expect } from 'vitest';
import { feeText, fromUbInput, isMonth, localNumber, money, shiftMonth, toUbInput, ubDay, won } from '../web/kt';

describe('KT months', () => {
  it('moves across year ends', () => {
    expect(shiftMonth('2026-12', 1)).toBe('2027-01');
    expect(shiftMonth('2027-01', -1)).toBe('2026-12');
    expect(shiftMonth('2026-03', -14)).toBe('2025-01');
  });
  it('takes only YYYY-MM with a real month', () => {
    expect(isMonth('2026-12')).toBe(true);
    expect(isMonth('2026-13')).toBe(false);
    expect(isMonth('2026-00')).toBe(false);
    expect(isMonth('2026-1')).toBe(false);
  });
});

describe('KT money', () => {
  it('writes whole won and a dash for nothing', () => {
    expect(won(45000)).toBe('₩45,000');
    expect(won(0)).toBe('₩0');
    expect(won(null)).toBe('-');
    expect(won(undefined)).toBe('-');
  });
  it('writes a fee in its currency, 0 as free', () => {
    expect(feeText(0, 'KRW', 'free')).toBe('free');
    expect(feeText(20000, 'MNT', 'free')).toBe('20,000 ₮');
    expect(feeText(5000, 'KRW', 'free')).toBe('₩5,000');
    expect(feeText(null, 'KRW', 'free')).toBe('-');
  });
  it('labels commission totals by currency', () => {
    expect(money(1234.5, 'USD')).toBe('$1,234.5');
    expect(money(10000, 'KRW')).toBe('₩10,000');
    expect(money(7, null)).toBe('7');
  });
});

describe('KT numbers and visit times', () => {
  it('shows a Korean mobile number the local way, anything else as it is', () => {
    expect(localNumber('+821012345678')).toBe('010-1234-5678');
    expect(localNumber('+82212345678')).toBe('+82212345678');
    expect(localNumber(null)).toBe('');
  });
  it('reads and writes visit times in Ulaanbaatar time, wherever the browser is', () => {
    expect(toUbInput('2026-12-20T01:30:00Z')).toBe('2026-12-20T09:30');
    expect(toUbInput('2026-12-20T16:00:00Z')).toBe('2026-12-21T00:00');
    expect(fromUbInput('2026-12-20T09:30')).toBe('2026-12-20T09:30:00+08:00');
    expect(new Date(fromUbInput(toUbInput('2026-12-20T01:30:00Z'))).toISOString()).toBe('2026-12-20T01:30:00.000Z');
    expect(fromUbInput('')).toBe('');
    expect(ubDay('2026-12-20T17:00:00Z')).toBe('2026-12-21');
  });
});

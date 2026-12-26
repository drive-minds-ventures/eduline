import { describe, expect, it } from 'vitest';
import { goPath } from '../web/backend';
import { fileProblem, overLimit, splitName, timeLeft } from '../web/social';

describe('Facebook and Instagram chats', () => {
  it('counts letters on Facebook and bytes on Instagram', () => {
    expect(overLimit('я'.repeat(1999), { maxText: 1999, inBytes: false })).toBe(0);
    expect(overLimit('👍'.repeat(2001), { maxText: 1999, inBytes: false })).toBe(2);
    expect(overLimit('я'.repeat(501), { maxText: 1000, inBytes: true })).toBe(2);
  });
  it('says how long is left to answer', () => {
    const now = Date.parse('2026-12-26T10:00:00Z');
    expect(timeLeft('2026-12-27T09:59:00Z', now)).toEqual({ unit: 'hour', n: 23 });
    expect(timeLeft('2026-12-26T10:30:30Z', now)).toEqual({ unit: 'min', n: 30 });
    expect(timeLeft('2026-12-31T10:00:00Z', now)).toEqual({ unit: 'day', n: 5 });
    expect(timeLeft('2026-12-26T10:00:00Z', now)).toBeNull();
    expect(timeLeft(null, now)).toBeNull();
  });
  it('refuses a file before it is uploaded', () => {
    const mb = 1024 * 1024;
    expect(fileProblem({ type: 'image/png', size: 9 * mb }, 'facebook')).toBeNull();
    expect(fileProblem({ type: 'image/png', size: 9 * mb }, 'instagram')).toBe('fileBig');
    expect(fileProblem({ type: 'application/pdf', size: 9 * mb }, 'instagram')).toBeNull();
    expect(fileProblem({ type: 'text/html', size: 1 }, 'facebook')).toBe('fileKind');
  });
  it('splits a name, and leaves an Instagram username out of it', () => {
    expect(splitName('Бат Болор')).toEqual({ lastName: 'Бат', firstName: 'Болор' });
    expect(splitName('Болор')).toEqual({ lastName: '', firstName: 'Болор' });
    expect(splitName('@boloroo')).toEqual({ lastName: '', firstName: '' });
  });
  it('goes to its own part of the API', () => {
    expect(goPath('/api/social/threads/5?before=2')).toBe('/admin/v1/social/threads/5?before=2');
    expect(goPath('/api/customers/-5/link')).toBe('/admin/v1/crm/customers/-5/link');
  });
});

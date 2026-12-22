import { describe, expect, it } from 'vitest';
import { contrast, isNight, PRIVATE, THEMES, tokensOf } from '../web/prefs/applyLook';
import type { LookPrefs, ThemeId } from '../web/prefs/look';
import { received, toSend } from '../web/prefs/looks';
import { clean } from '../web/prefs/store';
import { surprise } from '../web/prefs/surprise';

const NOON = new Date(2027, 0, 5, 12), NIGHT = new Date(2027, 0, 5, 21);
/** Everything a person reads must be readable, whatever they chose. */
const readAll = (look: LookPrefs, min: number, now = NOON) => {
  const v = tokensOf(look, now);
  for (const ink of ['--text', '--text-2', '--text-3', '--brand', '--success', '--warning', '--danger']) for (const bg of ['--surface', '--bg'])
    expect(contrast(v[ink], v[bg]), `${JSON.stringify(look)} ${ink} on ${bg}`).toBeGreaterThanOrEqual(min);
  expect(contrast(v['--on-brand'], v['--brand'])).toBeGreaterThanOrEqual(4.5);
  expect(contrast(v['--text'], v['--side'])).toBeGreaterThanOrEqual(min);
};

describe('look', () => {
  it('changes nothing for a person who chose nothing', () => {
    expect(tokensOf({}, NOON)).toEqual({});
    expect(tokensOf({ mode: 'evening', theme: 'eduline' }, NOON)).toEqual({});
    expect(tokensOf({ theme: 'nope' as ThemeId, text: 'huge' as any, font: '__proto__' as any }, NOON)).toEqual({});
  });
  it('every theme reads well, light and dark', () => {
    for (const theme of Object.keys(THEMES) as ThemeId[]) for (const mode of ['light', 'dark'] as const) for (const safeColours of [false, true])
      if (theme !== 'eduline' || mode === 'dark') readAll({ theme, mode, safeColours }, 4.4);
  });
  it('a theme somebody built stays readable', () => {
    const shades = ['#000000', '#7f7f7f', '#ffffff', '#ff0000', '#00ff00', '#0000ff', '#ffff00', '#1b2a49', '#c8a2c8'];
    for (const page of shades) for (const card of shades) for (const accent of shades) readAll({ theme: 'custom', custom: { page, card, side: page, accent } }, 3.5);
  });
  it('goes dark in the evening', () => {
    expect(isNight(tokensOf({ mode: 'evening' }, NIGHT)['--surface'])).toBe(true);
  });
  it('surprises only with looks that read well', () => { for (let i = 0; i < 40; i++) { const l = surprise(); if (Object.keys(tokensOf(l, NOON)).includes('--bg')) readAll(l, 4.4); } });
});

describe('sending a look', () => {
  const mine = clean({ look: { theme: 'ocean', background: 'photo', photo: 'x' }, home: { place: 'photo' }, nav: {}, data: { stars: [1] }, me: { photos: ['x'] } });
  it('leaves out photos and private things', () => {
    expect(toSend(mine, ['look', 'home', 'nav'])).toEqual({ look: { theme: 'ocean' } });
    expect(PRIVATE).toEqual(expect.arrayContaining(['stars', 'notes', 'studentNotes', 'checks', 'tags', 'studentTags']));
  });
  it('takes only the three areas from one received', () => {
    expect(received({ look: { theme: 'ocean' }, data: { stars: [] }, nav: 'x', me: {} })).toEqual({ look: { theme: 'ocean' } });
    expect(received(null)).toEqual({});
  });
});

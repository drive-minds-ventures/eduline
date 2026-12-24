import { describe, expect, it } from 'vitest';
import { parseDone, placeCard, serializeDone, TOURS } from '../web/tour';
import { tourDicts } from '../web/tourText';

const vp = { w: 1280, h: 800 };
const card = { w: 340, h: 200 };

describe('placeCard', () => {
  it('puts the card in the middle when nothing is lit', () => {
    expect(placeCard(null, card, vp)).toEqual({ top: 300, left: 470, side: 'center' });
  });

  it('puts it to the right of a menu item', () => {
    const p = placeCard({ top: 200, left: 10, width: 220, height: 40 }, card, vp);
    expect(p.side).toBe('right');
    expect(p.left).toBe(244);
    expect(p.top).toBe(120);
  });

  it('goes below when there is no room on the right', () => {
    const p = placeCard({ top: 10, left: 1000, width: 270, height: 40 }, card, vp);
    expect(p.side).toBe('bottom');
    expect(p.top).toBe(64);
    expect(p.left + card.w).toBeLessThanOrEqual(vp.w - 12);
  });

  it('keeps the card on the screen for an element near the top', () => {
    const p = placeCard({ top: -5, left: 10, width: 200, height: 30 }, card, vp);
    expect(p.top).toBeGreaterThanOrEqual(12);
  });

  it('sits over the lower part of an element as big as the screen', () => {
    const p = placeCard({ top: 0, left: 0, width: 1280, height: 800 }, card, vp);
    expect(p.side).toBe('center');
    expect(p.top + card.h).toBeLessThanOrEqual(vp.h);
  });
});

describe('finished tours', () => {
  it('round-trips and ignores junk', () => {
    expect([...parseDone(serializeDone(new Set(['student', 'start'])))]).toEqual(['start', 'student']);
    expect(parseDone(null).size).toBe(0);
    expect(parseDone('not json').size).toBe(0);
    expect(parseDone('{"a":1}').size).toBe(0);
    expect([...parseDone('["start", 3]')]).toEqual(['start']);
  });
});

describe('tour words', () => {
  const ctx = { name: 'Анужин', home: 'payments', journey: true };

  for (const [lang, t] of Object.entries(tourDicts)) {
    it(`${lang}: every tour and step has a title and words`, () => {
      for (const tour of TOURS) {
        expect(t.tours[tour.id]?.title, tour.id).toBeTruthy();
        for (const step of tour.steps) {
          const w = t.steps[`${tour.id}.${step.id}`];
          expect(w?.title, `${tour.id}.${step.id}`).toBeTruthy();
          const body = typeof w.body === 'function' ? w.body(ctx) : w.body;
          expect(body, `${tour.id}.${step.id}`).toBeTruthy();
        }
      }
    });

    it(`${lang}: no step words are left over from a removed step`, () => {
      const used = new Set(TOURS.flatMap((tour) => tour.steps.map((s) => `${tour.id}.${s.id}`)));
      expect(Object.keys(t.steps).filter((k) => !used.has(k))).toEqual([]);
    });

    it(`${lang}: no em dash`, () => {
      const all = Object.values(t.steps).map((w) => `${w.title} ${typeof w.body === 'function' ? w.body(ctx) : w.body}`);
      expect(all.join(' ') + JSON.stringify(t.tours) + JSON.stringify(t.homes)).not.toContain('—');
    });
  }

  it('says what each home page is for', () => {
    const body = tourDicts.mn.steps['start.home'].body;
    expect(typeof body === 'function' && body(ctx)).toContain('Төлбөр');
    expect(typeof body === 'function' && body({ ...ctx, home: 'unknown' })).toContain('Өнөөдөр');
  });

  it('only offers the journey tour to teams with a journey', () => {
    const process = TOURS.find((t) => t.id === 'process')!;
    expect(process.when!({ ...ctx, journey: false })).toBe(false);
  });
});

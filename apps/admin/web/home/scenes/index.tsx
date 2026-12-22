// The places the home picture can show, and what moves in each. Seoul comes with the page; the others load when picked.
import { lazy, memo, Suspense, type ComponentType } from 'react';
import type { Mover, PlaceId } from '../../prefs/home';
import { SeoulScene } from '../../components/SeoulScene';
import { SKY, type SceneProps } from './kit';

const DRAWN: Record<PlaceId, ComponentType<SceneProps>> = {
  seoul: SeoulScene, ub: lazy(() => import('./ub')), steppe: lazy(() => import('./steppe')), busan: lazy(() => import('./busan')),
  jeju: lazy(() => import('./jeju')), gobi: lazy(() => import('./gobi')), campus: lazy(() => import('./campus')),
};
export const PLACES = Object.keys(DRAWN) as PlaceId[];

/** What a place can show moving: `on` unless switched off, `can` when switched on. */
export const MOVERS: Record<PlaceId, { on: Mover[]; can: Mover[] }> = {
  seoul: { on: ['clouds', 'birds', 'plane', 'boat', 'walkers'], can: ['train', 'kites', 'lanterns', 'fireworks'] },
  ub: { on: ['clouds', 'birds', 'plane', 'walkers', 'eagle'], can: ['train', 'kites', 'lanterns', 'fireworks'] },
  steppe: { on: ['clouds', 'birds', 'eagle'], can: ['plane', 'train', 'kites', 'lanterns', 'fireworks'] },
  busan: { on: ['clouds', 'birds', 'plane', 'boat', 'walkers'], can: ['train', 'kites', 'lanterns', 'fireworks'] },
  jeju: { on: ['clouds', 'birds', 'plane', 'boat'], can: ['walkers', 'kites', 'lanterns', 'fireworks'] },
  gobi: { on: ['clouds', 'eagle', 'walkers'], can: ['birds', 'kites', 'lanterns', 'fireworks'] },
  campus: { on: ['clouds', 'birds', 'plane', 'walkers'], can: ['kites', 'lanterns', 'fireworks'] },
};
export function moversOf(place: PlaceId, choice: unknown): Partial<Record<Mover, boolean>> {
  const picked = (choice && typeof choice === 'object' ? choice : {}) as Partial<Record<Mover, unknown>>;
  const { on, can } = MOVERS[place];
  return Object.fromEntries([...on.map((m) => [m, picked[m] !== false]), ...can.map((m) => [m, picked[m] === true])]);
}

export const Scene = memo(function Scene({ place, ...p }: SceneProps & { place: PlaceId }) {
  const Place = DRAWN[place];
  // Until the drawing is here: its sky, so the greeting keeps its colours
  const [a, b, c] = SKY[p.part].sky;
  return <Suspense fallback={<div className="scene-svg" style={{ background: `linear-gradient(${a}, ${b} 55%, ${c} 80%)` }} />}><Place {...p} /></Suspense>;
});

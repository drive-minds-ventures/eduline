// The desk pet: walks, sits and naps at the foot of the sidebar or in the corner of the page. Decoration only: nothing
// in the corner can be clicked, so it is never in the way of a button.
import { useEffect, useRef, useState, type CSSProperties } from 'react';
import type { PetKind } from '../prefs/fun';
import { CHEER_EVENT } from '../celebrate';
import { PetArt } from './PetArt';
import { useShell } from './text';

type State = 'walk' | 'sit' | 'nap' | 'happy';
export const calm = () => typeof window !== 'undefined' && (window.matchMedia('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'off');
const W = 62;

export default function Pet({ kind, name, corner }: { kind: PetKind; name?: string; corner?: boolean }) {
  const s = useShell().fun;
  const lane = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<State>('sit');
  const [x, setX] = useState(12);
  const [left, setLeft] = useState(false);
  const [ms, setMs] = useState(0);
  const [away, setAway] = useState(false);
  const at = useRef(12); at.current = x;

  // What it does next. A tab in the background waits.
  useEffect(() => {
    if (state === 'happy') { const id = setTimeout(() => setState('sit'), 2600); return () => clearTimeout(id); }
    const wait = state === 'walk' ? ms : state === 'nap' ? 16_000 + Math.random() * 20_000 : 4000 + Math.random() * 7000;
    const id = setTimeout(() => {
      const hour = new Date().getHours();
      const r = Math.random();
      const room = (lane.current?.clientWidth || 0) - W;
      if (calm() || document.hidden) { setState(r > 0.5 ? 'sit' : 'nap'); return; }
      if (room > 40 && r < (hour >= 20 || hour < 7 ? 0.25 : 0.55)) {
        const to = Math.round(Math.random() * room);
        setLeft(to < at.current); setMs(Math.max(700, Math.abs(to - at.current) * 34)); setX(to); setState('walk');
      } else setState(state === 'nap' || r > 0.8 ? 'sit' : 'nap');
    }, wait);
    return () => clearTimeout(id);
  }, [state, x, ms]);

  useEffect(() => {
    const cheer = () => setState('happy');
    window.addEventListener(CHEER_EVENT, cheer);
    return () => window.removeEventListener(CHEER_EVENT, cheer);
  }, []);

  // In the corner it lets every click through; it notices the pointer from its place, and fades when a button is under it
  useEffect(() => {
    if (!corner) return;
    let near = false;
    const on = (e: PointerEvent) => {
      const r = lane.current?.firstElementChild?.getBoundingClientRect();
      const now = !!r && e.clientX > r.left - 8 && e.clientX < r.right + 8 && e.clientY > r.top - 8 && e.clientY < r.bottom + 8;
      if (now === near) return;
      near = now;
      const under = now && !!document.elementFromPoint(e.clientX, e.clientY)?.closest('button, a, input, select, textarea, label');
      setAway(under);
      if (now && !under) setState('happy');
    };
    window.addEventListener('pointermove', on, { passive: true });
    return () => window.removeEventListener('pointermove', on);
  }, [corner]);

  const label = name?.trim().slice(0, 20) || s.pets[kind];
  return (
    <div ref={lane} className={`pet-lane ${corner ? 'pet-corner' : ''} ${away ? 'pet-away' : ''}`}>
      <div className="pet" data-state={state} title={corner ? undefined : label} onPointerEnter={corner ? undefined : () => setState('happy')}
        style={{ transform: `translateX(${x}px)`, transitionDuration: `${state === 'walk' ? ms : 0}ms` } as CSSProperties}>
        <div className={left ? 'pet-left' : ''}><PetArt kind={kind} /></div>
        {state === 'happy' && <span className="pet-heart" aria-hidden>♥</span>}
        {state === 'happy' && !corner && name && <span className="pet-name" aria-hidden>{label}</span>}
        {state === 'nap' && <span className="pet-z" aria-hidden>z</span>}
      </div>
    </div>
  );
}

// The garden by the ger. One finished task is one step of growth: five steps and a plant stands, then the next one starts.
// Nobody else sees it, it never shrinks, and it isn't a score.
import { type ReactNode } from 'react';
import { usePrefs } from '../prefs/store';
import { useShell } from './text';

export const STEPS = 5;
/** Spots in the order they are planted: [x, y, size, what grows there]. Far ones first in the drawing, not in time. */
type Kind = 'tulip' | 'daisy' | 'bush' | 'birch' | 'pine' | 'berry' | 'sun';
const SPOTS: [number, number, number, Kind][] = [
  [92, 128, 1, 'tulip'], [186, 130, 1, 'daisy'], [64, 122, 0.95, 'berry'], [212, 122, 0.95, 'sun'], [118, 138, 1.05, 'daisy'], [34, 128, 1, 'birch'], [156, 140, 1.05, 'tulip'],
  [236, 128, 1, 'pine'], [78, 142, 1.1, 'bush'], [200, 144, 1.1, 'berry'], [46, 142, 1.05, 'sun'], [132, 149, 1.1, 'tulip'], [226, 146, 1.1, 'daisy'], [18, 146, 1.05, 'pine'], [172, 151, 1.1, 'bush'], [100, 151, 1.1, 'sun'],
];
/** How far each spot has grown after n finished tasks: 0 (nothing) to 5. */
export const growth = (n: number): number[] => SPOTS.map((_, i) => Math.min(STEPS, Math.max(0, Math.floor(Number.isFinite(n) ? n : 0) - i * STEPS)));
export const GARDEN_FULL = SPOTS.length * STEPS;

const stem = (h: number) => <path d={`M0 0V${-h}`} stroke="#4f8f45" strokeWidth="1.8" strokeLinecap="round" />;
const leaf = (y: number, s: 1 | -1) => <path d={`M0 ${y}q${5 * s}-1 ${6 * s}-5q${-6 * s} 0 ${-6 * s} 5z`} fill="#6bb05c" />;
const sprout = <>{stem(5)}{leaf(-4, 1)}{leaf(-4, -1)}</>;
function Plant({ kind, g }: { kind: Kind; g: number }) {
  if (g <= 1) return sprout;
  const k = g / STEPS;
  if (kind === 'birch' || kind === 'pine') {
    return (
      <g transform={`scale(${0.35 + 0.65 * k})`}>
        <path d="M0 0V-20" stroke={kind === 'birch' ? '#e9e4da' : '#7a5236'} strokeWidth="3.4" strokeLinecap="round" />
        {kind === 'birch' ? <><path d="M-1.7-6h2M0-11h1.7M-1.7-16h2" stroke="#6b655c" strokeWidth=".9" /><ellipse cx="0" cy="-29" rx="10" ry="13" fill="#9ccb62" /><ellipse cx="-3" cy="-32" rx="5" ry="6" fill="#b7dc7e" /></>
          : <><path d="M0-44l9 15h-5l7 12h-22l7-12h-5z" fill="#3f8558" /><path d="M0-44l4 7h-8z" fill="#5fa577" /></>}
      </g>
    );
  }
  const h = 5 + 11 * k;
  const open = g >= 4;
  const head: Record<string, ReactNode> = {
    tulip: open ? <path d="M-4-5c0 5 2 6 4 6s4-1 4-6l-2.5 2.5L0-6l-1.5 3.5z" fill="#e8537a" /> : <ellipse cx="0" cy="-2" rx="2.2" ry="3.2" fill="#e8537a" />,
    daisy: open ? <>{[0, 60, 120, 180, 240, 300].map((a) => <ellipse key={a} cx="0" cy="-3.8" rx="1.9" ry="3" fill="#fff" transform={`rotate(${a})`} />)}<circle r="2.2" fill="#f5b82e" /></> : <circle r="2" fill="#dfe9c9" />,
    sun: open ? <>{Array.from({ length: 10 }, (_, i) => <ellipse key={i} cx="0" cy="-5" rx="1.7" ry="3.2" fill="#f7bf3a" transform={`rotate(${i * 36})`} />)}<circle r="3.2" fill="#7a4a22" /></> : <circle r="2.4" fill="#8cbf5a" />,
  };
  if (kind === 'bush' || kind === 'berry') {
    return <g transform={`scale(${0.4 + 0.6 * k})`}><ellipse cx="-5" cy="-6" rx="7" ry="6.5" fill="#4f9a52" /><ellipse cx="5" cy="-6" rx="7" ry="6.5" fill="#4f9a52" /><ellipse cx="0" cy="-11" rx="7.5" ry="7" fill="#66b063" />{open && [[-6, -7], [0, -12], [5, -6], [-1, -5], [4, -13]].map(([x, y]) => <circle key={`${x}${y}`} cx={x} cy={y} r="1.7" fill={kind === 'berry' ? '#d8343f' : '#f6c4dc'} />)}</g>;
  }
  return <>{stem(h)}{leaf(-h * 0.35, 1)}{leaf(-h * 0.5, -1)}<g transform={`translate(0 ${-h})`}>{head[kind]}</g></>;
}

export function GardenView({ n }: { n: number }) {
  const s = useShell().fun;
  const g = growth(n);
  const order = SPOTS.map((p, i) => ({ p, g: g[i], i })).filter((x) => x.g > 0).sort((a, b) => a.p[1] - b.p[1]);
  return (
    <svg className="garden" viewBox="0 0 260 160" role="img" aria-label={n ? s.grown(n) : s.seed}>
      <rect width="260" height="160" fill="#cfe8f6" /><circle cx="214" cy="30" r="13" fill="#fbd56a" />
      <path d="M0 92l38-34 26 20 34-38 40 42 30-24 42 32 50-30v70H0z" fill="#a9c6d3" /><path d="M98 40l-9 10 5-1 4 4 4-5 6 1z" fill="#fff" />
      <path d="M0 98q66-22 130-8t130-4v74H0z" fill="#a8cf83" /><path d="M0 118q80-16 150-4t110-4v50H0z" fill="#8fc06d" />
      <g className="garden-smoke"><circle cx="142" cy="62" r="3" fill="#fff" opacity=".8" /><circle cx="146" cy="55" r="4" fill="#fff" opacity=".6" /></g>
      <path d="M140 66v10" stroke="#5c5550" strokeWidth="3" /><path d="M106 92q32-28 64 0z" fill="#fbf7ee" /><path d="M108 92h60v24q-30 7-60 0z" fill="#fffdf8" /><path d="M108 92h60v5q-30 5-60 0z" fill="#c0392f" /><path d="M108 104q30 6 60 0" fill="none" stroke="#c9b48c" strokeWidth="1.5" />
      <rect x="130" y="98" width="16" height="21" rx="1.5" fill="#d9662f" /><path d="M138 98v21M132 104h4M140 104h4M132 111h4M140 111h4" stroke="#f3c14b" strokeWidth="1.2" />
      {/* Once everything stands, visitors come */}
      {n >= GARDEN_FULL && <g><ellipse cx="60" cy="108" rx="8" ry="5" fill="#fff" /><circle cx="68" cy="105" r="2.8" fill="#3c3631" /><path d="M56 112v4M63 112v4" stroke="#3c3631" strokeWidth="1.5" /></g>}
      {n >= GARDEN_FULL * 1.5 && <g fill="none" stroke="#51616b" strokeWidth="1.4" strokeLinecap="round"><path d="M40 28q4-4 7 0q4-4 7 0M58 38q3-3 5 0q3-3 5 0" /></g>}
      {order.map(({ p: [x, y, size, kind], g: k, i }) => <g key={i} transform={`translate(${x} ${y}) scale(${size})`}><Plant kind={kind} g={k} /></g>)}
    </svg>
  );
}
export const useGarden = () => { const n = usePrefs('me')[0].garden; return typeof n === 'number' && n > 0 ? Math.floor(n) : 0; };
export function SideGarden() {
  const s = useShell().fun;
  const n = useGarden();
  return <div className="side-garden" title={n ? s.grown(n) : s.seed}><GardenView n={n} /></div>;
}

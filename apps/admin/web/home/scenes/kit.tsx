// What every home picture is made of: the sky for each time of day, colours that follow the clock and the season,
// trees, clouds, lamps and people. Each place is its own file, loaded only when someone picks it.
import { useId, type ReactNode } from 'react';
import type { Season } from '../../components/Art';
import type { Mover, ScenePart } from '../../prefs/home';

export type { ScenePart } from '../../prefs/home';
export interface SceneProps {
  part: ScenePart; season: Season;
  /** What moves. Nothing given = the place's own standard. */
  on: Partial<Record<Mover, boolean>>;
  /** Only the still picture: the small previews in "Make it yours". */
  still?: boolean;
  /** The low picture shows the middle of the scene instead of its foot. */
  half?: boolean;
}

export const W = 1600, H = 560;

export interface Sky {
  sky: [string, string, string]; sun: string; sunGlow: string; sunX: number; sunY: number; sunR: number; clouds: string | null; stars: boolean;
  /** Lamp light and lit windows; null by day. */
  glow: string | null; water: [string, string]; ripple: string; glint: string;
}
export const SKY: Record<ScenePart, Sky> = {
  morning: { sky: ['#c4dcf6', '#f1dfe3', '#ffd6ad'], sun: '#ffcf70', sunGlow: '#ffe2a8', sunX: 1380, sunY: 210, sunR: 36, clouds: '#ffffff', stars: false, glow: null, water: ['#bcd3ea', '#f3dccb'], ripple: '#eaf5fc', glint: '#fff3cf' },
  afternoon: { sky: ['#76b9f0', '#a9d5f7', '#e4f3fd'], sun: '#fff4b8', sunGlow: '#fffbe2', sunX: 880, sunY: 92, sunR: 30, clouds: '#ffffff', stars: false, glow: null, water: ['#4fa5da', '#93d0ee'], ripple: '#d8f0fc', glint: '#ffffff' },
  sunset: { sky: ['#4c4687', '#c96f8c', '#f9ad62'], sun: '#ffb04c', sunGlow: '#ffd08a', sunX: 950, sunY: 316, sunR: 44, clouds: '#f4a3a0', stars: false, glow: '#ffcf7a', water: ['#e7907a', '#8a5a86'], ripple: '#ffd9a8', glint: '#ffe2a6' },
  night: { sky: ['#081131', '#18235a', '#2f3a7a'], sun: '#f6f1cf', sunGlow: '#c9c9e8', sunX: 1360, sunY: 98, sunR: 22, clouds: null, stars: true, glow: '#ffd98a', water: ['#16215a', '#0b1336'], ripple: '#3a4a8c', glint: '#ffd27a' },
};

const parse = (h: string) => { const n = parseInt(h.slice(1), 16); return [n >> 16, (n >> 8) & 255, n & 255]; };
/** a with share k of b in it */
export const blend = (a: string, b: string, k: number) => { const x = parse(a), y = parse(b); return `#${x.map((v, i) => Math.round(v + (y[i] - v) * k).toString(16).padStart(2, '0')).join('')}`; };
/** A daylight colour as it looks at this time of day. */
export const toneOf = (part: ScenePart) => (c: string) =>
  part === 'morning' ? blend(c, '#f8d6c2', 0.24) : part === 'sunset' ? blend(c, '#3d2650', 0.56) : part === 'night' ? blend(c, '#0b1336', 0.8) : c;

/** The ground: its light and its shaded side. */
export const GRASS: Record<Season, [string, string]> = { spring: ['#a9d07c', '#8dbd63'], summer: ['#8ac765', '#6bb04f'], autumn: ['#dcc06f', '#c4a052'], winter: ['#f2f6fa', '#d9e3ed'] };

/** Tree canopies: the season in daylight, the time's own tone at sunset and night. */
export const CANOPY: Record<Season, [string, string]> = {
  spring: ['#f6b6cd', '#ee9ab8'],
  summer: ['#5ea85a', '#4a9449'],
  autumn: ['#ee9a48', '#d9663a'],
  winter: ['#dfe7f0', '#c9d5e3'],
};
export const CANOPY_DIM: Record<'sunset' | 'night', [string, string]> = { sunset: ['#56603f', '#454e33'], night: ['#163226', '#10271d'] };
export const isDay = (part: ScenePart) => part === 'morning' || part === 'afternoon';

/** The same "random" numbers every time, so a picture never changes between visits. */
export function rng(seed: number) {
  return () => { seed |= 0; seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}
export const STARS = (() => { const r = rng(7); return Array.from({ length: 90 }, () => [r() * W, r() * 300, 0.6 + r() * 1.3, r()] as const); })();

/** A soft line through these points, closed down to `base`: hills, dunes, mountains. */
export function hills(pts: [number, number][], base: number) {
  let d = `M${pts[0][0]} ${pts[0][1]}`;
  for (let i = 0; i < pts.length - 1; i++) {
    const [a, b, c, e] = [pts[Math.max(0, i - 1)], pts[i], pts[i + 1], pts[Math.min(pts.length - 1, i + 2)]];
    d += ` C${(b[0] + (c[0] - a[0]) / 6).toFixed(1)} ${(b[1] + (c[1] - a[1]) / 6).toFixed(1)} ${(c[0] - (e[0] - b[0]) / 6).toFixed(1)} ${(c[1] - (e[1] - b[1]) / 6).toFixed(1)} ${c[0]} ${c[1]}`;
  }
  return `${d} L${pts[pts.length - 1][0]} ${base} L${pts[0][0]} ${base} Z`;
}
/** A broken line through these points, closed down to `base`: rock. */
export const rock = (pts: [number, number][], base: number) => `M${pts.map((p) => p.join(' ')).join(' L')} L${pts[pts.length - 1][0]} ${base} L${pts[0][0]} ${base} Z`;

/** The still picture: sky, sun or moon and stars; what the place adds is drawn over them. */
export function Still({ part, label, half, sun, children }: { part: ScenePart; label: string; half?: boolean; sun?: [number, number]; children: (ids: { glow: string; water: string }) => ReactNode }) {
  const id = `s${useId().replace(/[^\w-]/g, '')}`;
  const p = SKY[part];
  const [x, y] = sun || [p.sunX, p.sunY];
  const night = part === 'night';
  return (
    <svg className={`scene-svg scene-still scene-svg-${part}`} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio={half ? 'xMaxYMid slice' : 'xMaxYMax slice'} role="img" aria-label={label}>
      <defs>
        <linearGradient id={`${id}-sky`} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor={p.sky[0]} /><stop offset=".5" stopColor={p.sky[1]} /><stop offset=".74" stopColor={p.sky[2]} /></linearGradient>
        <linearGradient id={`${id}-water`} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor={p.water[0]} /><stop offset="1" stopColor={p.water[1]} /></linearGradient>
        <radialGradient id={`${id}-sun`}><stop offset="0" stopColor={p.sunGlow} stopOpacity=".9" /><stop offset="1" stopColor={p.sunGlow} stopOpacity="0" /></radialGradient>
        <radialGradient id={`${id}-glow`}><stop offset="0" stopColor={p.glow || p.sunGlow} stopOpacity=".6" /><stop offset="1" stopColor={p.glow || p.sunGlow} stopOpacity="0" /></radialGradient>
        <mask id={`${id}-moon`}><circle cx={x} cy={y} r={p.sunR} fill="#fff" /><circle cx={x + 9} cy={y - 6} r={p.sunR * 0.86} fill="#000" /></mask>
      </defs>
      <rect width={W} height={H} fill={`url(#${id}-sky)`} />
      {p.stars && STARS.map(([sx, sy, r, t], i) => (i % 6 ? <circle key={i} cx={sx} cy={sy} r={r} fill="#fff" opacity={0.35 + t * 0.6} /> : null))}
      <circle cx={x} cy={y} r={p.sunR * (night ? 3 : 4)} fill={`url(#${id}-sun)`} opacity={night ? 0.35 : 1} />
      <circle cx={x} cy={y} r={p.sunR} fill={p.sun} mask={night ? `url(#${id}-moon)` : undefined} />
      {children({ glow: `url(#${id}-glow)`, water: `url(#${id}-water)` })}
    </svg>
  );
}

export function Cloud({ x, y, s, fill }: { x: number; y: number; s: number; fill: string }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`} fill={fill}>
      <ellipse cx="0" cy="0" rx="60" ry="16" />
      <ellipse cx="-22" cy="-10" rx="26" ry="18" />
      <ellipse cx="14" cy="-16" rx="30" ry="22" />
    </g>
  );
}

export function Tree({ x, y, s, c, trunk, bare }: { x: number; y: number; s: number; c: [string, string]; trunk: string; bare?: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <rect x="-3.5" y="-40" width="7" height="42" rx="2" fill={trunk} />
      {bare ? (
        <g stroke={trunk} strokeWidth="3" strokeLinecap="round" fill="none">
          <path d="M0 -30 L-18 -58 M0 -36 L16 -64 M-9 -44 L-24 -50 M8 -50 L24 -56 M0 -40 L2 -76" />
          <ellipse cx="0" cy="-62" rx="30" ry="22" fill={c[0]} stroke="none" opacity=".55" />
        </g>
      ) : (
        <>
          <circle cx="-14" cy="-50" r="20" fill={c[1]} />
          <circle cx="14" cy="-52" r="21" fill={c[1]} />
          <circle cx="0" cy="-66" r="24" fill={c[0]} />
          <circle cx="-8" cy="-48" r="16" fill={c[0]} />
        </>
      )}
    </g>
  );
}
/** Larch or pine: three tiers. */
export function Conifer({ x, y, s, c, trunk }: { x: number; y: number; s: number; c: [string, string]; trunk: string }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <rect x="-2.5" y="-10" width="5" height="12" fill={trunk} />
      <path d="M0 -44 L20 -8 H-20 Z M0 -62 L16 -28 H-16 Z M0 -78 L11 -48 H-11 Z" fill={c[0]} />
      <path d="M0 -44 L20 -8 H0 Z M0 -62 L16 -28 H0 Z M0 -78 L11 -48 H0 Z" fill={c[1]} />
    </g>
  );
}

export function Lamp({ x, y = 500, lamp, light, glow }: { x: number; y?: number; lamp: string; light: string | null; glow: string }) {
  return (
    <g>
      {light && <circle cx={x} cy={y - 72} r="34" fill={glow} />}
      {light && <ellipse cx={x} cy={y + 4} rx="46" ry="9" fill={glow} />}
      <rect x={x - 1.6} y={y - 70} width="3.2" height="72" fill={lamp} />
      <path d={`M${x - 8} ${y - 70} h16 l-3 -9 h-10 Z`} fill={lamp} />
      <rect x={x - 5} y={y - 70} width="10" height="4" rx="1" fill={light || '#f5f0e0'} opacity={light ? 1 : 0.7} />
    </g>
  );
}

export function Walker({ x, y, s, fill, flip }: { x: number; y: number; s: number; fill: string; flip?: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${flip ? -s : s} ${s})`} fill={fill}>
      <circle cx="0" cy="-34" r="4.5" />
      <path d="M-4 -28 h8 l2 16 h-12 Z" />
      <path d="M-3 -12 l-4 12 h3 l4 -10 Z M3 -12 l3 12 h3 l-3 -12 Z" />
    </g>
  );
}

/** A Mongolian ger, its door to the south (toward us), (x, y) at the middle of its foot. */
export function Ger({ x, y, s, tone, glow, light, snow, smoke = true }: { x: number; y: number; s: number; tone: (c: string) => string; glow: string; light: string | null; snow?: boolean; smoke?: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <ellipse cx="4" cy="1" rx="68" ry="6" fill="#000" opacity=".12" />
      {smoke && <path d="M6 -62 C12 -76 0 -84 8 -98 C14 -108 6 -116 12 -128" stroke={tone('#ffffff')} strokeWidth="6" strokeLinecap="round" fill="none" opacity=".35" />}
      <rect x="4" y="-66" width="4" height="16" fill={tone('#5b5b66')} />
      <path d="M-60 0 V-30 H60 V0 Z" fill={tone('#fbfaf6')} />
      <path d="M22 0 V-30 H60 V0 Z" fill={tone('#dcdfe6')} />
      <path d="M-65 -29 Q-34 -52 -13 -57 H13 Q34 -52 65 -29 Z" fill={tone(snow ? '#ffffff' : '#f2efe7')} />
      <path d="M13 -57 Q34 -52 65 -29 H24 Q20 -48 8 -57 Z" fill={tone('#d5d9e2')} />
      <path d="M-13 -57 Q0 -64 13 -57 Z" fill={tone('#c8503c')} />
      {/* the two rope bands and the patterned edge */}
      <rect x="-60" y="-24" width="120" height="2.6" fill={tone('#c9a873')} /><rect x="-60" y="-11" width="120" height="2.6" fill={tone('#c9a873')} />
      <path d="M-65 -29 H65 v3 H-65 Z" fill={tone('#2f6fb5')} opacity=".85" />
      {light && <ellipse cx="0" cy="-8" rx="42" ry="26" fill={glow} />}
      <rect x="-11" y="-27" width="22" height="27" rx="1.5" fill={tone('#d8742f')} />
      <rect x="-8" y="-24" width="7" height="21" fill={light || tone('#a84c1c')} /><rect x="1" y="-24" width="7" height="21" fill={light || tone('#a84c1c')} />
      {light && <path d="M-9 -58 Q0 -62 9 -58 L6 -56 H-6 Z" fill={light} />}
    </g>
  );
}

/** A Mongolian horse, facing left, (x, y) at its feet. */
export function Horse({ x, y, s, fill, mane, flip, grazing }: { x: number; y: number; s: number; fill: string; mane: string; flip?: boolean; grazing?: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${flip ? -s : s} ${s})`}>
      <path d="M24 -36 C34 -34 35 -20 31 -10 C30 -20 29 -26 23 -30 Z" fill={mane} />
      <path d="M-15 -38 C-6 -41 8 -36 18 -39 C26 -39 28 -30 25 -23 L27 -13 L25 0 H21.5 L22 -12 L17 -20 C8 -17 -4 -17 -11 -19 L-10 -10 L-11 0 H-14.5 L-15 -11 L-18 -21 C-21 -27 -20 -34 -15 -38 Z" fill={fill} />
      <path d="M13 -20 L14 -10 L12 0 H15.4 L18.5 -11 L20 -20 Z M-13 -21 L-19 -11 L-18 0 H-14.6 L-14 -10 L-8 -19 Z" fill={fill} opacity=".72" />
      {grazing
        ? <><path d="M-12 -38 C-22 -34 -29 -22 -31 -12 L-36 -4 C-36 -1 -33 0 -30 -1 L-25 -9 C-22 -17 -16 -22 -12 -24 Z" fill={fill} /><path d="M-13 -39 C-23 -35 -28 -26 -30 -15 C-25 -22 -20 -28 -11 -31 Z" fill={mane} /></>
        : <><path d="M-10 -38 C-17 -42 -20 -50 -22 -56 L-24 -60 L-25 -55 C-31 -52 -36 -46 -38 -43 C-38 -40 -35 -39 -32 -40 L-25 -43 C-24 -34 -20 -27 -14 -24 Z" fill={fill} /><path d="M-23 -57 C-14 -56 -8 -46 -4 -38 L-11 -36 C-14 -44 -18 -50 -23 -52 Z" fill={mane} /></>}
    </g>
  );
}

/** A two-humped camel walking right, (x, y) at its feet. */
export function Camel({ x, y, s, fill, dark, flip, load }: { x: number; y: number; s: number; fill: string; dark: string; flip?: boolean; load?: string }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${flip ? -s : s} ${s})`}>
      <path d="M-22 -36 L-27 -16 L-25 0 H-21 L-21 -16 L-14 -30 Z M18 -34 L24 -17 L21 0 H25 L29 -17 L27 -34 Z" fill={dark} />
      <path d="M-31 -44 C-31 -52 -25 -55 -20 -56 C-18 -66 -12 -71 -8 -70 C-3 -68 -3 -60 0 -57 C3 -60 5 -69 11 -70 C17 -70 19 -61 23 -55 C29 -55 33 -50 36 -46 C41 -44 43 -52 44 -60 C44 -67 47 -72 53 -72 C58 -72 64 -69 65 -65 C65 -62 61 -61 56 -62 C53 -61 53 -55 52 -49 C50 -38 43 -31 33 -31 C22 -28 -14 -27 -24 -31 C-29 -34 -31 -39 -31 -44 Z" fill={fill} />
      <path d="M-26 -34 L-20 -16 L-21 0 H-16.5 L-15 -16 L-10 -31 Z M22 -33 L19 -16 L17 0 H21.5 L24.5 -16 L32 -33 Z" fill={fill} />
      <path d="M-30 -46 C-35 -42 -34 -34 -35 -28 L-32.5 -28 C-31 -34 -31 -38 -29 -42 Z M42 -46 C44 -38 40 -32 36 -30 C41 -29 47 -35 49 -44 Z" fill={dark} />
      <path d="M-17 -63 C-14 -71 -9 -72 -7 -69 C-9 -68 -12 -66 -13 -62 Z M4 -62 C7 -71 12 -72 14 -68 C11 -68 9 -65 8 -61 Z" fill={dark} />
      {load && <path d="M-6 -58 Q0 -51 6 -58 L10 -38 Q0 -34 -10 -38 Z" fill={load} />}
    </g>
  );
}

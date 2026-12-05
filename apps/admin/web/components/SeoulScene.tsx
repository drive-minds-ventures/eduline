// The home screen's focal point: a full-width vector view of Seoul from a Han River park. N Seoul Tower on Namsan,
// the skyline with Lotte World Tower, a bridge over the river, and the riverside walkway with trees, lamps and a
// bench. Four looks follow the clock (morning, afternoon, sunset, night) and the trees follow the season.
// Everything is drawn here: no images to load or license.
import { memo, useMemo } from 'react';
import type { Season } from './Art';

export type ScenePart = 'morning' | 'afternoon' | 'sunset' | 'night';

interface Palette {
  sky: [string, string, string];
  sun: string; sunGlow: string; sunX: number; sunY: number; sunR: number;
  clouds: string | null; stars: boolean;
  far: string; hill: string; hillShade: string;
  tower: string; towerLight: string | null;
  back: string; mid: string; front: string; windows: string | null; windowShare: number;
  river: [string, string]; ripple: string; glint: string;
  bank: string; grass: [string, string]; path: string; pathLine: string;
  trunk: string; lamp: string; glow: string | null; people: string;
}

const P: Record<ScenePart, Palette> = {
  morning: {
    sky: ['#c4dcf6', '#f1dfe3', '#ffd6ad'], sun: '#ffcf70', sunGlow: '#ffe2a8', sunX: 1380, sunY: 210, sunR: 36,
    clouds: '#ffffff', stars: false,
    far: '#c9c9dc', hill: '#98b294', hillShade: '#86a283',
    tower: '#5d6c84', towerLight: null,
    back: '#c2c6da', mid: '#a5abc7', front: '#8a91b3', windows: null, windowShare: 0,
    river: ['#bcd3ea', '#f3dccb'], ripple: '#eaf5fc', glint: '#fff3cf',
    bank: '#b9b2a2', grass: ['#a9d38f', '#8fc376'], path: '#efe5d1', pathLine: '#d9cdb4',
    trunk: '#7d5d45', lamp: '#4a5568', glow: null, people: '#4a5568',
  },
  afternoon: {
    sky: ['#76b9f0', '#a9d5f7', '#e4f3fd'], sun: '#fff4b8', sunGlow: '#fffbe2', sunX: 880, sunY: 92, sunR: 30,
    clouds: '#ffffff', stars: false,
    far: '#a6bcd6', hill: '#78a576', hillShade: '#679567',
    tower: '#4a5a72', towerLight: null,
    back: '#a2b8d4', mid: '#869fc0', front: '#6c86a9', windows: null, windowShare: 0,
    river: ['#5daee0', '#9fd6f2'], ripple: '#d8f0fc', glint: '#ffffff',
    bank: '#b4ad9b', grass: ['#93cd70', '#79ba5a'], path: '#f3e9d2', pathLine: '#ddd0b3',
    trunk: '#715239', lamp: '#3d4757', glow: null, people: '#3d4757',
  },
  sunset: {
    sky: ['#4c4687', '#c96f8c', '#f9ad62'], sun: '#ffb04c', sunGlow: '#ffd08a', sunX: 950, sunY: 316, sunR: 44,
    clouds: '#f4a3a0', stars: false,
    far: '#80628a', hill: '#5f4a70', hillShade: '#523f63',
    tower: '#36294a', towerLight: '#ffcf7a',
    back: '#71547c', mid: '#5a4268', front: '#463354', windows: '#ffd38a', windowShare: 0.16,
    river: ['#e7907a', '#f4b47e'], ripple: '#ffd9a8', glint: '#ffe2a6',
    bank: '#6e5560', grass: ['#5f6a4c', '#4d583e'], path: '#d3b79d', pathLine: '#bfa085',
    trunk: '#3f3036', lamp: '#2e2533', glow: '#ffcf7a', people: '#2e2533',
  },
  night: {
    sky: ['#081131', '#18235a', '#2f3a7a'], sun: '#f6f1cf', sunGlow: '#c9c9e8', sunX: 1360, sunY: 98, sunR: 22,
    clouds: null, stars: true,
    far: '#1c2552', hill: '#161e48', hillShade: '#121a40',
    tower: '#0f1536', towerLight: '#ffd27a',
    back: '#1e2856', mid: '#18214b', front: '#121a3e', windows: '#ffd77a', windowShare: 0.38,
    river: ['#121c4c', '#0b1336'], ripple: '#3a4a8c', glint: '#ffd27a',
    bank: '#262b47', grass: ['#173129', '#112620'], path: '#39415a', pathLine: '#4a5370',
    trunk: '#141a30', lamp: '#0c1026', glow: '#ffd98a', people: '#0c1026',
  },
};

/** Tree canopies: the season in daylight, the time's own tone at sunset and night. */
const CANOPY: Record<Season, [string, string]> = {
  spring: ['#f6b6cd', '#ee9ab8'],
  summer: ['#5ea85a', '#4a9449'],
  autumn: ['#ee9a48', '#d9663a'],
  winter: ['#dfe7f0', '#c9d5e3'],
};
const CANOPY_DIM: Record<'sunset' | 'night', [string, string]> = { sunset: ['#56603f', '#454e33'], night: ['#163226', '#10271d'] };

function rng(seed: number) {
  return () => { seed |= 0; seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
}

const W = 1600, H = 560;
const SHORE = 410;          // where the skyline meets the river
const BANK = 474;           // the near riverbank
const TOWER_X = 1120;

interface Bldg { x: number; w: number; h: number; layer: 0 | 1 | 2; windows: [number, number][] }

/** The skyline, the same every time: low on the left (under the greeting), taller toward the right. */
function skyline(): Bldg[] {
  const r = rng(20261125);
  const out: Bldg[] = [];
  for (const layer of [0, 1, 2] as const) {
    let x = -20 + layer * 13;
    while (x < W + 20) {
      const w = 22 + Math.floor(r() * (layer === 2 ? 34 : 44));
      const k = Math.min(1, Math.max(0, (x - 300) / 900));
      let h = (layer === 0 ? 70 : layer === 1 ? 46 : 26) + k * (layer === 0 ? 110 : layer === 1 ? 80 : 40) + r() * (layer === 0 ? 60 : 44);
      // Keep Namsan and the tower's foot in view
      if (Math.abs(x + w / 2 - TOWER_X) < 230) h = Math.min(h, (layer === 0 ? 70 : layer === 1 ? 54 : 36) * (0.55 + 0.45 * r()));
      // Leave room around Lotte World Tower
      if (Math.abs(x + w / 2 - 1490) < 40 && layer === 0) h = Math.min(h, 80);
      const windows: [number, number][] = [];
      for (let yy = 8; yy < h - 8; yy += 11) for (let xx = 5; xx < w - 6; xx += 9) windows.push([xx, yy]);
      out.push({ x, w, h: Math.round(h), layer, windows });
      x += w + (layer === 2 ? 4 : 2) + Math.floor(r() * 6);
    }
  }
  return out;
}

const STARS = (() => { const r = rng(7); return Array.from({ length: 90 }, () => [r() * W, r() * 300, 0.6 + r() * 1.3, r()] as const); })();
const LIT = (() => { const r = rng(42); return Array.from({ length: 4000 }, () => r()); })();

function Tower({ p, glow }: { p: Palette; glow: string }) {
  const base = 300, top = 92;
  const lit = p.towerLight;
  return (
    <g>
      {lit && <ellipse cx={TOWER_X} cy={146} rx="70" ry="44" fill={glow} />}
      {/* shaft */}
      <path d={`M${TOWER_X - 9} ${base} L${TOWER_X - 6} ${top + 60} L${TOWER_X + 6} ${top + 60} L${TOWER_X + 9} ${base} Z`} fill={p.tower} />
      {/* observatory */}
      <rect x={TOWER_X - 20} y={top + 34} width="40" height="10" rx="4" fill={p.tower} />
      <rect x={TOWER_X - 24} y={top + 44} width="48" height="14" rx="6" fill={p.tower} />
      <rect x={TOWER_X - 17} y={top + 58} width="34" height="6" rx="3" fill={p.tower} />
      {lit && <rect x={TOWER_X - 21} y={top + 48} width="42" height="4" rx="2" fill={lit} opacity=".9" />}
      {/* mast */}
      <rect x={TOWER_X - 3} y={top - 8} width="6" height="44" fill={p.tower} />
      {[0, 1, 2].map((i) => <rect key={i} x={TOWER_X - 2.5} y={top - 6 + i * 12} width="5" height="5" fill={lit ? lit : '#e2574c'} opacity={lit ? 0.9 : 0.85} />)}
      <rect x={TOWER_X - 1} y={top - 40} width="2" height="34" fill={p.tower} />
      {/* foot */}
      <rect x={TOWER_X - 16} y={base - 6} width="32" height="10" rx="2" fill={p.tower} />
    </g>
  );
}

function Lotte({ p }: { p: Palette }) {
  const x = 1490, top = 132;
  return (
    <g>
      <path d={`M${x - 20} ${SHORE} C${x - 16} ${SHORE - 120} ${x - 8} ${top + 60} ${x - 2} ${top} L${x + 2} ${top} C${x + 8} ${top + 60} ${x + 16} ${SHORE - 120} ${x + 20} ${SHORE} Z`} fill={p.back} />
      <path d={`M${x} ${top + 4} C${x + 4} ${top + 60} ${x + 11} ${SHORE - 120} ${x + 14} ${SHORE} L${x + 20} ${SHORE} C${x + 16} ${SHORE - 120} ${x + 8} ${top + 60} ${x + 2} ${top} Z`} fill={p.mid} opacity=".55" />
    </g>
  );
}

function Cloud({ x, y, s, fill }: { x: number; y: number; s: number; fill: string }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`} fill={fill}>
      <ellipse cx="0" cy="0" rx="60" ry="16" />
      <ellipse cx="-22" cy="-10" rx="26" ry="18" />
      <ellipse cx="14" cy="-16" rx="30" ry="22" />
    </g>
  );
}

function Tree({ x, y, s, c, trunk, bare }: { x: number; y: number; s: number; c: [string, string]; trunk: string; bare?: boolean }) {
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

function Lamp({ x, p, glow }: { x: number; p: Palette; glow: string }) {
  const y = 500;
  return (
    <g>
      {p.glow && <circle cx={x} cy={y - 72} r="34" fill={glow} />}
      {p.glow && <ellipse cx={x} cy={y + 4} rx="46" ry="9" fill={glow} />}
      <rect x={x - 1.6} y={y - 70} width="3.2" height="72" fill={p.lamp} />
      <path d={`M${x - 8} ${y - 70} h16 l-3 -9 h-10 Z`} fill={p.lamp} />
      <rect x={x - 5} y={y - 70} width="10" height="4" rx="1" fill={p.glow || '#f5f0e0'} opacity={p.glow ? 1 : 0.7} />
    </g>
  );
}

function Walker({ x, y, s, fill, flip }: { x: number; y: number; s: number; fill: string; flip?: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${flip ? -s : s} ${s})`} fill={fill}>
      <circle cx="0" cy="-34" r="4.5" />
      <path d="M-4 -28 h8 l2 16 h-12 Z" />
      <path d="M-3 -12 l-4 12 h3 l4 -10 Z M3 -12 l3 12 h3 l-3 -12 Z" />
    </g>
  );
}

export const SeoulScene = memo(function SeoulScene({ part, season }: { part: ScenePart; season: Season }) {
  return <><SceneStill part={part} season={season} /><SceneLife part={part} /></>;
});

/** The still picture. It never changes while the page is open, so the browser paints it once. */
const SceneStill = memo(function SceneStill({ part, season }: { part: ScenePart; season: Season }) {
  const p = P[part];
  const blds = useMemo(skyline, []);
  const canopy: [string, string] = part === 'sunset' || part === 'night' ? CANOPY_DIM[part] : CANOPY[season];
  const bare = season === 'winter' && (part === 'morning' || part === 'afternoon');
  let li = 0;
  const layerFill = [p.back, p.mid, p.front];
  const id = `sc-${part}`;
  return (
    <svg className={`scene-svg scene-still scene-svg-${part}`} viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMaxYMax slice" role="img"
      aria-label={`Seoul: N Seoul Tower, the skyline and the Han River from a riverside park (${part})`}>
      <defs>
        <linearGradient id={`${id}-sky`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor={p.sky[0]} /><stop offset=".55" stopColor={p.sky[1]} /><stop offset=".8" stopColor={p.sky[2]} />
        </linearGradient>
        <linearGradient id={`${id}-river`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor={p.river[0]} /><stop offset="1" stopColor={p.river[1]} />
        </linearGradient>
        <radialGradient id={`${id}-sun`}>
          <stop offset="0" stopColor={p.sunGlow} stopOpacity=".9" /><stop offset="1" stopColor={p.sunGlow} stopOpacity="0" />
        </radialGradient>
        <radialGradient id={`${id}-glow`}>
          <stop offset="0" stopColor={p.glow || p.sunGlow} stopOpacity=".55" /><stop offset="1" stopColor={p.glow || p.sunGlow} stopOpacity="0" />
        </radialGradient>
        <mask id={`${id}-moon`}>
          <circle cx={p.sunX} cy={p.sunY} r={p.sunR} fill="#fff" /><circle cx={p.sunX + 9} cy={p.sunY - 6} r={p.sunR * 0.86} fill="#000" />
        </mask>
        <linearGradient id={`${id}-grass`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor={p.grass[0]} /><stop offset="1" stopColor={p.grass[1]} />
        </linearGradient>
      </defs>

      {/* sky */}
      <rect width={W} height={H} fill={`url(#${id}-sky)`} />
      {p.stars && <g>{STARS.map(([x, y, r, t], i) => (i % 6 ? <circle key={i} cx={x} cy={y} r={r} fill="#fff" opacity={0.35 + t * 0.6} /> : null))}</g>}
      <circle cx={p.sunX} cy={p.sunY} r={p.sunR * (part === 'night' ? 3 : 4)} fill={`url(#${id}-sun)`} opacity={part === 'night' ? 0.35 : 1} />
      <circle cx={p.sunX} cy={p.sunY} r={p.sunR} fill={p.sun} mask={part === 'night' ? `url(#${id}-moon)` : undefined} />

      {/* Bukhansan far away, then Namsan with its tower */}
      <path d={`M0 ${SHORE - 40} L120 ${SHORE - 70} L230 ${SHORE - 52} L360 ${SHORE - 96} L470 ${SHORE - 66} L620 ${SHORE - 118} L740 ${SHORE - 80} L860 ${SHORE - 104} L960 ${SHORE - 72} L1300 ${SHORE - 90} L1420 ${SHORE - 140} L1520 ${SHORE - 100} L1600 ${SHORE - 120} V${SHORE} H0 Z`} fill={p.far} opacity=".75" />
      <path d={`M${TOWER_X - 360} ${SHORE} C${TOWER_X - 220} ${SHORE - 70} ${TOWER_X - 90} ${296} ${TOWER_X} ${296} C${TOWER_X + 110} ${296} ${TOWER_X + 230} ${SHORE - 80} ${TOWER_X + 380} ${SHORE} Z`} fill={p.hill} />
      <path d={`M${TOWER_X + 20} 300 C${TOWER_X + 120} 304 ${TOWER_X + 230} ${SHORE - 80} ${TOWER_X + 380} ${SHORE} L${TOWER_X + 120} ${SHORE} Z`} fill={p.hillShade} opacity=".7" />
      <Tower p={p} glow={`url(#${id}-glow)`} />
      <Lotte p={p} />

      {/* skyline, three layers */}
      {blds.map((b, i) => {
        const y = SHORE - b.h;
        const share = p.windows ? p.windowShare * (b.layer === 2 ? 1.2 : 1) : 0;
        return (
          <g key={i}>
            <rect x={b.x} y={y} width={b.w} height={b.h} fill={layerFill[b.layer]} />
            {share > 0 && b.windows.map(([wx, wy], j) => (LIT[(li++) % LIT.length] < share
              ? <rect key={j} x={b.x + wx} y={y + wy} width="3.4" height="4.4" fill={p.windows!} opacity={b.layer === 0 ? 0.55 : 0.85} /> : null))}
          </g>
        );
      })}

      {/* the Han River with a bridge across it */}
      <rect x="0" y={SHORE} width={W} height={BANK - SHORE} fill={`url(#${id}-river)`} />
      <g>
        <rect x="0" y={SHORE + 8} width={W} height="5" fill={layerFill[2]} opacity=".9" />
        {Array.from({ length: 21 }, (_, i) => <rect key={i} x={i * 80 + 30} y={SHORE + 13} width="6" height="12" fill={layerFill[2]} opacity=".8" />)}
        {p.glow && Array.from({ length: 54 }, (_, i) => <circle key={i} cx={i * 30 + 6} cy={SHORE + 8} r="1.5" fill={p.glow!} />)}
      </g>
      <g>
        {/* the sun or moon on the water */}
        {Array.from({ length: 7 }, (_, i) => <rect key={i} x={p.sunX - 30 + (i % 3) * 8 - i * 2} y={SHORE + 30 + i * 5.5} width={60 - i * 5} height="1.8" rx="1" fill={p.glint} opacity={0.7 - i * 0.07} />)}
        {/* the tower and the city on the water */}
        <rect x={TOWER_X - 4} y={SHORE + 28} width="8" height="26" fill={p.tower} opacity=".25" />
        {Array.from({ length: 34 }, (_, i) => {
          const r = LIT[i * 7];
          return <rect key={i} x={(i * 47 + r * 30) % W} y={SHORE + 30 + (i % 5) * 7} width={14 + r * 26} height="1.6" rx="1" fill={p.windows && r > 0.5 ? p.windows : p.ripple} opacity={p.windows ? 0.55 : 0.6} />;
        })}
      </g>

      {/* the park: stone edge, grass, the riverside walkway */}
      <rect x="0" y={BANK} width={W} height="8" fill={p.bank} />
      <rect x="0" y={BANK + 8} width={W} height={H - BANK - 8} fill={`url(#${id}-grass)`} />
      <path d={`M0 ${BANK + 22} C400 ${BANK + 16} 1000 ${BANK + 30} ${W} ${BANK + 20} L${W} ${BANK + 50} C1000 ${BANK + 60} 400 ${BANK + 44} 0 ${BANK + 52} Z`} fill={p.path} />
      <path d={`M0 ${BANK + 37} C400 ${BANK + 30} 1000 ${BANK + 45} ${W} ${BANK + 35}`} stroke={p.pathLine} strokeWidth="2" strokeDasharray="18 14" fill="none" />

      {[220, 520, 820, 1120, 1420].map((x) => <Lamp key={x} x={x} p={p} glow={`url(#${id}-glow)`} />)}
      {/* a bench */}
      <g fill={p.lamp}>
        <rect x="652" y="486" width="62" height="5" rx="2" />
        <rect x="652" y="474" width="62" height="4" rx="2" />
        <rect x="656" y="491" width="4" height="11" /><rect x="706" y="491" width="4" height="11" />
      </g>

      {/* trees in front, framing the view */}
      {[[40, 560, 1.5], [150, 556, 1.15], [1380, 558, 1.25], [1500, 562, 1.6], [1590, 556, 1.1], [900, 552, 0.8], [300, 552, 0.75]].map(([x, y, s], i) => (
        <Tree key={i} x={x} y={y} s={s} c={canopy} trunk={p.trunk} bare={bare} />
      ))}
    </svg>
  );
});

/** The few things that move, on their own thin layer so the still picture is never repainted: clouds drifting,
 *  birds by day, a river cruise boat, people strolling on the walkway, glints on the water, and at night a few
 *  twinkling stars, the tower's beacon and a plane. Only transform and opacity animate (CSS), slowly; it all
 *  pauses when the scene scrolls out of view and stops for reduced motion. */
const SceneLife = memo(function SceneLife({ part }: { part: ScenePart }) {
  const p = P[part];
  const day = part === 'morning' || part === 'afternoon';
  const lit = !!p.windows;
  return (
    <svg className="scene-svg scene-life" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMaxYMax slice" aria-hidden="true">
      {p.clouds && (
        <g opacity={part === 'sunset' ? 0.55 : 0.85}>
          <g className="life-cloud" style={{ animationDuration: '70s' }}><Cloud x={260} y={92} s={1.1} fill={p.clouds} /></g>
          <g className="life-cloud" style={{ animationDuration: '90s', animationDelay: '-30s' }}><Cloud x={700} y={150} s={0.8} fill={p.clouds} /></g>
          <g className="life-cloud" style={{ animationDuration: '80s', animationDelay: '-55s' }}><Cloud x={1300} y={64} s={0.9} fill={p.clouds} /></g>
        </g>
      )}
      {part !== 'night' && (
        <g className="life-birds" fill="none" stroke={day ? '#4a5568' : '#3a2f4d'} strokeWidth="2" strokeLinecap="round" opacity=".7">
          <path d="M0 0 q5 -5 10 0 q5 -5 10 0" />
          <path d="M26 10 q4 -4 8 0 q4 -4 8 0" />
          <path d="M14 -14 q4 -4 8 0 q4 -4 8 0" />
        </g>
      )}
      {p.stars && STARS.map(([x, y, r, t], i) => (i % 6 ? null
        : <circle key={i} cx={x} cy={y} r={r} fill="#fff" className="life-twinkle" style={{ animationDelay: `${-t * 5}s` }} />))}
      {part === 'night' && <g className="life-plane"><circle cx="0" cy="0" r="1.8" fill="#fff" /><circle cx="-5" cy="0" r="1.4" fill="#ff6b6b" className="life-blink" /></g>}
      {lit && <circle cx={TOWER_X} cy={52} r="2.8" fill="#ff6b6b" className="life-blink" />}
      {lit && <circle cx={1490} cy={130} r="2.4" fill="#ff6b6b" className="life-blink" style={{ animationDelay: '-.8s' }} />}

      {/* glints on the river */}
      {[[180, 440], [460, 452], [760, 444], [1010, 458], [1300, 448], [1520, 456]].map(([x, y], i) => (
        <rect key={i} x={x} y={y} width="26" height="1.8" rx="1" fill={p.glint} className="life-glint" style={{ animationDelay: `${-i * 1.3}s` }} />
      ))}
      {/* a Han River cruise boat */}
      <g className="life-boat">
        <path d="M0 0 h86 l-8 9 h-72 Z" fill={part === 'night' ? '#e9eef7' : '#ffffff'} opacity=".95" />
        <rect x="14" y="-11" width="56" height="11" rx="3" fill={part === 'night' ? '#cfd8ea' : '#e6edf7'} />
        {[20, 32, 44, 56].map((x) => <rect key={x} x={x} y="-8" width="8" height="5" rx="1" fill={lit ? '#ffd77a' : '#7fa6cf'} />)}
        <rect x="0" y="9" width="86" height="2" rx="1" fill={p.ripple} opacity=".7" />
      </g>
      {/* people strolling along the walkway */}
      <g className="life-walk" style={{ animationDuration: '140s', animationDelay: '-35s' }}>
        <Walker x={0} y={503} s={0.95} fill={p.people} />
        <Walker x={20} y={505} s={0.85} fill={p.people} />
      </g>
      <g className="life-walk life-walk-back" style={{ animationDuration: '170s', animationDelay: '-60s' }}>
        <Walker x={0} y={510} s={0.9} fill={p.people} flip />
      </g>
    </svg>
  );
});

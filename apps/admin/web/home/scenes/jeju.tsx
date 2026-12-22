// Jeju: Hallasan, Seongsan's crater by the sea, tangerine trees behind a basalt wall, and a dol hareubang.
import { memo } from 'react';
import { GRASS, SKY, Still, W, hills, isDay, rng, rock, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const stones = (() => {
  const r = rng(64), out: { d: string; c: number }[] = [];
  for (let row = 0; row < 3; row++) for (let x = -20 + row * 9; x < W + 20;) {
    const w = 20 + r() * 22, h = 13 + r() * 3, y = 512 - row * 13.5;
    out.push({ d: `M${x + 3} ${y} L${x} ${y - h * 0.6} L${x + w * 0.22} ${y - h} L${x + w * 0.8} ${y - h * 0.94} L${x + w} ${y - h * 0.45} L${x + w - 3} ${y} Z`, c: Math.floor(r() * 3) });
    x += w - 0.5;
  }
  return out;
})();
const flowers = (() => { const r = rng(9); return Array.from({ length: 260 }, () => [r() * W, 428 + r() * 46, r()] as const); })();
const fruit = [[-26, -52], [-12, -70], [4, -58], [18, -72], [28, -50], [-4, -42], [14, -40], [-22, -38], [2, -80]];

function Tangerine({ x, y, s, t, snow }: { x: number; y: number; s: number; t: (c: string) => string; snow: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <path d="M-4 0 C-2 -16 -4 -20 -10 -30 M4 0 C2 -14 6 -22 12 -30" stroke={t('#6b4a34')} strokeWidth="6" fill="none" />
      <circle cx="-20" cy="-46" r="19" fill={t('#2f7a45')} /><circle cx="20" cy="-48" r="21" fill={t('#2a6e3e')} /><circle cx="0" cy="-64" r="25" fill={t('#3a8b50')} /><circle cx="-4" cy="-44" r="19" fill={t('#348049')} />
      {fruit.map(([a, b], i) => <g key={i}><circle cx={a} cy={b} r="5.6" fill={t('#f58a1f')} /><circle cx={a - 1.6} cy={b - 1.8} r="1.6" fill={t('#ffc27a')} /></g>)}
      {snow && <path d="M-22 -72 C-14 -92 14 -94 24 -72 C12 -78 -8 -80 -22 -72 Z" fill={t('#ffffff')} />}
    </g>
  );
}
function Hareubang({ x, y, s, t }: { x: number; y: number; s: number; t: (c: string) => string }) {
  const a = t('#77737a'), b = t('#5b5860'), d = t('#3c3a42'), l = t('#94909a');
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <ellipse cx="4" cy="2" rx="42" ry="6" fill="#000" opacity=".18" />
      <path d="M-30 0 C-36 -34 -34 -62 -26 -74 C-30 -92 -24 -112 -20 -116 H20 C25 -110 30 -92 26 -74 C34 -62 36 -34 30 0 Z" fill={a} />
      <path d="M8 0 C16 -40 14 -90 8 -116 H20 C25 -110 30 -92 26 -74 C34 -62 36 -34 30 0 Z" fill={b} opacity=".75" />
      <path d="M-28 -110 C-28 -116 -20 -118 -20 -120 C-18 -138 18 -138 20 -120 C20 -118 28 -116 28 -110 C16 -106 -16 -106 -28 -110 Z" fill={b} /><path d="M-14 -126 C-8 -134 2 -134 8 -132 C0 -130 -8 -128 -10 -120 Z" fill={l} opacity=".7" />
      <circle cx="-10" cy="-95" r="7.4" fill={l} /><circle cx="11" cy="-95" r="7.4" fill={l} /><circle cx="-10" cy="-94.5" r="4.2" fill={d} /><circle cx="11" cy="-94.5" r="4.2" fill={d} />
      <path d="M-4 -92 L-8 -78 C-4 -74 5 -74 9 -78 L5 -92 Z" fill={l} /><path d="M-9 -70 C-4 -66 5 -66 10 -70" stroke={d} strokeWidth="2.6" fill="none" strokeLinecap="round" />
      <path d="M-31 -52 C-20 -58 -6 -56 6 -50 L5 -42 C-6 -46 -20 -46 -32 -40 Z" fill={l} opacity=".8" /><path d="M31 -34 C20 -38 6 -36 -8 -30 L-6 -22 C6 -28 20 -28 32 -22 Z" fill={l} opacity=".65" />
      {[[-20, -14], [-4, -8], [14, -14], [-16, -64], [20, -60], [0, -104], [22, -6]].map(([u, v]) => <circle key={`${u}${v}`} cx={u} cy={v} r="1.6" fill={d} opacity=".6" />)}
    </g>
  );
}

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], day = isDay(part), snow = season === 'winter', g = GRASS[season];
  const field = season === 'spring' ? '#f6d743' : season === 'autumn' ? '#e6d9c4' : null;
  return (
    <Still part={part} half={half} sun={part === 'morning' ? [520, 268] : part === 'sunset' ? [330, 300] : undefined} label={`Jeju: Hallasan, the sea, a tangerine field and a dol hareubang (${part})`}>
      {({ glow, water }) => (
        <>
          <rect x="0" y="350" width={W} height="80" fill={water} />
          {Array.from({ length: 20 }, (_, i) => <rect key={i} x={(i * 83) % 1000} y={360 + ((i * 19) % 46)} width={22 + (i % 4) * 11} height="1.8" rx="1" fill={p.ripple} opacity=".6" />)}
          {/* Seongsan Ilchulbong */}
          <path d={rock([[560, 372], [574, 330], [588, 296], [602, 300], [616, 288], [634, 298], [652, 286], [672, 296], [690, 288], [708, 298], [724, 290], [740, 312], [762, 348], [800, 372]], 380)} fill={t('#7c8776')} />
          <path d={rock([[602, 300], [616, 288], [634, 298], [652, 286], [672, 296], [690, 288], [708, 298], [724, 290], [712, 312], [660, 318], [610, 312]], 316)} fill={t(snow ? '#e6edf2' : g[0])} opacity=".9" />
          <path d="M724 292 L740 312 L762 348 L800 380 H690 L708 340 Z" fill={t('#5e6a5e')} opacity=".6" /><path d="M590 304 l-6 60 M628 312 l-4 58 M668 316 l2 56" stroke={t('#5e6a5e')} strokeWidth="2.4" opacity=".5" />
          {/* Hallasan, with its small side cones */}
          <path d={hills([[760, 404], [880, 352], [990, 292], [1080, 236], [1130, 196], [1158, 184], [1184, 192], [1212, 182], [1246, 200], [1310, 252], [1420, 312], [1540, 352], [1640, 372]], 440)} fill={t(snow ? '#93a8b8' : season === 'autumn' ? '#a5825c' : '#7199a0')} />
          <path d="M1184 192 C1194 190 1204 182 1212 182 C1226 186 1238 194 1246 200 L1310 252 C1360 286 1390 300 1420 312 L1540 352 L1640 372 V440 H1330 C1300 400 1236 392 1246 344 C1252 306 1206 292 1214 252 C1218 228 1196 214 1184 192 Z" fill={t(snow ? '#768ea2' : season === 'autumn' ? '#85674a' : '#587f8a')} opacity=".6" />
          {(snow || season === 'spring') && <path d="M1080 236 C1104 214 1118 202 1130 196 C1140 188 1150 184 1158 184 C1168 186 1176 192 1184 192 C1194 190 1204 182 1212 182 C1226 186 1238 194 1246 200 L1286 233 L1262 226 L1250 246 L1230 222 L1214 238 L1196 214 L1178 236 L1160 216 L1142 240 L1128 220 L1108 238 Z" fill={t('#ffffff')} opacity={snow ? 1 : 0.7} />}
          <path d={hills([[830, 420], [900, 372], [960, 366], [1040, 416]], 440)} fill={t(snow ? '#dfe8ee' : season === 'autumn' ? '#cda963' : '#8ab87a')} /><path d={hills([[1330, 420], [1400, 360], [1450, 356], [1530, 412]], 440)} fill={t(snow ? '#d3dfe8' : season === 'autumn' ? '#bb9450' : '#76a86b')} />
          <path d={hills([[-20, 432], [240, 416], [520, 408], [820, 398], [1120, 404], [1400, 396], [1620, 404]], 560)} fill={t(g[1])} />
          {/* the field: canola in spring, silver grass in autumn */}
          <path d={hills([[-20, 444], [300, 432], [700, 426], [1100, 424], [1620, 420]], 560)} fill={t(field || g[0])} />
          {field && flowers.map(([x, y, r], i) => (season === 'spring' ? <circle key={i} cx={x} cy={y} r={1.6 + r * 1.6} fill={t(r > 0.5 ? '#ffec7a' : '#dcb21e')} /> : <path key={i} d={`M${x} ${y + 16} q2 -12 ${5 + r * 5} -20`} stroke={t(r > 0.5 ? '#fff8ea' : '#cdb48e')} strokeWidth="2" fill="none" />))}
          {/* a stone house with a roped straw roof */}
          <g transform="translate(880 470)"><path d="M-56 0 V-26 H56 V0 Z" fill={t('#6f6b70')} /><path d="M-68 -24 C-52 -52 -24 -56 0 -56 C24 -56 52 -52 68 -24 Z" fill={t(snow ? '#f4f7fa' : '#cfa660')} /><path d="M-52 -40 H52 M-62 -31 H62 M-34 -52 V-24 M-12 -56 V-24 M12 -56 V-24 M34 -52 V-24" stroke={t('#94713a')} strokeWidth="1.6" opacity=".8" />{p.glow && <ellipse cx="0" cy="-10" rx="44" ry="22" fill={glow} />}<rect x="-14" y="-21" width="28" height="21" fill={p.glow || t('#efe5cf')} /><path d="M0 -21 V0 M-14 -11 H14" stroke={t('#6b4a34')} strokeWidth="2" /></g>
          {[[1040, 474, 0.82], [1128, 482, 0.92], [1462, 480, 0.95], [1552, 488, 1.1], [90, 484, 1.02], [176, 478, 0.8]].map(([x, y, s]) => <Tangerine key={x} x={x} y={y} s={s} t={t} snow={snow} />)}
          <rect x="0" y="484" width={W} height="30" fill={t('#2f2d34')} />
          {stones.map((s, i) => <path key={i} d={s.d} fill={t(['#5b5860', '#6d6a72', '#4b4952'][s.c])} />)}
          {snow && <path d={`M-10 475 ${'a30 5 0 0 1 60 0 '.repeat(27)}`} stroke={t('#ffffff')} strokeWidth="5" fill={t('#ffffff')} strokeLinecap="round" />}
          <rect x="0" y="511" width={W} height="49" fill={t(snow ? '#e9eff4' : g[0])} /><path d={`M0 528 C400 520 1000 538 ${W} 526 V548 C1000 556 400 540 0 550 Z`} fill={t('#d9c7a5')} />
          <Hareubang x={1310} y={534} s={1.12} t={t} />
          {/* a basket of picked tangerines */}
          <g transform="translate(1212 538)"><path d="M-26 -18 H26 L20 0 H-20 Z" fill={t('#b98246')} /><path d="M-24 -12 H24 M-22 -6 H22" stroke={t('#8a5a2c')} strokeWidth="1.6" />{[[-16, -21], [-5, -23], [7, -22], [17, -21], [-10, -29], [2, -31], [12, -29]].map(([a, b]) => <circle key={`${a}`} cx={a} cy={b} r="6.4" fill={t(b < -26 ? '#ff9a33' : '#f07f14')} />)}</g>
          {!day && <ellipse cx="1310" cy="536" rx="70" ry="14" fill={glow} opacity=".5" />}
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[300, 96, 1.2], [780, 130, 0.9], [1430, 90, 0.9], [1190, 250, 0.7]], birds: 'gulls', boat: { y: 386, s: 0.7, kind: 'fishing', between: [330, 520] }, walkers: { y: 540, kind: 'people' }, kites: [[980, 170], [640, 200]],
  glints: [[90, 372], [260, 388], [430, 376], [520, 400], [820, 384]], fireworks: [[480, 130, 54], [900, 120, 60], [1420, 140, 48]], lanterns: [[420, 0.7], [560, 0.6], [760, 0.9], [960, 0.8], [1400, 1]],
};
export default function Jeju(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

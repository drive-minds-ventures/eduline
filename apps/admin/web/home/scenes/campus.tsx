// A Korean university in cherry blossom time: the old stone hall with its tower, steps, a tree-lined walk.
import { memo } from 'react';
import { CANOPY_DIM, GRASS, Lamp, SKY, Still, Tree, W, hills, isDay, rng, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const C = 1130, G = 438; // the hall's middle, and the ground it stands on
const fallen = (() => { const r = rng(404); return Array.from({ length: 150 }, () => [r() * W, 470 + r() * 86, r()] as const); })();
const blocks = (() => { const r = rng(12); return Array.from({ length: 110 }, () => [r(), r(), 8 + r() * 12] as const); })();

function Window({ x, y, w = 13, h = 24, t, light, arch = true }: { x: number; y: number; w?: number; h?: number; t: (c: string) => string; light: string | null; arch?: boolean }) {
  return <g><path d={arch ? `M${x} ${y + h} V${y + w / 2} Q${x + w / 2} ${y - w * 0.3} ${x + w} ${y + w / 2} V${y + h} Z` : `M${x} ${y} h${w} v${h} h-${w} Z`} fill={light || t('#5a6f86')} stroke={t('#f0ebe0')} strokeWidth="2" /><path d={`M${x + w / 2} ${y + 2} V${y + h} M${x} ${y + h * 0.6} H${x + w}`} stroke={t('#f0ebe0')} strokeWidth="1.2" /></g>;
}

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], day = isDay(part), snow = season === 'winter', g = GRASS[season];
  const pink: [string, string] = part === 'night' ? ['#6f4c74', '#553a5f'] : part === 'sunset' ? ['#c97f95', '#a5627f'] : ['#fbc6d8', '#f3a5c0'];
  const leaf: [string, string] = season === 'spring' ? pink : !day ? CANOPY_DIM[part as 'sunset' | 'night'] : season === 'summer' ? ['#67ad5d', '#4f964b'] : season === 'autumn' ? ['#ef9b45', '#d8633a'] : ['#eef3f8', '#d3dfea'];
  const stone = t('#c9bfae'), side = t('#a89d8c'), trim = t('#ece5d6'), roof = t(snow ? '#eef3f7' : '#5d6b73');
  const wing = (x: number, w: number) => (
    <g>
      <rect x={x} y={G - 96} width={w} height="96" fill={stone} />
      {blocks.map(([a, b, l], i) => (i % 2 ? null : <rect key={i} x={x + a * (w - l)} y={G - 92 + Math.floor(b * 14) * 6.6} width={l} height="5" fill={i % 4 ? side : trim} opacity=".28" />))}
      <path d={`M${x - 6} ${G - 96} L${x + 12} ${G - 128} H${x + w - 12} L${x + w + 6} ${G - 96} Z`} fill={roof} /><rect x={x - 6} y={G - 99} width={w + 12} height="5" fill={trim} />
      {Array.from({ length: Math.floor(w / 30) }, (_, i) => <g key={i}><Window x={x + 12 + i * 30} y={G - 84} t={t} light={!day && (i * 7) % 5 < 3 ? p.glow : null} /><Window x={x + 12 + i * 30} y={G - 42} t={t} light={!day && (i * 5) % 4 < 2 ? p.glow : null} arch={false} /></g>)}
      {Array.from({ length: Math.floor(w / 62) }, (_, i) => <path key={i} d={`M${x + 24 + i * 60} ${G - 112} v-9 l9 -9 l9 9 v9 Z`} fill={trim} />)}
      {/* ivy on the corner */}
      {!snow && <path d={`M${x} ${G} V${G - 78} C${x + 10} ${G - 86} ${x + 10} ${G - 62} ${x + 18} ${G - 60} C${x + 12} ${G - 46} ${x + 22} ${G - 34} ${x + 14} ${G - 20} L${x + 18} ${G} Z`} fill={t(season === 'autumn' ? '#b8472f' : '#4f8a50')} opacity=".85" />}
    </g>
  );
  return (
    <Still part={part} half={half} sun={part === 'morning' ? [600, 246] : part === 'sunset' ? [640, 300] : undefined} label={`A Korean university campus with cherry trees (${part})`}>
      {({ glow }) => (
        <>
          <path d={hills([[-20, 392], [180, 350], [380, 368], [620, 318], [840, 336], [1080, 280], [1320, 316], [1500, 270], [1620, 296]], 450)} fill={t(snow ? '#d5dfe8' : season === 'autumn' ? '#c39a63' : '#8fb394')} opacity=".85" />
          {/* other halls among the trees */}
          <g opacity=".9"><rect x="430" y="372" width="150" height="66" fill={t('#c7775a')} /><path d="M424 374 h162 l-14 -16 h-134 Z" fill={roof} />{Array.from({ length: 8 }, (_, i) => <g key={i}><rect x={440 + i * 17} y="384" width="8" height="13" fill={!day && i % 3 ? p.glow! : t('#e9eef3')} /><rect x={440 + i * 17} y="408" width="8" height="13" fill={!day && i % 2 ? p.glow! : t('#e9eef3')} /></g>)}</g>
          <g><rect x="1476" y="318" width="124" height="120" fill={t('#d5dde6')} />{Array.from({ length: 8 }, (_, i) => <path key={i} d={`M1482 ${330 + i * 13} H1600`} stroke={!day && i % 3 ? p.glow! : t('#7f98b5')} strokeWidth="5" strokeDasharray="13 5" opacity=".75" />)}</g>
          {[[380, 0.7], [610, 0.8], [690, 0.95], [1470, 1]].map(([x, s]) => <Tree key={x} x={x} y={G + 2} s={s} c={leaf} trunk={t('#6b4b3e')} bare={snow} />)}
          {wing(C - 254, 190)}{wing(C + 64, 190)}
          {/* the middle: the tower over the arched door */}
          <rect x={C - 64} y={G - 122} width="128" height="122" fill={stone} /><path d={`M${C - 70} ${G - 122} L${C - 40} ${G - 156} H${C + 40} L${C + 70} ${G - 122} Z`} fill={roof} /><rect x={C - 68} y={G - 125} width="136" height="5" fill={trim} />
          <path d={`M${C - 34} ${G} V${G - 212} H${C + 34} V${G} Z`} fill={t('#d6ccba')} /><path d={`M${C + 12} ${G} V${G - 212} H${C + 34} V${G} Z`} fill={side} opacity=".55" />
          {[-34, -17, 0, 17].map((x) => <rect key={x} x={C + x} y={G - 226} width="11" height="15" fill={t('#d6ccba')} />)}<rect x={C - 37} y={G - 214} width="74" height="6" fill={trim} />
          {[-36, 30].map((x) => <path key={x} d={`M${C + x} ${G - 214} v-26 l3 -12 l3 12 v26 Z`} fill={t('#bdb2a0')} />)}
          <path d={`M${C} ${G - 226} V${G - 266}`} stroke={t('#6b6f78')} strokeWidth="2" /><path d={`M${C} ${G - 265} c10 -5 16 4 27 -1 v16 c-11 5 -17 -4 -27 1 Z`} fill={t('#ffffff')} /><circle cx={C + 13} cy={G - 257} r="4" fill={t('#cd2e3a')} /><path d={`M${C + 9} ${G - 257} a4 4 0 0 0 8 0 a2 2 0 0 0 -4 0 a2 2 0 0 1 -4 0 Z`} fill={t('#0047a0')} />
          {p.glow && <circle cx={C} cy={G - 178} r="40" fill={glow} />}<circle cx={C} cy={G - 178} r="15" fill={p.glow || t('#fdfaf2')} stroke={t('#7a6f60')} strokeWidth="3" /><path d={`M${C} ${G - 178} V${G - 188} M${C} ${G - 178} L${C + 7} ${G - 174}`} stroke={t('#4a4438')} strokeWidth="2" strokeLinecap="round" />
          {[-20, 7].map((x) => <Window key={x} x={C + x} y={G - 148} w={13} h={38} t={t} light={p.glow} />)}
          <path d={`M${C - 27} ${G} V${G - 44} Q${C} ${G - 82} ${C + 27} ${G - 44} V${G} Z`} fill={trim} /><path d={`M${C - 19} ${G} V${G - 40} Q${C} ${G - 68} ${C + 19} ${G - 40} V${G} Z`} fill={p.glow || t('#6d4a33')} /><path d={`M${C} ${G - 54} V${G} M${C - 19} ${G - 30} H${C + 19}`} stroke={t('#4a3022')} strokeWidth="2" />
          {/* lawn, steps and the walk down to us */}
          <path d={hills([[-20, 446], [400, 436], [860, G], [1400, G], [1620, 434]], 560)} fill={t(g[0])} />
          {[0, 1, 2, 3].map((i) => <rect key={i} x={C - 62 - i * 9} y={G + i * 6} width={124 + i * 18} height="6" fill={i % 2 ? t('#cfc6b6') : t('#e9e2d4')} />)}
          <path d={`M${C - 80} ${G + 24} H${C + 80} C${C + 60} ${G + 60} ${C - 40} ${G + 70} ${C - 330} 560 H${C - 720} C${C - 330} ${G + 84} ${C - 130} ${G + 60} ${C - 80} ${G + 24} Z`} fill={t(snow ? '#e4e9ee' : '#e6d9c3')} />
          <path d={`M${C + 60} ${G + 46} C${C + 140} ${G + 70} ${C + 330} ${G + 76} ${W} ${G + 72} V${G + 100} C${C + 300} ${G + 106} ${C + 20} ${G + 96} ${C - 60} ${G + 70} Z`} fill={t(snow ? '#e4e9ee' : '#e6d9c3')} />
          {/* a hedge, banners for the festival, and a bench */}
          {[[900, 472], [1330, 470]].map(([x, y]) => <path key={x} d={`M${x} ${y} q6 -14 18 -9 q10 -9 22 0 q12 -8 22 1 q12 -6 18 8 Z`} fill={t(snow ? '#eef3f7' : '#5d9a58')} />)}
          {[740, 1420].map((x, i) => <g key={x}><rect x={x} y={G - 26} width="3" height="92" fill={t('#5b6470')} /><path d={`M${x + 3} ${G - 22} h26 v56 l-13 -8 l-13 8 Z`} fill={t(i ? '#8b1f3a' : '#1f4f8b')} /><path d={`M${x + 10} ${G - 10} h12 M${x + 10} ${G - 2} h12 M${x + 10} ${G + 6} h12`} stroke={t('#ffffff')} strokeWidth="2.4" /></g>)}
          {[640, 960, 1290, 1540].map((x) => <Lamp key={x} x={x} y={514} lamp={t('#4a5568')} light={p.glow} glow={glow} />)}
          <g fill={t('#7a5638')}><rect x="1366" y="516" width="68" height="6" rx="2" /><rect x="1366" y="503" width="68" height="5" rx="2" /><rect x="1371" y="521" width="4" height="13" /><rect x="1425" y="521" width="4" height="13" /></g>
          {/* the cherry trees that frame the view */}
          {[[30, 560, 1.7], [146, 552, 1.25], [262, 540, 0.95], [840, 508, 0.95], [1240, 506, 0.72], [1590, 560, 1.9], [1492, 552, 1.35]].map(([x, y, s]) => (
            <g key={x}><Tree x={x} y={y} s={s} c={leaf} trunk={t('#6b4b3e')} bare={snow} />{season === 'spring' && <g transform={`translate(${x} ${y}) scale(${s})`} fill={part === 'night' ? '#93699a' : part === 'sunset' ? '#e6a3b0' : '#ffe6ee'}>{[[-22, -58], [-8, -76], [10, -62], [22, -52], [2, -48], [-14, -44], [16, -76], [-2, -88]].map(([a, b]) => <circle key={`${a}${b}`} cx={a} cy={b} r="4.2" />)}</g>}</g>
          ))}
          {(season === 'spring' || season === 'autumn') && fallen.map(([x, y, r], i) => <ellipse key={i} cx={x} cy={y} rx={2.6 + r * 1.6} ry="1.5" fill={season === 'spring' ? leaf[i % 2] : t(['#e58b3a', '#cf5a34'][i % 2])} opacity=".85" />)}
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[330, 92, 1.1], [800, 120, 0.9], [1390, 72, 1]], birds: 'flock', walkers: { y: 530, kind: 'people' }, kites: [[860, 170], [1340, 140]], fireworks: [[880, 130, 58], [1360, 110, 56], [660, 190, 42]],
  lanterns: [[560, 0.7], [720, 0.6], [900, 0.9], [1290, 0.8], [1420, 1]],
};
export default function Campus(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

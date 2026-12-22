// The Mongolian steppe: gers by a bend of the river, a herd of horses, an ovoo with its blue khadag.
import { memo } from 'react';
import { Ger, GRASS, Horse, SKY, Still, W, hills, rng, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const tufts = (() => { const r = rng(21); return Array.from({ length: 120 }, () => [r() * W, 452 + r() * 104, 0.6 + r() * 0.9, r()] as const); })();
const COATS = [['#8a4b2a', '#4e2716'], ['#c9995c', '#f0dfc0'], ['#5a3422', '#2c1810'], ['#b0703c', '#5f3319'], ['#e6dccb', '#b9ab95'], ['#6e6a6a', '#36322f']];

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], snow = season === 'winter', g = GRASS[season];
  const herd: [number, number, number, number, boolean, boolean][] = [[700, 452, 0.62, 0, false, true], [752, 446, 0.58, 1, true, false], [806, 456, 0.66, 2, false, true], [868, 449, 0.6, 3, false, false], [640, 460, 0.6, 4, true, true], [580, 448, 0.5, 5, false, true], [926, 460, 0.42, 1, true, true]];
  return (
    <Still part={part} half={half} sun={part === 'sunset' ? [760, 300] : part === 'morning' ? [640, 246] : undefined} label={`The Mongolian steppe: gers, horses and an ovoo (${part})`}>
      {({ glow, water }) => (
        <>
          <path d={hills([[-20, 330], [140, 296], [300, 318], [470, 270], [640, 310], [820, 262], [980, 300], [1160, 236], [1330, 284], [1480, 230], [1620, 262]], 420)} fill={t(snow ? '#dbe5f0' : '#9fb4cf')} opacity=".75" />
          <path d={hills([[-20, 372], [200, 334], [420, 362], [700, 318], [960, 356], [1240, 296], [1450, 330], [1620, 300]], 440)} fill={t(snow ? '#e6eef5' : season === 'autumn' ? '#c0a468' : '#8cb488')} />
          <path d={hills([[1040, 438], [1130, 372], [1240, 300], [1450, 332], [1620, 302]], 440)} fill={t(snow ? '#c9d7e4' : season === 'autumn' ? '#a98a4e' : '#719f72')} opacity=".6" />
          <path d={hills([[-20, 410], [240, 380], [520, 402], [820, 372], [1120, 392], [1380, 360], [1620, 384]], 470)} fill={t(g[1])} />
          <path d={hills([[-20, 428], [300, 412], [700, 426], [1080, 404], [1620, 422]], 560)} fill={t(g[0])} />
          {/* the river winding away */}
          <path d="M1010 412 C930 418 860 420 900 428 C960 440 560 438 470 456 C360 480 250 498 -10 508 V548 C300 530 480 500 580 474 C680 452 1060 444 990 426 C970 420 1000 416 1024 412 Z" fill={snow ? t('#cfe0ee') : water} />
          <path d="M1010 412 C930 418 860 420 900 428 C960 440 560 438 470 456 C360 480 250 498 -10 508" stroke={t(snow ? '#ffffff' : '#d8c99a')} strokeWidth="2.4" fill="none" opacity=".8" />
          {[[90, 520], [220, 508], [360, 488], [470, 474], [560, 458]].map(([x, y]) => <rect key={x} x={x} y={y} width="34" height="1.8" rx="1" fill={p.ripple} opacity=".7" />)}
          {herd.map(([x, y, s, c, flip, graze], i) => <g key={i}><ellipse cx={x} cy={y} rx={30 * s} ry={4 * s} fill="#000" opacity=".12" /><Horse x={x} y={y} s={s} fill={t(COATS[c][0])} mane={t(COATS[c][1])} flip={flip} grazing={graze} /></g>)}
          {/* the ovoo on its rise */}
          <path d={hills([[1010, 420], [1090, 396], [1180, 398], [1260, 424]], 440)} fill={t(g[1])} opacity=".9" />
          <g transform="translate(1130 400)">
            <path d="M-34 0 L-26 -10 L-20 -18 L-10 -24 L0 -32 L10 -25 L20 -17 L28 -8 L34 0 Z" fill={t('#8f8b86')} />
            <path d="M0 -32 L10 -25 L20 -17 L28 -8 L34 0 H8 Z" fill={t('#6d6964')} /><path d="M-22 -8 l8 -5 8 4 -5 6 h-10 Z M4 -10 l9 -4 7 6 -6 5 h-9 Z M-8 -20 l7 -4 6 5 -6 4 Z" fill={t('#aaa59d')} />
            <path d="M0 -30 V-74 M-7 -26 L-15 -58 M7 -26 L16 -60" stroke={t('#6b4a34')} strokeWidth="2.4" />
            <path d="M0 -72 C14 -70 18 -60 32 -62 C26 -52 14 -54 0 -56 Z M-15 -57 C-26 -54 -30 -46 -42 -47 C-34 -38 -24 -42 -12 -46 Z M16 -58 C26 -54 34 -48 44 -50 C36 -40 24 -44 13 -48 Z" fill={t('#3f8fdc')} />
            <path d="M-10 -34 C-2 -30 4 -30 11 -35 L12 -28 C4 -24 -4 -24 -11 -28 Z" fill={t('#5aa5ea')} />
          </g>
          {/* the camp, and horses tied at the line */}
          <Ger x={1210} y={462} s={0.8} tone={t} glow={glow} light={p.glow} snow={snow} />
          <Ger x={1492} y={456} s={0.72} tone={t} glow={glow} light={p.glow} snow={snow} smoke={false} />
          <Ger x={1350} y={486} s={1.16} tone={t} glow={glow} light={p.glow} snow={snow} />
          <g stroke={t('#7a5a3c')} strokeWidth="3"><path d="M1010 476 V446 M1140 482 V452" /><path d="M1010 448 L1140 454" strokeWidth="1.4" /></g>
          <Horse x={1052} y={484} s={0.78} fill={t('#a5673a')} mane={t('#54301c')} /><Horse x={1112} y={488} s={0.8} fill={t('#5a3422')} mane={t('#2c1810')} flip />
          <g fill={t('#d8433f')}><path d="M1050 452 h16 l-2 8 h-12 Z" /></g>
          {/* a cart and dung stack by the big ger */}
          <g transform="translate(1476 500)"><circle cx="-14" cy="-10" r="11" fill="none" stroke={t('#7a4a28')} strokeWidth="3" /><path d="M-25 -10 h22 M-14 -21 v22 M-22 -18 l16 16 M-22 -2 l16 -16" stroke={t('#7a4a28')} strokeWidth="1.4" /><path d="M-38 -22 H30 L56 -8" stroke={t('#8a5a34')} strokeWidth="4" fill="none" /></g>
          {tufts.map(([x, y, s, r], i) => (snow ? (i % 3 ? null : <path key={i} d={`M${x} ${y} l-2 -${7 * s} M${x} ${y} l3 -${8 * s}`} stroke={t('#b9a678')} strokeWidth="1.2" />)
            : r > 0.86 && season !== 'autumn' ? <g key={i}><path d={`M${x} ${y} v-${9 * s}`} stroke={t('#5d9448')} strokeWidth="1.2" /><circle cx={x} cy={y - 10 * s} r={2.4 * s} fill={t(['#f4d34a', '#ffffff', '#c78be0'][i % 3])} /></g>
              : <path key={i} d={`M${x} ${y} l-4 -${8 * s} M${x} ${y} l0 -${11 * s} M${x} ${y} l4 -${8 * s}`} stroke={t(season === 'autumn' ? '#a98343' : '#629a4a')} strokeWidth="1.3" opacity=".7" />))}
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[300, 96, 1.3], [820, 130, 1], [1400, 84, 1.2], [1120, 170, 0.6]], birds: 'flock', eagle: [980, 170], train: { y: 398, s: 0.42, kind: 'steppe' },
  kites: [[1420, 190], [1090, 160]], glints: [[110, 516], [250, 502], [390, 484], [520, 466]], fireworks: [[1300, 130, 60], [1000, 110, 46], [1480, 210, 44]], lanterns: [[760, 0.7], [980, 0.6], [1180, 0.9], [1330, 0.8], [1470, 1]],
};
export default function Steppe(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

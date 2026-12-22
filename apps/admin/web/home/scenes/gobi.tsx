// The Gobi: the singing dunes under Gurvan Saikhan, saxaul, a camel caravan, and a sky full of stars.
import { memo } from 'react';
import { Camel, Ger, SKY, Still, W, hills, rng, rock, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const milky = (() => { const r = rng(1923); return Array.from({ length: 240 }, () => { const k = r(); return [540 + k * 1080 + (r() - 0.5) * 130, 330 - k * 330 + (r() - 0.5) * 120, 0.4 + r() * 1.1, r()] as const; }); })();
const ripples = (() => { const r = rng(31); return Array.from({ length: 34 }, () => [r() * W, 486 + r() * 66, 40 + r() * 90] as const); })();

function Saxaul({ x, y, s, t, snow }: { x: number; y: number; s: number; t: (c: string) => string; snow: boolean }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${s})`}>
      <path d="M0 0 C-4 -12 2 -18 -8 -30 M0 -10 C6 -18 8 -22 18 -30 M-4 -18 C-14 -22 -18 -24 -24 -24" stroke={t('#6d5844')} strokeWidth="4" fill="none" strokeLinecap="round" />
      <g stroke={t(snow ? '#c9d3cf' : '#8a9a5b')} strokeWidth="2" strokeLinecap="round" opacity=".95">{[[-8, -30], [18, -30], [-24, -24], [4, -26], [10, -22], [-16, -28]].map(([a, b]) => <path key={a} d={`M${a} ${b} l-9 -13 M${a} ${b} l-3 -17 M${a} ${b} l4 -16 M${a} ${b} l10 -12`} />)}</g>
    </g>
  );
}

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], snow = season === 'winter';
  const light = part === 'sunset' ? '#e79a5c' : t(snow ? '#f0e6d4' : '#f1cf8b'), lit = part === 'sunset' ? '#c77a4e' : t(snow ? '#e3d3b8' : '#e3b86c'), dark = part === 'sunset' ? '#7c4654' : t(snow ? '#bda98c' : '#b98748');
  return (
    <Still part={part} half={half} sun={part === 'morning' ? [560, 270] : part === 'sunset' ? [690, 306] : undefined} label={`The Gobi: dunes, camels and a wide sky (${part})`}>
      {({ glow }) => (
        <>
          {part === 'night' && milky.map(([x, y, r, k], i) => <circle key={i} cx={x} cy={y} r={r} fill={k > 0.8 ? '#ffe9c4' : '#dfe6ff'} opacity={0.2 + k * 0.6} />)}
          {/* Gurvan Saikhan */}
          <path d={rock([[-20, 372], [90, 340], [150, 352], [260, 312], [330, 336], [430, 300], [520, 330], [640, 306], [760, 340], [900, 316], [1010, 344], [1160, 318], [1300, 346], [1460, 322], [1620, 350]], 420)} fill={t(snow ? '#c9d2e0' : '#a596b2')} opacity=".75" />
          <path d="M260 312 L300 326 L286 372 H226 Z M430 300 L474 316 L452 372 H388 Z M640 306 L684 320 L670 372 H606 Z M900 316 L938 327 L930 372 H872 Z M1160 318 L1200 328 L1186 372 H1130 Z" fill={t('#82759a')} opacity=".4" />
          <path d={hills([[-20, 392], [260, 380], [560, 390], [900, 378], [1620, 386]], 440)} fill={part === 'sunset' ? '#a8705c' : t(snow ? '#e6dcc8' : '#d8bd86')} />
          {/* the great dunes: a lit face and a shaded face meeting on a sharp crest */}
          <path d="M560 440 C700 420 790 356 900 330 C960 318 1000 300 1050 262 C1090 300 1190 340 1270 372 C1340 396 1420 420 1500 440 Z" fill={light} />
          <path d="M1050 262 C1090 300 1190 340 1270 372 C1340 396 1420 420 1500 440 H1010 C1080 400 1100 350 1062 306 C1054 290 1050 276 1050 262 Z" fill={dark} />
          <path d="M1180 446 C1270 420 1310 340 1400 292 C1450 266 1480 246 1510 216 C1540 250 1580 276 1640 296 V446 Z" fill={lit} />
          <path d="M1510 216 C1540 250 1580 276 1640 296 V446 H1470 C1540 392 1560 320 1524 262 C1514 244 1510 230 1510 216 Z" fill={dark} />
          <path d="M260 446 C400 436 470 396 560 384 C620 376 650 362 680 344 C720 372 800 398 900 414 C980 426 1060 438 1140 446 Z" fill={lit} />
          <path d="M680 344 C720 372 800 398 900 414 C980 426 1060 438 1140 446 H660 C720 418 726 384 694 364 C686 356 682 350 680 344 Z" fill={dark} opacity=".85" />
          {snow && <path d="M1050 262 C1030 282 1000 304 960 318 L1000 316 L1040 292 Z M1510 216 C1490 240 1460 262 1420 284 L1470 266 L1506 236 Z M680 344 C660 358 640 368 600 378 L650 372 L680 356 Z" fill={t('#ffffff')} />}
          <g stroke={dark} strokeWidth="1.2" fill="none" opacity=".35"><path d="M900 348 C960 340 1000 322 1036 296 M860 372 C940 366 1010 346 1056 318 M820 398 C920 394 1010 376 1072 350 M1390 316 C1440 296 1480 270 1504 240 M1340 356 C1420 340 1490 306 1528 280 M1300 396 C1400 386 1490 352 1546 318" /></g>
          {/* the plain in front */}
          <path d={hills([[-20, 440], [200, 428], [480, 440], [820, 432], [1160, 444], [1620, 430]], 560)} fill={part === 'sunset' ? '#cf8557' : t(snow ? '#efe6d6' : '#e9c88c')} />
          <path d={hills([[-20, 496], [300, 474], [620, 494], [980, 480], [1300, 500], [1620, 482]], 560)} fill={light} />
          {ripples.map(([x, y, w], i) => <path key={i} d={`M${x} ${y} q${w / 4} -4 ${w / 2} 0 t${w / 2} 0`} stroke={dark} strokeWidth="1.3" fill="none" opacity=".35" />)}
          {[[420, 452, 0.7], [560, 470, 1], [90, 486, 1.15], [1190, 462, 0.8], [1560, 500, 1.3], [250, 520, 1.1]].map(([x, y, s]) => <Saxaul key={x} x={x} y={y} s={s} t={t} snow={snow} />)}
          <Ger x={1290} y={478} s={0.8} tone={t} glow={glow} light={p.glow} snow={snow} />
          <Ger x={1400} y={470} s={0.62} tone={t} glow={glow} light={p.glow} snow={snow} smoke={false} />
          <Camel x={1070} y={488} s={0.74} fill={t('#b98048')} dark={t('#7a4f2c')} flip /><Camel x={1158} y={496} s={0.8} fill={t('#c99258')} dark={t('#85582f')} />
          {/* stones, and dinosaur country's red clay at the edge */}
          {[[700, 540, 9], [724, 543, 6], [1010, 548, 8], [1440, 534, 10], [1462, 538, 6], [330, 545, 7]].map(([x, y, r]) => <path key={x} d={`M${x - r} ${y} q${r * 0.2} -${r * 1.2} ${r} -${r} q${r * 1.1} ${r * 0.2} ${r} ${r} Z`} fill={t('#8d7b70')} />)}
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[380, 84, 0.8], [1240, 120, 0.7]], birds: 'flock', eagle: [860, 160], walkers: { y: 526, kind: 'camels', s: 1.02 }, kites: [[1180, 170], [760, 180]],
  fireworks: [[860, 130, 54], [1240, 110, 60], [620, 190, 40]], lanterns: [[520, 0.7], [700, 0.6], [900, 0.9], [1100, 0.8], [1280, 1]],
};
export default function Gobi(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

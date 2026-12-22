// Ulaanbaatar: the Zaisan memorial on its hill, Bogd Khan mountain behind it, the city along the Tuul river.
import { memo } from 'react';
import { blend, CANOPY_DIM, Conifer, Ger, GRASS, Lamp, SKY, Still, Tree, W, hills, isDay, rng, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const Z = 1130; // the memorial hill
const city = (() => {
  const r = rng(1639), out: { x: number; w: number; h: number; c: number; win: [number, number, boolean][] }[] = [];
  for (let x = 330; x < 1610;) {
    const w = 20 + r() * 34, mid = x > 560 && x < 900 ? 1 : x > 1360 ? 0.8 : 0.45;
    const h = 24 + r() * 74 * mid, win: [number, number, boolean][] = [];
    for (let yy = 7; yy < h - 6; yy += 10) for (let xx = 4; xx < w - 5; xx += 8) win.push([xx, yy, r() < 0.36]);
    out.push({ x, w, h, c: Math.floor(r() * 4), win });
    x += w + 2 + r() * 12;
  }
  return out;
})();
const BLOCK = ['#dfe3ea', '#c6d0dd', '#e8d3bd', '#b7c4d6'];
const forest = (() => { const r = rng(88); return Array.from({ length: 74 }, () => { const x = 560 + r() * 1040; return [x, r(), 0.26 + r() * 0.24] as const; }); })();
/** The top line of Bogd Khan mountain. */
const BOGD: [number, number][] = [[300, 436], [400, 380], [520, 334], [660, 296], [800, 236], [930, 206], [1080, 178], [1220, 192], [1360, 160], [1490, 186], [1640, 168]];
const lineAt = (x: number) => { const i = Math.max(1, BOGD.findIndex((p) => p[0] >= x)); const [a, b] = [BOGD[i - 1], BOGD[i]]; return a[1] + ((x - a[0]) / (b[0] - a[0])) * (b[1] - a[1]); };

function Zaisan({ t, light, glow }: { t: (c: string) => string; light: string | null; glow: string }) {
  const y = 262;
  return (
    <g>
      {light && <ellipse cx={Z} cy={y - 10} rx="120" ry="70" fill={glow} />}
      {/* the stairs up the hill */}
      <path d={`M${Z - 8} ${y + 30} C${Z - 20} ${y + 70} ${Z + 26} ${y + 96} ${Z - 6} ${y + 172} L${Z + 24} ${y + 172} C${Z + 46} ${y + 96} ${Z + 2} ${y + 70} ${Z + 10} ${y + 30} Z`} fill={t('#e9e2d2')} />
      {Array.from({ length: 13 }, (_, i) => <path key={i} d={`M${Z - 20} ${y + 40 + i * 10} h66`} stroke={t('#bfb59d')} strokeWidth="1" opacity=".55" />)}
      {/* platform */}
      <path d={`M${Z - 62} ${y + 32} L${Z - 54} ${y + 22} H${Z + 54} L${Z + 62} ${y + 32} Z`} fill={t('#cfc8b8')} />
      {/* back of the ring, the pillars, then its front with the mosaic */}
      <path d={`M${Z - 56} ${y - 18} A56 13 0 0 1 ${Z + 56} ${y - 18} V${y - 4} A56 13 0 0 0 ${Z - 56} ${y - 4} Z`} fill={t('#b9b2a4')} />
      <path d={`M${Z - 50} ${y - 16} A50 10 0 0 1 ${Z + 50} ${y - 16} V${y - 8} A50 10 0 0 0 ${Z - 50} ${y - 8} Z`} fill={t('#c98b52')} />
      {[-48, -26, 24, 46].map((x) => <rect key={x} x={Z + x} y={y - 8} width="5" height="32" fill={t('#d9d3c6')} />)}
      <path d={`M${Z - 56} ${y - 18} A56 13 0 0 0 ${Z + 56} ${y - 18} V${y - 3} A56 13 0 0 1 ${Z - 56} ${y - 3} Z`} fill={t('#efeadd')} />
      {Array.from({ length: 11 }, (_, i) => { const k = (i - 5) / 5.6; return <rect key={i} x={Z + k * 54 - 3} y={y - 15 + Math.sqrt(1 - k * k) * 13} width="6.4" height="8" fill={t(['#d8433f', '#e8b64a', '#3a77b8'][i % 3])} opacity=".75" />; })}
      {/* the tall banner with its star, and the soldier beside it */}
      <path d={`M${Z - 13} ${y + 22} L${Z - 9} ${y - 104} L${Z + 13} ${y - 112} L${Z + 14} ${y + 22} Z`} fill={t('#f4efe2')} />
      <path d={`M${Z + 3} ${y - 108} L${Z + 13} ${y - 112} L${Z + 14} ${y + 22} H${Z + 4} Z`} fill={t('#cdc5b3')} />
      <path d={`M${Z + 2} ${y - 96} l2.4 5 5.4 .6 -4 3.8 1 5.4 -4.8 -2.7 -4.8 2.7 1 -5.4 -4 -3.8 5.4 -.6 Z`} fill={t('#d8433f')} />
      <g fill={t('#8c8576')}><circle cx={Z - 24} cy={y - 34} r="4.6" /><path d={`M${Z - 31} ${y - 28} h14 l2 24 l1 26 h-19 l1 -26 Z`} /><path d={`M${Z - 18} ${y - 27} L${Z - 8} ${y - 48} l4 2 L${Z - 15} ${y - 18} Z`} /></g>
    </g>
  );
}

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], day = isDay(part), snow = season === 'winter';
  const g = GRASS[season], larch: [string, string] = season === 'autumn' ? ['#e0a63a', '#c6862a'] : snow ? ['#dfe8ea', '#b9cbd0'] : ['#5f9464', '#4a7c52'];
  const leaf: [string, string] = day ? (season === 'spring' ? ['#a5cf72', '#86b858'] : season === 'summer' ? ['#79b85a', '#5e9e45'] : ['#f0c04a', '#dd9a35']) : CANOPY_DIM[part as 'sunset' | 'night'];
  let k = 0;
  return (
    <Still part={part} half={half} sun={part === 'sunset' ? [700, 292] : part === 'morning' ? [560, 250] : undefined} label={`Ulaanbaatar: the Zaisan memorial, Bogd Khan mountain and the city by the Tuul river (${part})`}>
      {({ glow, water }) => (
        <>
          <path d={hills([[-20, 352], [160, 322], [320, 340], [500, 306], [700, 330], [900, 316]], 430)} fill={t(snow ? '#dfe7f1' : '#a9bcd0')} opacity=".7" />
          {/* Bogd Khan: grassy below, dark forest on the north slope we look at */}
          <path d={hills(BOGD, 430)} fill={t(snow ? '#e3ebf2' : season === 'autumn' ? '#b99a5c' : '#7fa277')} />
          <path d={hills(BOGD.map(([x, y], i): [number, number] => [x + 18, y + 14 + (i % 2) * 16]).filter(([x]) => x > 640), 390)} fill={t(snow ? '#a9bcc6' : '#4f7a5c')} opacity=".72" />
          <path d={hills([[900, 420], [1010, 318], [1180, 300], [1330, 246], [1480, 292], [1640, 262]], 430)} fill={t(snow ? '#93aab6' : '#3f684d')} opacity=".55" />
          {forest.map(([x, r, s], i) => <Conifer key={i} x={x} y={lineAt(x) + 34 + r * 88} s={s} c={[t(larch[0]), t(larch[1])]} trunk={t('#6b4a34')} />)}
          {/* the city */}
          {city.map((b, i) => (
            <g key={i}>
              <rect x={b.x} y={428 - b.h} width={b.w} height={b.h} fill={t(BLOCK[b.c])} /><rect x={b.x + b.w * 0.72} y={428 - b.h} width={b.w * 0.28} height={b.h} fill="#1b2a4a" opacity=".1" />
              {b.win.map(([x, y, on]) => (day || on) && <rect key={k++} x={b.x + x} y={428 - b.h + y} width="3.6" height="4.6" fill={day ? t('#8fa3bd') : p.glow!} opacity={day ? 0.5 : 0.85} />)}
            </g>
          ))}
          {/* the Blue Sky tower */}
          <path d="M742 428 V286 C764 292 790 322 800 428 Z" fill={t('#5b9fd6')} /><path d="M742 428 V286 C748 288 752 330 752 428 Z" fill={t('#9ccbee')} />
          {Array.from({ length: 11 }, (_, i) => <path key={i} d={`M743 ${304 + i * 11} H${766 + i * 3}`} stroke={p.glow || t('#d6ebfa')} strokeWidth="1.4" opacity={day ? 0.6 : 0.75} />)}
          <rect x="826" y="318" width="34" height="110" fill={t('#cfd6df')} /><path d="M826 318 h34 l-6 -9 h-22 Z" fill={t('#a9b6c6')} />
          {Array.from({ length: 9 }, (_, i) => <path key={i} d={`M830 ${328 + i * 11} h26`} stroke={p.glow || t('#8fa3bd')} strokeWidth="3" strokeDasharray="4 4" opacity=".7" />)}
          {/* the memorial's own hill */}
          <path d={hills([[850, 446], [950, 392], [1040, 322], [1086, 290], [1176, 290], [1236, 330], [1330, 388], [1460, 440]], 460)} fill={t(g[0])} />
          <path d={hills([[1130, 290], [1176, 290], [1236, 330], [1330, 388], [1460, 440]], 460)} fill={t(g[1])} opacity=".8" />
          <Zaisan t={day ? t : (c) => blend(t(c), '#ffe2ae', part === 'night' ? 0.42 : 0.24)} light={p.glow} glow={glow} />
          {/* a ger district at the edge of town */}
          {[[372, 0.3], [418, 0.26], [462, 0.32], [512, 0.25], [1420, 0.34], [1474, 0.3], [1530, 0.36]].map(([x, s], i) => <Ger key={x} x={x} y={432 + (i % 2) * 5} s={s} tone={t} glow={glow} light={p.glow} snow={snow} smoke={i % 3 === 0} />)}
          {/* the Tuul and its banks */}
          <rect x="0" y="430" width={W} height="130" fill={t(g[0])} />
          <path d={`M0 456 C260 440 470 474 760 458 C1040 442 1290 476 ${W} 452 V496 C1290 512 1040 482 760 498 C470 512 260 482 0 498 Z`} fill={snow ? t('#d5e4ef') : water} />
          <path d={`M0 456 C260 440 470 474 760 458 C1040 442 1290 476 ${W} 452`} stroke={t(snow ? '#ffffff' : '#d9ccae')} strokeWidth="5" fill="none" />
          {Array.from({ length: 22 }, (_, i) => <rect key={i} x={(i * 79) % 1580} y={470 + ((i * 13) % 20)} width={18 + (i % 4) * 9} height="1.6" rx="1" fill={p.ripple} opacity={snow ? 0.35 : 0.65} />)}
          <path d={`M0 498 C260 482 470 512 760 498 C1040 482 1290 512 ${W} 496 V560 H0 Z`} fill={t(g[1])} />
          <path d={`M0 524 C400 514 1000 536 ${W} 520 V542 C1000 556 400 536 0 546 Z`} fill={t(snow ? '#e3e8ee' : '#ece0c6')} />
          {[180, 560, 960, 1340].map((x) => <Lamp key={x} x={x} y={522} lamp={t('#4a5568')} light={p.glow} glow={glow} />)}
          {[[60, 1.25], [118, 0.9], [330, 0.8], [712, 0.9], [1236, 1], [1470, 1.35], [1552, 1.05]].map(([x, s]) => <Tree key={x} x={x} y={556} s={s} c={snow ? [t('#eef3f8'), t('#d5e0ea')] : leaf} trunk={t('#7a5a44')} bare={snow} />)}
          {[[404, 0.8], [1395, 0.95], [860, 0.7]].map(([x, s]) => <Conifer key={x} x={x} y={556} s={s} c={[t(larch[0]), t(larch[1])]} trunk={t('#6b4a34')} />)}
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[320, 90, 1.1], [760, 140, 0.8], [1440, 74, 0.9]], birds: 'flock', walkers: { y: 538, kind: 'people' }, eagle: [900, 150],
  train: { y: 442, s: 0.55, kind: 'steppe', back: true }, kites: [[1300, 150], [660, 200]], glints: [[160, 474], [430, 482], [700, 470], [1010, 484], [1300, 476]],
  fireworks: [[820, 140, 56], [1380, 100, 60], [600, 190, 42]], lanterns: [[560, 0.7], [700, 0.6], [880, 0.9], [1290, 0.8], [1440, 1]], beacons: [[752, 284]],
};
export default function Ulaanbaatar(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

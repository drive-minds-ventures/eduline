// Busan: Haeundae beach, Gwangan bridge across the bay, the towers of Marine City and the beach train.
import { memo } from 'react';
import { SKY, Still, W, hills, isDay, rng, toneOf, type SceneProps } from './kit';
import { Life, type Lanes } from './life';

const SEA = 352, SHORE = 470;
/** The bridge: two towers, the main cable hanging between them, hangers down to the deck. */
const T1 = 690, T2 = 1050, DECK = 318, TOP = 190;
const cable = (x: number) => (x < T1 ? TOP + ((T1 - x) / 190) ** 1.5 * 118 : x > T2 ? TOP + ((x - T2) / 190) ** 1.5 * 118 : TOP + 104 * (1 - ((x - (T1 + T2) / 2) / ((T2 - T1) / 2)) ** 2));
const lit = (() => { const r = rng(5); return Array.from({ length: 700 }, () => r()); })();

function Glass({ x, w, h, t, day, glow, seed, bend = 0 }: { x: number; w: number; h: number; t: (c: string) => string; day: boolean; glow: string | null; seed: number; bend?: number }) {
  const y = SEA + 8 - h;
  const shape = `M${x} ${SEA + 8} C${x + bend} ${y + h * 0.6} ${x + bend} ${y + h * 0.3} ${x + w * 0.18} ${y} L${x + w * 0.9} ${y + 12} C${x + w + bend} ${y + h * 0.35} ${x + w} ${y + h * 0.7} ${x + w} ${SEA + 8} Z`;
  return (
    <g>
      <path d={shape} fill={t('#8fb8d8')} /><path d={`M${x + w * 0.62} ${SEA + 8} L${x + w * 0.62} ${y + 9} L${x + w * 0.9} ${y + 12} C${x + w + bend} ${y + h * 0.35} ${x + w} ${y + h * 0.7} ${x + w} ${SEA + 8} Z`} fill={t('#5d8bb0')} />
      {Array.from({ length: Math.floor(h / 9) - 2 }, (_, i) => day ? <path key={i} d={`M${x + w * 0.1} ${y + 18 + i * 9} H${x + w * 0.92}`} stroke="#fff" strokeWidth="1" opacity=".35" />
        : Array.from({ length: Math.floor(w / 9) - 1 }, (_, j) => lit[(seed + i * 11 + j) % lit.length] < 0.42 && <rect key={`${i}-${j}`} x={x + 7 + j * 9} y={y + 17 + i * 9} width="4.4" height="3.6" fill={glow!} opacity=".85" />))}
    </g>
  );
}

const Picture = memo(function Picture({ part, season, half }: Omit<SceneProps, 'on'>) {
  const t = toneOf(part), p = SKY[part], day = isDay(part), snow = season === 'winter';
  const bridge = part === 'night' ? '#aab8dc' : part === 'sunset' ? '#e9d3df' : t('#eef2f7'), shade = part === 'night' ? '#5d6a99' : t('#aebccb');
  const xs = Array.from({ length: 47 }, (_, i) => 510 + i * 15.4);
  return (
    <Still part={part} half={half} sun={part === 'morning' ? [560, 262] : part === 'sunset' ? [470, 306] : undefined} label={`Busan: Haeundae beach and Gwangan bridge (${part})`}>
      {({ glow, water }) => (
        <>
          <path d={hills([[-20, 346], [120, 322], [260, 334], [420, 306], [560, 322], [760, 300], [960, 330], [1100, 344]], SEA)} fill={t(snow ? '#c5d2de' : '#93abc6')} opacity=".7" />
          <path d={hills([[1080, 350], [1200, 296], [1330, 262], [1470, 284], [1620, 250]], SEA + 8)} fill={t(snow ? '#b7c7c9' : season === 'autumn' ? '#a48a5c' : '#6f9c78')} />
          <rect x="0" y={SEA} width={W} height={SHORE - SEA + 20} fill={water} />
          <rect x="0" y={SEA} width={W} height="2" fill={p.ripple} opacity=".6" />
          {/* Gwangan bridge */}
          <g>
            <path d={`M400 ${DECK + 10} C520 ${DECK} 560 ${DECK} 600 ${DECK} H1150 C1200 ${DECK} 1230 ${DECK + 8} 1270 ${DECK + 14}`} stroke={shade} strokeWidth="11" fill="none" />
            <path d={`M400 ${DECK + 5} C520 ${DECK - 5} 560 ${DECK - 5} 600 ${DECK - 5} H1150 C1200 ${DECK - 5} 1230 ${DECK + 3} 1270 ${DECK + 9}`} stroke={bridge} strokeWidth="4" fill="none" />
            {Array.from({ length: 44 }, (_, i) => <path key={i} d={`M${560 + i * 14} ${DECK - 3} l7 8 l7 -8`} stroke={bridge} strokeWidth="1.2" fill="none" opacity=".7" />)}
            {[440, 500, 560, 1140, 1200, 1250].map((x) => <rect key={x} x={x} y={DECK + 6} width="9" height={SEA - DECK + 4} fill={shade} />)}
            {xs.map((x) => <path key={x} d={`M${x} ${cable(x)} V${DECK - 6}`} stroke={bridge} strokeWidth="1.1" opacity=".75" />)}
            <path d={`M${xs.map((x) => `${x} ${cable(x).toFixed(1)}`).join(' L')}`} stroke={bridge} strokeWidth="3.4" fill="none" />
            {[T1, T2].map((x) => <g key={x}><path d={`M${x - 12} ${SEA + 8} L${x - 8} ${TOP - 12} h5 L${x - 5} ${SEA + 8} Z M${x + 12} ${SEA + 8} L${x + 8} ${TOP - 12} h-5 L${x + 5} ${SEA + 8} Z`} fill={bridge} /><path d={`M${x - 8} ${TOP - 6} h16 v5 h-16 Z M${x - 9} ${TOP + 52} h18 v5 h-18 Z M${x - 20} ${SEA - 2} h40 v14 h-40 Z`} fill={shade} /></g>)}
            {!day && xs.map((x, i) => <circle key={x} cx={x} cy={cable(x)} r="1.9" fill={['#7fd4ff', '#ffd98a', '#ff9ec4'][i % 3]} />)}
            {!day && xs.map((x, i) => <rect key={x} x={x - 3} y={SEA + 12 + (i % 4) * 6} width="10" height="1.8" rx="1" fill={['#7fd4ff', '#ffd98a', '#ff9ec4'][i % 3]} opacity=".55" />)}
          </g>
          {/* Marine City */}
          {[[1236, 34, 118], [1276, 30, 146], [1566, 40, 132], [1530, 32, 96]].map(([x, w, h], i) => <g key={x}><rect x={x} y={SEA + 8 - h} width={w} height={h} fill={t(['#cdd9e6', '#b5c6d8'][i % 2])} />{Array.from({ length: Math.floor(h / 10) - 1 }, (_, j) => <path key={j} d={`M${x + 4} ${SEA + 2 - h + 10 + j * 10} h${w - 8}`} stroke={p.glow || t('#7f98b5')} strokeWidth="3.2" strokeDasharray="4 4" strokeDashoffset={(j * 5) % 8} opacity={day ? 0.45 : 0.7} />)}</g>)}
          <Glass x={1312} w={58} h={206} t={t} day={day} glow={p.glow} seed={3} bend={-9} /><Glass x={1384} w={66} h={262} t={t} day={day} glow={p.glow} seed={51} bend={10} /><Glass x={1466} w={56} h={228} t={t} day={day} glow={p.glow} seed={99} bend={-7} />
          <path d={`M1190 ${SEA + 12} C1300 ${SEA + 2} 1480 ${SEA + 4} ${W} ${SEA - 2} V${SEA + 22} C1480 ${SEA + 26} 1300 ${SEA + 24} 1190 ${SEA + 16} Z`} fill={t('#9a8f80')} />
          {Array.from({ length: 13 }, (_, i) => <circle key={i} cx={1220 + i * 30} cy={SEA + 2 - (i % 2) * 2} r={7 + (i % 3) * 2} fill={t(snow ? '#dfe9ec' : season === 'autumn' ? '#d2944a' : '#5b9a62')} />)}
          {/* light on the water and small waves */}
          {Array.from({ length: 34 }, (_, i) => <rect key={i} x={(i * 131) % 1580} y={SEA + 26 + ((i * 17) % 78)} width={20 + (i % 5) * 10} height="1.8" rx="1" fill={p.ripple} opacity=".55" />)}
          {/* the beach */}
          <path d={`M0 ${SHORE + 6} C240 ${SHORE - 16} 520 ${SHORE + 16} 820 ${SHORE} C1100 ${SHORE - 16} 1360 ${SHORE + 6} ${W} ${SHORE - 18} V560 H0 Z`} fill={t('#d9c398')} />
          <path d={`M0 ${SHORE + 4} C240 ${SHORE - 18} 520 ${SHORE + 14} 820 ${SHORE - 2} C1100 ${SHORE - 18} 1360 ${SHORE + 4} ${W} ${SHORE - 20}`} stroke={part === 'night' ? '#7f8fc4' : '#ffffff'} strokeWidth="6" strokeLinecap="round" fill="none" opacity=".85" />
          <path d={`M0 ${SHORE - 14} C260 ${SHORE - 34} 520 ${SHORE - 4} 800 ${SHORE - 20} C1100 ${SHORE - 36} 1360 ${SHORE - 14} ${W} ${SHORE - 40}`} stroke={part === 'night' ? '#6476b8' : '#ffffff'} strokeWidth="2.6" strokeDasharray="90 40 30 26" fill="none" opacity=".6" />
          <path d={`M0 ${SHORE + 22} C240 ${SHORE} 520 ${SHORE + 32} 820 ${SHORE + 16} C1100 ${SHORE} 1360 ${SHORE + 22} ${W} ${SHORE} V560 H0 Z`} fill={t(snow ? '#f3ead7' : '#f3dfb4')} />
          {/* parasols in the warm months, a lone lifeguard chair in the cold ones */}
          {(season === 'summer' || season === 'spring' ? [[930, 508, '#e4572e'], [1010, 522, '#2f7fb5'], [1120, 506, '#f2b233'], [1240, 520, '#e4572e'], [1350, 508, '#3aa57c'], [1470, 524, '#d8433f'], [520, 520, '#2f7fb5']] as const : [[1180, 512, '#d8433f']] as const).map(([x, y, c]) => (
            <g key={x} transform={`translate(${x} ${y})`}><ellipse cx="10" cy="6" rx="30" ry="4" fill="#000" opacity=".1" /><path d="M0 4 L4 -34" stroke={t('#8a7a66')} strokeWidth="2.4" /><path d="M-24 -26 C-18 -44 14 -52 34 -32 Z" fill={t(c)} /><path d="M-8 -29 C-6 -42 2 -45 6 -45 C10 -43 14 -38 16 -31 Z" fill={t('#fffaf0')} /><path d="M10 4 h26 l8 -8" stroke={t('#fffaf0')} strokeWidth="4" fill="none" strokeLinecap="round" /></g>
          ))}
          {/* a white lighthouse on the breakwater */}
          <path d="M96 372 L230 366 V376 H96 Z" fill={t('#8c8f98')} /><path d="M196 366 L200 318 h14 L218 366 Z" fill={t('#f7f7f4')} /><rect x="198" y="310" width="18" height="8" fill={t('#d8433f')} /><path d="M199 310 L207 301 L215 310 Z" fill={t('#d8433f')} />{p.glow && <circle cx="207" cy="313" r="20" fill={glow} />}
          <path d="M0 552 C300 540 700 560 1100 546 C1300 540 1480 552 1600 544 V560 H0 Z" fill={t('#d2b885')} opacity=".6" />
          {/* the beach train's track */}
          <path d={`M0 551 H${W} M0 557 H${W}`} stroke={t('#8a7f74')} strokeWidth="1.6" /><path d={`M0 554 H${W}`} stroke={t('#8a6a4c')} strokeWidth="7" strokeDasharray="4 12" opacity=".7" />
        </>
      )}
    </Still>
  );
});

const LANES: Lanes = {
  clouds: [[330, 92, 1.1], [860, 120, 0.9], [1180, 66, 1]], birds: 'gulls', boat: { y: 404, s: 0.8, kind: 'sail' }, walkers: { y: 520, kind: 'people' }, train: { y: 548, s: 1.15, kind: 'beach' },
  kites: [[1130, 150], [560, 190]], glints: [[150, 392], [420, 410], [700, 398], [980, 420], [1200, 436], [560, 440]], fireworks: [[870, 130, 66], [760, 90, 46], [1000, 100, 52], [1180, 160, 40]],
  lanterns: [[620, 0.7], [760, 0.6], [900, 0.9], [1120, 0.8], [1240, 1]], beacons: [[T1, TOP - 16], [T2, TOP - 16], [1410, 96]],
};
export default function Busan(p: SceneProps) {
  return <><Picture part={p.part} season={p.season} half={p.half} />{!p.still && <Life part={p.part} on={p.on} lanes={LANES} half={p.half} />}</>;
}

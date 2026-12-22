// What moves in a home picture, on its own thin layer so the still picture is never repainted. Only transform and
// opacity animate (web/css/home.css): each traveller gets its two ends and where it rests when nothing may move.
import { memo, type CSSProperties, type ReactNode } from 'react';
import type { Mover } from '../../prefs/home';
import { Camel, Cloud, H, isDay, SKY, STARS, W, Walker, blend, toneOf, type ScenePart } from './kit';

type Pt = [number, number];
/** Moves in a straight line from `a` to `b`, again and again. */
export function Go({ a, b, rest, s, delay = 0, back, children }: { a: Pt; b: Pt; rest?: Pt; s: number; delay?: number; back?: boolean; children: ReactNode }) {
  const at = rest || [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2];
  const style = { '--x0': `${a[0]}px`, '--y0': `${a[1]}px`, '--x1': `${b[0]}px`, '--y1': `${b[1]}px`, '--rx': `${at[0]}px`, '--ry': `${at[1]}px`, '--d': `${s}s`, '--dl': `${delay}s` } as CSSProperties;
  return <g className={back ? 'mv-go mv-back' : 'mv-go'} style={style}>{children}</g>;
}

export interface Lanes {
  clouds?: [number, number, number][];
  birds?: 'gulls' | 'flock';
  /** `between`: drifts to and fro there instead of crossing the picture (land on the other side). */
  boat?: { y: number; s?: number; kind: 'sail' | 'fishing'; between?: Pt };
  walkers?: { y: number; kind: 'people' | 'camels'; s?: number };
  train?: { y: number; s?: number; kind: 'ktx' | 'steppe' | 'beach'; back?: boolean };
  eagle?: Pt; kites?: Pt[]; fireworks?: [number, number, number][]; lanterns?: Pt[]; glints?: Pt[]; beacons?: Pt[];
}

function Train({ kind, part, back }: { kind: NonNullable<Lanes['train']>['kind']; part: ScenePart; back?: boolean }) {
  const lit = SKY[part].glow;
  const c = kind === 'ktx' ? ['#f4f7fb', '#1f5fae', '#2a3850'] : kind === 'beach' ? ['#e9534f', '#ffffff', '#2f7fb5'] : ['#2f7d4f', '#f2cf4a', '#28483a'];
  const t = (x: string) => (part === 'night' ? blend(x, '#0b1336', 0.45) : part === 'sunset' ? blend(x, '#3d2650', 0.3) : x);
  const cars = kind === 'beach' ? 2 : 6, w = kind === 'beach' ? 58 : 66;
  return (
    <g transform={back ? 'scale(-1 1)' : undefined}>
      {Array.from({ length: cars }, (_, i) => (
        <g key={i} transform={`translate(${-i * (w + 3)} 0)`}>
          {i === 0 && kind === 'ktx' ? <path d={`M0 0 V-16 H${w - 26} C${w - 8} -15 ${w + 6} -6 ${w + 10} 0 Z`} fill={t(c[0])} />
            : <rect x="0" y="-16" width={w} height="16" rx={kind === 'beach' ? 5 : 2.5} fill={t(i === 0 && kind === 'steppe' ? c[2] : c[0])} />}
          <rect x="0" y="-5" width={i === 0 && kind === 'ktx' ? w + 2 : w} height="2.4" fill={t(c[1])} />
          {Array.from({ length: kind === 'beach' ? 4 : 6 }, (_, j) => <rect key={j} x={6 + j * (kind === 'beach' ? 12.5 : 9)} y="-13" width={kind === 'beach' ? 9 : 5.5} height="5.5" rx="1" fill={lit || t('#5b7fa6')} />)}
          {i === 0 && kind === 'ktx' && <path d={`M${w - 22} -13 L${w - 7} -9.5 L${w - 20} -8.5 Z`} fill={t('#24364f')} />}
          <circle cx="12" cy="1.4" r="2.4" fill={t('#2a2f3a')} /><circle cx={w - 12} cy="1.4" r="2.4" fill={t('#2a2f3a')} />
        </g>
      ))}
      {kind === 'steppe' && <path d={`M${w - 12} -17 C${w - 24} -30 ${w - 44} -24 ${w - 60} -34`} stroke="#fff" strokeWidth="6" strokeLinecap="round" opacity=".35" fill="none" />}
    </g>
  );
}

function Eagle({ fill, edge }: { fill: string; edge: string }) {
  const wing = 'M2 -7 C10 -8 17 -17 30 -19 C41 -20 51 -15 60 -5 L51 -8 L57 1 L48 -4 L51 5 L42 -1 L44 7 L35 1 C26 2 15 5 7 10 Z';
  return (
    <g>
      {[1, -1].map((k) => <g key={k} transform={`scale(${k} 1)`}><path d={wing} fill={fill} /><path d="M6 1 C16 -3 24 -8 36 -9 C44 -9 48 -8 52 -7 L42 -4 C30 -3 18 1 8 7 Z" fill={edge} opacity=".6" /></g>)}
      <path d="M0 -13 C4 -13 5 -9 5 -5 C6 2 6 8 5 13 L10 24 L4 22 L0 25 L-4 22 L-10 24 L-5 13 C-6 8 -6 2 -5 -5 C-5 -9 -4 -13 0 -13 Z" fill={fill} />
      <path d="M-7.6 19 L-5 14 H5 L7.6 19 Z" fill={edge} opacity=".8" /><path d="M-1.8 -13 L0 -17 L1.8 -13 Z" fill="#e8b64a" />
    </g>
  );
}

const KITES = [
  // Korean shield kite, and a diamond with a tail
  (k: number) => <g key={k}><rect x="-13" y="-34" width="26" height="34" rx="1" fill="#fffaf0" /><rect x="-13" y="-34" width="26" height="10" fill="#d8433f" /><rect x="-13" y="-10" width="26" height="10" fill="#2a62ad" /><circle cx="0" cy="-17" r="5" fill="#8fc3ea" /></g>,
  (k: number) => <g key={k}><path d="M0 -36 L14 -18 L0 2 L-14 -18 Z" fill="#f2b233" /><path d="M0 -36 L14 -18 H-14 Z" fill="#e4572e" /><path d="M0 -36 V2 M-14 -18 H14" stroke="#7a3412" strokeWidth=".9" /><path d="M0 2 c6 8 -6 12 0 20 c6 8 -6 12 0 20" stroke="#e4572e" strokeWidth="2" fill="none" /></g>,
];
const SPARK = ['#ffd45e', '#ff7b7b', '#8fd0ff', '#b7f08a', '#e6a5ff'];

/** The movers a place doesn't have by itself: eagle, train, kites, lanterns, fireworks. */
export function Extras({ part, on, lanes }: { part: ScenePart; on: Partial<Record<Mover, boolean>>; lanes: Lanes }) {
  const day = isDay(part);
  const { train, eagle, kites, lanterns, fireworks } = lanes;
  return (
    <>
      {on.train && train && (
        <Go a={train.back ? [W + 500, train.y] : [-120, train.y]} b={train.back ? [-120, train.y] : [W + 500, train.y]} rest={[1040, train.y]} s={48} delay={-14}>
          <g transform={`scale(${train.s ?? 1})`}><Train kind={train.kind} part={part} back={train.back} /></g>
        </Go>
      )}
      {on.eagle && eagle && (
        <g transform={`translate(${eagle[0]} ${eagle[1]})`}><g className="mv-soar-x"><g className="mv-soar-y"><g className="mv-tilt">
          <Eagle fill={day ? '#5a3d28' : part === 'sunset' ? '#2c1b30' : '#0a0f26'} edge={day ? '#a87a4c' : '#4a3a5c'} />
        </g></g></g></g>
      )}
      {on.kites && kites?.map(([x, y], i) => (
        <g key={i} transform={`translate(${x} ${y})`}><g className="mv-kite" style={{ animationDelay: `${-i * 2.3}s` }}>
          <path d={`M0 0 Q${-50 - i * 14} ${(H - 70 - y) * 0.5} ${-130 - i * 30} ${H - 70 - y}`} stroke={day ? '#5c6675' : '#c9c4d8'} strokeWidth=".9" fill="none" opacity=".55" />
          {KITES[i % 2](i)}
        </g></g>
      ))}
      {on.lanterns && lanterns?.map(([x, s], i) => (
        <Go key={i} a={[x, 470]} b={[x + 70, -40]} rest={[x + 20, 90 + ((i * 67) % 210)]} s={46 + (i % 4) * 7} delay={-i * 6.1}>
          <g transform={`scale(${s})`}>
            <circle cx="0" cy="-10" r="26" fill="#ffc35a" opacity={day ? 0.12 : 0.22} />
            <path d="M-10 0 C-15 -10 -13 -24 0 -25 C13 -24 15 -10 10 0 Z" fill="#ff9d3c" /><path d="M-5 0 C-8 -10 -6 -22 0 -25 C6 -22 8 -10 5 0 Z" fill="#ffd27a" /><rect x="-7" y="0" width="14" height="2.4" rx="1" fill="#a4521d" />
          </g>
        </Go>
      ))}
      {on.fireworks && fireworks?.map(([x, y, r], i) => (
        <g key={i} transform={`translate(${x} ${y})`}><g className="mv-burst" style={{ animationDelay: `${-i * 1.7}s` }}>
          {Array.from({ length: 18 }, (_, j) => {
            const t = (j / 18) * Math.PI * 2, c = SPARK[(i + (j % 2)) % SPARK.length];
            return <g key={j}><line x1={Math.cos(t) * r * 0.35} y1={Math.sin(t) * r * 0.35} x2={Math.cos(t) * r * 0.86} y2={Math.sin(t) * r * 0.86} stroke={c} strokeWidth="2" strokeLinecap="round" opacity=".75" /><circle cx={Math.cos(t) * r} cy={Math.sin(t) * r} r="2.6" fill={c} /></g>;
          })}
          <circle r="4" fill="#fff" />
        </g></g>
      ))}
    </>
  );
}

const Sail = ({ part }: { part: ScenePart }) => {
  const t = toneOf(part), lit = SKY[part].glow;
  const white = part === 'night' ? '#cfd8ea' : part === 'sunset' ? '#ffe9d6' : '#ffffff';
  return <g><path d="M-30 0 H32 L24 10 H-22 Z" fill={white} /><path d="M-29 3 H30 L28 6 H-26 Z" fill={t('#d8433f')} /><rect x="0" y="-62" width="2" height="62" fill={t('#6b5a48')} /><path d="M4 -60 Q26 -30 30 -5 H4 Z" fill={white} /><path d="M-2 -52 Q-16 -26 -24 -5 H-2 Z" fill={white} opacity=".85" />{lit && <circle cx="1" cy="-63" r="2" fill={lit} />}</g>;
};
const Fishing = ({ part }: { part: ScenePart }) => {
  const t = toneOf(part), lit = SKY[part].glow;
  return <g><path d="M-34 -4 L38 -7 L30 8 H-28 Z" fill={part === 'night' ? '#9fb0cf' : '#f6f8fb'} /><path d="M-32 1 L34 -1 L31 5 H-29 Z" fill={t('#2a6fb0')} /><rect x="-14" y="-20" width="24" height="15" rx="2" fill={part === 'night' ? '#cfd8ea' : '#ffffff'} /><rect x="-10" y="-17" width="7" height="6" fill={lit || '#7fa6cf'} /><rect x="0" y="-17" width="7" height="6" fill={lit || '#7fa6cf'} /><path d="M16 -7 V-34 M16 -32 L34 -8 M16 -32 L-24 -6" stroke={t('#5a5148')} strokeWidth="1.3" fill="none" />
    {lit && [-18, -8, 2, 24].map((x) => <circle key={x} cx={x} cy={x === 24 ? -22 : -24} r="2.6" fill="#fff3c4" />)}</g>;
};

/** The moving layer of the places other than Seoul (which has its own boat and walkway in SeoulScene.tsx). */
export const Life = memo(function Life({ part, on, lanes, half, children }: { part: ScenePart; on: Partial<Record<Mover, boolean>>; lanes: Lanes; half?: boolean; children?: ReactNode }) {
  const p = SKY[part], t = toneOf(part), day = isDay(part);
  const people = day ? '#4a5568' : part === 'sunset' ? '#2e2533' : '#0c1026';
  const { boat, walkers } = lanes;
  return (
    <svg className="scene-svg scene-life" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio={half ? 'xMaxYMid slice' : 'xMaxYMax slice'} aria-hidden="true">
      {p.stars && STARS.map(([x, y, r, k], i) => (i % 6 ? null : <circle key={i} cx={x} cy={y} r={r} fill="#fff" className="life-twinkle" style={{ animationDelay: `${-k * 5}s` }} />))}
      {on.clouds && p.clouds && <g opacity={part === 'sunset' ? 0.55 : 0.85}>{lanes.clouds?.map(([x, y, s], i) => (
        <g key={i} className="life-cloud" style={{ animationDuration: `calc(${70 + i * 10}s * var(--life, 1))`, animationDelay: `${-i * 27}s` }}><Cloud x={x} y={y} s={s} fill={p.clouds!} /></g>))}</g>}
      {on.plane && (
        <Go a={[1650, 60]} b={[-60, 130]} rest={[1180, 70]} s={120} delay={-40}>
          {part === 'night' ? <><circle r="1.8" fill="#fff" /><circle cx="-5" r="1.4" fill="#ff6b6b" className="life-blink" /></>
            : <g opacity=".85"><path d="M14 -.6 H300" stroke="#fff" strokeWidth="2" opacity=".5" /><path d="M-14 0 Q-8 -2.6 8 -2 L14 -7 L16 -7 L13 0 L15 2 L8 1.6 Q-8 2.4 -14 0 Z M-2 0 L8 9 L10 9 L4 0 Z" fill="#fff" /></g>}
        </Go>
      )}
      {on.birds && part !== 'night' && (
        <Go a={[-80, 170]} b={[1700, 95]} rest={[980, 130]} s={55} delay={-18}>
          <g fill="none" stroke={lanes.birds === 'gulls' ? (day ? '#ffffff' : '#ffe3cf') : day ? '#4a5568' : '#3a2f4d'} strokeWidth={lanes.birds === 'gulls' ? 2.8 : 2} strokeLinecap="round" opacity=".85">
            <path d="M0 0 q5 -5 10 0 q5 -5 10 0 M26 10 q4 -4 8 0 q4 -4 8 0 M14 -14 q4 -4 8 0 q4 -4 8 0" />{lanes.birds === 'flock' && <path d="M44 -6 q4 -4 8 0 q4 -4 8 0 M52 16 q4 -4 8 0 q4 -4 8 0" />}
          </g>
        </Go>
      )}
      {lanes.beacons?.map(([x, y], i) => !day && <circle key={i} cx={x} cy={y} r="2.8" fill="#ff6b6b" className="life-blink" style={{ animationDelay: `${-i * 0.8}s` }} />)}
      {lanes.glints?.map(([x, y], i) => <rect key={i} x={x} y={y} width="26" height="1.8" rx="1" fill={p.glint} className="life-glint" style={{ animationDelay: `${-i * 1.3}s` }} />)}
      <Extras part={part} on={on} lanes={lanes} />
      {on.boat && boat && <Go a={[boat.between?.[0] ?? -120, boat.y]} b={[boat.between?.[1] ?? 1700, boat.y]} rest={boat.between ? undefined : [700, boat.y]} back={!!boat.between} s={130} delay={-52}><g transform={`scale(${boat.s ?? 1})`}>{boat.kind === 'sail' ? <Sail part={part} /> : <Fishing part={part} />}</g></Go>}
      {on.walkers && walkers && (walkers.kind === 'people' ? (
        <>
          <Go a={[-60, walkers.y]} b={[1660, walkers.y]} rest={[620, walkers.y]} s={140} delay={-49}><Walker x={0} y={0} s={0.95} fill={people} /><Walker x={20} y={2} s={0.85} fill={people} /></Go>
          <Go a={[1660, walkers.y + 7]} b={[-60, walkers.y + 7]} rest={[1000, walkers.y + 7]} s={170} delay={-60}><Walker x={0} y={0} s={0.9} fill={people} flip /></Go>
        </>
      ) : (
        <Go a={[-420, walkers.y]} b={[1720, walkers.y]} rest={[760, walkers.y]} s={210} delay={-118}>
          <g transform={`scale(${walkers.s ?? 1})`}>
            <Walker x={330} y={2} s={1.15} fill={people} />
            {[260, 165, 70].map((x, i) => <g key={x}><path d={`M${x + 66} -62 Q${x + 78} -48 ${x + (i ? 64 : 68)} -46`} stroke={t('#6b4a2c')} strokeWidth="1.2" fill="none" /><Camel x={x} y={i} s={1} fill={t(['#c08a54', '#b17a45', '#cb9a63'][i])} dark={t('#7d5230')} load={t(['#c8503c', '#2f6fb5', '#d9a02f'][i])} /></g>)}
          </g>
        </Go>
      ))}
      {children}
    </svg>
  );
});

// The home picture dressed up for a holiday: something hanging along the top and something standing in front.
import { memo, type ReactNode } from 'react';
import type { HolidayId, ScenePart } from '../prefs/home';
import { blend, H, SKY, W } from './scenes/kit';

/** A string hanging in even swags across the top, and what hangs on it. */
function Garland({ n = 7, sag = 34, line, hang, from = 0 }: { n?: number; sag?: number; line: string; hang: (i: number) => ReactNode; from?: number }) {
  const w = (W - from) / n, per = 4;
  return (
    <g>
      <path d={`M${from} 0 ${Array.from({ length: n }, () => `q${w / 2} ${sag * 2} ${w} 0`).join(' ')}`} stroke={line} strokeWidth="2" fill="none" />
      {Array.from({ length: n * per }, (_, i) => { const k = ((i % per) + 0.5) / per; return <g key={i} transform={`translate(${from + (Math.floor(i / per) + k) * w} ${sag * 4 * k * (1 - k)})`}>{hang(i)}</g>; })}
    </g>
  );
}
const Bulb = ({ c, i }: { c: string; i: number }) => <g className="mv-glow" style={{ animationDelay: `${-(i % 5) * 0.7}s` }}><circle cy="9" r="13" fill={c} opacity=".28" /><path d="M-2.4 0 h4.8 v4 h-4.8 Z" fill="#3b4a3f" /><path d="M-4 4 C-7 12 -3 17 0 18 C3 17 7 12 4 4 Z" fill={c} /></g>;

function Boov() {
  // Ul boov: odd layers of long cakes, dairy on top, on a low table with a blue khadag and a bowl
  const rows = [118, 96, 76];
  return (
    <g transform="translate(1210 540)">
      <ellipse cx="0" cy="2" rx="128" ry="9" fill="#000" opacity=".16" />
      <path d="M-104 -34 H104 V-20 H-104 Z" fill="#c9502f" /><path d="M-96 -20 L-104 0 H-90 L-80 -20 Z M96 -20 L104 0 H90 L80 -20 Z" fill="#a63d22" /><path d="M-104 -30 H104" stroke="#f0c04a" strokeWidth="2.6" strokeDasharray="10 6" />
      <path d="M-70 -34 C-40 -24 40 -24 70 -34 L78 -8 C60 -2 52 -14 44 -20 C20 -14 -20 -14 -44 -20 C-52 -14 -60 -2 -78 -8 Z" fill="#4d9fe6" /><path d="M-60 -31 C-30 -23 30 -23 60 -31" stroke="#a8d4f7" strokeWidth="1.6" fill="none" />
      {rows.map((w, r) => <g key={r} transform={`translate(0 ${-34 - r * 17})`}>{Array.from({ length: 5 }, (_, i) => <g key={i}><rect x={-w / 2 + (i * w) / 5} y="-17" width={w / 5 + 2} height="16" rx="7" fill={i % 2 ? '#d9a25c' : '#e6b673'} /><path d={`M${-w / 2 + (i * w) / 5 + 5} -9 h${w / 5 - 8}`} stroke="#b97f3e" strokeWidth="2" strokeLinecap="round" /></g>)}</g>)}
      <g transform="translate(0 -85)"><path d="M-32 0 C-30 -12 30 -12 32 0 Z" fill="#fffaf0" />{[[-18, -10], [-6, -13], [7, -12], [18, -9], [0, -20]].map(([x, y], i) => <rect key={i} x={x - 7} y={y - 5} width="14" height="9" rx="2.4" fill={i % 2 ? '#fff' : '#f7ecd2'} stroke="#e5d6b3" strokeWidth=".8" />)}<circle cx="10" cy="-19" r="3.4" fill="#d8433f" /><circle cx="-12" cy="-17" r="3" fill="#f0c04a" /></g>
      <g transform="translate(78 -34)"><path d="M-17 -14 H17 C16 -4 10 0 0 0 C-10 0 -16 -4 -17 -14 Z" fill="#e8edf4" /><path d="M-17 -14 H17 L15.4 -9 H-15.4 Z" fill="#c8a24c" /><ellipse cx="0" cy="-14" rx="17" ry="3.6" fill="#fff" /></g>
    </g>
  );
}
const Pouch = ({ c, i }: { c: string; i: number }) => <g className="mv-swing" style={{ animationDelay: `${-(i % 6) * 0.6}s` }}><path d="M0 0 V10" stroke="#8a5a2c" strokeWidth="1.6" /><path d="M-9 11 H9 L6 17 C18 22 17 42 0 42 C-17 42 -18 22 -6 17 Z" fill={c} /><path d="M-7 17 H7" stroke="#ffe08a" strokeWidth="3" strokeLinecap="round" /><circle cy="30" r="6" fill="#ffe08a" /><path d="M-3 30 H3 M0 27 V33" stroke={c} strokeWidth="1.6" /><path d="M0 42 V52 M-2.4 45 V53 M2.4 45 V53" stroke="#ffe08a" strokeWidth="1.4" /></g>;

function Tug({ x, s }: { x: number; s: number }) {
  // One of the nine white horsehair banners
  return (
    <g transform={`translate(${x} 540) scale(${s})`}>
      <path d="M0 0 V-168" stroke="#8a4b2a" strokeWidth="5" /><path d="M0 -196 L6 -178 L0 -168 L-6 -178 Z" fill="#f0c04a" /><ellipse cx="0" cy="-164" rx="19" ry="5" fill="#e8b64a" /><ellipse cx="0" cy="-166" rx="19" ry="4" fill="#ffe08a" />
      <path d="M-18 -162 C-26 -132 -20 -112 -15 -92 L-10 -104 L-7 -84 L-2 -101 L3 -82 L7 -102 L12 -88 C20 -112 26 -134 18 -162 Z" fill="#fdfbf5" /><path d="M-10 -158 V-112 M-2 -158 V-108 M7 -158 V-112" stroke="#d9d2c0" strokeWidth="1.6" />
    </g>
  );
}
function Balloon({ x, y, c, i }: { x: number; y: number; c: string; i: number }) {
  return <g transform={`translate(${x} ${y})`}><g className="mv-kite" style={{ animationDelay: `${-i * 1.3}s` }}><path d="M0 0 C6 50 -10 90 2 150" stroke="#fff" strokeWidth="1.4" fill="none" opacity=".7" /><path d="M0 0 C-26 -10 -32 -58 0 -60 C32 -58 26 -10 0 0 Z M-4 5 L0 -1 L4 5 Z" fill={c} /><ellipse cx="-10" cy="-42" rx="5" ry="9" fill="#fff" opacity=".45" transform="rotate(18 -10 -42)" /></g></g>;
}

const PENNANT = ['#2a66b8', '#d8433f', '#f0b429'];
const PASTEL = ['#ff9eb5', '#8fd0ff', '#ffe08a', '#b7e6a5', '#cdb4ff'];
const LIGHTS = ['#ff6b5e', '#ffd45e', '#5fd08a', '#6bb8ff'];

export const Dress = memo(function Dress({ holiday, part, half, year }: { holiday: HolidayId; part: ScenePart; half?: boolean; year: number }) {
  const lit = !!SKY[part].glow;
  const cord = part === 'night' ? '#c9d2ee' : '#6b5a48';
  const flag = (c: string) => <path d="M-15 0 H15 L0 30 Z" fill={part === 'night' ? blend(c, '#0b1336', 0.25) : c} />;
  let top: ReactNode = null, front: ReactNode = null;
  if (holiday === 'tsagaanSar') {
    top = <Garland n={6} sag={30} line="#3a86d4" hang={(i) => <path className="mv-swing" style={{ animationDelay: `${-i * 0.4}s` }} d="M-10 -2 H10 L8 34 L4 28 L0 38 L-4 28 L-8 34 Z" fill={i % 2 ? '#8cc6f5' : '#4d9fe6'} />} />;
    front = <Boov />;
  } else if (holiday === 'seollal') {
    top = <Garland n={6} sag={26} line={cord} hang={(i) => (i % 2 ? <Pouch i={i} c={['#d8433f', '#2a66b8', '#8b3fa8', '#2f8f6b'][(i >> 1) % 4]} /> : null)} />;
  } else if (holiday === 'naadam') {
    top = <Garland line={cord} hang={(i) => flag(PENNANT[i % 3])} />;
    front = <>{[1010, 1066, 1122, 1178, 1240, 1302, 1358, 1414, 1470].map((x, i) => <Tug key={x} x={x} s={i === 4 ? 1.06 : 0.66 + (4 - Math.abs(4 - i)) * 0.05} />)}</>;
  } else if (holiday === 'chuseok') {
    top = (
      <g>
        <circle cx="1130" cy="150" r="150" fill="#ffe9ae" opacity=".25" /><circle cx="1130" cy="150" r="82" fill="#fff3cc" /><circle cx="1130" cy="150" r="82" fill="#ffd978" opacity=".35" />
        <g fill="#e2b75c" opacity=".7"><path d="M1096 176 C1090 156 1104 146 1112 146 L1106 120 C1106 114 1112 114 1114 120 L1119 140 L1122 118 C1124 112 1130 114 1129 120 L1126 144 C1134 150 1134 160 1128 164 C1138 170 1138 186 1126 188 H1104 C1096 186 1096 180 1096 176 Z" /><path d="M1144 190 L1147 166 H1171 L1174 190 Z M1156 164 L1141 130 L1146 128 L1161 163 Z" /></g>
        <path d="M1600 20 C1540 34 1480 28 1420 66 M1516 32 C1500 50 1492 60 1486 84 M1460 48 C1444 44 1430 40 1412 42" stroke="#6b4a34" strokeWidth="6" fill="none" strokeLinecap="round" />
        {[[1484, 96], [1418, 82], [1408, 54], [1546, 58]].map(([x, y]) => <g key={x} transform={`translate(${x} ${y})`}><circle r="17" cy="10" fill="#f07f1c" /><circle r="5" cx="-6" cy="4" fill="#ffb066" opacity=".8" /><path d="M-10 -4 L0 -8 L10 -4 L4 1 L0 5 L-4 1 Z" fill="#5d7a3a" /></g>)}
      </g>
    );
    front = <g transform="translate(1210 540)"><ellipse cx="0" cy="0" rx="96" ry="8" fill="#000" opacity=".16" /><path d="M-84 -20 H84 C78 -6 40 0 0 0 C-40 0 -78 -6 -84 -20 Z" fill="#7a4a28" /><ellipse cx="0" cy="-20" rx="84" ry="9" fill="#9a6236" />{[[-48, -28, '#f7f2e6'], [-20, -32, '#9fc487'], [10, -30, '#f3b4c4'], [40, -28, '#f7f2e6'], [-34, -46, '#f3b4c4'], [-4, -50, '#f7f2e6'], [26, -46, '#9fc487'], [-2, -66, '#e9c25c']].map(([x, y, c]) => <g key={`${x}`} transform={`translate(${x} ${y})`}><path d="M-19 6 C-17 -14 17 -14 19 6 C10 13 -10 13 -19 6 Z" fill={c as string} /><path d="M-15 1 C-6 -6 6 -6 15 1" stroke="#000" strokeWidth="1.2" fill="none" opacity=".18" /></g>)}</g>;
  } else if (holiday === 'christmas' || holiday === 'newYear') {
    top = <Garland n={7} sag={26} line="#3b4a3f" hang={(i) => <Bulb i={i} c={holiday === 'newYear' ? ['#ffe08a', '#ffffff'][i % 2] : LIGHTS[i % 4]} />} />;
    front = holiday === 'christmas' ? (
      <g transform="translate(1220 544)">
        {lit && <ellipse cx="0" cy="-90" rx="150" ry="120" fill="#ffd98a" opacity=".14" />}<ellipse cx="0" cy="0" rx="92" ry="9" fill="#000" opacity=".16" /><rect x="-9" y="-26" width="18" height="26" fill="#7a5236" />
        <path d="M0 -112 L78 -22 H-78 Z" fill="#2f7a4d" /><path d="M0 -158 L62 -72 H-62 Z" fill="#358656" /><path d="M0 -198 L44 -122 H-44 Z" fill="#3e9562" /><path d="M0 -112 L78 -22 H0 Z M0 -158 L62 -72 H0 Z M0 -198 L44 -122 H0 Z" fill="#1f5c39" opacity=".3" />
        <path d="M-58 -46 Q0 -20 56 -48 M-44 -88 Q0 -66 44 -90 M-30 -134 Q0 -118 30 -136" stroke="#ffe08a" strokeWidth="2.4" fill="none" />
        {[[-44, -34], [-14, -30], [22, -34], [52, -34], [-32, -78], [4, -70], [36, -80], [-16, -122], [16, -126]].map(([x, y], i) => <g key={`${x}${y}`} transform={`translate(${x} ${y})`}><g className="mv-glow" style={{ animationDelay: `${-i * 0.6}s` }}><circle r="6" fill={LIGHTS[i % 4]} /><circle r="1.8" cx="-2" cy="-2" fill="#fff" opacity=".8" /></g></g>)}
        <path d="M0 -220 l5.4 12 13 1.4 -9.6 8.8 2.6 12.8 -11.4 -6.4 -11.4 6.4 2.6 -12.8 -9.6 -8.8 13 -1.4 Z" fill="#ffd45e" />
        {[[-86, 34, '#d8433f', '#ffe08a'], [66, 40, '#2a66b8', '#ffffff'], [104, 26, '#f0b429', '#d8433f']].map(([x, w, c, r]) => <g key={x as number} transform={`translate(${x} 0)`}><rect y={-(w as number) * 0.8} width={w as number} height={(w as number) * 0.8} rx="2" fill={c as string} /><path d={`M${(w as number) / 2} ${-(w as number) * 0.8} V0 M0 ${-(w as number) * 0.45} H${w}`} stroke={r as string} strokeWidth="4" /></g>)}
      </g>
    ) : (
      <g transform="translate(1210 530)" textAnchor="middle" fontWeight="800" fontSize="128" letterSpacing="-2" style={{ fontFamily: 'var(--font)' }}><text y="6" fill="#7a4a12" opacity=".35">{year}</text><text fill="#ffd45e" stroke="#fff6da" strokeWidth="2.4">{year}</text></g>
    );
  } else if (holiday === 'birthday') {
    top = <Garland line={cord} hang={(i) => flag(PASTEL[i % 5])} />;
    front = (
      <>
        {[[1010, 260, 0], [1060, 210, 1], [1380, 230, 2], [1436, 280, 3], [1330, 180, 4]].map(([x, y, i]) => <Balloon key={x} x={x} y={y} i={i} c={PASTEL[i]} />)}
        <g transform="translate(1200 542)"><ellipse cx="0" cy="0" rx="118" ry="9" fill="#000" opacity=".16" /><ellipse cx="0" cy="-8" rx="106" ry="9" fill="#f3f5f9" /><path d="M-82 -58 H82 V-10 C50 -2 -50 -2 -82 -10 Z" fill="#f7c9d6" /><path d="M-82 -58 H82 V-46 C74 -34 66 -46 56 -44 C46 -32 38 -46 28 -44 C16 -30 6 -46 -4 -44 C-14 -32 -24 -46 -34 -44 C-46 -30 -54 -46 -64 -44 C-72 -34 -78 -40 -82 -46 Z" fill="#fffaf2" /><path d="M-54 -98 H54 V-58 H-54 Z" fill="#fbe3ea" /><path d="M-54 -98 H54 V-88 C46 -78 38 -90 28 -88 C18 -76 8 -90 0 -88 C-10 -78 -20 -90 -28 -88 C-38 -78 -48 -84 -54 -88 Z" fill="#ff9eb5" />
          {[-32, -11, 11, 32].map((x, i) => <g key={x}><rect x={x - 2.6} y="-124" width="5.2" height="27" rx="1.6" fill={PASTEL[i + 1]} /><g transform={`translate(${x} -126)`}><g className="mv-glow" style={{ animationDelay: `${-i * 0.5}s` }}><circle r="12" cy="-6" fill="#ffd45e" opacity=".3" /><path d="M0 0 C-6 -5 -2 -11 0 -16 C3 -11 6 -5 0 0 Z" fill="#ff9d3c" /></g></g></g>)}
          {[-60, -30, 0, 30, 60].map((x, i) => <circle key={x} cx={x} cy="-24" r="5" fill={PASTEL[(i + 2) % 5]} />)}</g>
      </>
    );
  }
  return (
    <>
      <svg className="scene-svg scene-life scene-dress" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio={half ? 'xMaxYMid slice' : 'xMaxYMax slice'} aria-hidden="true">{front}</svg>
      <svg className="scene-svg scene-life scene-dress" viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="xMaxYMin slice" aria-hidden="true">{top}</svg>
    </>
  );
});

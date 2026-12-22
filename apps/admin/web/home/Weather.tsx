// Weather over the home picture. Each layer is one tile of drops or flakes repeated across, and the whole layer slides
// by exactly one tile, so there is nothing to redraw: the browser only moves it.
import { memo, useId } from 'react';
import { rng } from './scenes/kit';
import type { Weather } from '../prefs/home';

const LAYERS = [0, 1, 2];
const seeded = (seed: number, n: number) => { const r = rng(seed); return Array.from({ length: n }, () => [r(), r(), r(), r()] as const); };
const FLAKES = LAYERS.map((i) => seeded(11 + i, 15 - i * 2));
const DROPS = LAYERS.map((i) => seeded(31 + i, 6));
const PETALS = LAYERS.map((i) => seeded(51 + i, 6));

function Layer({ kind, i }: { kind: 'snow' | 'rain' | 'petals'; i: number }) {
  const id = `w${useId().replace(/[^\w-]/g, '')}`;
  const [w, h] = kind === 'snow' ? [[360, 420], [290, 340], [230, 270]][i] : kind === 'rain' ? [[130, 620], [104, 520], [88, 460]][i] : [[460, 520], [380, 430], [300, 350]][i];
  return (
    <div className={`wx-${kind} wx-layer`} style={{ '--w': `${w}px`, '--h': `${h}px`, '--n': i } as React.CSSProperties}>
      <svg width="100%" height="100%"><defs><pattern id={id} width={w} height={h} patternUnits="userSpaceOnUse">
        {kind === 'snow' && FLAKES[i].map(([x, y, s, o], k) => <circle key={k} cx={6 + x * (w - 12)} cy={6 + y * (h - 12)} r={[2.4, 1.8, 1.3][i] + s * 1.5} fill="#fff" opacity={0.6 + o * 0.4} />)}
        {kind === 'rain' && DROPS[i].map(([x, y, s, o], k) => { const l = 20 + s * 18, a = 8 + x * (w - 16), b = 4 + y * (h - l - 8); return <path key={k} d={`M${a} ${b} l${(-l * w) / h} ${l}`} stroke="#dbe9f8" strokeWidth={[1.8, 1.4, 1][i]} strokeLinecap="round" opacity={0.4 + o * 0.35} />; })}
        {kind === 'petals' && PETALS[i].map(([x, y, s, o], k) => <path key={k} transform={`translate(${12 + x * (w - 24)} ${12 + y * (h - 24)}) rotate(${s * 360}) scale(${[1.25, 1, 0.75][i]})`} d="M0 -6 C5 -6 7 1 0 7 C-7 1 -5 -6 0 -6 Z M0 -6 L1.6 -3.4" fill={o > 0.5 ? '#ffd9e6' : '#f9b3cb'} opacity=".92" />)}
      </pattern></defs><rect width="100%" height="100%" fill={`url(#${id})`} /></svg>
    </div>
  );
}

const CURTAINS = ['M0 60 C180 10 300 130 520 70 C760 6 900 150 1140 80 C1330 26 1460 110 1600 60 V300 C1440 330 1300 250 1120 300 C900 356 760 240 520 300 C320 346 180 260 0 310 Z',
  'M0 120 C240 60 380 180 620 110 C880 40 1040 190 1260 120 C1420 74 1520 150 1600 130 V260 C1500 290 1400 220 1240 270 C1020 330 880 210 620 260 C400 300 220 220 0 260 Z'];
function Aurora() {
  const id = `a${useId().replace(/[^\w-]/g, '')}`;
  return (
    <svg className="wx-aurora" viewBox="0 0 1600 560" preserveAspectRatio="none">
      <defs>
        <linearGradient id={`${id}0`} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor="#8c6cf0" stopOpacity="0" /><stop offset=".25" stopColor="#7d7cf4" stopOpacity=".5" /><stop offset=".6" stopColor="#43e0a0" stopOpacity=".6" /><stop offset="1" stopColor="#43e0a0" stopOpacity="0" /></linearGradient>
        <linearGradient id={`${id}1`} x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor="#5ef0c0" stopOpacity="0" /><stop offset=".5" stopColor="#7cf7b4" stopOpacity=".55" /><stop offset="1" stopColor="#35b8c9" stopOpacity="0" /></linearGradient>
      </defs>
      {CURTAINS.map((d, i) => <g key={i} className={`wx-curtain wx-curtain-${i}`}><path d={d} fill={`url(#${id}${i})`} /></g>)}
    </svg>
  );
}

export const WeatherLayer = memo(function WeatherLayer({ kind, grey }: { kind: Weather; grey?: boolean }) {
  if (kind === 'none' && !grey) return null;
  return (
    <div className="wx" aria-hidden>
      {(grey || kind === 'rain') && <div className="wx-grey" />}
      {(kind === 'snow' || kind === 'rain' || kind === 'petals') && LAYERS.map((i) => <Layer key={i} kind={kind} i={i} />)}
      {kind === 'fog' && LAYERS.map((i) => <div key={i} className="wx-fog" style={{ '--n': i } as React.CSSProperties} />)}
      {kind === 'aurora' && <Aurora />}
    </div>
  );
});

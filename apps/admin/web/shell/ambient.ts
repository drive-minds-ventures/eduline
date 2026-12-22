// Background sound: rain, a café, the Han River. Made of filtered noise, starts only from a button, stops from anywhere.
import { useSyncExternalStore } from 'react';
import type { Ambient } from '../prefs/fun';
import { audio, level } from './sound';

export const AMBIENTS: Ambient[] = ['rain', 'cafe', 'river'];
let now: { kind: Ambient; out: GainNode; stop: () => void } | null = null;
const heard = new Set<() => void>();
const tell = () => heard.forEach((f) => f());

function noise(a: AudioContext, brown: boolean) {
  const b = a.createBuffer(2, a.sampleRate * 6, a.sampleRate);
  for (let c = 0; c < 2; c++) {
    const d = b.getChannelData(c); let last = 0;
    for (let i = 0; i < d.length; i++) { const w = Math.random() * 2 - 1; last = brown ? (last + 0.02 * w) / 1.02 : w; d[i] = brown ? last * 3.2 : w * 0.5; }
    // The end runs into the beginning, so the loop has no click
    const n = Math.floor(a.sampleRate * 0.4); for (let i = 0; i < n; i++) { const k = i / n; d[d.length - n + i] = d[d.length - n + i] * (1 - k) + d[i] * k; }
  }
  const s = a.createBufferSource(); s.buffer = b; s.loop = true;
  return s;
}

function scene(a: AudioContext, kind: Ambient, out: AudioNode) {
  const live: AudioScheduledSourceNode[] = [];
  const layer = (brown: boolean, type: BiquadFilterType, freq: number, q: number, vol: number, sway?: [number, number]) => {
    const s = noise(a, brown); const f = a.createBiquadFilter(); const g = a.createGain();
    f.type = type; f.frequency.value = freq; f.Q.value = q; g.gain.value = vol;
    s.connect(f).connect(g).connect(out); s.start(0, Math.random() * 5); live.push(s);
    if (sway) { const o = a.createOscillator(); const d = a.createGain(); o.frequency.value = sway[0]; d.gain.value = vol * sway[1]; o.connect(d).connect(g.gain); o.start(); live.push(o); }
  };
  const blip = (f: number, len: number, vol: number, type: OscillatorType = 'sine') => {
    const o = a.createOscillator(); const g = a.createGain(); const p = a.createStereoPanner(); const t = a.currentTime;
    o.type = type; o.frequency.setValueAtTime(f, t); p.pan.value = Math.random() * 1.6 - 0.8;
    g.gain.setValueAtTime(0.0001, t); g.gain.exponentialRampToValueAtTime(vol, t + 0.004); g.gain.exponentialRampToValueAtTime(0.0001, t + len);
    o.connect(g).connect(p).connect(out); o.start(t); o.stop(t + len + 0.02);
  };
  let timer: ReturnType<typeof setTimeout>;
  const often = (min: number, max: number, f: () => void) => { const go = () => { timer = setTimeout(() => { if (a.state === 'running') f(); go(); }, min + Math.random() * (max - min)); }; go(); };
  if (kind === 'rain') {
    layer(false, 'highpass', 1400, 0.4, 0.1, [0.07, 0.25]); layer(true, 'lowpass', 500, 0.5, 0.35);
    often(40, 260, () => blip(1600 + Math.random() * 2600, 0.03, 0.01 + Math.random() * 0.018));
  } else if (kind === 'river') {
    layer(true, 'lowpass', 420, 0.7, 0.75, [0.11, 0.45]); layer(false, 'bandpass', 900, 0.6, 0.035, [0.17, 0.8]);
    often(500, 2600, () => { const f = 380 + Math.random() * 420; blip(f, 0.14, 0.02); });
  } else {
    // Voices nobody can make out: bands of a voice's pitch, each swelling at a talking pace
    layer(true, 'lowpass', 260, 0.6, 0.5); layer(true, 'bandpass', 430, 2.2, 0.85, [2.3, 0.5]); layer(true, 'bandpass', 720, 3, 0.7, [3.1, 0.6]); layer(true, 'bandpass', 1150, 3.5, 0.5, [1.7, 0.7]);
    often(1800, 7000, () => { const f = 2100 + Math.random() * 1600; blip(f, 0.22, 0.018); if (Math.random() > 0.5) setTimeout(() => blip(f * 1.12, 0.18, 0.012), 90); });
  }
  return () => { clearTimeout(timer); for (const s of live) try { s.stop(); } catch { /* already stopped */ } };
}

export function playAmbient(kind: Ambient, volume: unknown) {
  stopAmbient();
  const a = audio();
  if (!a) return;
  const out = a.createGain();
  out.gain.setValueAtTime(0.0001, a.currentTime);
  out.gain.linearRampToValueAtTime(level(volume, 40), a.currentTime + 1.2);
  out.connect(a.destination);
  now = { kind, out, stop: scene(a, kind, out) };
  tell();
}
export function stopAmbient() {
  if (!now) return;
  const old = now; now = null;
  old.stop(); old.out.disconnect();
  tell();
}
export function ambientVolume(volume: number) { const a = audio(); if (now && a) now.out.gain.setTargetAtTime(level(volume, 40), a.currentTime, 0.08); }
/** What is playing, or null. */
export const useAmbient = () => useSyncExternalStore((f) => { heard.add(f); return () => heard.delete(f); }, () => now?.kind ?? null);

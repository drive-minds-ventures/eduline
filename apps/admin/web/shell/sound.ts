// Sounds drawn with the browser's own synthesiser: no files, nothing to download.
import type { Tone } from '../prefs/alerts';

export const TONES: Tone[] = ['ding', 'pop', 'bell', 'marimba', 'drop'];
let ctx: AudioContext | null = null;
/** One audio engine for the page. A browser lets it sound only after the person has clicked something. */
export function audio(): AudioContext | null {
  try { ctx ??= new AudioContext(); if (ctx.state === 'suspended') void ctx.resume(); return ctx; } catch { return null; }
}
export const level = (v: unknown, usual: number) => (typeof v === 'number' && Number.isFinite(v) ? Math.min(100, Math.max(0, v)) : usual) / 100;

/** Notes as [frequency, start, length, share of the volume]; a third frequency makes the note slide. */
type Note = [number, number, number, number, number?];
const SCORE: Record<Tone, { wave: OscillatorType; notes: Note[] }> = {
  ding: { wave: 'sine', notes: [[880, 0, 0.35, 1], [1318.5, 0.11, 0.5, 0.8]] },
  pop: { wave: 'sine', notes: [[320, 0, 0.11, 1, 780]] },
  bell: { wave: 'sine', notes: [[784, 0, 1.3, 0.8], [2163, 0, 0.7, 0.3], [4234, 0, 0.3, 0.12]] },
  marimba: { wave: 'triangle', notes: [[523.3, 0, 0.28, 1], [659.3, 0.12, 0.28, 0.9], [784, 0.24, 0.4, 0.9]] },
  drop: { wave: 'sine', notes: [[1250, 0, 0.09, 0.8, 520], [900, 0.13, 0.16, 0.7, 1500]] },
};

export function playTone(tone: unknown, volume: unknown) {
  const vol = level(volume, 60);
  const a = vol > 0 ? audio() : null;
  if (!a) return;
  const { wave, notes } = SCORE[TONES.includes(tone as Tone) ? (tone as Tone) : 'ding'];
  for (const [f, at, len, share, to] of notes) {
    const o = a.createOscillator(); const g = a.createGain(); const t = a.currentTime + 0.02 + at;
    o.type = wave; o.frequency.setValueAtTime(f, t);
    if (to) o.frequency.exponentialRampToValueAtTime(to, t + len);
    g.gain.setValueAtTime(0.0001, t);
    g.gain.exponentialRampToValueAtTime(Math.max(0.0002, vol * share * 0.35), t + 0.012);
    g.gain.exponentialRampToValueAtTime(0.0001, t + len);
    o.connect(g).connect(a.destination); o.start(t); o.stop(t + len + 0.05);
  }
}

/** With two tabs open a message sounds in one of them. */
export function firstTab(id: string): boolean {
  try { const k = 'et_sounded'; if (localStorage.getItem(k) === id) return false; localStorage.setItem(k, id); } catch { /* private mode */ }
  return true;
}

// A short, quiet burst (confetti, or what the person chose in "Make it yours") when someone moves a student to a big milestone (shared/milestones.ts).
// It plays once per student and milestone, never twice within a few seconds (bulk moves), makes no sound, and
// does nothing for people who prefer reduced motion.
import { milestoneOf } from '../shared/milestones';
import type { CheerStyle } from './prefs/fun';
import { shellText } from './shell/text';

const SEEN_KEY = 'et_cheered';
const COLORS = ['#2259e6', '#0d9488', '#f59e0b', '#f43f5e', '#8b5cf6', '#22c55e'];
let lastBurst = 0;

const reducedMotion = () => typeof window !== 'undefined' && (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches || document.documentElement.dataset.motion === 'off');

let style: CheerStyle = 'confetti';
export const setCheerStyle = (s: CheerStyle | undefined) => { style = s && Object.hasOwn(PLAY, s) ? s : 'confetti'; };
/** The desk pet listens for these: a celebration, and a task the person finished (their garden grows). */
export const CHEER_EVENT = 'et-cheer';
export const DONE_EVENT = 'et-done';
const say = (name: string) => { if (typeof window !== 'undefined') window.dispatchEvent(new Event(name)); };

/** Celebrate once for this key (e.g. "2:123:C9:WON"). Returns whether a burst played. */
export function celebrate(key: string): boolean {
  try {
    const seen: string[] = JSON.parse(localStorage.getItem(SEEN_KEY) || '[]');
    if (seen.includes(key)) return false;
    localStorage.setItem(SEEN_KEY, JSON.stringify([...seen, key].slice(-300)));
  } catch { /* private mode: still celebrate */ }
  if (Date.now() - lastBurst < 4000) return false;
  lastBurst = Date.now();
  say(CHEER_EVENT);
  if (reducedMotion() || style === 'none') return false;
  PLAY[style]();
  return true;
}

/** "Try it" in the settings. */
export function tryCheer(s: CheerStyle) { say(CHEER_EVENT); if (!reducedMotion() && Object.hasOwn(PLAY, s)) PLAY[s](); }

/** Is this write a task the person finished: a ticked to-do, or a student moved on a step? */
export const isDone = (path: string) => /^\/api\/todos\/[^/]+\/done$/.test(path) || /^\/api\/record\/\d+\/\d+\/stage$/.test(path) || /^\/api\/flow\/deal\/\d+\/(fee-paid|defer-fee)$/.test(path);

/** After a successful write: celebrate when it put a student on a milestone stage. */
export function celebrateWrite(path: string, body: unknown) {
  if (isDone(path)) say(DONE_EVENT);
  const b = (body || {}) as { stageId?: string };
  const stage = path.match(/^\/api\/record\/(\d+)\/(\d+)\/stage$/);
  if (stage && milestoneOf(b.stageId)) return celebrate(`${stage[1]}:${stage[2]}:${b.stageId}`);
  // Seoul: confirming the fee (or going ahead unpaid) confirms the contract
  const fee = path.match(/^\/api\/flow\/deal\/(\d+)\/(fee-paid|defer-fee)$/);
  if (fee) return celebrate(`2:${fee[1]}:C9:WON`);
  return false;
}

type Draw = (ctx: CanvasRenderingContext2D, t: number, W: number, H: number) => void;

/** A canvas over the page that nothing can be clicked on, for `ms`; it fades out over the last part. */
function stage(ms: number, make: (W: number, H: number) => Draw, fadeFrom = 0.55) {
  const canvas = document.createElement('canvas');
  canvas.className = 'confetti';
  canvas.setAttribute('aria-hidden', 'true');
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const W = window.innerWidth, H = window.innerHeight;
  canvas.width = W * dpr; canvas.height = H * dpr;
  document.body.appendChild(canvas);
  const ctx = canvas.getContext('2d');
  if (!ctx) { canvas.remove(); return; }
  ctx.scale(dpr, dpr);
  const draw = make(W, H);
  const start = performance.now();
  const frame = (now: number) => {
    const t = Math.max(0, now - start);
    ctx.clearRect(0, 0, W, H);
    ctx.globalAlpha = Math.max(0, 1 - Math.max(0, t - ms * fadeFrom) / (ms * (1 - fadeFrom)));
    draw(ctx, t, W, H);
    if (t < ms) requestAnimationFrame(frame);
    else canvas.remove();
  };
  requestAnimationFrame(frame);
}

interface Bit { x: number; y: number; vx: number; vy: number; r: number; spin: number; w: number; h: number; color: string }
/** Two small fans from the lower middle of the screen, where the button usually is. */
const fans = (W: number, H: number, n: number, power: number): Bit[] => Array.from({ length: n }, (_, i) => {
  const side = i % 2 ? 1 : -1;
  const angle = (-90 + side * (12 + Math.random() * 38)) * (Math.PI / 180);
  const speed = power + Math.random() * power;
  return {
    x: W / 2 + side * 40, y: H * 0.62, vx: Math.cos(angle) * speed, vy: Math.sin(angle) * speed,
    r: Math.random() * Math.PI, spin: (Math.random() - 0.5) * 0.3, w: 5 + Math.random() * 5, h: 3 + Math.random() * 4,
    color: COLORS[i % COLORS.length],
  };
});
const fall = (b: Bit, g = 0.28) => { b.vy += g; b.vx *= 0.985; b.vy *= 0.985; b.x += b.vx; b.y += b.vy; b.r += b.spin; };

const confetti = () => stage(1600, (W, H) => {
  const bits = fans(W, H, 90, 7);
  return (ctx) => {
    for (const b of bits) {
      fall(b);
      ctx.save(); ctx.translate(b.x, b.y); ctx.rotate(b.r);
      ctx.fillStyle = b.color; ctx.fillRect(-b.w / 2, -b.h / 2, b.w, b.h);
      ctx.restore();
    }
  };
});

const hats = () => stage(2300, (W, H) => {
  const bits = fans(W, H, 16, 9);
  for (const b of bits) { b.r = (Math.random() - 0.5) * 0.8; b.spin = (Math.random() - 0.5) * 0.09; }
  return (ctx) => {
    for (const b of bits) {
      fall(b, 0.24);
      ctx.save(); ctx.translate(b.x, b.y); ctx.rotate(b.r);
      ctx.lineWidth = 1.5; ctx.strokeStyle = '#f5d273';
      ctx.fillStyle = '#17345c'; ctx.beginPath(); ctx.moveTo(-10, 2); ctx.lineTo(-10, 11); ctx.quadraticCurveTo(0, 16, 10, 11); ctx.lineTo(10, 2); ctx.fill();
      ctx.fillStyle = '#24508c'; ctx.beginPath(); ctx.moveTo(0, -9); ctx.lineTo(21, 0); ctx.lineTo(0, 9); ctx.lineTo(-21, 0); ctx.closePath(); ctx.fill(); ctx.stroke();
      ctx.beginPath(); ctx.moveTo(0, 0); ctx.lineTo(15, 5); ctx.lineTo(15, 15); ctx.stroke();
      ctx.fillStyle = b.color; ctx.fillRect(12.5, 14, 5, 7);
      ctx.restore();
    }
  };
}, 0.7);

const fireworks = () => stage(2600, (W, H) => {
  const shots = Array.from({ length: 5 }, (_, i) => ({
    at: i * 330, x: W * (0.2 + 0.6 * ((i * 0.37 + Math.random() * 0.2) % 1)), y: H * (0.2 + Math.random() * 0.24), color: COLORS[i % COLORS.length],
    rays: Array.from({ length: 34 }, (_, k) => ({ a: (k / 34) * Math.PI * 2, d: (k % 2 ? 0.62 : 1) * (95 + Math.random() * 45) })),
  }));
  return (ctx, t) => {
    const base = ctx.globalAlpha;
    for (const s of shots) {
      const k = (t - s.at) / 1300;
      if (k < 0 || k > 1) continue;
      if (k < 0.24) { // going up
        const y = H + (s.y - H) * Math.sin((k / 0.24) * (Math.PI / 2));
        ctx.globalAlpha = base; ctx.strokeStyle = s.color; ctx.lineWidth = 2.5; ctx.beginPath(); ctx.moveTo(s.x, y); ctx.lineTo(s.x, y + 24); ctx.stroke();
        continue;
      }
      const o = (k - 0.24) / 0.76; const far = 1 - (1 - o) ** 3;
      ctx.globalAlpha = base * (1 - o) ** 0.7;
      ctx.strokeStyle = s.color; ctx.lineWidth = 2.6; ctx.lineCap = 'round';
      for (const r of s.rays) {
        const x = s.x + Math.cos(r.a) * r.d * far, y = s.y + Math.sin(r.a) * r.d * far + o * o * 46;
        ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(x - Math.cos(r.a) * 13 * (1 - o), y - Math.sin(r.a) * 13 * (1 - o)); ctx.stroke();
      }
    }
    ctx.globalAlpha = base;
  };
}, 0.85);

const plane = () => stage(4200, (W, H) => {
  const words = shellText(document.documentElement.lang).fun.banner;
  return (ctx, t) => {
    const k = t / 4200;
    ctx.font = '700 22px sans-serif';
    const long = ctx.measureText(words).width + 40;
    const x = -60 + (W + long + 200) * k, y = H * 0.24 + Math.sin(k * 9) * 12 - k * 40;
    ctx.save(); ctx.translate(x, y); ctx.rotate(Math.cos(k * 9) * 0.05 - 0.03);
    // the banner waves behind the plane
    const top = (d: number) => Math.sin(d / 34 - t / 170) * 4 * Math.min(1, d / 60);
    ctx.strokeStyle = '#8a93a3'; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(-34, 0); ctx.lineTo(-62, top(0)); ctx.stroke();
    ctx.fillStyle = '#fff'; ctx.strokeStyle = '#e4572e'; ctx.lineWidth = 2.5;
    ctx.beginPath(); ctx.moveTo(-62, -19 + top(0));
    for (let d = 0; d <= long; d += 8) ctx.lineTo(-62 - d, -19 + top(d));
    ctx.lineTo(-62 - long + 12, top(long));
    for (let d = long; d >= 0; d -= 8) ctx.lineTo(-62 - d, 19 + top(d));
    ctx.closePath(); ctx.fill(); ctx.stroke();
    ctx.fillStyle = '#c33a14'; ctx.textBaseline = 'middle';
    let at = -62 - long + 24;
    for (const ch of words) { const w = ctx.measureText(ch).width; ctx.fillText(ch, at, top(-62 - at)); at += w; }
    // the plane
    ctx.fillStyle = '#2259e6'; ctx.beginPath(); ctx.moveTo(-34, -3); ctx.quadraticCurveTo(0, -14, 30, -5); ctx.quadraticCurveTo(40, 0, 30, 5); ctx.quadraticCurveTo(0, 12, -34, 3); ctx.fill();
    ctx.beginPath(); ctx.moveTo(-34, -2); ctx.lineTo(-44, -17); ctx.lineTo(-32, -17); ctx.lineTo(-20, -5); ctx.fill();
    ctx.fillStyle = '#163c9e'; ctx.beginPath(); ctx.moveTo(6, 2); ctx.lineTo(-12, 20); ctx.lineTo(-1, 20); ctx.lineTo(18, 2); ctx.fill();
    ctx.fillStyle = '#dbe8ff'; ctx.beginPath(); ctx.arc(20, -4, 4, 0, Math.PI * 2); ctx.arc(8, -5, 2.6, 0, Math.PI * 2); ctx.arc(-3, -5, 2.6, 0, Math.PI * 2); ctx.fill();
    ctx.restore();
  };
}, 0.96);

const PLAY: Record<CheerStyle, () => void> = { confetti, fireworks, hats, plane, none: () => {} };

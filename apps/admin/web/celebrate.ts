// A short, quiet confetti burst when someone moves a student to a big milestone (shared/milestones.ts).
// It plays once per student and milestone, never twice within a few seconds (bulk moves), makes no sound, and
// does nothing for people who prefer reduced motion.
import { milestoneOf } from '../shared/milestones';

const SEEN_KEY = 'et_cheered';
const COLORS = ['#2259e6', '#0d9488', '#f59e0b', '#f43f5e', '#8b5cf6', '#22c55e'];
let lastBurst = 0;

const reducedMotion = () => typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

/** Celebrate once for this key (e.g. "2:123:C9:WON"). Returns whether a burst played. */
export function celebrate(key: string): boolean {
  try {
    const seen: string[] = JSON.parse(localStorage.getItem(SEEN_KEY) || '[]');
    if (seen.includes(key)) return false;
    localStorage.setItem(SEEN_KEY, JSON.stringify([...seen, key].slice(-300)));
  } catch { /* private mode: still celebrate */ }
  if (reducedMotion() || Date.now() - lastBurst < 4000) return false;
  lastBurst = Date.now();
  burst();
  return true;
}

/** After a successful write: celebrate when it put a student on a milestone stage. */
export function celebrateWrite(path: string, body: unknown) {
  const b = (body || {}) as { stageId?: string };
  const stage = path.match(/^\/api\/record\/(\d+)\/(\d+)\/stage$/);
  if (stage && milestoneOf(b.stageId)) return celebrate(`${stage[1]}:${stage[2]}:${b.stageId}`);
  // Seoul: confirming the fee (or going ahead unpaid) confirms the contract
  const fee = path.match(/^\/api\/flow\/deal\/(\d+)\/(fee-paid|defer-fee)$/);
  if (fee) return celebrate(`2:${fee[1]}:C9:WON`);
  return false;
}

interface Bit { x: number; y: number; vx: number; vy: number; r: number; spin: number; w: number; h: number; color: string }

function burst() {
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
  // Two small fans from the lower middle of the screen, where the button usually is
  const bits: Bit[] = Array.from({ length: 90 }, (_, i) => {
    const side = i % 2 ? 1 : -1;
    const angle = (-90 + side * (12 + Math.random() * 38)) * (Math.PI / 180);
    const speed = 7 + Math.random() * 7;
    return {
      x: W / 2 + side * 40, y: H * 0.62, vx: Math.cos(angle) * speed, vy: Math.sin(angle) * speed,
      r: Math.random() * Math.PI, spin: (Math.random() - 0.5) * 0.3, w: 5 + Math.random() * 5, h: 3 + Math.random() * 4,
      color: COLORS[i % COLORS.length],
    };
  });
  const start = performance.now();
  const DURATION = 1600;
  const frame = (now: number) => {
    const t = now - start;
    ctx.clearRect(0, 0, W, H);
    ctx.globalAlpha = Math.max(0, 1 - Math.max(0, t - DURATION * 0.55) / (DURATION * 0.45));
    for (const b of bits) {
      b.vy += 0.28; b.vx *= 0.985; b.vy *= 0.985;
      b.x += b.vx; b.y += b.vy; b.r += b.spin;
      ctx.save(); ctx.translate(b.x, b.y); ctx.rotate(b.r);
      ctx.fillStyle = b.color; ctx.fillRect(-b.w / 2, -b.h / 2, b.w, b.h);
      ctx.restore();
    }
    if (t < DURATION) requestAnimationFrame(frame);
    else canvas.remove();
  };
  requestAnimationFrame(frame);
}

// Hand-drawn (inline SVG) illustrations: the Korean flag (Windows can't draw flag emoji) and the "all caught up"
// sprout. The home screen's Seoul scene is in SeoulScene.tsx.

export type Season = 'spring' | 'summer' | 'autumn' | 'winter';
export const seasonOf = (month: number): Season => (month >= 3 && month <= 5 ? 'spring' : month >= 6 && month <= 8 ? 'summer' : month >= 9 && month <= 11 ? 'autumn' : 'winter');

/** The Korean flag, small. */
export function FlagKR({ size = 16 }: { size?: number }) {
  const bar = (k: number, gaps: boolean[]) => gaps.map((broken, i) => (broken
    ? <g key={`${k}-${i}`}><rect x="-3" y={i * 1.6 - 1.6 - 0.5} width="2.6" height="1" /><rect x=".4" y={i * 1.6 - 1.6 - 0.5} width="2.6" height="1" /></g>
    : <rect key={`${k}-${i}`} x="-3" y={i * 1.6 - 1.6 - 0.5} width="6" height="1" />));
  return (
    <svg className="flag" width={size * 1.5} height={size} viewBox="0 0 36 24" role="img" aria-label="Солонгос">
      <rect width="36" height="24" rx="2.5" fill="#fff" stroke="#d0d5dd" strokeWidth=".8" />
      <g transform="translate(18 12) rotate(33.7)">
        <path d="M-6 0 A6 6 0 0 1 6 0 A3 3 0 0 1 0 0 A3 3 0 0 0 -6 0 Z" fill="#cd2e3a" />
        <path d="M-6 0 A3 3 0 0 0 0 0 A3 3 0 0 1 6 0 A6 6 0 0 1 -6 0 Z" fill="#0047a0" />
      </g>
      <g fill="#111">
        <g transform="translate(18 12) rotate(-56.3) translate(0 -9.2) rotate(90)">{bar(1, [false, false, false])}</g>
        <g transform="translate(18 12) rotate(56.3) translate(0 -9.2) rotate(90)">{bar(2, [false, true, false])}</g>
        <g transform="translate(18 12) rotate(123.7) translate(0 -9.2) rotate(90)">{bar(3, [true, true, true])}</g>
        <g transform="translate(18 12) rotate(-123.7) translate(0 -9.2) rotate(90)">{bar(4, [true, false, true])}</g>
      </g>
    </svg>
  );
}

/** A sprout in a pot: "you're all caught up". */
export function SproutArt() {
  return (
    <svg className="sprout-art" width="96" height="80" viewBox="0 0 96 80" aria-hidden="true">
      <ellipse cx="48" cy="74" rx="30" ry="4" fill="#e4efe7" />
      <path d="M48 52 C48 40 47 32 48 22" stroke="#3f8f5f" strokeWidth="2.6" fill="none" strokeLinecap="round" />
      <g className="sprout-leaf sprout-leaf-l"><path d="M48 36 C38 36 30 30 28 20 C38 20 46 26 48 36 Z" fill="#6cc08b" /></g>
      <g className="sprout-leaf sprout-leaf-r"><path d="M48 28 C56 26 64 18 66 8 C56 8 49 16 48 28 Z" fill="#4fae74" /></g>
      <path d="M32 50 H64 L60 72 H36 Z" fill="#e9a47a" />
      <rect x="29" y="46" width="38" height="8" rx="3" fill="#d98b5f" />
    </svg>
  );
}

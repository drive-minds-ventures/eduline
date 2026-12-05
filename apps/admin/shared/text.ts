// Bitrix24 stage and section names are often typed in capitals ("4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ").
// Capitals are hard to read in lists, so we show them in sentence case, keeping short codes (D2, KR, KT) as they are.
export function nice(s: string | null | undefined): string {
  if (!s) return '';
  // Each part in brackets is judged on its own: "Үндсэн анги (kr) (1. МОНГОЛ)" → "Үндсэн анги (kr) (1. Монгол)"
  const out = s.split(/(\([^)]*\))/).map((part) => {
    const inner = part.startsWith('(') ? part.slice(1, -1) : part;
    const fixed = sentence(inner, true);
    return part.startsWith('(') ? `(${fixed})` : fixed;
  }).join('');
  return out.charAt(0).toUpperCase() + out.slice(1);
}

function sentence(s: string, capFirst: boolean): string {
  const letters = s.replace(/[^\p{L}]/gu, '');
  if (!letters) return s;
  const upper = letters.replace(/[^\p{Lu}]/gu, '').length;
  if (upper / letters.length < 0.7 || letters.length <= 3) return s;
  let first = capFirst;
  return s.split(/(\s+|\/|-)/).map((w) => {
    if (!/\p{L}/u.test(w)) return w;
    const keep = /\d/.test(w) || (/^[A-Z]{1,3}$/.test(w)) || /^(KT|SIM|ONLINE|GKS|TOPIK|IELTS|TOEFL)$/i.test(w) && w.length <= 3;
    let out = keep ? w : w.toLowerCase();
    if (first) { out = out.charAt(0).toUpperCase() + out.slice(1); }
    first = false;
    return out;
  }).join('');
}

export function initials(name: string): string {
  const parts = name.replace(/[.,]/g, ' ').split(/\s+/).filter(Boolean);
  const pick = parts.length > 1 ? [parts[parts.length - 1], parts[0]] : parts;
  return pick.map((p) => p.charAt(0)).join('').toUpperCase().slice(0, 2) || '?';
}

export function hue(seed: string): number {
  let h = 0;
  for (const ch of seed) h = (h * 31 + ch.codePointAt(0)!) % 360;
  return h;
}

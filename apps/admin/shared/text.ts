// Bitrix24 stage and section names are often typed in capitals ("4.1. ГЭРЭЭ БАЙГУУЛАХ ШАТ").
// Capitals are hard to read in lists, so we show them in sentence case, keeping short codes (D2, KR, KT) as they are.
export function nice(name: string | null | undefined): string {
  if (!name) return '';
  const s = inMongolian(name);
  // Each part in brackets is judged on its own: "Үндсэн анги (kr) (1. МОНГОЛ)" → "Үндсэн анги (kr) (1. Монгол)"
  const out = s.split(/(\([^)]*\))/).map((part) => {
    const inner = part.startsWith('(') ? part.slice(1, -1) : part;
    const fixed = sentence(inner, true);
    return part.startsWith('(') ? `(${fixed})` : fixed;
  }).join('');
  return out.charAt(0).toUpperCase() + out.slice(1);
}

/** English words inside Bitrix24's Mongolian names: "1.2. СУРГУУЛИЙН ОNLINE БҮРТГЭЛ" (its first letter is Cyrillic),
 *  "2. VISA". */
function inMongolian(s: string): string {
  return s.replace(/[oо]nline/giu, (w) => (w.endsWith('E') ? 'ОНЛАЙН' : 'онлайн')).replace(/\bvisa\b(?!-)/gi, (w) => (w === 'visa' ? 'виз' : 'Виз'));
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

/** The number without its country code or the Korean leading 0: "+976 9911-2233" → "99112233", "010-1234-5678" and
 *  "+82 10 1234 5678" → "1012345678". */
export function phoneCore(phone: string): string {
  const d = phone.replace(/\D/g, '');
  if (d.length === 11 && d.startsWith('976')) return d.slice(3);
  if ((d.length === 11 || d.length === 12) && d.startsWith('82')) return d.slice(2);
  if ((d.length === 10 || d.length === 11) && d.startsWith('0')) return d.slice(1);
  return d;
}

/** Does a typed search (part of a number in any form, 4 digits or more) match this phone? Letters never match. */
export function phoneMatches(phone: string | null | undefined, query: string): boolean {
  if (!phone || /\p{L}/u.test(query)) return false;
  const q = query.replace(/\D/g, '');
  if (q.length < 4) return false;
  const have = phone.replace(/\D/g, '');
  return have.includes(q) || phoneCore(have).includes(phoneCore(q));
}

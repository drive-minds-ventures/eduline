// Matches what a person typed in the search box with names and titles, the way people type: in Cyrillic or Latin letters
// (Бат = Bat), with Ө for О and Ү for У, with the keyboard left in the wrong language (dgm = бат), with a letter wrong,
// the words in any order, or only their beginning. The server has the same rules for what it searches
// (backend/internal/platform/find/find.go); its testdata/cases.json is checked against both.

/** A hit nobody would call a guess. When there is one, hits under WEAK are left out (keep). */
export const STRONG = 0.8;
export const WEAK = 0.65;
const LAYOUT_COST = 0.9; // the keyboard was in the other language

// The Mongolian Cyrillic keyboard, key by key beside the QWERTY one
const QWERTY = "qwertyuiop[]asdfghjkl;'zxcvbnm,./-=";
const CYRILLIC = 'фцужэнгшүзкъйыбөахролдпячёсмитьвюещ';
const toCyrillic = new Map([...QWERTY].map((q, i) => [q, CYRILLIC[i]]));
const toLatin = new Map([...CYRILLIC].map((c, i) => [c, QWERTY[i]]));

/** Each Cyrillic letter as Mongolians write it in Latin ones. Ө and О, Ү and У are one letter here. */
const LETTERS: Record<string, string> = {
  а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'io', ж: 'j', з: 'z', и: 'i', й: 'i', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', ө: 'o', п: 'p', р: 'r', с: 's',
  т: 't', у: 'u', ү: 'u', ф: 'f', х: 'h', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sh', ъ: '', ы: 'i', ь: '', э: 'e', ю: 'iu', я: 'ia',
};
/** Latin letters that stand for one Cyrillic one. */
const PAIRS: Record<string, string> = { kh: 'h', tz: 'ts', zh: 'j', dj: 'j', ye: 'e', yo: 'io', yu: 'iu', ya: 'ia', ch: 'ch', ck: 'k' };
const SINGLES: Record<string, string> = { y: 'i', x: 'h', w: 'v', q: 'k' };
/** The consonants a Korean keyboard gives by themselves, as they stand at the start of a syllable. */
const JAMO = new Map([...'ㄱㄲㄴㄷㄸㄹㅁㅂㅃㅅㅆㅇㅈㅉㅊㅋㅌㅍㅎ'].map((c, i) => [c, String.fromCharCode(0x1100 + i)]));

const own = (table: Record<string, string>, k: string): string | undefined => (Object.hasOwn(table, k) ? table[k] : undefined);
const digit = (c: string) => /\p{Nd}/u.test(c);

/** One word in one spelling, and which letter of the word each letter of it came from. A doubled letter counts once. */
function fold(word: string): { s: string; from: number[] } {
  const rs = [...word];
  let s = '';
  const from: number[] = [];
  const add = (x: string, i: number) => {
    for (const c of x) {
      if (s && s[s.length - 1] === c && !digit(c)) continue;
      s += c; for (let k = 0; k < c.length; k++) from.push(i);
    }
  };
  for (let i = 0; i < rs.length; i++) {
    const r = rs[i];
    const letter = own(LETTERS, r);
    if (letter !== undefined) { add(letter, i); continue; }
    const pair = i + 1 < rs.length ? own(PAIRS, r + rs[i + 1]) : undefined;
    if (pair !== undefined) { add(pair, i); i++; continue; }
    const single = own(SINGLES, r);
    const code = r.codePointAt(0)!;
    if (r === "'" || r === '’') continue;
    if (single !== undefined) add(single, i);
    else if (r === 'c' && i + 1 < rs.length) add('ts', i); // Cend = Ценд
    else if ((code >= 0xc0 && code < 0x250) || (code >= 0xac00 && code <= 0xd7a3)) add(r.normalize('NFD').replace(/\p{Mn}/gu, ''), i); // é → e; 김 → its letters
    else add(JAMO.get(r) ?? r, i);
  }
  return { s, from };
}

const WORD = /[\p{L}\p{Nd}\p{Mn}'’]+/gu;

/** The words of a text in one spelling. */
export const words = (s: string): string[] => (s.toLowerCase().normalize('NFC').match(WORD) ?? []).map((w) => fold(w).s).filter(Boolean);

interface Way { words: string[]; cost: number }
export type Query = Way[];

function swapped(q: string): string {
  const s = q.trim().normalize('NFC').toLowerCase();
  const cyrillic = [...s].some((c) => own(LETTERS, c) !== undefined);
  const latin = /[a-z]/.test(s);
  if (latin === cyrillic) return ''; // typed in both, or neither: nothing to turn around
  const table = latin ? toCyrillic : toLatin;
  return [...s].map((c) => table.get(c) ?? c).join('');
}

/** What someone typed, also as if the keyboard had been in the other language. */
export function parse(q: string): Query {
  const out: Query = [];
  const own = words(q), other = words(swapped(q));
  if (own.length) out.push({ words: own, cost: 1 });
  if (other.length) out.push({ words: other, cost: LAYOUT_COST });
  return out;
}

/** One text a thing is found by; weight 1 is the thing's own name. */
export interface Field { words: string[]; joined: string; weight: number }
export const field = (s: string, weight = 1): Field => { const w = words(s); return { words: w, joined: w.join(''), weight }; };

/** How well the fields answer the query: 0 not at all, about 1 exactly. Every word typed must be found. */
export const score = (q: Query, ...fields: Field[]): number => Math.max(0, ...q.map((w) => scoreWay(w, fields) * w.cost));

function scoreWay(w: Way, fields: Field[]): number {
  let sum = 0;
  for (const x of w.words) {
    let hit = 0;
    for (const f of fields) for (const y of f.words) hit = Math.max(hit, matchWord(x, y, w.cost === 1) * f.weight);
    if (!hit) { sum = 0; break; }
    sum += hit;
  }
  let best = sum / w.words.length;
  // Written together or apart: "batbold" and "Бат Болд", "мөнх эрдэнэ" and "Мөнхэрдэнэ"
  const all = w.words.join('');
  for (const f of fields) {
    if (w.words.length + f.words.length < 3) continue;
    if (all === f.joined) best = Math.max(best, 0.98 * f.weight);
    else if (all.length >= 4 && f.joined.startsWith(all)) best = Math.max(best, 0.88 * f.weight);
  }
  return best;
}

function matchWord(x: string, y: string, typos: boolean): number {
  if (x === y) return 1;
  if (y.startsWith(x)) return 0.85 + (0.1 * x.length) / y.length;
  if (x.length >= 3 && y.includes(x)) return 0.72;
  return typos ? near(x, y) : 0;
}

const swapCost = (a: string, b: string) => (a === b ? 0 : (a === 'o' && b === 'u') || (a === 'u' && b === 'o') ? 0.25 : 1);

/** A word with a letter wrong, missing, doubled or swapped. О and У, which stand for Ө and Ү as people like, cost little. */
function near(a: string, b: string): number {
  if (a.length < 3) return 0;
  const limit = a.length >= 7 ? 2 : a.length >= 4 ? 1 : 0.3;
  if (digit(a[0]) || b.length < a.length - Math.trunc(limit)) return 0;
  if (a.length < 6 && swapCost(a[0], b[0]) > 0.3) return 0;
  b = b.slice(0, a.length + Math.trunc(limit)); // the rest hasn't been typed yet
  let prev2: number[] = [], prev = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    const cur = [i];
    for (let j = 1; j <= b.length; j++) {
      let c = Math.min(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + swapCost(a[i - 1], b[j - 1]));
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) c = Math.min(c, prev2[j - 2] + 1);
      cur.push(c);
    }
    if (Math.min(...cur) > limit) return 0;
    prev2 = prev; prev = cur;
  }
  const dist = Math.min(...prev.slice(1)); // the beginning of the word is enough
  return dist > limit ? 0 : 0.9 - 0.3 * dist;
}

/** Whether a hit is worth showing beside the best one found. */
export const keep = (s: number, best: number) => s > 0 && (best < STRONG || s >= WEAK);

/** The best first, without the guesses when something better was found. Equal ones keep their order. */
export function rank<T>(list: T[], q: Query, fields: (x: T) => Field[]): (T & { score: number })[] {
  const scored = list.map((x) => ({ ...x, score: score(q, ...fields(x)) }));
  const best = Math.max(0, ...scored.map((x) => x.score));
  return scored.filter((x) => keep(x.score, best)).sort((x, y) => y.score - x.score);
}

/** The parts of a text the query found, [from, to) in letters of the text, to mark them. */
export function marks(q: Query, text: string): [number, number][] {
  const nfc = text.normalize('NFC');
  const lower = nfc.toLowerCase();
  if (nfc !== text || lower.length !== text.length) return []; // the places wouldn't be the same
  const tokens = [...lower.matchAll(WORD)].map((m) => ({ at: m.index, raw: m[0], ...fold(m[0]) })).filter((x) => x.s);
  let out: [number, number][] = [];
  let best = 0;
  for (const w of q) {
    const got: [number, number][] = [];
    let sum = 0;
    for (const x of w.words) {
      const s = Math.max(0, ...tokens.map((k) => matchWord(x, k.s, w.cost === 1)));
      if (s < 0.5) continue; // found by something else than this text
      sum += s;
      for (const k of tokens) {
        if (matchWord(x, k.s, w.cost === 1) !== s) continue;
        const start = k.s.indexOf(x);
        if (start < 0) { got.push([k.at, k.at + k.raw.length]); continue; } // a letter was wrong: the whole word
        const end = start + x.length;
        got.push([k.at + k.from[start], k.at + (end < k.from.length ? Math.max(k.from[end], k.from[end - 1] + 1) : k.raw.length)]);
      }
    }
    if (!got.length) { // written together or apart
      const all = w.words.join(''), joined = tokens.map((k) => k.s).join('');
      if (all.length >= 4 && joined.startsWith(all)) {
        let left = all.length;
        for (const k of tokens) { if (left <= 0) break; got.push([k.at, k.at + (left >= k.s.length ? k.raw.length : k.from[left])]); left -= k.s.length; }
        sum = 0.5;
      }
    }
    if (sum * w.cost > best) { best = sum * w.cost; out = got; }
  }
  out.sort((x, y) => x[0] - y[0] || x[1] - y[1]);
  const merged: [number, number][] = [];
  for (const [a, b] of out) {
    const last = merged[merged.length - 1];
    if (last && a <= last[1]) last[1] = Math.max(last[1], b); else merged.push([a, b]);
  }
  return merged;
}

/** A phone number's digits typed anywhere: "9911", "+976 9911 2233". The digits of the text they are in, to mark. */
export function digitMarks(q: string, text: string): [number, number][] {
  const typed = q.replace(/\D/g, '');
  if (typed.length < 4 || /\p{L}/u.test(q)) return [];
  const at: number[] = [];
  let digits = '';
  for (let i = 0; i < text.length; i++) if (/\d/.test(text[i])) { digits += text[i]; at.push(i); }
  for (const x of [typed, typed.replace(/^(976|82|0)/, '')]) {
    const i = x.length >= 4 ? digits.lastIndexOf(x) : -1;
    if (i >= 0) return [[at[i], at[i + x.length - 1] + 1]];
  }
  return [];
}

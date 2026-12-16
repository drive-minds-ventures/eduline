// "Хэлний оноо" is a free-text field in Bitrix24 (deal, 1042, 1046, 1050), filled by students on the web form and by
// staff by hand, so the same score comes as "topik 3", "ТОПИК-3", "3 түвшин TOPIK" or "Ielts 5,5". The D2 Mongolia
// team can't group, filter or report on it. The dashboard writes one format ("TOPIK 3", "IELTS 5.5", "TOEFL 80",
// several joined by ", ") from a test-and-score picker, and reads old text in that same format wherever it can tell
// the test and the score apart. Text it can't read stays exactly as written.

/** The free-text score fields. Each item type's own (the deal robots copy the deal's into the items). */
export const SCORE_FIELDS = new Set(['UF_CRM_1785636278', 'UF_CRM_9_1787546738', 'UF_CRM_11_1785658958', 'UF_CRM_13_1786430284']);
export const isScoreField = (code?: string) => !!code && SCORE_FIELDS.has(code.replace(/^PARENT\./, ''));

export type Test = 'TOPIK' | 'IELTS' | 'TOEFL';
export const TESTS: Test[] = ['TOPIK', 'IELTS', 'TOEFL'];
/** One score: a known test with its score, or anything else as typed (test ''). */
export interface Score { test: Test | ''; score: string }

/** The scores a picker offers: TOPIK levels, IELTS bands (as the deal's own "IELTS оноо" list writes them). TOEFL is
 *  typed (0–120). */
export const SCORES: Record<Test, string[] | null> = {
  TOPIK: ['1', '2', '3', '4', '5', '6'],
  IELTS: Array.from({ length: 19 }, (_, i) => (i / 2).toFixed(1)).filter((x) => Number(x) >= 1),
  TOEFL: null,
};

/** "Оноогүй", "байхгүй", "-": no score. */
export const NO_SCORE = 'Оноогүй';
const NONE = /^(оноогүй|оноо\s*байхгүй|байхгүй|үгүй|no|none|n\/?a|-+|—|0)$/;

const TEST_WORDS: [Test, RegExp][] = [
  ['TOPIK', /topik|топик|топек|토픽|한국어\s*능력/],
  ['IELTS', /ielts|айлтс|айелтс|айэлтс|аелтс/],
  ['TOEFL', /toefl|тоефл|тофл|тоифл/],
];

/** A score's number in the test's own form, or null when it isn't one the test gives. */
export function scoreOf(test: Test, n: string): string | null {
  const x = Number(n.replace(',', '.'));
  if (!Number.isFinite(x)) return null;
  if (test === 'TOPIK') return Number.isInteger(x) && x >= 1 && x <= 6 ? String(x) : null;
  if (test === 'IELTS') return x >= 1 && x <= 9 && Number.isInteger(x * 2) ? x.toFixed(1) : null;
  return Number.isInteger(x) && x >= 0 && x <= 120 ? String(x) : null;
}

/** One part ("topik 3", "3 түвшин топик", "IELTS 5,5") as a score, or null. */
function parsePart(part: string): Score | null {
  const s = part.normalize('NFKC').toLowerCase().trim();
  const found = TEST_WORDS.filter(([, re]) => re.test(s));
  if (found.length !== 1) return null;
  const test = found[0][0];
  // TOPIK I / II is the paper, not the level: drop it before reading the number
  const rest = s.replace(found[0][1], ' ').replace(/(^|[^a-zа-я])(i{1,2}|ⅰ|ⅱ)(?![a-zа-я])/g, ' ');
  const nums = rest.match(/\d+(?:[.,]\d+)?/g) || [];
  if (nums.length !== 1) return null; // "TOPIK 2 (145)" or no number: can't tell which is meant
  const score = scoreOf(test, nums[0]);
  return score ? { test, score } : null;
}

/** All the scores in a text, or null when any part can't be read (so nothing is half-changed). */
export function parseScores(text: unknown): Score[] | null {
  const s = String(text ?? '').trim();
  if (!s) return [];
  if (NONE.test(s.normalize('NFKC').toLowerCase())) return [];
  // a comma between digits is a decimal point ("5,5"), anywhere else it separates scores
  const parts = s.split(/\s*(?:(?<!\d),|,(?!\d)|[;/|+·\n]|\s(?:ба|and|болон)\s)\s*/i).filter((x) => x.trim());
  const out: Score[] = [];
  for (const p of parts) {
    const x = parsePart(p);
    if (!x) return null;
    if (!out.some((o) => o.test === x.test && o.score === x.score)) out.push(x);
  }
  return out;
}

export const formatScore = (s: Score) => (s.test ? `${s.test} ${s.score}` : s.score.trim());
export const formatScores = (list: Score[]) => list.map(formatScore).filter(Boolean).join(', ');

/** The text in the one format: "TOPIK 3", "IELTS 5.5, TOPIK 4", "Оноогүй"; text it can't read, as written. */
export function canonScore(text: unknown): string {
  const s = String(text ?? '').trim();
  if (!s) return '';
  if (NONE.test(s.normalize('NFKC').toLowerCase())) return NO_SCORE;
  const list = parseScores(s);
  return list ? formatScores(list) : s;
}

/** What a picker starts from: the scores it can read, or the whole text as one typed entry. */
export function pickerScores(text: unknown): Score[] {
  const s = String(text ?? '').trim();
  if (!s) return [];
  const list = parseScores(s);
  if (list && list.length) return list;
  return NONE.test(s.normalize('NFKC').toLowerCase()) ? [] : [{ test: '', score: s }];
}

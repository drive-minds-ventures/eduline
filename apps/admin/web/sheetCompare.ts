// Compares the Seoul team's own spreadsheet with the dashboard's table, cell by cell: who is in only one of them, and
// what differs for the rest, with the change that would make ours say what theirs does.
import type { Row } from './lib';
import { ownValue } from './sheetLines';
import { dateOf, type BookPage } from './xlsxRead';
import { raw } from './sheet';
import { universityKey } from './university';
import { AGENCY, CANCEL, CANCEL_ON, CANCEL_WHY, CODE, ENTRY, HOW_SIGNED, LANG, LINES, NUMBER, PARENT_PHONE, PAYMENTS, PAY_OK, SIGNED_ON, SLOTS, TRANSLATE, TR_NOTE, TR_STATUS, lineCode, ownField, ownOption } from '../shared/ownFields';
import { lineMoney } from '../shared/sheetMoney';
import { D } from '../shared/sheetTabs';
import type { SheetPrice } from '../shared/sheetMoney';

const squash = (s: string) => s.replace(/\s+/g, '').toLowerCase();
const digits = (s: string) => s.replace(/\D/g, '');
const amountOf = (s: string) => { const n = Number(s.replace(/[,\s₩₮]/g, '')); return s.trim() === '' || Number.isNaN(n) ? null : n; };
/** "4-52"; a number like "3-12" that the spreadsheet took for a date is turned back. */
const numberOf = (v: string) => { const d = /^\d{5}$/.test(v) ? dateOf(v) : ''; return d ? `${Number(d.slice(5, 7))}-${Number(d.slice(8))}` : v; };

export interface SheetStudent {
  code: string; name: string; phone: string; number: string; consultant: string;
  /** Own column → what the sheet has (already as we keep it); undefined-able cells are left out */
  own: Record<string, string>;
  schools: string[]; degree: string; birth: string; gender: string;
  /** Cells whose text we can't read as that column's value */
  unread: { label: string; text: string }[];
}
export interface SheetBook { students: SheetStudent[]; prices: { nameKo: string; examUg: number | null; examGrad: number | null; serviceUg: number | null; serviceGrad: number | null }[]; consultants: string[]; totals: { due: number; received: number } }

const findHead = (rows: string[][], ...need: string[]) => rows.findIndex((r, i) => i < 8 && need.every((n) => r.some((c) => squash(c).startsWith(squash(n)))));
const colsOf = (head: string[], label: RegExp) => head.flatMap((c, i) => (label.test(squash(c)) ? [i] : []));

export function readPrices(pages: BookPage[]): SheetBook['prices'] {
  const page = pages.find((p) => findHead(p.rows, '학교명', '전형료', '서비스비용') >= 0);
  if (!page) return [];
  const at = findHead(page.rows, '학교명', '전형료', '서비스비용');
  const head = page.rows[at];
  const name = colsOf(head, /^학교명/)[0], [eu, eg] = colsOf(head, /^전형료/), [su, sg] = colsOf(head, /^서비스비용/);
  return page.rows.slice(at + 1).filter((r) => r[name] && r[name] !== '미정')
    .map((r) => ({ nameKo: r[name], examUg: amountOf(r[eu] || ''), examGrad: amountOf(r[eg] || ''), serviceUg: amountOf(r[su] || ''), serviceGrad: amountOf(r[sg] || '') }));
}

export function readBook(pages: BookPage[]): SheetBook | null {
  const students: SheetStudent[] = [];
  const blank = (code: string, name: string): SheetStudent => ({ code, name, phone: '', number: '', consultant: '', own: {}, schools: SLOTS.map(() => ''), degree: '', birth: '', gender: '', unread: [] });
  const put = (s: SheetStudent, code: string, v: string) => {
    if (!v) return;
    const f = ownField(code)!;
    let kept: string | undefined = v;
    if (code === CANCEL_ON) kept = dateOf(v) || v;
    else if (f.type === 'date') kept = dateOf(v);
    else if (f.type === 'money') { const n = amountOf(v); kept = n === null ? undefined : String(n); }
    else if (f.type === 'boolean') kept = v === 'TRUE' ? 'Y' : '';
    else if (f.type === 'enumeration') kept = ownOption(code, v);
    if (kept) s.own[code] = kept; else if (f.type !== 'boolean') s.unread.push({ label: f.name.mn, text: v });
  };

  // 전체 등록: one row per student
  const reg = pages.find((p) => findHead(p.rows, '코드', '계약번호', '성함', '두번째 학교') >= 0);
  if (!reg) return null;
  const at = findHead(reg.rows, '코드', '계약번호', '성함', '두번째 학교');
  const h = reg.rows[at];
  const c = (re: RegExp) => colsOf(h, re)[0] ?? -1;
  const col = { code: c(/^코드/), date: c(/^날짜/), how: c(/^계약한타입/), number: c(/^계약번호/), name: c(/^성함/), birth: c(/^생년월일/), gender: c(/^성별/), degree: c(/^전\/학/), entry: c(/^신입/), lang: c(/^topik/), phone: c(/^연락처/),
    parent: c(/^부모님/), agency: c(/^어학업체/), who: c(/^담당자/), translate: c(/^너밍/), cancel: c(/^계약_취소/), cancelOn: c(/^계약취소일/) };
  const rounds = colsOf(h, /^차수/);
  const schools = rounds.map((i) => i - 1);
  for (const r of reg.rows.slice(at + 1)) {
    const g = (i: number) => (i < 0 ? '' : r[i] || '');
    if (!g(col.name)) continue;
    const s = blank(g(col.code), g(col.name));
    s.phone = g(col.phone); s.number = numberOf(g(col.number)); s.consultant = g(col.who); s.degree = g(col.degree); s.birth = dateOf(g(col.birth)); s.gender = g(col.gender);
    s.schools = SLOTS.map((n) => g(schools[n - 1] ?? -1));
    put(s, CODE, s.code); put(s, SIGNED_ON, g(col.date)); put(s, HOW_SIGNED, g(col.how)); put(s, NUMBER, s.number); put(s, ENTRY, g(col.entry)); put(s, LANG, g(col.lang));
    put(s, PARENT_PHONE, g(col.parent)); put(s, AGENCY, g(col.agency)); put(s, TRANSLATE, g(col.translate)); put(s, CANCEL, g(col.cancel)); put(s, CANCEL_ON, g(col.cancelOn));
    SLOTS.forEach((n) => put(s, `OWN_ROUND_${n}`, g(rounds[n - 1] ?? -1)));
    students.push(s);
  }
  const byCode = new Map(students.filter((s) => s.code).map((s) => [s.code, s]));
  const byName = new Map<string, SheetStudent[]>();
  for (const s of students) byName.set(nameKey(s.name), [...(byName.get(nameKey(s.name)) || []), s]);

  // The consultants' pages: one row per student and school
  const totals = { due: 0, received: 0 };
  for (const p of pages) {
    const i = findHead(p.rows, '지원학교', '수령합계', '팀장 확인');
    if (i < 0) continue;
    const head = p.rows[i];
    const k = (re: RegExp) => colsOf(head, re);
    const x = { code: k(/^코드/)[0], who: k(/^담당자/)[0], name: k(/^학생명/)[0], due: k(/^비용합계/)[0], got: k(/^수령합계/)[0], ok: k(/^팀장확인/)[0], day: k(/^수령일/), sum: k(/^수령금액/), how: k(/^수령방법/),
      memo: k(/^메모/)[0], service: k(/^서비스비용/)[0], exam: k(/^전형료/)[0], cancel: k(/^계약취소비용/)[0], out: k(/^지불일/), outHow: k(/^지불방법/) };
    for (const r of p.rows.slice(i + 1)) {
      const g = (j?: number) => (j === undefined ? '' : r[j] || '');
      if (!g(x.name)) continue;
      const m = /^(.*?)-(\d)$/.exec(g(x.code));
      let s = m ? byCode.get(m[1]) : undefined;
      let line = s ? Number(m![2]) : 6;
      if (!s) {
        // A row the consultant added by hand: another fee of a student in the register, or an earlier student's
        const same = byName.get(nameKey(g(x.name))) || [];
        s = same.length === 1 ? same[0] : undefined;
        if (!s) { s = blank(g(x.code), g(x.name)); s.consultant = g(x.who); put(s, CODE, s.code); students.push(s); byName.set(nameKey(s.name), [...same, s]); line = 1; }
        else if (s.own[lineCode('OWN_SERVICE', line)] !== undefined || s.own[lineCode('OWN_PAY_1_SUM', line)] !== undefined) { s.unread.push({ label: p.name, text: g(x.memo) || g(x.code) }); continue; }
      }
      const o = s;
      const w = (key: string, v: string) => put(o, lineCode(key, line), v);
      w('OWN_SERVICE', g(x.service)); w('OWN_EXAM_FEE', g(x.exam)); w('OWN_CANCEL_FEE', g(x.cancel)); w('OWN_MEMO', g(x.memo)); w(PAY_OK, g(x.ok));
      PAYMENTS.forEach((n) => { w(`OWN_PAY_${n}_DATE`, g(x.day[n - 1])); w(`OWN_PAY_${n}_SUM`, g(x.sum[n - 1])); w(`OWN_PAY_${n}_HOW`, g(x.how[n - 1])); });
      const free = (v: string) => (/^\d{5}$/.test(v) ? dateOf(v) : v);
      w('OWN_OUT_DATE', free(g(x.out[0]))); w('OWN_OUT_HOW', g(x.outHow[0])); w('OWN_CANCEL_OUT_DATE', free(g(x.out[1]))); w('OWN_CANCEL_OUT_HOW', g(x.outHow[1]));
      totals.due += amountOf(g(x.due)) || 0; totals.received += amountOf(g(x.got)) || 0;
    }
  }
  // 계약 취소 has the reason, 너밍 the translator's status and note; both by code, else by name
  const extra = (need: string[], cells: [RegExp, string][]) => {
    for (const p of pages) {
      const i = findHead(p.rows, ...need);
      if (i < 0 || p === reg) continue;
      const head = p.rows[i];
      const code = colsOf(head, /^(코드|код)/i)[0], name = colsOf(head, /^(성함|학생명|이름|нэр)/i)[0];
      for (const r of p.rows.slice(i + 1)) {
        const same = byName.get(nameKey(r[name] || '')) || [];
        const s = byCode.get(r[code] || '') || (same.length === 1 ? same[0] : undefined);
        if (s) for (const [re, own] of cells) put(s, own, r[colsOf(head, re)[0]] || '');
      }
    }
  };
  extra(['Цуцалсан', 'Шалтгаан'], [[/^шалтгаан/, CANCEL_WHY]]);
  extra(['Төлөв', 'Тэмдэглэл'], [[/^төлөв/, TR_STATUS], [/^тэмдэглэл/, TR_NOTE]]);
  return { students, prices: readPrices(pages), consultants: [...new Set(students.map((s) => s.consultant).filter(Boolean))].sort(), totals };
}

const LATIN: Record<string, string> = { а: 'a', б: 'b', в: 'v', г: 'g', д: 'd', е: 'e', ё: 'yo', ж: 'j', з: 'z', и: 'i', й: 'i', к: 'k', л: 'l', м: 'm', н: 'n', о: 'o', ө: 'u', п: 'p', р: 'r', с: 's', т: 't', у: 'u', ү: 'u', ф: 'f', х: 'kh', ц: 'ts', ч: 'ch', ш: 'sh', щ: 'sh', ъ: '', ы: 'i', ь: 'i', э: 'e', ю: 'yu', я: 'ya' };
/** A name whichever way round and in either alphabet: "GANSUKH BURTE" and "Бүртэ Гансүх" are the same person. */
export const nameKey = (name: string) => name.toLowerCase().split(/[\s.,-]+/).filter(Boolean)
  .map((w) => [...w].map((ch) => LATIN[ch] ?? ch).join('').replace(/w/g, 'v').replace(/kh/g, 'h').replace(/y/g, 'i').replace(/(.)\1+/g, '$1')).sort().join(' ');

export interface Diff { key: string; label: string; sheet: string; ours: string; /** Where it is written: our own columns, or the student's card (Bitrix24) */ to: 'own' | 'deal' | 'contact'; code: string; value: string; /** The card already says something else, so it isn't changed without a look */ clash: boolean }
export interface Pair { sheet: SheetStudent; row: Row; diffs: Diff[]; notes: { label: string; text: string }[] }
export interface Result { same: number; differ: Pair[]; onlySheet: SheetStudent[]; onlyOurs: Row[]; money: { due: number; received: number } }

export interface CompareCtx {
  prices: SheetPrice[];
  /** The consultant's name in the sheet → their Bitrix24 user */
  people: Record<string, string>;
  peopleNames: Record<string, string>;
  /** Slot (0-4) → school key → its id in that slot's list; and the degree's id by its Korean name */
  schoolIds: Map<string, string>[]; programId: (ko: string) => string | undefined; programName: (id: string) => string;
  genderId: (v: string) => string | undefined;
  /** Pairs someone made by hand: sheet code or name → deal */
  links: Record<string, number>;
}
export const sheetId = (s: SheetStudent) => s.code || s.name;
export const GENDER = 'UF_CRM_1788404690';

export function compare(book: SheetBook, rows: Row[], x: CompareCtx): Result {
  const free = new Set(rows);
  const find = (hit: (r: Row) => boolean) => { const all = [...free].filter(hit); return all.length === 1 ? all[0] : undefined; };
  const pairs = new Map<SheetStudent, Row>();
  const take = (s: SheetStudent, r?: Row) => { if (r && !pairs.has(s)) { pairs.set(s, r); free.delete(r); } };
  const samePerson = (s: SheetStudent, r: Row) => nameKey(r.contact?.name || r.title) === nameKey(s.name) || (digits(s.phone).length >= 8 && digits(r.contact?.phone || '').slice(-8) === digits(s.phone).slice(-8));
  // The surest first, for everyone, so a namesake can't take someone's place
  const passes: ((s: SheetStudent) => Row | undefined)[] = [
    (s) => rows.find((r) => free.has(r) && r.id === x.links[sheetId(s)]),
    (s) => (s.code ? find((r) => r.own?.[CODE] === s.code && samePerson(s, r)) : undefined),
    (s) => { const p = digits(s.phone).slice(-8); return p.length === 8 ? find((r) => digits(r.contact?.phone || '').endsWith(p)) || find((r) => digits(r.contact?.phone || '').endsWith(p) && nameKey(r.contact?.name || '') === nameKey(s.name)) : undefined; },
    (s) => (s.number ? find((r) => r.own?.[NUMBER] === s.number && nameKey(r.contact?.name || r.title) === nameKey(s.name)) : undefined),
    (s) => find((r) => nameKey(r.contact?.name || r.title) === nameKey(s.name)),
    // Only the code agrees: the name is spelt too differently, or the code was given to someone else by mistake
    (s) => (s.code ? find((r) => r.own?.[CODE] === s.code) : undefined),
  ];
  for (const pass of passes) for (const s of book.students) if (!pairs.has(s)) take(s, pass(s));

  const ko = new Map(x.prices.map((p) => [squash(p.nameKo), p]));
  const out: Result = { same: 0, differ: [], onlySheet: [], onlyOurs: [], money: { due: 0, received: 0 } };
  for (const s of book.students) {
    const row = pairs.get(s);
    if (!row) { out.onlySheet.push(s); continue; }
    const diffs: Diff[] = [];
    const notes = [...s.unread];
    const say = (code: string, v: string) => { const f = ownField(code); return f?.options?.find((o) => o.id === v)?.name.mn || (f?.type === 'money' && v ? Number(v).toLocaleString('en-US') : f?.type === 'boolean' ? (v ? '✓' : '') : v); };
    const ours = (code: string) => (code === SIGNED_ON ? String(raw(row, 'SIGNED') || '').slice(0, 10) : code === NUMBER ? String(raw(row, 'CONTRACT_NO') || '') : ownValue(row, code) || '');
    for (const [code, v] of Object.entries(s.own)) {
      const mine = ours(code);
      const equal = code === PARENT_PHONE ? digits(mine).slice(-8) === digits(v).slice(-8) && !!mine : ownField(code)?.type === 'money' ? !!mine && Number(mine) === Number(v) : squash(mine) === squash(v);
      if (!equal && !(ownField(code)?.type === 'money' && !mine && Number(v) === 0)) diffs.push({ key: code, label: ownField(code)!.name.mn, sheet: say(code, v), ours: say(code, mine), to: 'own', code, value: v, clash: false });
    }
    // Payments, notes and a cancellation ours has and theirs doesn't
    const theirs = (code: string) => code in s.own || s.unread.some((u) => u.label === ownField(code)?.name.mn);
    for (const [code, v] of Object.entries({ ...row.auto, ...row.own })) {
      if (!v || theirs(code) || !ownField(code) || !(/^OWN_(S\d_)?(PAY_|SERVICE|CANCEL_FEE|MEMO)|^OWN_EXAM_FEE|^OWN_CANCEL$/.test(code))) continue;
      const f = ownField(code)!;
      if (f.type === 'money' && Number(v) === 0) continue;
      // An empty cell on their side: our worked-out value must give way to a zero, a typed one is emptied
      if (f.type !== 'money' && !row.own?.[code]) continue;
      diffs.push({ key: code, label: f.name.mn, sheet: '', ours: say(code, v), to: 'own', code, value: f.type === 'money' && row.auto?.[code] ? '0' : '', clash: false });
    }
    // A changed payment takes our manager's check off; theirs says it was checked
    for (const n of LINES) {
      const ok = lineCode(PAY_OK, n);
      if (s.own[ok] === 'Y' && !diffs.some((d) => d.code === ok) && diffs.some((d) => ownField(d.code)?.check === ok)) diffs.push({ key: ok, label: ownField(ok)!.name.mn, sheet: '✓', ours: '✓', to: 'own', code: ok, value: 'Y', clash: false });
    }
    const card = (to: 'deal' | 'contact', code: string, label: string, sheet: string, mine: string, value: string) => diffs.push({ key: code, label, sheet, ours: mine, to, code, value, clash: !!mine });
    SLOTS.forEach((n) => {
      const name = s.schools[n - 1];
      const mine = row.schools?.[n - 1] || '';
      if (!name) { if (mine) card('deal', D.schools[n - 1], `${n}-р сургууль`, '', mine, ''); return; }
      const p = ko.get(squash(name));
      if (!p) { if (name !== '미정') notes.push({ label: `${n}-р сургууль`, text: name }); return; }
      if (p.key === universityKey(mine)) return;
      const id = x.schoolIds[n - 1]?.get(p.key);
      if (id) card('deal', D.schools[n - 1], `${n}-р сургууль`, name, mine, id); else notes.push({ label: `${n}-р сургууль`, text: name });
    });
    if (s.degree) {
      const id = x.programId(s.degree), mine = String(row.values?.[D.program] ?? '');
      if (id && id !== mine) card('deal', D.program, 'Хөтөлбөр', s.degree, mine && mine !== '0' ? x.programName(mine) : '', id);
      else if (!id) notes.push({ label: 'Хөтөлбөр', text: s.degree });
    }
    const who = x.people[s.consultant];
    if (who && String(row.assignedById ?? '') !== who) card('deal', 'ASSIGNED_BY_ID', 'Зөвлөх', s.consultant, x.peopleNames[String(row.assignedById)] || '', who);
    if (s.phone && digits(s.phone).length >= 8 && digits(row.contact?.phone || '').slice(-8) !== digits(s.phone).slice(-8)) card('contact', 'PHONE', 'Утас', s.phone, row.contact?.phone || '', s.phone);
    const born = String(row.contact?.values?.BIRTHDATE ?? '').slice(0, 10);
    if (s.birth && born !== s.birth) card('contact', 'BIRTHDATE', 'Төрсөн өдөр', s.birth, born, s.birth);
    const sex = s.gender && x.genderId(s.gender);
    if (sex && String(row.contact?.values?.[GENDER] ?? '') !== sex) card('contact', GENDER, 'Хүйс', s.gender, row.contact?.values?.[GENDER] ? '≠' : '', sex);
    const vals = { ...row.auto, ...Object.fromEntries(Object.entries(row.own || {}).filter(([, v]) => v)) };
    for (const n of LINES) { const m = lineMoney(vals, undefined, n); out.money.due += m.due; out.money.received += m.received; }
    if (diffs.length || notes.length) out.differ.push({ sheet: s, row, diffs, notes }); else out.same++;
  }
  out.onlyOurs = [...free].filter((r) => raw(r, 'CONTRACT') === 'Y');
  return out;
}

/** The requests that make one student say what the sheet says. Fields of the card that already hold something else are
 *  left alone unless `clashes` is on. */
export function changesFor(p: Pair, clashes: boolean): { path: string; fields: Record<string, string> }[] {
  const pick = (to: Diff['to']) => Object.fromEntries(p.diffs.filter((d) => d.to === to && (clashes || !d.clash)).map((d) => [d.code, d.value]));
  return [{ path: `/api/own/${p.row.id}`, fields: pick('own') }, { path: `/api/record/2/${p.row.id}`, fields: pick('deal') }, { path: `/api/record/2/${p.row.id}/contact`, fields: pick('contact') }]
    .filter((c) => Object.keys(c.fields).length > 0);
}

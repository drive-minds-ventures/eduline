// The Seoul team's sheet: fees by the price list, a row per school, and comparing with their own spreadsheet.
// Every student here is made up.
import { describe, expect, it } from 'vitest';
import { autoFees, lineMoney, linesOf, type SheetPrice } from '../shared/sheetMoney';
import { lineCode } from '../shared/ownFields';
import { guessSchool } from '../shared/schoolKo';
import { changesFor, compare, nameKey, readBook, readPrices, type CompareCtx } from '../web/sheetCompare';
import { withLines, type LineCtx } from '../web/sheetLines';
import { dateOf } from '../web/xlsxRead';
import { ownCode, raw } from '../web/sheet';
import { D } from '../shared/sheetTabs';
import type { Row } from '../web/lib';

const price = (key: string, nameKo: string, exam: number, service: number, grad = service): SheetPrice => ({ key, name: key, nameKo, examUg: exam, examGrad: exam, serviceUg: service, serviceGrad: grad });
const LIST = [price('gachon', '가천대', 150000, 0, 300000), price('inha', '인하대', 100000, 0), price('konkuk', '건국대', 90000, 0), price('yonsei', '연세대', 80000, 300000), price('korea', '고려대', 70000, 300000), price('ajou', '아주대', 60000, 100000)];
const prices = new Map(LIST.map((p) => [p.key, p]));

describe('fees from the price list', () => {
  const service = (schools: string[], grad = false, cancelled = false) => autoFees(schools, grad, cancelled, prices).map((f) => f.service);
  it('ask more for each further free university, and half for a second full one', () => {
    expect(service(['gachon', 'inha', 'konkuk'])).toEqual([0, 50000, 100000, null, null, null]);
    expect(service(['yonsei', 'gachon', 'korea', 'inha', 'ajou'])).toEqual([300000, 0, 150000, 50000, 100000, null]);
    expect(service(['gachon', 'gachon', 'inha'])).toEqual([0, 0, 50000, null, null, null]); // the same one twice moves nobody up
    expect(service(['gachon'], true)[0]).toBe(300000);
  });
  it('leave only the cancellation fee of a cancelled contract', () => {
    expect(autoFees(['yonsei', 'gachon'], false, true, prices).slice(0, 2)).toEqual([{ service: 0, exam: 0, cancel: 50000 }, { service: 0, exam: 0, cancel: null }]);
  });
  it('count what someone typed first, zero included', () => {
    const own = { OWN_SERVICE: '0', OWN_PAY_1_SUM: '200000', OWN_PAY_2_SUM: '-50000' };
    expect(lineMoney(own, { service: 300000, exam: 80000, cancel: null }, 1)).toEqual({ service: 0, exam: 80000, cancel: 0, due: 80000, received: 150000, owed: -70000 });
    expect(linesOf({ OWN_S6_MEMO: 'visa' }, ['a', '', 'b'])).toEqual([1, 3, 6]);
    expect([linesOf({}, ['', 'b']), linesOf({ OWN_PAY_1_SUM: '1' }, ['', 'b']), linesOf({}, [])]).toEqual([[2], [1, 2], [1]]);
  });
});

const names = new Map([[1, new Map([['11', 'Yonsei'], ['12', 'Gachon']])], [2, new Map([['717', 'Бакалавр']])]]);
const portal = { fields: { 2: { ...Object.fromEntries(D.schools.map((c) => [c, { iblockId: 1 }])), [D.program]: { iblockId: 2 }, [D.topik]: { items: [{ id: '2775', value: '3' }] } } } } as unknown as LineCtx['portal'];
const ctx: LineCtx = { portal, names, prices, rules: { free: [0, 50000], full: 300000, fullAgain: 150000, cancelled: 50000 } };
const deal = (id: number, name: string, phone: string, extra: Partial<Row> = {}): Row => ({ key: `2:${id}`, entityTypeId: 2, id, dealId: id, title: name, stageId: 'C9:PREPAYMENT_INVOICE', categoryId: 9, assignedById: 5, updatedTime: '', createdTime: '2026-12-01', contactId: id,
  opportunity: 300000, currencyId: 'KRW', contact: { id, name, phone, email: '' }, values: { [D.schools[0]]: '11', [D.schools[1]]: '12', [D.program]: '717', [D.topik]: '2775' }, own: {}, canEdit: true, ...extra });

describe('a row per student and school', () => {
  it('keeps each school\'s money apart and shows what was worked out', () => {
    const [a, b] = withLines([deal(1, 'Test Bat', '010-1111-2222')], ctx, true);
    expect([a.key, a.line, b.key, b.line]).toEqual(['2:1#1', 1, '2:1#2', 2]);
    expect([raw(a, 'OWN_SERVICE'), raw(a, 'TOTAL_DUE'), raw(b, 'OWN_SERVICE'), raw(b, 'TOTAL_DUE'), raw(a, 'OWN_LANG')]).toEqual(['300000', '380000|KRW', '0', '150000|KRW', 't3']);
    expect([ownCode(a, 'OWN_PAY_1_SUM'), ownCode(b, 'OWN_PAY_1_SUM'), ownCode(b, 'OWN_EXAM_FEE'), ownCode(b, 'OWN_CODE'), ownCode(b, 'SIGNED')]).toEqual(['OWN_PAY_1_SUM', 'OWN_S2_PAY_1_SUM', 'OWN_EXAM_FEE_2', 'OWN_CODE', 'OWN_SIGNED']);
  });
  it('take the contract\'s amount when no school is in the list, and the stage as a cancellation', () => {
    const none = { ...ctx, prices: new Map<string, SheetPrice>() };
    expect(raw(withLines([deal(1, 'A', '')], none, false)[0], 'TOTAL_DUE')).toBe('300000|KRW');
    const [lost] = withLines([deal(1, 'A', '', { stageId: 'C9:LOSE' })], ctx, false);
    expect([raw(lost, 'CANCELLED'), raw(lost, 'TOTAL_DUE')]).toEqual(['Y', '50000|KRW']);
  });
});

const REG = ['№', '코드', '날짜', '계약한 타입', '계약번호', '성함', '생년월일', '성별', '여권번호', '지원하고 있는 학교', '차수', '두번째 학교', '차수', '셋번째 학교', '차수', '네번째 학교', '차수', '다섯번째 학교', '차수', '전/학/석/박', '신입/ 편입', 'Topik / IELTS', '재학', '연락처', '부모님 연락처', '어학업체', '담당자', '너밍', '계약_취소', '계약 취소일'];
const PAGE = ['코드', '계약번호', '담당자', '계약일', '접수 차수', '계약유형', '학생명', '지원학교', '전/학/석/박', '생년월일', '성별', '여권번호', '비용합계', '수령합계', '팀장 확인', '미수령액', '수령일', '수령금액', '수령방법', '수령일', '수령금액', '수령방법', '수령일', '수령금액', '수령방법', '메모', '서비스비용', '전형료', '지불일', '지불방법', '계약취소비용\n(-금액으로 입력)', '지불일', '지불방법'];
const reg = (o: Record<number, string>) => REG.map((_, i) => o[i] ?? '');
const line = (o: Record<number, string>) => PAGE.map((_, i) => o[i] ?? '');
const PAGES = [
  { name: '전체 등록', rows: [['2'], REG,
    reg({ 1: 'S0001', 2: '46357', 3: '방문', 4: '3-72', 5: 'TEST BAT', 9: '연세대', 10: '1차', 11: '가천대', 19: '학사', 20: '신입', 21: 'TOPIK 3', 23: '1011112222', 26: 'A', 27: 'TRUE' }),
    reg({ 1: 'S0002', 2: '2026.12.03', 5: 'NOBODY HERE', 26: 'A', 28: '첫번째 접수', 29: '11 сар' })] },
  { name: 'A', rows: [[''], ['', '학생 정보'], PAGE,
    line({ 0: 'S0001-1', 6: 'TEST BAT', 12: '380000', 13: '380000', 14: 'TRUE', 16: '46360', 17: '380000', 18: '카카오계좌', 26: '300000', 27: '80000' }),
    line({ 0: 'S0001-2', 6: 'TEST BAT', 12: '150000', 13: '0', 26: '0', 27: '150000' }),
    line({ 0: 'X-1', 6: 'TEST BAT', 12: '119000', 13: '119000', 16: '2026.12.09', 17: '119,000', 18: '카드', 25: 'visa', 27: '119000' })] },
  { name: '전형료', rows: [['x'], ['학교명', '전형료\n(전문대·학사)', '전형료\n(석사·박사)', '서비스비용\n(전문대·학사)', '서비스비용\n(석사·박사)'], ['가천대', '150000', '', '0', '0'], ['미정', '', '', '', '']] },
];
const x: CompareCtx = { prices: LIST.map((p) => (p.key === 'yonsei' ? p : p)), people: {}, peopleNames: {}, schoolIds: Array.from({ length: 5 }, () => new Map([['yonsei', '11'], ['gachon', '12']])), programId: () => '717', programName: (i) => i, genderId: () => undefined, links: {} };

describe('comparing with the team\'s spreadsheet', () => {
  it('reads the register, the consultants\' pages and the price list', () => {
    const b = readBook(PAGES)!;
    expect(b.students[0]).toMatchObject({ code: 'S0001', schools: ['연세대', '가천대', '', '', ''], own: { OWN_HOW: 'visit', OWN_CONTRACT_NO: '3-72', OWN_ENTRY: 'new', OWN_LANG: 't3', OWN_TRANSLATE: 'Y', OWN_ROUND_1: '1', OWN_PAY_1_SUM: '380000', OWN_PAY_1_HOW: 'kakao', OWN_PAY_OK: 'Y', OWN_S2_SERVICE: '0', OWN_S6_MEMO: 'visa', OWN_S6_PAY_1_HOW: 'card' } });
    expect(b.students[1].own).toMatchObject({ OWN_CANCEL: '1', OWN_CANCEL_DATE: '11 сар' });
    expect(b.totals).toEqual({ due: 649000, received: 499000 });
    expect(readPrices(PAGES)).toEqual([{ nameKo: '가천대', examUg: 150000, examGrad: null, serviceUg: 0, serviceGrad: 0 }]);
    expect([dateOf('46357'), dateOf('2026.7.2'), dateOf('soon')]).toEqual(['2026-12-01', '2026-07-02', '']);
  });
  it('finds each difference, and nothing once the sheet\'s values are taken', () => {
    const b = readBook(PAGES)!;
    const ours = [deal(1, 'Бат Тест', '+82 10-1111-2222'), deal(3, 'Only Ours', '')];
    const r = compare(b, withLines(ours, ctx, false), x);
    expect([r.differ.length, r.same, r.onlySheet.map((s) => s.name), r.onlyOurs.map((o) => o.id)]).toEqual([1, 0, ['NOBODY HERE'], [3]]);
    const change = changesFor(r.differ[0], false);
    expect(change).toHaveLength(1); // the schools, degree and phone already agree
    expect(change[0].path).toBe('/api/own/1');
    const own = change[0].fields;
    expect(own).toMatchObject({ OWN_CODE: 'S0001', OWN_PAY_1_SUM: '380000', OWN_PAY_OK: 'Y' });
    expect(own).not.toHaveProperty('OWN_SERVICE'); // worked out the same
    const again = compare(b, withLines([{ ...ours[0], own }], ctx, false), x);
    expect([again.same, again.differ, again.money]).toEqual([1, [], { due: 649000, received: 499000 }]);
  });
  it('doesn\'t overwrite the card in bulk where it says something else', () => {
    const r = compare(readBook(PAGES)!, withLines([deal(1, 'Bat Test', '01011112222', { values: { [D.schools[0]]: '12', [D.program]: '717' } })], ctx, false), x);
    expect(changesFor(r.differ[0], false).find((c) => c.path.startsWith('/api/record'))?.fields).toEqual({ [D.schools[1]]: '12' });
    expect(changesFor(r.differ[0], true).find((c) => c.path.startsWith('/api/record'))?.fields).toEqual({ [D.schools[0]]: '11', [D.schools[1]]: '12' });
  });
  it('doesn\'t trust a code given to someone else by mistake', () => {
    const r = compare(readBook(PAGES)!, withLines([deal(4, 'Someone Else', '', { own: { OWN_CODE: 'S0001' } }), deal(1, 'Bat Test', '01011112222')], ctx, false), x);
    expect(r.differ.map((p) => p.row.id)).toEqual([1]);
  });
  it('keeps the confirmed fee\'s date when the sum is typed', () => {
    const paid = (own: Record<string, string>) => withLines([deal(1, 'A', '', { values: { UF_CRM_1789181770267: '2026-12-05' }, own })], ctx, false)[0].auto;
    expect([paid({})?.OWN_PAY_1_DATE, paid({ OWN_PAY_1_SUM: '5' })?.OWN_PAY_1_DATE, paid({ OWN_PAY_2_SUM: '5' })?.OWN_PAY_1_SUM, paid({ OWN_PAY_1_SUM: '0' })?.OWN_PAY_1_DATE]).toEqual(['2026-12-05', '2026-12-05', '300000', undefined]);
  });
  it('takes the reason and the translator\'s notes from their own pages', () => {
    const b = readBook([...PAGES, { name: '계약 취소', rows: [['Код', 'Гэрээ хийсэн огноо', 'Гэрээ цуцалсан огноо', '계약번호', 'Нэр', 'Цуцалсан 접수', 'Сургууль', 'Шалтгаан'], ['S0002', '', '', '', 'NOBODY HERE', '', '', 'made-up reason']] },
      { name: '너밍', rows: [['№', 'Код', 'Огноо', 'Нэр', 'Сургууль', 'Төлөв', 'Тэмдэглэл'], ['1', 'S0001', '', 'TEST BAT', '', '', 'made-up note']] }])!;
    expect([b.students[1].own.OWN_CANCEL_WHY, b.students[0].own.OWN_TR_NOTE]).toEqual(['made-up reason', 'made-up note']);
  });
  it('knows a name either way round and in either alphabet', () => {
    expect(nameKey('BAT-ERDENE SARNAI')).toBe(nameKey('Сарнай Бат-Эрдэнэ'));
    expect(guessSchool('한양대(ERICA)', [{ key: 'hanyanguniversity', name: '' }, { key: 'hanyanguniversityerica', name: '' }])).toBe('hanyanguniversityerica');
    expect(guessSchool('한양대(서울)', [{ key: 'hanyanguniversity', name: '' }, { key: 'hanyanguniversityerica', name: '' }])).toBe('');
    expect(lineCode('OWN_EXAM_FEE', 3)).toBe('OWN_EXAM_FEE_3');
  });
});

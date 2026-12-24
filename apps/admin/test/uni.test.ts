import { describe, expect, it } from 'vitest';
import type { UniRow } from '@eduline/api';
import { readPaste, splitCells } from '../web/uniPaste';
import { countUni, sectionsOf, universityTable } from '../web/uni';

// Made-up students in the layout of the real spreadsheet.
const HEAD = '№\t이름\t성별\t생년월일\t여권번호\t수험번호\t지원학과\t신입학/편입\t비자 종류\tTOPIK\tIELTS\t수료증\t담당자\t국가\t합격 여부\t입학 여부\t포기 사유\t비자 변경\t최종 입학';
const LAN = '1\tTRAN TEST LAN\tF\t2003-05-06\tP100\t2027-1\t경영학과\t신입학\tD4\tTOPIK 4\t없음\t\t김선생\t베트남\t합격\t입학\t\t허가\t최종입학';

describe('pasting the spreadsheet', () => {
  it('sorts cells into columns, with the section as degree and round', () => {
    const p = readPaste(`학부 2차\n${HEAD}\n${LAN}\n2\n대학원\n${HEAD}\n1\tMYAT TEST\tM\t\t\t\tMBA\t\t\t\t\t\t\t미얀마\t불합격`);
    expect(p.noHeading).toBe(false);
    expect(p.rows).toHaveLength(2);
    expect(p.rows[0]).toMatchObject({ name: 'TRAN TEST LAN', gender: 'F', birthDate: '2003-05-06', passport: 'P100', consultant: '김선생', nationality: '베트남' });
    expect(p.rows[0].fields).toEqual({ degree: '학부', round: '2', examNo: '2027-1', major: '경영학과', entry: '신입학', visaType: 'D4', topik: 'TOPIK 4', ielts: '없음', result: '합격', enrol: '입학', visa: '허가', final: '최종입학' });
    expect(p.rows[1].fields).toEqual({ degree: '대학원', major: 'MBA', result: '불합격' });
  });
  it('knows the headings some tabs change, and says which it doesn’t', () => {
    const p = readPaste('대학교 이름\t이름 /영어/\t한국어 이름\t여권번호\t지원학과\t지원학과 (2지망)\t비자 여부\t기숙사\n가천대\tTEST A\t테스트\tM1\t간호학과\t미술학과\t불허\t예');
    expect(p.unknown).toEqual(['기숙사']);
    expect(p.rows[0]).toMatchObject({ name: 'TEST A', nameKo: '테스트', fields: { major: '간호학과', major2: '미술학과', visa: '불허' } });
  });
  it('needs the heading row, and reads quoted cells', () => {
    expect(readPaste(LAN)).toMatchObject({ noHeading: true, rows: [] });
    expect(splitCells('a\t"two\nlines ""x"""\r\nb')).toEqual([['a', 'two lines "x"'], ['b']]);
  });
});

const row = (name: string, values: Record<string, string>, missing: string[] = []): UniRow & { passport: string } => ({
  key: name, entityTypeId: 0, itemId: 0, stageId: '', studentId: 1, name, gender: 'f', birthDate: '2003-05-06', nationality: 'VN', hasPassport: true, passport: 'P1',
  school: 'Inha', intake: '2027-spring', consultant: { id: 'a:1', name: 'Secret Consultant' }, values, locked: [], missing, mine: true, canEdit: true,
});

describe('one university', () => {
  const rows = [row('C', { degree: 'master' }), row('B', { degree: 'bachelor', round: '2', result: 'accepted', enrol: 'no', reason: 'private reason', note: 'private note' }, ['examNo']), row('A', { degree: 'bachelor', round: '1', result: 'accepted', enrol: 'yes', visa: 'approved', final: 'yes' })];
  it('is sectioned like the spreadsheet and counted', () => {
    expect(sectionsOf(rows).map((s) => `${s.degree}${s.round}`)).toEqual(['bachelor1', 'bachelor2', 'master']);
    expect(countUni(rows)).toEqual({ applied: 3, accepted: 2, enrol: 1, visa: 1, final: 1, missing: 1 });
  });
  it('goes to the university in Korean, without our own columns', () => {
    const t = universityTable(rows);
    expect(t[1].slice(0, 10)).toEqual(['1', 'A', '', 'F', '2003-05-06', '베트남', 'P1', '', '학부', '1차']);
    expect(t.every((r) => r.length === t[0].length)).toBe(true);
    expect(JSON.stringify(t)).not.toMatch(/Secret|private/);
  });
});

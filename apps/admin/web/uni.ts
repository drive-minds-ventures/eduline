// The University lists page's data: the hook that reads it, how rows are counted and grouped, and the Excel list that
// goes to a university (in Korean, without our own columns).
import { useQuery } from '@tanstack/react-query';
import type { UniLists, UniRow } from '@eduline/api';
import { api } from './api';
import type { Me } from './lib';
import { buildXlsx, download } from './xlsx';

export const U = '/api/uni-lists';
const TEAMS = ['d2mn', 'd2kr', 'mgmt', 'acc_mn', 'acc_kr'];

/** Who gets the page: the D2 teams on their students, management and accounting to read (backend uniAccessOf). */
export const seesUni = (me: Me) => me.persona.role === 'admin' || me.persona.teams.some((t) => TEAMS.includes(t));

const who = (me: Me) => `${me.persona.bitrixUserId}:${me.persona.viewAs?.label || ''}`;
export const useUniLists = (me: Me, intake: string | null) => useQuery({
  queryKey: ['uni', who(me), intake],
  queryFn: () => api.get<UniLists>(intake === null ? U : `${U}?intake=${encodeURIComponent(intake)}`),
  placeholderData: (prev) => prev,
});
export const useUniMissing = (me: Me) => useQuery({
  queryKey: ['uni', 'missing', who(me)], enabled: seesUni(me), refetchInterval: 600_000,
  queryFn: () => api.get<{ count: number; intake: string }>(`${U}/missing`),
});

export const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

const sameApplicant = (a: UniRow, b: UniRow) => (a.studentId ? a.studentId === b.studentId : !b.studentId && a.name === b.name && a.birthDate === b.birthDate) && same(a.school, b.school);
/** A student with two applications to one university: what tells this one apart ("2-р ээлж · Хууль"). Empty for the others. */
export const whichApplication = (rows: UniRow[], r: UniRow, rounds: Record<string, string>) => (rows.some((o) => o.key !== r.key && sameApplicant(o, r))
  ? [rounds[r.values.round], r.values.major].filter(Boolean).join(' · ') || r.key.split('-')[1] : '');

export interface Counts { applied: number; accepted: number; enrol: number; visa: number; final: number; missing: number }
export const countUni = (rows: UniRow[]): Counts => {
  const n = (f: (r: UniRow) => boolean) => rows.filter(f).length;
  return {
    applied: rows.length, accepted: n((r) => r.values.result === 'accepted'), enrol: n((r) => r.values.enrol === 'yes'),
    visa: n((r) => r.values.visa === 'approved'), final: n((r) => r.values.final === 'yes'), missing: n((r) => r.missing.length > 0),
  };
};

export function groupUni(rows: UniRow[], key: (r: UniRow) => string): { key: string; rows: UniRow[] }[] {
  const by = new Map<string, UniRow[]>();
  for (const r of rows) { const k = key(r); by.set(k, [...(by.get(k) || []), r]); }
  return [...by.entries()].map(([k, list]) => ({ key: k, rows: list }));
}

const DEGREES = ['bachelor', 'master', 'doctor', 'college', 'language', ''];
/** The spreadsheet's sections: undergraduate round 1, round 2, graduate round 1… Rows without a degree come last. */
export const sectionsOf = (rows: UniRow[]) => groupUni(rows, (r) => `${r.values.degree || ''}|${r.values.round || ''}`)
  .map((g) => { const [degree, round] = g.key.split('|'); return { ...g, degree, round }; })
  .sort((a, b) => DEGREES.indexOf(a.degree) - DEGREES.indexOf(b.degree) || (a.round || '9').localeCompare(b.round || '9'));

/* ───────────── The list for the university ───────────── */

const KO: Record<string, Record<string, string>> = {
  degree: { bachelor: '학부', master: '대학원(석사)', doctor: '대학원(박사)', college: '전문대', language: '어학원' },
  entry: { new: '신입학', transfer: '편입학' },
  result: { accepted: '합격', rejected: '불합격' },
  enrol: { yes: '입학', no: '입학 포기' },
  ownTest: { passed: '합격', failed: '불합격' },
  nation: { MN: '몽골', VN: '베트남', MM: '미얀마', UZ: '우즈베키스탄', CN: '중국', KZ: '카자흐스탄', NP: '네팔', ID: '인도네시아', PH: '필리핀', KH: '캄보디아' },
};
export const intakeKo = (intake: string) => {
  const [y, s] = intake.split('-');
  return s ? `${y}년 ${s === 'fall' ? '9월' : '3월'}` : '';
};

export function universityTable(rows: (UniRow & { passport: string })[]): string[][] {
  const head = ['№', '이름', '한국어 이름', '성별', '생년월일', '국적', '여권번호', '수험번호', '과정', '차수', '지원학과', '신입학/편입', '비자 종류', 'TOPIK', 'IELTS', '수료증', '합격 여부', '입학 여부'];
  // Only some universities have these, as in the spreadsheet: a column appears when somebody has an answer in it
  const extra = ([['ownTest', '자체시험'], ['scholarship', '장학금'], ['enrolMajor', '입학하는 학과']] as const).filter(([k]) => rows.some((r) => r.values[k]));
  const ordered = sectionsOf(rows).flatMap((s) => s.rows as (UniRow & { passport: string })[]);
  return [[...head, ...extra.map(([, label]) => label)], ...ordered.map((r, i) => {
    const v = r.values;
    return [String(i + 1), r.name, v.nameKo || '', { m: 'M', f: 'F' }[r.gender] || '', r.birthDate, KO.nation[r.nationality] || r.nationality, r.passport, v.examNo || '',
      KO.degree[v.degree] || '', v.round ? `${v.round}차` : '', [v.major, v.major2].filter(Boolean).join(' / '), KO.entry[v.entry] || '', v.visaType || '', v.topik || '', v.ielts || '', v.cert || '',
      KO.result[v.result] || '', KO.enrol[v.enrol] || '', ...extra.map(([k]) => KO[k]?.[v[k]] || v[k] || '')];
  })];
}

export function saveUniversityXlsx(school: string, intake: string, rows: (UniRow & { passport: string })[]) {
  const title = `${school} ${intakeKo(intake)} 지원자 명단`;
  const data = buildXlsx({ title, table: universityTable(rows), freezeCols: 2 }, `유학원: Eduline · ${rows.length}명`);
  download(`${title}.xlsx`, data, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
}

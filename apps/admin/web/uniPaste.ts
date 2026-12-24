// Reads what someone copied from the spreadsheet of a university's applicants: tab-separated cells, a heading row
// (이름, 여권번호, …) and, between the rows, section titles such as "학부 2차" that give the degree and the round.
// Only sorts cells into columns: the server reads the values themselves (backend crm/unilists_own.go).

export interface PastedRow {
  name: string; nameKo: string; gender: string; birthDate: string; nationality: string; passport: string; consultant: string;
  fields: Record<string, string>;
}
export interface Pasted { rows: PastedRow[]; unknown: string[]; noHeading: boolean }

const squash = (s: string) => s.replace(/\s+/g, '').toLowerCase();

// heading → column; "f:" = one of the row's fields. The first match wins, so the longer names come first.
const HEADINGS: [RegExp, string][] = [
  [/^(№|no\.?|번호|순번)$/, 'skip'],
  [/한국어이름|한글이름|한글성명/, 'nameKo'], [/^(이름|성명|영문이름|name)|이름\/영어/, 'name'],
  [/성별|gender/, 'gender'], [/생년월일|birth/, 'birthDate'], [/여권|passport/, 'passport'], [/국가|국적|nationality/, 'nationality'], [/담당자/, 'consultant'],
  [/수험번호|접수번호/, 'f:examNo'], [/입학하는학과/, 'f:enrolMajor'], [/2지망/, 'f:major2'], [/지원학과|학과|전공|major/, 'f:major'], [/신입학|편입/, 'f:entry'],
  [/비자종류/, 'f:visaType'], [/비자(변경|여부)/, 'f:visa'], [/topik/, 'f:topik'], [/ielts/, 'f:ielts'], [/수료증/, 'f:cert'],
  [/합격여부/, 'f:result'], [/최종입학/, 'f:final'], [/입학여부/, 'f:enrol'], [/포기사유/, 'f:reason'], [/자체시험/, 'f:ownTest'], [/장학금/, 'f:scholarship'], [/대학명|대학교이름/, 'skip'],
];
const columnOf = (heading: string) => HEADINGS.find(([re]) => re.test(squash(heading)))?.[1];

/** Cells of a copied range. A cell with a line break or a quote arrives in quotes. */
export function splitCells(text: string): string[][] {
  const rows: string[][] = [[]];
  let cell = '', quoted = false;
  const end = () => { rows[rows.length - 1].push(cell.trim()); cell = ''; };
  const src = text.replace(/\r\n?/g, '\n');
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (quoted) {
      if (c === '"' && src[i + 1] === '"') { cell += '"'; i++; } else if (c === '"') quoted = false; else cell += c === '\n' ? ' ' : c;
    } else if (c === '"' && cell === '') quoted = true;
    else if (c === '\t') end();
    else if (c === '\n') { end(); rows.push([]); } else cell += c;
  }
  end();
  return rows.filter((r) => r.some(Boolean));
}

const sectionOf = (s: string) => {
  const w = squash(s);
  if (!/학부|대학원|석사|박사|어학|전문|\d차/.test(w) || w.length > 20) return null;
  const degree = /박사/.test(w) ? '박사' : /대학원|석사/.test(w) ? '대학원' : /전문/.test(w) ? '전문대' : /어학/.test(w) ? '어학원' : /학부/.test(w) ? '학부' : '';
  return { degree, round: w.match(/([1-5])차/)?.[1] || '' };
};

export function readPaste(text: string): Pasted {
  const out: Pasted = { rows: [], unknown: [], noHeading: true };
  let columns: (string | undefined)[] = [];
  let section = { degree: '', round: '' };
  for (const cells of splitCells(text)) {
    const filled = cells.filter(Boolean);
    const known = cells.map(columnOf);
    if (known.filter((c) => c && c !== 'skip').length >= 3 && known.includes('name')) {
      columns = known;
      out.noHeading = false;
      cells.forEach((c, i) => { if (c && !known[i] && !out.unknown.includes(c)) out.unknown.push(c); });
      continue;
    }
    if (filled.length <= 2 && filled.length > 0) {
      const s = filled.map(sectionOf).find(Boolean);
      if (s) { section = s; continue; }
    }
    if (!columns.length) continue;
    const row: PastedRow = { name: '', nameKo: '', gender: '', birthDate: '', nationality: '', passport: '', consultant: '', fields: {} };
    if (section.degree) row.fields.degree = section.degree;
    if (section.round) row.fields.round = section.round;
    let any = false;
    cells.forEach((v, i) => {
      const c = columns[i];
      if (!v || !c || c === 'skip') return;
      any = true;
      if (c.startsWith('f:')) { const f = c.slice(2); row.fields[f] = f === 'major2' || !row.fields[f] ? v : row.fields[f]; } else (row as unknown as Record<string, string>)[c] = v;
    });
    // A numbered row nobody was written on yet has only its number.
    if (any && (row.name || row.passport)) out.rows.push(row);
  }
  return out;
}

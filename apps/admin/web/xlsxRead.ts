// Reads an Excel file (as Google Sheets downloads it) into plain cells, in the browser: nothing of it is uploaded.
import { strFromU8, unzipSync } from 'fflate';

/** One page: rows of cells, "" where empty. Numbers and dates come as the number Excel keeps. */
export interface BookPage { name: string; rows: string[][] }

const colOf = (ref: string) => [...ref.replace(/\d+/g, '')].reduce((n, c) => n * 26 + c.charCodeAt(0) - 64, 0) - 1;
const els = (n: Element | Document, tag: string) => [...n.getElementsByTagNameNS('*', tag)];
/** A string's text without the reading aids (<rPh>) East Asian files carry. */
const textOf = (n: Element) => els(n, 't').filter((x) => x.parentElement?.localName !== 'rPh').map((x) => x.textContent || '').join('');

export function readXlsx(data: Uint8Array): BookPage[] {
  const files = unzipSync(data);
  const xml = (path: string) => (files[path] ? new DOMParser().parseFromString(strFromU8(files[path]), 'application/xml') : null);
  const book = xml('xl/workbook.xml');
  if (!book) throw new Error('not an xlsx file');
  const strings = els(xml('xl/sharedStrings.xml') || new DOMParser().parseFromString('<x/>', 'application/xml'), 'si').map(textOf);
  const rels = new Map(els(xml('xl/_rels/workbook.xml.rels')!, 'Relationship').map((r) => [r.getAttribute('Id'), r.getAttribute('Target') || '']));
  return els(book, 'sheet').map((s) => {
    const id = [...s.attributes].find((a) => a.localName === 'id' && a.name !== 'sheetId')?.value || '';
    const target = rels.get(id) || '';
    const doc = xml(target.startsWith('/') ? target.slice(1) : `xl/${target}`);
    const rows: string[][] = [];
    for (const row of doc ? els(doc, 'row') : []) {
      const at = Number(row.getAttribute('r')) - 1;
      const cells: string[] = [];
      for (const c of els(row, 'c')) {
        const type = c.getAttribute('t');
        const v = els(c, 'v')[0]?.textContent ?? '';
        const value = type === 's' ? strings[Number(v)] ?? '' : type === 'inlineStr' ? textOf(c) : type === 'b' ? (v === '1' ? 'TRUE' : 'FALSE') : type === 'e' ? '' : v;
        cells[colOf(c.getAttribute('r') || '')] = value.trim();
      }
      rows[at] = Array.from(cells, (x) => x ?? '');
    }
    return { name: s.getAttribute('name') || '', rows: Array.from(rows, (r) => r ?? []) };
  });
}

/** Excel's day number, or a date written as text ("2026.07.22"), as "2026-07-22"; "" when it is neither. */
export function dateOf(v: string): string {
  if (/^\d{5}(\.\d+)?$/.test(v)) return new Date(Math.round((Number(v) - 25569) * 86400e3)).toISOString().slice(0, 10);
  const m = /^(\d{4})\s*[.\-/년]\s*(\d{1,2})\s*[.\-/월]\s*(\d{1,2})/.exec(v);
  return m ? `${m[1]}-${m[2].padStart(2, '0')}-${m[3].padStart(2, '0')}` : '';
}

// The pure part of turning a PDF into a post (postImport.ts): no browser, no network, so the tests run it in Node.

export interface Line {
  text: string;
  size: number;
  y: number;
  /** Space above the line (from the previous line's baseline). */
  gap: number;
  /** Where the line starts and ends, across the page. */
  x: number;
  right: number;
  /** The line split at wide gaps: more than one cell is a table row (or columns). */
  cells: string[];
  /** The text pieces, left to right. */
  parts: { x: number; end: number; str: string }[];
  /** A picture on the page here (its uploaded key) instead of text. */
  image?: string;
}

const BULLET = /^\s*([•●▪◦■□➢►✓✔·\-–—*])\s+/;
const NUMBERED = /^\s*(\d{1,2})[.)]\s+/;

export interface PdfItem { str: string; transform: number[]; width: number; height: number; hasEOL?: boolean }

/** The first paragraph that is plain text, cut to 300 characters (the summary's limit), on a word. */
export function summaryOf(blocks: string[]): string {
  const p = blocks.find((b) => b && !/^(#|-|\d+\.|!\[|\[|>|\|)/.test(b));
  if (!p) return '';
  const text = p.replace(/[*_`]/g, '').replace(/\s+/g, ' ').trim();
  if (text.length <= 280) return text;
  const cut = text.slice(0, 280);
  return `${cut.slice(0, cut.lastIndexOf(' ') > 200 ? cut.lastIndexOf(' ') : 280)}…`;
}

/** Text pieces → lines, top to bottom, each with its font size and the gap above it. */
export function linesOf(items: PdfItem[]): Line[] {
  const rows: { y: number; size: number; parts: PdfItem[] }[] = [];
  for (const it of items) {
    if (!it.str.trim()) continue; // spaces come back from the gaps between pieces
    const y = it.transform[5];
    const size = Math.round(Math.hypot(it.transform[2], it.transform[3]) * 10) / 10 || it.height;
    const row = rows.find((r) => Math.abs(r.y - y) <= Math.max(2, size * 0.3));
    if (row) {
      row.parts.push(it);
      row.size = Math.max(row.size, size);
    } else rows.push({ y, size, parts: [it] });
  }
  rows.sort((a, b) => b.y - a.y); // PDF y grows upwards
  return rows.map((r, i) => {
    r.parts.sort((a, b) => a.transform[4] - b.transform[4]);
    let text = '';
    let end = -Infinity;
    const cells: string[] = [''];
    for (const p of r.parts) {
      const x = p.transform[4];
      if (text && x - end > r.size * 1.8) cells.push(''); // a column gap
      else if (text && x - end > r.size * 0.15 && !text.endsWith(' ') && !p.str.startsWith(' ')) {
        text += ' ';
        cells[cells.length - 1] += ' ';
      }
      if (text && cells[cells.length - 1] === '' && !text.endsWith(' ')) text += ' ';
      text += p.str;
      cells[cells.length - 1] += p.str;
      end = x + p.width;
    }
    const first = r.parts[0];
    return {
      text: text.replace(/\s+/g, ' '), size: r.size, y: r.y, gap: i === 0 ? Infinity : rows[i - 1].y - r.y,
      x: first.transform[4], right: end, cells: cells.map((c) => c.replace(/\s+/g, ' ').trim()).filter(Boolean),
      parts: r.parts.map((p) => ({ x: p.transform[4], end: p.transform[4] + p.width, str: p.str })),
    };
  });
}

/** The body text's size: the one most characters are set in. */
function bodySize(lines: Line[]): number {
  const count = new Map<number, number>();
  for (const l of lines) count.set(Math.round(l.size), (count.get(Math.round(l.size)) || 0) + l.text.length);
  let best = 11;
  let most = 0;
  count.forEach((n, size) => { if (n > most) { most = n; best = size; } });
  return best;
}

const norm = (s: string) => s.toLowerCase().replace(/\d+/g, '#').replace(/\s+/g, ' ').trim();

/** Header and footer lines: the same text (numbers aside) at the top or bottom of most pages. */
function repeatedLines(pages: Line[][]): Set<string> {
  const out = new Set<string>();
  if (pages.length < 2) return out;
  const seen = new Map<string, number>();
  for (const lines of pages) {
    const edge = new Set([...lines.slice(0, 2), ...lines.slice(-2)].map((l) => norm(l.text)));
    edge.forEach((t) => seen.set(t, (seen.get(t) || 0) + 1));
  }
  seen.forEach((n, t) => { if (t && n >= Math.max(2, Math.ceil(pages.length * 0.6))) out.add(t); });
  return out;
}

/** A table row: two or more cells, the first not just a list marker ("1.", "•": that line is a list item). */
const isRow = (l: Line) => l.cells.length >= 2 && !/^([•●▪◦■□➢►✓✔·\-–—*]|\d{1,2}[.)])$/.test(l.cells[0]);

/**
 * A table whose columns fit their text has narrow gaps between cells, but its cells line up: a piece that starts at
 * the same x as a piece in a neighbouring line (not at the line's start) begins a cell. Lines get their cells again.
 */
function alignColumns(lines: Line[]): Line[] {
  const starts = (l: Line) => l.parts.slice(1).map((p) => Math.round(p.x));
  return lines.map((l, i) => {
    if (l.parts.length < 2) return l;
    const near = [lines[i - 1], lines[i + 1]].filter((n): n is Line => !!n && n.parts.length >= 2);
    const anchors = new Set(near.flatMap(starts).flatMap((x) => [x - 1, x, x + 1]));
    const cells: string[] = [];
    let end = -Infinity;
    for (const p of l.parts) {
      const gap = p.x - end;
      const newCell = !cells.length || gap > l.size * 1.8 || (gap > l.size * 0.2 && anchors.has(Math.round(p.x)));
      if (newCell) cells.push(p.str);
      else cells[cells.length - 1] += (gap > l.size * 0.15 && !p.str.startsWith(' ') ? ' ' : '') + p.str;
      end = p.end;
    }
    const clean = cells.map((c) => c.replace(/\s+/g, ' ').trim()).filter(Boolean);
    return clean.length > l.cells.length ? { ...l, cells: clean } : l;
  });
}

/** PDF pages (lines of text, or a scanned page's picture key) → the post's title, summary and markdown body. */
export function markdownFromPages(pages: (Line[] | { scan: string })[]): { title: string; summary: string; body: string } {
  const textPages = pages.filter((p): p is Line[] => Array.isArray(p));
  const repeated = repeatedLines(textPages);
  const body = bodySize(textPages.flat());
  const blocks: string[] = [];
  let title = '';
  let titleOpen = false; // the title's next line (same size, right under it) continues it
  pages.forEach((p, i) => {
    if (!Array.isArray(p)) {
      blocks.push(`![Хуудас ${i + 1}](${p.scan})`);
      return;
    }
    let para = '';
    let list = false;
    let textBullet = false; // the item began with a written "•" or "1.": its wrapped lines sit further in
    const flush = () => {
      if (para.trim()) blocks.push(para.trim());
      para = '';
      list = false;
      textBullet = false;
    };
    // A page number is a bare number at the page's top or bottom, or in small print ("2027" in a title is not).
    const pageNo = (l: Line, at: number) => /^(\d{1,4}|-\s*\d{1,4}\s*-|page \d+.*|\d+\s*\/\s*\d+)$/i.test(l.text.trim())
      && l.size < body * 1.15 && (at < 1 || at >= p.length - 2 || Math.round(l.size) < body);
    const kept = alignColumns(p.filter((l, at) => l.image || (l.text.trim() && !pageNo(l, at) && !repeated.has(norm(l.text.trim())))));
    // The body text's left edge and full width on this page: a list item starts further in and ends short.
    const plain = kept.filter((l) => Math.round(l.size) === body && l.cells.length < 2);
    const left = plain.length ? Math.min(...plain.map((l) => l.x)) : 0;
    const full = plain.length ? Math.max(...plain.map((l) => l.right)) - left : 0;
    const indented = (l: Line) => full > 0 && l.x > left + l.size * 1.2 && Math.round(l.size) === body;
    const long = (l: Line) => full > 0 && l.right - left > full * 0.85;
    for (let k = 0; k < kept.length; k++) {
      const l = kept[k];
      const text = l.text.trim();
      if (l.image) {
        flush();
        titleOpen = false;
        blocks.push(`![](${l.image})`);
        continue;
      }
      // A table: two or more rows in a row with the same number of cells (two or more).
      if (isRow(l)) {
        let end = k + 1;
        while (end < kept.length && isRow(kept[end]) && kept[end].cells.length === l.cells.length && kept[end].gap < kept[end].size * 2.4) end++;
        if (end - k >= 2) {
          flush();
          const rows = kept.slice(k, end).map((r) => `| ${r.cells.map((c) => c.replace(/\|/g, '\\|')).join(' | ')} |`);
          blocks.push([rows[0], `|${' --- |'.repeat(l.cells.length)}`, ...rows.slice(1)].join('\n'));
          k = end - 1;
          continue;
        }
      }
      const level = l.size >= body * 1.45 ? 2 : l.size >= body * 1.15 && text.length < 120 ? 3 : 0;
      if (level !== 2) titleOpen = false;
      if (level) {
        // A heading's second line (same size, right under it) continues it.
        const prev = blocks[blocks.length - 1];
        if (!para && l.gap < l.size * 1.6 && (titleOpen || prev?.startsWith('#'.repeat(level) + ' '))) {
          if (titleOpen) title += ` ${text}`;
          else blocks[blocks.length - 1] = `${prev} ${text}`;
          continue;
        }
        flush();
        if (!title && i === 0 && level === 2) {
          title = text;
          titleOpen = true;
        } else blocks.push(`${'#'.repeat(level)} ${text}`);
        continue;
      }
      const bullet = text.match(BULLET);
      const num = text.match(NUMBERED);
      if (bullet || num) {
        flush();
        para = bullet ? `- ${text.slice(bullet[0].length)}` : `${num![1]}. ${text.slice(num![0].length)}`;
        list = true;
        textBullet = true;
        continue;
      }
      // An indented short line whose bullet was drawn, not written (Word, Chrome): a list item, unless it carries on
      // the long line before it (an item that wrapped), or it's a paragraph's indented first line.
      const prev = kept[k - 1];
      const next = kept[k + 1];
      const itemLike = indented(l) && l.gap < l.size * 2.6;
      const nextIsItem = !!next && indented(next) && next.x === l.x;
      const carries = list && !!prev && l.gap < l.size * 1.6 && ((long(prev) && (textBullet || Math.abs(prev.x - l.x) < 1)) || /^\p{Ll}/u.test(text));
      if (itemLike && !carries && (list || nextIsItem)) {
        flush();
        para = `- ${text}`;
        list = true;
        continue;
      }
      if (list && !carries && !(textBullet && l.gap < l.size * 1.6 && l.x > left + 1)) flush(); // the list ended
      if (para && (l.gap > l.size * 1.7 || (!list && /[.!?:;»"]$/.test(para) && l.gap > l.size * 1.35))) flush();
      if (!para) para = text;
      else if (para.endsWith('-') && !para.endsWith(' -')) para = para.slice(0, -1) + text; // word broken across lines
      else para += ` ${text}`;
    }
    flush();
  });
  const md = joinBlocks(blocks);
  return { title, summary: summaryOf(blocks), body: md };
}

const LIST_LINE = /^(-|\d+\.) /;

/** Blocks → markdown: a blank line between blocks, but consecutive list items stay one list. */
export function joinBlocks(blocks: string[]): string {
  return blocks.reduce((acc, b, i) => acc + (i === 0 ? '' : LIST_LINE.test(blocks[i - 1]) && LIST_LINE.test(b) ? '\n' : '\n\n') + b, '');
}

/**
 * A Word file's paragraphs after mammoth, tidied: many files make headings by setting a short line in bold instead of
 * using a Heading style, so a short paragraph that is bold all through becomes a ### heading. The first heading is the
 * post's title.
 */
export function refineBlocks(blocks: string[]): { title: string; blocks: string[] } {
  const out = blocks.map((b) => {
    const bold = b.match(/^\*\*([^*]+)\*\*:?$/);
    return bold && bold[1].length <= 100 && !/[.!?]$/.test(bold[1].trim()) ? `### ${bold[1].trim()}` : b;
  });
  let title = '';
  if (out[0]?.startsWith('#')) title = out.shift()!.replace(/^#+ /, '');
  return { title, blocks: out };
}

/* ───────────── Pictures on a page ───────────── */

/** A box on the page in PDF units (origin bottom left). */
export interface Rect { x0: number; y0: number; x1: number; y1: number }

/** The operator ids pdf.js uses (pdfjs.OPS), passed in so this file needs no pdf.js. */
export interface ImageOps { save: number; restore: number; transform: number; images: number[] }

type Matrix = [number, number, number, number, number, number];
const mul = (m: Matrix, t: Matrix): Matrix => [
  m[0] * t[0] + m[2] * t[1], m[1] * t[0] + m[3] * t[1],
  m[0] * t[2] + m[2] * t[3], m[1] * t[2] + m[3] * t[3],
  m[0] * t[4] + m[2] * t[5] + m[4], m[1] * t[4] + m[3] * t[5] + m[5],
];

/**
 * Where the page paints pictures, from its operator list: a picture fills the unit square of the transform in force.
 * Icons and bullets (small) and backgrounds or watermarks (most of the page) are left out.
 */
export function findImages(fnArray: number[], argsArray: unknown[][], ops: ImageOps, page: { width: number; height: number }): Rect[] {
  const out: Rect[] = [];
  const stack: Matrix[] = [];
  let m: Matrix = [1, 0, 0, 1, 0, 0];
  fnArray.forEach((fn, i) => {
    if (fn === ops.save) stack.push(m);
    else if (fn === ops.restore) m = stack.pop() ?? m;
    else if (fn === ops.transform) m = mul(m, argsArray[i] as Matrix);
    else if (ops.images.includes(fn)) {
      const xs = [m[4], m[0] + m[4], m[2] + m[4], m[0] + m[2] + m[4]];
      const ys = [m[5], m[1] + m[5], m[3] + m[5], m[1] + m[3] + m[5]];
      const r = { x0: Math.min(...xs), y0: Math.min(...ys), x1: Math.max(...xs), y1: Math.max(...ys) };
      const w = r.x1 - r.x0;
      const h = r.y1 - r.y0;
      const big = w * h > page.width * page.height * 0.8;
      if (w >= 60 && h >= 40 && !big) out.push(r);
    }
  });
  // The same picture painted twice in one place (a common trick for masks) counts once.
  return out.filter((r, i) => out.findIndex((o) => sameRect(o, r)) === i);
}

const sameRect = (a: Rect, b: Rect) => Math.abs(a.x0 - b.x0) < 3 && Math.abs(a.y0 - b.y0) < 3 && Math.abs(a.x1 - b.x1) < 3 && Math.abs(a.y1 - b.y1) < 3;

/** Leaves out a picture in the same place on two or more pages: a logo in the header or footer. */
export function dropRepeatedImages(pages: Rect[][]): Rect[][] {
  if (pages.length < 2) return pages;
  return pages.map((rects) => rects.filter((r) => pages.filter((other) => other.some((o) => sameRect(o, r))).length < 2));
}

/** Puts pictures among a page's lines by where their top is, so they come out in reading order. */
export function withImages(lines: Line[], images: { rect: Rect; key: string }[]): Line[] {
  if (!images.length) return lines;
  const pics: Line[] = images.map(({ rect, key }) => ({
    text: '', size: 0, y: rect.y1, gap: Infinity, x: rect.x0, right: rect.x1, cells: [], parts: [], image: key,
  }));
  return [...lines, ...pics].sort((a, b) => b.y - a.y);
}

/**
 * The post's cover: the document's first picture (a scanned page doesn't count: it has alt text). A picture that
 * opens the document (a banner: before the first heading, within the first four blocks) moves to the cover; one
 * further down stays in the text too, where it belongs.
 */
export function pickCover(body: string): { cover: string | null; body: string } {
  const blocks = body.split(/\n{2,}/);
  const at = blocks.findIndex((b) => /^!\[\]\([^)\s]+\)$/.test(b.trim()));
  if (at < 0) return { cover: null, body };
  const cover = blocks[at].trim().slice(4, -1);
  if (at > 3 || blocks.slice(0, at).some((b) => b.startsWith('#'))) return { cover, body };
  return { cover, body: blocks.filter((_, i) => i !== at).join('\n\n') };
}

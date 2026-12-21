// Turn a PDF or Word file into a post: title, summary and a markdown body the editor and the app show.
//
// It all runs in the browser: pdf.js reads the PDF's text with its font sizes and positions; mammoth turns a .docx into
// HTML. Both load only when someone imports (they are large). Pictures (a Word file's images, a scanned PDF page) are
// uploaded like the editor's own (POST /admin/v1/posts/uploads) and go in the body by key.
//
// PDF has no headings or paragraphs, only text at positions, so they are guessed:
//   - lines are text at one height; a line in a clearly bigger font than the body text is a heading;
//   - lines close together form a paragraph; a bigger gap starts a new one;
//   - "•", "-", "1." … at the start make a list item;
//   - page numbers, and a header or footer repeated on most pages, are dropped;
//   - a page with (almost) no text is a scan: it goes in as a picture of the page.

import { api } from '../api';
import type { CoverUpload } from '../../shared/appapi';
import { dropRepeatedImages, findImages, joinBlocks, linesOf, markdownFromPages, pickCover, refineBlocks, summaryOf, withImages, type Line, type PdfItem, type Rect } from './postImportCore';

export interface Imported {
  title: string;
  summary: string;
  body: string;
  /** key → a local preview link, for the files uploaded on the way. */
  files: Record<string, string>;
  /** Pages kept as pictures (scans). */
  scans: number;
  /** The first picture, for the post's cover (a key in files). */
  cover: string | null;
}

/** read: pages read so far; upload: files (scanned pages, pictures, the original) sent so far. */
export type Progress = (step: 'read' | 'upload', done: number, total: number) => void;

/** A file couldn't reach storage (down, or a link to an address this computer can't reach): said plainly. */
export class UploadError extends Error {}

/** How long one upload may take before we give up instead of waiting for ever. */
const UPLOAD_TIMEOUT = 60_000;

export const IMPORT_MAX = 20 * 1024 * 1024; // the PDF upload limit in the editor

export const importable = (f: File) => /\.(pdf|docx)$/i.test(f.name);

/** Upload a file the way the editor does and return its key. */
export async function uploadPostFile(blob: Blob, filename: string): Promise<string> {
  const up = await api.post<CoverUpload>('/api/app/posts/uploads', { filename });
  let res: Response;
  try {
    res = await fetch(up.url, {
      method: 'PUT', body: blob, headers: { 'content-type': blob.type || 'application/octet-stream' },
      signal: AbortSignal.timeout(UPLOAD_TIMEOUT),
    });
  } catch (e) {
    throw new UploadError(`${new URL(up.url).host}: ${(e as Error).name === 'TimeoutError' ? 'timed out' : (e as Error).message}`);
  }
  if (!res.ok) throw new UploadError(`${new URL(up.url).host}: ${res.status}`);
  return up.key;
}

export async function importFile(file: File, opts: { attachOriginal: boolean; onProgress?: Progress }): Promise<Imported> {
  const out = /\.docx$/i.test(file.name) ? await fromDocx(file) : await fromPdf(file, opts.onProgress);
  if (!out.title) out.title = baseName(file.name);
  ({ cover: out.cover, body: out.body } = pickCover(out.body));
  if (opts.attachOriginal && /\.pdf$/i.test(file.name)) {
    opts.onProgress?.('upload', 0, 1);
    const key = await uploadPostFile(file, file.name);
    out.files[key] = URL.createObjectURL(file);
    out.body = `${out.body.trim()}\n\n---\n\n[${baseName(file.name).replace(/[[\]]/g, '')}](${key})\n`;
  }
  out.body = tidy(out.body);
  return out;
}

const baseName = (name: string) => name.replace(/\.[^.]+$/, '').replace(/[_]+/g, ' ').trim();

/** At most one blank line between blocks, none at the ends. */
const tidy = (md: string) => md.replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim() + '\n';


/* ───────────── PDF ───────────── */

type PdfPage = import('pdfjs-dist/legacy/build/pdf.mjs').PDFPageProxy;


async function fromPdf(file: File, onProgress?: Progress): Promise<Imported> {
  // The legacy build carries polyfills for older Safari (staff on a Mac that is a few versions behind).
  const pdfjs = await import('pdfjs-dist/legacy/build/pdf.mjs');
  const worker = await import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url');
  pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
  const doc = await pdfjs.getDocument({ data: new Uint8Array(await file.arrayBuffer()) }).promise;
  const pages: (Line[] | { scan: string })[] = [];
  const files: Record<string, string> = {};
  let scans = 0;
  const ops = { save: pdfjs.OPS.save, restore: pdfjs.OPS.restore, transform: pdfjs.OPS.transform,
    images: [pdfjs.OPS.paintImageXObject, pdfjs.OPS.paintInlineImageXObject, pdfjs.OPS.paintImageXObjectRepeat] };
  try {
    // First the text and where each page paints pictures; then, with logos repeated on every page left out, the
    // pictures themselves.
    const rects: Rect[][] = [];
    for (let n = 1; n <= doc.numPages; n++) {
      onProgress?.('read', n - 1, doc.numPages);
      const page = await doc.getPage(n);
      const lines = linesOf(await textOf(page));
      if (lines.reduce((k, l) => k + l.text.length, 0) < 20) {
        // A scan (or a page that is only a picture): keep the page itself.
        const blob = await renderPage(page);
        onProgress?.('upload', scans, scans + 1);
        const key = await uploadPostFile(blob, `page-${n}.jpg`);
        files[key] = URL.createObjectURL(blob);
        pages.push({ scan: key });
        rects.push([]);
        scans++;
      } else {
        const [, , w, h] = page.view;
        const list = await page.getOperatorList();
        rects.push(findImages(list.fnArray, list.argsArray, ops, { width: w, height: h }));
        pages.push(lines);
      }
      page.cleanup();
    }
    const keep = dropRepeatedImages(rects);
    let sent = 0;
    const total = keep.reduce((k, r) => k + r.length, 0);
    for (let i = 0; i < pages.length; i++) {
      const lines = pages[i];
      if (!keep[i].length || !Array.isArray(lines)) continue;
      const page = await doc.getPage(i + 1);
      const blobs = await cropImages(page, keep[i]);
      const placed: { rect: Rect; key: string }[] = [];
      for (const [k, blob] of blobs.entries()) {
        onProgress?.('upload', sent++, total);
        if (!blob) continue;
        const key = await uploadPostFile(blob, `picture-${i + 1}-${k + 1}.jpg`);
        files[key] = URL.createObjectURL(blob);
        placed.push({ rect: keep[i][k], key });
      }
      pages[i] = withImages(lines, placed);
      page.cleanup();
    }
    onProgress?.('read', doc.numPages, doc.numPages);
  } finally {
    void doc.destroy();
  }

  return { ...markdownFromPages(pages), files, scans, cover: null };
}






/** Each picture's box cut out of the page drawn sharp (about 2× the page). Drawing the page and cutting handles any
 *  kind of picture the PDF holds (masks, odd colour spaces) the same way. */
/**
 * The page's text items. Not page.getTextContent(): it loops over a ReadableStream with `for await`, which Safari
 * before 26 cannot do ("undefined is not a function ... of readableStream"), polyfills or not.
 */
async function textOf(page: PdfPage): Promise<PdfItem[]> {
  const reader = page.streamTextContent().getReader();
  const items: PdfItem[] = [];
  for (;;) {
    const { value, done } = await reader.read();
    if (done) return items;
    items.push(...(value.items as PdfItem[]));
  }
}

/**
 * Each picture cut from the page drawn at up to 2.5×; null for one that, kept inside the page, is under 2 pixels
 * across (a picture clipped off the page): there is nothing to show, and the canvas can't make an image of it.
 */
async function cropImages(page: PdfPage, rects: Rect[]): Promise<(Blob | null)[]> {
  const view = page.getViewport({ scale: 1 });
  const viewport = page.getViewport({ scale: Math.min(2.5, 2000 / view.width) });
  const canvas = document.createElement('canvas');
  canvas.width = Math.ceil(viewport.width);
  canvas.height = Math.ceil(viewport.height);
  await page.render({ canvas, viewport }).promise;
  return Promise.all(rects.map((r) => {
    const [ax, ay, bx, by] = viewport.convertToViewportRectangle([r.x0, r.y0, r.x1, r.y1]);
    const x = Math.max(0, Math.floor(Math.min(ax, bx)));
    const y = Math.max(0, Math.floor(Math.min(ay, by)));
    const w = Math.min(canvas.width - x, Math.ceil(Math.abs(bx - ax)));
    const h = Math.min(canvas.height - y, Math.ceil(Math.abs(by - ay)));
    if (w < 2 || h < 2) return Promise.resolve(null);
    const out = document.createElement('canvas');
    out.width = w;
    out.height = h;
    out.getContext('2d')!.drawImage(canvas, x, y, w, h, 0, 0, w, h);
    return new Promise<Blob>((resolve, reject) => out.toBlob((b) => (b ? resolve(b) : reject(new Error('crop failed'))), 'image/jpeg', 0.88));
  }));
}

async function renderPage(page: PdfPage): Promise<Blob> {
  const view = page.getViewport({ scale: 1 });
  const scale = Math.min(2, 1400 / view.width); // about 1400 px wide: sharp on a phone, a few hundred KB
  const viewport = page.getViewport({ scale });
  const canvas = document.createElement('canvas');
  canvas.width = Math.ceil(viewport.width);
  canvas.height = Math.ceil(viewport.height);
  await page.render({ canvas, viewport }).promise;
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('render failed'))), 'image/jpeg', 0.85));
}

/* ───────────── Word (.docx) ───────────── */

async function fromDocx(file: File): Promise<Imported> {
  const mammoth = (await import('mammoth')).default;
  const files: Record<string, string> = {};
  let n = 0;
  const { value: html } = await mammoth.convertToHtml({ arrayBuffer: await file.arrayBuffer() }, {
    convertImage: mammoth.images.imgElement(async (image) => {
      const type = image.contentType || 'image/png';
      const ext = type.split('/')[1]?.replace('jpeg', 'jpg') || 'png';
      if (!['jpg', 'png', 'webp'].includes(ext)) return { src: '' }; // e.g. EMF drawings: the app can't show them
      const blob = new Blob([await image.readAsArrayBuffer()], { type });
      const key = await uploadPostFile(blob, `image-${++n}.${ext}`);
      files[key] = URL.createObjectURL(blob);
      return { src: key };
    }),
  });
  const root = new DOMParser().parseFromString(`<body>${html}</body>`, 'text/html').body;
  const { title, blocks } = refineBlocks(blocksOf(root));
  return { title, summary: summaryOf(blocks), body: joinBlocks(blocks), files, scans: 0, cover: null };
}

/** HTML from mammoth → markdown blocks. Headings start at ## (the post's title is the only #). */
function blocksOf(root: Element): string[] {
  const out: string[] = [];
  for (const el of Array.from(root.children)) {
    const tag = el.tagName.toLowerCase();
    if (/^h[1-6]$/.test(tag)) {
      const text = inline(el).trim();
      if (text) out.push(`${'#'.repeat(Math.min(3, Number(tag[1]) + 1))} ${text}`);
    } else if (tag === 'ul' || tag === 'ol') out.push(list(el, 0));
    else if (tag === 'table') out.push(table(el));
    else if (tag === 'blockquote') out.push(blocksOf(el).map((b) => `> ${b}`).join('\n>\n'));
    else {
      // A paragraph. A list typed by hand (or pasted) arrives as "\t•\tтекст" or "\t1\tтекст": a list item.
      const marker = (el.textContent || '').match(/^\s*([•●▪◦■□➢►✓✔·\-–]|\d{1,2}[.)]?)\t/);
      const text = inline(el).trim();
      if (!text) continue;
      if (marker) {
        const rest = text.replace(/^([•●▪◦■□➢►✓✔·\-–]|\d{1,2}[.)]?)\s+/, '');
        out.push(/^\d/.test(marker[1]) ? `${parseInt(marker[1], 10)}. ${rest}` : `- ${rest}`);
      } else out.push(text);
    }
  }
  return out.filter(Boolean);
}

function inline(el: Node): string {
  let s = '';
  el.childNodes.forEach((c) => {
    if (c.nodeType === Node.TEXT_NODE) {
      s += (c.textContent || '').replace(/\s+/g, ' ');
      return;
    }
    if (!(c instanceof Element)) return;
    const tag = c.tagName.toLowerCase();
    const inner = inline(c);
    if (tag === 'strong' || tag === 'b') s += wrap(inner, '**');
    else if (tag === 'em' || tag === 'i') s += wrap(inner, '*');
    else if (tag === 's' || tag === 'del') s += wrap(inner, '~~');
    else if (tag === 'br') s += '  \n';
    else if (tag === 'a') {
      // Only links the app can open safely: web, e-mail, phone. Anything else (javascript:, file:, …) stays text.
      const href = (c.getAttribute('href') || '').trim();
      s += /^(https?:\/\/|mailto:|tel:)/i.test(href) ? `[${inner.trim() || href}](${href})` : inner;
    } else if (tag === 'img') {
      const src = c.getAttribute('src');
      if (src) s += `\n\n![${(c.getAttribute('alt') || '').replace(/[[\]]/g, '')}](${src})\n\n`;
    } else s += inner;
  });
  return s;
}

/** **bold** around the words only: markdown doesn't take "** word **". */
function wrap(text: string, mark: string) {
  const m = text.match(/^(\s*)(.*?)(\s*)$/s)!;
  return m[2] ? `${m[1]}${mark}${m[2]}${mark}${m[3]}` : text;
}

function list(el: Element, depth: number): string {
  const ordered = el.tagName.toLowerCase() === 'ol';
  let i = 0;
  return Array.from(el.children).filter((li) => li.tagName.toLowerCase() === 'li').map((li) => {
    const nested = Array.from(li.children).filter((c) => /^(ul|ol)$/i.test(c.tagName));
    nested.forEach((c) => c.remove());
    const line = `${'   '.repeat(depth)}${ordered ? `${++i}.` : '-'} ${inline(li).trim()}`;
    return [line, ...nested.map((c) => list(c, depth + 1))].join('\n');
  }).join('\n');
}

function table(el: Element): string {
  const rows = Array.from(el.querySelectorAll('tr')).map((tr) =>
    Array.from(tr.children).map((td) => inline(td).replace(/\|/g, '\\|').replace(/\s*\n+\s*/g, ' ').trim()));
  if (!rows.length) return '';
  const width = Math.max(...rows.map((r) => r.length));
  const pad = (r: string[]) => `| ${[...r, ...Array(width - r.length).fill('')].join(' | ')} |`;
  return [pad(rows[0]), `|${' --- |'.repeat(width)}`, ...rows.slice(1).map(pad)].join('\n');
}

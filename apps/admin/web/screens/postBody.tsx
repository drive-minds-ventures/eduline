import { Blocks, Bold, CircleHelp, Code, GripVertical, FilePlus2, FileText, Heading2, Heading3, ImagePlus, Italic, LayoutTemplate, Link2, List, ListOrdered, Minus, Quote, Strikethrough, Table } from 'lucide-react';
import { useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import Markdown, { defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';

import type { CoverUpload } from '../../shared/appapi';
import { api } from '../api';
import { useAppT } from '../appText';
import { useToast } from '../components/ui';
import { useT } from '../i18n';
import { markdownCheats, postBlocks, postTemplates, type PostBlock, type PostTemplate } from './postTemplates';

/**
 * A post's body: markdown with a toolbar (headings, bold, lists, quote, link, table, images) and the same
 * shortcuts as a word processor (Ctrl/⌘+B, I, K). Images and PDFs upload like the cover and go into the text
 * as their storage key, ![alt](posts/…/….png) or [name](posts/…/….pdf): links expire, keys don't. The API
 * sends `files` (key → link) with the post, and both apps swap them in (a PDF on its own line is a file card). The app renders the same markdown (apps/student features/news/Markdown).
 */

const IMAGE_MAX = 5 * 1024 * 1024;
const PDF_MAX = 20 * 1024 * 1024;

type Edit = { text: string; select?: [number, number] };

/** Replaces the selection with text, keeping the browser's undo (execCommand), else setRangeText. */
function insert(el: HTMLTextAreaElement, start: number, end: number, edit: Edit) {
  el.focus();
  el.setSelectionRange(start, end);
  const ok = document.execCommand?.('insertText', false, edit.text);
  if (!ok) {
    el.setRangeText(edit.text, start, end, 'end');
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  if (edit.select) el.setSelectionRange(start + edit.select[0], start + edit.select[1]);
}

/** **x**: wraps the selection, or unwraps it when it already is. With nothing selected, a placeholder. */
function wrap(el: HTMLTextAreaElement, mark: string, placeholder: string) {
  const { selectionStart: s, selectionEnd: e, value } = el;
  const sel = value.slice(s, e);
  if (value.slice(s - mark.length, s) === mark && value.slice(e, e + mark.length) === mark) {
    return insert(el, s - mark.length, e + mark.length, { text: sel, select: [0, sel.length] });
  }
  const inner = sel || placeholder;
  insert(el, s, e, { text: mark + inner + mark, select: [mark.length, mark.length + inner.length] });
}

/** "## " / "- " / "1. " / "> " on every selected line; again removes it. */
function prefixLines(el: HTMLTextAreaElement, prefix: string | ((i: number) => string), strip: RegExp) {
  const { selectionStart: s, selectionEnd: e, value } = el;
  const start = value.lastIndexOf('\n', s - 1) + 1;
  const endNl = value.indexOf('\n', e);
  const end = endNl === -1 ? value.length : endNl;
  const lines = value.slice(start, end).split('\n');
  const p = (i: number) => (typeof prefix === 'string' ? prefix : prefix(i));
  const all = lines.every((l, i) => l.startsWith(p(i)));
  const text = lines.map((l, i) => (all ? l.slice(p(i).length) : p(i) + l.replace(strip, ''))).join('\n');
  insert(el, start, end, { text, select: [0, text.length] });
}

/** A block on its own lines (rule, table), with a blank line around it. */
function block(el: HTMLTextAreaElement, text: string) {
  const { selectionStart: s, selectionEnd: e, value } = el;
  const before = value.slice(0, s);
  const lead = !before ? '' : before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n';
  insert(el, s, e, { text: `${lead}${text}\n\n`, select: [lead.length, lead.length + text.length] });
}

function link(el: HTMLTextAreaElement, placeholder: string) {
  const { selectionStart: s, selectionEnd: e, value } = el;
  const sel = value.slice(s, e);
  if (/^https?:\/\/\S+$/.test(sel)) return insert(el, s, e, { text: `[${placeholder}](${sel})`, select: [1, 1 + placeholder.length] });
  const label = sel || placeholder;
  const url = 'https://';
  insert(el, s, e, { text: `[${label}](${url})`, select: [label.length + 3, label.length + 3 + url.length] });
}

const STRIP_BLOCK = /^(#{1,6} |[-*+] |\d+[.)] |> )/;

export function MarkdownField({ value, onChange, files, onFile, onTemplate, placeholder }: {
  value: string;
  onChange: (v: string) => void;
  /** key → link for files already in the post (AdminPost.files) and the ones added now. */
  files: Record<string, string>;
  onFile: (key: string, preview: string) => void;
  /** An example post was picked: the editor fills the body (and title, summary, kind where empty). */
  onTemplate?: (tpl: PostTemplate) => void;
  placeholder?: string;
}) {
  const a = useAppT();
  const t = a.x.md;
  const toast = useToast();
  const ref = useRef<HTMLTextAreaElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const pdfRef = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const { lang } = useT();
  const [panel, setPanel] = useState<'blocks' | 'templates' | 'help' | null>(null);
  const [dropping, setDropping] = useState(false);
  // A block: click adds it at the cursor (on its own lines); drag drops it where it lands in the text.
  const addBlock = (b: PostBlock) => {
    if (b.upload) return (b.upload === 'pdf' ? pdfRef : fileRef).current?.click();
    const el = ref.current;
    if (el && b.md) block(el, b.md);
  };
  const pick = (tpl: PostTemplate) => {
    if (value.trim() && !window.confirm(t.replaceQ)) return;
    setPanel(null);
    if (onTemplate) onTemplate(tpl);
    else onChange(tpl.body);
  };

  const run = (f: (el: HTMLTextAreaElement) => void) => () => ref.current && f(ref.current);
  const tools: { icon: ReactNode; label: string; keys?: string; act: () => void }[][] = [
    [
      { icon: <Heading2 size={16} />, label: t.h2, act: run((el) => prefixLines(el, '## ', STRIP_BLOCK)) },
      { icon: <Heading3 size={16} />, label: t.h3, act: run((el) => prefixLines(el, '### ', STRIP_BLOCK)) },
    ],
    [
      { icon: <Bold size={16} />, label: t.bold, keys: '⌘B', act: run((el) => wrap(el, '**', t.boldPh)) },
      { icon: <Italic size={16} />, label: t.italic, keys: '⌘I', act: run((el) => wrap(el, '_', t.italicPh)) },
      { icon: <Strikethrough size={16} />, label: t.strike, act: run((el) => wrap(el, '~~', t.italicPh)) },
      { icon: <Code size={16} />, label: t.code, act: run((el) => wrap(el, '`', 'code')) },
    ],
    [
      { icon: <List size={16} />, label: t.bullets, act: run((el) => prefixLines(el, '- ', STRIP_BLOCK)) },
      { icon: <ListOrdered size={16} />, label: t.numbers, act: run((el) => prefixLines(el, (i) => `${i + 1}. `, STRIP_BLOCK)) },
      { icon: <Quote size={16} />, label: t.quote, act: run((el) => prefixLines(el, '> ', STRIP_BLOCK)) },
    ],
    [
      { icon: <Link2 size={16} />, label: t.link, keys: '⌘K', act: run((el) => link(el, t.linkPh)) },
      { icon: <ImagePlus size={16} />, label: t.image, act: () => fileRef.current?.click() },
      { icon: <FilePlus2 size={16} />, label: t.pdf, act: () => pdfRef.current?.click() },
      { icon: <Table size={16} />, label: t.table, act: run((el) => block(el, t.tableTpl)) },
      { icon: <Minus size={16} />, label: t.rule, act: run((el) => block(el, '---')) },
    ],
  ];

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (!(e.metaKey || e.ctrlKey) || e.altKey) return;
    const k = e.key.toLowerCase();
    const act = k === 'b' ? tools[1][0].act : k === 'i' ? tools[1][1].act : k === 'k' ? tools[3][0].act : null;
    if (act) {
      e.preventDefault();
      act();
    }
  };

  const upload = async (file: File | undefined) => {
    const el = ref.current;
    if (!file || !el) return;
    const pdf = file.type === 'application/pdf' || /\.pdf$/i.test(file.name);
    if (file.size > (pdf ? PDF_MAX : IMAGE_MAX)) return toast(pdf ? t.pdfTooBig : a.coverTooBig, 'error');
    const at: [number, number] = [el.selectionStart, el.selectionEnd];
    setBusy(true);
    try {
      const up = await api.post<CoverUpload>('/api/app/posts/uploads', { filename: file.name });
      const res = await fetch(up.url, { method: 'PUT', body: file, headers: { 'content-type': file.type || 'application/octet-stream' } });
      if (!res.ok) throw new Error(`Upload failed (${res.status})`);
      onFile(up.key, URL.createObjectURL(file));
      el.setSelectionRange(at[0], at[1]);
      const label = el.value.slice(at[0], at[1]).trim();
      if (pdf) block(el, `[${(label || file.name.replace(/\.pdf$/i, '')).replace(/[[\]]/g, '')}](${up.key})`);
      else block(el, `![${label || t.imageAlt}](${up.key})`);
    } catch (e) {
      toast((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const words = value.trim() ? value.trim().split(/\s+/).length : 0;
  return (
    <div className="xmd">
      <div className="xmd-bar" role="toolbar" aria-label={t.toolbar}>
        {tools.map((group, i) => (
          <div key={i} className="xmd-group">
            {group.map((b) => (
              <button key={b.label} type="button" className="xmd-btn" title={b.keys ? `${b.label} (${b.keys})` : b.label} aria-label={b.label}
                disabled={busy && (b.label === t.image || b.label === t.pdf)} onMouseDown={(e) => e.preventDefault()} onClick={b.act}>
                {b.icon}
              </button>
            ))}
          </div>
        ))}
        <div className="xmd-side">
          <button type="button" className={`xmd-text ${panel === 'blocks' ? 'on' : ''}`} aria-expanded={panel === 'blocks'}
            onClick={() => setPanel(panel === 'blocks' ? null : 'blocks')}><Blocks size={15} /> {t.blocks}</button>
          <button type="button" className={`xmd-text ${panel === 'templates' ? 'on' : ''}`} aria-expanded={panel === 'templates'}
            onClick={() => setPanel(panel === 'templates' ? null : 'templates')}><LayoutTemplate size={15} /> {t.templates}</button>
          <button type="button" className={`xmd-text ${panel === 'help' ? 'on' : ''}`} aria-expanded={panel === 'help'}
            onClick={() => setPanel(panel === 'help' ? null : 'help')}><CircleHelp size={15} /> {t.help}</button>
        </div>
        <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(e) => { upload(e.target.files?.[0]); e.target.value = ''; }} />
        <input ref={pdfRef} type="file" accept="application/pdf,.pdf" hidden onChange={(e) => { upload(e.target.files?.[0]); e.target.value = ''; }} />
      </div>
      {panel === 'blocks' && (
        <div className="xmd-panel">
          <p className="muted small">{t.blocksHint}</p>
          <div className="xmd-blocks">
            {postBlocks(lang).map((b) => (
              <button key={b.id} type="button" className="xmd-block" draggable={!!b.md} title={b.hint}
                onDragStart={(e) => {
                  if (!b.md) return e.preventDefault();
                  // A blank line around it, so it lands as its own block wherever it's dropped.
                  e.dataTransfer.setData('text/plain', `\n\n${b.md}\n\n`);
                  e.dataTransfer.effectAllowed = 'copy';
                }}
                onClick={() => addBlock(b)}>
                {b.md && <GripVertical size={14} className="xmd-grip" />}<b>{b.name}</b><small>{b.hint}</small>
              </button>
            ))}
          </div>
        </div>
      )}
      {panel === 'templates' && (
        <div className="xmd-panel">
          <p className="muted small">{t.templatesHint}</p>
          <div className="xmd-templates">
            {postTemplates(lang).map((tpl) => (
              <button key={tpl.id} type="button" className="xmd-template" onClick={() => pick(tpl)}>
                <b>{tpl.name}</b><small>{tpl.hint}</small>
              </button>
            ))}
          </div>
        </div>
      )}
      {panel === 'help' && (
        <div className="xmd-panel">
          <table className="xmd-cheats">
            <thead><tr><th>{t.cheatWhat}</th><th>{t.cheatType}</th><th>{t.cheatSee}</th></tr></thead>
            <tbody>
              {markdownCheats.map((c) => (
                <tr key={c.md}>
                  <td>{lang === 'mn' ? c.mn : c.en}</td>
                  <td><code>{c.md}</code></td>
                  <td><MarkdownPreview markdown={c.md} files={{}} /></td>
                </tr>
              ))}
              <tr><td>{t.image} / {t.pdf}</td><td colSpan={2} className="muted">{t.cheatFiles}</td></tr>
            </tbody>
          </table>
        </div>
      )}
      <textarea ref={ref} rows={12} value={value} placeholder={placeholder} onChange={(e) => onChange(e.target.value)} onKeyDown={onKeyDown}
        className={dropping ? 'xmd-drop' : undefined}
        onDragEnter={() => setDropping(true)} onDragLeave={() => setDropping(false)} onDrop={(e) => {
          setDropping(false);
          // Files dropped from the computer upload; text (a block) is inserted by the browser where it lands.
          const file = [...e.dataTransfer.files].find((f) => f.type.startsWith('image/') || f.type === 'application/pdf');
          if (file) {
            e.preventDefault();
            upload(file);
          }
        }}
        onPaste={(e) => {
          const file = [...e.clipboardData.files].find((f) => f.type.startsWith('image/') || f.type === 'application/pdf');
          if (file) {
            e.preventDefault();
            upload(file);
          }
        }} />
      <div className="xmd-foot">
        <span>{busy ? a.uploading : t.hint}</span>
        <span>{t.stats(words, Math.max(1, Math.round(words / 200)))}{fileCount(value, 'img') ? ` · ${t.images(fileCount(value, 'img'))}` : ''}{fileCount(value, 'pdf') ? ` · ${t.pdfs(fileCount(value, 'pdf'))}` : ''}</span>
      </div>
    </div>
  );
}

const keyRE = /posts\/[0-9a-f-]{36}\/[0-9a-f-]{36}\.(jpg|jpeg|png|webp|pdf)/g;
const fileCount = (md: string, kind: 'img' | 'pdf') => [...md.matchAll(keyRE)].filter((m) => (m[1] === 'pdf') === (kind === 'pdf')).length;
const isPdfKey = (s: string) => /^posts\/[0-9a-f-]{36}\/[0-9a-f-]{36}\.pdf$/.test(s);

/** The body as the app draws it (preview). Raw HTML is ignored, as in the app; a PDF link is a file card. */
export function MarkdownPreview({ markdown, files }: { markdown: string; files: Record<string, string> }) {
  return (
    <div className="xmd-preview">
      <Markdown remarkPlugins={[remarkGfm]}
        urlTransform={(url) => files[url] ?? defaultUrlTransform(url)}
        components={{
          a: ({ children, href, node }) => {
            const key = String(node?.properties?.href ?? '');
            const raw = Object.keys(files).find((k) => files[k] === href) ?? key;
            if (isPdfKey(raw)) {
              return (
                <a href={href} target="_blank" rel="noreferrer" className="xmd-file">
                  <FileText size={16} /> <span>{children}</span> <small>PDF</small>
                </a>
              );
            }
            return <a href={href} target="_blank" rel="noreferrer">{children}</a>;
          },
        }}>
        {markdown}
      </Markdown>
    </div>
  );
}

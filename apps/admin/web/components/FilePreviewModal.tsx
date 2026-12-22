import { useEffect, useRef, useState } from 'react';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { ChevronLeft, ChevronRight, Download, ExternalLink, File, Loader2, ZoomIn, ZoomOut } from 'lucide-react';
import type { FsNode } from '@eduline/api';
import { fetchAuthed, refreshSession } from '../api';
import { goPath } from '../backend';
import { parseCSV } from '../csv';
import { useFilesT } from '../filesText';
import { shortDate } from '../lib';
import { Callout, EmptyState, Modal, useToast } from './ui';

const MAX_TEXT_PREVIEW = 2 * 1024 * 1024;
const CSV_MAX_ROWS = 500;

export interface PreviewItem {
  id: string;
  name: string;
  contentType: string | null;
  sizeBytes: number | null;
  previewKind: FsNode['previewKind'];
  contentUrl: string;
  createdByName?: string;
  updatedAt: string;
}

export function nodeToPreview(n: FsNode): PreviewItem {
  return {
    id: n.id,
    name: n.name,
    contentType: n.contentType,
    sizeBytes: n.sizeBytes,
    previewKind: n.previewKind,
    contentUrl: `/api/files/nodes/${encodeURIComponent(n.id)}/content`,
    createdByName: n.createdByName,
    updatedAt: n.updatedAt,
  };
}

export function formatBytes(bytes: number | null | undefined): string {
  if (bytes == null || bytes < 0) return '-';
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB'];
  let val = bytes / 1024;
  let i = 0;
  while (val >= 1024 && i < units.length - 1) { val /= 1024; i++; }
  return `${val >= 100 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
}

export async function downloadFsFile(file: Pick<PreviewItem, 'name' | 'contentUrl'>, onError?: (msg: string) => void) {
  try {
    const sep = file.contentUrl.includes('?') ? '&' : '?';
    const res = await fetchAuthed(`${file.contentUrl}${sep}download=1`);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = file.name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  } catch (e) {
    onError?.((e as Error).message);
  }
}

function safeHref(href?: string): string | undefined {
  if (!href) return undefined;
  try {
    const u = new URL(href);
    if (u.protocol === 'http:' || u.protocol === 'https:' || u.protocol === 'mailto:') return u.toString();
  } catch {
    return undefined;
  }
  return undefined;
}

export function FilePreviewModal({ file, files, onSelect, onClose }: {
  file: PreviewItem;
  files: PreviewItem[];
  onSelect: (f: PreviewItem) => void;
  onClose: () => void;
}) {
  const ft = useFilesT();
  const toast = useToast();
  const [blobUrl, setBlobUrl] = useState<string | null>(null);
  const [text, setText] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [zoomed, setZoomed] = useState(false);
  const [mediaReload, setMediaReload] = useState(0);
  const [mediaRetried, setMediaRetried] = useState(false);

  const activeIdRef = useRef(file.id);
  activeIdRef.current = file.id;

  const idx = files.findIndex((f) => f.id === file.id);
  const prev = idx > 0 ? files[idx - 1] : undefined;
  const next = idx >= 0 && idx < files.length - 1 ? files[idx + 1] : undefined;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey || e.metaKey || e.ctrlKey || e.shiftKey) return;
      if ((e.target as HTMLElement | null)?.closest('video, audio, input, textarea, select')) return;
      if (e.key === 'ArrowLeft' && prev) onSelect(prev);
      if (e.key === 'ArrowRight' && next) onSelect(next);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [prev, next, onSelect]);

  useEffect(() => {
    setZoomed(false);
    setBlobUrl(null);
    setText(null);
    setErr(null);
    setMediaReload(0);
    setMediaRetried(false);

    const kind = file.previewKind;
    if (kind === 'none' || kind === 'video' || kind === 'audio') return;
    if ((kind === 'text' || kind === 'csv' || kind === 'markdown') && (file.sizeBytes ?? 0) > MAX_TEXT_PREVIEW) {
      setErr(ft.textTooLarge);
      return;
    }

    const ac = new AbortController();
    let cancelled = false;
    let created: string | null = null;
    setLoading(true);

    (async () => {
      try {
        const res = await fetchAuthed(file.contentUrl, { signal: ac.signal });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        const ct = (res.headers.get('content-type') || '').toLowerCase();
        if (kind === 'pdf') {
          if (!ct.startsWith('application/pdf')) throw new Error('Unexpected content type');
          const buf = await res.arrayBuffer();
          if (cancelled) return;
          created = URL.createObjectURL(new Blob([buf], { type: 'application/pdf' }));
          setBlobUrl(created);
        } else if (kind === 'image') {
          if (!ct.startsWith('image/')) throw new Error('Unexpected content type');
          const blob = await res.blob();
          if (cancelled) return;
          created = URL.createObjectURL(blob);
          setBlobUrl(created);
        } else {
          if (!ct.startsWith('text/') && !ct.startsWith('application/json')) throw new Error('Unexpected content type');
          const raw = await res.text();
          if (!cancelled) setText(raw);
        }
      } catch {
        if (!cancelled && !ac.signal.aborted) setErr(ft.previewFailed);
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();

    return () => {
      cancelled = true;
      ac.abort();
      if (created) URL.revokeObjectURL(created);
    };
  }, [file.id, file.contentUrl, file.previewKind, file.sizeBytes, ft.previewFailed, ft.textTooLarge]);

  const handleMediaError = async () => {
    const idAtStart = activeIdRef.current;
    if (mediaRetried) { setErr(ft.previewFailed); return; }
    setMediaRetried(true);
    const refreshed = await refreshSession();
    if (activeIdRef.current !== idAtStart) return;
    if (refreshed) setMediaReload((n) => n + 1);
    else setErr(ft.previewFailed);
  };

  const mediaSep = file.contentUrl.includes('?') ? '&' : '?';
  const mediaSrc = `${goPath(file.contentUrl)}${mediaReload ? `${mediaSep}r=${mediaReload}` : ''}`;
  const isJson = file.contentType === 'application/json' || file.name.toLowerCase().endsWith('.json');
  const renderedText = (() => {
    if (text == null) return '';
    if (!isJson) return text;
    try { return JSON.stringify(JSON.parse(text), null, 2); } catch { return text; }
  })();
  const csv = file.previewKind === 'csv' && text != null ? parseCSV(text, CSV_MAX_ROWS) : null;

  const dl = () => void downloadFsFile(file, (msg) => toast(msg, 'error'));

  return (
    <Modal
      size="xl"
      onClose={onClose}
      title={
        <div className="fs-preview-title">
          <span className="truncate">{file.name}</span>
          <small className="muted">{formatBytes(file.sizeBytes)}</small>
        </div>
      }
      footer={
        <div className="fs-preview-foot">
          <div className="fs-preview-nav">
            <button type="button" className="btn btn-sm" disabled={!prev} onClick={() => prev && onSelect(prev)} aria-label={ft.prev}>
              <ChevronLeft size={16} /> {ft.prev}
            </button>
            <button type="button" className="btn btn-sm" disabled={!next} onClick={() => next && onSelect(next)} aria-label={ft.next}>
              {ft.next} <ChevronRight size={16} />
            </button>
          </div>
          <div className="fs-preview-actions">
            {file.previewKind === 'image' && blobUrl && (
              <button type="button" className="btn btn-sm" onClick={() => setZoomed((z) => !z)}>
                {zoomed ? <ZoomOut size={15} /> : <ZoomIn size={15} />} {zoomed ? ft.zoomOut : ft.zoomIn}
              </button>
            )}
            {file.previewKind === 'pdf' && blobUrl && (
              <a className="btn btn-sm" href={blobUrl} target="_blank" rel="noopener noreferrer">
                <ExternalLink size={15} /> {ft.openNewTab}
              </a>
            )}
            <button type="button" className="btn btn-primary btn-sm" onClick={dl}>
              <Download size={15} /> {ft.download}
            </button>
          </div>
        </div>
      }
    >
      <div className="fs-preview-body">
        {loading && (
          <div className="fs-preview-center"><Loader2 size={22} className="spin" /> {ft.loadingPreview}</div>
        )}
        {!loading && err && (
          <EmptyState icon={<File size={24} />} title={err} action={<button type="button" className="btn btn-primary btn-sm" onClick={dl}><Download size={15} /> {ft.download}</button>} />
        )}
        {!loading && !err && file.previewKind === 'image' && blobUrl && (
          <div className={`fs-preview-img ${zoomed ? 'zoomed' : ''}`}>
            <img src={blobUrl} alt={file.name} onClick={() => setZoomed((z) => !z)} onError={() => setErr(ft.previewFailed)} />
          </div>
        )}
        {!loading && !err && file.previewKind === 'pdf' && blobUrl && (
          <>
            <div className="fs-pdf-mobile"><Callout tone="info" action={<button type="button" className="btn btn-sm" onClick={dl}><Download size={14} /> {ft.download}</button>}>{ft.mobilePdfHint}</Callout></div>
            <iframe className="fs-preview-pdf" src={blobUrl} title={file.name} />
          </>
        )}
        {!loading && !err && file.previewKind === 'video' && (
          <video className="fs-preview-media" controls src={mediaSrc} onError={() => void handleMediaError()} />
        )}
        {!loading && !err && file.previewKind === 'audio' && (
          <div className="fs-preview-center"><audio controls src={mediaSrc} onError={() => void handleMediaError()} /></div>
        )}
        {!loading && !err && file.previewKind === 'markdown' && text != null && (
          <div className="fs-preview-md">
            <Markdown
              remarkPlugins={[remarkGfm]}
              components={{
                a: ({ href, children }) => {
                  const ok = safeHref(href);
                  return ok ? <a href={ok} target="_blank" rel="noopener noreferrer">{children}</a> : <span>{children}</span>;
                },
                img: ({ alt }) => <span className="muted small">{ft.blockedImage(alt || '')}</span>,
              }}
            >
              {text}
            </Markdown>
          </div>
        )}
        {!loading && !err && file.previewKind === 'csv' && csv && (
          <div className="fs-preview-csv">
            {csv.truncated && <Callout tone="info">{ft.csvTruncated(CSV_MAX_ROWS)}</Callout>}
            <div className="fs-csv-scroll">
              <table className="table fs-csv-table">
                {csv.rows.length > 0 && (
                  <thead>
                    <tr>
                      {csv.rows[0].map((cell, ci) => <th key={ci}>{cell}</th>)}
                    </tr>
                  </thead>
                )}
                <tbody>
                  {csv.rows.slice(1).map((row, ri) => (
                    <tr key={ri}>
                      {row.map((cell, ci) => <td key={ci}>{cell}</td>)}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
        {!loading && !err && file.previewKind === 'text' && text != null && (
          <pre className="fs-preview-pre">{renderedText}</pre>
        )}
        {!loading && !err && file.previewKind === 'none' && (
          <EmptyState
            icon={<File size={28} />}
            title={ft.noPreviewTitle}
            action={<button type="button" className="btn btn-primary" onClick={dl}><Download size={16} /> {ft.download}</button>}
          >
            <div>{ft.noPreviewBody}</div>
            <div className="muted small" style={{ marginTop: 8 }}>
              {file.contentType || 'application/octet-stream'} · {formatBytes(file.sizeBytes)}{file.createdByName ? ` · ${file.createdByName}` : ''} · {shortDate(file.updatedAt)}
            </div>
          </EmptyState>
        )}
      </div>
    </Modal>
  );
}

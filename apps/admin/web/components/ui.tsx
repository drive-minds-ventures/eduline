import { createPortal } from 'react-dom';
import { createContext, useCallback, useContext, useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode, type CSSProperties, type RefObject } from 'react';
import { X, CircleAlert, Info, TriangleAlert, CircleCheck, Inbox } from 'lucide-react';
import { useT } from '../i18n';
import { useUX } from '../uxText';
import { initials, hue } from '../../shared/text';
import { stageColor, type StageInfo } from '../lib';

// ---------- Simple / Advanced mode
type Mode = 'simple' | 'advanced';
const ModeCtx = createContext<{ mode: Mode; setMode: (m: Mode) => void }>({ mode: 'simple', setMode: () => {} });
export function ModeProvider({ children }: { children: ReactNode }) {
  const [mode, set] = useState<Mode>(() => {
    try { return localStorage.getItem('et_mode') === 'advanced' ? 'advanced' : 'simple'; } catch { return 'simple'; }
  });
  const setMode = (m: Mode) => { set(m); try { localStorage.setItem('et_mode', m); } catch { /* ignore */ } };
  return <ModeCtx.Provider value={{ mode, setMode }}>{children}</ModeCtx.Provider>;
}
export const useMode = () => useContext(ModeCtx);

// ---------- Toasts
type Toast = { id: number; text: string; kind: 'ok' | 'error' };
const ToastCtx = createContext<(text: string, kind?: Toast['kind']) => void>(() => {});
export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Toast[]>([]);
  const push = useCallback((text: string, kind: Toast['kind'] = 'ok') => {
    const id = Date.now() + Math.random();
    setItems((x) => [...x.slice(-3), { id, text, kind }]);
    setTimeout(() => setItems((x) => x.filter((t) => t.id !== id)), kind === 'error' ? 8000 : 3500);
  }, []);
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="toasts" role="status" aria-live="polite">
        {items.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            {t.kind === 'ok' ? <CircleCheck size={18} /> : <CircleAlert size={18} />}<span>{t.text}</span>
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}
export const useToast = () => useContext(ToastCtx);

// ---------- Overlays
function useEscape(box: RefObject<HTMLElement | null>, onClose: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      // A checklist modal can sit above the student drawer. Close only the top dialog.
      const dialogs = document.querySelectorAll('[role="dialog"][aria-modal="true"]');
      if (dialogs[dialogs.length - 1] !== box.current) return;
      e.preventDefault();
      onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [box, onClose]);
}

const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

// useDialogFocus: moves focus into a dialog when it opens (unless a field inside already took it with autoFocus),
// keeps Tab inside it, and gives focus back to what had it when the dialog closes.
function useDialogFocus(ref: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    const box = ref.current;
    if (box && !box.contains(document.activeElement)) {
      // The first field of the body, before the header's close button; the dialog itself when it has none.
      const first = box.querySelector('.modal-body')?.querySelector<HTMLElement>(FOCUSABLE) || box.querySelector<HTMLElement>(FOCUSABLE);
      (first || box).focus();
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Tab' || !box) return;
      const all = [...box.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.offsetParent !== null);
      if (!all.length) { e.preventDefault(); return; }
      const first = all[0], last = all[all.length - 1];
      if (e.shiftKey && (document.activeElement === first || !box.contains(document.activeElement))) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    };
    box?.addEventListener('keydown', onKey);
    return () => { box?.removeEventListener('keydown', onKey); if (before && document.contains(before)) before.focus(); };
  }, [ref]);
}

export function Modal({ title, onClose, children, footer, size = 'md' }: { title: ReactNode; onClose: () => void; children: ReactNode; footer?: ReactNode; size?: 'sm' | 'md' | 'lg' | 'xl' }) {
  const { t } = useT();
  const titleId = useId();
  const box = useRef<HTMLDivElement>(null);
  useEscape(box, onClose);
  useDialogFocus(box);
  // In a portal: a list row or an animated card around it would otherwise trap the fixed overlay inside itself
  return createPortal(
    <div className="overlay" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }} onClick={(e) => e.stopPropagation()}>
      <div ref={box} className={`modal modal-${size}`} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1}>
        <header className="modal-head">
          <h2 id={titleId}>{title}</h2>
          <button className="icon-btn" onClick={onClose} aria-label={t.close}><X size={18} /></button>
        </header>
        <div className="modal-body">{children}</div>
        {footer && <footer className="modal-foot">{footer}</footer>}
      </div>
    </div>,
    document.body,
  );
}

export function Drawer({ onClose, children, label }: { onClose: () => void; children: ReactNode; label: string }) {
  const box = useRef<HTMLElement>(null);
  useEscape(box, onClose);
  useDialogFocus(box);
  return (
    <div className="overlay overlay-drawer" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <aside ref={box} className="drawer" role="dialog" aria-modal="true" aria-label={label} tabIndex={-1}>{children}</aside>
    </div>
  );
}

/** A small panel anchored under its trigger. Closes on outside click and Escape. */
export function Popover({ trigger, children, align = 'left', width, open, setOpen, portal = false }: {
  trigger: ReactNode; children: ReactNode; align?: 'left' | 'right'; width?: number; open: boolean; setOpen: (v: boolean) => void; portal?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<CSSProperties>({});
  const place = useRef<() => void>(() => {});

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (ref.current?.contains(target) || panelRef.current?.contains(target)) return;
      setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => { document.removeEventListener('mousedown', onDown); window.removeEventListener('keydown', onKey); };
  }, [open, setOpen]);

  useLayoutEffect(() => {
    if (!open || !portal) return;
    const update = () => {
      const el = ref.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      if (rect.bottom < 0 || rect.top > window.innerHeight || rect.right < 0 || rect.left > window.innerWidth) {
        setOpen(false);
        return;
      }
      const panelW = width || 220;
      const maxRight = Math.max(8, window.innerWidth - panelW - 8);
      const spaceBelow = window.innerHeight - rect.bottom - 14;
      const spaceAbove = rect.top - 14;
      const next: CSSProperties = {};
      if (align === 'right') {
        next.right = Math.min(Math.max(8, window.innerWidth - rect.right), maxRight);
      } else {
        next.left = Math.max(8, Math.min(rect.left, maxRight));
      }
      if (spaceBelow >= 240 || spaceBelow >= spaceAbove) {
        next.top = rect.bottom + 6;
        next.maxHeight = Math.max(120, Math.min(window.innerHeight * 0.7, spaceBelow));
      } else {
        next.bottom = window.innerHeight - rect.top + 6;
        next.maxHeight = Math.max(120, Math.min(window.innerHeight * 0.7, spaceAbove));
      }
      setPos((p) => (JSON.stringify(p) === JSON.stringify(next) ? p : next));
    };
    place.current = update;
    update();
    const onScroll = (e: Event) => {
      if (panelRef.current && e.target instanceof Node && panelRef.current.contains(e.target)) return;
      update();
    };
    window.addEventListener('resize', update);
    window.addEventListener('scroll', onScroll, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', onScroll, true);
    };
  }, [open, portal, align, width, setOpen]);
  // Its button may have moved with what changed around it (a filter picked inside adds a row above the table)
  useLayoutEffect(() => { if (open && portal) place.current(); });

  useEffect(() => {
    if (!open || !portal) return;
    const prev = document.activeElement as HTMLElement | null;
    const panel = panelRef.current;
    if (panel && !panel.contains(document.activeElement)) {
      const first = panel.querySelector<HTMLElement>('[data-autofocus]') ?? panel.querySelector<HTMLElement>(FOCUSABLE);
      first?.focus();
    }
    return () => {
      if (prev && document.contains(prev) && (!panel || panel.contains(document.activeElement))) {
        prev.focus();
      }
    };
  }, [open, portal]);

  const panel = portal
    ? createPortal(
        <div ref={panelRef} className="popover popover-portal" style={{ ...pos, ...(width ? { width } : {}) }}>{children}</div>,
        document.body,
      )
    : <div ref={panelRef} className={`popover popover-${align}`} style={width ? { width } : undefined}>{children}</div>;

  return (
    <div className="pop-wrap" ref={ref}>
      {trigger}
      {open && panel}
    </div>
  );
}

// ---------- States
export function Skeleton({ lines = 3, height = 52 }: { lines?: number; height?: number }) {
  return <div className="skeleton-list" aria-busy="true">{Array.from({ length: lines }, (_, i) => <div key={i} className="skeleton" style={{ height }} />)}</div>;
}

/** What went wrong, in plain words, and what to do about it. The technical message stays as small print for support. */
export function errorKind(error: unknown): 'notFound' | 'forbidden' | 'signedOut' | 'offline' | 'bitrix' | 'other' {
  const { status, code } = (error || {}) as { status?: number; code?: unknown };
  if (status === 404) return 'notFound';
  if (status === 403) return 'forbidden';
  if (status === 401) return 'signedOut';
  if (error instanceof TypeError || (typeof navigator !== 'undefined' && navigator.onLine === false)) return 'offline';
  // The server says when it was Bitrix24 that didn't answer (bitrix_unavailable, bitrix_error, …)
  if (Number(status) >= 500 && typeof code === 'string' && code.startsWith('bitrix_')) return 'bitrix';
  return 'other';
}

export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { t } = useT();
  const kind = errorKind(error);
  const msg = error instanceof Error ? error.message : String(error);
  const text = { notFound: t.errNotFound, forbidden: t.errForbidden, signedOut: t.errSignedOut, offline: t.errOffline, bitrix: t.errBitrix, other: t.errOther }[kind];
  const canRetry = onRetry && (kind === 'offline' || kind === 'bitrix' || kind === 'other');
  return (
    <Callout tone="danger" title={text.title} action={canRetry ? <button className="btn btn-sm" onClick={onRetry}>{t.retry}</button>
      : kind === 'signedOut' ? <button className="btn btn-sm" onClick={() => window.location.reload()}>{t.signInAgain}</button> : undefined}>
      {text.body}{(kind === 'bitrix' || kind === 'other') && msg && <span className="err-detail">{msg}</span>}
    </Callout>
  );
}

/** What GET /api/records says about a list that isn't whole: cut at 1,000 a pipeline, or a part Bitrix24 didn't send. */
export interface ListState { truncated?: boolean; partial?: boolean }

/** The warning over a list (or numbers counted from lists) that isn't whole; nothing when it is. */
export function ListNote({ lists }: { lists: (ListState | undefined)[] }) {
  const { t } = useT();
  return (
    <>
      {lists.some((x) => x?.partial) && <Callout tone="warning">{t.listPartial}</Callout>}
      {lists.some((x) => x?.truncated) && <Callout tone="warning">{t.tooMany}</Callout>}
    </>
  );
}

export function EmptyState({ title, children, icon, action }: { title?: ReactNode; children?: ReactNode; icon?: ReactNode; action?: ReactNode }) {
  const { t } = useT();
  return (
    <div className="empty">
      <div className="empty-icon">{icon || <Inbox size={22} />}</div>
      <div className="empty-title">{title || t.nothingHere}</div>
      {children && <div className="empty-text">{children}</div>}
      {action}
    </div>
  );
}

// ---------- Emphasis blocks
type Tone = 'info' | 'warning' | 'danger' | 'success' | 'brand' | 'neutral';
const TONE_ICON: Record<Tone, ReactNode> = {
  info: <Info size={18} />, warning: <TriangleAlert size={18} />, danger: <CircleAlert size={18} />,
  success: <CircleCheck size={18} />, brand: <Info size={18} />, neutral: <Info size={18} />,
};

export function Callout({ tone = 'info', title, children, action, icon }: { tone?: Tone; title?: ReactNode; children?: ReactNode; action?: ReactNode; icon?: ReactNode }) {
  return (
    <div className={`callout callout-${tone}`}>
      <span className="callout-icon">{icon || TONE_ICON[tone]}</span>
      <div className="callout-body">
        {title && <div className="callout-title">{title}</div>}
        {children && <div className="callout-text">{children}</div>}
      </div>
      {action && <div className="callout-action">{action}</div>}
    </div>
  );
}

export function Stat({ label, value, hint, tone = 'neutral', icon, active, onClick }: {
  label: string; value: ReactNode; hint?: string; tone?: Tone; icon?: ReactNode; active?: boolean; onClick?: () => void;
}) {
  const Tag = onClick ? 'button' : 'div';
  return (
    <Tag className={`stat stat-${tone} ${active ? 'stat-active' : ''} ${onClick ? 'stat-click' : ''}`} onClick={onClick} {...(onClick ? { type: 'button', 'aria-pressed': !!active } : {})}>
      <div className="stat-top"><span className="stat-label">{label}</span>{icon && <span className="stat-icon">{icon}</span>}</div>
      <div className="stat-value">{value}</div>
      {hint && <div className="stat-hint">{hint}</div>}
    </Tag>
  );
}

export function Badge({ tone = 'neutral', children, title }: { tone?: Tone | 'violet'; children: ReactNode; title?: string }) {
  return <span className={`badge badge-${tone}`} title={title}>{children}</span>;
}

/** "4.2. Материал бүрдүүлэлт" reads as "Материал бүрдүүлэлт" in the simple view. */
export const plainStage = (name: string) => name.replace(/^\s*\d+(\.\d+)*\.?\s+/, '');

export function StageBadge({ info, showStep }: { info: StageInfo; showStep?: boolean }) {
  const simple = useMode().mode === 'simple';
  const color = stageColor(info.stage?.color);
  const failed = info.stage?.semantics === 'failure';
  const won = info.stage?.semantics === 'success';
  return (
    <span className={`stage-badge ${failed ? 'stage-failed' : ''} ${won ? 'stage-won' : ''}`} style={{ '--sc': color } as CSSProperties} title={info.stage?.name}>
      <span className="stage-dot" />
      <span className="stage-text">{simple ? plainStage(info.name) : info.name}</span>
      {showStep && !simple && info.index >= 0 && info.total > 0 && <StageStep i={info.index + 1} n={info.total} />}
    </span>
  );
}

function StageStep({ i, n }: { i: number; n: number }) {
  const { t } = useT();
  return <span className="stage-step" title={t.stepOf(i, n)} aria-label={t.stepOf(i, n)}>{i}/{n}</span>;
}

export function Avatar({ name, size = 32 }: { name: string; size?: number }) {
  const h = hue(name || '?');
  return (
    <span className="avatar" style={{ width: size, height: size, fontSize: size * 0.38, background: `hsl(${h} 70% 92%)`, color: `hsl(${h} 45% 30%)` }} aria-hidden>
      {initials(name || '?')}
    </span>
  );
}

export function Segmented<T extends string>({ value, options, onChange, size }: { value: T; options: { value: T; label: ReactNode; title?: string }[]; onChange: (v: T) => void; size?: 'sm' }) {
  return (
    <div className={`segmented ${size === 'sm' ? 'segmented-sm' : ''}`} role="radiogroup">
      {options.map((o) => (
        <button key={o.value} type="button" role="radio" aria-checked={value === o.value} className={value === o.value ? 'on' : ''} onClick={() => onChange(o.value)} title={o.title}>{o.label}</button>
      ))}
    </div>
  );
}

/** A small "?" next to a page title: one or two sentences on what the page is for. */
export function HelpTip({ text }: { text: ReactNode }) {
  const ux = useUX();
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} setOpen={setOpen} width={300}
      trigger={<button type="button" className="help-tip" aria-label={ux.whatIsThis} aria-expanded={open} onClick={() => setOpen(!open)}>?</button>}>
      <p className="help-tip-text">{text}</p>
    </Popover>
  );
}

export function PageHeader({ title, subtitle, actions, eyebrow, help }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode; eyebrow?: ReactNode; help?: ReactNode }) {
  return (
    <header className="page-header">
      <div>
        {eyebrow && <div className="eyebrow">{eyebrow}</div>}
        <div className="page-title-row"><h1>{title}</h1>{help && <HelpTip text={help} />}</div>
        {subtitle && <p className="page-sub">{subtitle}</p>}
      </div>
      {actions && <div className="page-actions">{actions}</div>}
    </header>
  );
}

export function Card({ title, count, actions, children, flush, className }: { title?: ReactNode; count?: number; actions?: ReactNode; children: ReactNode; flush?: boolean; className?: string }) {
  return (
    <section className={`card ${flush ? 'card-flush' : ''} ${className || ''}`}>
      {(title || actions) && (
        <header className="card-head">
          <h2>{title}{count !== undefined && <span className="count">{count}</span>}</h2>
          {actions && <div className="card-actions">{actions}</div>}
        </header>
      )}
      {children}
    </section>
  );
}

export function Progress({ value, total, tone = 'brand', label }: { value: number; total: number; tone?: Tone; label?: string }) {
  const pct = total ? Math.round((value / total) * 100) : 0;
  return (
    <span className={`progress progress-${tone}`} role="progressbar" aria-valuenow={value} aria-valuemin={0} aria-valuemax={total} aria-label={label ?? `${value}/${total}`}>
      <span style={{ width: `${pct}%` }} />
    </span>
  );
}

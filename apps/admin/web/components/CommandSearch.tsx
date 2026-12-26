import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from 'react';
import { createPortal, flushSync } from 'react-dom';
import { useNavigate } from 'react-router';
import { ArrowLeft, Loader2, Search, X } from 'lucide-react';
import type { PageItem } from '../pages';
import type { Team } from '../../shared/teams';
import { ownOnly } from '../../shared/perms';
import { useNarrow, type Me } from '../lib';
import { recentHits, suggestions, useSearch, type Group } from '../search';
import { parse } from '../searchMatch';
import { shareMenu, type CatalogItem, type Hit } from '../searchCatalog';
import { useSearchT, type GroupId } from '../searchText';
import { HitLine, useOpenHit } from './SearchHits';

/** Search from anywhere: students, pages, settings, files… in groups, as you type. Ctrl/⌘ K opens it. On a phone it fills the screen. */
export function CommandSearch({ me, team, trainingMenu, pages }: { me: Me; team?: Team; trainingMenu: boolean; pages: PageItem[] }) {
  const s = useSearchT();
  const phone = useNarrow(760);
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const wrap = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const { open: openHit, windows } = useOpenHit(me, team);

  // The search page needs the same menu (searchCatalog.ts); usePages makes a new list on every render, so only a changed one is shared
  const key = JSON.stringify([me, team?.id, trainingMenu, pages.map((p) => [p.id, p.label, p.hint, p.sub, p.count])]);
  useLayoutEffect(() => { shareMenu({ me, team, pages, training: trainingMenu }); }, [key]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => () => shareMenu(null), []);

  // Within the tap itself, or a phone doesn't bring up its keyboard
  const show = () => { flushSync(() => setOpen(true)); input.current?.focus(); input.current?.select(); };
  const close = (back = true) => { setOpen(false); if (back) (phone ? opener.current : input.current)?.[phone ? 'focus' : 'blur'](); };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); show(); } };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const pick = (hit: Hit) => { close(false); input.current?.blur(); setQ(''); openHit(hit); };
  const box = { me, team, pages, q, setQ, open, input, pick, close, show: () => setOpen(true) };
  return (
    <div className="cmd" data-tour="search" ref={wrap} onBlur={(e) => { if (!phone && !wrap.current?.contains(e.relatedTarget)) setOpen(false); }}>
      {phone ? (
        <>
          <button ref={opener} type="button" className="find-open" onClick={show} aria-label={s.inputLabel} aria-haspopup="dialog"><Search size={17} aria-hidden /><span>{s.title}</span></button>
          {open && createPortal(<div className="find-full" role="dialog" aria-modal="true" aria-label={s.title} onKeyDown={keepInside}><Box {...box} phone /></div>, document.body)}
        </>
      ) : <Box {...box} />}
      {windows}
    </div>
  );
}

/** Tab goes round inside the full-screen search. */
function keepInside(e: ReactKeyboardEvent<HTMLDivElement>) {
  if (e.key !== 'Tab') return;
  const all = [...e.currentTarget.querySelectorAll<HTMLElement>('button, input')].filter((x) => x.tabIndex >= 0);
  const end = e.shiftKey ? all[0] : all[all.length - 1];
  if (document.activeElement === end) { e.preventDefault(); (e.shiftKey ? all[all.length - 1] : all[0])?.focus(); }
}

type Line = { key: string; hit: Hit & Pick<CatalogItem, 'icon'> };

function Box({ me, team, pages, q, setQ, open, input, pick, close, show, phone }: {
  me: Me; team?: Team; pages: PageItem[]; q: string; setQ: (q: string) => void; open: boolean; input: RefObject<HTMLInputElement | null>;
  pick: (hit: Hit) => void; close: () => void; show: () => void; phone?: boolean;
}) {
  const s = useSearchT();
  const nav = useNavigate();
  const id = useId();
  const [kind, setKind] = useState<GroupId | ''>('');
  const [sel, setSel] = useState(0);
  const [moved, setMoved] = useState(false);
  const list = useRef<HTMLDivElement>(null);
  const typed = q.trim();
  const query = useMemo(() => parse(typed), [typed]);
  const found = useSearch(q, { kind, limit: kind ? 20 : 4, on: open });
  useEffect(() => { setSel(0); setMoved(false); }, [typed, kind, open]);
  useEffect(() => { if (!typed || !open) setKind(''); }, [typed, open]);

  // The types to filter by are the ones the words were found in; they stay while one of them is chosen
  const [kinds, setKinds] = useState<GroupId[]>([]);
  useEffect(() => { if (!kind) setKinds(found.groups.map((g) => g.id)); }, [kind, found.groups]);

  const empty = !typed;
  const recent = useMemo(() => (open && empty ? recentHits(me, found.catalog) : []), [open, empty, me, found.catalog]);
  const suggested = useMemo(() => (open && empty ? suggestions(found.catalog, new Set(pages.filter((p) => p.count).map((p) => `page:${p.id}`)), new Set(recent.map((x) => x.id))) : []), [open, empty, found.catalog, pages, recent]);
  const sections: { id: string; name: string; lines: Line[]; group?: Group }[] = empty
    ? [{ id: 'recent', name: s.recent, lines: recent.map((hit) => ({ key: `r:${hit.id}`, hit })) }, { id: 'suggested', name: s.suggested, lines: suggested.map((hit) => ({ key: `s:${hit.id}`, hit })) }].filter((x) => x.lines.length)
    : found.groups.map((g) => ({ id: g.id, name: s.groups[g.id], group: g, lines: g.items.map((hit) => ({ key: hit.id, hit })) }));
  const lines = sections.flatMap((x) => x.lines);
  const at = Math.min(sel, Math.max(0, lines.length - 1));
  useEffect(() => { if (moved) list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }); }, [at, moved]);

  const all = (k: GroupId | '' = kind) => { close(); nav(`/search?q=${encodeURIComponent(typed)}${k ? `&kind=${k}` : ''}`); };
  const go = (to: number) => { setMoved(true); setSel((to + lines.length) % Math.max(1, lines.length)); };
  const onKeyDown = (e: ReactKeyboardEvent) => {
    if (e.nativeEvent.isComposing) return; // Enter that only finishes a Korean letter
    if (e.key === 'ArrowDown') { e.preventDefault(); if (open) go(at + 1); else show(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); go(at - 1); }
    else if (e.key === 'Enter') {
      e.preventDefault();
      if (typed.length === 1) return;
      // Before the students are here the first line isn't the best one yet: the page shows them when they come
      if (lines[at] && (moved || !found.loading)) pick(lines[at].hit);
      else if (typed) all();
    } else if (e.key === 'Escape') { e.preventDefault(); if (q && open) setQ(''); else close(); }
  };
  const total = lines.length;
  const option = (key: string) => `${id}-${key}`;
  let n = -1;

  return (
    <>
      <div className="find-input">
        {phone ? <button type="button" className="icon-btn" onClick={() => close()} aria-label={s.close}><ArrowLeft size={20} /></button> : <Search size={17} className="cmd-icon" aria-hidden />}
        <input ref={input} value={q} placeholder={s.placeholder} aria-label={s.inputLabel} maxLength={100} type="text" inputMode="search" enterKeyHint="search" autoComplete="off" autoCorrect="off" spellCheck={false}
          role="combobox" aria-expanded={open} aria-controls={`${id}-list`} aria-autocomplete="list" aria-activedescendant={open && lines[at] ? option(lines[at].key) : undefined}
          onChange={(e) => { setQ(e.target.value); show(); }} onFocus={show} onClick={show} onKeyDown={onKeyDown} />
        {q ? <button type="button" className="icon-btn find-clear" aria-label={s.clear} onMouseDown={(e) => e.preventDefault()} onClick={() => { setQ(''); input.current?.focus(); }}><X size={16} /></button> : !phone && <kbd className="cmd-kbd">Ctrl K</kbd>}
      </div>
      {open && (
        // A press on the panel keeps the cursor in the box
        <div className="find-panel" onMouseDown={(e) => { if (!(e.target as Element).closest('button')) e.preventDefault(); }}>
          {typed.length > 1 && (kinds.length > 1 || kind) && (
            <div className="find-kinds" role="group" aria-label={s.only}>
              {(['', ...kinds] as const).map((k) => <button key={k} type="button" className={`chip ${kind === k ? 'chip-on' : ''}`} aria-pressed={kind === k} onMouseDown={(e) => e.preventDefault()} onClick={() => setKind(k)}>{k ? s.groups[k] : s.all}</button>)}
            </div>
          )}
          <div className="find-list" id={`${id}-list`} role="listbox" aria-label={s.title} ref={list}>
            {sections.map((x) => (
              <div key={x.id} role="group" aria-labelledby={option(x.id)} className="find-group">
                <div className="find-head">
                  <span id={option(x.id)}>{x.name}</span>
                  {x.group?.more && !kind && <button type="button" onMouseDown={(e) => e.preventDefault()} onClick={() => all(x.group!.id)} aria-label={s.showAllOf(x.name)}>{s.showAll}</button>}
                </div>
                {x.lines.map((line) => {
                  n++;
                  const i = n;
                  return (
                    <div key={line.key} id={option(line.key)} role="option" aria-selected={i === at} className={`find-row ${i === at ? 'sel' : ''}`} onMouseMove={() => { if (sel !== i) setSel(i); }} onClick={() => pick(line.hit)}>
                      <HitLine hit={line.hit} query={query} typed={typed} />
                    </div>
                  );
                })}
              </div>
            ))}
          </div>
          {found.loading && <div className="find-note"><Loader2 size={15} className="spin" aria-hidden /> {s.looking}</div>}
          {typed.length === 1 && <div className="find-note">{s.oneMore}</div>}
          {typed.length > 1 && !found.loading && !total && found.failed !== 'all' && (kind
            ? <div className="find-none"><b>{s.noneIn(s.groups[kind], typed)}</b><button type="button" className="btn btn-sm" onMouseDown={(e) => e.preventDefault()} onClick={() => setKind('')}>{s.everywhere}</button></div>
            : <div className="find-none"><b>{s.none(typed)}</b><span>{s.noneTip}{ownOnly(me.persona, team) && ` ${s.ownHint}`}</span></div>)}
          {!found.loading && found.failed === 'all' && <div className="find-note find-failed">{s.failedAll} <button type="button" className="link-btn" onClick={found.retry}>{s.retry}</button></div>}
          {Array.isArray(found.failed) && found.failed.length > 0 && <div className="find-note find-failed">{s.failed(found.failed.map((g) => s.groups[g]).join(', '))}</div>}
          {empty && <p className="find-note">{s.hint}</p>}
          <div className="sr-only" role="status">{typed.length > 1 && !found.loading ? (total ? s.found(total) : s.none(typed)) : ''}</div>
          {typed.length > 1 && (
            <div className="find-foot">
              {!phone && <span aria-hidden><kbd>↑</kbd><kbd>↓</kbd> {s.keys} <kbd>Enter</kbd> {s.keysOpen} <kbd>Esc</kbd> {s.keysClose}</span>}
              <button type="button" className="link-btn" onMouseDown={(e) => e.preventDefault()} onClick={() => all()}>{s.showAll}</button>
            </div>
          )}
        </div>
      )}
    </>
  );
}

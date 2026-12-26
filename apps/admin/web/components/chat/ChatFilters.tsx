// The filters over the student chats: a row of quick chips as in Facebook, and one "Filter" button that opens a small
// sheet with the stages before and after the contract, the schools and the programmes. Every number is how many of this
// person's own chats are behind it. The parent keeps the value and adds filterQuery(value) to its request.
import { useEffect, useId, useLayoutEffect, useRef, useState, type FormEvent, type RefObject } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Bookmark, Check, Search, SlidersHorizontal, X } from 'lucide-react';
import type { StaffChatFilters } from '@eduline/api';
import { api } from '../../api';
import { useChatFiltersT } from '../../chatFiltersText';
import { pipelineName, stageInfo, usePortal } from '../../lib';
import { ErrorBox, Skeleton } from '../ui';
import {
  chooseProgram, emptyFilter, filterQuery, findSchools, isEmptyFilter, loadSaved, phaseOfStage, sheetCount, stageGroups, storeSaved, togglePhase, togglePicked,
  toggleSchool, toggleStage, withSaved, type ChatFilter, type ChatPhase, type SavedFilter,
} from '../../chatFilters';

export { emptyFilter, filterQuery };
export type { ChatFilter };

/** The choices and their counts. Under ['app', 'convs'], so a new message or opening a chat refreshes them with the list. */
export const useChatFilterCounts = () => useQuery({
  queryKey: ['app', 'convs', 'filters'], queryFn: () => api.get<StaffChatFilters>('/api/app/chat/filters'),
  staleTime: 15_000, refetchInterval: 60_000,
});

const PHASES: ChatPhase[] = ['deal', 'spa'];

/** Keeps the sheet inside the chat window (or whatever cuts it off) and the screen: it scrolls instead of running out of sight. */
function useFit(sheet: RefObject<HTMLElement | null>, open: boolean) {
  useLayoutEffect(() => {
    const el = sheet.current;
    if (!open || !el) return;
    let clip = el.parentElement;
    while (clip && getComputedStyle(clip).overflowY === 'visible') clip = clip.parentElement;
    const fit = () => {
      const bottom = Math.min(clip?.getBoundingClientRect().bottom ?? Infinity, window.innerHeight);
      el.style.maxHeight = `${Math.max(240, Math.min(620, bottom - el.getBoundingClientRect().top - 10))}px`;
    };
    fit();
    const watch = new ResizeObserver(fit);
    if (clip) watch.observe(clip);
    window.addEventListener('resize', fit);
    return () => { watch.disconnect(); window.removeEventListener('resize', fit); };
  }, [sheet, open]);
}

export function ChatFilters({ value, onChange, compact = false }: { value: ChatFilter; onChange: (f: ChatFilter) => void; compact?: boolean }) {
  const c = useChatFiltersT();
  const counts = useChatFilterCounts();
  const portal = usePortal();
  const [open, setOpen] = useState(false);
  const [saved, setSaved] = useState<SavedFilter[]>(loadSaved);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const sheet = useRef<HTMLDivElement>(null);
  const sheetId = useId();
  const d = counts.data;
  useFit(sheet, open);

  const close = () => { setOpen(false); button.current?.focus(); };
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => { if (!root.current?.contains(e.target as Node)) setOpen(false); };
    // Escape closes the sheet only, not the chat window around it
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      close();
    };
    sheet.current?.focus();
    document.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey, true);
    return () => { document.removeEventListener('mousedown', onDown); window.removeEventListener('keydown', onKey, true); };
  }, [open]);

  const stageName = (id: string) => {
    const known = stageInfo(portal.data, id);
    return known.stage ? known.name : d?.stages.find((s) => s.id === id)?.name || id;
  };
  const programName = (id: string) => d?.programs.find((p) => p.id === id)?.name || id;
  const keep = (list: SavedFilter[]) => { setSaved(list); storeSaved(list); };

  // The academy has no school to pick, so its teachers don't get the two chips.
  const same = filterQuery(value);
  const schoolChips = !!d?.available && d.picked.yes + d.picked.no > 0;
  const quick = [
    { key: 'all', label: c.all, on: isEmptyFilter(value), n: undefined, set: () => emptyFilter },
    { key: 'unread', label: c.unread, on: value.unread, n: d?.unread || undefined, set: () => ({ ...value, unread: !value.unread }) },
    ...(schoolChips || value.picked ? (['no', 'yes'] as const).map((p) => ({
      key: p, label: compact ? (p === 'no' ? c.noneShort : c.pickedShort) : p === 'no' ? c.none : c.picked, on: value.picked === p, n: d?.picked[p], set: () => togglePicked(value, p),
    })) : []),
  ];
  const chosen: { key: string; label: string; phase?: ChatPhase; without: ChatFilter }[] = [
    ...(value.program ? [{ key: 'program', label: programName(value.program), without: { ...value, program: '' } }] : []),
    ...(value.phase ? [{ key: 'phase', label: value.phase === 'deal' ? c.before : c.after, phase: value.phase, without: { ...value, phase: '' as const } }] : []),
    ...value.stages.map((id) => ({ key: id, label: stageName(id), phase: phaseOfStage(id), without: toggleStage(value, id) })),
    ...(value.school ? [{ key: 'school', label: d?.schools.find((s) => s.id === value.school)?.name || value.schoolName || value.school, without: { ...value, school: '', schoolName: '' } }] : []),
  ];
  const n = sheetCount(value);
  const chip = (q: (typeof quick)[number]) => (
    <button key={q.key} type="button" className={`chip ${q.on ? 'chip-on' : ''}`} aria-pressed={q.on} onClick={() => onChange(q.set())}>
      {q.label}{q.n !== undefined && <span className="chip-n">{q.n}</span>}
    </button>
  );
  // A saved filter's own chip says it all
  const tags = chosen.length > 0 && (open || !saved.some((s) => filterQuery(s.filter) === same)) && (
    <div className="cf-chosen" role="group" aria-label={c.chosen}>
      {chosen.map((x) => (
        <span key={x.key} className={`cf-tag ${x.phase ? `cf-tag-${x.phase}` : ''}`}>
          <span title={x.label}>{x.label}</span>
          <button type="button" aria-label={c.remove(x.label)} onClick={() => onChange(x.without)}><X size={13} /></button>
        </span>
      ))}
      {!open && <button type="button" className="link-btn small" onClick={() => onChange(emptyFilter)}>{c.clear}</button>}
    </div>
  );

  return (
    <div className={`cf ${compact ? 'cf-compact' : ''}`} ref={root}>
      <div className="cf-bar" role="group" aria-label={c.label}>
        <div className="cf-chips">{quick.slice(0, 2).map(chip)}</div>
        {quick.length + saved.length > 2 && (
          <div className="cf-chips cf-chips-more">
            {quick.slice(2).map(chip)}
            {saved.map((s) => {
              const on = filterQuery(s.filter) === same;
              return (
                <button key={`saved ${s.name}`} type="button" className={`chip ${on ? 'chip-on' : ''}`} aria-pressed={on} onClick={() => onChange(on ? emptyFilter : s.filter)}>
                  <Bookmark size={13} aria-hidden /> {s.name}
                </button>
              );
            })}
          </div>
        )}
        <button ref={button} type="button" className={`btn btn-sm cf-open ${n ? 'btn-on' : ''}`} aria-expanded={open} aria-controls={open ? sheetId : undefined} onClick={() => setOpen(!open)}>
          <SlidersHorizontal size={15} aria-hidden /> {c.filter}{n > 0 && <span className="btn-n">{n}</span>}
        </button>
      </div>
      {d && !d.available && <p className="cf-off small">{c.off}</p>}
      {!open && tags}
      {open && (
        <div id={sheetId} ref={sheet} className="cf-sheet" role="dialog" aria-label={c.filter} tabIndex={-1}>
          <header className="cf-head">
            <b>{c.filter}</b>
            <button type="button" className="icon-btn icon-btn-xs" aria-label={c.close} onClick={close}><X size={16} /></button>
          </header>
          <div className="cf-body">
            {tags}
            {counts.error && !d ? <ErrorBox error={counts.error} onRetry={() => counts.refetch()} /> : !d ? <Skeleton lines={5} /> : (
              <Choices d={d} compact={compact} value={value} onChange={onChange} stageName={stageName} pipeline={(et, cat) => pipelineName(portal.data, et, cat)} />
            )}
            {(saved.length > 0 || !isEmptyFilter(value)) && (
              <Mine saved={saved} canSave={!isEmptyFilter(value) && !saved.some((s) => filterQuery(s.filter) === same)}
                onSave={(name) => keep(withSaved(saved, name, value))} onForget={(name) => keep(saved.filter((s) => s.name !== name))} />
            )}
          </div>
          <footer className="cf-foot">
            <button type="button" className="btn btn-sm" disabled={isEmptyFilter(value)} onClick={() => onChange(emptyFilter)}>{c.clear}</button>
            <button type="button" className="btn btn-sm btn-primary" onClick={close}>{c.show}</button>
          </footer>
        </div>
      )}
    </div>
  );
}

function Choices({ d, compact, value, onChange, stageName, pipeline }: {
  d: StaffChatFilters; compact: boolean; value: ChatFilter; onChange: (f: ChatFilter) => void; stageName: (id: string) => string; pipeline: (et: number, cat: number) => string;
}) {
  const c = useChatFiltersT();
  const [typed, setTyped] = useState('');
  const schoolsShown = compact ? 3 : 5;
  const schools = findSchools(d.schools, typed, value.school, typed ? 6 : schoolsShown);
  return (
    <>
      {(d.programs.length > 1 || value.program) && (
        <section>
          <h3>{c.program}</h3>
          <div className="cf-programs">
            {[{ id: '', name: c.everyProgram, count: undefined }, ...d.programs].map((p) => (
              <button key={p.id} type="button" className={`chip ${value.program === p.id ? 'chip-on' : ''}`} aria-pressed={value.program === p.id}
                onClick={() => onChange(chooseProgram(value, p.id, d.stages))}>{p.name}{p.count !== undefined && <span className="chip-n">{p.count}</span>}</button>
            ))}
          </div>
        </section>
      )}
      {d.schools.length > 0 && (
        <section>
          <h3>{c.school}</h3>
          {d.schools.length > schoolsShown && (
            <label className="cf-search"><Search size={15} aria-hidden /><input value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={c.findSchool} aria-label={c.findSchool} /></label>
          )}
          <ul className="cf-list">
            {schools.shown.map((s) => (
              <li key={s.id}><Row label={s.name} n={s.count} on={value.school === s.id} onClick={() => onChange(toggleSchool(value, s.id, s.name))} /></li>
            ))}
          </ul>
          {!schools.shown.length && <p className="muted small">{c.noSchool}</p>}
          {schools.more > 0 && <p className="muted small">{c.more(schools.more)}</p>}
        </section>
      )}
      {d.available && (
        <div className="cf-phases">
          {PHASES.map((phase) => {
            const groups = stageGroups(d.stages, phase, value.program);
            return (
              <section key={phase} className={`cf-phase cf-phase-${phase}`}>
                <h3><span className={`phase-dot phase-${phase}`} aria-hidden /> {phase === 'deal' ? c.before : c.after}</h3>
                {!groups.length ? <p className="muted small">{c.nobody}</p> : (
                  <>
                    <Row strong label={phase === 'deal' ? c.allBefore : c.allAfter} n={value.program ? undefined : d.phases[phase]} on={value.phase === phase} onClick={() => onChange(togglePhase(value, phase))} />
                    {groups.map((g) => (
                      <div key={g.pipeline}>
                        {groups.length > 1 && <p className="cf-pipe">{pipeline(g.entityTypeId, g.categoryId)}</p>}
                        <ul className="cf-list">
                          {g.stages.map((s) => (
                            <li key={s.id}><Row label={stageName(s.id)} n={s.count} on={value.stages.includes(s.id)} onClick={() => onChange(toggleStage(value, s.id))} /></li>
                          ))}
                        </ul>
                      </div>
                    ))}
                  </>
                )}
              </section>
            );
          })}
        </div>
      )}
    </>
  );
}

function Row({ label, n, on, strong, onClick }: { label: string; n?: number; on: boolean; strong?: boolean; onClick: () => void }) {
  return (
    <button type="button" className={`cf-row ${on ? 'on' : ''} ${strong ? 'cf-row-all' : ''}`} aria-pressed={on} onClick={onClick}>
      <span className="cf-box" aria-hidden>{on && <Check size={12} strokeWidth={3} />}</span>
      <span className="cf-row-name">{label}</span>
      {n !== undefined && <span className="cf-n tnum">{n}</span>}
    </button>
  );
}

function Mine({ saved, canSave, onSave, onForget }: { saved: SavedFilter[]; canSave: boolean; onSave: (name: string) => void; onForget: (name: string) => void }) {
  const c = useChatFiltersT();
  const [name, setName] = useState('');
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    onSave(name.trim());
    setName('');
  };
  return (
    <section>
      <h3>{c.mine}</h3>
      {saved.length > 0 && (
        <div className="cf-chosen">
          {saved.map((s) => (
            <span key={s.name} className="cf-tag"><Bookmark size={13} aria-hidden /><span title={s.name}>{s.name}</span>
              <button type="button" aria-label={c.forget(s.name)} onClick={() => onForget(s.name)}><X size={13} /></button></span>
          ))}
        </div>
      )}
      {canSave && (
        <form className="cf-save" onSubmit={submit}>
          <label className="small">{c.saveAs}
            <input value={name} maxLength={30} onChange={(e) => setName(e.target.value)} placeholder={c.nameEg} aria-label={c.name} /></label>
          <button className="btn btn-sm" disabled={!name.trim()}>{c.save}</button>
        </form>
      )}
    </section>
  );
}

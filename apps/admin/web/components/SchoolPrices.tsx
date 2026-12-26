// Settings → Prices → D2 Korea: the three packages, then every school once with a three-way switch for its undergraduate
// and one for its graduate programmes. A press is saved at once and can be undone (backend crm/school_prices.go).
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { useMutation, useMutationState, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, ChevronDown, Pencil, Search, Undo2, X } from 'lucide-react';
import type { PricePackage, SchoolPriceAnswer, SchoolPriceEdit, SchoolPriceLine, SchoolPriceRow, SchoolPriceTable } from '@eduline/api';
import { api } from '../api';
import { useOrgSettings } from '../rules';
import { LEVELS, cellOf, countOn, filterSchools, packageAt, pressed, programName, sheetSays, type Level, type PackageId, type PriceFilter } from '../schoolPrices';
import { useSchoolPricesText } from '../schoolPricesText';
import { usePrices } from '../pricesText';
import { useDiscountText } from '../discountText';
import { SettingLines } from './SettingLines';
import { Card, EmptyState, ErrorBox, Modal, Skeleton, useToast } from './ui';

const KEY = ['prices', 'schools'];
const won = (n: number) => `₩${n.toLocaleString('en-US')}`;

interface Press { schools: string[]; level?: Level | 'all'; program?: string; package: PackageId | 'none' }
/** What the bar at the bottom says about the last change. */
interface Done { text: string; edit: number }

export function SchoolPrices() {
  const w = useSchoolPricesText();
  const toast = useToast();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: KEY, queryFn: () => api.get<SchoolPriceTable>('/api/school-prices') });
  // The "no price" rule is changed on this same screen
  const rulesAt = useOrgSettings().dataUpdatedAt;
  useEffect(() => { void qc.invalidateQueries({ queryKey: KEY }); }, [qc, rulesAt]);
  const [filter, setFilter] = useState<PriceFilter>('all');
  const [find, setFind] = useState('');
  const [picked, setPicked] = useState<string[]>([]);
  const [open, setOpen] = useState('');
  const [done, setDone] = useState<Done | null>(null);
  // What can be undone stays until the next change; the rest goes by itself
  useEffect(() => { if (!done || done.edit) return; const id = setTimeout(() => setDone(null), 5000); return () => clearTimeout(id); }, [done]);
  const [ask, setAsk] = useState<Press | null>(null);
  const [editing, setEditing] = useState<PricePackage | null>(null);

  const packName = (id: string) => q.data?.packages.find((p) => p.id === id)?.name || w.packs[id];
  // A switch says the amount; a name is only for the free one, and for a package an admin has named
  const packLabel = (p: PricePackage) => (p.id === 'free' ? packName('free') : won(p.amount));
  const nameOf = (s: SchoolPriceRow) => (s.other ? w.other : s.name);
  const programOf = (id: string) => { const p = q.data!.programs.find((x) => x.id === id); return p && id ? programName(p, w.degrees) : w.noProgram; };
  const whatOf = (x: { level?: string; program?: string }) => (x.program ? programOf(x.program) : x.level === 'all' ? w.both : w.level[x.level || 'ug']);

  const take = (a: SchoolPriceAnswer) => {
    qc.setQueryData(KEY, a.table);
    void qc.invalidateQueries({ queryKey: ['sheet-prices'] }); // the payments tab of the team's sheet goes by these prices
  };
  // One at a time, so a quick second press never shows an older answer
  const press = useMutation({
    mutationKey: ['school-price'], scope: { id: 'school-price' },
    mutationFn: (x: Press) => api.put<SchoolPriceAnswer>('/api/school-prices', x),
    onSuccess: (a, x) => {
      take(a);
      setPicked((s) => (x.schools.length > 1 ? [] : s));
      const table = a.table;
      const one = table.schools.find((s) => s.key === x.schools[0]);
      const pack = table.packages.find((p) => p.id === x.package);
      setDone(a.edit ? { edit: a.edit, text: `${x.schools.length > 1 ? w.many(a.changed) : one ? nameOf(one) : ''} · ${whatOf(x)}: ${pack ? packLabel(pack) : w.cleared}` } : { edit: 0, text: w.nothing });
    },
    onError: (e) => { toast((e as Error).message, 'error'); void q.refetch(); },
  });
  const undo = useMutation({
    scope: { id: 'school-price' },
    mutationFn: (id: number) => api.post<SchoolPriceAnswer>(`/api/school-prices/edits/${id}/undo`),
    onSuccess: (a) => { take(a); setDone({ edit: 0, text: w.undone }); },
    onError: (e) => { toast((e as Error).message, 'error'); setDone(null); void q.refetch(); },
  });
  // Presses on their way are shown as if saved
  const waiting = useMutationState({ filters: { mutationKey: ['school-price'], status: 'pending' }, select: (m) => m.state.variables as Press });
  const table = useMemo(() => q.data && waiting.reduce((t, x) => (x && x.package !== 'none' ? pressed(t, x.schools, x, x.package) : t), q.data), [q.data, waiting]);

  // The rows stay while someone works through them: a school that no longer fits the filter leaves with the next filter
  const ready = !!table;
  const shownKeys = useMemo(() => new Set(table ? filterSchools(table, filter, find).map((s) => s.key) : []), [ready, filter, find]); // eslint-disable-line react-hooks/exhaustive-deps

  if (q.error) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  if (!table) return <Skeleton lines={8} />;
  const rows = table.schools.filter((s) => shownKeys.has(s.key));
  const allPicked = rows.length > 0 && rows.every((s) => picked.includes(s.key));
  const count = (f: PriceFilter) => filterSchools(table, f, '').filter((s) => !s.other || f !== 'all').length;
  const filters: { id: PriceFilter; label: string; n: number }[] = [
    { id: 'all' as const, label: w.filters.all, n: count('all') },
    ...table.packages.map((p) => ({ id: p.id, label: packLabel(p), n: count(p.id) })),
    ...(['unset', 'odd', 'mixed', 'sheet'] as const).map((id) => ({ id, label: w.filters[id], n: count(id) })).filter((f) => f.n > 0 || f.id === 'unset' || f.id === filter),
  ];

  return (
    <>
      <Card title={w.packsTitle}>
        <p className="muted small sp-hint">{w.packsHint}</p>
        <ul className="sp-packs">
          {table.packages.map((p) => (
            <li key={p.id}>
              <span className="sp-pack-name">{packName(p.id)}</span>
              <b className="tnum">{won(p.amount)}</b>
              <span className="muted small">{LEVELS.map((l) => <span key={l}>{w.level[l]}: {w.schoolsOn(countOn(table, p.id, l))}</span>)}</span>
              <button className="btn btn-ghost btn-sm" aria-label={w.changeOf(packName(p.id))} onClick={() => setEditing(q.data!.packages.find((x) => x.id === p.id)!)}><Pencil size={14} aria-hidden /> {w.change}</button>
            </li>
          ))}
        </ul>
      </Card>

      <Rules table={table} />

      <Card title={w.title} count={count('all')} flush actions={(
        <label className="students-find"><Search size={16} aria-hidden />
          <input type="search" value={find} onChange={(e) => setFind(e.target.value)} placeholder={w.find} aria-label={w.find} /></label>
      )}>
        <p className="muted small card-note">{w.how} {w.fromNow}</p>
        <div className="chips-row sp-filters" role="group" aria-label={w.title}>
          {filters.map((f) => <button key={f.id} type="button" className={`chip ${filter === f.id ? 'chip-on' : ''}`} aria-pressed={filter === f.id} onClick={() => setFilter(f.id)}>{f.label}<span className="chip-n">{f.n}</span></button>)}
        </div>
        {rows.length === 0 ? <EmptyState title={w.none} action={<button className="btn" onClick={() => { setFind(''); setFilter('all'); }}>{w.showAll}</button>} /> : (
          <div className="sp-list" role="table" aria-label={w.title}>
            <div className="sp-row sp-head" role="row">
              <span role="columnheader" className="sp-pick"><input type="checkbox" aria-label={w.pickAll} title={w.pickAll} checked={allPicked}
                onChange={() => setPicked(allPicked ? picked.filter((k) => !shownKeys.has(k)) : [...new Set([...picked, ...shownKeys])])} /></span>
              <span role="columnheader">{w.school}</span>
              {LEVELS.map((l) => <span role="columnheader" key={l} className={`sp-${l}`}>{w.level[l]} <span className="muted small">{w.levelSub[l]}</span></span>)}
              <span role="columnheader" className="sp-more" />
            </div>
            {rows.map((s) => (
              <SchoolRow key={s.key} table={table} school={s} name={nameOf(s)} open={open === s.key} picked={picked.includes(s.key)} packLabel={packLabel} packName={packName}
                onOpen={() => setOpen(open === s.key ? '' : s.key)} onPick={() => setPicked((x) => (x.includes(s.key) ? x.filter((k) => k !== s.key) : [...x, s.key]))}
                onPress={(x) => press.mutate({ schools: [s.key], ...x })} />
            ))}
          </div>
        )}
      </Card>

      <History edits={table.edits} busy={undo.isPending} onUndo={(id) => undo.mutate(id)} line={(e) => {
        const p = table.packages.find((x) => x.id === e.what.package);
        if (e.what.was !== undefined) return w.packWas(packName(e.what.package), won(e.what.was), won(e.what.amount));
        const names = e.what.schools.map((n) => n || w.other);
        return `${names.length > 2 ? `${names[0]}, ${w.andMore(names.length - 1)}` : names.join(', ')} · ${whatOf(e.what)}: ${e.what.package === 'none' ? w.cleared : p?.id === 'free' ? packName('free') : won(e.what.amount)}`;
      }} />

      <div className="sp-dock">
        {picked.length > 0 && <Bulk n={picked.length} packages={table.packages} label={packLabel} onClear={() => setPicked([])} onAsk={(level, id) => setAsk({ schools: picked, level, package: id })} />}
        <div role="status">
          {(press.isPending || done) && (
            <div className="sp-done">
              {press.isPending ? <span className="muted">…</span> : <><Check size={17} aria-hidden /><span><b>{done!.edit ? w.saved : ''}</b> {done!.text}</span>
                {!!done!.edit && <button className="btn btn-sm" disabled={undo.isPending} onClick={() => undo.mutate(done!.edit)}><Undo2 size={15} aria-hidden /> {w.undo}</button>}
                <button className="icon-btn icon-btn-sm" aria-label={w.close} title={w.close} onClick={() => setDone(null)}><X size={15} /></button></>}
            </div>
          )}
        </div>
      </div>

      {ask && (
        <Modal title={w.confirmTitle(ask.schools.length)} size="sm" onClose={() => setAsk(null)} footer={<>
          <button className="btn" onClick={() => setAsk(null)}>{w.cancel}</button>
          <button className="btn btn-primary" onClick={() => { press.mutate(ask); setAsk(null); }}>{w.confirm(ask.schools.length)}</button></>}>
          <div className="stack-sm">
            <p><b>{w.confirmText(whatOf(ask), packLabel(table.packages.find((p) => p.id === ask.package)!))}</b></p>
            <ul className="sp-names">{table.schools.filter((s) => ask.schools.includes(s.key)).slice(0, 8).map((s) => <li key={s.key}>{nameOf(s)}</li>)}
              {ask.schools.length > 8 && <li className="muted">{w.andMore(ask.schools.length - 8)}</li>}</ul>
            <p className="muted small">{w.fromNow}</p>
          </div>
        </Modal>
      )}
      {editing && <EditPackage pack={editing} table={table} name={packName(editing.id)} onClose={() => setEditing(null)} onSaved={(a) => { take(a); void qc.invalidateQueries({ queryKey: ['org-settings'] }); setEditing(null); setDone({ edit: 0, text: `${w.saved}: ${a.table.packages.find((p) => p.id === editing.id)?.name || w.packs[editing.id]}` }); }} />}
    </>
  );
}

/** The three-way switch. One Tab stop: ← → go along it, ↑ ↓ to the same column of the next school; Enter or Space sets. */
function Switch({ label, col, packages, on, text, onPress }: { label: string; col: string; packages: PricePackage[]; on: PackageId | null; text: (p: PricePackage) => string; onPress: (id: PackageId) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const stop = on ?? packages[0].id;
  const go = (e: KeyboardEvent) => {
    const all = [...box.current!.querySelectorAll('button')];
    const at = all.indexOf(document.activeElement as HTMLButtonElement);
    let to: HTMLElement | undefined;
    if (e.key === 'ArrowRight') to = all[(at + 1) % all.length];
    else if (e.key === 'ArrowLeft') to = all[(at + all.length - 1) % all.length];
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const same = [...document.querySelectorAll<HTMLElement>(`[data-sp-col="${col}"]`)];
      to = same[same.indexOf(box.current!) + (e.key === 'ArrowDown' ? 1 : -1)]?.querySelectorAll('button')[at];
    } else return;
    e.preventDefault();
    to?.focus();
  };
  return (
    <div className="sp-switch" role="group" aria-label={label} data-sp-col={col} ref={box} onKeyDown={go}>
      {packages.map((p) => <button key={p.id} type="button" className={`sp-${p.id}`} aria-pressed={on === p.id} tabIndex={p.id === stop ? 0 : -1} onClick={() => onPress(p.id)}>{text(p)}</button>)}
    </div>
  );
}

function SchoolRow({ table, school, name, open, picked, packLabel, packName, onOpen, onPick, onPress }: {
  table: SchoolPriceTable; school: SchoolPriceRow; name: string; open: boolean; picked: boolean; packLabel: (p: PricePackage) => string; packName: (id: string) => string;
  onOpen: () => void; onPick: () => void; onPress: (x: Omit<Press, 'schools'>) => void;
}) {
  const w = useSchoolPricesText();
  const free = packName('free');
  const cost = (n: number) => (n === 0 ? free : won(n));
  const degree = (id: string) => programName(table.programs.find((p) => p.id === id)!, w.degrees);
  const notes = (l: SchoolPriceLine) => (l.parts.length ? l.parts.map((p) => w.choice(p.choices.join(', '), cost(p.price), p.set)) : !l.set ? [w.unset(won(l.price))] : packageAt(table.packages, l) ? [] : [w.odd(won(l.price))]);
  return (
    <div className={`sp-item ${picked ? 'sp-picked' : ''}`} role="rowgroup">
      <div className="sp-row" role="row">
        <span role="cell" className="sp-pick"><input type="checkbox" aria-label={w.pick(name)} checked={picked} onChange={onPick} /></span>
        <span role="cell" className="sp-name">{name}</span>
        {LEVELS.map((l) => {
          const c = cellOf(table, school, l);
          if (!c) return <span key={l} role="cell" className={`sp-${l}`} />;
          const says = sheetSays(school, l, c);
          // Programmes that cost the same are said together: "Коллеж: ₩300,000 (тавиагүй)"
          const rest = new Map<string, SchoolPriceLine[]>();
          for (const x of c.rest) { const k = x.parts.length ? x.program : `${x.price}:${x.set}`; rest.set(k, [...(rest.get(k) || []), x]); }
          return (
            <div key={l} role="cell" className={`sp-${l} sp-cell`}>
              <span className="sp-cell-name" aria-hidden>{w.level[l]}</span>
              <Switch label={`${name}, ${w.level[l]}`} col={l} packages={table.packages} on={c.pack} text={packLabel} onPress={(id) => onPress({ level: l, package: id })} />
              {notes(c.main).map((n) => <span key={n} className={`sp-note ${c.main.set && !c.main.parts.length ? '' : 'sp-unset'}`}>{n}</span>)}
              {[...rest.values()].map((xs) => <span key={xs[0].program} className="sp-note">{xs[0].parts.length ? `${degree(xs[0].program)}: ${notes(xs[0]).join(', ')}` : w.rest([...new Set(xs.map((x) => degree(x.program)))].join(', '), cost(xs[0].price), xs[0].set)}</span>)}
              {says !== null && <span className="sp-note">{w.sheet(cost(says))}</span>}
            </div>
          );
        })}
        <span role="cell" className="sp-more"><button className="icon-btn icon-btn-sm" aria-expanded={open} aria-label={w.details(name)} title={w.details(name)} onClick={onOpen}><ChevronDown size={16} /></button></span>
      </div>
      {open && (
        <div className="sp-details" role="row"><div role="cell">
          <p className="muted small">{w.detailsHint}</p>
          <ul>{table.programs.map((p, i) => ({ p, l: school.lines[i] })).map(({ p, l }) => (
            <li key={p.id || '-'}><span>{p.id ? programName(p, w.degrees) : w.noProgram}</span>
              {p.id ? <Switch label={`${name}, ${programName(p, w.degrees)}`} col="one" packages={table.packages} on={packageAt(table.packages, l)} text={packLabel} onPress={(id) => onPress({ program: p.id, package: id })} /> : <b>{cost(l.price)}</b>}
              {(p.id ? notes(l) : l.set ? [] : notes(l)).map((n) => <span key={n} className="sp-note">{n}</span>)}</li>
          ))}</ul>
          <p className="sp-clear">{LEVELS.filter((l) => cellOf(table, school, l)?.main.set).map((l) => <button key={l} className="link-btn" onClick={() => onPress({ level: l, package: 'none' })}>{w.clear(w.level[l])}</button>)}</p>
          <p className="muted small">{w.clearHint}</p>
          {!school.listed && !school.other && table.schools.some((s) => s.listed) && <p className="muted small">{w.gone}</p>}
          {school.updatedBy && school.updatedAt && <p className="muted small">{w.lastBy(school.updatedBy, new Date(school.updatedAt).toLocaleString())}</p>}
        </div></div>
      )}
    </div>
  );
}

function Bulk({ n, packages, label, onClear, onAsk }: { n: number; packages: PricePackage[]; label: (p: PricePackage) => string; onClear: () => void; onAsk: (level: Level | 'all', id: PackageId) => void }) {
  const w = useSchoolPricesText();
  const [level, setLevel] = useState<Level | 'all'>('ug');
  return (
    <section className="sp-bulk" aria-label={w.picked(n)}>
      <b>{w.picked(n)}</b>
      <div className="segmented segmented-sm" role="group" aria-label={w.column}>{([...LEVELS, 'all'] as const).map((l) => <button key={l} type="button" className={level === l ? 'on' : ''} aria-pressed={level === l} onClick={() => setLevel(l)}>{w.level[l]}</button>)}</div>
      <div className="row-actions" role="group" aria-label={w.to}>{packages.map((p) => <button key={p.id} type="button" className="btn btn-sm" onClick={() => onAsk(level, p.id)}>{label(p)}</button>)}</div>
      <button className="link-btn" onClick={onClear}>{w.unpick}</button>
    </section>
  );
}

/** The rules beside the packages: what a second school costs, a school with no price, and discounts. */
function Rules({ table }: { table: SchoolPriceTable }) {
  const w = useSchoolPricesText();
  const p = usePrices();
  const d = useDiscountText();
  const items = useOrgSettings().data?.items;
  const value = (key: string) => Number(items?.find((s) => s.key === key)?.value ?? NaN);
  const full = table.packages.find((x) => x.id === 'full')!.amount;
  const again = value('fees.kr.full_again'), from = value('fees.kr.full_price');
  // "The full fee" follows its package; it is shown only when somebody has set it apart
  const keys = ['fees.kr.missing_price', 'fees.kr.free_step', ...(from && from !== full ? ['fees.kr.full_price'] : []), 'fees.kr.full_again', 'fees.kr.cancelled'];
  return (
    <details className="card sp-fold">
      <summary>{w.rules}<ChevronDown size={16} aria-hidden /></summary>
      <div className="stack">
        <p className="muted small">{!Number.isNaN(again) && <>{w.rulesHint(won(full), won(again))} </>}{p.halfNote}</p>
        <SettingLines keys={keys} />
        <h3>{d.title}</h3>
        <SettingLines keys={['fees.discount.d2kr']} hints />
      </div>
    </details>
  );
}

function History({ edits, busy, line, onUndo }: { edits: SchoolPriceEdit[]; busy: boolean; line: (e: SchoolPriceEdit) => string; onUndo: (id: number) => void }) {
  const w = useSchoolPricesText();
  if (!edits.length) return null;
  return (
    <details className="card sp-fold">
      <summary>{w.history}<ChevronDown size={16} aria-hidden /></summary>
      <ul className="sp-history">{edits.map((e) => (
        <li key={e.id} className={e.undoneBy ? 'sp-undone' : ''}>
          <span><span>{line(e)}</span><span className="muted small">{w.historyLine(e.by, new Date(e.at).toLocaleString())}{e.undoneBy && ` · ${w.undoneBy(e.undoneBy)}`}</span></span>
          {e.canUndo && <button className="btn btn-ghost btn-sm" disabled={busy} aria-label={`${w.undo}: ${line(e)}`} onClick={() => onUndo(e.id)}>{w.undo}</button>}
        </li>
      ))}</ul>
    </details>
  );
}

function EditPackage({ pack, table, name: shown, onClose, onSaved }: { pack: PricePackage; table: SchoolPriceTable; name: string; onClose: () => void; onSaved: (a: SchoolPriceAnswer) => void }) {
  const w = useSchoolPricesText();
  const items = useOrgSettings().data?.items;
  const again = Number(items?.find((s) => s.key === 'fees.kr.full_again')?.value ?? NaN);
  const toast = useToast();
  const [name, setName] = useState(shown);
  const [amount, setAmount] = useState(String(pack.amount));
  const n = Number(amount.replace(/[,\s]/g, ''));
  const other = (id: string) => table.packages.find((p) => p.id === id)!.amount;
  const typed = amount.trim() !== '' && Number.isInteger(n) && n >= 0;
  const inOrder = pack.id === 'free' || (pack.id === 'low' ? n > 0 && n < other('full') : n > other('low'));
  const on = table.schools.filter((s) => s.lines.some((l) => packageAt(table.packages, l) === pack.id)).length;
  const save = useMutation({
    scope: { id: 'school-price' },
    mutationFn: () => api.patch<SchoolPriceAnswer>(`/api/price-packages/${pack.id}`, {
      ...(name.trim() !== shown && { name: name.trim() }), ...(n !== pack.amount && { amount: n }) }),
    onSuccess: onSaved,
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const same = name.trim() === shown && n === pack.amount;
  return (
    <Modal title={w.changeOf(shown)} size="sm" onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>{w.cancel}</button>
      <button className="btn btn-primary" disabled={!typed || !inOrder || save.isPending} onClick={() => (same ? onClose() : save.mutate())}>{w.save}</button></>}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); if (typed && inOrder && !same && !save.isPending) save.mutate(); }}>
        <label className="form-row"><span className="form-label">{w.packName}</span><input value={name} maxLength={60} onChange={(e) => setName(e.target.value)} /></label>
        {pack.id === 'free' ? <p className="muted small">{w.freeFixed}</p> : (
          <label className="form-row"><span className="form-label">{w.packAmount}</span><input inputMode="numeric" value={amount} onChange={(e) => setAmount(e.target.value)} /></label>)}
        {typed && !inOrder && <p className="text-danger small" role="alert">{w.packOrder}</p>}
        {typed && inOrder && n !== pack.amount && (
          <div className="sp-effect stack-sm"><p>{w.packEffect(on, won(n))}</p>
            <p className="muted small">{w.packMissing(won(table.missing))}{pack.id === 'full' && !Number.isNaN(again) && ` ${w.packAgain(won(again))}`}</p></div>
        )}
        <button type="submit" hidden />
      </form>
    </Modal>
  );
}

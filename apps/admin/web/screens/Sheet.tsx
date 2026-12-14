// The spreadsheet screen: ready-made views and lists on the left, the sheet on the right.
// Full view shows everything important about each student in one row (like the teams' old Google Sheets);
// compact shows a few columns. Cells are edited in place; ticked rows get bulk actions; lists download as Excel.
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  X, ListFilter, Columns3, Rows3, Search, ChevronDown, ChevronRight, Save, RotateCcw, Undo2, FileSpreadsheet, Rows4, Rows2, Keyboard,
  Trash2, Users, Database, Lock, Bookmark, Check, ArrowLeft, Eye, Share2, BarChart3, PanelLeftClose, PanelLeftOpen, Maximize2, Minimize2, UserRound, Download, Archive,
} from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { usePortal, useUsers, stageInfo, useLocalState, useNarrow, type Me, type Row } from '../lib';
import { Popover, Modal, useToast, EmptyState, Skeleton, ErrorBox, Badge, Callout, Segmented } from '../components/ui';
import { presetIcon } from '../components/icons';
import {
  datasetsFor, datasetLabel, presetsFor, allView, colInfo, sortValue, matches, opsFor, needsValue, text, journeyColumns, visibleFields, visibleContactFields,
  serverColumns, useOptions, CONTACT_BASIC, BASIC, type Dataset, type Col, type Ctx, type Cond, type SheetConfig,
} from '../sheet';
import { pipelineOf, requiredAt, SYSTEM_FIELDS, type Portal } from '../../shared/portal';
import { FieldBrowser } from '../components/FieldBrowser';
import { fieldColor } from '../fields';
import { SheetGrid, useSheetWriter } from '../components/SheetGrid';
import { BulkBar, ExportDialog, copyRows } from '../components/SheetTools';
import { SheetSummary } from '../components/SheetSummary';
import { nice } from '../../shared/text';
import { TEAMS, type Team } from '../../shared/teams';
import { isManager, ownOnly } from '../../shared/perms';
import { PhaseTag } from '../components/Phase';
import { FieldLabel } from '../components/Field';
import { UNIVERSITY_TYPES, universityColumns, useUniversityOf } from '../university';

import type { WebPreset } from '../sheet';
interface SavedView { id: number; name: string; config: SheetConfig; shared: number; mine: boolean; canEdit: boolean; team: string; audience: string[]; fromTeam: string | null }
type Active = { kind: 'preset' | 'view' | 'all'; id: string };

const same = (a: SheetConfig, b: SheetConfig) => JSON.stringify(norm(a)) === JSON.stringify(norm(b));
const norm = (c: SheetConfig) => ({ dataset: c.dataset, filters: c.filters, columns: c.columns, wide: c.wide || null, widths: c.widths || null, sort: c.sort || null, groupBy: c.groupBy || null, closed: !!c.closed, pivot: c.pivot || null });

export function SheetScreen({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const toast = useToast();
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const datasets = useMemo(() => datasetsFor(team, me), [team, me]);
  const presets = useMemo(() => presetsFor(team, portal, datasets), [team, portal, datasets]);
  const views = useQuery({ queryKey: ['views', team.id], queryFn: () => api.get<SavedView[]>(`/api/views?team=${team.id}`) });
  const [view, setView] = useLocalState<'full' | 'compact' | 'summary'>('et_sheet_view', 'full');
  const full = view !== 'compact';
  // More room for the sheet: hide the list of views, or the whole menu
  // On narrow screens the list of views starts folded and folds again after a pick, so the rows come first
  const narrow = useNarrow();
  const [panelPref, setPanelPref] = useLocalState<boolean>('et_sheet_panel', true);
  const [narrowOpen, setNarrowOpen] = useState(false);
  const panelOpen = narrow ? narrowOpen : panelPref;
  const setPanelOpen = (v: boolean) => (narrow ? setNarrowOpen(v) : setPanelPref(v));
  const [focus, setFocus] = useLocalState<boolean>('et_sheet_focus', false);
  useEffect(() => {
    document.documentElement.classList.toggle('sheet-focus', focus);
    return () => document.documentElement.classList.remove('sheet-focus');
  }, [focus]);

  // ---------- which view is open
  const initial = (): { active: Active; cfg: SheetConfig } => {
    const stage = params.get('stage'); const assigned = params.get('assigned'); const uniParam = params.get('uni');
    if (stage || assigned || uniParam) {
      const info = stage ? stageInfo(portal, stage) : null;
      // A university only lives on the SPA pipelines, so without a stage open one of those
      const ds = datasets.find((d) => !d.readOnly && (info?.pipeline ? d.entityTypeId === info.pipeline.entityTypeId : !uniParam || UNIVERSITY_TYPES.includes(d.entityTypeId))) || datasets[0];
      const filters: Cond[] = [];
      if (stage) filters.push({ field: 'STAGE', op: 'is', value: [stage] });
      if (assigned) filters.push({ field: 'ASSIGNED', op: 'is', value: [assigned] });
      if (params.get('mine') === '1') filters.push({ field: 'ASSIGNED', op: 'is', value: ['me'] });
      return { active: { kind: 'all', id: ds.id }, cfg: { ...allView(ds), filters } };
    }
    const p = presets[0];
    if (p) return { active: { kind: 'preset', id: p.id }, cfg: p };
    return { active: { kind: 'all', id: datasets[0]?.id }, cfg: allView(datasets[0]) };
  };
  const [state, setState] = useState(initial);
  // The university picked on the flow screen; it narrows the rows until it's removed or another view is opened
  const [uni, setUni] = useState(() => params.get('uni') || '');
  useEffect(() => { setState(initial()); }, [team.id, presets.length]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (params.get('stage') || params.get('assigned') || params.get('uni')) {
      setState(initial()); setUni(params.get('uni') || '');
      params.delete('stage'); params.delete('assigned'); params.delete('mine'); params.delete('uni'); setParams(params, { replace: true });
    }
  }, [params.get('stage'), params.get('assigned'), params.get('uni')]); // eslint-disable-line react-hooks/exhaustive-deps

  const { active, cfg } = state;
  const setCfg = (c: Partial<SheetConfig>) => setState((s) => ({ ...s, cfg: { ...s.cfg, ...c } }));
  const base: SheetConfig | undefined = active.kind === 'preset' ? presets.find((p) => p.id === active.id)
    : active.kind === 'view' ? views.data?.find((v) => String(v.id) === active.id)?.config
      : datasets.find((d) => d.id === active.id) && allView(datasets.find((d) => d.id === active.id)!);
  const modified = !!base && !same(base, cfg);
  // A view shared by another team may point at a pipeline this team only reads
  const dataset = datasets.find((d) => d.id === cfg.dataset) || datasets.find((d) => d.id === `${cfg.dataset}:ro`);
  const viewName = active.kind === 'preset' ? presets.find((p) => p.id === active.id)?.name[lang]
    : active.kind === 'view' ? views.data?.find((v) => String(v.id) === active.id)?.name
      : dataset ? `${t.allRows}: ${datasetLabel(portal, dataset, t)}` : '';

  // ---------- which columns: the full view's or the compact one's; only fields this person may see
  const et = dataset?.entityTypeId ?? 2;
  const allowed = useMemo(() => {
    const ok = new Set<string>([...BASIC, 'NAME', 'COMMENTS', 'PARENT.STAGE', ...CONTACT_BASIC]);
    for (const [c] of visibleFields(portal, me, et)) ok.add(c);
    for (const [c] of visibleContactFields(portal, me)) ok.add(`CONTACT.${c}`);
    if (et !== 2) for (const [c] of visibleFields(portal, me, 2)) ok.add(`PARENT.${c}`);
    return ok;
  }, [portal, me, et]);
  const shownKeys = useMemo(() => {
    const keys = full ? (cfg.wide?.length ? cfg.wide : dataset ? journeyColumns(portal, dataset, me) : cfg.columns) : cfg.columns;
    return keys.filter((k) => allowed.has(k) && (k !== 'COMMENTS' || et === 2));
  }, [full, cfg.wide, cfg.columns, dataset, portal, me, allowed, et]);
  const setShown = (keys: string[]) => setCfg(full ? { wide: keys } : { columns: keys });

  // ---------- data
  const { columns: shownCols, parentColumns, contactColumns } = serverColumns(cfg, shownKeys);
  // The fields each stage needs, so the "next step" column knows whether a student is one click away
  const reqCodes = useMemo(() => {
    if (!portal || !dataset || dataset.readOnly) return [];
    const out = new Set<string>();
    for (const cat of dataset.categoryIds) for (const st of pipelineOf(portal, dataset.entityTypeId, cat)?.stages || []) for (const c of requiredAt(portal, dataset.entityTypeId, cat, st.id)) if (c.startsWith('UF_')) out.add(c);
    return [...out];
  }, [portal, dataset]);
  const uniCols = uni ? universityColumns(dataset?.entityTypeId) : [];
  const uniOn = uniCols.length > 0;
  const ufCols = [...new Set([...uniCols, ...shownCols, ...reqCodes])].slice(0, 80);
  const { universityOf, ready: uniReady } = useUniversityOf(portal);
  const query = qs({
    team: team.id, entityTypeId: dataset?.entityTypeId, categoryIds: dataset?.categoryIds.join(','), readonly: dataset?.readOnly ? 1 : undefined,
    active: cfg.closed ? '0' : undefined, columns: ufCols.join(','), parentColumns: parentColumns.join(','), contactColumns: contactColumns.join(','),
  });
  const queryKey = ['records', query];
  const data = useQuery({ queryKey, enabled: !!dataset, queryFn: () => api.get<{ rows: Row[]; truncated: boolean }>(`/api/records?${query}`), placeholderData: (prev) => prev });
  const writer = useSheetWriter(queryKey);

  const cols = useMemo(() => shownKeys.map((k) => colInfo(portal, et, k, t.cols)), [shownKeys, portal, et, t.cols]);
  const filterCols = useMemo(() => Object.fromEntries(cfg.filters.map((f) => [f.field, colInfo(portal, et, f.field, t.cols)])), [cfg.filters, portal, et, t.cols]);
  const groupCol = cfg.groupBy ? colInfo(portal, et, cfg.groupBy, t.cols) : undefined;
  const options = useOptions([...cols, ...Object.values(filterCols), ...(groupCol ? [groupCol] : [])]);
  const ctx: Ctx = { portal, users, options, meId: me.persona.bitrixUserId };

  const [search, setSearch] = useState('');
  const rows = useMemo(() => {
    let out = data.data?.rows || [];
    if (uniOn) out = out.filter((r) => universityOf(r)?.key === uni);
    out = out.filter((r) => cfg.filters.every((f) => matches(r, f, filterCols[f.field], ctx)));
    const needle = search.trim().toLowerCase();
    if (needle) out = out.filter((r) => [r.contact?.name, r.title, r.contact?.phone, r.contact?.email, ...cols.map((c) => text(r, c, ctx))].some((x) => String(x || '').toLowerCase().includes(needle)));
    if (cfg.sort) {
      const sc = colInfo(portal, et, cfg.sort.key, t.cols);
      out = [...out].sort((a, b) => { const x = sortValue(a, sc, ctx), y = sortValue(b, sc, ctx); return (x < y ? -1 : x > y ? 1 : 0) * cfg.sort!.dir; });
    }
    return out;
  }, [data.data, cfg, search, ctx.users, ctx.options, portal, cols, uniOn, uni, universityOf]); // eslint-disable-line react-hooks/exhaustive-deps
  const uniName = useMemo(() => {
    if (!uniOn) return '';
    for (const r of data.data?.rows || []) { const u = universityOf(r); if (u?.key === uni) return u.name; }
    return uni;
  }, [uniOn, uni, data.data, universityOf]);

  // ---------- ticked rows
  const [selected, setSelected] = useState<Set<string>>(new Set());
  useEffect(() => { setSelected(new Set()); }, [cfg.dataset, active.id]);
  const selectedRows = rows.filter((r) => selected.has(r.key));

  // ---------- saving views
  const [saving, setSaving] = useState(false);
  const saveExisting = useMutation({
    mutationFn: () => api.patch(`/api/views/${active.id}`, { config: cfg }),
    onSuccess: () => { toast(t.saved); qc.invalidateQueries({ queryKey: ['views', team.id] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const remove = async (v: SavedView) => {
    if (!window.confirm(t.deleteViewConfirm(v.name))) return;
    await api.del(`/api/views/${v.id}`);
    qc.invalidateQueries({ queryKey: ['views', team.id] });
    if (active.kind === 'view' && active.id === String(v.id)) setState(initial());
  };
  const ownView = active.kind === 'view' && views.data?.find((v) => String(v.id) === active.id)?.canEdit;
  // Bitrix24 gives the Export permission to supervisors and administrators, not to consultant roles
  const canExport = isManager(me.persona) || team.kind === 'queue';
  const [exporting, setExporting] = useState(false);
  const [filterFor, setFilterFor] = useState<Col | null>(null);
  const userFilters = cfg.filters.filter((f) => !isMineCond(f));

  if (!dataset) {
    return <div className="page"><EmptyState icon={<Lock size={22} />} title={t.notInYourTeam} action={<button className="btn" onClick={() => setState(initial())}>{t.back}</button>} /></div>;
  }

  return (
    <div className={`sheet-page ${panelOpen ? '' : 'panel-closed'}`}>
      {panelOpen ? (
        <ViewsPanel team={team} presets={presets} datasets={datasets} views={views.data || []} active={active} portal={portal}
          onPick={(a, c) => { setState({ active: a, cfg: c }); setUni(''); setSearch(''); if (narrow) setNarrowOpen(false); if ((c as WebPreset).view === 'summary') setView('summary'); else if (view === 'summary') setView('full'); }} onDelete={remove} />
      ) : (
        <button className="views-rail" onClick={() => setPanelOpen(true)} title={t.showViews} aria-label={t.showViews} aria-expanded={false}><PanelLeftOpen size={17} /><span>{t.views}</span>{narrow && <b className="views-rail-current">{viewName}</b>}</button>
      )}
      <section className="sheet-main">
        <header className="sheet-head">
          <div className="sheet-title">
            <h1>
              {panelOpen && <button className="icon-btn icon-btn-sm sheet-panel-btn" onClick={() => setPanelOpen(false)} title={t.hideViews} aria-label={t.hideViews}><PanelLeftClose size={17} /></button>}
              {viewName}
            </h1>
            <div className="sheet-sub">
              <Database size={14} /> {datasetLabel(portal, dataset, t)} · <b className="tnum">{data.isFetching && !data.data ? '…' : t.rows(rows.length)}</b>
              {dataset.readOnly && <Badge><Lock size={11} /> {t.readOnlyTag}</Badge>}
              {modified && <Badge tone="brand">{t.modified}</Badge>}
            </div>
          </div>
          <div className="sheet-head-actions">
            {modified && <button className="btn btn-ghost btn-sm" onClick={() => base && setCfg(base)}><RotateCcw size={14} /> {t.revert}</button>}
            {modified && ownView && <button className="btn btn-sm" onClick={() => saveExisting.mutate()}><Save size={14} /> {t.saveChanges}</button>}
            {(modified || active.kind === 'all') && <button className="btn btn-primary btn-sm" onClick={() => setSaving(true)}><Bookmark size={14} /> {active.kind === 'view' ? t.saveAsNew : t.saveView}</button>}
          </div>
        </header>

        <div className="toolbar" role="toolbar" aria-label={t.tableTools}>
          <div className="tb-row">
            {/* 1. Which rows: search, filters, whose */}
            <div className="tb-group tb-find">
              <div className="toolbar-search"><Search size={15} /><input value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t.searchInTable} aria-label={t.searchInTable} />{search && <button className="icon-btn icon-btn-xs" onClick={() => setSearch('')} aria-label={t.clear}><X size={13} /></button>}</div>
              <FilterAdd count={userFilters.length} portal={portal} me={me} dataset={dataset} rows={data.data?.rows || []} onAdd={(f) => setCfg({ filters: [...cfg.filters, f] })} />
              {ownOnly(me.persona, team) ? <span className="tb-toggle tb-toggle-locked" title={t.ownOnlyNote}><Lock size={13} /> {t.onlyMine}</span>
                : <MineToggle cfg={cfg} setCfg={setCfg} disabled={!me.persona.bitrixUserId} />}
              <button type="button" className={`tb-toggle ${cfg.closed ? 'on' : ''}`} aria-pressed={!!cfg.closed} onClick={() => setCfg({ closed: !cfg.closed })} title={t.includeClosedHint}>
                <Archive size={14} /> {t.includeClosed}{cfg.closed && <Check size={13} className="tb-toggle-check" />}
              </button>
            </div>
            {/* 2. How the table looks */}
            <div className="tb-group tb-view" role="group" aria-label={t.tableLayout}>
              <Segmented size="sm" value={view} onChange={setView} options={[
                { value: 'full', label: <><Rows4 size={14} /> <span className="tb-label">{t.fullView}</span></>, title: t.fullViewHint },
                { value: 'compact', label: <><Rows2 size={14} /> <span className="tb-label">{t.compactView}</span></>, title: t.compactViewHint },
                { value: 'summary', label: <><BarChart3 size={14} /> <span className="tb-label">{t.summaryView}</span></>, title: t.summaryViewHint },
              ]} />
              <span className="tb-sep" aria-hidden="true" />
              <ColumnsButton portal={portal} me={me} dataset={dataset} columns={shownKeys} onColumns={setShown} />
              <GroupButton portal={portal} me={me} dataset={dataset} cfg={cfg} setCfg={setCfg} />
            </div>
            {/* 3. Actions */}
            <div className="tb-group tb-actions">
              <button className="icon-btn icon-btn-sm" disabled={!writer.undoCount} onClick={() => writer.undo()} title={`${t.undo} (Ctrl+Z)`} aria-label={t.undo}><Undo2 size={16} /></button>
              <KeyboardHelp />
              <button className="icon-btn icon-btn-sm" onClick={() => setFocus(!focus)} title={focus ? t.focusOff : t.focusOn} aria-label={focus ? t.focusOff : t.focusOn} aria-pressed={focus}>{focus ? <Minimize2 size={16} /> : <Maximize2 size={16} />}</button>
              {canExport && <button className="btn btn-sm tb-download" onClick={() => setExporting(true)}><Download size={15} /> {t.download}</button>}
            </div>
          </div>

          {(userFilters.length > 0 || uniOn) && (
            <div className="tb-filters">
              <span className="tb-filters-label"><ListFilter size={13} /> {t.filteredBy}</span>
              {uniOn && (
                <span className="fchip">
                  <span className="fchip-main"><b>{t.university}</b> {uniName}</span>
                  <button className="fchip-x" onClick={() => setUni('')} aria-label={t.remove}><X size={13} /></button>
                </span>
              )}
              {cfg.filters.map((f, i) => isMineCond(f) ? null : (
                <FilterChip key={i} f={f} col={filterCols[f.field]} ctx={ctx} et={et} me={me} dataset={dataset} rows={data.data?.rows || []}
                  onChange={(nf) => setCfg({ filters: cfg.filters.map((x, j) => (j === i ? nf : x)) })}
                  onRemove={() => setCfg({ filters: cfg.filters.filter((_, j) => j !== i) })} />
              ))}
              <button className="link-btn tb-clear" onClick={() => { setCfg({ filters: cfg.filters.filter(isMineCond) }); setUni(''); }}>{t.clearFilters}</button>
            </div>
          )}
        </div>

        {selected.size > 0 && (
          <BulkBar rows={selectedRows} cols={cols} ctx={ctx} writer={writer} canExport={canExport} onClear={() => setSelected(new Set())}
            onExport={() => setExporting(true)}
            onCopy={async () => { try { await navigator.clipboard.writeText(copyRows(selectedRows, cols, ctx, t.cols.NAME)); toast(t.rowsCopied(selectedRows.length)); } catch { toast(t.copyFailed, 'error'); } }} />
        )}
        {data.data?.truncated && <Callout tone="warning">{t.tooMany}</Callout>}
        {data.isLoading || (uniOn && !uniReady) ? <Skeleton lines={10} height={40} /> : data.error ? <ErrorBox error={data.error} onRetry={() => data.refetch()} /> : view === 'summary' ? (
          <SheetSummary rows={rows} cols={cols} ctx={ctx} et={et} cfg={cfg} setCfg={setCfg} title={viewName || 'Eduline'} />
        ) : (
          <SheetGrid rows={rows} cols={cols} ctx={ctx} cfg={cfg} setCfg={setCfg} groupCol={groupCol} empty={cfg.filters.length ? t.noMatch : t.nothingHere}
            showNext={!dataset.readOnly} et={et} full={full} writer={writer} canCopy={canExport} selected={selected} setSelected={setSelected}
            onFilter={setFilterFor} onHide={(k) => setShown(shownKeys.filter((x) => x !== k))}
            onMove={(k, d) => { const arr = [...shownKeys]; const i = arr.indexOf(k); const [x] = arr.splice(i, 1); arr.splice(i + d, 0, x); setShown(arr); }} />
        )}
      </section>
      {filterFor && (
        <Modal title={t.filterThis} onClose={() => setFilterFor(null)} size="sm">
          <CondEditor col={filterFor} initial={cfg.filters.find((f) => f.field === filterFor.key) || { field: filterFor.key, op: opsFor(filterFor.type)[0] }} et={et} portal={portal} me={me} dataset={dataset} rows={data.data?.rows || []}
            onApply={(f) => { setCfg({ filters: [...cfg.filters.filter((x) => x.field !== f.field), f] }); setFilterFor(null); }} />
        </Modal>
      )}
      {exporting && <ExportDialog title={viewName || 'Eduline'} rows={rows} selected={selectedRows} cols={cols} ctx={ctx} groupCol={groupCol} onClose={() => setExporting(false)} />}
      {saving && <SaveViewModal me={me} team={team} cfg={cfg} defaultName={modified ? `${viewName} (2)` : ''} onClose={() => setSaving(false)}
        onSaved={(id, name) => { setSaving(false); toast(`${t.saved}: ${name}`); qc.invalidateQueries({ queryKey: ['views', team.id] }); setState({ active: { kind: 'view', id: String(id) }, cfg }); }} />}
    </div>
  );
}

// ---------------- views panel: ready-made views by phase (① Deals, ② SPA), one per stage underneath, then saved ones
function ViewsPanel({ team, presets, datasets, views, active, portal, onPick, onDelete }: {
  team: Team; presets: WebPreset[]; datasets: Dataset[]; views: SavedView[]; active: Active; portal?: Portal;
  onPick: (a: Active, c: SheetConfig) => void; onDelete: (v: SavedView) => void;
}) {
  const { t, lang } = useT();
  const mine = views.filter((v) => !v.shared);
  const shared = views.filter((v) => v.shared);
  const activeGroup = presets.find((p) => active.kind === 'preset' && p.id === active.id && p.kind === 'stage')?.group;
  const [openGroups, setOpenGroups] = useState<Set<string>>(() => new Set(activeGroup ? [activeGroup] : []));
  useEffect(() => { if (activeGroup) setOpenGroups((g) => new Set([...g, activeGroup])); }, [activeGroup]);
  const item = (key: string, isActive: boolean, icon: ReactNode, label: string, onClick: () => void, extra?: ReactNode) => (
    <li key={key} className={`view-item ${isActive ? 'active' : ''}`}>
      <button onClick={onClick}>{icon}<span>{label}</span></button>{extra}
    </li>
  );
  const presetItem = (p: WebPreset) => {
    const I = presetIcon(p.icon);
    const icon = p.kind === 'stage' || (p.color && p.icon === 'inbox') ? <span className="stage-dot view-dot" style={{ background: p.color }} /> : <I size={16} />;
    return item(p.id, active.kind === 'preset' && active.id === p.id, icon, p.name[lang], () => onPick({ kind: 'preset', id: p.id }, p));
  };
  const hand = (list: WebPreset[]) => {
    let last: string | undefined;
    return <ul>{list.flatMap((p, i) => {
      const head = p.group && p.group !== last ? <li key={`g${i}`} className="views-group">{p.group}</li> : null;
      last = p.group;
      return [head, presetItem(p)];
    })}</ul>;
  };
  const stageGroups = (list: WebPreset[]) => {
    const groups = [...new Set(list.map((p) => p.group || ''))];
    return (
      <div className="views-stages">
        <div className="views-sublabel">{t.eachStage}</div>
        {groups.map((g) => {
          const items = list.filter((p) => (p.group || '') === g);
          const open = openGroups.has(g) || groups.length === 1;
          return (
            <div key={g} className="views-fold">
              {groups.length > 1 && (
                <button className="views-fold-head" aria-expanded={open} onClick={() => setOpenGroups((s) => { const n = new Set(s); if (n.has(g)) n.delete(g); else n.add(g); return n; })}>
                  {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}<span>{g}</span><span className="views-fold-n">{items.length}</span>
                </button>
              )}
              {open && <ul>{items.map(presetItem)}</ul>}
            </div>
          );
        })}
      </div>
    );
  };
  const phases = (['deal', 'spa'] as const).filter((ph) => presets.some((p) => p.phase === ph && p.kind !== 'list'));
  const loose = presets.filter((p) => !p.phase && p.kind !== 'list');
  const lists = presets.filter((p) => p.kind === 'list');
  const teamName = (id: string) => TEAMS.find((x) => x.id === id)?.name[lang] || id;
  const own = datasets.filter((d) => !d.readOnly);
  const peek = datasets.filter((d) => d.readOnly);
  return (
    <nav className="views-panel" aria-label={t.views}>
      {loose.length > 0 && (<><div className="views-label">{t.presets}</div>{hand(loose)}</>)}
      {phases.map((ph) => (
        <section key={ph} className={`views-phase views-phase-${ph}`}>
          <div className="views-phase-head"><PhaseTag phase={ph} long /></div>
          {hand(presets.filter((p) => p.phase === ph && p.kind !== 'stage'))}
          {presets.some((p) => p.phase === ph && p.kind === 'stage') && stageGroups(presets.filter((p) => p.phase === ph && p.kind === 'stage'))}
        </section>
      ))}
      {lists.length > 0 && (
        <section className="views-lists">
          <div className="views-label"><FileSpreadsheet size={13} /> {t.lists}</div>
          {hand(lists)}
        </section>
      )}
      {mine.length > 0 && (
        <>
          <div className="views-label">{t.myViews}</div>
          <ul>{mine.map((v) => item(`v${v.id}`, active.kind === 'view' && active.id === String(v.id), <Bookmark size={16} />, v.name, () => onPick({ kind: 'view', id: String(v.id) }, v.config),
            v.canEdit && <button className="icon-btn icon-btn-xs view-del" onClick={() => onDelete(v)} title={t.deleteView} aria-label={t.deleteView}><Trash2 size={13} /></button>))}</ul>
        </>
      )}
      {shared.length > 0 && (
        <>
          <div className="views-label">{t.teamViews}</div>
          <ul>{shared.map((v) => item(`v${v.id}`, active.kind === 'view' && active.id === String(v.id), v.fromTeam ? <Share2 size={16} /> : <Users size={16} />, v.fromTeam ? `${v.name} · ${t.sharedFrom(teamName(v.fromTeam))}` : v.name, () => onPick({ kind: 'view', id: String(v.id) }, v.config),
            v.canEdit && <button className="icon-btn icon-btn-xs view-del" onClick={() => onDelete(v)} title={t.deleteView} aria-label={t.deleteView}><Trash2 size={13} /></button>))}</ul>
        </>
      )}
      <div className="views-label">{t.allRows}</div>
      <ul>{own.map((d) => item(`d${d.id}`, active.kind === 'all' && active.id === d.id, d.phase ? <span className={`phase-dot phase-${d.phase}`} /> : <Database size={16} />, datasetLabel(portal, d, t), () => onPick({ kind: 'all', id: d.id }, allView(d))))}</ul>
      {peek.length > 0 && (
        <>
          <div className="views-label">{t.otherTeams}</div>
          <ul>{peek.map((d) => item(`d${d.id}`, active.kind === 'all' && active.id === d.id, <Eye size={16} />, datasetLabel(portal, d, t), () => onPick({ kind: 'all', id: d.id }, allView(d))))}</ul>
        </>
      )}
      <p className="views-foot muted small">{team.name[lang]}</p>
    </nav>
  );
}

const isMineCond = (f: Cond) => f.field === 'ASSIGNED' && f.op === 'is' && (f.value as string[] | undefined)?.[0] === 'me';

function MineToggle({ cfg, setCfg, disabled }: { cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void; disabled: boolean }) {
  const { t } = useT();
  const on = cfg.filters.some(isMineCond);
  return (
    <button type="button" className={`tb-toggle ${on ? 'on' : ''}`} aria-pressed={on} disabled={disabled}
      onClick={() => setCfg({ filters: on ? cfg.filters.filter((f) => !isMineCond(f)) : [{ field: 'ASSIGNED', op: 'is', value: ['me'] }, ...cfg.filters] })}>
      <UserRound size={14} /> {t.onlyMine}{on && <Check size={13} className="tb-toggle-check" />}
    </button>
  );
}

function KeyboardHelp() {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} setOpen={setOpen} align="right" width={290}
      trigger={<button className="icon-btn icon-btn-sm" onClick={() => setOpen(!open)} title={t.keyboardTitle} aria-label={t.keyboardTitle} aria-expanded={open}><Keyboard size={16} /></button>}>
      <div className="kbd-pop">
        <b>{t.keyboardTitle}</b>
        <ul>{t.keyboardTips.map(([k, d]) => <li key={k}><kbd>{k}</kbd><span>{d}</span></li>)}</ul>
      </div>
    </Popover>
  );
}

// ---------------- filters
function FilterAdd({ me, portal, dataset, rows, onAdd, count }: { me: Me; portal?: Portal; dataset: Dataset; rows: Row[]; onAdd: (f: Cond) => void; count: number }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className={`btn btn-sm ${count ? 'btn-on' : ''}`} onClick={() => setOpen(true)} title={t.addFilter}><ListFilter size={15} /> {t.filter}{count > 0 && <span className="btn-n">{count}</span>}</button>
      {open && <FieldBrowser mode="filter" me={me} portal={portal} dataset={dataset} onClose={() => setOpen(false)}
        renderEditor={(col, done) => <CondEditor key={col.key} col={col} initial={{ field: col.key, op: opsFor(col.type)[0] }} et={dataset.entityTypeId} portal={portal} me={me} dataset={dataset} rows={rows} roomy
          onApply={(f) => { onAdd(f); done(); }} />} />}
    </>
  );
}

function ColumnsButton({ me, portal, dataset, columns, onColumns }: { me: Me; portal?: Portal; dataset: Dataset; columns: string[]; onColumns: (c: string[]) => void }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className="tb-btn" onClick={() => setOpen(true)} aria-label={`${t.columns}: ${columns.length}`} title={t.columns}><Columns3 size={15} /> <span className="tb-label">{t.columns}</span> <span className="btn-n">{columns.length}</span></button>
      {open && <FieldBrowser mode="columns" me={me} portal={portal} dataset={dataset} columns={columns} onColumns={onColumns} onClose={() => setOpen(false)} />}
    </>
  );
}

function GroupButton({ me, portal, dataset, cfg, setCfg }: { me: Me; portal?: Portal; dataset: Dataset; cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button className={`tb-btn ${cfg.groupBy ? 'on' : ''}`} onClick={() => setOpen(true)} title={t.groupBy} aria-label={cfg.groupBy ? `${t.groupBy}: ${colInfo(portal, dataset.entityTypeId, cfg.groupBy, t.cols).label}` : t.groupBy}><Rows3 size={15} /> <span className="tb-label">{cfg.groupBy ? colInfo(portal, dataset.entityTypeId, cfg.groupBy, t.cols).label : t.groupBy}</span></button>
      {open && <FieldBrowser mode="group" me={me} portal={portal} dataset={dataset} groupBy={cfg.groupBy} onGroup={(k) => setCfg({ groupBy: k })} onClose={() => setOpen(false)} />}
    </>
  );
}

function FilterChip({ f, col, ctx, et, me, dataset, rows, onChange, onRemove }: {
  f: Cond; col: Col; ctx: Ctx; et: number; me: Me; dataset: Dataset; rows: Row[]; onChange: (f: Cond) => void; onRemove: () => void;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const label = (v: string) => {
    if (v === 'me') return t.me;
    const fake = { ...rows[0], values: { [col.key]: v }, stageId: v, assignedById: Number(v), parent: { id: 0, title: '', stageId: v, values: { [col.key.slice(7)]: v } } } as Row;
    if (col.type === 'stage' && col.key === 'STAGE') return stageInfo(ctx.portal, v).name;
    if (col.type === 'pipeline') { const [pe, pc] = v.split(':').map(Number); return nice((ctx.portal && pipelineOf(ctx.portal, pe, pc)?.name) || v); }
    return text(fake, col, ctx) || v;
  };
  const vals = (Array.isArray(f.value) ? f.value : []) as string[];
  const summary = !needsValue(f.op) ? t.ops[f.op]
    : ['is', 'isNot'].includes(f.op) ? `${f.op === 'isNot' ? '≠ ' : ''}${vals.slice(0, 2).map(label).join(', ')}${vals.length > 2 ? ` +${vals.length - 2}` : ''}`
      : ['withinDays', 'olderThan', 'next'].includes(f.op) ? t.ops[f.op].replace('…', String(f.value))
        : `${t.ops[f.op]} ${f.value}`;
  return (
    <Popover open={open} setOpen={setOpen} width={340}
      trigger={
        <span className="fchip" style={{ '--fc': fieldColor(ctx.portal, et, f.field) } as React.CSSProperties}>
          <button className="fchip-main" onClick={() => setOpen(!open)}><b><FieldLabel et={et} code={f.field} label={col.label} /></b> {summary}</button>
          <button className="fchip-x" onClick={onRemove} aria-label={t.remove}><X size={13} /></button>
        </span>
      }>
      <CondEditor col={col} initial={f} et={et} portal={ctx.portal} me={me} dataset={dataset} rows={rows} onApply={(nf) => { onChange(nf); setOpen(false); }} />
    </Popover>
  );
}

function CondEditor({ col, initial, onApply, onBack, portal, dataset, rows, roomy }: {
  col: Col; initial: Cond; onApply: (f: Cond) => void; onBack?: () => void; et: number; portal?: Portal; me: Me; dataset: Dataset; rows: Row[]; roomy?: boolean;
}) {
  const { t } = useT();
  const users = useUsers().data;
  const [op, setOp] = useState<Cond['op']>(initial.op);
  const [value, setValue] = useState<unknown>(initial.value ?? (['is', 'isNot'].includes(initial.op) ? [] : ''));
  const [q, setQ] = useState('');
  const opts = useOptions([col])[col.def?.iblockId || 0];

  // Choices for list-like fields
  const choices: { id: string; label: string; color?: string | null; group?: string }[] = useMemo(() => {
    if (col.type === 'stage') {
      const et = col.parent ? 2 : dataset.entityTypeId;
      const cats = col.parent ? [...new Set(rows.map((r) => r.parent && stageInfo(portal, r.parent.stageId).pipeline?.categoryId).filter((x) => x !== undefined))] as number[] : dataset.categoryIds;
      return cats.flatMap((c) => { const p = portal && pipelineOf(portal, et, c); return (p?.stages || []).map((s) => ({ id: s.id, label: nice(s.name), color: s.color, group: nice(p!.name) })); });
    }
    if (col.type === 'pipeline') return dataset.categoryIds.map((c) => ({ id: `${dataset.entityTypeId}:${c}`, label: nice(portal && pipelineOf(portal, dataset.entityTypeId, c)?.name || String(c)) }));
    if (col.type === 'employee') {
      const ids = new Set(rows.map((r) => r.assignedById).filter(Boolean));
      return [{ id: 'me', label: t.me }, ...(users || []).filter((u) => ids.has(u.id)).map((u) => ({ id: String(u.id), label: u.name }))];
    }
    if (col.type === 'enumeration') return (col.def?.items || []).map((i) => ({ id: i.id, label: i.value }));
    if (col.type === 'iblock_element') return [...(opts || new Map()).entries()].map(([id, label]) => ({ id, label }));
    return [];
  }, [col, dataset, portal, rows, users, opts, t.me]);

  const list = Array.isArray(value) ? (value as string[]) : [];
  const toggle = (id: string) => setValue(list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);
  const shown = choices.filter((c) => c.label.toLowerCase().includes(q.toLowerCase()));
  const ops = opsFor(col.type);
  const ready = !needsValue(op) || (Array.isArray(value) ? value.length > 0 : value !== '' && value !== undefined);
  let lastGroup = '';

  return (
    <div className={`cond ${roomy ? 'cond-roomy' : ''}`}>
      <div className="cond-head" style={{ '--fc': fieldColor(portal, dataset.entityTypeId, col.key) } as React.CSSProperties}>
        {onBack && <button className="icon-btn icon-btn-xs" onClick={onBack} aria-label={t.back}><ArrowLeft size={15} /></button>}
        <b><FieldLabel et={dataset.entityTypeId} code={col.key} label={col.label} /></b>
      </div>
      {ops.length > 1 && (
        <div className="cond-ops">
          {ops.map((o) => <button key={o} className={`chip ${op === o ? 'chip-on' : ''}`} onClick={() => { setOp(o); if (['is', 'isNot'].includes(o) && !Array.isArray(value)) setValue([]); if (!['is', 'isNot'].includes(o) && Array.isArray(value)) setValue(''); }}>{t.ops[o]}</button>)}
        </div>
      )}
      {needsValue(op) && (['is', 'isNot'].includes(op) ? (
        <>
          {choices.length > 8 && <div className="picker-search"><Search size={14} /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.search} /></div>}
          <div className="cond-choices">
            {shown.map((c) => {
              const head = c.group && c.group !== lastGroup ? (lastGroup = c.group) : null;
              return (
                <div key={c.id}>
                  {head && <div className="menu-label">{head}</div>}
                  <label className="cond-choice">
                    <input type="checkbox" checked={list.includes(c.id)} onChange={() => toggle(c.id)} />
                    {c.color !== undefined && <span className="stage-dot" style={{ background: c.color || undefined }} />}
                    <span>{c.label}</span>
                  </label>
                </div>
              );
            })}
          </div>
        </>
      ) : (
        <input autoFocus className="cond-input" type={['before', 'after', 'on'].includes(op) ? 'date' : ['gte', 'lte', 'withinDays', 'olderThan', 'next'].includes(op) ? 'number' : 'text'}
          value={String(value ?? '')} onChange={(e) => setValue(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && ready) onApply({ field: col.key, op, value }); }} />
      ))}
      <div className="cond-foot">
        <button className="btn btn-primary btn-sm" disabled={!ready} onClick={() => onApply({ field: col.key, op, ...(needsValue(op) ? { value } : {}) })}><Check size={14} /> {t.apply}</button>
      </div>
    </div>
  );
}

// ---------------- save view
function SaveViewModal({ me, team, cfg, defaultName, onClose, onSaved }: { me: Me; team: Team; cfg: SheetConfig; defaultName: string; onClose: () => void; onSaved: (id: number, name: string) => void }) {
  const { t } = useT();
  const toast = useToast();
  const [name, setName] = useState(defaultName);
  const { lang } = useT();
  const [shared, setShared] = useState(false);
  const [audience, setAudience] = useState<string[]>([]);
  const save = useMutation({
    mutationFn: () => api.post<{ id: number }>('/api/views', { team: team.id, name, config: cfg, shared, audience }),
    onSuccess: (r) => onSaved(r.id, name),
    onError: (e) => toast((e as Error).message, 'error'),
  });
  return (
    <Modal title={t.saveView} onClose={onClose} size="sm"
      footer={<><button className="btn" onClick={onClose}>{t.cancel}</button><button className="btn btn-primary" disabled={!name.trim() || save.isPending} onClick={() => save.mutate()}>{t.save}</button></>}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{t.viewName}</span><input autoFocus value={name} onChange={(e) => setName(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && name.trim()) save.mutate(); }} /></label>
        {isManager(me.persona) && <label className="switch"><input type="checkbox" checked={shared} onChange={(e) => setShared(e.target.checked)} /><span />{t.shareWithTeam}</label>}
        {isManager(me.persona) && shared && (
          <div className="form-row">
            <span className="form-label">{t.shareWithTeams}</span>
            <div className="choice choice-wrap">
              {TEAMS.filter((x) => x.id !== team.id).map((x) => (
                <button key={x.id} type="button" className={`choice-btn ${audience.includes(x.id) ? 'on' : ''}`}
                  onClick={() => setAudience(audience.includes(x.id) ? audience.filter((a) => a !== x.id) : [...audience, x.id])}>{x.name[lang]}</button>
              ))}
            </div>
            <span className="muted small">{t.audienceHint}</span>
          </div>
        )}
      </div>
    </Modal>
  );
}

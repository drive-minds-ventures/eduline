// The spreadsheet screen: ready-made views and lists on the left, the sheet on the right.
// Full view shows everything important about each student in one row (like the teams' old Google Sheets);
// compact shows a few columns. The consultant teams also get tabs under the table (shared/sheetTabs.ts), like the pages of
// the spreadsheet they came from; the first one is what the screen opens with, and the list of views starts folded.
// Cells are edited in place; ticked rows get bulk actions; lists download as Excel.
import { useExport } from '../exports';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  X, ListFilter, Columns3, Rows3, Search, ChevronDown, ChevronRight, Save, RotateCcw, Undo2, FileSpreadsheet, Rows4, Rows2, Keyboard,
  Trash2, Users, Database, Lock, Bookmark, Check, ArrowLeft, Eye, Share2, BarChart3, PanelLeftClose, PanelLeftOpen, Maximize2, Minimize2, UserRound, Download, Archive, ChevronsDownUp, ChevronsUpDown, Scale, Banknote,
} from 'lucide-react';
import { api, qs } from '../api';
import { useT } from '../i18n';
import { usePortal, useUsers, stageInfo, useLocalState, useNarrow, type Me, type Row } from '../lib';
import { useMode, Popover, Modal, useToast, EmptyState, Skeleton, ErrorBox, Badge, Callout, Segmented, ListNote, type ListState } from '../components/ui';
import { presetIcon } from '../components/icons';
import {
  datasetsFor, datasetLabel, presetsFor, tabsFor, monthOf, raw, allView, colInfo, sortValue, matches, opsFor, needsValue, text, journeyColumns, visibleFields, visibleContactFields,
  serverColumns, teamColumns, useOptions, pickList, pickOp, groupable, groupOf, groupOn, isDateCol, type PickItem, CONTACT_BASIC, BASIC, type Dataset, type Col, type Ctx, type Cond, type SheetConfig,
} from '../sheet';
import { pipelineOf, requiredAt, SYSTEM_FIELDS, type Portal } from '../../shared/portal';
import { FieldBrowser } from '../components/FieldBrowser';
import { fieldColor } from '../fields';
import { SheetGrid, useSheetWriter } from '../components/SheetGrid';
import { BulkBar, ExportDialog, copyRows } from '../components/SheetTools';
import { SheetTabs, TabPick } from '../components/SheetTabs';
import type { SheetTab } from '../../shared/sheetTabs';
import { SheetSummary } from '../components/SheetSummary';
import { nice, phoneMatches } from '../../shared/text';
import { TEAMS, type Team } from '../../shared/teams';
import { editsAll, isManager, ownOnly } from '../../shared/perms';
import { PhaseTag } from '../components/Phase';
import { FieldLabel } from '../components/Field';
import { useLines, withLines } from '../sheetLines';
import { PriceListDialog } from '../components/SheetPrices';
import { CompareDialog } from '../components/SheetCompare';
import { UNIVERSITY_TYPES, universityColumns, universityOptions, useUniversityOf } from '../university';
import {
  QUICK, STAGES, UNIVERSITY, quickCond, setQuick, closedAfter, countConds, isColumnSet, isMine, isOn, isToggle, revertTo, rowConds, sameConfig, settleView, startOf, toggle,
  viewChanged, withMine, withTags, type Active,
} from '../sheetPanel';
import { ColumnFilter } from '../components/ColumnMenu';
import { QuickFilters, quickLabel, quickSummary } from '../components/SheetQuick';
import { DUES, INTAKE, OUTSTANDING, PROGRAM_FIELD, dueRule, intakeOk, intakeOptions, owes, quickColumns, INTAKE_FIELDS, type DueRule } from '../quickFields';
import { studentKey } from '../components/WorkList';

import type { WebPreset } from '../sheet';
interface SavedView { id: number; name: string; config: SheetConfig; shared: number; mine: boolean; canEdit: boolean; team: string; audience: string[]; fromTeam: string | null }
/** Filters matched across several fields here, not by one field's value. */
const SYNTHETIC = new Set([UNIVERSITY, INTAKE, OUTSTANDING]);

export function SheetScreen({ me, team }: { me: Me; team: Team }) {
  const { t, lang } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const toast = useToast();
  const qc = useQueryClient();
  const [params, setParams] = useSearchParams();
  const datasets = useMemo(() => datasetsFor(team, me), [team, me]);
  const tabs = useMemo(() => tabsFor(team, datasets), [team, datasets]);
  const presets = useMemo(() => presetsFor(team, portal, datasets), [team, portal, datasets]);
  const findPreset = (id: string): WebPreset | undefined => tabs.find((p) => p.id === id) || presets.find((p) => p.id === id);
  const views = useQuery({ queryKey: ['views', team.id], queryFn: () => api.get<SavedView[]>(`/api/views?team=${team.id}`) });
  const [viewPref, setView] = useLocalState<'full' | 'compact' | 'summary'>('et_sheet_view', 'full');
  const { mode } = useMode();
  // More room for the sheet: hide the list of views, or the whole menu
  // On narrow screens the list of views starts folded and folds again after a pick, so the rows come first
  const narrow = useNarrow();
  // The tabs already answer "which list", so for teams that have them the panel starts folded
  const [panelPref, setPanelPref] = useLocalState<boolean>(tabs.length ? 'et_sheet_panel_tabs' : 'et_sheet_panel', !tabs.length);
  const [narrowOpen, setNarrowOpen] = useState(false);
  const panelOpen = narrow ? narrowOpen : panelPref;
  const setPanelOpen = (v: boolean) => (narrow ? setNarrowOpen(v) : setPanelPref(v));
  const [focus, setFocus] = useLocalState<boolean>('et_sheet_focus', false);
  useEffect(() => {
    document.documentElement.classList.toggle('sheet-focus', focus);
    return () => document.documentElement.classList.remove('sheet-focus');
  }, [focus]);

  // ---------- which view is open
  const wantedView = useRef(params.get('view')); // ?view= opens a tab or a ready view, from the search
  const initial = (): { active: Active; cfg: SheetConfig } => {
    const stage = params.get('stage'); const assigned = params.get('assigned'); const uniParam = params.get('uni');
    if (stage || assigned || uniParam) {
      const info = stage ? stageInfo(portal, stage) : null;
      // A university only lives on the SPA pipelines, so without a stage open one of those
      const ds = datasets.find((d) => !d.readOnly && (info?.pipeline ? d.entityTypeId === info.pipeline.entityTypeId : !uniParam || UNIVERSITY_TYPES.includes(d.entityTypeId))) || datasets[0];
      const filters: Cond[] = [];
      if (stage) filters.push({ field: 'STAGE', op: 'is', value: [stage], from: STAGES });
      if (uniParam && UNIVERSITY_TYPES.includes(ds.entityTypeId)) filters.push({ field: UNIVERSITY, op: 'is', value: [uniParam], from: QUICK });
      if (assigned) filters.push({ field: 'ASSIGNED', op: 'is', value: [assigned] });
      if (params.get('mine') === '1') filters.push({ field: 'ASSIGNED', op: 'is', value: ['me'] });
      return { active: { kind: 'all', id: ds.id }, cfg: { ...allView(ds), filters } };
    }
    const p: WebPreset | undefined = findPreset(wantedView.current || '') || tabs[0] || presets[0];
    if (p) return { active: { kind: 'preset', id: p.id }, cfg: withTags(p) };
    return { active: { kind: 'all', id: datasets[0]?.id }, cfg: allView(datasets[0]) };
  };
  const [state, setState] = useState(initial);
  useEffect(() => { setState(initial()); }, [team.id, presets.length]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    if (params.get('stage') || params.get('assigned') || params.get('uni')) {
      setState(initial());
      params.delete('stage'); params.delete('assigned'); params.delete('mine'); params.delete('uni'); setParams(params, { replace: true });
    }
  }, [params.get('stage'), params.get('assigned'), params.get('uni')]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const view = params.get('view');
    if (!view) return;
    wantedView.current = view;
    setState(initial());
    const next = new URLSearchParams(params); next.delete('view');
    setParams(next, { replace: true });
  }, [params.get('view')]); // eslint-disable-line react-hooks/exhaustive-deps

  const { active, cfg } = state;
  const setCfg = (c: Partial<SheetConfig>) => setState((s) => ({ ...s, cfg: { ...s.cfg, ...c } }));
  const base: SheetConfig | undefined = active.kind === 'preset' ? findPreset(active.id)
    : active.kind === 'view' ? views.data?.find((v) => String(v.id) === active.id)?.config
      : datasets.find((d) => d.id === active.id) && allView(datasets.find((d) => d.id === active.id)!);
  // Consultants only ever see their own students, so "only mine" is fixed for them
  const lockedMine = ownOnly(me.persona, team);
  const tab: SheetTab | undefined = active.kind === 'preset' ? tabs.find((p) => p.id === active.id) : undefined;
  // In simple mode a tab is just the sheet: layouts, column sets and grouping wait in the advanced mode
  const plain = !!tab && mode === 'simple';
  const view = plain ? 'full' : viewPref;
  const full = view !== 'compact';
  const combined = active.kind !== 'view' ? presets.filter((p) => isToggle(p) && isOn(cfg, p)) : [];
  // "Modified" means the open view was changed from the toolbar. The panel's quick filters don't count (a saved view
  // keeps them, so there they do), nor does "only mine" where it's fixed or on a table's rows as a whole; items switched
  // on together are a new combination rather than a changed view. "Save view" is offered for all of these.
  const ignore = { quick: active.kind !== 'view', mine: lockedMine || active.kind === 'all' || !!tab };
  const modified = !!base && (active.kind === 'view' || combined.length <= 1) && viewChanged(base, cfg, ignore);
  const canSave = modified || active.kind === 'all' || (active.kind !== 'view' && !!base && !sameConfig(base, cfg));
  // A view shared by another team may point at a pipeline this team only reads
  const dataset = datasets.find((d) => d.id === cfg.dataset) || datasets.find((d) => d.id === `${cfg.dataset}:ro`);
  const viewName = combined.length > 0 && !(combined.length === 1 && active.kind === 'preset' && active.id === combined[0].id) ? combined.map((p) => p.name[lang]).join(' + ')
    : active.kind === 'preset' ? findPreset(active.id)?.name[lang]
    : active.kind === 'view' ? views.data?.find((v) => String(v.id) === active.id)?.name
      : dataset ? `${t.allRows}: ${datasetLabel(portal, dataset, t)}` : '';

  // ---------- which columns: the full view's or the compact one's; only fields this person may see
  const et = dataset?.entityTypeId ?? 2;
  const allowed = useMemo(() => {
    const ok = new Set<string>([...BASIC, 'NAME', 'COMMENTS', 'PARENT.STAGE', ...CONTACT_BASIC, ...(dataset ? teamColumns(dataset) : [])]);
    for (const [c] of visibleFields(portal, me, et)) ok.add(c);
    for (const [c] of visibleContactFields(portal, me)) ok.add(`CONTACT.${c}`);
    if (et !== 2) for (const [c] of visibleFields(portal, me, 2)) ok.add(`PARENT.${c}`);
    return ok;
  }, [portal, me, et, dataset]);
  const shownKeys = useMemo(() => {
    const keys = full ? (cfg.wide?.length ? cfg.wide : dataset ? journeyColumns(portal, dataset, me) : cfg.columns) : cfg.columns;
    return keys.filter((k) => allowed.has(k) && (k !== 'COMMENTS' || et === 2));
  }, [full, cfg.wide, cfg.columns, dataset, portal, me, allowed, et]);
  // A tab's extra columns stay folded until their heading is opened
  const [openBands, setOpenBands] = useState<Set<string>>(new Set());
  useEffect(() => { setOpenBands(new Set()); }, [tab?.id]);
  const foldedKeys = useMemo(() => new Set(full && tab ? tab.bands.filter((b) => !openBands.has(b.id)).flatMap((b) => b.more || []) : []), [full, tab, openBands]);
  const setShown = (keys: string[]) => setCfg(full ? { wide: keys } : { columns: keys });

  // ---------- data
  const { columns: shownCols, parentColumns, contactColumns, own } = serverColumns(cfg, shownKeys);
  // The fields each stage needs, so the "next step" column knows whether a student is one click away
  const reqCodes = useMemo(() => {
    if (!portal || !dataset || dataset.readOnly) return [];
    const out = new Set<string>();
    for (const cat of dataset.categoryIds) for (const st of pipelineOf(portal, dataset.entityTypeId, cat)?.stages || []) for (const c of requiredAt(portal, dataset.entityTypeId, cat, st.id)) if (c.startsWith('UF_')) out.add(c);
    return [...out];
  }, [portal, dataset]);
  // On the SPA tables the school fields always come along, for the university filter and its list
  const uniCols = universityColumns(dataset?.entityTypeId);
  const uniOn = cfg.filters.some((f) => f.field === UNIVERSITY) && uniCols.length > 0;
  // The fields the panel's items filter on, so their counts are right
  const panelCols = useMemo(() => [...new Set(presets.filter((p) => p.dataset === cfg.dataset).flatMap((p) => p.filters.map((f) => f.field)).filter((k) => k.startsWith('UF_')))], [presets, cfg.dataset]);
  // The fields the intake, degree and payment quick filters read, where this person may see them
  const quickCols = useMemo(() => quickColumns(dataset?.entityTypeId).filter((k) => allowed.has(k)), [dataset?.entityTypeId, allowed]);
  // Capped for the server; the next-step fields come before the panel's, so a wide table keeps its next-step column right
  const ufCols = [...new Set([...uniCols, ...quickCols, ...shownCols, ...reqCodes, ...panelCols])].slice(0, 80);
  const { universityOf, ready: uniReady } = useUniversityOf(portal);
  const queryOf = (closed: boolean) => qs({
    team: team.id, entityTypeId: dataset?.entityTypeId, categoryIds: dataset?.categoryIds.join(','), readonly: dataset?.readOnly ? 1 : undefined,
    active: closed ? '0' : undefined, columns: ufCols.join(','), parentColumns: parentColumns.join(','), contactColumns: contactColumns.join(','), own: own ? 1 : undefined,
  });
  const query = queryOf(!!cfg.closed);
  const queryKey = ['records', query];
  // While closed deals load, the panel's copy of that table (if it has one) stands in for the last table
  const data = useQuery({ queryKey, enabled: !!dataset, queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${query}`),
    placeholderData: (prev) => (cfg.closed ? qc.getQueryData<{ rows: Row[] } & ListState>([COUNT_KEY, query]) : undefined) ?? prev });
  // The Seoul team's rows with what the sheet works out for them, one per school on the tab that asks for it
  const lines = useLines(portal, et === 2 && !!dataset?.categoryIds.includes(9));
  const allRows = useMemo(() => { const list = data.data?.rows || []; return lines ? withLines(list, lines, !!tab?.perSchool) : list; }, [data.data, lines, tab?.perSchool]);
  const writer = useSheetWriter(queryKey);
  // For the counts of items that bring closed deals in ("Contact again"), the same table with those deals, while the panel shows
  // Loaded after the table itself, kept for 5 minutes and not reloaded when the window gets focus again: these only
  // feed the panel's numbers, and each one is a full read of the pipelines from Bitrix24. They sit under their own key, so
  // the reload after every save (which reloads all 'records') leaves them alone; see the effect below for their refresh.
  const closedCounted = panelOpen && !cfg.closed && !!dataset && presets.some((p) => p.dataset === cfg.dataset && p.closed && isToggle(p));
  const closedQuery = queryOf(true);
  const withClosed = useQuery({ queryKey: [COUNT_KEY, closedQuery], enabled: closedCounted && !!data.data, ...COUNT_QUERY,
    // Just back from the table with closed deals on: that table is the same read
    initialData: () => qc.getQueryData<{ rows: Row[] } & ListState>(['records', closedQuery]),
    initialDataUpdatedAt: () => qc.getQueryState(['records', closedQuery])?.dataUpdatedAt,
    queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${closedQuery}`) });

  const cols = useMemo(() => shownKeys.map((k) => {
    const c = colInfo(portal, et, k, t.cols);
    const short = tab?.labels[k]?.[lang];
    return short ? { ...c, label: short, fullLabel: c.label } : c;
  }), [shownKeys, portal, et, t.cols, tab, lang]);
  const gridCols = useMemo(() => (foldedKeys.size ? cols.filter((c) => !foldedKeys.has(c.key)) : cols), [cols, foldedKeys]);
  const bandOf = useMemo(() => {
    if (!tab || !full) return undefined;
    const m = new Map(tab.bands.flatMap((b) => [...b.keys, ...(b.more || [])].map((k) => [k, b] as const)));
    return (key: string) => {
      const b = m.get(key);
      if (!b) return undefined;
      const more = (b.more || []).filter((k) => shownKeys.includes(k)).length;
      return { id: b.id, name: b.name[lang], color: b.color, more, open: openBands.has(b.id) };
    };
  }, [tab, full, lang, openBands, shownKeys]);
  const toggleBand = (id: string) => setOpenBands((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const filterCols = useMemo(() => Object.fromEntries(cfg.filters.filter((f) => !SYNTHETIC.has(f.field)).map((f) => [f.field, colInfo(portal, et, f.field, t.cols)])), [cfg.filters, portal, et, t.cols]);
  // Named as its header is on this tab
  const groupCol = cfg.groupBy ? named(cols).find((c) => c.key === cfg.groupBy) || colInfo(portal, et, cfg.groupBy, t.cols) : undefined;
  const quickColInfo = useMemo(() => quickCols.map((k) => colInfo(portal, et, k, t.cols)), [quickCols, portal, et, t.cols]);
  const options = useOptions([...cols, ...Object.values(filterCols), ...(groupCol ? [groupCol] : []), ...quickColInfo]);
  const ctx: Ctx = { portal, users, options, meId: me.persona.bitrixUserId, universityOf, manager: isManager(me.persona) };

  const [search, setSearch] = useState('');
  // A university filter is matched by name across the school slots; every other filter by its field
  // The payment rules this portal supports, for the "not paid yet" quick filter
  const dueRules = useMemo(() => Object.fromEntries(DUES.map((d) => [d.id, dueRule(portal, d)]).filter((x): x is [string, DueRule] => !!x[1])), [portal]);
  const condOk = (r: Row, f: Cond) => (f.field === UNIVERSITY ? !universityColumns(r.entityTypeId).length || ((f.value as string[]) || []).includes(universityOf(r)?.key ?? '')
    : f.field === INTAKE ? ((f.value as string[]) || []).some((k) => intakeOk(r, String(k)))
    : f.field === OUTSTANDING ? ((f.value as string[]) || []).some((id) => !!dueRules[String(id)] && owes(r, dueRules[String(id)]))
    : matches(r, f, (r.entityTypeId === et && filterCols[f.field]) || colInfo(portal, r.entityTypeId, f.field, t.cols), ctx));
  const searched = (list: Row[]) => {
    const needle = search.trim().toLowerCase();
    return needle ? list.filter((r) => phoneMatches(r.contact?.phone, needle) || [r.contact?.name, r.title, r.contact?.phone, r.contact?.email, r.contractDocNo, ...cols.map((c) => text(r, c, ctx))].some((x) => String(x || '').toLowerCase().includes(needle))) : list;
  };
  const rows = useMemo(() => {
    let out = allRows;
    const conds = rowConds(cfg.filters);
    out = out.filter((r) => conds.every((f) => condOk(r, f)));
    out = searched(out);
    if (cfg.sort) {
      const sc = colInfo(portal, et, cfg.sort.key, t.cols);
      out = [...out].sort((a, b) => { const x = sortValue(a, sc, ctx), y = sortValue(b, sc, ctx); return (x < y ? -1 : x > y ? 1 : 0) * cfg.sort!.dir; });
    }
    return out;
  }, [allRows, cfg, search, ctx.users, ctx.options, portal, cols, universityOf]); // eslint-disable-line react-hooks/exhaustive-deps
  // Each quick choice counts what the list would hold with it picked (rows, given every other filter that's on, the
  // search box aside), like the numbers beside the panel's items. The choices themselves come from the whole table, so
  // none drops out of its list.
  const facetRows = (field: string) => {
    const conds = rowConds(cfg.filters.filter((f) => !(f.from === QUICK && f.field === field)));
    return allRows.filter((r) => conds.every((f) => condOk(r, f)));
  };
  // ---------- filtering from a column's header: the values its rows have, given every other filter and the search
  const filterOf = (key: string) => cfg.filters.find((f) => f.field === key && ownCol(f));
  const picksFor = (col: Col, picked: string[]) => {
    const conds = rowConds(cfg.filters.filter((f) => !(f.field === col.key && ownCol(f))));
    return pickList(searched(allRows.filter((r) => conds.every((f) => condOk(r, f)))), col, ctx, picked);
  };
  /** Sets the column's own filter (one added by hand or a quick filter). A panel item's filter on the same field stays,
   *  so the item stays on; so does the "only mine" of a consultant who only ever sees their own students. */
  const setHead = (col: Col, c: Cond | null) => setState((s) => {
    const keep = s.cfg.filters.filter((x) => x.field !== col.key || !ownCol(x) || (lockedMine && isMine(x)));
    // The tab's month and consultant choices are these same filters
    const quick = !!tab && !!c && (col.key === 'ASSIGNED' ? c.op === 'is' : col.key === tab.month && c.op === 'month');
    const next = { ...s.cfg, filters: c ? [...keep, quick ? { ...c, from: QUICK } : c] : keep };
    return { ...s, cfg: { ...next, closed: closedAfter(s.cfg, next, presets) } };
  });
  // ---------- groups: which are folded, and folding all of them from the toolbar
  const [closedGroups, setClosedGroups] = useState<Set<string>>(new Set());
  useEffect(() => { setClosedGroups(new Set()); }, [cfg.dataset, cfg.groupBy, cfg.groupMonth]);

  // The universities in this table, for the quick filter and the chip's name
  const allUnis = useMemo(() => (uniCols.length ? universityOptions(allRows, universityOf, studentKey) : []), [allRows, universityOf, uniCols.length]);
  const unis = useMemo(() => {
    if (!allUnis.length) return allUnis;
    const n = new Map(universityOptions(facetRows(UNIVERSITY), universityOf, (r) => r.key).map((u) => [u.key, u.n]));
    return allUnis.map((u) => ({ ...u, n: n.get(u.key) || 0 })).sort((a, b) => b.n - a.n || a.name.localeCompare(b.name));
  }, [allUnis, data.data, cfg.filters, universityOf, filterCols, ctx.users, ctx.options, portal, dueRules]); // eslint-disable-line react-hooks/exhaustive-deps
  const uniName = (key: string) => allUnis.find((u) => u.key === key)?.name || key;
  // Whose students a manager can narrow to: the people who own rows in this table
  const people = useMemo(() => {
    if (ownOnly(me.persona, team)) return [];
    const ids = [...new Set(allRows.map((r) => r.assignedById).filter((x): x is number => !!x))];
    return ids.map((id) => ({ id: String(id), name: users?.find((u) => u.id === id)?.name || `#${id}` })).sort((a, b) => a.name.localeCompare(b.name));
  }, [allRows, users, me.persona, team]);
  const personName = (id: string) => people.find((p) => p.id === id)?.name || users?.find((u) => String(u.id) === id)?.name || `#${id}`;
  // The tab's two choices: one month, and for managers one consultant (the spreadsheet had a page for each)
  const monthCol = tab?.month;
  // One month reads as that month; several are ticked in the column's header
  const monthPicks = (monthCol && quickCond(cfg, monthCol)?.op === 'month' ? [quickCond(cfg, monthCol)!.value].flat() : []).map(String);
  const monthPick = monthPicks.length === 1 ? monthPicks[0] : '';
  const months = useMemo(() => {
    if (!monthCol) return [];
    const n = new Map<string, number>();
    for (const r of facetRows(monthCol)) { const m = monthOf(raw(r, monthCol)); if (m) n.set(m, (n.get(m) || 0) + 1); }
    if (monthPick && !n.has(monthPick)) n.set(monthPick, 0);
    return [...n.entries()].sort((a, b) => b[0].localeCompare(a[0])).map(([key, k]) => ({ key, name: key.replace('-', '.'), n: k }));
  }, [allRows, cfg.filters, monthCol, monthPick, filterCols, portal, ctx.users, ctx.options, universityOf, dueRules]); // eslint-disable-line react-hooks/exhaustive-deps
  const personPicks = (quickCond(cfg, 'ASSIGNED')?.value as string[] | undefined) || [];
  const personPick = personPicks.length === 1 ? personPicks[0] : '';
  // Intake, degree and payments: the choices this table has, named from the lists
  const nameIn = (code: string | undefined, id: string) => {
    if (!code || !id) return '';
    const col = quickColInfo.find((c) => c.key === code) || colInfo(portal, et, code, t.cols);
    return text({ values: { [code]: id } } as unknown as Row, col, ctx) || id;
  };
  const intakeName = (key: string) => {
    const f = INTAKE_FIELDS[et];
    const [y, s = ''] = key.split('|');
    const yn = nameIn(f?.year, y), sn = s === '*' ? '' : nameIn(f?.season, s);
    return !y ? t.qIntakeNoYear(sn) : s === '*' ? t.qIntakeAll(yn) : !s ? t.qIntakeNoSeason(yn) : `${yn} ${sn}`;
  };
  const intakes = useMemo(() => {
    const f = INTAKE_FIELDS[et];
    if (!f || !quickCols.includes(f.year) || !quickCols.includes(f.season)) return [];
    const n = new Map(intakeOptions(facetRows(INTAKE), (id) => nameIn(f.year, id)).map((o) => [o.key, o.n]));
    return intakeOptions(allRows, (id) => nameIn(f.year, id)).map((o) => ({ key: o.key, name: intakeName(o.key), n: n.get(o.key) ?? 0 }));
  }, [allRows, et, quickCols, ctx.users, ctx.options, portal, filterCols, t, cfg.filters, universityOf, dueRules]); // eslint-disable-line react-hooks/exhaustive-deps
  const degree = useMemo(() => {
    const code = PROGRAM_FIELD[et];
    if (!code || !quickCols.includes(code)) return undefined;
    const tally = (rs: Row[]) => {
      const n = new Map<string, number>();
      for (const r of rs) for (const v of new Set([r.values?.[code]].flat().filter((x) => x !== null && x !== undefined && x !== '').map(String))) n.set(v, (n.get(v) || 0) + 1);
      return n;
    };
    const here = tally(facetRows(code));
    const options = [...tally(allRows).keys()].map((key) => ({ key, name: nameIn(code, key), n: here.get(key) ?? 0 })).sort((a, b) => Number(a.key) - Number(b.key));
    return { field: code, label: colInfo(portal, et, code, t.cols).label, options };
  }, [allRows, et, quickCols, ctx.users, ctx.options, portal, filterCols, t, cfg.filters, universityOf, dueRules]); // eslint-disable-line react-hooks/exhaustive-deps
  const dueName = (id: string) => {
    const d = DUES.find((x) => x.id === id);
    if (!d) return id;
    const twice = DUES.some((x) => x !== d && x.kind === d.kind && x.entityTypeId === d.entityTypeId);
    const pipe = twice && portal ? pipelineOf(portal, d.entityTypeId, d.categoryId)?.name : '';
    return t.dueKind[d.kind] + (pipe ? ` · ${pipe}` : '');
  };
  const dues = useMemo(() => (dataset ? DUES.filter((d) => d.entityTypeId === dataset.entityTypeId && dataset.categoryIds.includes(d.categoryId) && dueRules[d.id] && allowed.has(d.paid)) : [])
    .map((d) => ({ key: d.id, name: dueName(d.id) })), [dataset, dueRules, allowed, t]); // eslint-disable-line react-hooks/exhaustive-deps

  // ---------- the panel: items add up. Each count is what the list would hold with that item switched on, given
  // everything else that's on (stages picked together count one by one, and add up to the list); an item on another
  // table opens that table whole, so it counts the way it would open.
  const isOpenRow = (r: Row) => (stageInfo(portal, r.stageId).stage?.semantics ?? 'process') === 'process';
  const countIn = (list: Row[] | undefined, p: WebPreset, loadedClosed: boolean) => {
    if (!list || (p.closed && !loadedClosed)) return undefined;
    return list.filter((r) => (p.closed || isOpenRow(r)) && p.filters.every((f) => condOk(r, f))).length;
  };
  /** What the panel's items add to: a tab's own rows and closed ones come off first, since an item leaves the tab. */
  const panelCfg = useMemo<SheetConfig>(() => (tab ? { ...cfg, closed: !!cfg.closedByHand, filters: cfg.filters.filter((f) => f.from !== tab.id && f.op !== 'month') } : cfg), [cfg, tab]);
  const facet = (list: Row[], p: WebPreset, c: SheetConfig) => {
    const conds = countConds(c, p, presets, lockedMine);
    return conds ? list.filter((r) => conds.every((f) => condOk(r, f))).length : undefined;
  };
  /** The table's start: the panel's items off; quick filters, "only mine" and the toolbar's own filters stay. */
  const homeCfg = (): SheetConfig => {
    const next = { ...panelCfg, filters: panelCfg.filters.filter((f) => !f.from || f.from === QUICK) };
    return { ...next, closed: closedAfter(panelCfg, next, presets) };
  };
  const otherDs = useMemo(() => datasets.filter((d) => d.id !== cfg.dataset && presets.some((p) => p.dataset === d.id && isToggle(p))), [datasets, presets, cfg.dataset]);
  const others = useQueries({
    queries: otherDs.map((d) => {
      const need = [...new Set(presets.filter((p) => p.dataset === d.id).flatMap((p) => p.filters.map((f) => f.field)).filter((k) => k.startsWith('UF_')))];
      const q = qs({ team: team.id, entityTypeId: d.entityTypeId, categoryIds: d.categoryIds.join(','), readonly: d.readOnly ? 1 : undefined, columns: need.join(',') });
      return { queryKey: [COUNT_KEY, q], enabled: panelOpen && !!data.data, ...COUNT_QUERY, queryFn: () => api.get<{ rows: Row[] } & ListState>(`/api/records?${q}`) };
    }),
  });
  // When the table reloads (a save, a move, the window coming back), the panel's numbers older than 5 minutes reload too
  useEffect(() => {
    if (data.dataUpdatedAt) void qc.refetchQueries({ queryKey: [COUNT_KEY], type: 'active', stale: true });
  }, [data.dataUpdatedAt, qc]);
  const counts = useMemo(() => {
    const out: Record<string, number | undefined> = {};
    const here = data.data && !(uniOn && !uniReady) ? allRows : undefined;
    for (const p of presets) {
      if (p.dataset === cfg.dataset) {
        const closedRows = tab && !p.closed ? here?.filter(isOpenRow) : p.closed && !cfg.closed ? (closedCounted && !(uniOn && !uniReady) ? withClosed.data?.rows : undefined) : here;
        out[p.id] = closedRows && isToggle(p) ? facet(closedRows, p, p.closed && !panelCfg.closed ? { ...panelCfg, closed: true } : panelCfg) : undefined;
      }
      else { const i = otherDs.findIndex((d) => d.id === p.dataset); out[p.id] = i >= 0 ? countIn(others[i]?.data?.rows, p, false) : undefined; }
    }
    // Another table's "All students" opens with "only mine" as it is now, so it counts that way
    const mineOk = (r: Row) => !cfg.filters.some(isMine) || condOk(r, cfg.filters.find(isMine)!);
    for (const d of datasets) {
      if (d.id === cfg.dataset) {
        const h = homeCfg();
        const conds = rowConds(h.filters);
        out[`all:${d.id}`] = here?.filter((r) => (h.closed || isOpenRow(r)) && conds.every((f) => condOk(r, f))).length;
      } else out[`all:${d.id}`] = others[otherDs.findIndex((x) => x.id === d.id)]?.data?.rows.filter((r) => isOpenRow(r) && mineOk(r)).length;
    }
    return out;
    // condOk reads filterCols, portal, ctx and universityOf; others is a new array each render, so its load times stand in for it
  }, [presets, datasets, data.data, withClosed.data, closedCounted, cfg, otherDs, others.map((o) => o.dataUpdatedAt).join(), portal, filterCols, ctx.users, ctx.options, universityOf, uniOn, uniReady, lockedMine]); // eslint-disable-line react-hooks/exhaustive-deps

  const settle = (next: SheetConfig) => setState(settleView(next, active, presets, datasets));
  const pickWhole = (a: Active, c: SheetConfig) => {
    setState({ active: a, cfg: withTags(c as SheetConfig & { id?: string }) }); setSearch('');
    if (narrow) setNarrowOpen(false);
    if ((c as WebPreset).view === 'summary') setView('summary'); else if (view === 'summary') setView('full');
  };
  /** Another tab: whose students were picked on the last one stays, the rest starts as the tab has it. Coming from the
   *  panel's items (which switch "only mine" on), a tab opens whole. */
  const onTab = (p: SheetTab) => pickWhole({ kind: 'preset', id: p.id }, { ...withTags(p), filters: [...withTags(p).filters, ...cfg.filters.filter((f) => (tab && isMine(f)) || (f.from === QUICK && f.field === 'ASSIGNED'))] });
  const onItem = (p: WebPreset) => {
    const next = toggle(panelCfg, p, presets, lockedMine);
    if (!next) return pickWhole({ kind: 'preset', id: p.id }, p);
    settle(next);
    // On a phone the panel covers the table, so a pick shows its result like a whole view does
    if (narrow) setNarrowOpen(false);
  };
  const onHome = (dsId: string) => {
    if (dsId !== cfg.dataset) { const h = startOf(dsId, presets, datasets, cfg.filters.some(isMine)); return pickWhole(h.active, h.cfg); }
    settle(homeCfg());
    if (narrow) setNarrowOpen(false);
  };
  /** Every filter off but "only mine", back to the table's start. From an empty table, a person filter set by hand (or by
   *  a link from the team's page) stays too, as it always has there: the table then shows that person's students. */
  const clearAll = (keepPerson = false) => {
    const next = { ...cfg, filters: cfg.filters.filter((f) => isMine(f) || (keepPerson && f.field === 'ASSIGNED' && !f.from)) };
    settle({ ...next, closed: closedAfter(cfg, next, presets) });
  };
  /** A chip taken off the filter bar: a panel item's chip settles the title like switching the item off would. */
  const dropFilter = (i: number) => {
    const f = cfg.filters[i];
    const rest = { ...cfg, filters: cfg.filters.filter((_, j) => j !== i) };
    const next = { ...rest, closed: closedAfter(cfg, rest, presets) };
    if (f.from && f.from !== QUICK) settle(next); else setState((s) => ({ ...s, cfg: next }));
  };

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
  // Managers and admins only; the server checks it again and writes it down
  const file = useExport();
  const canExport = file.allowed;
  const [exporting, setExporting] = useState(false);
  const [tool, setTool] = useState<'prices' | 'compare' | null>(null);
  const [filterFor, setFilterFor] = useState<Col | null>(null);
  // A tab's own filters are what the tab is, and its month and consultant show in their choices, so none of them is a chip
  const inTab = (f: Cond) => !!tab && (f.from === tab.id || (f.from === QUICK && (f.field === 'ASSIGNED' || f.op === 'month')));
  const userFilters = cfg.filters.filter((f) => !isMine(f) && !inTab(f));

  if (!dataset) {
    return <div className="page"><EmptyState icon={<Lock size={22} />} title={t.notInYourTeam} action={<button className="btn" onClick={() => setState(initial())}>{t.back}</button>} /></div>;
  }

  return (
    <div className={`sheet-page ${panelOpen ? '' : 'panel-closed'} ${tabs.length ? 'with-tabs' : ''}`}>
      {panelOpen ? (
        <ViewsPanel onTab={!!tab} team={team} presets={presets} datasets={datasets} views={views.data || []} active={active} portal={portal} cfg={cfg} counts={counts}
          onPick={pickWhole} onItem={onItem} onHome={onHome} onDelete={remove}
          quick={<QuickFilters cfg={cfg} et={et} portal={portal} me={me} unis={unis} intakes={intakes} degree={degree} dues={dues} people={people} onChange={(next) => setState((s) => ({ ...s, cfg: next }))}
            presets={presets} />} />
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
              {dataset.readOnly && !editsAll(me.persona) && <Badge><Lock size={11} /> {t.readOnlyTag}</Badge>}
              {modified && <Badge tone="brand">{t.modified}</Badge>}
            </div>
          </div>
          <div className="sheet-head-actions">
            {modified && <button className="btn btn-ghost btn-sm" onClick={() => base && setCfg(revertTo(base, cfg, ignore))}><RotateCcw size={14} /> {t.revert}</button>}
            {modified && ownView && <button className="btn btn-sm" onClick={() => saveExisting.mutate()}><Save size={14} /> {t.saveChanges}</button>}
            {canSave && <button className="btn btn-primary btn-sm" onClick={() => setSaving(true)}><Bookmark size={14} /> {active.kind === 'view' ? t.saveAsNew : t.saveView}</button>}
          </div>
        </header>

        <div className="toolbar" role="toolbar" aria-label={t.tableTools}>
          <div className="tb-row">
            {/* 1. Which rows: search, filters, whose */}
            <div className="tb-group tb-find">
              <div className="toolbar-search"><Search size={15} /><input value={search} onChange={(e) => setSearch(e.target.value)} placeholder={t.searchInTable} aria-label={t.searchInTable} />{search && <button className="icon-btn icon-btn-xs" onClick={() => setSearch('')} aria-label={t.clear}><X size={13} /></button>}</div>
              <FilterAdd count={userFilters.length} portal={portal} me={me} dataset={dataset} rows={allRows} onAdd={(f) => setCfg({ filters: [...cfg.filters, f] })} />
              {tab?.month && <TabPick label={t.month} all={t.allMonths} value={monthPick} many={monthPicks.length > 1 || monthPicks[0] === '' ? monthPicks.length > 1 ? t.pickedN(monthPicks.length) : t.blankValue : undefined} options={months}
                onChange={(v) => setState((s) => ({ ...s, cfg: setQuick(s.cfg, tab.month!, v ? { op: 'month', value: v } : null) }))} />}
              {tab && people.length > 1 && <TabPick label={t.consultantOne} all={t.allStaff} value={personPick} many={personPicks.length > 1 ? t.pickedN(personPicks.length) : personPicks[0] === '' ? t.unassigned : undefined} options={people.map((p) => ({ key: p.id, name: p.name }))}
                onChange={(v) => setState((s) => ({ ...s, cfg: setQuick({ ...s.cfg, filters: v ? s.cfg.filters.filter((f) => !isMine(f)) : s.cfg.filters }, 'ASSIGNED', v ? { op: 'is', value: [v] } : null) }))} />}
              {ownOnly(me.persona, team) ? <span className="tb-toggle tb-toggle-locked" title={t.ownOnlyNote}><Lock size={13} /> {t.onlyMine}</span>
                // Simple view of a tab: the consultant picker beside it already says whose, one control is enough
                : plain && people.length > 1 && !cfg.filters.some(isMine) ? null
                : <MineToggle cfg={cfg} setCfg={setCfg} disabled={!me.persona.bitrixUserId} />}
              {!tab && <button type="button" className={`tb-toggle ${cfg.closed ? 'on' : ''}`} aria-pressed={!!cfg.closed} onClick={() => setCfg({ closed: !cfg.closed, closedByHand: !cfg.closed })} title={t.includeClosedHint}>
                <Archive size={14} /> {t.includeClosed}{cfg.closed && <Check size={13} className="tb-toggle-check" />}
              </button>}
            </div>
            {/* 2. How the table looks */}
            <div className="tb-group tb-view" role="group" aria-label={t.tableLayout}>
              {!plain && <><Segmented size="sm" value={view} onChange={setView} options={[
                { value: 'full', label: <><Rows4 size={14} /> <span className="tb-label">{t.fullView}</span></>, title: t.fullViewHint },
                { value: 'compact', label: <><Rows2 size={14} /> <span className="tb-label">{t.compactView}</span></>, title: t.compactViewHint },
                { value: 'summary', label: <><BarChart3 size={14} /> <span className="tb-label">{t.summaryView}</span></>, title: t.summaryViewHint },
              ]} />
              <span className="tb-sep" aria-hidden="true" /></>}
              <ColumnsButton portal={portal} me={me} dataset={dataset} columns={shownKeys} onColumns={setShown} />
              {!plain && <><ColumnSets sets={presets.filter((p) => p.dataset === cfg.dataset && isColumnSet(p))} cfg={cfg}
                onPick={(p) => { setCfg({ columns: p.columns, sort: p.sort || cfg.sort }); if (view === 'full') setView('compact'); }} /></>}
              {view !== 'summary' && <GroupButton portal={portal} me={me} dataset={dataset} cfg={cfg} setCfg={setCfg} cols={named(cols)} more={!plain} folded={closedGroups.size > 0}
                onFold={(all) => setClosedGroups(new Set(all && groupCol ? rows.map((r) => groupOf(r, groupCol, ctx, cfg.groupMonth)) : []))} />}
            </div>
            {/* 3. Actions */}
            <div className="tb-group tb-actions">
              <button className="icon-btn icon-btn-sm" disabled={!writer.undoCount} onClick={() => writer.undo()} title={`${t.undo} (Ctrl+Z)`} aria-label={t.undo}><Undo2 size={16} /></button>
              {!plain && <KeyboardHelp />}
              <button className="icon-btn icon-btn-sm" onClick={() => setFocus(!focus)} title={focus ? t.focusOff : t.focusOn} aria-label={focus ? t.focusOff : t.focusOn} aria-pressed={focus}>{focus ? <Minimize2 size={16} /> : <Maximize2 size={16} />}</button>
              {lines && tab?.id === 'kr-t-all' && editsAll(me.persona) && <button className="btn btn-sm" onClick={() => setTool('compare')}><Scale size={15} /> {t.sheetCompare}</button>}
              {lines && tab?.perSchool && editsAll(me.persona) && <button className="btn btn-sm" onClick={() => setTool('prices')}><Banknote size={15} /> {t.sheetPrices}</button>}
              {canExport && <button className="btn btn-sm tb-download" onClick={() => setExporting(true)}><Download size={15} /> {t.download}</button>}
            </div>
          </div>

          {userFilters.length > 0 && (
            <div className="tb-filters">
              <span className="tb-filters-label"><ListFilter size={13} /> {t.filteredBy}</span>
              {cfg.filters.map((f, i) => isMine(f) || inTab(f) ? null : f.from === QUICK || SYNTHETIC.has(f.field) ? (
                <span key={i} className="fchip">
                  <span className="fchip-main"><b>{quickLabel(f, t) || filterCols[f.field]?.label || f.field}</b> {quickSummary(f, t, { uni: uniName, person: personName, intake: intakeName, due: dueName, value: nameIn })}</span>
                  <button className="fchip-x" onClick={() => dropFilter(i)} aria-label={t.remove}><X size={13} /></button>
                </span>
              ) : (
                <FilterChip key={i} f={f} col={named(cols).find((c) => c.key === f.field) || filterCols[f.field]} ctx={ctx} et={et} me={me} dataset={dataset} rows={allRows} picksFor={picksFor} onMore={() => setFilterFor(filterCols[f.field])}
                  onChange={(nf) => setCfg({ filters: cfg.filters.map((x, j) => (j === i ? nf : x)) })}
                  onRemove={() => dropFilter(i)} />
              ))}
              <button className="link-btn tb-clear" onClick={() => (tab ? setCfg({ filters: cfg.filters.filter((f) => isMine(f) || inTab(f)) }) : clearAll())}>{t.clearFilters}</button>
            </div>
          )}
        </div>

        {selected.size > 0 && (
          <BulkBar rows={selectedRows} cols={cols} ctx={ctx} writer={writer} canExport={canExport} onClear={() => setSelected(new Set())}
            onExport={() => setExporting(true)}
            onCopy={() => void file.run(viewName || 'Eduline', 'copy', selectedRows.length, async () => {
              try { await navigator.clipboard.writeText(copyRows(selectedRows, cols, ctx, t.cols.NAME)); } catch { throw new Error(t.copyFailed); }
              toast(t.rowsCopied(selectedRows.length));
            })} />
        )}
        <ListNote lists={[data.data]} />
        {data.isLoading || (uniOn && !uniReady) ? <Skeleton lines={10} height={40} /> : data.error ? <ErrorBox error={data.error} onRetry={() => data.refetch()} /> : view === 'summary' ? (
          <SheetSummary rows={rows} cols={cols} ctx={ctx} et={et} cfg={cfg} setCfg={setCfg} title={viewName || 'Eduline'} />
        ) : (
          <SheetGrid rows={rows} cols={gridCols} bandOf={bandOf} onBand={toggleBand} strike={tab ? tab.strike || [] : undefined} ctx={ctx} cfg={cfg} setCfg={setCfg} groupCol={groupCol} empty={cfg.filters.length ? t.noMatch : t.nothingHere}
            showNext={(!dataset.readOnly || editsAll(me.persona)) && !tab} et={et} full={full} writer={writer} canCopy={canExport} name={viewName} selected={selected} setSelected={setSelected}
            onFilter={setFilterFor} filterOf={filterOf} picksFor={picksFor} onPick={setHead} closed={closedGroups} setClosed={setClosedGroups} onClear={() => (tab ? onTab(tab) : clearAll(true))} onHide={(k) => setShown(shownKeys.filter((x) => x !== k))}
            onMove={(k, d) => {
              // Past the next column on screen; folded ones in between don't count
              const seen = gridCols.map((c) => c.key); const to = seen[seen.indexOf(k) + d];
              if (!to) return;
              const arr = shownKeys.filter((x) => x !== k);
              arr.splice(arr.indexOf(to) + (d === 1 ? 1 : 0), 0, k);
              setShown(arr);
            }} />
        )}
        <SheetTabs tabs={tabs} active={tab?.id ?? null} onPick={onTab} />
      </section>
      {filterFor && (
        <Modal title={t.filterThis} onClose={() => setFilterFor(null)} size="sm">
          <CondEditor col={filterFor} initial={[filterOf(filterFor.key)].find((f) => f && opsFor(filterFor.type).includes(f.op)) || { field: filterFor.key, op: opsFor(filterFor.type)[0] }} et={et} portal={portal} me={me} dataset={dataset} rows={allRows}
            onApply={(f) => { setHead(filterFor, f); setFilterFor(null); }} />
        </Modal>
      )}
      {tool === 'prices' && <PriceListDialog onClose={() => setTool(null)} />}
      {tool === 'compare' && <CompareDialog rows={data.data?.rows || []} truncated={!!data.data?.truncated} portal={portal} query={queryKey} onClose={() => setTool(null)} />}
      {exporting && <ExportDialog title={viewName || 'Eduline'} rows={rows} selected={selectedRows} cols={cols} ctx={ctx} groupCol={groupCol} onClose={() => setExporting(false)} />}
      {saving && <SaveViewModal me={me} team={team} cfg={cfg} defaultName={combined.length > 1 ? viewName || '' : modified ? `${viewName} (2)` : ''} onClose={() => setSaving(false)}
        onSaved={(id, name) => { setSaving(false); toast(`${t.saved}: ${name}`); qc.invalidateQueries({ queryKey: ['views', team.id] }); setState({ active: { kind: 'view', id: String(id) }, cfg }); }} />}
    </div>
  );
}

// ---------------- views panel: ready-made views by phase (① Deals, ② SPA), one per stage underneath, then saved ones
function ViewsPanel({ onTab, team, presets, datasets, views, active, portal, cfg, counts, quick, onPick, onItem, onHome, onDelete }: {
  team: Team; presets: WebPreset[]; datasets: Dataset[]; views: SavedView[]; active: Active; portal?: Portal;
  /** One of the tabs under the table is open, so nothing here is */
  onTab: boolean;
  cfg: SheetConfig; counts: Record<string, number | undefined>; quick: ReactNode;
  onPick: (a: Active, c: SheetConfig) => void; onItem: (p: WebPreset) => void; onHome: (datasetId: string) => void; onDelete: (v: SavedView) => void;
}) {
  const { t, lang } = useT();
  const mine = views.filter((v) => !v.shared);
  const shared = views.filter((v) => v.shared);
  const activeGroup = presets.find((p) => p.kind === 'stage' && isOn(cfg, p))?.group;
  const [openGroups, setOpenGroups] = useState<Set<string>>(() => new Set(activeGroup ? [activeGroup] : []));
  useEffect(() => { if (activeGroup) setOpenGroups((g) => new Set([...g, activeGroup])); }, [activeGroup]);
  // Items that filter can be switched on together (aria-pressed); the rest open a whole view
  const item = (key: string, isActive: boolean, icon: ReactNode, label: string, onClick: () => void, extra?: ReactNode, opts?: { count?: number; pressed?: boolean }) => (
    <li key={key} className={`view-item ${isActive ? 'active' : ''} ${opts?.pressed !== undefined ? 'view-toggle' : ''}`}>
      <button onClick={onClick} aria-pressed={opts?.pressed} title={label}>
        {icon}<span className="view-name">{label}</span>
        {opts?.count !== undefined && <span className="view-n tnum">{opts.count}</span>}
        {opts?.pressed && <Check size={13} className="view-check" />}
      </button>{extra}
    </li>
  );
  const presetItem = (p: WebPreset) => {
    const I = presetIcon(p.icon);
    const icon = p.kind === 'stage' || (p.color && p.icon === 'inbox') ? <span className="stage-dot view-dot" style={{ background: p.color }} /> : <I size={16} />;
    if (isToggle(p)) { const on = isOn(cfg, p); return item(p.id, on, icon, p.name[lang], () => onItem(p), undefined, { count: counts[p.id], pressed: on }); }
    return item(p.id, active.kind === 'preset' && active.id === p.id, icon, p.name[lang], () => onPick({ kind: 'preset', id: p.id }, p));
  };
  // "All students" of a phase: its table with none of the panel's items on
  const homeItem = (ph: string) => {
    const dsId = presets.find((p) => p.phase === ph && !p.view && p.kind !== 'list')?.dataset;
    if (!dsId) return null;
    const on = !onTab && cfg.dataset === dsId && !cfg.filters.some((f) => f.from && f.from !== QUICK);
    return <ul>{item(`home-${ph}`, on, <Users size={16} />, t.allInPhase, () => onHome(dsId), undefined, { count: counts[`all:${dsId}`] })}</ul>;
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
  // Views that only pick columns live under the toolbar's column sets, not here
  const inPanel = presets.filter((p) => !isColumnSet(p));
  const phases = (['deal', 'spa'] as const).filter((ph) => inPanel.some((p) => p.phase === ph && p.kind !== 'list'));
  const loose = inPanel.filter((p) => !p.phase && p.kind !== 'list');
  const lists = presets.filter((p) => p.kind === 'list');
  const teamName = (id: string) => TEAMS.find((x) => x.id === id)?.name[lang] || id;
  const own = datasets.filter((d) => !d.readOnly);
  const peek = datasets.filter((d) => d.readOnly);
  return (
    <nav className="views-panel" aria-label={t.views}>
      {quick}
      {loose.length > 0 && (<><div className="views-label">{t.presets}</div>{hand(loose)}</>)}
      {phases.map((ph) => (
        <section key={ph} className={`views-phase views-phase-${ph}`}>
          <div className="views-phase-head"><PhaseTag phase={ph} long /></div>
          {homeItem(ph)}
          {hand(inPanel.filter((p) => p.phase === ph && p.kind !== 'stage' && p.kind !== 'list'))}
          {inPanel.some((p) => p.phase === ph && p.kind === 'stage') && stageGroups(inPanel.filter((p) => p.phase === ph && p.kind === 'stage'))}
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

/** A filter that belongs to its column (added by hand or a quick filter), not to a panel item. */
const ownCol = (f: Cond) => !f.from || f.from === QUICK;
/** Columns by the name on their header, or in full where a tab has that name more than once (a round beside each school). */
const named = (cols: Col[]) => cols.map((c) => (c.fullLabel && cols.some((x) => x !== c && x.label === c.label) ? { ...c, label: c.fullLabel } : c));
/** Reads that only feed the panel's numbers */
const COUNT_QUERY = { staleTime: 5 * 60_000, refetchOnWindowFocus: false } as const;
/** The panel's count reads: not under 'records', which every save reloads in full. */
const COUNT_KEY = 'panel-count';

function MineToggle({ cfg, setCfg, disabled }: { cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void; disabled: boolean }) {
  const { t } = useT();
  const on = cfg.filters.some(isMine);
  return (
    <button type="button" className={`tb-toggle ${on ? 'on' : ''}`} aria-pressed={on} disabled={disabled}
      // "Only mine" replaces a person picked in the quick filters, and the other way round
      onClick={() => setCfg({ filters: withMine(cfg.filters, !on) })}>
      <UserRound size={14} /> {t.onlyMine}{on && <Check size={13} className="tb-toggle-check" />}
    </button>
  );
}

/** Ready-made column sets (the built-in views that only choose columns): they change the columns, not the rows. */
function ColumnSets({ sets, cfg, onPick }: { sets: WebPreset[]; cfg: SheetConfig; onPick: (p: WebPreset) => void }) {
  const { t, lang } = useT();
  const [open, setOpen] = useState(false);
  if (!sets.length) return null;
  const current = sets.find((p) => JSON.stringify(p.columns) === JSON.stringify(cfg.columns));
  // The first set is the table's start ("My students" as a view); as columns alone it reads as the default ones
  const name = (p: WebPreset) => (p === sets[0] ? t.defaultColumns : p.name[lang]);
  return (
    <Popover open={open} setOpen={setOpen} width={260}
      trigger={<button className={`tb-btn ${current ? 'on' : ''}`} onClick={() => setOpen(!open)} title={t.columnSetsHint} aria-expanded={open}><Bookmark size={15} /> <span className="tb-label">{current ? name(current) : t.columnSets}</span><ChevronDown size={13} /></button>}>
      <div className="menu" role="menu" aria-label={t.columnSets}>
        <p className="muted small menu-label">{t.columnSetsHint}</p>
        {sets.map((p) => {
          const I = presetIcon(p.icon);
          return <button key={p.id} role="menuitemradio" aria-checked={current?.id === p.id} className="menu-item" onClick={() => { onPick(p); setOpen(false); }}><I size={15} /> {name(p)}{current?.id === p.id && <Check size={14} className="menu-check" />}</button>;
        })}
      </div>
    </Popover>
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

/** Groups the rows by one of the columns on screen; any other field is a step further, in the advanced mode. */
function GroupButton({ me, portal, dataset, cfg, setCfg, cols, more, folded, onFold }: {
  me: Me; portal?: Portal; dataset: Dataset; cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void;
  cols: Col[]; more: boolean; folded: boolean; onFold: (all: boolean) => void;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const [browse, setBrowse] = useState(false);
  const current = cfg.groupBy ? cols.find((c) => c.key === cfg.groupBy) || colInfo(portal, dataset.entityTypeId, cfg.groupBy, t.cols) : undefined;
  // The ones people group by most come first, then the table's own order
  const first = ['ASSIGNED', 'STAGE', 'SCHOOL'];
  const rank = (c: Col) => (first.indexOf(c.key) + first.length + 1) % (first.length + 1);
  const list = [...cols.filter(groupable), ...(current && !cols.some((c) => c.key === current.key) ? [current] : [])].sort((a, b) => rank(a) - rank(b));
  const pick = (c?: Col) => { setCfg(groupOn(c)); setOpen(false); };
  return (
    <>
      <Popover open={open} setOpen={setOpen} width={260}
        trigger={<button className={`tb-btn ${current ? 'on' : ''}`} onClick={() => setOpen(!open)} title={t.groupHint} aria-haspopup="true" aria-expanded={open} aria-label={current ? `${t.groupBy}: ${current.label}` : t.groupBy}>
          <Rows3 size={15} /> <span className="tb-label tb-label-cut">{current ? `${t.groupBy}: ${current.label}` : t.groupBy}</span><ChevronDown size={13} /></button>}>
        <div className="menu">
          {current && <>
            <button className="menu-item" onClick={() => pick()}><X size={15} /> {t.noGroup}</button>
            <button className="menu-item" onClick={() => { onFold(!folded); setOpen(false); }}>{folded ? <ChevronsUpDown size={15} /> : <ChevronsDownUp size={15} />} {folded ? t.openGroups : t.foldGroups}</button>
            {isDateCol(current) && <div className="menu-seg"><Segmented size="sm" value={cfg.groupMonth ? 'month' : 'day'} onChange={(v) => setCfg({ groupMonth: v === 'month' || undefined })}
              options={[{ value: 'month', label: t.byMonths }, { value: 'day', label: t.byDays }]} /></div>}
            <div className="menu-sep" />
          </>}
          <div className="menu-scroll" role="group" aria-label={t.groupBy}>
            {list.map((c) => (
              <button key={c.key} className="menu-item" aria-pressed={c.key === current?.key} onClick={() => pick(c)}>
                <span className="fb-dot" style={{ background: fieldColor(portal, dataset.entityTypeId, c.key) }} /> {c.label}{c.key === current?.key && <Check size={14} className="menu-check" />}
              </button>
            ))}
          </div>
          {more && <><div className="menu-sep" /><button className="menu-item menu-add" onClick={() => { setOpen(false); setBrowse(true); }}><Columns3 size={15} /> {t.otherField}</button></>}
        </div>
      </Popover>
      {browse && <FieldBrowser mode="group" me={me} portal={portal} dataset={dataset} groupBy={cfg.groupBy} onGroup={(k) => setCfg(groupOn(k ? colInfo(portal, dataset.entityTypeId, k, t.cols) : undefined))} onClose={() => setBrowse(false)} />}
    </>
  );
}

function FilterChip({ f, col, ctx, et, me, dataset, rows, picksFor, onMore, onChange, onRemove }: {
  picksFor: (col: Col, picked: string[]) => PickItem[]; onMore: () => void;
  f: Cond; col: Col; ctx: Ctx; et: number; me: Me; dataset: Dataset; rows: Row[]; onChange: (f: Cond) => void; onRemove: () => void;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const label = (v: string) => {
    if (v === 'me') return t.me;
    if (!v) return t.blankValue;
    if (f.op === 'oneOf') return v;
    if (f.op === 'month') return v.replace('-', '.');
    if (col.type === 'boolean') return v === 'Y' ? t.yes : t.no;
    const fake = { ...rows[0], values: { [col.key]: v }, stageId: v, assignedById: Number(v), parent: { id: 0, title: '', stageId: v, values: { [col.key.slice(7)]: v } } } as Row;
    if (col.type === 'stage' && col.key === 'STAGE') return stageInfo(ctx.portal, v).name;
    if (col.type === 'pipeline') { const [pe, pc] = v.split(':').map(Number); return nice((ctx.portal && pipelineOf(ctx.portal, pe, pc)?.name) || v); }
    return text(fake, col, ctx) || v;
  };
  const vals = (Array.isArray(f.value) ? f.value : [f.value]) as string[];
  const ticks = f.op === pickOp(col);
  const summary = !needsValue(f.op) ? t.ops[f.op]
    : ['is', 'isNot', 'oneOf', 'month'].includes(f.op) ? `${f.op === 'isNot' ? '≠ ' : ''}${vals.slice(0, 2).map(label).join(', ')}${vals.length > 2 ? ` +${vals.length - 2}` : ''}`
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
      {ticks ? <div className="menu colmenu"><ColumnFilter col={col} ctx={ctx} cond={f} list={(picked) => picksFor(col, picked)} onChange={(nf) => (nf ? onChange(nf) : onRemove())} onMore={() => { setOpen(false); onMore(); }} /></div>
        : <CondEditor col={col} initial={f} et={et} portal={ctx.portal} me={me} dataset={dataset} rows={rows} onApply={(nf) => { onChange(nf); setOpen(false); }} />}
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
    if (col.type === 'enumeration') return (col.def?.items || []).filter((i) => i.value.trim()).map((i) => ({ id: i.id, label: i.value }));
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

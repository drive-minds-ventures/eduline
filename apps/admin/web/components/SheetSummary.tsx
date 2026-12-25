// Нэгтгэл: the summary people used pivot tables and COUNTIFS for. Count (or sum) the rows of the current view by one
// field, optionally split by a second: deals per consultant by outcome, students per school by intake, contracts by
// month. Click a number to see who it is; download the table for the quarterly report.
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { FileSpreadsheet, X } from 'lucide-react';
import { useT } from '../i18n';
import { stageInfo, moneyOf, type Row } from '../lib';
import { Avatar, StageBadge } from './ui';
import { useOpenRecord } from './RecordView';
import { colInfo, raw, text, type Col, type Ctx, type SheetConfig } from '../sheet';
import { buildXlsx, download } from '../xlsx';

const GROUPABLE = ['stage', 'employee', 'enumeration', 'iblock_element', 'boolean', 'pipeline', 'date', 'datetime', 'crm_status'];
const SUMMABLE = ['money', 'double', 'integer'];
const NONE = '-';

/** The bucket a row falls into for a field: a month for dates, open / won / lost for OUTCOME, the shown text otherwise. */
function bucket(r: Row, key: string, col: Col | undefined, ctx: Ctx, t: { outcomeOpen: string; outcomeWon: string; outcomeLost: string }): { label: string; order: number | string } {
  if (key === 'OUTCOME') {
    const sem = stageInfo(ctx.portal, r.stageId).stage?.semantics;
    return sem === 'success' ? { label: t.outcomeWon, order: 1 } : sem === 'failure' ? { label: t.outcomeLost, order: 2 } : { label: t.outcomeOpen, order: 0 };
  }
  if (!col) return { label: NONE, order: '~' };
  if (col.type === 'date' || col.type === 'datetime') {
    const v = String(raw(r, key) ?? '');
    const m = v.slice(0, 7).replace('-', '.');
    return m ? { label: m, order: m } : { label: NONE, order: '~' };
  }
  if (col.type === 'stage') {
    const info = stageInfo(ctx.portal, String(raw(r, key) ?? ''));
    return info.stage ? { label: info.name, order: (info.pipeline?.categoryId ?? 0) * 1000 + info.stage.sort } : { label: NONE, order: 1e9 };
  }
  const s = text(r, col, ctx);
  return s ? { label: col.type === 'boolean' ? (s === '✓' ? '✓' : s) : s, order: s.toLowerCase() } : { label: NONE, order: '~' };
}

const cmp = (a: number | string, b: number | string) => (typeof a === 'number' && typeof b === 'number' ? a - b : String(a).localeCompare(String(b), 'mn', { numeric: true }));

export function SheetSummary({ rows, cols, ctx, et, cfg, setCfg, title }: {
  rows: Row[]; cols: Col[]; ctx: Ctx; et: number; cfg: SheetConfig; setCfg: (c: Partial<SheetConfig>) => void; title: string;
}) {
  const { t } = useT();
  const open = useOpenRecord();
  const label = (k: string) => (k === 'OUTCOME' ? t.outcome : colInfo(ctx.portal, et, k, t.cols).label);

  // Fields that make sense to count by: the basics, then the view's own columns of list, yes/no, person or date type
  const groupable = useMemo(() => {
    const keys = ['ASSIGNED', 'STAGE', 'OUTCOME', 'CREATED', ...(cfg.groupBy ? [cfg.groupBy] : []), ...cols.filter((c) => GROUPABLE.includes(c.type)).map((c) => c.key)];
    return [...new Set(keys)];
  }, [cols, cfg.groupBy]);
  const summable = useMemo(() => [...new Set([...(et === 2 ? ['OPPORTUNITY'] : []), ...cols.filter((c) => SUMMABLE.includes(c.type) && !/%/.test(c.label)).map((c) => c.key)])], [cols, et]);

  const pv = cfg.pivot || { rows: cfg.groupBy || 'ASSIGNED', cols: 'OUTCOME' };
  const set = (p: Partial<NonNullable<SheetConfig['pivot']>>) => setCfg({ pivot: { ...pv, ...p } });
  const rowCol = pv.rows === 'OUTCOME' ? undefined : colInfo(ctx.portal, et, pv.rows, t.cols);
  const colCol = pv.cols && pv.cols !== 'OUTCOME' ? colInfo(ctx.portal, et, pv.cols, t.cols) : undefined;
  const sumCol = pv.sum ? colInfo(ctx.portal, et, pv.sum, t.cols) : undefined;
  const num = (r: Row) => (sumCol ? Number(String(raw(r, sumCol.key) ?? '').split('|')[0]) || 0 : 1);
  // A money sum across currencies would mix ₩ and ₮; say so instead of showing one wrong figure.
  const currencies = useMemo(() => (sumCol && (sumCol.type === 'money' || sumCol.key === 'OPPORTUNITY')
    ? [...new Set(rows.map((r) => moneyOf(r, sumCol.key, raw(r, sumCol.key))).filter(([n]) => n).map(([, c]) => c))] : []), [rows, sumCol]);

  const table = useMemo(() => {
    const rk = new Map<string, number | string>(), ck = new Map<string, number | string>();
    const cells = new Map<string, Row[]>();
    for (const r of rows) {
      const a = bucket(r, pv.rows, rowCol, ctx, t);
      const b = pv.cols ? bucket(r, pv.cols, colCol, ctx, t) : { label: t.total, order: 0 };
      if (!rk.has(a.label)) rk.set(a.label, a.order);
      if (!ck.has(b.label)) ck.set(b.label, b.order);
      const k = `${a.label}\u0000${b.label}`;
      cells.set(k, [...(cells.get(k) || []), r]);
    }
    const rowKeys = [...rk.entries()].sort((x, y) => cmp(x[1], y[1])).map(([k]) => k);
    const colKeys = [...ck.entries()].sort((x, y) => cmp(x[1], y[1])).map(([k]) => k);
    return { rowKeys, colKeys, cells };
  }, [rows, pv.rows, pv.cols, rowCol, colCol, ctx, t]);

  const value = (list?: Row[]) => (list || []).reduce((s, r) => s + num(r), 0);
  const rowsOf = (a?: string, b?: string) => [...table.cells.entries()].filter(([k]) => { const [x, y] = k.split('\u0000'); return (a === undefined || x === a) && (b === undefined || y === b); }).flatMap(([, l]) => l);
  const max = Math.max(1, ...[...table.cells.values()].map(value));
  const fmt = (n: number) => (sumCol ? n.toLocaleString('en-US') : String(n));
  const split = !!pv.cols;

  const [pick, setPick] = useState<{ a?: string; b?: string } | null>(null);
  const picked = pick ? rowsOf(pick.a, pick.b) : [];

  const file = useExport();
  const exportXlsx = () => {
    const head = [label(pv.rows), ...(split ? table.colKeys : []), t.total];
    const body = table.rowKeys.map((a) => [a, ...(split ? table.colKeys.map((b) => String(value(table.cells.get(`${a}\u0000${b}`)) || '')) : []), String(value(rowsOf(a)))]);
    const foot = [t.total, ...(split ? table.colKeys.map((b) => String(value(rowsOf(undefined, b)))) : []), String(value(rows))];
    const data = buildXlsx({ title, table: [head, ...body, foot], numeric: head.map((_, i) => i > 0), freezeCols: 1 }, `${sumCol ? t.pivotSum(sumCol.label) : t.pivotCount}${split ? ` · ${label(pv.cols!)}` : ''}`);
    void file.run(`${title} · ${t.summaryView}`, 'xlsx', rows.length, () => download(`${title} - ${t.summaryView}.xlsx`.replace(/[\\/:*?"<>|]/g, '-'), data, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'));
  };

  const cell = (list: Row[] | undefined, a?: string, b?: string, strong = false) => {
    const v = value(list);
    const on = pick && pick.a === a && pick.b === b;
    return (
      <td className={`num ${strong ? 'pv-total' : ''}`}>
        {v ? (
          <button className={`pv-cell ${on ? 'on' : ''}`} style={strong ? undefined : { '--heat': String(v / max) } as React.CSSProperties}
            onClick={() => setPick(on ? null : { a, b })}>{fmt(v)}</button>
        ) : <span className="pv-zero">·</span>}
      </td>
    );
  };

  return (
    <div className="pivot">
      <div className="pv-controls">
        <label className="pv-ctl"><span>{t.pivotRows}</span>
          <select value={pv.rows} onChange={(e) => { set({ rows: e.target.value }); setPick(null); }}>
            {groupable.map((k) => <option key={k} value={k}>{['CREATED', 'UPDATED'].includes(k) || /date/.test(colInfo(ctx.portal, et, k, t.cols).type) ? t.byMonth(label(k)) : label(k)}</option>)}
          </select>
        </label>
        <span className="pv-x">×</span>
        <label className="pv-ctl"><span>{t.pivotCols}</span>
          <select value={pv.cols || ''} onChange={(e) => { set({ cols: e.target.value || undefined }); setPick(null); }}>
            <option value="">{t.pivotNoCols}</option>
            {groupable.filter((k) => k !== pv.rows).map((k) => <option key={k} value={k}>{['CREATED', 'UPDATED'].includes(k) ? t.byMonth(label(k)) : label(k)}</option>)}
          </select>
        </label>
        <label className="pv-ctl"><span>{t.pivotValue}</span>
          <select value={pv.sum || ''} onChange={(e) => set({ sum: e.target.value || undefined })}>
            <option value="">{t.pivotCount}</option>
            {summable.map((k) => <option key={k} value={k}>{t.pivotSum(label(k))}</option>)}
          </select>
        </label>
        <div className="toolbar-spacer" />
        <span className="muted small">{t.pivotHint}</span>
        {file.allowed && <button className="btn btn-sm" onClick={exportXlsx}><FileSpreadsheet size={15} /> {t.downloadSummary}</button>}
      </div>
      {currencies.length > 1 && <p className="small text-warning">{t.pivotMixedCurrency(currencies.filter(Boolean).join(', '))}</p>}

      <div className="pv-wrap">
        <table className="pv-table">
          <thead>
            <tr>
              <th>{label(pv.rows)}{split && <span className="pv-sub"> × {label(pv.cols!)}</span>}</th>
              {split && table.colKeys.map((b) => <th key={b} className="num">{b}</th>)}
              <th className="num pv-total">{t.total}</th>
            </tr>
          </thead>
          <tbody>
            {table.rowKeys.map((a) => (
              <tr key={a}>
                <th scope="row">{a}</th>
                {split && table.colKeys.map((b) => <Fragment2 key={b}>{cell(table.cells.get(`${a}\u0000${b}`), a, b)}</Fragment2>)}
                {cell(rowsOf(a), a, undefined, true)}
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row">{t.total}</th>
              {split && table.colKeys.map((b) => <Fragment2 key={b}>{cell(rowsOf(undefined, b), undefined, b, true)}</Fragment2>)}
              {cell(rows, undefined, undefined, true)}
            </tr>
          </tfoot>
        </table>
      </div>

      {pick && (
        <div className="pv-who">
          <div className="pv-who-head">
            <b>{t.pivotWho([pick.a, pick.b].filter(Boolean).join(' · ') || t.total, picked.length)}</b>
            <button className="icon-btn icon-btn-xs" onClick={() => setPick(null)} aria-label={t.close}><X size={14} /></button>
          </div>
          <ul>
            {picked.map((r) => (
              <li key={r.key}>
                <button onClick={() => open(r)}><Avatar name={r.contact?.name || r.title} size={22} /><span>{r.contact?.name || r.title}</span></button>
                <StageBadge info={stageInfo(ctx.portal, r.stageId)} />
                {sumCol && <span className="tnum muted">{fmt(num(r))}</span>}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

const Fragment2 = ({ children }: { children: React.ReactNode }) => <>{children}</>;

// Tools around the spreadsheet: the bar that appears when rows are ticked (fill a field for all of them, move them
// to a stage, copy, download), and the download dialog (Excel, CSV, or copy to paste into Google Sheets).
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { X, PenLine, ArrowRight, Copy, FileSpreadsheet, Download, Check } from 'lucide-react';
import { ApiError } from '../api';
import { moveProblem, moveRecord } from '../moves';
import { useT } from '../i18n';
import { stageInfo, type Row } from '../lib';
import { Modal, Progress, StageBadge, useToast, Callout } from './ui';
import { FieldInput } from './Field';
import { text, toneOf, toTable, toTsv, toCsv, cellsAt, ownCode, writableCol, type Col, type Ctx, type Tone } from '../sheet';
import { buildXlsx, download } from '../xlsx';
import { pipelineOf, type Portal } from '../../shared/portal';
import { nice } from '../../shared/text';
import type { SheetWriter } from './SheetGrid';
import { isOwn } from '../../shared/ownFields';
import { recordKey } from '../sheetLines';

export function BulkBar({ rows, cols, ctx, writer, canExport, onClear, onExport, onCopy }: {
  rows: Row[]; cols: Col[]; ctx: Ctx; writer: SheetWriter; canExport: boolean; onClear: () => void; onExport: () => void; onCopy: () => void;
}) {
  const { t } = useT();
  const [dialog, setDialog] = useState<'field' | 'stage' | null>(null);
  return (
    <div className="bulkbar" role="toolbar" aria-label={t.bulkActions}>
      <b className="bulkbar-n">{t.nSelected(rows.length)}</b>
      <button className="btn btn-sm" onClick={() => setDialog('field')}><PenLine size={14} /> {t.bulkFill}</button>
      <button className="btn btn-sm" onClick={() => setDialog('stage')}><ArrowRight size={14} /> {t.bulkMove}</button>
      {canExport && <button className="btn btn-sm" onClick={onCopy}><Copy size={14} /> {t.copyRows}</button>}
      {canExport && <button className="btn btn-sm" onClick={onExport}><FileSpreadsheet size={14} /> {t.downloadSelected}</button>}
      <span className="toolbar-spacer" />
      <button className="btn btn-ghost btn-sm" onClick={onClear}><X size={14} /> {t.clearSelection}</button>
      {dialog === 'field' && <BulkField rows={rows} cols={cols.filter((c) => writableCol(c, ctx))} ctx={ctx} writer={writer} onClose={() => setDialog(null)} />}
      {dialog === 'stage' && <BulkStage rows={rows} portal={ctx.portal} onClose={() => setDialog(null)} />}
    </div>
  );
}

/** Fill one field with the same value for every ticked row: "Визний материал бүрдүүлж дууссан = Тийм" for 12 students. */
function BulkField({ rows, cols, writer, onClose }: { rows: Row[]; cols: Col[]; ctx: Ctx; writer: SheetWriter; onClose: () => void }) {
  const { t } = useT();
  const [key, setKey] = useState(cols[0]?.key || '');
  const [value, setValue] = useState<unknown>('');
  const [done, setDone] = useState<number | null>(null);
  const col = cols.find((c) => c.key === key);
  const targets = rows.filter((r) => r.canEdit && (!col?.contact || r.contact) && (!col || !isOwn(col.key) || (!!r.dealId && !!ownCode(r, col.key))));
  const apply = async () => {
    if (!col) return;
    setDone(0);
    await writer.writeMany(targets.map((r) => ({ r, col, value })), { onProgress: setDone });
    onClose();
  };
  return (
    <Modal title={t.bulkFill} onClose={onClose} size="md"
      footer={<><button className="btn" onClick={onClose}>{t.cancel}</button>
        <button className="btn btn-primary" disabled={!col || done !== null || !targets.length} onClick={apply}>{t.applyToN(targets.length)}</button></>}>
      <div className="stack">
        {!cols.length ? <Callout tone="neutral">{t.noEditableColumns}</Callout> : (
          <>
            <label className="form-row"><span className="form-label">{t.field}</span>
              <select value={key} onChange={(e) => { setKey(e.target.value); setValue(''); }}>
                {cols.map((c) => <option key={c.key} value={c.key}>{c.label}</option>)}
              </select>
            </label>
            {col?.def && <label className="form-row"><span className="form-label">{t.newValue}</span><FieldInput def={col.def} at={cellsAt(targets, col)} value={value} onChange={setValue} /></label>}
            {targets.length < rows.length && <p className="muted small">{t.someReadOnly(rows.length - targets.length)}</p>}
            {done !== null && <Progress value={done} total={targets.length} />}
            <p className="muted small">{t.bulkUndoHint}</p>
          </>
        )}
      </div>
    </Modal>
  );
}

/** Move every ticked row to one stage. Bitrix24's required fields still apply: rows missing them are listed. */
function BulkStage({ rows, portal, onClose }: { rows: Row[]; portal?: Portal; onClose: () => void }) {
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const pipes = useMemo(() => [...new Set(rows.map((r) => `${r.entityTypeId}:${r.categoryId}`))].map((k) => {
    const [et, cat] = k.split(':').map(Number);
    return { et, cat, pipe: portal && pipelineOf(portal, et, cat) };
  }).filter((x) => x.pipe), [rows, portal]);
  const [seen] = useState(() => new Map(rows.map((r) => [r.key, r.stageId]))); // as ticked; the sheet may reload behind this window
  const [stageId, setStageId] = useState('');
  const [progress, setProgress] = useState<number | null>(null);
  const [failed, setFailed] = useState<{ name: string; why: string }[]>([]);
  const info = stageId ? stageInfo(portal, stageId) : null;
  // A student's rows for each school are one record: it moves once
  const targets = rows.filter((r, i) => rows.findIndex((x) => recordKey(x) === recordKey(r)) === i && r.canEdit && info?.pipeline && r.entityTypeId === info.pipeline.entityTypeId && r.categoryId === info.pipeline.categoryId && r.stageId !== stageId);
  const apply = async () => {
    setProgress(0);
    const bad: { name: string; why: string }[] = [];
    let ok = 0;
    for (const [i, r] of targets.entries()) {
      try { await moveRecord(r, seen.get(r.key) ?? r.stageId, stageId); ok++; } catch (e) {
        const miss = e instanceof ApiError ? (e.data?.missing as string[] | undefined) : undefined;
        bad.push({ name: r.contact?.name || r.title, why: miss ? t.fillBeforeMove(miss.length) : moveProblem(e, portal, t) });
      }
      setProgress(i + 1);
    }
    qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] });
    if (ok) toast(t.movedN(ok, info!.name));
    if (bad.length) setFailed(bad); else onClose();
  };
  return (
    <Modal title={t.bulkMove} onClose={onClose} size="lg"
      footer={<><button className="btn" onClick={onClose}>{failed.length ? t.close : t.cancel}</button>
        {!failed.length && <button className={`btn ${info?.stage?.semantics === 'failure' ? 'btn-danger' : 'btn-primary'}`} disabled={!targets.length || progress !== null} onClick={apply}>{info ? t.moveNTo(targets.length, info.name) : t.pickStage}</button>}</>}>
      <div className="stack">
        {failed.length > 0 ? (
          <>
            <Callout tone="warning" title={t.notMovedN(failed.length)}>{t.notMovedHint}</Callout>
            <ul className="bulk-failed">{failed.map((f) => <li key={f.name}><b>{f.name}</b> <span className="muted">{f.why}</span></li>)}</ul>
          </>
        ) : (
          <>
            <Callout tone="warning">{t.robotsWarn}</Callout>
            {pipes.map(({ et, cat, pipe }) => (
              <div key={`${et}:${cat}`} className="bulk-pipe">
                <div className="menu-label">{nice(pipe!.name)} · {rows.filter((r) => r.entityTypeId === et && r.categoryId === cat).length}</div>
                <div className="bulk-stages">
                  {pipe!.stages.map((s) => (
                    <button key={s.id} className={`bulk-stage ${stageId === s.id ? 'on' : ''} ${s.semantics === 'failure' ? 'danger' : ''}`} onClick={() => setStageId(s.id)}>
                      <StageBadge info={stageInfo(portal, s.id)} />{stageId === s.id && <Check size={14} />}
                    </button>
                  ))}
                </div>
              </div>
            ))}
            {progress !== null && <Progress value={progress} total={targets.length} />}
          </>
        )}
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- download
const isNum = (c: Col) => ['integer', 'double', 'money'].includes(c.type) || c.key === 'OPPORTUNITY';

/** Rows in the order they will be written: by group first when the view is grouped. */
function prepare(rows: Row[], cols: Col[], ctx: Ctx, groupCol: Col | undefined, nameLabel: string, numbered: boolean) {
  let list = rows;
  let useCols = cols;
  if (groupCol) {
    if (!cols.some((c) => c.key === groupCol.key)) useCols = [groupCol, ...cols];
    list = [...rows].sort((a, b) => text(a, groupCol, ctx).localeCompare(text(b, groupCol, ctx), 'mn'));
  }
  const table = toTable(list, useCols, ctx, nameLabel, numbered);
  const tones: Tone[][] = list.map((r) => [...(numbered ? ['none' as Tone] : []), 'none', ...useCols.map((c) => toneOf(text(r, c, ctx), c.type))]);
  const numeric = [...(numbered ? [true] : []), false, ...useCols.map(isNum)];
  return { table, tones, numeric };
}

export function copyRows(rows: Row[], cols: Col[], ctx: Ctx, nameLabel: string) {
  return toTsv(toTable(rows, cols, ctx, nameLabel));
}

export function ExportDialog({ title, rows, selected, cols, ctx, groupCol, onClose }: {
  title: string; rows: Row[]; selected: Row[]; cols: Col[]; ctx: Ctx; groupCol?: Col; onClose: () => void;
}) {
  const { t } = useT();
  const toast = useToast();
  const out = useExport();
  const [name, setName] = useState(title);
  const [scope, setScope] = useState<'all' | 'selected'>(selected.length ? 'selected' : 'all');
  const [numbered, setNumbered] = useState(true);
  const list = scope === 'selected' ? selected : rows;
  const date = new Date().toISOString().slice(0, 10);
  const file = `${name.replace(/[^\p{L}\d]+/gu, '-').replace(/^-|-$/g, '') || 'eduline'}-${date}`;
  const run = async (format: 'xlsx' | 'csv' | 'copy') => {
    const { table, tones, numeric } = prepare(list, cols, ctx, groupCol, t.cols.NAME, numbered);
    const ok = await out.run(name || title, format, list.length, async () => {
      if (format === 'xlsx') download(`${file}.xlsx`, buildXlsx({ title: name, table, tones, numeric, freezeCols: numbered ? 2 : 1 }, `${date} · ${t.rows(list.length)} · Eduline Team`), 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet');
      else if (format === 'csv') download(`${file}.csv`, toCsv(table), 'text/csv;charset=utf-8');
      else { try { await navigator.clipboard.writeText(toTsv(table)); } catch { throw new Error(t.copyFailed); } toast(t.rowsCopied(list.length)); }
    });
    if (ok) onClose();
  };
  return (
    <Modal title={t.download} onClose={onClose} size="md">
      <div className="stack">
        <label className="form-row"><span className="form-label">{t.listTitle}</span><input value={name} onChange={(e) => setName(e.target.value)} /></label>
        {selected.length > 0 && (
          <div className="seg-row">
            <button className={`chip ${scope === 'all' ? 'chip-on' : ''}`} onClick={() => setScope('all')}>{t.allShown(rows.length)}</button>
            <button className={`chip ${scope === 'selected' ? 'chip-on' : ''}`} onClick={() => setScope('selected')}>{t.onlySelected(selected.length)}</button>
          </div>
        )}
        <label className="switch"><input type="checkbox" checked={numbered} onChange={(e) => setNumbered(e.target.checked)} /><span />{t.numberRows}</label>
        <p className="muted small">{t.exportWhat(list.length, cols.length + 1)}{groupCol ? ` · ${t.groupedBy(groupCol.label)}` : ''}</p>
        <div className="export-choices">
          <button className="export-choice" onClick={() => run('xlsx')} disabled={!list.length}>
            <FileSpreadsheet size={22} /><b>Excel (.xlsx)</b><span>{t.xlsxHint}</span>
          </button>
          <button className="export-choice" onClick={() => run('copy')} disabled={!list.length}>
            <Copy size={22} /><b>{t.copyForSheets}</b><span>{t.copyHint}</span>
          </button>
          <button className="export-choice" onClick={() => run('csv')} disabled={!list.length}>
            <Download size={22} /><b>CSV</b><span>{t.csvHint}</span>
          </button>
        </div>
      </div>
    </Modal>
  );
}

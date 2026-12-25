import { isLate } from '../stageDays';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, ChevronRight, ChevronDown, ChevronUp, Check, PenLine } from 'lucide-react';
import { api, ApiError } from '../api';
import { isStageChanged, moveProblem, moveRecord } from '../moves';
import { useT } from '../i18n';
import { usePortal, useMe, useUsers, stageInfo, daysSince, pipelineName, pipelineShort, fieldDef, type Row } from '../lib';
import { Avatar, Callout, StageBadge, useToast, EmptyState, Modal, useMode } from './ui';
import { useOpenRecord, type Rec } from './RecordView';
import { FieldInput, FieldLabel, editable, useSuggestions, useWidget } from './Field';
import { nice } from '../../shared/text';
import { phaseOf } from '../../shared/flows';
import { PhaseTag } from './Phase';
import { isEmpty, nextStage, NO_NEXT_STAGES, pipelineOf, requiredAt } from '../../shared/portal';
import { entryRule, startValue, ASK_ALSO } from '../../shared/process';
import { todayForRecord } from '../../shared/milestones';
import { useUX } from '../uxText';
import { effectsOf, fieldNames, moveGaps } from '../nextStep';
import { useContractInfo } from './ContractInfo';
import { useSkips } from '../university';

/** One student per row: who, where they are, how long, and what to do. Click anywhere to open the side panel;
 *  for the keyboard and screen readers the student's name is the button, so the row's own buttons stay separate. */
/** The same student, whichever deal or smart-process item a row is. */
export const studentKey = (r: Row) => (r.contactId ? `c${r.contactId}` : r.parentId2 ? `d${r.parentId2}` : r.entityTypeId === 2 ? `d${r.id}` : r.key);
export const countStudents = (rows: Row[]) => new Set(rows.map(studentKey)).size;

export function WorkRow({ r, aside, action, showPipeline, below, also, sub, tag, note, showDays = () => true }: {
  r: Row; aside?: ReactNode; action?: ReactNode; showPipeline?: boolean; below?: ReactNode; also?: Row[];
  /** Replaces the pipeline/phase line under the name (e.g. what a caller asked about). */
  sub?: ReactNode;
  /** A small label next to the name, e.g. "New". */
  tag?: ReactNode;
  /** A short line under the stage, e.g. why this student needs attention. */
  note?: ReactNode;
  /** Whether "N days in this stage" means anything for this row (it doesn't for SPA items). */
  showDays?: (r: Row) => boolean;
}) {
  const { t } = useT();
  const portal = usePortal().data;
  const open = useOpenRecord();
  const [moreOpen, setMoreOpen] = useState(false);
  const info = stageInfo(portal, r.stageId);
  const d = daysSince(r.movedTime || r.updatedTime);
  const name = r.contact?.name || r.title;
  return (
    <li className="wrow-wrap">
      <div className="wrow" onClick={() => open(r)}>
        <Avatar name={name} size={36} />
        <div className="wrow-who">
          <span className="wrow-name-line"><button type="button" className="wrow-name" onClick={(e) => { e.stopPropagation(); open(r); }}>{name}</button>{tag}</span>
          <div className="wrow-sub">
            {r.contact?.phone && <span>{r.contact.phone}</span>}
            {sub !== undefined ? sub : showPipeline ? <span>{pipelineName(portal, r.entityTypeId, r.categoryId)}</span>
              : phaseOf(r.entityTypeId) ? <PhaseTag phase={phaseOf(r.entityTypeId)!} sub={r.entityTypeId !== 2 ? pipelineShort(portal, r.entityTypeId, r.categoryId) : undefined} />
                : r.entityTypeId !== 2 && <span className="wrow-tag">{pipelineShort(portal, r.entityTypeId, r.categoryId)}</span>}
            {sub === undefined && !r.contact?.phone && !showPipeline && r.entityTypeId === 2 && <span>{r.title}</span>}
          </div>
        </div>
        <div className="wrow-stage">
          <StageBadge info={info} showStep />
          {note ?? (showDays(r) && <span className={`wrow-days ${isLate(r.stageId, d) ? 'text-warning' : ''}`}>{t.days(d)}</span>)}
        </div>
        <div className="wrow-aside" onClick={(e) => { if (action === undefined) return; e.stopPropagation(); }}>{aside}</div>
        <div className="wrow-action" onClick={(e) => { if (action !== undefined) e.stopPropagation(); }}>{action ?? <ChevronRight size={18} className="muted" aria-hidden />}</div>
      </div>
      {below && <div className="wrow-below" onClick={(e) => e.stopPropagation()}>{below}</div>}
      {also && also.length > 0 && (
        <button type="button" className="wrow-more" aria-expanded={moreOpen} onClick={() => setMoreOpen(!moreOpen)}>
          {moreOpen ? <ChevronUp size={14} /> : <ChevronDown size={14} />} {moreOpen ? t.hideSteps : t.moreSteps(also.length)}
        </button>
      )}
      {also && also.length > 0 && moreOpen && (
        <ul className="wrow-also" aria-label={t.otherSteps(name)}>
          {also.map((x) => {
            const xi = stageInfo(portal, x.stageId);
            const xd = daysSince(x.movedTime || x.updatedTime);
            return (
              <li key={x.key} onClick={() => open(x)}>
                <button type="button" className="wrow-also-name" onClick={(e) => { e.stopPropagation(); open(x); }}>
                  {phaseOf(x.entityTypeId) ? <PhaseTag phase={phaseOf(x.entityTypeId)!} sub={x.entityTypeId !== 2 ? pipelineShort(portal, x.entityTypeId, x.categoryId) : undefined} />
                    : <span className="wrow-tag">{pipelineShort(portal, x.entityTypeId, x.categoryId)}</span>}
                </button>
                <StageBadge info={xi} showStep />
                <span className={`wrow-days ${isLate(x.stageId, xd) ? 'text-warning' : ''}`}>{showDays(x) ? t.days(xd) : ''}</span>
                <span className="wrow-also-next" onClick={(e) => e.stopPropagation()}><NextAction r={x} /></span>
              </li>
            );
          })}
        </ul>
      )}
    </li>
  );
}

/** A list of rows. With byStudent, each student is one row (their most urgent item, in the given order),
 *  with their other items listed underneath. */
export function WorkList({ rows, render, empty, limit = 50, byStudent }: { rows: Row[]; render: (r: Row, also?: Row[]) => ReactNode; empty?: ReactNode; limit?: number; byStudent?: boolean }) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  if (!rows.length) return <>{empty ?? <EmptyState />}</>;
  const groups: [Row, Row[]][] = [];
  if (byStudent) {
    const at = new Map<string, number>();
    for (const r of rows) {
      const k = studentKey(r);
      if (at.has(k)) groups[at.get(k)!][1].push(r);
      else { at.set(k, groups.length); groups.push([r, []]); }
    }
  } else for (const r of rows) groups.push([r, []]);
  const shown = all ? groups : groups.slice(0, limit);
  return (
    <>
      <ul className="wlist">{shown.map(([r, also]) => render(r, byStudent ? also : undefined))}</ul>
      {groups.length > shown.length && <button className="link-btn wlist-more" onClick={() => setAll(true)}>{t.showAll(groups.length)}</button>}
    </>
  );
}

/** Click once to arm, click again to do it. Fast for people who know what they want, safe against slips. */
export function ConfirmButton({ label, confirmLabel, onConfirm, tone = 'primary', busy, size = 'sm', ariaLabel, title }: {
  label: ReactNode; confirmLabel?: ReactNode; onConfirm: () => void; tone?: 'primary' | 'danger' | 'default' | 'soft'; busy?: boolean; size?: 'sm' | 'md'; ariaLabel?: string; title?: string;
}) {
  const { t } = useT();
  const [armed, setArmed] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const cls = armed ? (tone === 'danger' ? 'btn-danger' : 'btn-confirm') : tone === 'primary' ? 'btn-primary' : tone === 'danger' ? 'btn-danger-soft' : tone === 'soft' ? 'btn-soft' : '';
  return (
    <button type="button" className={`btn ${size === 'sm' ? 'btn-sm' : ''} ${cls} ${armed ? 'armed' : ''}`} disabled={busy}
      aria-label={ariaLabel} title={title}
      onClick={(e) => {
        e.stopPropagation();
        if (!armed) { setArmed(true); timer.current = window.setTimeout(() => setArmed(false), 4000); return; }
        window.clearTimeout(timer.current); setArmed(false); onConfirm();
      }}>
      {armed ? <>{confirmLabel ?? t.confirmShort} <Check size={14} /></> : label}
    </button>
  );
}

/** Who fills in what a record lacks: the person responsible for it, by name, or "you". */
function useWhoFills() {
  const { t } = useT();
  const me = useMe().data;
  const users = useUsers().data;
  return (r: Row) => (r.assignedById && r.assignedById === me?.persona.bitrixUserId ? t.youFill : t.whoFills(users?.find((u) => u.id === r.assignedById)?.name || ''));
}

function useMoveRow(r: Row) {
  const { t } = useT();
  const whoFills = useWhoFills();
  const portal = usePortal().data;
  const toast = useToast();
  const qc = useQueryClient();
  const open = useOpenRecord();
  const [busy, setBusy] = useState(false);
  const refused = (missing: string[]) => `${t.missingFields(fieldNames(portal, r.entityTypeId, missing, t.contractDetails))} ${whoFills(r)}`;
  const reload = () => { qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] }); qc.invalidateQueries({ queryKey: ['record', r.entityTypeId, r.id] }); };
  const move = async (stageId: string, fields: Record<string, unknown> = {}, from = r.stageId) => {
    setBusy(true);
    try {
      await moveRecord(r, from, stageId, fields);
      toast(t.moved(stageInfo(portal, stageId).name));
      reload();
    } catch (e) {
      if (e instanceof ApiError && e.data?.missing) { toast(refused(e.data.missing), 'error'); open(r); }
      else toast(moveProblem(e, portal, t), 'error');
      if (isStageChanged(e)) reload();
    }
    setBusy(false);
  };
  return { move, busy, refused };
}

/** A two-click stage move. If Bitrix24 needs more fields first, the side panel opens to fill them. */
export function QuickMove({ r, stageId, label, tone = 'primary' }: { r: Row; stageId: string; label: ReactNode; tone?: 'primary' | 'danger' | 'default' | 'soft' }) {
  const { move, busy } = useMoveRow(r);
  return <ConfirmButton label={label} tone={tone} busy={busy} onConfirm={() => move(stageId)} />;
}

/** A queue button that gives Bitrix24 the answer its own trigger for that stage waits for ("Төлсөн", the fee date,
 *  the Korean number) and moves the student with it, so the stage and the data agree and the robots that read those
 *  fields (e-mails, documents) see the right values. A list answer the button stands for is set at once (two clicks);
 *  a date, a number or an amount opens a small form first, with today's date filled in.
 *  `submit` replaces the plain stage move (D2 Korea's fee goes through its own route). */
/** Moving a student is never one click from a list: the button opens a short sheet that says where the student goes,
 *  asks for what the Bitrix24 trigger needs, and lists what the robots will do (e-mails cannot be taken back). */
export function StepMove({ r, stageId, label, tone = 'primary', submit, summary, confirmLabel, preset: given }: {
  r: Row; stageId: string; label: ReactNode; tone?: 'primary' | 'danger' | 'default' | 'soft';
  submit?: (fields: Record<string, unknown>) => Promise<unknown>;
  /** Shown above the fields, e.g. the amount and fee type an accountant checks */
  summary?: ReactNode;
  confirmLabel?: ReactNode;
  /** Values to send with the move (answers the list already knows) */
  preset?: Record<string, unknown>;
}) {
  const { t } = useT();
  const ux = useUX();
  const portal = usePortal().data;
  const { move, busy, refused } = useMoveRow(r);
  const whoFills = useWhoFills();
  const users = useUsers().data;
  const [open, setOpen] = useState(false);
  const [from, setFrom] = useState(r.stageId); // where the student was when the sheet opened; the list may reload under it
  const [draft, setDraft] = useState<Record<string, unknown>>({});
  const [sending, setSending] = useState(false);
  const toast = useToast();
  const qc = useQueryClient();
  const openRec = useOpenRecord();
  // Moving past a stage that doesn't apply to this student (Soongsil's property contract): Bitrix24 walks them
  // through it, so the answers asked are the ones that lead into it, never the other university's question.
  const skips = useSkips(portal)(r);
  const pipe = portal ? pipelineOf(portal, r.entityTypeId, r.categoryId) : undefined;
  const through = pipe ? nextStage(pipe, r.stageId) : undefined;
  const passesOver = !!through && skips.stages.has(through.id) && nextStage(pipe!, r.stageId, skips.stages)?.id === stageId;
  const rule = entryRule(portal, r.entityTypeId, passesOver ? through!.id : stageId, r.stageId);
  const def = (c: string) => fieldDef(portal, r.entityTypeId, c);
  const preset: Record<string, unknown> = { ...given };
  const ask: string[] = [];
  let blocked = false;
  for (const n of rule?.need || []) {
    if (skips.fields.has(n.code)) continue;
    if (!editable(def(n.code))) { blocked = true; continue; } // a file: only the record page can take it
    if (n.value !== undefined) preset[n.code] = startValue(n, def(n.code)?.type, todayForRecord(r));
    else ask.push(n.code);
  }
  const optional = blocked ? [] : (ASK_ALSO[stageId] || []).filter((c) => editable(def(c)) && !ask.includes(c));
  const go = async (fields: Record<string, unknown>) => {
    if (!submit) return move(stageId, fields, from);
    setSending(true);
    try {
      await submit(fields);
      toast(t.moved(stageInfo(portal, stageId).name));
      qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] }); qc.invalidateQueries({ queryKey: ['record', r.entityTypeId, r.id] });
    } catch (e) {
      if (e instanceof ApiError && e.data?.missing) { toast(refused(e.data.missing), 'error'); openRec(r); }
      else toast((e as Error).message, 'error');
    }
    setSending(false);
  };
  const fieldsToAsk = blocked ? [] : [...ask, ...optional];
  const start = () => {
    setDraft(Object.fromEntries(fieldsToAsk.map((c) => {
      const have = r.values?.[c];
      return [c, !isEmpty(have, def(c)?.type) ? have : startValue({ code: c }, def(c)?.type, todayForRecord(r))];
    })));
    setFrom(r.stageId);
    setOpen(true);
  };
  const left = ask.filter((c) => isEmpty(draft[c], def(c)?.type));
  // What the API would refuse the move for, read from the whole record while the sheet is open (a list row has only
  // its own columns). If it can't be read, the move is still offered and a refusal names the fields.
  const rec = useQuery({ queryKey: ['record', r.entityTypeId, r.id], enabled: open && !blocked, queryFn: () => api.get<Rec>(`/api/record/${r.entityTypeId}/${r.id}`) });
  const contract = useContractInfo(r.entityTypeId, r.id, open && !blocked ? stageId : undefined);
  const checking = !blocked && (rec.isLoading || (contract.left === null && !contract.error));
  const gaps = blocked ? [] : [
    ...(rec.data ? moveGaps(portal, rec.data, stageId, { ...preset, ...draft }, ask).map((c) => fieldNames(portal, r.entityTypeId, [c], t.contractDetails)) : []),
    ...(contract.info?.fields || []).filter((f) => !f.filled).map((f) => f.label),
  ];
  // Required, empty and not this person's to see (the accountant and the visa questions): said before the move is tried
  const unseen = (!blocked && rec.data?.hiddenMissing?.[stageId]) || [];
  const stuck = blocked || gaps.length > 0 || unseen.length > 0;
  const info = stageInfo(portal, stageId);
  const effects = effectsOf(stageId, info.stage?.semantics, ux);
  return (
    <>
      <button className={`btn btn-sm ${tone === 'primary' ? 'btn-primary' : tone === 'soft' ? 'btn-soft' : tone === 'danger' ? 'btn-danger-soft' : ''}`} disabled={busy || sending}
        onClick={(e) => { e.stopPropagation(); start(); }}>{label}</button>
      {open && (
        <Modal title={ux.sheetTitle(info.name)} onClose={() => setOpen(false)} size="sm"
          footer={<>
            <button className="btn" onClick={() => setOpen(false)}>{t.cancel}</button>
            {stuck ? <button className="btn btn-primary" onClick={() => { setOpen(false); openRec(r); }}>{ux.openCard}</button> : (
              <button className="btn btn-primary" disabled={busy || sending || checking || left.length > 0}
                onClick={async () => { setOpen(false); await go({ ...preset, ...Object.fromEntries(Object.entries(draft).filter(([c, v]) => ask.includes(c) || !isEmpty(v, def(c)?.type))) }); }}>
                {confirmLabel || ux.sheetYes}
              </button>
            )}
          </>}>
          <div className="stack sheet" onClick={(e) => e.stopPropagation()}>
            <p className="sheet-who"><b>{r.contact?.name || r.title}</b></p>
            {summary}
            {gaps.length > 0 && <Callout tone="warning">{t.missingFields([...new Set(gaps)].join(', '))} {whoFills(r)}</Callout>}
            {unseen.length > 0 && <Callout tone="warning">{t.hiddenMissing(unseen.length, unseen.map(nice).join(', '), users?.find((u) => u.id === r.assignedById)?.name || '')}</Callout>}
            {checking && <p className="muted small" role="status">{t.checkingFields}</p>}
            {fieldsToAsk.map((c) => {
              const d = def(c)!;
              return (
                <label key={c} className="form-row">
                  <span className="form-label"><FieldLabel et={r.entityTypeId} code={c} label={d.label} />{!ask.includes(c) && <span className="muted small"> · {t.optional}</span>}</span>
                  <FieldInput def={d} at={{ et: r.entityTypeId, code: c, category: r.categoryId }} value={draft[c]} autoFocus={c === ask[0]} onChange={(v) => setDraft((x) => ({ ...x, [c]: v }))} />
                </label>
              );
            })}
            {blocked && <p className="sheet-file">{ux.sheetFile}</p>}
            {!stuck && <div className="sheet-effects">
              <b>{ux.sheetAfter}</b>
              <ul>{effects.map((x) => <li key={x}>{x}</li>)}</ul>
              <p className="muted small">{ux.sheetNote}</p>
            </div>}
            <button type="button" className="link-btn small" onClick={() => { setOpen(false); openRec(r); }}>{ux.sheetCheckCard}</button>
          </div>
        </Modal>
      )}
    </>
  );
}

/** What the next step needs for a row, from the row's own values. */
export function useNext(r: Row) {
  const portal = usePortal().data;
  const pipe = portal ? pipelineOf(portal, r.entityTypeId, r.categoryId) : undefined;
  const current = pipe?.stages.find((s) => s.id === r.stageId);
  const skip = useSkips(portal)(r).stages;
  const next = pipe && current?.semantics === 'process' ? nextStage(pipe, r.stageId, skip) : undefined;
  const req = next && portal ? requiredAt(portal, r.entityTypeId, r.categoryId, next.id) : [];
  const known = !!r.values && req.every((c) => c in (r.values || {}) || !c.startsWith('UF_'));
  const missing = r.missing ?? (known ? req.filter((c) => c.startsWith('UF_') && isEmpty(r.values?.[c], fieldDef(portal, r.entityTypeId, c)?.type)) : undefined);
  const defs = Object.fromEntries((missing || []).map((c) => [c, fieldDef(portal, r.entityTypeId, c)]));
  const suggestions = useSuggestions(defs);
  const left = (missing || []).filter((c) => !(c in suggestions));
  return { next, missing, left, suggestions };
}

/** The next step as buttons: "→ next stage" when it's one click away, the few missing answers as buttons,
 *  or "fill N fields" which opens the side panel. */
export function NextAction({ r, compact, strong }: { r: Row; compact?: boolean; strong?: boolean }) {
  const { t } = useT();
  const ux = useUX();
  const { mode } = useMode();
  const open = useOpenRecord();
  const { next, missing, left, suggestions } = useNext(r);
  // Simple view: lists only open the card; moving a student happens there
  if (mode === 'simple' && !strong) return null;
  // A person decides what follows: the button only opens the card
  if (r.canEdit && NO_NEXT_STAGES.has(r.stageId)) return <button className={strong ? 'btn btn-primary' : 'btn btn-sm btn-ghost'} onClick={(e) => { e.stopPropagation(); open(r); }}>{ux.openCard}</button>;
  if (!r.canEdit || !next) return null;
  if (missing === undefined) return null;
  // The verb says it moves the student; the stage name alone read like a link
  const label = <><span className="next-verb">{t.moveVerb}</span> <ArrowRight size={14} /> <span className="next-name">{nice(next.name)}</span></>;
  if (left.length === 0) {
    return <StepMove r={r} stageId={next.id} preset={suggestions} label={compact ? <ArrowRight size={14} aria-label={t.moveTo(nice(next.name))} /> : label} tone={strong ? 'primary' : 'soft'} />;
  }
  return (
    <button className={strong ? 'btn btn-primary' : 'btn btn-sm btn-ghost btn-missing'} onClick={(e) => { e.stopPropagation(); open(r); }}>
      <PenLine size={14} /> {t.fieldsToFill(left.length)}
    </button>
  );
}

/** Missing answers that are yes/no or a few choices, answered right in the list. Shown only when every
 *  remaining answer is a button; otherwise the side panel is the better place. */
export function QuickFill({ r }: { r: Row }) {
  const { t } = useT();
  const simple = useMode().mode === 'simple';
  const portal = usePortal().data;
  const { left, next } = useNext(r);
  const toast = useToast();
  const qc = useQueryClient();
  const codes = left.slice(0, 3);
  const defs = codes.map((c) => fieldDef(portal, r.entityTypeId, c));
  const w0 = useWidget(defs[0]), w1 = useWidget(defs[1]), w2 = useWidget(defs[2]);
  const widgets = [w0, w1, w2].slice(0, codes.length);
  if (simple || !r.canEdit || !next || !codes.length || left.length > 3 || widgets.some((w) => w !== 'buttons')) return null;
  const save = async (code: string, v: unknown) => {
    try {
      await api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: { [code]: v } });
      toast(t.saved);
      qc.invalidateQueries({ queryKey: ['records'] }); qc.invalidateQueries({ queryKey: ['mywork'] });
    } catch (e) { toast((e as Error).message, 'error'); }
  };
  return (
    <div className="quickfill">
      <span className="quickfill-label">{t.toMoveTo(nice(next.name))}</span>
      {codes.map((c, i) => (
        <div key={c} className="quickfill-field">
          <span className="quickfill-name">{defs[i]!.label}</span>
          <FieldInput def={defs[i]!} at={{ et: r.entityTypeId, code: c, category: r.categoryId }} size="sm" value={r.values?.[c]} onChange={(v) => save(c, v)} />
        </div>
      ))}
    </div>
  );
}

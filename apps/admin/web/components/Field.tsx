import { useQueries } from '@tanstack/react-query';
import { useState } from 'react';
import { Plus, X } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { useUsers, useListOptions, usePortal, fieldDef, money } from '../lib';
import type { FieldDef } from '../../shared/portal';
import { essentialOf, type Essential } from '../fields';
import { useUX } from '../uxText';
import { SCORES, TESTS, formatScore, formatScores, isScoreField, pickerScores, scoreOf, type Score, type Test } from '../../shared/langScore';
import { widgetFor, isIntakeYear, isIntakeSeason, defaultIntake, pickable, type Widget, type FieldAt } from '../../shared/fieldmeta';

type Opt = { id: string; value: string };
const asArray = (v: unknown) => (Array.isArray(v) ? v : v === null || v === undefined || v === '' ? [] : [v]);

/** The options of a list-type field: its own items, or the Bitrix24 list it points at. */
export function useOptions(def?: FieldDef): { options: Opt[] | undefined; loading: boolean } {
  const q = useListOptions(def?.type === 'iblock_element' ? def.iblockId : undefined);
  if (def?.type === 'enumeration') return { options: def.items || [], loading: false };
  if (def?.type === 'iblock_element') return { options: q.data, loading: q.isLoading };
  return { options: undefined, loading: false };
}

export function useWidget(def?: FieldDef): Widget {
  const { options } = useOptions(def);
  return def ? widgetFor(def, options) : 'native';
}

/** A field's value, readable. */
export function FieldValue({ def, value }: { def?: FieldDef; value: unknown }) {
  const { t } = useT();
  const users = useUsers();
  const { options } = useOptions(def);
  const vals = asArray(value);
  if (!vals.length || (def?.type === 'boolean' && (value === 'N' || value === false || value === 0))) {
    return def?.type === 'boolean' ? <span className="muted">{t.no}</span> : <span className="muted">—</span>;
  }
  const one = (v: any, i: number) => {
    switch (def?.type) {
      case 'boolean': return t.yes;
      // A value its list no longer has (the option was deleted in Bitrix24) says so instead of a lasting "…"
      case 'enumeration': case 'iblock_element': return options?.find((x) => x.id === String(v))?.value ?? (def.type === 'iblock_element' && !options ? '…' : t.goneOption(String(v)));
      case 'employee': return users.data?.find((u) => u.id === Number(v))?.name ?? `#${v}`;
      case 'date': return String(v).slice(0, 10);
      case 'datetime': return String(v).replace('T', ' ').slice(0, 16);
      case 'money': return money(v);
      case 'file': return <span key={i}>{(v as { name?: string })?.name || t.file}</span>;
      case 'url': return <a key={i} href={String(v)} target="_blank" rel="noreferrer noopener" onClick={(e) => e.stopPropagation()}>{String(v).replace(/^https?:\/\/(www\.)?/, '').slice(0, 40)}</a>;
      case 'double': case 'integer': return /%/.test(def.label) ? `${v}%` : String(v);
      default: return typeof v === 'object' ? JSON.stringify(v) : String(v);
    }
  };
  return <span className="field-value">{vals.map((v, i) => <span key={i}>{i > 0 && ', '}{one(v, i)}</span>)}</span>;
}

/** The easiest input for the field: buttons for yes/no and short lists, a slider for score scales, a dropdown otherwise.
 *  `at` says which record the field is on, so options staff no longer pick there are left out (see PICK_RULES). */
export function FieldInput({ def, value, onChange, id, size, suggested, autoFocus, at }: {
  def: FieldDef; value: unknown; onChange: (v: unknown) => void; id?: string; size?: 'sm'; suggested?: unknown; autoFocus?: boolean; at?: FieldAt;
}) {
  const { t } = useT();
  const users = useUsers();
  const listed = useOptions(def);
  const options = pickable(listed.options, at, value);
  const loading = listed.loading;
  const widget = widgetFor(def, options);
  const single = Array.isArray(value) ? value[0] : value;
  const set = (v: unknown) => onChange(def.multiple ? (v === '' || v === null ? [] : [v]) : v);
  const isOn = (x: unknown) => x === 'Y' || x === true || x === '1';

  // "Хэлний оноо": a test and its score, saved as "TOPIK 3" so it can be grouped and filtered
  if (def.type === 'string' && isScoreField(at?.code)) return <ScoreInput id={id} value={single} onChange={set} autoFocus={autoFocus} />;

  if (widget === 'buttons') {
    const opts: Opt[] = def.type === 'boolean' ? [{ id: 'Y', value: t.yes }, { id: 'N', value: t.no }] : options || [];
    const cur = def.type === 'boolean' ? (single === undefined || single === null || single === '' ? null : isOn(single) ? 'Y' : 'N') : single === null || single === undefined ? null : String(single);
    return (
      <div className={`choice ${size === 'sm' ? 'choice-sm' : ''}`} role="radiogroup" id={id}>
        {opts.map((o) => (
          <button key={o.id} type="button" role="radio" aria-checked={cur === o.id}
            className={`choice-btn ${cur === o.id ? 'on' : ''} ${cur === null && suggested !== undefined && String(suggested) === o.id ? 'suggested' : ''}`}
            onClick={(e) => { e.stopPropagation(); set(cur === o.id && def.type !== 'boolean' ? '' : o.id); }}>
            {o.value}
          </button>
        ))}
      </div>
    );
  }

  if (widget === 'slider') {
    const opts = [...(options || [])].sort((a, b) => parseFloat(a.value.replace(',', '.')) - parseFloat(b.value.replace(',', '.')));
    const idx = opts.findIndex((o) => o.id === String(single));
    return (
      <div className="slider" id={id}>
        <input type="range" min={0} max={opts.length - 1} step={1} value={idx < 0 ? 0 : idx} className={idx < 0 ? 'slider-empty' : ''} autoFocus={autoFocus}
          onChange={(e) => set(opts[Number(e.target.value)].id)} aria-valuetext={idx < 0 ? '—' : opts[idx].value} />
        <span className="slider-value">{idx < 0 ? '—' : opts[idx].value}</span>
        {idx >= 0 && <button type="button" className="icon-btn icon-btn-xs" onClick={() => set('')} aria-label={t.remove}><X size={13} /></button>}
        <div className="slider-ticks">{opts.map((o, i) => <span key={o.id} style={{ left: `${(i / (opts.length - 1)) * 100}%` }}>{i % 2 === 0 ? o.value : ''}</span>)}</div>
      </div>
    );
  }

  if (widget === 'percent') {
    const n = single === null || single === undefined || single === '' ? null : Number(single);
    return (
      <div className="slider slider-percent" id={id}>
        <input type="range" min={0} max={100} step={5} value={n ?? 0} className={n === null ? 'slider-empty' : ''} autoFocus={autoFocus}
          onChange={(e) => set(Number(e.target.value))} aria-valuetext={n === null ? '—' : `${n}%`} />
        <span className="slider-value">{n === null ? '—' : `${n}%`}</span>
        {n !== null && <button type="button" className="icon-btn icon-btn-xs" onClick={() => set('')} aria-label={t.remove}><X size={13} /></button>}
        <div className="slider-ticks">{[0, 25, 50, 75, 100].map((x) => <span key={x} style={{ left: `${x}%` }}>{x}%</span>)}</div>
      </div>
    );
  }

  if (widget === 'chips') {
    const cur = asArray(value).map(String);
    return (
      <div className="choice choice-wrap" id={id}>
        {(options || []).map((o) => (
          <button key={o.id} type="button" className={`choice-btn ${cur.includes(o.id) ? 'on' : ''}`}
            onClick={() => onChange(cur.includes(o.id) ? cur.filter((x) => x !== o.id) : [...cur, o.id])}>{o.value}</button>
        ))}
      </div>
    );
  }

  switch (def.type) {
    case 'enumeration':
    case 'iblock_element':
      return (
        <select id={id} autoFocus={autoFocus} value={single === null || single === undefined ? '' : String(single)} onChange={(e) => set(e.target.value)}>
          <option value="">{loading ? '…' : '—'}</option>
          {(options || []).map((o) => <option key={o.id} value={o.id}>{o.value}</option>)}
        </select>
      );
    case 'employee':
      return (
        <select id={id} autoFocus={autoFocus} value={single ? String(single) : ''} onChange={(e) => set(e.target.value ? Number(e.target.value) : '')}>
          <option value="">—</option>
          {(users.data || []).map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}
        </select>
      );
    case 'date':
      return <input id={id} autoFocus={autoFocus} type="date" value={single ? String(single).slice(0, 10) : ''} onChange={(e) => set(e.target.value)} />;
    case 'datetime':
      return <input id={id} autoFocus={autoFocus} type="datetime-local" value={single ? String(single).slice(0, 16) : ''} onChange={(e) => set(e.target.value)} />;
    case 'integer':
    case 'double':
      return <input id={id} autoFocus={autoFocus} type="number" step={def.type === 'double' ? 'any' : 1} value={single ?? ''} onChange={(e) => set(e.target.value === '' ? '' : Number(e.target.value))} />;
    case 'text':
      return <textarea id={id} autoFocus={autoFocus} rows={3} value={String(single ?? '')} onChange={(e) => set(e.target.value)} />;
    case 'string':
    case 'url':
    case 'money':
      return <input id={id} autoFocus={autoFocus} type="text" value={String(single ?? '')} onChange={(e) => set(e.target.value)} />;
    default:
      return null;
  }
}

export const editable = (def?: FieldDef) => !!def && !def.readonly && ['boolean', 'enumeration', 'iblock_element', 'employee', 'date', 'datetime', 'integer', 'double', 'text', 'string', 'url', 'money'].includes(def.type);

/** Values we can fill in for people: the intake year and season everyone is applying for. */
export function useSuggestions(defs: Record<string, FieldDef | undefined>): Record<string, string> {
  const codes = Object.keys(defs).filter((c) => defs[c] && (isIntakeYear(defs[c]!.label) || isIntakeSeason(defs[c]!.label)));
  const ids = [...new Set(codes.map((c) => defs[c]!.iblockId).filter(Boolean))] as number[];
  const qs = useQueries({ queries: ids.map((id) => ({ queryKey: ['list-options', id], staleTime: 3600_000, queryFn: () => api.get<Opt[]>(`/api/list-options/${id}`) })) });
  const intake = defaultIntake();
  const out: Record<string, string> = {};
  for (const c of codes) {
    const d = defs[c]!;
    const opts = d.type === 'enumeration' ? d.items || [] : qs[ids.indexOf(d.iblockId!)]?.data || [];
    const want = isIntakeYear(d.label) ? intake.year : intake.season;
    const hit = opts.find((o) => o.value.trim().toLowerCase().startsWith(want.toLowerCase()));
    if (hit) out[c] = hit.id;
  }
  return out;
}

/** A small diamond: this field must be filled in at some stage of the student's journey. */
export function EssentialMark({ info }: { info: Essential }) {
  const { t } = useT();
  return <span className="ess" style={{ '--ess-stage': info.color } as React.CSSProperties} title={t.essentialFrom(info.stage)} aria-label={t.essentialFrom(info.stage)} role="img" />;
}

/** A field's name, with the essential mark when the journey requires it somewhere. */
export function FieldLabel({ et, code, label }: { et: number; code: string; label?: string }) {
  const portal = usePortal().data;
  const e = essentialOf(portal, et, code);
  const def = code.startsWith('PARENT.') ? fieldDef(portal, 2, code.slice(7)) : fieldDef(portal, et, code);
  return <span className={`flabel ${e ? 'flabel-ess' : ''}`}>{e && <EssentialMark info={e} />}<span>{label ?? def?.label ?? code}</span></span>;
}

/** The language score as one or more test-and-score rows. "Бусад" keeps whatever is typed (another test, or text the
 *  picker can't read), so nothing already written is lost. Every change saves the whole text in the one format. */
function ScoreInput({ id, value, onChange, autoFocus }: { id?: string; value: unknown; onChange: (v: string) => void; autoFocus?: boolean }) {
  const ux = useUX();
  const [rows, setRows] = useState<Score[]>(() => {
    const list = pickerScores(value);
    return list.length ? list : [{ test: 'TOPIK', score: '' }];
  });
  const save = (next: Score[]) => {
    setRows(next);
    onChange(formatScores(next.filter((x) => x.score.trim() && (!x.test || scoreOf(x.test, x.score)))));
  };
  const put = (i: number, x: Partial<Score>) => save(rows.map((r, j) => (j === i ? { ...r, ...x } : r)));
  return (
    <div className="score-input" id={id}>
      {rows.map((r, i) => (
        <div className="score-row" key={i}>
          <select aria-label={ux.scoreTest} autoFocus={autoFocus && i === 0} value={r.test}
            onChange={(e) => {
              const test = e.target.value as Test | '';
              // To "Бусад" the score goes along as text; another test starts with no score
              put(i, { test, score: !test ? (r.test && r.score ? formatScore(r) : r.score) : '' });
            }}>
            {TESTS.map((t) => <option key={t} value={t}>{t}</option>)}
            <option value="">{ux.scoreOther}</option>
          </select>
          {r.test && SCORES[r.test] ? (
            <select aria-label={ux.scoreValue} value={r.score} onChange={(e) => put(i, { score: e.target.value })}>
              <option value="">—</option>
              {SCORES[r.test]!.map((x) => <option key={x} value={x}>{x}</option>)}
            </select>
          ) : r.test ? (
            <input aria-label={ux.scoreValue} type="number" min={0} max={120} step={1} value={r.score} onChange={(e) => put(i, { score: e.target.value })} />
          ) : (
            <input aria-label={ux.scoreValue} type="text" value={r.score} placeholder={ux.scoreOtherHint} onChange={(e) => put(i, { score: e.target.value })} />
          )}
          <button type="button" className="icon-btn icon-btn-xs" aria-label={ux.scoreRemove}
            onClick={() => save(rows.length > 1 ? rows.filter((_, j) => j !== i) : [{ test: 'TOPIK', score: '' }])}><X size={13} /></button>
        </div>
      ))}
      <button type="button" className="btn btn-ghost btn-sm score-add" onClick={() => setRows([...rows, { test: 'IELTS', score: '' }])}><Plus size={14} /> {ux.scoreAdd}</button>
    </div>
  );
}

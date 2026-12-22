// The colour rules' small builder: a list of rules read as sentences, and one form to add or change a rule.
import { useMemo, useState } from 'react';
import { ArrowDown, ArrowUp, Check, Lock, Paintbrush, Pencil, Plus, Trash2 } from 'lucide-react';
import { Modal } from '../components/ui';
import { usePrefs } from '../prefs/store';
import type { ColourRule, RuleOp } from '../prefs/data';
import { usePortal, useUsers, type Me } from '../lib';
import { BASIC, colInfo, CONTACT_BASIC, useOptions, visibleContactFields, visibleFields, type Col, type Dataset } from '../sheet';
import { pipelineOf } from '../../shared/portal';
import { nice } from '../../shared/text';
import { useT } from '../i18n';
import { cleanRules, isDateType, isPick, MAX_RULES, needsWord, ruleOps } from './rules';
import { newId, step } from './clean';
import { Swatches, tintStyle } from './MarkButtons';
import { useDT } from './text';

const label = (c: Col) => c.label.replace(/[⭐❤️]/gu, '').trim();

/** The values a list-like column can hold, by name. */
function useChoices(col: Col | undefined, dataset: Dataset) {
  const { t } = useT();
  const portal = usePortal().data;
  const users = useUsers().data;
  const opts = useOptions(col ? [col] : [])[col?.def?.iblockId || 0];
  return useMemo((): { id: string; label: string }[] => {
    if (!col) return [];
    if (col.type === 'stage') return col.parent ? (portal?.pipelines || []).filter((p) => p.entityTypeId === 2).flatMap((p) => p.stages.map((s) => ({ id: s.id, label: `${nice(p.name)}: ${nice(s.name)}` })))
      : dataset.categoryIds.flatMap((c) => { const p = portal && pipelineOf(portal, dataset.entityTypeId, c); return (p?.stages || []).map((s) => ({ id: s.id, label: dataset.categoryIds.length > 1 ? `${nice(p!.name)}: ${nice(s.name)}` : nice(s.name) })); });
    if (col.type === 'pipeline') return dataset.categoryIds.map((c) => ({ id: `${dataset.entityTypeId}:${c}`, label: nice((portal && pipelineOf(portal, dataset.entityTypeId, c)?.name) || String(c)) }));
    if (col.type === 'employee') return [{ id: 'me', label: t.me }, ...(users || []).map((u) => ({ id: String(u.id), label: u.name }))];
    if (col.type === 'enumeration') return (col.def?.items || []).map((i) => ({ id: i.id, label: i.value }));
    if (col.type === 'iblock_element') return [...(opts || new Map<string, string>()).entries()].map(([id, name]) => ({ id, label: name }));
    return [];
  }, [col, dataset, portal, users, opts, t.me]);
}

function Sentence({ rule, col, dataset }: { rule: ColourRule; col: Col; dataset: Dataset }) {
  const t = useDT();
  const choices = useChoices(isPick(col.type) ? col : undefined, dataset);
  const word = needsWord(rule.op) ? (isPick(col.type) ? choices.find((c) => c.id === rule.value)?.label ?? rule.value : rule.value) || '' : '';
  return <span className="rule-text"><b>{label(col)}</b> {t.ruleSays(rule.op, word, isDateType(col.type))}</span>;
}

export function ColourRulesModal({ me, dataset, shown = [], onClose }: { me: Me; dataset: Dataset; shown?: string[]; onClose: () => void }) {
  const t = useDT();
  const { t: ui } = useT();
  const portal = usePortal().data;
  const [data, set] = usePrefs('data');
  const rules = cleanRules(data.rules);
  const [draft, setDraft] = useState<Partial<ColourRule> | null>(null);
  const et = dataset.entityTypeId;
  // Only columns this person may see, the ones on screen first
  const all = useMemo(() => {
    const keys = [...BASIC, ...visibleFields(portal, me, et).map(([c]) => c), ...CONTACT_BASIC, ...visibleContactFields(portal, me).map(([c]) => `CONTACT.${c}`), ...(et === 2 ? [] : visibleFields(portal, me, 2).map(([c]) => `PARENT.${c}`))];
    return [...new Set(keys)].map((k) => colInfo(portal, et, k, ui.cols));
  }, [portal, me, et, ui.cols]);
  const byKey = new Map(all.map((c) => [c.key, c]));
  const save = (next: ColourRule[]) => set({ rules: next.length ? next : undefined });
  const first = all.filter((c) => shown.includes(c.key));
  const rest = all.filter((c) => !shown.includes(c.key));
  return (
    <Modal title={t.rulesTitle} onClose={onClose} size="md" footer={<button type="button" className="btn btn-primary" onClick={onClose}><Check size={15} /> {t.done}</button>}>
      <div className="stack rules">
        <p className="muted">{t.rulesHint}</p>
        {rules.length > 0 && (
          <ol className="rule-list">
            {rules.map((r, i) => {
              const col = byKey.get(r.col);
              return (
                <li key={r.id} style={tintStyle(r.tint)}>
                  <i className="rule-dot" aria-hidden />
                  {col ? <Sentence rule={r} col={col} dataset={dataset} /> : <span className="rule-text muted">{t.ruleElsewhere}</span>}
                  <small>{r.scope === 'row' ? t.wholeRow : t.oneCell}</small>
                  <button type="button" className="icon-btn icon-btn-xs" disabled={i === 0} onClick={() => save(step(rules, i, -1))} aria-label={t.up} title={t.up}><ArrowUp size={13} /></button>
                  <button type="button" className="icon-btn icon-btn-xs" disabled={i === rules.length - 1} onClick={() => save(step(rules, i, 1))} aria-label={t.down} title={t.down}><ArrowDown size={13} /></button>
                  <button type="button" className="icon-btn icon-btn-xs" disabled={!col} onClick={() => setDraft(r)} aria-label={t.edit} title={t.edit}><Pencil size={13} /></button>
                  <button type="button" className="icon-btn icon-btn-xs" onClick={() => { save(rules.filter((x) => x.id !== r.id)); setDraft(null); }} aria-label={t.del} title={t.del}><Trash2 size={13} /></button>
                </li>
              );
            })}
          </ol>
        )}
        {draft ? <RuleForm key={draft.id || 'new'} draft={draft} first={first} rest={rest} dataset={dataset} onCancel={() => setDraft(null)}
          onSave={(r) => { save(rules.some((x) => x.id === r.id) ? rules.map((x) => (x.id === r.id ? r : x)) : [...rules, r]); setDraft(null); }} />
          : rules.length < MAX_RULES ? <button type="button" className={`btn ${rules.length ? '' : 'btn-primary'}`} onClick={() => setDraft({ tint: 'yellow', scope: 'row' })}><Plus size={15} /> {t.ruleAdd}</button>
            : <p className="muted small">{t.rulesFull(MAX_RULES)}</p>}
        <p className="only-me"><Lock size={12} aria-hidden /> {t.onlyYou}</p>
      </div>
    </Modal>
  );
}

function RuleForm({ draft, first, rest, dataset, onSave, onCancel }: { draft: Partial<ColourRule>; first: Col[]; rest: Col[]; dataset: Dataset; onSave: (r: ColourRule) => void; onCancel: () => void }) {
  const t = useDT();
  const all = [...first, ...rest];
  const [key, setKey] = useState(draft.col || all[0]?.key || '');
  const col = all.find((c) => c.key === key);
  const ops = ruleOps(col?.type || 'string');
  const [op, setOp] = useState<RuleOp>(draft.op && ops.includes(draft.op) ? draft.op : ops[0]);
  const [value, setValue] = useState(draft.value || '');
  const [tint, setTint] = useState(draft.tint || 'yellow');
  const [scope, setScope] = useState(draft.scope || 'row');
  const choices = useChoices(col, dataset);
  const pick = !!col && isPick(col.type) && op === 'is';
  const date = !!col && isDateType(col.type);
  const number = op === 'within' || op === 'more' || op === 'less';
  const word = needsWord(op);
  const ready = !!col && (!word || (value.trim() !== '' && (!number || !Number.isNaN(Number(value))) && (!pick || choices.some((c) => c.id === value))));
  const option = (c: Col) => <option key={c.key} value={c.key}>{label(c)}</option>;
  return (
    <form className="rule-form" onSubmit={(e) => { e.preventDefault(); if (ready) onSave({ id: draft.id || newId(), col: key, op, value: word ? value.trim() : undefined, tint, scope }); }}>
      <label className="form-row"><span className="form-label">{t.ruleWhen}</span>
        <select autoFocus value={key} onChange={(e) => { const c = all.find((x) => x.key === e.target.value); setKey(e.target.value); setOp(ruleOps(c?.type || 'string')[0]); setValue(''); }}>
          {first.length > 0 && <optgroup label={t.colsShown}>{first.map(option)}</optgroup>}
          <optgroup label={first.length ? t.colsOther : t.colsAll}>{rest.map(option)}</optgroup>
        </select>
      </label>
      <div className="rule-two">
        <label className="form-row"><span className="form-label">{t.ruleIf}</span>
          <select value={op} onChange={(e) => { setOp(e.target.value as RuleOp); setValue(''); }}>{ops.map((o) => <option key={o} value={o}>{t.ruleOp(o, date)}</option>)}</select>
        </label>
        {word && (
          <label className="form-row"><span className="form-label">{date ? t.ruleDays : t.ruleValue}</span>
            {pick ? <select value={value} onChange={(e) => setValue(e.target.value)}><option value="">{t.choose}</option>{choices.map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}</select>
              : <input type={number || (op === 'is' && ['integer', 'double', 'money'].includes(col?.type || '')) ? 'number' : 'text'} min={date ? 0 : undefined} step="any" value={value} maxLength={80} onChange={(e) => setValue(e.target.value)} />}
          </label>
        )}
      </div>
      <div className="rule-two">
        <div className="form-row"><span className="form-label">{t.colour}</span><Swatches label={t.colour} value={tint} onChange={setTint} /></div>
        <div className="form-row"><span className="form-label">{t.ruleWhere}</span>
          <span className="cz-pick" role="radiogroup" aria-label={t.ruleWhere}>{(['row', 'cell'] as const).map((s) => <button key={s} type="button" role="radio" aria-checked={scope === s} className={scope === s ? 'on' : ''} onClick={() => setScope(s)}>{s === 'row' ? t.wholeRow : t.oneCell}</button>)}</span>
        </div>
      </div>
      <div className={`rule-preview tint-${tint}`} data-scope={scope} aria-hidden><span><Paintbrush size={13} /> {t.preview}</span><span>{col ? label(col) : ''}</span><span>…</span></div>
      <div className="rule-foot"><button type="button" className="btn" onClick={onCancel}>{t.cancel}</button><button type="submit" className="btn btn-primary" disabled={!ready}><Check size={15} /> {t.ruleSave}</button></div>
    </form>
  );
}

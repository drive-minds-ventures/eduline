import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  Search, X, Check, ArrowUp, ArrowDown, List, ToggleLeft, Calendar, Hash, Type, User, Flag, Link2, MousePointerClick, Rows3, Layers,
} from 'lucide-react';
import { useT } from '../i18n';
import { Modal, Segmented } from './ui';
import { fieldGroups, firstRequired, fieldColor, essentialOf, type FieldGroup } from '../fields';
import { EssentialMark } from './Field';
import { colInfo, type Col, type Dataset } from '../sheet';
import type { Me } from '../lib';
import type { Portal } from '../../shared/portal';
import type { Cond } from '../../shared/presets';
import { useRemembered } from '../data/remember';

const TYPE_ICON: Record<string, typeof List> = {
  enumeration: List, iblock_element: List, crm_status: List, boolean: ToggleLeft, date: Calendar, datetime: Calendar,
  integer: Hash, double: Hash, money: Hash, employee: User, stage: Flag, pipeline: Flag, url: Link2,
};
export const typeIcon = (type: string) => TYPE_ICON[type] || Type;

const GROUPABLE = ['stage', 'employee', 'enumeration', 'iblock_element', 'boolean', 'pipeline', 'crm_status'];

type Props = {
  me: Me; portal?: Portal; dataset: Dataset; onClose: () => void;
} & (
  | { mode: 'filter'; renderEditor: (col: Col, done: () => void) => ReactNode }
  | { mode: 'columns'; columns: string[]; onColumns: (c: string[]) => void }
  | { mode: 'group'; groupBy?: string; onGroup: (k?: string) => void }
);

// Where the choice was kept before it followed the person to other computers
const OLD_LAYOUT = (() => { try { return JSON.parse(localStorage.getItem('et_field_layout') || '') === 'topic' ? 'topic' : 'stage'; } catch { return 'stage'; } })();

/** A large, colour-coded picker of every field, grouped by the stage that needs it or by topic. */
export function FieldBrowser(p: Props) {
  const { t, lang } = useT();
  const [layout, setLayout] = useRemembered<'stage' | 'topic'>('fields/layout', OLD_LAYOUT, { valid: (v) => v === 'stage' || v === 'topic' });
  const [q, setQ] = useState('');
  const [picked, setPicked] = useState<Col | null>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const et = p.dataset.entityTypeId;
  const groups = useMemo(() => fieldGroups({ portal: p.portal, me: p.me, dataset: p.dataset, mode: layout, lang, t }), [p.portal, p.me, p.dataset, layout, lang, t]);
  const required = useMemo(() => firstRequired(p.portal, p.dataset), [p.portal, p.dataset]);
  const needle = q.trim().toLowerCase();
  const keep = (g: FieldGroup, sub: string, c: Col) => (!needle || c.label.toLowerCase().includes(needle) || g.label.toLowerCase().includes(needle) || sub.toLowerCase().includes(needle))
    && (p.mode !== 'group' || GROUPABLE.includes(c.type));
  const shown: FieldGroup[] = groups.map((g) => {
    const subs = g.subs.map((sg) => ({ ...sg, cols: sg.cols.filter((c) => keep(g, sg.label, c)) })).filter((sg) => sg.cols.length);
    return { ...g, subs, cols: subs.flatMap((sg) => sg.cols) };
  }).filter((g) => g.cols.length);
  const total = shown.reduce((n, g) => n + g.cols.length, 0);

  const selected = p.mode === 'columns' ? p.columns : p.mode === 'group' ? (p.groupBy ? [p.groupBy] : []) : picked ? [picked.key] : [];
  const pick = (c: Col) => {
    if (p.mode === 'filter') setPicked(c);
    else if (p.mode === 'columns') p.onColumns(p.columns.includes(c.key) ? p.columns.filter((k) => k !== c.key) : [...p.columns, c.key]);
    else { p.onGroup(c.key); p.onClose(); }
  };
  useEffect(() => { bodyRef.current?.scrollTo({ top: 0 }); }, [needle, layout]);

  const title = p.mode === 'filter' ? t.addFilter : p.mode === 'columns' ? t.chooseColumns : t.groupBy;
  const sections: Record<FieldGroup['section'], string> = { basic: '', required: t.requiredSection, optional: layout === 'stage' ? t.optionalFields : t.byTopic, parent: t.groupParent };
  let lastSection = '';

  return (
    <Modal title={title} onClose={p.onClose} size="xl"
      footer={p.mode === 'columns' ? <button className="btn btn-primary" onClick={p.onClose}><Check size={15} /> {t.done}</button> : undefined}>
      <div className="fb">
        <div className="fb-top">
          <div className="fb-search"><Search size={17} /><input autoFocus value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.findField}
            onKeyDown={(e) => { if (e.key === 'Enter' && shown[0]?.cols[0]) pick(shown[0].cols[0]); }} />{q && <button className="icon-btn icon-btn-xs" onClick={() => setQ('')}><X size={14} /></button>}</div>
          <Segmented value={layout} onChange={setLayout} options={[
            { value: 'stage', label: <><Layers size={14} /> {t.byStage}</>, title: t.byStageHint },
            { value: 'topic', label: <><Rows3 size={14} /> {t.byTopic}</>, title: t.byTopicHint },
          ]} />
          <span className="legend-ess"><span className="ess" /> {t.essentialLegend}</span>
          <span className="muted small tnum">{total}</span>
        </div>
        <div className="fb-body">
          <nav className="fb-nav">
            {shown.map((g) => {
              const head = g.section !== lastSection && sections[g.section] ? (lastSection = g.section, <div key={`s-${g.id}`} className="fb-nav-section">{sections[g.section]}</div>) : (lastSection = g.section, null);
              return [head, (
                <button key={g.id} className="fb-nav-item" onClick={() => document.getElementById(`fbg-${g.id}`)?.scrollIntoView({ block: 'start', behavior: 'smooth' })}>
                  <span className="fb-dot" style={{ background: g.color }} /><span className="fb-nav-label">{g.label}</span><span className="fb-nav-n">{g.cols.length}</span>
                </button>
              )];
            })}
          </nav>
          <div className="fb-fields" ref={bodyRef}>
            {shown.length === 0 && <p className="muted">{t.noResults}</p>}
            {shown.map((g) => (
              <section key={g.id} id={`fbg-${g.id}`} className="fb-group" style={{ '--gc': g.color } as React.CSSProperties}>
                <header className="fb-group-head">
                  <span className="fb-group-bar" />
                  <h3>{g.section === 'required' ? t.requiredFrom(g.label) : g.label}</h3>
                  {g.hint && <span className="fb-group-hint">{g.hint}</span>}
                  <span className="fb-nav-n">{g.cols.length}</span>
                </header>
                {g.subs.map((sg) => {
                  const tiles = (
                    <div className="fb-tiles">
                      {sg.cols.map((c) => {
                        const Icon = typeIcon(c.type);
                        const on = selected.includes(c.key);
                        const req = layout === 'topic' ? required.get(c.key) : undefined;
                        const ess = essentialOf(p.portal, et, c.key);
                        const n = c.def?.items?.length;
                        return (
                          <button key={c.key} className={`fb-tile ${on ? 'on' : ''} ${ess ? 'fb-tile-ess' : ''}`} onClick={() => pick(c)} title={c.label}>
                            <span className="fb-tile-icon"><Icon size={15} /></span>
                            <span className="fb-tile-text">
                              <span className="fb-tile-label">{ess && <EssentialMark info={ess} />}{c.label.replace(/^(Хэлцэл|Deals) · /, '')}</span>
                              <span className="fb-tile-meta">
                                {n ? t.nOptions(n) : t.types[c.type] || ''}
                                {req && <span className="fb-req" style={{ '--sc': req.color } as React.CSSProperties}>{t.fromStage(req.name)}</span>}
                              </span>
                            </span>
                            {p.mode !== 'filter' && <span className={`fb-check ${on ? 'on' : ''}`}>{on && <Check size={13} strokeWidth={3} />}</span>}
                          </button>
                        );
                      })}
                    </div>
                  );
                  if (!sg.label) return <div key={sg.id}>{tiles}</div>;
                  return (
                    <div key={sg.id} className={`fb-sub ${sg.n !== undefined ? 'fb-sub-card' : ''}`} style={sg.color ? { '--sg': sg.color } as React.CSSProperties : undefined}>
                      <div className="fb-sub-head">
                        {sg.n !== undefined ? <span className="fb-sub-n">{sg.n}</span> : sg.color ? <span className="fb-dot" style={{ background: sg.color }} /> : null}
                        <span>{sg.label}</span><span className="fb-sub-count">{sg.cols.length}</span>
                      </div>
                      {tiles}
                    </div>
                  );
                })}
              </section>
            ))}
          </div>
          <aside className="fb-side">
            {p.mode === 'filter' && (picked ? p.renderEditor(picked, p.onClose) : (
              <div className="fb-empty"><MousePointerClick size={26} /><b>{t.pickAField}</b><span>{t.pickAFieldHint}</span></div>
            ))}
            {p.mode === 'columns' && (
              <div className="fb-cols">
                <div className="fb-side-title">{t.shown} <span className="fb-nav-n">{p.columns.length}</span></div>
                {p.columns.length === 0 && <p className="muted small">{t.pickAFieldHint}</p>}
                <ol>
                  {p.columns.map((k, i) => {
                    const c = colInfo(p.portal, et, k, t.cols);
                    const move = (d: number) => { const arr = [...p.columns]; const [x] = arr.splice(i, 1); arr.splice(i + d, 0, x); p.onColumns(arr); };
                    return (
                      <li key={k} className="fb-col">
                        <span className="fb-dot" style={{ background: fieldColor(p.portal, et, k) }} />
                        <span className="fb-col-label">{essentialOf(p.portal, et, k) && <EssentialMark info={essentialOf(p.portal, et, k)!} />}{c.label}</span>
                        <button className="icon-btn icon-btn-xs" disabled={i === 0} onClick={() => move(-1)} aria-label={t.moveUp}><ArrowUp size={13} /></button>
                        <button className="icon-btn icon-btn-xs" disabled={i === p.columns.length - 1} onClick={() => move(1)} aria-label={t.moveDown}><ArrowDown size={13} /></button>
                        <button className="icon-btn icon-btn-xs" onClick={() => p.onColumns(p.columns.filter((x) => x !== k))} aria-label={t.remove}><X size={13} /></button>
                      </li>
                    );
                  })}
                </ol>
              </div>
            )}
            {p.mode === 'group' && (
              <div className="fb-cols">
                <div className="fb-side-title">{t.groupBy}</div>
                <p className="muted small">{t.groupHint}</p>
                <button className={`fb-tile ${!p.groupBy ? 'on' : ''}`} onClick={() => { p.onGroup(undefined); p.onClose(); }}>
                  <span className="fb-tile-icon"><X size={15} /></span><span className="fb-tile-text"><span className="fb-tile-label">{t.noGroup}</span></span>
                </button>
              </div>
            )}
          </aside>
        </div>
      </div>
    </Modal>
  );
}

export type { Cond };

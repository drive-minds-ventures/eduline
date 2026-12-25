// The discount on a deal: closed most of the time, and it says so. The team's manager opens it for a promotion, right here.
import { useState } from 'react';
import { Lock, Percent } from 'lucide-react';
import { DISCOUNT, isOpen, useDiscountDoor, type DiscountWindow } from '../discount';
import { discountWords, useDiscountText } from '../discountText';
import { fieldDef, usePortal } from '../lib';
import { CONTRACT_FIELDS, pipelineOf } from '../../shared/portal';
import { todayIn } from '../../shared/dates';
import { RuleDialog } from '../screens/Rules';
import type { RuleEditor } from '../rules/editors';
import { FieldValue } from './Field';
import { EditableField, type Rec } from './RecordView';
import { Badge } from './ui';

/** The pipeline's contract stage: the fee is settled there. */
const contractStage = (category: number) => Object.keys(CONTRACT_FIELDS).find((id) => id.startsWith(`C${category}:`));

/** The band on the deal's card while the contract is still ahead. A consultant sees it when it is open or already used. */
export function DiscountBand({ r }: { r: Rec }) {
  const w = useDiscountText();
  const portal = usePortal().data;
  const door = useDiscountDoor(r.categoryId);
  const [asking, setAsking] = useState(false);
  const stages = portal ? pipelineOf(portal, 2, r.categoryId)?.stages : undefined;
  const at = stages?.find((s) => s.id === r.stageId);
  const contract = stages?.find((s) => s.id === contractStage(r.categoryId));
  const used = Number(r.values[DISCOUNT]) > 0;
  if (r.entityTypeId !== 2 || !door.setting || !at || !contract || at.semantics !== 'process' || at.sort >= contract.sort || at === stages![0]) return null;
  if (!door.may && !used) return null;
  return (
    <section className="discount-band">
      <b><Percent size={16} /> {w.title}</b>
      <span className="discount-value"><EditableField r={r} code={DISCOUNT} /></span>
      <Badge tone={door.open ? 'success' : undefined}>{state(door.window, w)}</Badge>
      {door.setting.canEdit && <button className="btn btn-sm" onClick={() => setAsking(true)}>{w.change}</button>}
      <span className="muted small">{door.open || !door.may ? (door.may ? w.replaces : w.whyClosed) : w.manager}</span>
      {asking && <RuleDialog setting={door.setting} onClose={() => setAsking(false)} />}
    </section>
  );
}

/** The field's value where it can't be typed now, with the reason. */
export function DiscountClosed({ r }: { r: Rec }) {
  const w = useDiscountText();
  const def = fieldDef(usePortal().data, 2, DISCOUNT);
  return <span className="discount-closed"><span>{Number(r.values[DISCOUNT]) > 0 ? <FieldValue def={def} value={r.values[DISCOUNT]} /> : w.none} <Lock size={12} className="muted" aria-hidden /></span><span className="muted small">{w.whyClosed}</span></span>;
}

const today = () => todayIn('Asia/Seoul');
function state(v: DiscountWindow | undefined, w: ReturnType<typeof useDiscountText>) {
  return !isOpen(v, today()) ? w.closed : v!.until ? w.openUntil(v!.until) : w.open;
}

/** Settings → Rules: open or closed, and the last day. */
export const DISCOUNT_EDITOR: RuleEditor = {
  show: (v, lang) => state(v as DiscountWindow, discountWords(lang)),
  Form: function DiscountForm({ value, onChange }) {
    const w = useDiscountText();
    const v = value as DiscountWindow;
    const set = (x: Partial<DiscountWindow>) => onChange({ ...v, ...x });
    // Switched on again after an old event: the old last day would close it at once
    const turn = (on: boolean) => set({ on, until: on && v.until && v.until < today() ? '' : v.until });
    return (
      <div className="stack">
        <div className="segmented">
          {[true, false].map((x) => <button key={String(x)} type="button" className={v.on === x ? 'on' : ''} aria-pressed={v.on === x} onClick={() => turn(x)}>{x ? w.on : w.off}</button>)}
        </div>
        {v.on && <>
          <p>{w.effect}</p>
          <label className="form-row"><span className="form-label">{w.ends}</span>
            <input type="date" min={today()} value={v.until} onChange={(e) => set({ until: e.target.value })} /></label>
          <div className="row-gap">
            <button type="button" className={`btn btn-sm ${v.until === today() ? 'btn-primary' : ''}`} onClick={() => set({ until: today() })}>{w.today}</button>
            <button type="button" className={`btn btn-sm ${v.until ? '' : 'btn-primary'}`} onClick={() => set({ until: '' })}>{w.noEnd}</button>
          </div>
          <p className="muted small">{w.endsHint}</p>
        </>}
      </div>
    );
  },
};

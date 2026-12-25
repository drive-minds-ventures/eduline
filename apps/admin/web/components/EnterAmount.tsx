import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { PenLine } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { fieldDef, useMe, usePortal, type Row } from '../lib';
import { amountQuestion } from '../payQueue';
import { canChangeFee, isSeoulDeal } from '../../shared/perms';
import { FieldInput } from './Field';
import { useOpenRecord } from './RecordView';
import { Modal, useToast } from './ui';

/** "Дүн оруулах" in the accountants' list: asks only what is missing, the amount or the fee type that sets it. */
export function EnterAmount({ r, currency }: { r: Row; currency: string }) {
  const { t } = useT();
  const portal = usePortal().data;
  const me = useMe().data;
  const toast = useToast();
  const qc = useQueryClient();
  const openRecord = useOpenRecord();
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState<unknown>('');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const code = amountQuestion(r);
  const def = code ? fieldDef(portal, r.entityTypeId, code) : undefined;
  // The Seoul amount is Bitrix24's own sum: changing it by hand needs the right to, and a reason (crm/writes.go).
  const seoul = isSeoulDeal(r);
  const here = !!code && !!def && (!seoul || (!!me && canChangeFee(me.persona)));
  const amount = Number(value);
  const ready = (code === 'OPPORTUNITY' ? amount > 0 : !!value) && (!seoul || !!reason.trim());
  const save = async () => {
    setBusy(true);
    try {
      await api.patch(`/api/record/${r.entityTypeId}/${r.id}`, { fields: { [code!]: code === 'OPPORTUNITY' ? amount : value }, ...(seoul ? { reason: reason.trim() } : {}) });
      toast(t.saved);
      setOpen(false);
      qc.invalidateQueries({ queryKey: ['records'] });
      qc.invalidateQueries({ queryKey: ['mywork'] });
      qc.invalidateQueries({ queryKey: ['record', r.entityTypeId, r.id] });
    } catch (e) { toast((e as Error).message, 'error'); }
    setBusy(false);
  };
  return (
    <>
      <button className="btn btn-sm" onClick={(e) => { e.stopPropagation(); if (here) setOpen(true); else openRecord(r); }}><PenLine size={14} /> {t.enterAmount}</button>
      {open && def && (
        <Modal title={t.enterAmount} size="sm" onClose={() => setOpen(false)}
          footer={<>
            <button className="btn" onClick={() => setOpen(false)}>{t.cancel}</button>
            <button className="btn btn-primary" disabled={busy || !ready} onClick={() => void save()}>{t.save}</button>
          </>}>
          <div className="stack sheet" onClick={(e) => e.stopPropagation()}>
            <p className="sheet-who"><b>{r.contact?.name || r.title}</b></p>
            <label className="form-row">
              <span className="form-label">{code === 'OPPORTUNITY' ? `${def.label} (${currency === 'KRW' ? '₩' : '₮'})` : def.label}</span>
              {code === 'OPPORTUNITY'
                ? <input type="number" min={1} inputMode="numeric" autoFocus value={String(value)} onChange={(e) => setValue(e.target.value)} />
                : <FieldInput def={def} at={{ et: r.entityTypeId, code: code!, category: r.categoryId }} value={value} autoFocus onChange={setValue} />}
            </label>
            {seoul && (
              <label className="form-row"><span className="form-label">{t.feeReason}</span>
                <textarea rows={2} value={reason} onChange={(e) => setReason(e.target.value)} /></label>
            )}
          </div>
        </Modal>
      )}
    </>
  );
}

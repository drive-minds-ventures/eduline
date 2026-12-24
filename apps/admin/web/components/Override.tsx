// A manager can go past the checks that stop everyone else (missing fields, an unread form, the student's own contract
// confirmation). The server refuses first and says so; this asks the manager for a reason, with a warning of what the
// change does, and api.ts sends it again. The reason and the check that was passed are in the student's history.
import { useEffect, useRef, useState } from 'react';
import { TriangleAlert } from 'lucide-react';
import { onOverride, type ApiError } from '../api';
import { useT } from '../i18n';
import { usePortal } from '../lib';
import { nice } from '../../shared/text';
import { Callout, Modal } from './ui';

export function OverrideHost() {
  const { t } = useT();
  const portal = usePortal().data;
  const [ask, setAsk] = useState<{ refusal: ApiError; done: (reason: string | null) => void } | null>(null);
  const [reason, setReason] = useState('');
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  useEffect(() => {
    // One question at a time, when several cells were pasted
    onOverride((refusal) => {
      const next = queue.current.then(() => new Promise<string | null>((done) => { setReason(''); setAsk({ refusal, done }); }));
      queue.current = next;
      return next;
    });
    return () => onOverride(null);
  }, []);
  if (!ask) return null;
  const finish = (r: string | null) => { setAsk(null); ask.done(r); };
  const { code, message, data } = ask.refusal;
  const missing = ((data.missing as string[] | undefined) || []).map((c) => nice(Object.values(portal?.fields || {}).find((f) => f[c])?.[c]?.label || c));
  return (
    <Modal title={t.overrideTitle} onClose={() => finish(null)} size="sm" footer={<>
      <button className="btn" onClick={() => finish(null)}>{t.cancel}</button>
      <button className="btn btn-danger" disabled={!reason.trim()} onClick={() => finish(reason.trim())}>{t.overrideGo}</button>
    </>}>
      <div className="stack">
        <Callout tone="warning" icon={<TriangleAlert size={18} />} title={code === 'missing_fields' ? t.overrideMissing(missing.length) : code === 'forms_owned' ? t.overrideForms : message}>
          {missing.length > 0 && <p>{missing.join(', ')}</p>}
          <p>{code === 'forms_owned' ? t.overrideFormsWhat : t.overrideWhat}</p>
        </Callout>
        <label className="form-row"><span className="form-label">{t.overrideWhy}</span>
          <textarea autoFocus rows={2} value={reason} onChange={(e) => setReason(e.target.value)} /></label>
        <p className="muted small">{t.overrideLogged}</p>
      </div>
    </Modal>
  );
}

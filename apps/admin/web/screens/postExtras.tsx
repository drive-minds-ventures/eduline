// The post editor's extras: making a post from a PDF or Word file, and when (and whether to push) it is published.

import { BellRing, CalendarClock, FileUp, Loader2 } from 'lucide-react';
import { useRef, useState } from 'react';

import { useAppT } from '../appText';
import { Modal, useToast } from '../components/ui';
import { IMPORT_MAX, UploadError, importFile, importable, type Imported, type Progress } from './postImport';

/** "Create from a PDF or Word file": a button and a drop zone; hands the result to onImported. */
export function ImportCard({ onImported }: { onImported: (r: Imported) => void }) {
  const a = useAppT();
  const t = a.x.post;
  const toast = useToast();
  const input = useRef<HTMLInputElement>(null);
  const [attach, setAttach] = useState(true);
  const [busy, setBusy] = useState<Parameters<Progress> | null>(null);
  const [over, setOver] = useState(false);

  const run = async (file: File | undefined) => {
    if (!file || busy) return;
    if (!importable(file) || file.size > IMPORT_MAX) return toast(t.importType, 'error');
    setBusy(['read', 0, 0]);
    try {
      const r = await importFile(file, { attachOriginal: attach, onProgress: (...p) => setBusy(p) });
      if (!r.body.trim()) throw new Error(t.importFail);
      onImported(r);
      toast(t.importDone(r.scans));
    } catch (e) {
      console.error('import', e);
      // The reason in brackets: what to tell the developer ("Failed to fetch dynamically imported module", …).
      toast(e instanceof UploadError ? t.uploadFail((e as Error).message) : `${t.importFail} (${(e as Error).message || e})`, 'error');
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className={`ximport ${over ? 'ximport-over' : ''}`}
      onDragOver={(e) => { e.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)}
      onDrop={(e) => { e.preventDefault(); setOver(false); run(e.dataTransfer.files?.[0]); }}>
      <span className="ximport-icon">{busy ? <Loader2 size={20} className="spin" /> : <FileUp size={20} />}</span>
      <div className="ximport-text">
        <b>{t.importTitle}</b>
        <span className="muted small">{busy ? (busy[0] === 'upload' ? t.uploading : t.importing(busy[1], busy[2])) : t.importHint}</span>
        <label className="app-check small"><input type="checkbox" checked={attach} onChange={(e) => setAttach(e.target.checked)} disabled={!!busy} /> {t.attachOriginal}</label>
      </div>
      <div className="ximport-act">
        <button type="button" className="btn btn-sm" disabled={!!busy} onClick={() => input.current?.click()}>{t.importBtn}</button>
        <span className="muted small">{t.importDrop}</span>
      </div>
      <input ref={input} type="file" hidden accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
        onChange={(e) => { run(e.target.files?.[0]); e.target.value = ''; }} />
    </div>
  );
}

export interface PublishChoice {
  notify: boolean;
  /** null: now; otherwise a local "YYYY-MM-DDTHH:mm" from the picker. */
  at: string | null;
}

/** How the publish step starts: a new post does not push unless the person ticks it. */
export const startChoice = (post: { notify: boolean; scheduled?: boolean; publishedAt?: string | null } | null): PublishChoice => ({
  notify: post ? post.notify : false,
  at: post?.scheduled && post.publishedAt ? toLocalInput(new Date(post.publishedAt)) : null,
});

/** The last question before students see a post: which one, who sees it, when, and whether their phones ring. */
export function PublishConfirm({ title, who, push, when, busy, onYes, onNo }: {
  title: string; who: string; push: boolean; /** null: now */ when: string | null; busy?: boolean; onYes: () => void; onNo: () => void;
}) {
  const a = useAppT();
  const t = a.x.post;
  return (
    <Modal size="sm" title={when ? t.confirmPlan(title) : t.confirmTitle(title)} onClose={onNo}
      footer={<>
        <button className="btn" disabled={busy} onClick={onNo}>{a.cancel}</button>
        <button className="btn btn-primary" disabled={busy} onClick={onYes}>{when ? t.confirmPlanYes : t.confirmYes}</button>
      </>}>
      <dl className="sheet-facts">
        <div><dt>{t.confirmWho}</dt><dd>{who}</dd></div>
        <div><dt>{t.confirmWhen}</dt><dd>{when || t.confirmNow}</dd></div>
        <div><dt>{t.confirmPush}</dt><dd>{push ? t.confirmPushYes : t.confirmPushNo}</dd></div>
      </dl>
    </Modal>
  );
}

const pad = (n: number) => String(n).padStart(2, '0');
/** A Date as the datetime-local picker writes it. */
export const toLocalInput = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;

/** The planned time is valid: in the future and at most 90 days ahead. */
export const validAt = (at: string | null) => {
  if (!at) return true;
  const ms = new Date(at).getTime() - Date.now();
  return ms > 60_000 && ms <= 90 * 86_400_000;
};

/** Push on or off, and now or at a set time. notifiedAt: the push already went (then only shown). */
export function PublishOptions({ value, onChange, audience, notifiedAt, canSchedule, fmt }: {
  value: PublishChoice; onChange: (v: PublishChoice) => void; audience?: number; notifiedAt?: string | null; canSchedule: boolean;
  fmt: (iso: string) => string;
}) {
  const t = useAppT().x.post;
  const tomorrow9 = () => { const d = new Date(Date.now() + 86_400_000); d.setHours(9, 0, 0, 0); return toLocalInput(d); };
  return (
    <div className="xpublish">
      {notifiedAt ? (
        <p className="muted small"><BellRing size={14} /> {t.notified(fmt(notifiedAt))}</p>
      ) : (
        <label className="app-check">
          <input type="checkbox" checked={value.notify} onChange={(e) => onChange({ ...value, notify: e.target.checked })} /> <BellRing size={14} /> {t.notify}
        </label>
      )}
      {!notifiedAt && audience !== undefined && <p className="muted small">{t.notifyHint(audience)}</p>}
      {canSchedule && (
        <div className="form-row">
          <span className="form-label">{t.when}</span>
          <div className="xpublish-when">
            <label className="app-check"><input type="radio" name="when" checked={!value.at} onChange={() => onChange({ ...value, at: null })} /> {t.now}</label>
            <label className="app-check"><input type="radio" name="when" checked={!!value.at} onChange={() => onChange({ ...value, at: value.at || tomorrow9() })} /> <CalendarClock size={14} /> {t.later}</label>
            {value.at && (
              <input type="datetime-local" value={value.at} min={toLocalInput(new Date(Date.now() + 2 * 60_000))}
                max={toLocalInput(new Date(Date.now() + 90 * 86_400_000))} onChange={(e) => onChange({ ...value, at: e.target.value || null })} />
            )}
          </div>
          {value.at && !validAt(value.at) && <span className="form-error small">{t.pastTime}</span>}
        </div>
      )}
    </div>
  );
}

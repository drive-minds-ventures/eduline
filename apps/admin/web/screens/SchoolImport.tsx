// Bringing in new school data for an intake (the app's Сургууль tab): download the file, let an AI update it from the
// schools' new guides, choose it here, look at what would change, save the parts picked. Parts a person edited here by
// hand start unticked and say who edited them. Routes: /admin/v1/schools/export, …/import/preview, …/import.
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ClipboardCopy, Download, FileUp } from 'lucide-react';
import type { SchoolImportChange } from '@eduline/api';
import { api } from '../api';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { changeLines } from '../schoolEdits';
import { useSchoolT } from '../schoolText';
import { useSchoolInfoT } from '../schoolInfoText';
import { Badge, Callout, ErrorBox, Modal, useToast } from '../components/ui';

type Preview = { changes: SchoolImportChange[]; problems: string[] };

export function SchoolImport({ onClose }: { onClose: () => void }) {
  const w = useSchoolInfoT().imp;
  const all = useSchoolInfoT();
  const s = useSchoolT();
  const { lang } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [schools, setSchools] = useState<unknown[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const check = useMutation({
    mutationFn: async (f: File) => {
      let data: { schools?: unknown[] };
      try { data = JSON.parse((await f.text()).replace(/^\uFEFF/, '')); } catch { throw new Error(w.badFile); }
      if (!Array.isArray(data?.schools)) throw new Error(w.badFile);
      setSchools(data.schools);
      return api.post<Preview>('/api/app/schools/import/preview', { schools: data.schools });
    },
    onSuccess: (r) => setPicked(new Set(r.changes.filter((c) => !c.edited).map((c) => c.key))),
  });
  const save = useMutation({
    mutationFn: () => api.post<{ saved: number }>('/api/app/schools/import', { schools, apply: check.data!.changes.filter((c) => picked.has(c.key)).map((c) => ({ key: c.key, seen: c.seen })) }),
    onSuccess: (r) => { toast(w.saved(r.saved)); void qc.invalidateQueries({ queryKey: ['app'] }); void qc.invalidateQueries({ queryKey: ['school-info'] }); onClose(); },
  });
  const d = check.data;
  const toggle = (k: string) => { const n = new Set(picked); if (!n.delete(k)) n.add(k); setPicked(n); };

  if (d) {
    const names = [...new Set(d.changes.map((c) => c.school))];
    const what = (c: SchoolImportChange) => `${s.history.sections[c.section] ?? c.section} · ${c.section === 'documents' ? s.documents.forDegree[c.level] : s.levels[c.level] ?? c.level}`;
    return (
      <Modal title={w.title} size="lg" onClose={onClose} footer={<>
        <button className="btn" onClick={() => { check.reset(); save.reset(); }}>{w.again}</button>
        {d.changes.length > 0 && <button className="btn btn-primary" disabled={!picked.size || save.isPending} onClick={() => save.mutate()}>{w.save(picked.size)}</button>}
      </>}>
        <div className="stack">
          <p>{d.changes.length ? w.intro(d.changes.length, names.length) : w.nothing}</p>
          {d.changes.some((c) => c.edited) && <Callout tone="warning">{w.editedHint}</Callout>}
          {d.problems.length > 0 && <Callout tone="warning" title={w.problems}><ul>{d.problems.map((p) => <li key={p}>{p}</li>)}</ul></Callout>}
          {d.changes.length > 1 && <label className="check"><input type="checkbox" checked={picked.size === d.changes.length} onChange={(e) => setPicked(new Set(e.target.checked ? d.changes.map((c) => c.key) : []))} /> {w.selectAll}</label>}
          {names.map((name) => (
            <section key={name}><h3 className="si-part">{name}</h3>
              <ul className="si-imports">{d.changes.filter((c) => c.school === name).map((c) => {
                const lines = changeLines(c.before, c.after);
                return (
                  <li key={c.key}>
                    <label className="check"><input type="checkbox" checked={picked.has(c.key)} onChange={() => toggle(c.key)} /> <b>{what(c)}</b> {c.edited && <Badge tone="warning">{w.edited(c.edited.by, shortDate(c.edited.at, lang))}</Badge>}</label>
                    <details open={!!c.edited || lines.length <= 3} className="small"><summary>{w.show} ({lines.length})</summary>
                      <ul>
                        {lines.slice(0, 20).map((l, i) => (
                          <li key={i}>{l.kind === 'changed' ? <>{l.row && `${l.row}, `}{s.f[l.field!] ?? s.overviewLabels[l.field!] ?? l.field}: <span className="muted">{l.was || s.history.empty}</span> → <b>{l.now || s.history.empty}</b></> : <>{s.history[l.kind]}: {l.row}</>}</li>
                        ))}
                        {lines.length > 20 && <li className="muted">{s.history.more(lines.length - 20)}</li>}
                      </ul>
                    </details>
                  </li>
                );
              })}</ul>
            </section>
          ))}
          {!!save.error && <ErrorBox error={save.error} />}
        </div>
      </Modal>
    );
  }
  const copy = async () => { try { await navigator.clipboard.writeText(w.prompt); toast(w.copied); } catch { window.prompt(w.copy, w.prompt); } };
  return (
    <Modal title={w.title} size="md" onClose={onClose} footer={<button className="btn" onClick={onClose}>{all.cancel}</button>}>
      <div className="stack">
        <ol className="si-steps">
          <li>{w.how[0]}<div><a className="btn btn-sm" href="/admin/v1/schools/export" download><Download size={14} /> {w.export}</a></div></li>
          <li>{w.how[1]}<div><button type="button" className="btn btn-sm" onClick={copy}><ClipboardCopy size={14} /> {w.copy}</button></div></li>
          <li>{w.how[2]}<div><label className="btn btn-primary"><FileUp size={16} /> {check.isPending ? w.checking : w.pick}
            <input type="file" accept=".json,application/json" className="sr-only" disabled={check.isPending} onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ''; if (f) check.mutate(f); }} /></label></div></li>
        </ol>
        {!!check.error && <ErrorBox error={check.error} />}
      </div>
    </Modal>
  );
}

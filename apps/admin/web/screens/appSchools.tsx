// The Сургууль tab's add and edit dialogs (MU-6). The app reads each university's pages (app.school_pages), not the
// school row, so the editor changes both: the school (name, flags, a language centre's app details) and each page
// (the name, region and fees the app shows, the Тойм tab's application fee and the Төлбөр tab's rows). One Save
// sends whatever changed. Routes: POST /admin/v1/schools, GET/PATCH /admin/v1/schools/{id},
// PATCH /admin/v1/schools/{id}/pages/{pageID}.

import { useState } from 'react';
import { Plus, Trash2 } from 'lucide-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import type { AdminSchoolDetail, AdminSchoolPage, AdminTuitionRow } from '@eduline/api';

import { api } from '../api';
import { useAppT } from '../appText';
import { Callout, Modal, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';

const REGIONS = ['Seoul', 'Incheon', 'Gyeonggi', 'Daegu', 'Busan', 'Daejeon', 'Chungnam', 'Gyeongbuk'];
const KINDS = ['university', 'college', 'language_school', 'academy'];
const DEGREES = ['ba', 'ma', 'phd'];
const TERMS = ['Хавар', 'Зун', 'Намар', 'Өвөл'];

const schoolKey = (id: string) => ['app', 'school', id];

/** Add a school: name, city, kind, degrees. It starts hidden; onCreated opens the editor. */
export function AddSchool({ onClose, onCreated }: { onClose: () => void; onCreated: (id: string) => void }) {
  const a = useAppT().schoolEdit;
  const toast = useToast();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [nameKo, setNameKo] = useState('');
  const [kind, setKind] = useState('university');
  const [city, setCity] = useState('Seoul');
  const [degrees, setDegrees] = useState<string[]>(['ba']);
  const needsRegion = kind === 'university' || kind === 'college';
  const create = useMutation({
    mutationFn: () => api.post<AdminSchoolDetail>('/api/app/schools', {
      name: name.trim(), nameKo: nameKo.trim(), city: city.trim(), kind,
      degrees: kind === 'university' ? degrees : kind === 'college' ? ['college'] : kind === 'language_school' ? ['d4'] : [],
    }),
    onSuccess: (s) => { toast(a.created, 'ok'); void qc.invalidateQueries({ queryKey: ['app', 'schools'] }); onCreated(s.id); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const toggle = (d: string) => setDegrees((x) => (x.includes(d) ? x.filter((y) => y !== d) : [...x, d]));
  return (
    <Modal title={a.add} onClose={onClose} footer={
      <button className="btn btn-primary" disabled={!name.trim() || !city.trim() || create.isPending} onClick={() => create.mutate()}>{a.add}</button>
    }>
      <div className="stack">
        <label className="form-row"><span className="form-label">{a.name}</span><input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} autoFocus /></label>
        <label className="form-row"><span className="form-label">{a.nameKo}</span><input value={nameKo} maxLength={200} onChange={(e) => setNameKo(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{a.kind}</span>
          <select value={kind} onChange={(e) => { setKind(e.target.value); if (e.target.value === 'language_school') setCity('Сөүл'); else if (!REGIONS.includes(city)) setCity('Seoul'); }}>
            {KINDS.map((k) => <option key={k} value={k}>{a.kinds[k]}</option>)}
          </select>
        </label>
        <label className="form-row"><span className="form-label">{a.city}</span>
          {needsRegion
            ? <select value={city} onChange={(e) => setCity(e.target.value)}>{REGIONS.map((r) => <option key={r} value={r}>{r}</option>)}</select>
            : <input value={city} onChange={(e) => setCity(e.target.value)} />}
        </label>
        {needsRegion && <p className="muted small">{a.cityHint}</p>}
        {kind === 'university' && (
          <div className="form-row"><span className="form-label">{a.degrees}</span>
            <span className="checks">{DEGREES.map((d) => (
              <label key={d} className="check"><input type="checkbox" checked={degrees.includes(d)} onChange={() => toggle(d)} /> {d.toUpperCase()}</label>
            ))}</span>
          </div>
        )}
        <Callout tone="info">{a.hiddenHint}</Callout>
      </div>
    </Modal>
  );
}

/** Edit one school: its own fields, a language centre's app details, and each app page, with one Save. */
export function EditSchool({ id, onClose }: { id: string; onClose: () => void }) {
  const a = useAppT().schoolEdit;
  const q = useQuery({ queryKey: schoolKey(id), queryFn: () => api.get<AdminSchoolDetail>(`/api/app/schools/${id}`) });
  // A new draft each time the school is (re)loaded, e.g. after saving
  if (q.data) return <Editor key={q.dataUpdatedAt} school={q.data} onClose={onClose} />;
  return (
    <Modal size="lg" title={a.edit} onClose={onClose}>
      {q.isLoading && <Skeleton lines={6} />}
      {q.error && <AppError error={q.error} onRetry={() => q.refetch()} />}
    </Modal>
  );
}

// ---------------------------------------------------------------- the draft

type SchoolDraft = { name: string; nameKo: string; city: string; hasScholarship: boolean; hasDorm: boolean };
type Details = {
  shortName?: string; fullName?: string; district?: string; openTerm?: string; dormNote?: string; paymentNote?: string;
  installments?: boolean; noDorm?: boolean; fees?: { registration?: string; tuition?: string; dorm?: string };
};
type RowDraft = { group: string; appliesTo: string; perSemester: string; oneTime: string; basis: string; notes: string };
type PageDraft = Record<(typeof TEXT_FIELDS)[number] | (typeof MONEY_FIELDS)[number] | 'region' | 'appFeeText', string> & { rows: RowDraft[] };

const TEXT_FIELDS = ['name', 'koreanName', 'campus', 'intake', 'semesterStart'] as const;
const MONEY_FIELDS = ['appFee', 'agencyFee'] as const;

const money = (n: number | null | undefined) => (n == null ? '' : String(n));
const parseMoney = (v: string) => (v.trim() === '' ? null : Number(v.replace(/[\s,]/g, '')));
const moneyOk = (v: string) => v.trim() === '' || /^\d+$/.test(v.replace(/[\s,]/g, ''));
const won = (n: number) => n.toLocaleString('en-US');
const same = (x: unknown, y: unknown) => JSON.stringify(x) === JSON.stringify(y);

const schoolDraft = (s: AdminSchoolDetail): SchoolDraft => ({ name: s.name, nameKo: s.nameKo ?? '', city: s.city, hasScholarship: s.hasScholarship, hasDorm: s.hasDorm });
const rowDraft = (r: AdminTuitionRow): RowDraft => ({
  group: r.group, appliesTo: r.appliesTo ?? '', perSemester: money(r.perSemester), oneTime: money(r.oneTime), basis: r.basis ?? '', notes: r.notes ?? '',
});
function pageDraft(p: AdminSchoolPage): PageDraft {
  return {
    name: p.name, koreanName: p.koreanName ?? '', campus: p.campus ?? '', intake: p.intake ?? '', semesterStart: p.semesterStart ?? '',
    region: p.region, appFee: money(p.appFee), agencyFee: money(p.agencyFee), appFeeText: p.appFeeText, rows: p.tuition.map(rowDraft),
  };
}

/** Only what changed on a page, as PATCH …/pages/{id} takes it. */
function pageBody(before: PageDraft, now: PageDraft) {
  const out: Record<string, unknown> = {};
  for (const k of [...TEXT_FIELDS, 'region', 'appFeeText'] as const) if (now[k] !== before[k]) out[k] = now[k].trim();
  for (const k of MONEY_FIELDS) if (now[k] !== before[k]) out[k] = parseMoney(now[k]);
  if (!same(now.rows, before.rows)) {
    out.tuition = now.rows.map((r) => ({
      group: r.group.trim(), appliesTo: r.appliesTo.trim(), perSemester: parseMoney(r.perSemester), oneTime: parseMoney(r.oneTime),
      basis: r.basis.trim(), notes: r.notes.trim(),
    }));
  }
  return out;
}

/** A language centre's details as PATCH /schools/{id} takes them: empty text is removed (null), so the app says
 *  "ask your consultant" again. */
function detailsBody(d: Details) {
  const out: Record<string, unknown> = {};
  for (const k of ['shortName', 'fullName', 'district', 'openTerm', 'dormNote', 'paymentNote'] as const) out[k] = d[k]?.trim() || null;
  out.installments = !!d.installments;
  out.noDorm = !!d.noDorm;
  const fees = Object.fromEntries(Object.entries(d.fees ?? {}).filter(([, v]) => v?.trim()).map(([k, v]) => [k, v!.trim()]));
  out.fees = Object.keys(fees).length ? fees : null;
  return out;
}

function Editor({ school, onClose }: { school: AdminSchoolDetail; onClose: () => void }) {
  const a = useAppT().schoolEdit;
  const toast = useToast();
  const qc = useQueryClient();
  const [initial] = useState(() => ({
    school: schoolDraft(school),
    details: (school.details ?? {}) as Details,
    pages: Object.fromEntries(school.pages.map((p) => [p.id, pageDraft(p)])) as Record<string, PageDraft>,
  }));
  const [sch, setSch] = useState(initial.school);
  const [details, setDetails] = useState(initial.details);
  const [pages, setPages] = useState(initial.pages);
  const lang = school.kind === 'language_school';

  const schoolDirty = !same(sch, initial.school);
  const detailsDirty = lang && !same(details, initial.details);
  const dirtyPages = Object.keys(pages).filter((pid) => Object.keys(pageBody(initial.pages[pid], pages[pid])).length > 0);
  const dirty = schoolDirty || detailsDirty || dirtyPages.length > 0;
  const invalid = !sch.name.trim() || Object.values(pages).some((p) => !p.name.trim()
    || MONEY_FIELDS.some((k) => !moneyOk(p[k]))
    || p.rows.some((r) => !r.group.trim() || !moneyOk(r.perSemester) || !moneyOk(r.oneTime)));

  const save = useMutation({
    mutationFn: async () => {
      if (schoolDirty || detailsDirty) {
        await api.patch(`/api/app/schools/${school.id}`, {
          ...(schoolDirty ? { name: sch.name.trim(), nameKo: sch.nameKo.trim(), city: sch.city.trim(), hasScholarship: sch.hasScholarship, hasDorm: sch.hasDorm } : {}),
          ...(detailsDirty ? { details: detailsBody(details) } : {}),
        });
      }
      for (const pid of dirtyPages) {
        await api.patch(`/api/app/schools/${school.id}/pages/${encodeURIComponent(pid)}`, pageBody(initial.pages[pid], pages[pid]));
      }
    },
    // Saved: load the school again, which starts a fresh draft. A failed save keeps the draft as it is, so nothing
    // typed is lost; saving again sends the same changes (a part already saved is written again, harmlessly).
    onSuccess: () => {
      toast(a.saved, 'ok');
      void qc.invalidateQueries({ queryKey: schoolKey(school.id) });
    },
    onError: (e) => toast((e as Error).message, 'error'),
    onSettled: () => void qc.invalidateQueries({ queryKey: ['app', 'schools'] }),
  });

  const close = () => { if (!dirty || window.confirm(a.unsaved)) onClose(); };
  const setPage = (pid: string, p: PageDraft) => setPages({ ...pages, [pid]: p });

  return (
    <Modal size="lg" title={school.name} onClose={close} footer={<>
      {dirty && <span className="muted small school-dirty">{a.changed}</span>}
      <button className="btn btn-primary" disabled={!dirty || invalid || save.isPending} title={dirty ? undefined : a.nothingToSave}
        onClick={() => save.mutate()}>{a.save}</button>
    </>}>
      <div className="stack">
        <SchoolFields kind={school.kind} v={sch} onChange={setSch} />
        {lang && <LanguageDetails d={details} onChange={setDetails} />}
        {(school.kind === 'university' || school.kind === 'college' || school.pages.length > 0) && (
          <>
            <h3>{a.pages}</h3>
            <p className="muted small">{a.pagesHint}</p>
            {school.pages.length === 0 && <p className="muted">{a.noPages}</p>}
            {school.pages.map((p) => <PageFields key={p.id} page={p} v={pages[p.id]} onChange={(x) => setPage(p.id, x)} />)}
          </>
        )}
      </div>
    </Modal>
  );
}

// ---------------------------------------------------------------- the parts

function SchoolFields({ kind, v, onChange }: { kind: string; v: SchoolDraft; onChange: (v: SchoolDraft) => void }) {
  const a = useAppT().schoolEdit;
  return (
    <div className="card stack">
      <h3>{a.school} · {a.kinds[kind] ?? kind}</h3>
      <div className="grid-2">
        <label className="form-row"><span className="form-label">{a.name}</span><input value={v.name} maxLength={200} onChange={(e) => onChange({ ...v, name: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{a.nameKo}</span><input value={v.nameKo} maxLength={200} onChange={(e) => onChange({ ...v, nameKo: e.target.value })} /></label>
        <label className="form-row"><span className="form-label">{a.city}</span><input value={v.city} onChange={(e) => onChange({ ...v, city: e.target.value })} /></label>
        <span className="checks">
          <label className="check"><input type="checkbox" checked={v.hasScholarship} onChange={(e) => onChange({ ...v, hasScholarship: e.target.checked })} /> {a.scholarship}</label>
          <label className="check"><input type="checkbox" checked={v.hasDorm} onChange={(e) => onChange({ ...v, hasDorm: e.target.checked })} /> {a.dorm}</label>
        </span>
      </div>
    </div>
  );
}

function LanguageDetails({ d, onChange }: { d: Details; onChange: (d: Details) => void }) {
  const a = useAppT().schoolEdit;
  const text = (k: 'shortName' | 'fullName' | 'district' | 'dormNote' | 'paymentNote') => (
    <label className="form-row"><span className="form-label">{a.details[k]}</span>
      <input value={d[k] ?? ''} maxLength={300} onChange={(e) => onChange({ ...d, [k]: e.target.value })} /></label>
  );
  const fee = (k: 'registration' | 'tuition' | 'dorm') => (
    <label className="form-row"><span className="form-label">{a.details[k === 'dorm' ? 'dormFee' : k]}</span>
      <input value={d.fees?.[k] ?? ''} placeholder="₩" onChange={(e) => onChange({ ...d, fees: { ...d.fees, [k]: e.target.value } })} /></label>
  );
  return (
    <div className="card stack">
      <h3>{a.lang}</h3>
      <p className="muted small">{a.langHint}</p>
      <div className="grid-2">
        {text('shortName')}{text('fullName')}{text('district')}
        <label className="form-row"><span className="form-label">{a.details.openTerm}</span>
          <select value={d.openTerm ?? ''} onChange={(e) => onChange({ ...d, openTerm: e.target.value || undefined })}>
            <option value="">{a.noOpenTerm}</option>
            {TERMS.map((t) => <option key={t} value={t}>{t}</option>)}
          </select>
        </label>
        {fee('registration')}{fee('tuition')}{fee('dorm')}{text('paymentNote')}{text('dormNote')}
        <span className="checks">
          <label className="check"><input type="checkbox" checked={!!d.installments} onChange={(e) => onChange({ ...d, installments: e.target.checked })} /> {a.details.installments}</label>
          <label className="check"><input type="checkbox" checked={!!d.noDorm} onChange={(e) => onChange({ ...d, noDorm: e.target.checked })} /> {a.details.noDorm}</label>
        </span>
      </div>
    </div>
  );
}

function PageFields({ page: p, v, onChange }: { page: AdminSchoolPage; v: PageDraft; onChange: (v: PageDraft) => void }) {
  const a = useAppT().schoolEdit;
  // The fee's text usually starts with the amount ("100,000 (Shinhan Bank …)"): a new amount replaces it there
  const setFee = (fee: string) => {
    const was = parseMoney(v.appFee), now = moneyOk(fee) ? parseMoney(fee) : null;
    let text = v.appFeeText;
    if (now != null && (text.trim() === '' || (was != null && text.startsWith(won(was))))) text = won(now) + (was != null && text.startsWith(won(was)) ? text.slice(won(was).length) : '');
    onChange({ ...v, appFee: fee, appFeeText: text });
  };
  const setRow = (i: number, r: RowDraft) => onChange({ ...v, rows: v.rows.map((x, j) => (j === i ? r : x)) });
  const per = v.rows.map((r) => (moneyOk(r.perSemester) ? parseMoney(r.perSemester) : null)).filter((n): n is number => n != null);
  return (
    <div className="card stack">
      <b>{a.levels[p.level] ?? p.level} · <span className="muted small">{p.id}</span></b>
      <div className="grid-2">
        {TEXT_FIELDS.map((k) => (
          <label key={k} className="form-row"><span className="form-label">{a.page[k]}</span>
            <input value={v[k]} maxLength={k === 'name' ? 200 : 300} placeholder={k === 'semesterStart' ? '2027-03-02' : undefined} onChange={(e) => onChange({ ...v, [k]: e.target.value })} /></label>
        ))}
        <label className="form-row"><span className="form-label">{a.page.region}</span>
          <select value={v.region} onChange={(e) => onChange({ ...v, region: e.target.value })}>{REGIONS.map((r) => <option key={r} value={r}>{r}</option>)}</select>
        </label>
        <label className="form-row"><span className="form-label">{a.page.appFee}</span>
          <input value={v.appFee} inputMode="numeric" aria-invalid={!moneyOk(v.appFee)} onChange={(e) => setFee(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{a.page.agencyFee}</span>
          <input value={v.agencyFee} inputMode="numeric" aria-invalid={!moneyOk(v.agencyFee)} onChange={(e) => onChange({ ...v, agencyFee: e.target.value })} /></label>
      </div>
      <label className="form-row"><span className="form-label">{a.page.appFeeText}</span>
        <input value={v.appFeeText} maxLength={300} onChange={(e) => onChange({ ...v, appFeeText: e.target.value })} />
        <small className="muted">{a.appFeeHint}</small></label>
      <div className="stack-sm">
        <span className="form-label">{a.tuition}</span>
        <p className="muted small">{a.tuitionHint}</p>
        {v.rows.length === 0 ? <p className="muted small">{a.noRows}</p> : (
          <div className="tuition-scroll">
            <table className="table tuition-rows">
              <thead><tr>{(['group', 'appliesTo', 'perSemester', 'oneTime', 'notes'] as const).map((k) => <th key={k}>{a.row[k]}</th>)}<th aria-label={a.removeRow} /></tr></thead>
              <tbody>
                {v.rows.map((r, i) => (
                  <tr key={i}>
                    <td><input value={r.group} maxLength={200} aria-label={a.row.group} aria-invalid={!r.group.trim()} onChange={(e) => setRow(i, { ...r, group: e.target.value })} /></td>
                    <td><input value={r.appliesTo} maxLength={300} aria-label={a.row.appliesTo} onChange={(e) => setRow(i, { ...r, appliesTo: e.target.value })} /></td>
                    <td><input value={r.perSemester} inputMode="numeric" className="num" aria-label={a.row.perSemester} aria-invalid={!moneyOk(r.perSemester)} onChange={(e) => setRow(i, { ...r, perSemester: e.target.value })} /></td>
                    <td><input value={r.oneTime} inputMode="numeric" className="num" aria-label={a.row.oneTime} aria-invalid={!moneyOk(r.oneTime)} onChange={(e) => setRow(i, { ...r, oneTime: e.target.value })} /></td>
                    <td><input value={r.notes} maxLength={500} aria-label={a.row.notes} onChange={(e) => setRow(i, { ...r, notes: e.target.value })} /></td>
                    <td><button className="icon-btn icon-btn-sm" title={a.removeRow} aria-label={a.removeRow} onClick={() => onChange({ ...v, rows: v.rows.filter((_, j) => j !== i) })}><Trash2 size={15} /></button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <div className="row-actions">
          <button className="btn btn-sm" onClick={() => onChange({ ...v, rows: [...v.rows, { group: '', appliesTo: '', perSemester: '', oneTime: '', basis: '', notes: '' }] })}><Plus size={14} /> {a.addRow}</button>
          {per.length > 0 && <span className="muted small">{a.range(won(Math.min(...per)), won(Math.max(...per)))}</span>}
        </div>
      </div>
    </div>
  );
}

// The Сургууль tab's add and edit dialogs (MU-6). The app reads each university's pages (app.school_pages), not the
// school row, so the editor changes both: the school (name, flags, a language centre's app details) and each page
// (the name, region and fees the app shows). Routes: POST /admin/v1/schools, GET/PATCH /admin/v1/schools/{id},
// PATCH /admin/v1/schools/{id}/pages/{pageID}.

import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import type { AdminSchoolDetail, AdminSchoolPage } from '@eduline/api';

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

/** Edit one school: its own fields, a language centre's app details, and each app page. */
export function EditSchool({ id, onClose }: { id: string; onClose: () => void }) {
  const a = useAppT().schoolEdit;
  const q = useQuery({ queryKey: schoolKey(id), queryFn: () => api.get<AdminSchoolDetail>(`/api/app/schools/${id}`) });
  return (
    <Modal size="lg" title={q.data ? q.data.name : a.edit} onClose={onClose}>
      {q.isLoading && <Skeleton lines={6} />}
      {q.error && <AppError error={q.error} onRetry={() => q.refetch()} />}
      {q.data && (
        <div className="stack">
          <SchoolFields school={q.data} />
          {q.data.kind === 'language_school' && <LanguageDetails school={q.data} />}
          {(q.data.kind === 'university' || q.data.kind === 'college' || q.data.pages.length > 0) && (
            <>
              <h3>{a.pages}</h3>
              <p className="muted small">{a.pagesHint}</p>
              {q.data.pages.length === 0 && <p className="muted">{a.noPages}</p>}
              {q.data.pages.map((p) => <PageFields key={p.id} schoolId={id} page={p} />)}
            </>
          )}
        </div>
      )}
    </Modal>
  );
}

function useSave(id: string, path: string) {
  const a = useAppT().schoolEdit;
  const toast = useToast();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: Record<string, unknown>) => api.patch(path, body),
    onSuccess: () => {
      toast(a.saved, 'ok');
      void qc.invalidateQueries({ queryKey: schoolKey(id) });
      void qc.invalidateQueries({ queryKey: ['app', 'schools'] });
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });
}

function SchoolFields({ school: s }: { school: AdminSchoolDetail }) {
  const a = useAppT().schoolEdit;
  const [name, setName] = useState(s.name);
  const [nameKo, setNameKo] = useState(s.nameKo ?? '');
  const [city, setCity] = useState(s.city);
  const [scholarship, setScholarship] = useState(s.hasScholarship);
  const [dorm, setDorm] = useState(s.hasDorm);
  const save = useSave(s.id, `/api/app/schools/${s.id}`);
  return (
    <div className="card stack">
      <h3>{a.school} · {a.kinds[s.kind] ?? s.kind}</h3>
      <div className="grid-2">
        <label className="form-row"><span className="form-label">{a.name}</span><input value={name} maxLength={200} onChange={(e) => setName(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{a.nameKo}</span><input value={nameKo} maxLength={200} onChange={(e) => setNameKo(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{a.city}</span><input value={city} onChange={(e) => setCity(e.target.value)} /></label>
        <span className="checks">
          <label className="check"><input type="checkbox" checked={scholarship} onChange={(e) => setScholarship(e.target.checked)} /> {a.scholarship}</label>
          <label className="check"><input type="checkbox" checked={dorm} onChange={(e) => setDorm(e.target.checked)} /> {a.dorm}</label>
        </span>
      </div>
      <div><button className="btn btn-primary btn-sm" disabled={!name.trim() || save.isPending}
        onClick={() => save.mutate({ name: name.trim(), nameKo: nameKo.trim(), city: city.trim(), hasScholarship: scholarship, hasDorm: dorm })}>{a.save}</button></div>
    </div>
  );
}

type Details = {
  shortName?: string; fullName?: string; district?: string; openTerm?: string; dormNote?: string; paymentNote?: string;
  installments?: boolean; noDorm?: boolean; fees?: { registration?: string; tuition?: string; dorm?: string };
};

function LanguageDetails({ school: s }: { school: AdminSchoolDetail }) {
  const a = useAppT().schoolEdit;
  const [d, setD] = useState<Details>((s.details ?? {}) as Details);
  const save = useSave(s.id, `/api/app/schools/${s.id}`);
  const text = (k: 'shortName' | 'fullName' | 'district' | 'dormNote' | 'paymentNote') => (
    <label className="form-row"><span className="form-label">{a.details[k]}</span>
      <input value={d[k] ?? ''} maxLength={300} onChange={(e) => setD({ ...d, [k]: e.target.value })} /></label>
  );
  const fee = (k: 'registration' | 'tuition' | 'dorm') => (
    <label className="form-row"><span className="form-label">{a.details[k === 'dorm' ? 'dormFee' : k]}</span>
      <input value={d.fees?.[k] ?? ''} placeholder="₩" onChange={(e) => setD({ ...d, fees: { ...d.fees, [k]: e.target.value } })} /></label>
  );
  // Empty text is removed (null), so the app says "ask your consultant" again.
  const body = () => {
    const out: Record<string, unknown> = {};
    for (const k of ['shortName', 'fullName', 'district', 'openTerm', 'dormNote', 'paymentNote'] as const) out[k] = d[k]?.trim() || null;
    out.installments = !!d.installments;
    out.noDorm = !!d.noDorm;
    const fees = Object.fromEntries(Object.entries(d.fees ?? {}).filter(([, v]) => v?.trim()).map(([k, v]) => [k, v!.trim()]));
    out.fees = Object.keys(fees).length ? fees : null;
    return { details: out };
  };
  return (
    <div className="card stack">
      <h3>{a.lang}</h3>
      <p className="muted small">{a.langHint}</p>
      <div className="grid-2">
        {text('shortName')}{text('fullName')}{text('district')}
        <label className="form-row"><span className="form-label">{a.details.openTerm}</span>
          <select value={d.openTerm ?? ''} onChange={(e) => setD({ ...d, openTerm: e.target.value || undefined })}>
            <option value="">{a.noOpenTerm}</option>
            {TERMS.map((t) => <option key={t} value={t}>{t}</option>)}
          </select>
        </label>
        {fee('registration')}{fee('tuition')}{fee('dorm')}{text('paymentNote')}{text('dormNote')}
        <span className="checks">
          <label className="check"><input type="checkbox" checked={!!d.installments} onChange={(e) => setD({ ...d, installments: e.target.checked })} /> {a.details.installments}</label>
          <label className="check"><input type="checkbox" checked={!!d.noDorm} onChange={(e) => setD({ ...d, noDorm: e.target.checked })} /> {a.details.noDorm}</label>
        </span>
      </div>
      <div><button className="btn btn-primary btn-sm" disabled={save.isPending} onClick={() => save.mutate(body())}>{a.save}</button></div>
    </div>
  );
}

const TEXT_FIELDS = ['name', 'koreanName', 'campus', 'intake', 'semesterStart'] as const;
const MONEY_FIELDS = ['tuitionMin', 'tuitionMax', 'appFee', 'agencyFee'] as const;

function PageFields({ schoolId, page: p }: { schoolId: string; page: AdminSchoolPage }) {
  const a = useAppT().schoolEdit;
  const [v, setV] = useState<Record<string, string>>(() => {
    const o: Record<string, string> = { region: p.region };
    for (const k of TEXT_FIELDS) o[k] = (p[k] as string | undefined) ?? '';
    for (const k of MONEY_FIELDS) o[k] = p[k] == null ? '' : String(p[k]);
    return o;
  });
  const save = useSave(schoolId, `/api/app/schools/${schoolId}/pages/${encodeURIComponent(p.id)}`);
  const bad = MONEY_FIELDS.some((k) => v[k] !== '' && !/^\d+$/.test(v[k].replace(/[\s,]/g, '')));
  const body = () => {
    const out: Record<string, unknown> = { region: v.region };
    for (const k of TEXT_FIELDS) out[k] = v[k].trim();
    for (const k of MONEY_FIELDS) out[k] = v[k].trim() === '' ? null : Number(v[k].replace(/[\s,]/g, ''));
    return out;
  };
  return (
    <div className="card stack">
      <b>{a.levels[p.level] ?? p.level} · <span className="muted small">{p.id}</span></b>
      <div className="grid-2">
        {TEXT_FIELDS.map((k) => (
          <label key={k} className="form-row"><span className="form-label">{a.page[k]}</span>
            <input value={v[k]} maxLength={k === 'name' ? 200 : 300} placeholder={k === 'semesterStart' ? '2027-03-02' : undefined} onChange={(e) => setV({ ...v, [k]: e.target.value })} /></label>
        ))}
        <label className="form-row"><span className="form-label">{a.page.region}</span>
          <select value={v.region} onChange={(e) => setV({ ...v, region: e.target.value })}>{REGIONS.map((r) => <option key={r} value={r}>{r}</option>)}</select>
        </label>
        {MONEY_FIELDS.map((k) => (
          <label key={k} className="form-row"><span className="form-label">{a.page[k]}</span>
            <input value={v[k]} inputMode="numeric" onChange={(e) => setV({ ...v, [k]: e.target.value })} /></label>
        ))}
      </div>
      <div><button className="btn btn-primary btn-sm" disabled={!v.name.trim() || bad || save.isPending} onClick={() => save.mutate(body())}>{a.save}</button></div>
    </div>
  );
}

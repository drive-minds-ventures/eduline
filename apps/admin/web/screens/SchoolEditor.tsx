// One school, everything the student app shows about it (/app/schools/{id}): a tab per part, one Save for all of it.
// A university has a page per level (bachelor's, master's, college) and a list of required papers per degree; a
// language centre only its own details. Routes: /admin/v1/schools/{id}, …/pages/{pageID}, …/requirements/{degree},
// …/history. The server works out the totals the app shows and refuses a save over someone else's.
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { Link, useParams } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowLeft, ArrowUp, ChevronDown, Copy, Plus, Search, Trash2, Undo2 } from 'lucide-react';

import type { AdminSchoolDetail, SchoolChange, SchoolPage, SchoolPageProgram, SchoolRequirement, SchoolRequirements } from '@eduline/api';

import { api, ApiError } from '../api';
import { useAppT } from '../appText';
import { AppError } from '../components/AppPanel';
import { Badge, Callout, Card, EmptyState, Modal, Segmented, Skeleton, useToast } from '../components/ui';
import { changedSections, changeLines, papersToCopy, rowName, staleProgrammes, withTuition, type FullContent } from '../schoolEdits';
import { useSchoolT } from '../schoolText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import type { AppSchool, Page } from '../../shared/appapi';

export const REGIONS = ['Seoul', 'Incheon', 'Gyeonggi', 'Daegu', 'Busan', 'Daejeon', 'Chungnam', 'Gyeongbuk'];
const TERMS = ['Хавар', 'Зун', 'Намар', 'Өвөл'];
const SECTIONS = ['mn', 'mn_plus', 'kr', 'kr_extra', 'kr_after_interview', 'kr_after_admission'] as const;
const GRAD_ONLY = ['Degree levels offered', "Academic eligibility – Master's", 'Academic eligibility – PhD', 'Professor contact / recommendation'];
const NOT_GRAD = ['Academic eligibility – Freshman', 'Academic eligibility – Transfer'];

type Level = 'undergrad' | 'grad' | 'college';
type Row = Record<string, any>;
type Tab = 'general' | 'documents' | 'rounds' | 'requirements' | 'programs' | 'tuition' | 'scholarships' | 'dorms' | 'history';
const PAGE_TABS: Tab[] = ['general', 'documents', 'rounds', 'requirements', 'programs', 'tuition', 'scholarships', 'dorms', 'history'];

const won = (n: number) => `₩${n.toLocaleString('en-US')}`;
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const degreeOf = (l: Level) => (l === 'grad' ? 'ma' : 'ba');

export function SchoolEditor({ canEdit }: { canEdit: boolean }) {
  const { id = '' } = useParams();
  const s = useSchoolT();
  const school = useQuery({ queryKey: ['app', 'school', id], queryFn: () => api.get<AdminSchoolDetail>(`/api/app/schools/${id}`), refetchOnWindowFocus: false });
  const [tab, setTab] = useState<Tab>('general');
  if (school.isLoading) return <Skeleton lines={6} />;
  if (school.error) return <AppError error={school.error} onRetry={() => school.refetch()} />;
  const d = school.data!;
  const paged = d.kind === 'university' || d.kind === 'college';
  const levels: Level[] = !paged ? [] : [...new Set<Level>([...d.pages.map((p) => p.level), ...(d.kind === 'college' ? ['college' as const] : ['undergrad' as const, 'grad' as const])])];
  // Two campuses can have a page each for one level: then the pages are told apart by name.
  const choices = levels.flatMap((l) => {
    const pages = d.pages.filter((p) => p.level === l);
    return pages.length > 1 ? pages.map((p) => ({ value: p.id, label: `${s.levels[l]} · ${p.name}`, level: l, page: p.id as string | undefined })) : [{ value: l as string, label: s.levels[l], level: l, page: pages[0]?.id }];
  });
  return <SchoolForm key={id} school={d} choices={choices} tab={tab} setTab={setTab} canEdit={canEdit} />;
}

type Choice = { value: string; label: string; level: Level; page?: string };

function SchoolForm({ school, choices, tab, setTab, canEdit }: {
  school: AdminSchoolDetail; choices: Choice[]; tab: Tab; setTab: (t: Tab) => void; canEdit: boolean;
}) {
  const s = useSchoolT();
  const [picked, setPicked] = useState(() => (choices.find((c) => c.page) ?? choices[0])?.value);
  const [dirty, setDirty] = useState(false);
  useLeaveGuard(dirty, s.leave);
  const choice = choices.find((c) => c.value === picked) ?? choices[0];
  const pick = (v: string) => { if (!dirty || window.confirm(s.leave)) { setDirty(false); setPicked(v); } };
  return (
    <div className="stack school-editor">
      <div className="xbar">
        <Link to="/app/schools" className="btn btn-sm"><ArrowLeft size={15} /> {s.back}</Link>
        <h2 className="school-name">{school.name}</h2>
        <Badge tone={school.published ? 'success' : 'neutral'}>{school.published ? s.inApp : s.hidden}</Badge>
        {choices.length > 1 && <Segmented size="sm" value={picked!} options={choices.map((c) => ({ value: c.value, label: c.label }))} onChange={pick} />}
      </div>
      {!canEdit && <Callout tone="info">{s.readOnly}</Callout>}
      <LevelLoader key={picked ?? 'school'} school={school} choice={choice} tab={tab} setTab={setTab} canEdit={canEdit} setDirty={setDirty} />
    </div>
  );
}

/** Asks before leaving with unsaved edits: closing the tab, or a link inside the dashboard. */
function useLeaveGuard(dirty: boolean, question: string) {
  useEffect(() => {
    if (!dirty) return;
    const unload = (e: BeforeUnloadEvent) => e.preventDefault();
    const click = (e: MouseEvent) => {
      const a = (e.target as Element).closest?.('a[href]');
      if (a && a.getAttribute('target') !== '_blank' && !window.confirm(question)) { e.preventDefault(); e.stopPropagation(); }
    };
    window.addEventListener('beforeunload', unload);
    document.addEventListener('click', click, true);
    return () => { window.removeEventListener('beforeunload', unload); document.removeEventListener('click', click, true); };
  }, [dirty, question]);
}

type LoaderProps = { school: AdminSchoolDetail; choice?: Choice; tab: Tab; setTab: (t: Tab) => void; canEdit: boolean; setDirty: (d: boolean) => void };

function LevelLoader(p: LoaderProps) {
  const { school, choice } = p;
  const page = useQuery({
    queryKey: ['app', 'school', school.id, 'page', choice?.page], enabled: !!choice?.page, refetchOnWindowFocus: false, staleTime: 0, gcTime: 0,
    queryFn: () => api.get<SchoolPage>(`/api/app/schools/${school.id}/pages/${encodeURIComponent(choice!.page!)}`),
  });
  const degree = choice && degreeOf(choice.level);
  const papers = useQuery({
    queryKey: ['app', 'school', school.id, 'papers', degree], enabled: !!degree, refetchOnWindowFocus: false, staleTime: 0, gcTime: 0,
    queryFn: () => api.get<SchoolRequirements>(`/api/app/schools/${school.id}/requirements/${degree}`),
  });
  const error = page.error || papers.error;
  if (error) return <AppError error={error} onRetry={() => { void page.refetch(); void papers.refetch(); }} />;
  if (page.isFetching || papers.isFetching) return <Skeleton lines={6} />;
  // A fresh read (after a save or an undo) starts a fresh form.
  return <Editor key={`${page.data?.updatedAt}|${papers.data?.updatedAt}|${JSON.stringify([school.name, school.nameKo, school.city, school.hasScholarship, school.hasDorm, school.details])}`} {...p} page={page.data} papers={papers.data} />;
}

type SchoolDraft = { name: string; nameKo: string; city: string; hasScholarship: boolean; hasDorm: boolean; details: Row };
type Draft = { school: SchoolDraft; content?: FullContent; pageAt?: string; docs?: SchoolRequirement[]; docsAt?: string };

function Editor({ school, choice, tab, setTab, canEdit, setDirty, page, papers }: LoaderProps & { page?: SchoolPage; papers?: SchoolRequirements }) {
  const s = useSchoolT();
  const toast = useToast();
  const qc = useQueryClient();
  const [base, setBase] = useState<Draft>(() => ({
    school: { name: school.name, nameKo: school.nameKo ?? '', city: school.city, hasScholarship: school.hasScholarship, hasDorm: school.hasDorm, details: school.details as Row },
    content: page?.content as FullContent | undefined, pageAt: page?.updatedAt, docs: papers?.documents, docsAt: papers?.updatedAt,
  }));
  const [draft, setDraft] = useState(base);
  const dirty = !same(base, draft);
  useEffect(() => { setDirty(dirty); }, [dirty, setDirty]);
  const setContent = (c: Partial<FullContent>) => setDraft((x) => ({ ...x, content: { ...x.content!, ...c } }));
  const reload = () => { setDirty(false); void qc.invalidateQueries({ queryKey: ['app', 'school', school.id] }); void qc.invalidateQueries({ queryKey: ['app', 'schools'] }); };
  const url = `/api/app/schools/${school.id}`;
  const save = useMutation({
    mutationFn: async () => {
      const content = base.content && changedSections(base.content, draft.content!);
      // What is saved becomes the new starting point at once: if a later part is refused, saving again sends only the rest.
      const saved = (part: Partial<Draft>) => { setBase((x) => ({ ...x, ...part })); setDraft((x) => ({ ...x, ...part })); };
      if (content) {
        const r = await api.put<SchoolPage>(`${url}/pages/${encodeURIComponent(page!.id)}`, { updatedAt: base.pageAt, content });
        saved({ content: r.content as FullContent, pageAt: r.updatedAt });
      }
      if (!same(base.docs, draft.docs)) {
        const r = await api.put<SchoolRequirements>(`${url}/requirements/${papers!.degree}`, { updatedAt: base.docsAt, documents: draft.docs });
        saved({ docs: r.documents, docsAt: r.updatedAt });
      }
      if (!same(base.school, draft.school)) {
        const { details, ...rest } = draft.school;
        // A cleared detail is removed (null), so the app says "ask your consultant" again.
        const changed = Object.fromEntries([...new Set([...Object.keys(base.school.details), ...Object.keys(details)])].filter((k) => !same(base.school.details[k], details[k])).map((k) => [k, details[k] || details[k] === false ? details[k] : null]));
        await api.patch(url, { ...rest, ...(Object.keys(changed).length ? { details: changed } : {}) });
      }
    },
    onSuccess: () => { toast(s.saved); reload(); },
  });
  const addPage = useMutation({
    mutationFn: () => api.post(`${url}/pages`, { level: choice!.level }),
    onSuccess: reload, onError: (e) => toast((e as Error).message, 'error'),
  });
  const c = draft.content;
  const counts: Partial<Record<Tab, number>> = {
    documents: draft.docs?.filter((x) => x.kind === 'document').length, rounds: c?.rounds.length, programs: c?.programs.filter((p) => !p.removed).length,
    tuition: c?.tuition.length, scholarships: c?.scholarships.length, dorms: c?.dorms.length,
  };
  const tabs = choice ? PAGE_TABS : (['general'] as Tab[]);
  const at = tabs.includes(tab) ? tab : 'general';
  const conflict = save.error instanceof ApiError && save.error.code === 'changed_since';
  const needsPage = !!choice && !c && at !== 'documents' && at !== 'history';
  return (
    <>
      {tabs.length > 1 && (
        <div className="tabs" role="tablist">
          {tabs.map((x) => <button key={x} type="button" role="tab" aria-selected={at === x} onClick={() => setTab(x)}>{s.tabs[x]}{counts[x] !== undefined && <span className="btn-n">{counts[x]}</span>}</button>)}
        </div>
      )}
      <fieldset disabled={!canEdit || save.isPending} className="school-fields stack">
        {needsPage && <EmptyState title={s.noPage} action={canEdit ? <button type="button" className="btn btn-primary" disabled={addPage.isPending || dirty} onClick={() => addPage.mutate()}><Plus size={15} /> {s.addPage}</button> : undefined} />}
        {at === 'general' && c && <General value={c.basics} set={(basics) => setContent({ basics })} />}
        {at === 'general' && <SchoolRecord kind={school.kind} value={draft.school} set={(x) => setDraft({ ...draft, school: x })} />}
        {at === 'documents' && papers && <Documents schoolId={school.id} degree={papers.degree} docs={draft.docs!} set={(docs) => setDraft((x) => ({ ...x, docs }))} />}
        {at === 'rounds' && c && <Rounds rows={c.rounds} set={(rounds) => setContent({ rounds })} />}
        {at === 'requirements' && c && <Requirements content={c} grad={choice?.level === 'grad'} set={setContent} />}
        {at === 'programs' && c && <Programs rows={c.programs} grad={choice?.level === 'grad'} set={(programs) => setContent({ programs })} />}
        {at === 'tuition' && c && <Tuition base={base.content!} content={c} set={setContent} />}
        {at === 'scholarships' && c && (
          <Rows rows={c.scholarships} set={(x) => setContent({ scholarships: x as FullContent['scholarships'] })} blank={{ type: '', benefit: '', section: 'new' }}
            summary={(r) => [s.scholSections[r.section], r.benefit]} fields={(r, set) => (
              <>
                <Text k="type" r={r} set={set} /><Text k="benefit" r={r} set={set} /><Pick k="section" r={r} set={set} options={s.scholSections} />
                <Text k="criterion" r={r} set={set} /><Text k="appliesTo" r={r} set={set} /><Text k="track" r={r} set={set} />
                <Text k="when" r={r} set={set} /><Text k="period" r={r} set={set} /><Text k="notes" r={r} set={set} />
              </>
            )} />
        )}
        {at === 'dorms' && c && (
          <Rows rows={c.dorms} set={(x) => setContent({ dorms: x as FullContent['dorms'] })} blank={{ name: '', fee: null }}
            summary={(r) => [r.room, r.fee ? won(r.fee) : '', r.period]} fields={(r, set) => (
              <><Text k="name" r={r} set={set} /><Text k="room" r={r} set={set} /><Money k="fee" r={r} set={set} /><Text k="period" r={r} set={set} /><Text k="notes" r={r} set={set} /></>
            )} />
        )}
      </fieldset>
      {at === 'history' && <History schoolId={school.id} canEdit={canEdit && !dirty} onUndone={reload} />}
      {(dirty || save.error) && canEdit && (
        <div className="school-save">
          {save.error ? <span className="form-error">{conflict ? s.changedSince : (save.error as Error).message}</span> : <span>{s.unsaved}</span>}
          {conflict ? <button type="button" className="btn" onClick={reload}>{s.reload}</button>
            : <button type="button" className="btn" disabled={save.isPending} onClick={() => { save.reset(); setDraft(base); }}>{s.undoEdits}</button>}
          <button type="button" className="btn btn-primary" disabled={!dirty || save.isPending || conflict} onClick={() => save.mutate()}>{save.isPending ? s.saving : s.save}</button>
        </div>
      )}
    </>
  );
}

/* ───────────── Fields ───────────── */

type FieldProps = { k: string; r: Row; set: (r: any) => void; label?: string };

function Labelled({ k, label, wide, children }: { k: string; label?: string; wide?: boolean; children: ReactNode }) {
  const s = useSchoolT();
  return <label className={`form-row ${wide ? 'school-wide' : ''}`}><span className="form-label">{label ?? s.f[k] ?? k}</span>{children}</label>;
}

/** Optional text: emptied, the key goes away, as the app's data has it. */
const withText = (r: Row, k: string, v: string) => ({ ...r, [k]: v === '' && !['name', 'type', 'group', 'benefit', 'title', 'label', 'url', 'form', 'how', 'where', 'number', 'koreanName', 'campus', 'intake', 'semesterStart', 'appFeeText', 'nameKo', 'city'].includes(k) ? undefined : v });

/** Fields that hold sentences get room for them. */
const SENTENCES = new Set(['notes', 'appFeeText', 'topikNote', 'levelNote', 'ieltsNote', 'gradNote', 'paymentNote', 'dormNote', 'criterion', 'when', 'selection', 'language', 'tuitionText']);

function Text({ k, r, set, label }: FieldProps) {
  if (SENTENCES.has(k)) return <Long k={k} label={label} r={r} set={set} rows={1} />;
  return <Labelled k={k} label={label}><input value={r[k] ?? ''} onChange={(e) => set(withText(r, k, e.target.value))} /></Labelled>;
}

function Long({ k, r, set, label, rows = 2 }: FieldProps & { rows?: number }) {
  const v = String(r[k] ?? '');
  return <Labelled k={k} label={label} wide><textarea rows={Math.min(8, Math.max(rows, v.split('\n').length, Math.ceil(v.length / 110)))} value={v} onChange={(e) => set(withText(r, k, e.target.value))} /></Labelled>;
}

/** A whole amount in won: shown with commas, empty = not known. */
function Money({ k, r, set, label }: FieldProps) {
  return (
    <Labelled k={k} label={label}>
      <input inputMode="numeric" value={r[k] == null ? '' : Number(r[k]).toLocaleString('en-US')}
        onChange={(e) => { const n = e.target.value.replace(/\D/g, '').slice(0, 10); set({ ...r, [k]: n === '' ? null : Number(n) }); }} />
    </Labelled>
  );
}

function Pick({ k, r, set, label, options, none }: FieldProps & { options: Record<string, string>; none?: string }) {
  return (
    <Labelled k={k} label={label}>
      <select value={r[k] ?? ''} onChange={(e) => set({ ...r, [k]: e.target.value || undefined })}>
        {none !== undefined && <option value="">{none}</option>}
        {Object.entries(options).map(([v, l]) => <option key={v} value={v}>{l}</option>)}
      </select>
    </Labelled>
  );
}

/** A score that may be absent (null) or any (0). */
function Score({ k, r, set, values }: FieldProps & { values: number[] }) {
  const s = useSchoolT();
  const v = r[k] as number | null;
  const all = v != null && !values.includes(v) ? [...values, v].sort((a, b) => a - b) : values;
  return (
    <Labelled k={k}>
      <select value={v ?? ''} onChange={(e) => set({ ...r, [k]: e.target.value === '' ? null : Number(e.target.value) })}>
        <option value="">{s.none}</option>
        {all.map((n) => <option key={n} value={n}>{n === 0 ? s.any : n}</option>)}
      </select>
    </Labelled>
  );
}

function Check({ k, r, set, label }: FieldProps) {
  const s = useSchoolT();
  return <label className="check"><input type="checkbox" checked={!!r[k]} onChange={(e) => set({ ...r, [k]: e.target.checked })} /> {label ?? s.f[k]}</label>;
}

function DateField({ k, r, set }: FieldProps) {
  return <Labelled k={k}><input type="date" value={r[k] ?? ''} onChange={(e) => set({ ...r, [k]: e.target.value || null })} /></Labelled>;
}

/** Several of a few options (languages, degrees), kept in the options' order. */
function Several({ k, r, set, options, onSet }: FieldProps & { options: Record<string, string>; onSet?: (v: string[]) => Row }) {
  const s = useSchoolT();
  const v = r[k] as string[];
  return (
    <div className="form-row"><span className="form-label">{s.f[k]}</span>
      <span className="checks">{Object.entries(options).map(([o, l]) => (
        <label key={o} className="check"><input type="checkbox" checked={v.includes(o)} onChange={() => {
          const next = Object.keys(options).filter((x) => (x === o ? !v.includes(o) : v.includes(x)));
          set({ ...r, [k]: next, ...onSet?.(next) });
        }} /> {l}</label>
      ))}</span>
    </div>
  );
}

/** A row that opens to its fields. */
function Fold({ title, sub, open, setOpen, actions, dim, children }: { title: string; sub?: ReactNode[]; open: boolean; setOpen: (o: boolean) => void; actions?: ReactNode; dim?: boolean; children: ReactNode }) {
  const parts = (sub || []).filter(Boolean);
  return (
    <li className={`xrow-wrap ${open ? 'xrow-open' : ''}`}>
      <div className={`xrow ${dim ? 'xrow-dim' : ''}`}>
        <button type="button" className="xrow-main" aria-expanded={open} onClick={() => setOpen(!open)}>
          <span className="xrow-text"><span className="xrow-name">{title || '…'}</span>{parts.length > 0 && <span className="xrow-sub">{parts.map((x, i) => <span key={i}>{x}</span>)}</span>}</span>
          <ChevronDown size={16} className="xrow-chev" />
        </button>
        {actions && <span className="xrow-act">{actions}</span>}
      </div>
      {open && <div className="school-grid school-open">{children}</div>}
    </li>
  );
}

function Act({ label, onClick, disabled, children }: { label: string; onClick: () => void; disabled?: boolean; children: ReactNode }) {
  return <button type="button" className="icon-btn icon-btn-xs" title={label} aria-label={label} disabled={disabled} onClick={onClick}>{children}</button>;
}

function moved<T>(xs: T[], i: number, by: number): T[] {
  const out = [...xs];
  const [x] = out.splice(i, 1);
  out.splice(i + by, 0, x);
  return out;
}

/** Tuition groups, scholarships, dorms, rounds: rows to add, open, reorder and remove. */
function Rows({ rows, set, blank, summary, fields, hint }: { rows: Row[]; set: (r: Row[]) => void; blank: Row; summary: (r: Row) => ReactNode[]; fields: (r: Row, set: (r: Row) => void) => ReactNode; hint?: string }) {
  const s = useSchoolT();
  const [open, setOpen] = useState<number>();
  return (
    <div className="stack">
      {hint && <p className="muted small">{hint}</p>}
      {rows.length === 0 && <p className="muted">{s.empty}</p>}
      {rows.length > 0 && (
        <div className="card card-flush"><ul className="xlist">
          {rows.map((r, i) => (
            <Fold key={i} title={rowName(r)} sub={summary(r)} open={open === i} setOpen={(o) => setOpen(o ? i : undefined)} actions={
              <>
                <Act label={s.up} disabled={i === 0} onClick={() => { set(moved(rows, i, -1)); setOpen(undefined); }}><ArrowUp size={15} /></Act>
                <Act label={s.down} disabled={i === rows.length - 1} onClick={() => { set(moved(rows, i, 1)); setOpen(undefined); }}><ArrowDown size={15} /></Act>
                <Act label={s.remove} onClick={() => { set(rows.filter((_, j) => j !== i)); setOpen(undefined); }}><Trash2 size={15} /></Act>
              </>
            }>{fields(r, (x) => set(rows.map((y, j) => (j === i ? x : y))))}</Fold>
          ))}
        </ul></div>
      )}
      <div><button type="button" className="btn" onClick={() => { set([...rows, { ...blank }]); setOpen(rows.length); }}><Plus size={15} /> {s.add}</button></div>
    </div>
  );
}

/* ───────────── Tabs ───────────── */

function General({ value: v, set }: { value: FullContent['basics']; set: (v: FullContent['basics']) => void }) {
  const s = useSchoolT();
  return (
    <>
      <p className="muted small">{s.appDelay}</p>
      <Card>
        <div className="school-grid">
          <Text k="name" r={v} set={set} /><Text k="koreanName" r={v} set={set} />
          <Pick k="region" r={v} set={set} options={Object.fromEntries(REGIONS.map((x) => [x, x]))} />
          <Text k="campus" r={v} set={set} /><Text k="intake" r={v} set={set} /><Text k="semesterStart" r={v} set={set} />
          <Money k="appFee" r={v} set={set} /><Text k="appFeeText" r={v} set={set} /><Money k="agencyFee" r={v} set={set} />
          <Labelled k="scholMax"><input type="number" min={0} max={100} value={v.scholMax} onChange={(e) => set({ ...v, scholMax: Math.min(100, Math.max(0, Math.round(Number(e.target.value)))) })} /></Labelled>
          <Pick k="interview" r={v} set={set} options={s.interview} />
          <span className="checks school-wide">{['fullScholarship', 'english', 'topikNotRequired', 'womenOnly'].map((k) => <Check key={k} k={k} r={v} set={set} />)}</span>
        </div>
      </Card>
      <Card title={s.f.maps}>
        <div className="stack-sm">
          {v.maps.map((m, i) => (
            <div key={i} className="school-line">
              <input value={m.label} placeholder={s.f.label} aria-label={s.f.label} onChange={(e) => set({ ...v, maps: v.maps.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)) })} />
              <input value={m.url} placeholder={s.f.url} aria-label={s.f.url} onChange={(e) => set({ ...v, maps: v.maps.map((x, j) => (j === i ? { ...x, url: e.target.value } : x)) })} />
              <Act label={s.remove} onClick={() => set({ ...v, maps: v.maps.filter((_, j) => j !== i) })}><Trash2 size={15} /></Act>
            </div>
          ))}
          <div><button type="button" className="btn btn-sm" onClick={() => set({ ...v, maps: [...v.maps, { label: '', url: '' }] })}><Plus size={14} /> {s.add}</button></div>
        </div>
      </Card>
    </>
  );
}

/** The staff's own record of the school and, for a language centre, the details the app shows. */
function SchoolRecord({ kind, value: v, set }: { kind: string; value: SchoolDraft; set: (v: SchoolDraft) => void }) {
  const s = useSchoolT();
  const a = useAppT().schoolEdit;
  const lang = kind === 'language_school';
  const d = v.details;
  const setD = (x: Row) => set({ ...v, details: x });
  const fee = (k: string, label: string) => (
    <Labelled k={k} label={label}><input placeholder="₩" value={d.fees?.[k] ?? ''} onChange={(e) => {
      const fees = { ...d.fees, [k]: e.target.value };
      if (!e.target.value) delete fees[k];
      setD({ ...d, fees: Object.keys(fees).length ? fees : undefined });
    }} /></Labelled>
  );
  return (
    <>
      <Card title={s.record}>
        {!lang && <p className="muted small">{s.recordHint}</p>}
        <div className="school-grid">
          <Text k="name" r={v} set={set} /><Text k="nameKo" r={v} set={set} /><Text k="city" r={v} set={set} />
          <span className="checks school-wide"><Check k="hasScholarship" r={v} set={set} /><Check k="hasDorm" r={v} set={set} /></span>
        </div>
      </Card>
      {lang && (
        <Card title={a.lang}>
          <p className="muted small">{a.langHint}</p>
          <div className="school-grid">
            {['shortName', 'fullName', 'district'].map((k) => <Text key={k} k={k} label={a.details[k]} r={d} set={setD} />)}
            <Pick k="openTerm" label={a.details.openTerm} r={d} set={setD} options={Object.fromEntries(TERMS.map((t) => [t, t]))} none={a.noOpenTerm} />
            {fee('registration', a.details.registration)}{fee('tuition', a.details.tuition)}{fee('dorm', a.details.dormFee)}
            <Text k="paymentNote" label={a.details.paymentNote} r={d} set={setD} /><Text k="dormNote" label={a.details.dormNote} r={d} set={setD} />
            <span className="checks school-wide"><Check k="installments" label={a.details.installments} r={d} set={setD} /><Check k="noDorm" label={a.details.noDorm} r={d} set={setD} /></span>
          </div>
        </Card>
      )}
    </>
  );
}

function Rounds({ rows, set }: { rows: FullContent['rounds']; set: (r: FullContent['rounds']) => void }) {
  const s = useSchoolT();
  const next = Math.max(0, ...rows.map((r) => r.n)) + 1;
  return (
    <Rows rows={rows} set={(x) => set(x as FullContent['rounds'])} hint={s.roundsHint} blank={{ n: next, start: null, end: null, closed: false, otherIntake: false }}
      summary={(r) => [r.start || r.end ? `${r.start ?? '…'} → ${r.end ?? '…'}` : s.none, r.closed && s.f.closed, r.otherIntake && s.f.otherIntake]} fields={(r, upd) => (
        <>
          <Labelled k="n"><input type="number" min={1} max={20} value={r.n} onChange={(e) => upd({ ...r, n: Math.max(1, Math.round(Number(e.target.value))) })} /></Labelled>
          <DateField k="start" r={r} set={upd} /><DateField k="end" r={r} set={upd} />
          <Text k="app" r={r} set={upd} /><Text k="doc" r={r} set={upd} /><Text k="res" r={r} set={upd} />
          <span className="checks school-wide"><Check k="closed" r={r} set={upd} /><Check k="otherIntake" r={r} set={upd} /></span>
        </>
      )} />
  );
}

function Requirements({ content: c, grad, set }: { content: FullContent; grad: boolean; set: (c: Partial<FullContent>) => void }) {
  const s = useSchoolT();
  const l = c.language;
  const setL = (language: FullContent['language']) => set({ language });
  const labels = Object.keys(s.overviewLabels).filter((k) => c.overview[k] || !(grad ? NOT_GRAD : GRAD_ONLY).includes(k));
  return (
    <>
      <Card title={s.language}>
        <p className="muted small">{s.languageHint}</p>
        <div className="school-grid">
          <Score k="topik" r={l} set={setL} values={[0, 1, 2, 3, 4, 5, 6]} /><Text k="topikNote" r={l} set={setL} />
          <Score k="level" r={l} set={setL} values={[0, 1, 2, 3, 4, 5, 6]} /><Text k="levelNote" r={l} set={setL} />
          <Score k="ielts" r={l} set={setL} values={[0, 4, 4.5, 5, 5.5, 6, 6.5, 7, 7.5, 8]} /><Text k="ieltsNote" r={l} set={setL} />
          <Score k="grad" r={l} set={setL} values={[2, 3, 4, 5, 6]} /><Text k="gradNote" r={l} set={setL} />
          <Labelled k="route" wide><input value={l.route ?? ''} onChange={(e) => setL({ ...l, route: e.target.value || null })} /></Labelled>
          <span className="checks school-wide">{['ieltsSomePrograms', 'atStart', 'noScore'].map((k) => <Check key={k} k={k} r={l} set={setL} />)}</span>
        </div>
      </Card>
      <Card title={s.overview}>
        <p className="muted small">{s.overviewHint}</p>
        <div className="stack">
          {labels.map((k) => (
            <Long key={k} k={k} label={s.overviewLabels[k]} r={c.overview} rows={1} set={(o: Row) => {
              // Emptied, the label goes away, so an untouched form still equals what was read.
              const next = { ...o } as Record<string, string>;
              if (!next[k]) delete next[k];
              set({ overview: next });
            }} />
          ))}
        </div>
      </Card>
    </>
  );
}

function Tuition({ base, content: c, set }: { base: FullContent; content: FullContent; set: (c: Partial<FullContent>) => void }) {
  const s = useSchoolT();
  return (
    <div className="stack">
      {staleProgrammes(base, c).map((x) => (
        <Callout key={x.was} tone="warning" action={<button type="button" className="btn btn-sm" onClick={() => set({ programs: withTuition(c.programs, x.was, x.now) })}>{s.alsoProgramsDo}</button>}>
          {s.alsoPrograms(x.count, won(x.was), won(x.now))}
        </Callout>
      ))}
      <Rows rows={c.tuition} set={(x) => set({ tuition: x as FullContent['tuition'] })} hint={s.tuitionHint} blank={{ group: '', perSemester: null, oneTime: null }}
        summary={(r) => [r.perSemester ? won(r.perSemester) : s.none, r.appliesTo]} fields={(r, upd) => (
          <><Text k="group" r={r} set={upd} /><Money k="perSemester" r={r} set={upd} /><Money k="oneTime" r={r} set={upd} /><Text k="appliesTo" r={r} set={upd} /><Text k="basis" r={r} set={upd} /><Text k="notes" r={r} set={upd} /></>
        )} />
    </div>
  );
}

function Programs({ rows, grad, set }: { rows: SchoolPageProgram[]; grad: boolean; set: (r: SchoolPageProgram[]) => void }) {
  const s = useSchoolT();
  const [q, setQ] = useState('');
  const [open, setOpen] = useState<number>();
  const studyFields = useQuery({ queryKey: ['app', 'study-fields'], staleTime: 60 * 60_000, queryFn: () => api.get<{ fields: Record<string, { title: string }> }>('/v1/study-fields') });
  const fieldNames = useMemo(() => Object.fromEntries(Object.entries(studyFields.data?.fields ?? {}).map(([k, v]) => [k, v.title] as const).sort((a, b) => a[1].localeCompare(b[1]))), [studyFields.data]);
  const words = q.trim().toLowerCase();
  const shown = rows.map((r, i) => ({ r, i })).filter(({ r, i }) => i === open || !words || `${r.name} ${r.nameMn ?? ''} ${r.college ?? ''}`.toLowerCase().includes(words));
  const upd = (i: number, x: Row) => set(rows.map((y, j) => (j === i ? (x as SchoolPageProgram) : y)));
  return (
    <div className="stack">
      <div className="xbar">
        <label className="app-search"><Search size={16} /><input value={q} onChange={(e) => setQ(e.target.value)} placeholder={s.searchPrograms} aria-label={s.searchPrograms} /></label>
        <button type="button" className="btn" onClick={() => { set([...rows, { id: '', name: '', langs: ['ko'], degrees: grad ? ['M'] : [], tuition: null, track: s.langs.ko }]); setOpen(rows.length); }}><Plus size={15} /> {s.add}</button>
      </div>
      {rows.some((r) => r.removed) && <p className="muted small">{s.removedHint}</p>}
      {shown.length === 0 ? <p className="muted">{s.empty}</p> : (
        <div className="card card-flush"><ul className="xlist">
          {shown.map(({ r, i }) => (
            <Fold key={i} title={r.nameMn || r.name} sub={[r.removed && s.f.removed, r.nameMn && r.name, r.college, r.tuition ? won(r.tuition) : r.tuitionText]} dim={r.removed} open={open === i} setOpen={(o) => setOpen(o ? i : undefined)} actions={
              r.removed ? <Act label={s.restore} onClick={() => { const { removed: _, ...x } = r; upd(i, x); }}><Undo2 size={15} /></Act>
                : <Act label={s.remove} onClick={() => { if (r.id) upd(i, { ...r, removed: true }); else set(rows.filter((_, j) => j !== i)); setOpen(undefined); }}><Trash2 size={15} /></Act>
            }>
              <Text k="name" label={s.f.programName} r={r} set={(x) => upd(i, x)} /><Text k="nameMn" r={r} set={(x) => upd(i, x)} /><Text k="college" r={r} set={(x) => upd(i, x)} />
              <Pick k="field" r={r} set={(x) => upd(i, x)} options={fieldNames} none={s.none} />
              <Money k="tuition" r={r} set={(x) => upd(i, x)} /><Text k="tuitionText" r={r} set={(x) => upd(i, x)} />
              <Text k="language" r={r} set={(x) => upd(i, x)} /><Text k="selection" r={r} set={(x) => upd(i, x)} /><Pick k="selectionKind" r={r} set={(x) => upd(i, x)} options={s.selectionKinds} none={s.none} />
              <Several k="langs" r={r} set={(x) => upd(i, x)} options={s.langs} onSet={(v) => ({ track: v.map((l) => TRACK[l]).join(' / ') || undefined })} />
              {grad ? <Several k="degrees" r={r} set={(x) => upd(i, x)} options={s.degreeNames} />
                : ['freshman', 'transfer'].map((k) => <Pick key={k} k={k} r={r} set={(x) => upd(i, x)} options={{ Y: s.yes, N: s.no }} none={s.none} />)}
              <Text k="track" r={r} set={(x) => upd(i, x)} /><Text k="notes" r={r} set={(x) => upd(i, x)} />
            </Fold>
          ))}
        </ul></div>
      )}
    </div>
  );
}
/** The teaching-language text the app shows is Mongolian, whatever language the dashboard is in. */
const TRACK: Record<string, string> = { ko: 'Солонгос', en: 'Англи', zh: 'Хятад' };

function Documents({ schoolId, degree, docs, set }: { schoolId: string; degree: 'ba' | 'ma'; docs: SchoolRequirement[]; set: (d: SchoolRequirement[]) => void }) {
  const s = useSchoolT();
  const t = s.documents;
  const [open, setOpen] = useState<number>();
  const [copying, setCopying] = useState(false);
  const upd = (i: number, x: Row) => set(docs.map((y, j) => (j === i ? (x as SchoolRequirement) : y)));
  // The next row up or down in the same section
  const swap = (i: number, by: 1 | -1) => {
    let j = i + by;
    while (docs[j] && docs[j].section !== docs[i].section) j += by;
    if (!docs[j]) return;
    const out = [...docs];
    [out[i], out[j]] = [out[j], out[i]];
    set(out);
    setOpen(undefined);
  };
  const add = (section: SchoolRequirement['section']) => {
    set([...docs, { code: '', section, kind: 'document', number: '', title: '', conditional: false, lines: [], parts: [] }]);
    setOpen(docs.length);
  };
  return (
    <div className="stack">
      <div className="xbar">
        <p className="xbar-text"><b>{t.forDegree[degree]}.</b> {t.hint}</p>
        <button type="button" className="btn" onClick={() => setCopying(true)}><Copy size={15} /> {t.copy}</button>
      </div>
      {docs.length === 0 && <Callout tone="warning">{t.none}</Callout>}
      {SECTIONS.map((section) => {
        const rows = docs.map((r, i) => ({ r, i })).filter(({ r }) => r.section === section);
        return (
          <Card key={section} flush title={t.sections[section]} count={rows.filter(({ r }) => r.kind === 'document').length}
            actions={<button type="button" className="btn btn-sm" onClick={() => add(section)}><Plus size={14} /> {t.add}</button>}>
            <ul className="xlist">
              {rows.map(({ r, i }, at) => (
                <Fold key={i} title={r.title.split('\n')[0]} dim={r.kind === 'note'} open={open === i} setOpen={(o) => setOpen(o ? i : undefined)}
                  sub={[r.kind === 'note' && t.kinds.note, r.conditional && t.conditional, r.parts.length > 0 && t.nParts(r.parts.length)]} actions={
                    <>
                      <Act label={s.up} disabled={at === 0} onClick={() => swap(i, -1)}><ArrowUp size={15} /></Act>
                      <Act label={s.down} disabled={at === rows.length - 1} onClick={() => swap(i, 1)}><ArrowDown size={15} /></Act>
                      <Act label={s.remove} onClick={() => { set(docs.filter((_, j) => j !== i)); setOpen(undefined); }}><Trash2 size={15} /></Act>
                    </>
                  }>
                  <Long k="title" r={r} set={(x) => upd(i, x)} />
                  <Pick k="section" r={r} set={(x) => upd(i, x)} options={t.sections} /><Pick k="kind" r={r} set={(x) => upd(i, x)} options={t.kinds} />
                  <Text k="number" r={r} set={(x) => upd(i, x)} />
                  <span className="checks school-wide"><Check k="conditional" r={r} set={(x) => upd(i, x)} /></span>
                  <div className="school-wide stack-sm">
                    <span className="form-label">{s.f.parts}</span>
                    {r.parts.map((p, j) => (
                      <div key={j} className="school-part stack-sm">
                        <div className="school-line">
                          <textarea rows={Math.max(1, p.title.split('\n').length)} value={p.title} aria-label={s.f.parts} onChange={(e) => upd(i, { ...r, parts: r.parts.map((x, k) => (k === j ? { ...x, title: e.target.value } : x)) })} />
                          <Act label={s.remove} onClick={() => upd(i, { ...r, parts: r.parts.filter((_, k) => k !== j) })}><Trash2 size={15} /></Act>
                        </div>
                        <Lines lines={p.lines} set={(lines) => upd(i, { ...r, parts: r.parts.map((x, k) => (k === j ? { ...x, lines } : x)) })} />
                      </div>
                    ))}
                    <div><button type="button" className="btn btn-sm" onClick={() => upd(i, { ...r, parts: [...r.parts, { code: '', title: '', lines: [] }] })}><Plus size={14} /> {t.addPart}</button></div>
                  </div>
                  <div className="school-wide stack-sm">
                    <span className="form-label">{s.f.lines}</span>
                    <Lines lines={r.lines} set={(lines) => upd(i, { ...r, lines })} />
                  </div>
                </Fold>
              ))}
            </ul>
          </Card>
        );
      })}
      {copying && <CopyPapers schoolId={schoolId} degree={degree} docs={docs} onClose={() => setCopying(false)} onCopy={(x) => { set([...docs, ...x]); setOpen(undefined); setCopying(false); }} />}
    </div>
  );
}

/** How a paper is prepared, for staff: which form, how, where from. */
function Lines({ lines, set }: { lines: SchoolRequirement['lines']; set: (l: SchoolRequirement['lines']) => void }) {
  const s = useSchoolT();
  return (
    <div className="stack-sm">
      {lines.map((l, i) => (
        <div key={i} className="school-line school-line-3">
          {(['form', 'how', 'where'] as const).map((k) => (
            <textarea key={k} rows={Math.min(4, Math.max(1, l[k].split('\n').length, Math.ceil(l[k].length / 45)))} placeholder={s.f[k]} aria-label={s.f[k]} value={l[k]} onChange={(e) => set(lines.map((x, j) => (j === i ? { ...x, [k]: e.target.value } : x)))} />
          ))}
          <Act label={s.remove} onClick={() => set(lines.filter((_, j) => j !== i))}><Trash2 size={15} /></Act>
        </div>
      ))}
      <div><button type="button" className="link-btn small" onClick={() => set([...lines, { form: '', how: '', where: '' }])}><Plus size={13} /> {s.documents.addLine}</button></div>
    </div>
  );
}

function CopyPapers({ schoolId, degree, docs, onCopy, onClose }: { schoolId: string; degree: 'ba' | 'ma'; docs: SchoolRequirement[]; onCopy: (d: SchoolRequirement[]) => void; onClose: () => void }) {
  const s = useSchoolT();
  const t = s.documents;
  const toast = useToast();
  const [q, setQ] = useState('');
  type Lists = { schools: { slug: string; name: string; degrees: Record<string, { documents: number }> }[] };
  const lists = useQuery({ queryKey: ['requirements'], queryFn: () => api.get<Lists>('/api/requirements') });
  const schools = useQuery({ queryKey: ['app', 'schools', ''], queryFn: () => api.get<Page<AppSchool>>('/api/app/schools') });
  const copy = useMutation({
    mutationFn: (id: string) => api.get<SchoolRequirements>(`/api/app/schools/${id}/requirements/${degree}`),
    onSuccess: (r) => { const x = papersToCopy(docs, r.documents); toast(t.copied(x.filter((d) => d.kind === 'document').length)); onCopy(x); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const ids = new Map((schools.data?.items ?? []).map((x) => [x.slug, x.id]));
  const found = (lists.data?.schools ?? []).filter((x) => x.degrees[degree]?.documents && ids.has(x.slug) && ids.get(x.slug) !== schoolId && x.name.toLowerCase().includes(q.trim().toLowerCase()));
  const error = lists.error || schools.error;
  return (
    <Modal title={t.copy} onClose={onClose}>
      <div className="stack">
        <p className="muted small">{t.copyHint}</p>
        <label className="app-search"><Search size={16} /><input autoFocus value={q} onChange={(e) => setQ(e.target.value)} aria-label={t.copy} /></label>
        {error ? <AppError error={error} onRetry={() => { void lists.refetch(); void schools.refetch(); }} /> : lists.isLoading || schools.isLoading ? <Skeleton lines={4} /> : found.length === 0 ? <p className="muted">{t.noLists}</p> : (
          <div className="card card-flush"><ul className="xlist">
            {found.map((x) => <li key={x.slug}><button type="button" className="xrow-main" disabled={copy.isPending} onClick={() => copy.mutate(ids.get(x.slug)!)}><span className="xrow-text"><span className="xrow-name">{x.name}</span></span><span className="btn-n">{x.degrees[degree].documents}</span></button></li>)}
          </ul></div>
        )}
      </div>
    </Modal>
  );
}

/* ───────────── History ───────────── */

function History({ schoolId, canEdit, onUndone }: { schoolId: string; canEdit: boolean; onUndone: () => void }) {
  const s = useSchoolT();
  const { lang } = useT();
  const toast = useToast();
  const list = useQuery({ queryKey: ['app', 'school', schoolId, 'history'], queryFn: () => api.get<{ items: SchoolChange[] }>(`/api/app/schools/${schoolId}/history`) });
  const undo = useMutation({
    mutationFn: (id: number) => api.post(`/api/app/schools/${schoolId}/history/${id}/undo`),
    onSuccess: () => { toast(s.history.undone); onUndone(); }, onError: (e) => toast((e as Error).message, 'error'),
  });
  if (list.isLoading) return <Skeleton lines={4} />;
  if (list.error) return <AppError error={list.error} onRetry={() => list.refetch()} />;
  if (!list.data!.items.length) return <EmptyState title={s.history.none} />;
  const what = (x: SchoolChange) => (x.kind === 'requirements' ? s.documents.forDegree[x.key] : s.levels[({ u: 'undergrad', g: 'grad', c: 'college' } as Record<string, string>)[x.key[0]]]);
  return (
    <div className="card card-flush"><ul className="xlist">
      {list.data!.items.map((x) => {
        const parts: [string, unknown, unknown][] = x.kind === 'requirements' ? [['documents', x.before, x.after]] : Object.keys(x.after as Row).map((k) => [k, (x.before as Row)[k], (x.after as Row)[k]]);
        return (
          <li key={x.id} className="school-change">
            <div className="xbar">
              <span className="xbar-text"><b>{x.by}</b> · {shortDate(x.at, lang)} {new Date(x.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })} · {what(x)}{x.undo && <> <Badge>{s.history.wasUndo}</Badge></>}</span>
              {canEdit && <button type="button" className="btn btn-sm" disabled={undo.isPending} onClick={() => { if (window.confirm(s.history.confirm)) undo.mutate(x.id); }}><Undo2 size={14} /> {s.history.undo}</button>}
            </div>
            {parts.map(([k, was, now]) => {
              const lines = changeLines(was, now);
              return (
                <div key={k} className="small">
                  <b>{s.history.sections[k] ?? k}</b>
                  <ul>
                    {lines.slice(0, 12).map((l, i) => (
                      <li key={i}>
                        {l.kind === 'changed' ? <>{l.row && `${l.row}, `}{s.f[l.field!] ?? s.overviewLabels[l.field!] ?? l.field}: <s className="muted">{l.was || s.history.empty}</s> → {l.now || s.history.empty}</> : <>{s.history[l.kind]}: {l.row}</>}
                      </li>
                    ))}
                    {lines.length > 12 && <li className="muted">{s.history.more(lines.length - 12)}</li>}
                  </ul>
                </div>
              );
            })}
          </li>
        );
      })}
    </ul></div>
  );
}

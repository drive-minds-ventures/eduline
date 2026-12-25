// University lists: who applied where in an intake, and how it went (it replaces management's Google Sheet, one tab per
// university). First every university (or consultant) with its counts, then one list. What a student's card says comes
// in locked; the blanks are filled in here, one question at a time if people like. Windows: UniversityForms.tsx.
import { useExport } from '../exports';
import { useMemo, useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { ChevronLeft, ChevronRight, ClipboardPaste, FileSpreadsheet, Lock, School, UserPlus } from 'lucide-react';
import type { UniRow } from '@eduline/api';
import type { Me } from '../lib';
import { useT } from '../i18n';
import { countUni, groupUni, same, whichApplication, sectionsOf, useUniLists, type Counts } from '../uni';
import { useSchoolInfoT } from '../schoolInfoText';
import { intakeName, nationName, useUni, type UniText } from '../uniText';
import { Badge, Callout, Card, EmptyState, ErrorBox, PageHeader, Segmented, Skeleton, Stat, useMode } from '../components/ui';
import { AskMissing, EditRow, ExcelList, PasteRows, StudentForm } from './UniversityForms';

const ANSWER_TONE: Record<string, 'success' | 'danger' | 'warning' | 'neutral'> = {
  accepted: 'success', rejected: 'danger', yes: 'success', no: 'neutral', left: 'warning', approved: 'success', refused: 'danger', pending: 'warning',
};

export function UniversitiesScreen({ me }: { me: Me }) {
  const x = useUni();
  const si = useSchoolInfoT();
  const [params, setParams] = useSearchParams();
  const intake = params.has('intake') ? params.get('intake')! : null;
  const by = params.get('by') === 'person' ? 'person' : 'school';
  const open = params.get('open');
  const q = useUniLists(me, intake);
  const [win, setWin] = useState<'add' | 'paste' | 'ask' | null>(null);
  const go = (next: Record<string, string | null>) => {
    const p = new URLSearchParams(params);
    for (const [k, v] of Object.entries(next)) if (v === null) p.delete(k); else p.set(k, v);
    setParams(p);
  };

  if (q.isLoading) return <div className="page"><PageHeader title={x.title} help={x.tip} /><Skeleton lines={6} /></div>;
  if (q.error || !q.data) return <div className="page"><PageHeader title={x.title} help={x.tip} /><ErrorBox error={q.error} onRetry={() => q.refetch()} /></div>;
  const d = q.data;
  const rows = d.rows;
  const keyOf = (r: UniRow) => (by === 'person' ? r.consultant.id || r.consultant.name : r.school);
  const nameOf = (r: UniRow) => (by === 'person' ? r.consultant.name || x.nobody : r.school || x.noSchool);
  const inList = open === null ? rows : rows.filter((r) => same(keyOf(r), open));
  const toFill = inList.filter((r) => r.missing.length && r.canEdit && (r.mine || d.all));
  const title = open === null ? x.title : inList[0] ? nameOf(inList[0]) : open || (by === 'person' ? x.nobody : x.noSchool);

  return (
    <div className="page">
      <PageHeader title={title} help={open === null ? x.tip : undefined} subtitle={open === null ? x.sub : intakeName(x, d.intake)}
        eyebrow={open !== null && <button type="button" className="link-btn" onClick={() => go({ open: null })}><ChevronLeft size={15} />{by === 'person' ? x.backPeople : x.back}</button>}
        actions={<>
          {open === null && (
            <select className="uni-intake" value={d.intake} onChange={(e) => go({ intake: e.target.value, open: null })} aria-label={x.intake}>
              {!d.intakes.some((i) => i.key === d.intake) && <option value={d.intake}>{intakeName(x, d.intake)}</option>}
              {d.intakes.map((i) => <option key={i.key} value={i.key}>{intakeName(x, i.key)} ({i.students})</option>)}
            </select>
          )}
          {d.canImport && <button className="btn" onClick={() => setWin('paste')}><ClipboardPaste size={16} />{x.paste}</button>}
          {d.canAdd && <button className={`btn ${open === null ? 'btn-primary' : ''}`} onClick={() => setWin('add')}><UserPlus size={16} />{x.add}</button>}
        </>} />

      {rows.length > 0 && <Totals c={countUni(inList)} x={x} />}
      {toFill.length > 0 && (
        <Callout tone="warning" title={x.needAnswers(toFill.length)} action={<button className="btn btn-primary" onClick={() => setWin('ask')}>{x.fillIn}</button>}>{x.needText}</Callout>
      )}

      {!rows.length ? <Card><EmptyState title={x.empty}>{x.emptyText}</EmptyState></Card>
        : open === null ? (
          <>
            <div className="xbar">{d.all && <Segmented value={by} onChange={(v) => go({ by: v === 'person' ? 'person' : null })} options={[{ value: 'school', label: x.bySchool }, { value: 'person', label: x.byPerson }]} />}<Link className="link-btn" to="/schools"><School size={15} />{si.nav}</Link></div>
            <Groups groups={groupUni(rows, (r) => keyOf(r).toLowerCase()).map((g) => ({ ...g, key: keyOf(g.rows[0]), name: nameOf(g.rows[0]) }))} by={by} x={x}
              sheets={d.sheets} onOpen={(k) => go({ open: k })} />
          </>
        ) : <List key={`${open}|${d.intake}`} rows={inList} me={me} all={d.all} staff={d.staff} schools={d.schools} intake={d.intake} by={by} x={x} />}

      {win === 'add' && <StudentForm lists={d} school={by === 'school' && open ? open : ''} me={me} onClose={() => setWin(null)} />}
      {win === 'paste' && <PasteRows lists={d} school={by === 'school' && open ? open : ''} onClose={() => setWin(null)} />}
      {win === 'ask' && <AskMissing rows={toFill} onClose={() => setWin(null)} />}
    </div>
  );
}

function Totals({ c, x }: { c: Counts; x: UniText }) {
  return (
    <div className="stats uni-stats">
      <Stat label={x.applied} value={c.applied} />
      <Stat label={x.accepted} value={c.accepted} />
      <Stat label={x.enrolling} value={c.enrol} />
      <Stat label={x.visaOk} value={c.visa} />
      <Stat label={x.finals} value={c.final} tone="success" />
    </div>
  );
}

function Groups({ groups, by, x, sheets, onOpen }: {
  groups: { key: string; name: string; rows: UniRow[] }[]; by: 'school' | 'person'; x: UniText; sheets: { school: string; students: number; by: string; at: string }[]; onOpen: (key: string) => void;
}) {
  const advanced = useMode().mode === 'advanced';
  const sorted = [...groups].sort((a, b) => b.rows.length - a.rows.length || a.name.localeCompare(b.name));
  const showSent = by === 'school' && (advanced || sheets.length > 0);
  return (
    <Card flush>
      <div className="table-wrap">
        <table className="table table-click">
          <thead><tr><th>{by === 'person' ? x.consultant : x.school}</th><th className="num">{x.applied}</th><th className="num">{x.accepted}</th><th className="num">{x.enrolling}</th>
            {advanced && <th className="num">{x.visaOk}</th>}<th className="num">{x.finals}</th><th className="num">{x.missing}</th>{showSent && <th>{x.sent}</th>}<th aria-hidden /></tr></thead>
          <tbody>
            {sorted.map((g) => {
              const c = countUni(g.rows);
              const sent = sheets.find((s) => same(s.school, g.key));
              return (
                <tr key={g.key} onClick={() => onOpen(g.key)}>
                  <td><button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); onOpen(g.key); }}><b>{g.name}</b></button></td>
                  <td className="num">{c.applied}</td><td className="num">{c.accepted || <Zero />}</td><td className="num">{c.enrol || <Zero />}</td>
                  {advanced && <td className="num">{c.visa || <Zero />}</td>}
                  <td className="num">{c.final || <Zero />}</td>
                  <td className="num">{c.missing ? <Badge tone="warning">{c.missing}</Badge> : <Zero />}</td>
                  {showSent && <td className="small muted">{sent && <span title={x.sentBy(sent.students, sent.by)}>{new Date(sent.at).toLocaleDateString()}</span>}</td>}
                  <td className="uni-go"><ChevronRight size={16} className="muted" aria-hidden /></td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </Card>
  );
}
const Zero = () => <span className="muted">0</span>;

const SIMPLE = ['examNo', 'result', 'enrol', 'visa', 'final'];
const ADVANCED = ['major', 'entry', 'visaType', 'topik', 'ielts', 'cert', 'ownTest', ...SIMPLE, 'scholarship', 'enrolMajor', 'reason', 'note'];

function List({ rows, me, all, staff, schools, intake, by, x }: {
  rows: UniRow[]; me: Me; all: boolean; staff: { id: string; name: string }[]; schools: string[]; intake: string; by: 'school' | 'person'; x: UniText;
}) {
  const { lang } = useT();
  const advanced = useMode().mode === 'advanced';
  const [text, setText] = useState('');
  const [person, setPerson] = useState('');
  const [nation, setNation] = useState('');
  const [onlyMissing, setOnlyMissing] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const [excel, setExcel] = useState(false);
  const people = useMemo(() => [...new Map(rows.map((r) => [r.consultant.id || r.consultant.name, r.consultant.name || x.nobody])).entries()].sort((a, b) => a[1].localeCompare(b[1])), [rows, x]);
  const nations = useMemo(() => [...new Set(rows.map((r) => r.nationality))].filter(Boolean), [rows]);
  const needle = text.trim().toLowerCase();
  const shown = rows.filter((r) => (!needle || `${r.name} ${r.values.nameKo || ''} ${r.values.examNo || ''}`.toLowerCase().includes(needle))
    && (!person || (r.consultant.id || r.consultant.name) === person) && (!nation || r.nationality === nation) && (!onlyMissing || r.missing.length > 0));
  // The spreadsheet's sections for a university; a consultant's students by university instead.
  const sections = by === 'school'
    ? sectionsOf(shown).map((s) => ({ key: s.key, rows: s.rows, title: [x.o.degree[s.degree] || x.noDegree, x.o.round[s.round]].filter(Boolean).join(' · ') }))
    : groupUni(shown, (r) => r.school.toLowerCase()).map((g) => ({ ...g, title: g.rows[0].school || x.noSchool })).sort((a, b) => a.title.localeCompare(b.title));
  const cols = advanced ? ADVANCED : SIMPLE;
  const which = (r: UniRow) => whichApplication(rows, r, x.o.round);
  const showPerson = all && by === 'school';
  const current = editing ? rows.find((r) => r.key === editing) : undefined;
  const mayTake = useExport().allowed;
  const canExcel = by === 'school' && !!rows[0]?.school && rows.some((r) => r.canEdit) && !!intake && mayTake;

  return (
    <>
      <div className="row-actions uni-filters">
        <input type="search" value={text} onChange={(e) => setText(e.target.value)} placeholder={x.search} aria-label={x.search} />
        {showPerson && people.length > 1 && (
          <select value={person} onChange={(e) => setPerson(e.target.value)} aria-label={x.consultant}>
            <option value="">{x.everyone}</option>{people.map(([id, n]) => <option key={id} value={id}>{n}</option>)}</select>
        )}
        {nations.length > 1 && (
          <select value={nation} onChange={(e) => setNation(e.target.value)} aria-label={x.f.nationality}>
            <option value="">{x.allNations}</option>{nations.map((n) => <option key={n} value={n}>{nationName(x, n, lang)}</option>)}</select>
        )}
        <button type="button" className={`chip ${onlyMissing ? 'chip-on' : ''}`} aria-pressed={onlyMissing} onClick={() => setOnlyMissing(!onlyMissing)}>{x.onlyMissing}</button>
        <span className="grow" />
        {canExcel && <button className="btn btn-primary" onClick={() => setExcel(true)}><FileSpreadsheet size={16} />{x.excel}</button>}
      </div>
      {!shown.length && <Card><EmptyState title={x.noMatch} /></Card>}
      {sections.map((s) => (
        <Card key={s.key} flush title={s.title} count={s.rows.length}>
          <div className="table-wrap">
            <table className={`table table-click uni-table ${advanced ? 'uni-wide' : ''}`}>
              <thead><tr><th>{x.short.name}</th>{showPerson && <th>{x.consultant}</th>}{cols.map((c) => <th key={c}>{x.short[c] || x.f[c]}</th>)}</tr></thead>
              <tbody>
                {s.rows.map((r) => (
                  <tr key={r.key} onClick={() => setEditing(r.key)}>
                    <td>
                      <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); setEditing(r.key); }}><b>{r.name || '—'}</b></button>
                      {which(r) && <div className="small">{which(r)}</div>}
                      {(r.values.nameKo || r.nationality !== 'MN') && <div className="muted small">{[r.values.nameKo, r.nationality !== 'MN' && nationName(x, r.nationality, lang)].filter(Boolean).join(' · ')}</div>}
                    </td>
                    {showPerson && <td>{r.consultant.name || <span className="muted">{x.nobody}</span>}</td>}
                    {cols.map((c) => <td key={c}><Answer row={r} field={c} x={x} /></td>)}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      ))}
      {current && <EditRow row={current} me={me} staff={staff} schools={schools} all={all} onClose={() => setEditing(null)} />}
      {excel && <ExcelList school={rows[0].school} intake={intake} rows={rows} onClose={() => setExcel(false)} />}
    </>
  );
}

function Answer({ row, field, x }: { row: UniRow; field: string; x: UniText }) {
  const v = row.values[field];
  if (!v) return row.missing.includes(field) ? <Badge tone="warning">{x.missing}</Badge> : <span className="muted">—</span>;
  const label = x.o[field]?.[v];
  if (!label) return <span className="uni-text" title={v}>{v}</span>;
  if (!ANSWER_TONE[v]) return <>{label}</>;
  return <Badge tone={ANSWER_TONE[v]} title={field === 'enrol' && v === 'no' ? row.values.reason : undefined}>{label}</Badge>;
}

export const LockMark = ({ text }: { text: string }) => <span className="uni-lock" title={text}><Lock size={12} aria-hidden /> {text}</span>;

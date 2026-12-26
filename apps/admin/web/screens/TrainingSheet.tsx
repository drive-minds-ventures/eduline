// Integrated Training Sheet (/sheet for the surgalt workspace).
// Reuses the left preset/quick-filter panel + right color-coded grid ergonomics of SheetScreen,
// powered by live Postgres training data, with 1-click Excel (.xlsx) download and TSV copy.
// Managers/admins (or Advanced mode) can switch to the legacy Bitrix24 C3 CRM Sheet in place.
import { useExport } from '../exports';
import { Fragment, useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  ArrowLeft, Copy, Download, GraduationCap, School, Search, Users, Wallet, AlertTriangle,
} from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate, type Me } from '../lib';
import { Badge, Callout, EmptyState, Skeleton, useMode, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { buildXlsx, download } from '../xlsx';
import { SheetScreen } from './Sheet';
import { attendanceTone, isReadyForAbroadLevel, levelColor } from './trainingColors';
import { fetchAllPages, scopeStudentsForCaller, todayUlatYmd, trainingPerms } from './trainingHelpers';
import type { Tone } from '../sheet';
import type { Team } from '../../shared/teams';
import type { AdminTrainingClass, Page, TrainingOverview, TrainingStudentOption } from '../../shared/appapi';

type PresetId = 'allStudents' | 'unplaced' | 'noClass' | 'lowAtt' | 'unpaidUnsigned' | 'abroad' | 'allClasses';
type GroupKey = '' | 'level' | 'class' | 'teacher' | 'status';
type AttBand = '' | 'low' | 'mid' | 'good';

export function filterTrainingStudentsForPreset(
  items: TrainingStudentOption[],
  preset: Exclude<PresetId, 'allClasses'>,
): TrainingStudentOption[] {
  switch (preset) {
    case 'unplaced':
      return items.filter((s) => !s.eligibleCourseId);
    case 'noClass':
      return items.filter((s) => !!s.eligibleCourseId && !s.activeClassId);
    case 'lowAtt':
      return items.filter((s) => s.attendanceRate != null && s.attendanceRate < 0.8);
    case 'unpaidUnsigned':
      return items.filter((s) => !!s.activeClassId && (!s.paidAt || s.contractStatus !== 'signed'));
    case 'abroad':
      return items.filter((s) => isReadyForAbroadLevel(s.eligibleLevelCode));
    default:
      return items;
  }
}

export function TrainingSheetScreen({ me, team }: { me: Me; team: Team }) {
  const tr = useTrainingT();
  const a = useAppT();
  const { lang } = useT();
  const toast = useToast();
  const { mode } = useMode();
  const { openClass, openStudent } = useOpenTraining();

  const { canManage, canViewAll } = trainingPerms(me);
  const showLegacySwitch = canManage || mode === 'advanced';
  const [legacyCrm, setLegacyCrm] = useState(false);

  const [preset, setPreset] = useState<PresetId>(canViewAll ? 'unpaidUnsigned' : 'allStudents');
  const [search, setSearch] = useState('');
  const [levelFilter, setLevelFilter] = useState('');
  const [classFilter, setClassFilter] = useState('');
  const [teacherFilter, setTeacherFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [attBand, setAttBand] = useState<AttBand>('');
  const [groupBy, setGroupBy] = useState<GroupKey>('');
  const [sortCol, setSortCol] = useState<string>('name');
  const [sortDir, setSortDir] = useState<1 | -1>(1);

  const studentsQ = useQuery({
    queryKey: ['training', 'students', 'levels', canViewAll ? 'all' : 'mine'],
    enabled: !legacyCrm,
    queryFn: () => fetchAllPages<TrainingStudentOption>(
      (cursor) => api.get<Page<TrainingStudentOption>>(
        `/api/app/training/students?${qs({ limit: 200, ...(canViewAll ? {} : { mine: 1 }), cursor })}`,
      ),
    ),
  });
  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    enabled: !legacyCrm,
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    enabled: !legacyCrm,
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });

  const allStudents = scopeStudentsForCaller(studentsQ.data?.items || [], canViewAll);
  const allClasses = classesQ.data?.items || [];
  const courses = (coursesQ.data?.items || []).filter((c) => c.active);

  const teachers = useMemo(() => {
    const names = new Set<string>();
    for (const s of allStudents) if (s.teacherName) names.add(s.teacherName);
    for (const c of allClasses) if (c.teacherName) names.add(c.teacherName);
    return [...names].sort();
  }, [allStudents, allClasses]);

  const classMode = preset === 'allClasses';

  const presetCounts = useMemo(() => ({
    allStudents: allStudents.length,
    unplaced: filterTrainingStudentsForPreset(allStudents, 'unplaced').length,
    noClass: filterTrainingStudentsForPreset(allStudents, 'noClass').length,
    lowAtt: filterTrainingStudentsForPreset(allStudents, 'lowAtt').length,
    unpaidUnsigned: filterTrainingStudentsForPreset(allStudents, 'unpaidUnsigned').length,
    abroad: filterTrainingStudentsForPreset(allStudents, 'abroad').length,
    allClasses: allClasses.length,
  }), [allStudents, allClasses]);

  const filteredStudents = useMemo(() => {
    if (classMode) return [];
    const base = filterTrainingStudentsForPreset(allStudents, preset);
    const needle = search.trim().toLowerCase();
    const out = base.filter((s) => {
      if (levelFilter === '__unplaced__' && s.eligibleCourseId) return false;
      if (levelFilter && levelFilter !== '__unplaced__' && s.eligibleCourseId !== levelFilter) return false;
      if (classFilter && s.activeClassId !== classFilter) return false;
      if (teacherFilter && s.teacherName !== teacherFilter) return false;
      if (statusFilter && (s.enrollmentStatus || 'none') !== statusFilter) return false;
      if (attBand === 'low' && !(s.attendanceRate != null && s.attendanceRate < 0.6)) return false;
      if (attBand === 'mid' && !(s.attendanceRate != null && s.attendanceRate >= 0.6 && s.attendanceRate < 0.8)) return false;
      if (attBand === 'good' && !(s.attendanceRate != null && s.attendanceRate >= 0.8)) return false;
      if (needle) {
        const hay = `${s.fullName} ${s.phone || ''} ${s.activeClassName || ''} ${s.teacherName || ''}`.toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
    return [...out].sort((x, y) => {
      const cmp = (() => {
        if (sortCol === 'attendance') return (x.attendanceRate ?? -1) - (y.attendanceRate ?? -1);
        if (sortCol === 'level') return (x.eligibleLevelCode || 'zzz').localeCompare(y.eligibleLevelCode || 'zzz');
        if (sortCol === 'class') return (x.activeClassName || 'zzz').localeCompare(y.activeClassName || 'zzz');
        if (sortCol === 'teacher') return (x.teacherName || 'zzz').localeCompare(y.teacherName || 'zzz');
        if (sortCol === 'status') return (x.enrollmentStatus || 'zzz').localeCompare(y.enrollmentStatus || 'zzz');
        return x.fullName.localeCompare(y.fullName);
      })();
      return cmp * sortDir;
    });
  }, [allStudents, classMode, preset, levelFilter, classFilter, teacherFilter, statusFilter, attBand, search, sortCol, sortDir]);

  const filteredClasses = useMemo(() => {
    if (!classMode) return [];
    const needle = search.trim().toLowerCase();
    const out = allClasses.filter((c) => {
      if (levelFilter && levelFilter !== '__unplaced__' && c.courseId !== levelFilter) return false;
      if (teacherFilter && c.teacherName !== teacherFilter) return false;
      if (statusFilter && c.status !== statusFilter) return false;
      if (needle) {
        const hay = `${c.name} ${c.levelCode || ''} ${c.teacherName || ''}`.toLowerCase();
        if (!hay.includes(needle)) return false;
      }
      return true;
    });
    return [...out].sort((x, y) => {
      const cmp = (() => {
        if (sortCol === 'level') return (x.levelCode || '').localeCompare(y.levelCode || '');
        if (sortCol === 'seats') return x.seatsTaken - y.seatsTaken;
        if (sortCol === 'unmarked') return x.unmarkedSessionCount - y.unmarkedSessionCount;
        return x.name.localeCompare(y.name);
      })();
      return cmp * sortDir;
    });
  }, [allClasses, classMode, levelFilter, teacherFilter, statusFilter, search, sortCol, sortDir]);

  const toggleSort = (col: string) => {
    if (sortCol === col) setSortDir((d) => (d === 1 ? -1 : 1));
    else { setSortCol(col); setSortDir(1); }
  };

  const contractLabel = (cs: string | null) =>
    cs === 'signed' ? tr.contractSigned : cs === 'pending_guardian' ? tr.contractPendingGuardian : cs === 'unsigned' ? tr.contractUnsigned : '—';

  const buildExport = () => {
    const c = tr.ws.sheetCols;
    if (classMode) {
      const head = ['№', c.level, c.class, c.teacher, c.status, c.seats, c.sessions, c.unmarked, c.pending, c.startsOn];
      const body = filteredClasses.map((cl, i) => {
        const showUnmarked = cl.status === 'in_progress' || cl.status === 'completed';
        const showPending = cl.status === 'open' || cl.status === 'full' || cl.status === 'in_progress';
        return [
          String(i + 1),
          cl.levelCode || '—',
          cl.name,
          cl.teacherName || '—',
          a.classStatus[cl.status] || cl.status,
          cl.seats ? `${cl.seatsTaken}/${cl.seats}` : String(cl.seatsTaken),
          String(cl.sessionCount),
          showUnmarked ? String(cl.unmarkedSessionCount) : '—',
          showPending ? String(cl.pendingCount) : '—',
          cl.startsOn || '—',
        ];
      });
      const tones: Tone[][] = filteredClasses.map((cl) => {
        const showUnmarked = cl.status === 'in_progress' || cl.status === 'completed';
        const showPending = cl.status === 'open' || cl.status === 'full' || cl.status === 'in_progress';
        return [
          'none', 'none', 'none', 'none',
          cl.status === 'open' || cl.status === 'in_progress' ? 'good' : cl.status === 'cancelled' ? 'bad' : 'none',
          cl.seats && cl.seatsTaken >= cl.seats ? 'wait' : 'none',
          'none',
          showUnmarked ? (cl.unmarkedSessionCount > 0 ? 'bad' : 'good') : 'none',
          showPending && cl.pendingCount > 0 ? 'wait' : 'none',
          'none',
        ];
      });
      return { title: tr.ws.sheetPresets.allClasses, table: [head, ...body], tones, freezeCols: 3 };
    }
    const head = canViewAll
      ? ['№', c.name, c.phone, c.level, c.class, c.teacher, c.status, c.attendance, c.progress, c.payment, c.contract, c.levelSource]
      : ['№', c.name, c.phone, c.level, c.class, c.teacher, c.status, c.attendance, c.progress, c.levelSource];
    const body = filteredStudents.map((s, i) => [
      String(i + 1),
      s.fullName,
      s.phone || '',
      s.eligibleLevelCode || tr.unplacedLabel,
      s.activeClassName || '—',
      s.teacherName || '—',
      s.enrollmentStatus ? (a.enrollStatus[s.enrollmentStatus] || s.enrollmentStatus) : '—',
      s.attendanceRate != null ? `${Math.round(s.attendanceRate * 100)}%` : '—',
      s.totalSteps > 0 ? `${s.completedSteps}/${s.totalSteps}` : '—',
      ...(canViewAll ? [
        s.activeClassId ? (s.paidAt ? tr.paid : s.paymentReportedAt ? tr.ws.deals.reportedChip : tr.unpaid) : '—',
        s.activeClassId ? contractLabel(s.contractStatus) : '—',
      ] : []),
      s.eligibilitySource ? (tr.eligibilitySources[s.eligibilitySource] || s.eligibilitySource) : '—',
    ]);
    const tones: Tone[][] = filteredStudents.map((s) => [
      'none', 'none', 'none',
      s.eligibleCourseId ? 'none' : 'wait',
      'none', 'none',
      s.enrollmentStatus === 'active' ? 'good' : s.enrollmentStatus === 'pending' ? 'wait' : 'none',
      attendanceTone(s.attendanceRate),
      'none',
      ...(canViewAll ? [
        s.activeClassId ? (s.paidAt ? 'good' : 'wait') : 'none',
        s.activeClassId ? (s.contractStatus === 'signed' ? 'good' : s.contractStatus === 'pending_guardian' ? 'wait' : 'bad') : 'none',
      ] : []),
      'none',
    ]) as Tone[][];
    return { title: tr.ws.sheetPresets[preset], table: [head, ...body], tones, freezeCols: 2 };
  };

  const file = useExport();
  const handleExportXlsx = () => {
    const data = buildExport();
    const bytes = buildXlsx(data, `${tr.ws.sheetTitle} · ${todayUlatYmd()}`);
    void file.run(data.title, 'xlsx', data.table.length - 1, () => download(`eduline-training-${preset}.xlsx`, bytes, 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'));
  };

  const handleCopyTsv = async () => {
    const data = buildExport();
    const safeCell = (v: unknown) => {
      const s = String(v ?? '').replace(/[\t\n\r]+/g, ' ');
      return /^[=+\-@]/.test(s) ? `'${s}` : s;
    };
    const tsv = data.table.map((r) => r.map(safeCell).join('\t')).join('\n');
    if (await file.run(data.title, 'copy', data.table.length - 1, () => navigator.clipboard.writeText(tsv))) toast(tr.ws.sheetCopied);
  };

  const presetItems: { id: PresetId; label: string; icon: React.ReactNode }[] = [
    ...(canViewAll ? [{ id: 'unpaidUnsigned' as const, label: tr.ws.sheetPresets.unpaidUnsigned, icon: <Wallet size={14} /> }] : []),
    { id: 'lowAtt', label: tr.ws.sheetPresets.lowAtt, icon: <AlertTriangle size={14} /> },
    ...(canViewAll ? [{ id: 'abroad' as const, label: tr.ws.sheetPresets.abroad, icon: <GraduationCap size={14} /> }] : []),
    { id: 'allClasses', label: tr.ws.sheetPresets.allClasses, icon: <School size={14} /> },
    { id: 'allStudents', label: tr.ws.sheetPresets.allStudents, icon: <Users size={14} /> },
  ];

  const groupedStudents = useMemo(() => {
    if (!groupBy || classMode) return [{ label: '', rows: filteredStudents }];
    const map = new Map<string, TrainingStudentOption[]>();
    for (const s of filteredStudents) {
      const k = groupBy === 'level' ? (s.eligibleLevelCode || tr.unplacedLabel)
        : groupBy === 'class' ? (s.activeClassName || '—')
          : groupBy === 'teacher' ? (s.teacherName || '—')
            : (s.enrollmentStatus ? (a.enrollStatus[s.enrollmentStatus] || s.enrollmentStatus) : '—');
      map.set(k, [...(map.get(k) || []), s]);
    }
    return [...map.entries()].map(([label, rows]) => ({ label, rows }));
  }, [groupBy, classMode, filteredStudents, tr.unplacedLabel, a.enrollStatus]);

  if (legacyCrm) {
    return (
      <div className="stack">
        <div style={{ padding: '12px 18px 0' }}>
          <button type="button" className="btn btn-sm" onClick={() => setLegacyCrm(false)}>
            <ArrowLeft size={14} /> {tr.ws.sheetBackTraining}
          </button>
        </div>
        <SheetScreen me={me} team={team} />
      </div>
    );
  }

  const sortTh = (col: string, label: string, cls = '') => {
    const active = sortCol === col;
    return (
      <th className={cls} aria-sort={active ? (sortDir === 1 ? 'ascending' : 'descending') : 'none'}>
        <button type="button" className="th-btn" onClick={() => toggleSort(col)}>
          {label}{active && <span aria-hidden="true"> {sortDir === 1 ? '▲' : '▼'}</span>}
        </button>
      </th>
    );
  };

  const loading = studentsQ.isLoading || classesQ.isLoading || coursesQ.isLoading;
  const err = studentsQ.error || classesQ.error || coursesQ.error;
  const clearFilters = () => { setLevelFilter(''); setClassFilter(''); setTeacherFilter(''); setStatusFilter(''); setAttBand(''); setSearch(''); };
  const hasFilters = Boolean(levelFilter || classFilter || teacherFilter || statusFilter || attBand || search);

  const toneClass = (t: Tone) => (t === 'good' ? 'tr-cell-good' : t === 'bad' ? 'tr-cell-bad' : t === 'wait' ? 'tr-cell-wait' : '');
  const c = tr.ws.sheetCols;

  return (
    <div className="sheet-page">
      <aside className="views-panel">
        <div className="views-label">{tr.ws.sheetPresetGroup}</div>
        <ul>
          {presetItems.map((p) => (
            <li key={p.id} className={`view-item ${preset === p.id ? 'active' : ''}`}>
              <button
                type="button"
                onClick={() => { setPreset(p.id); setStatusFilter(''); setGroupBy(''); }}>
                {p.icon}
                <span className="view-name">{p.label}</span>
                <span className="view-n">{presetCounts[p.id]}</span>
              </button>
            </li>
          ))}
        </ul>

        <div className="quick">
          <div className="views-label quick-head">
            <span>{tr.ws.sheetTitle}</span>
            {hasFilters && <button type="button" className="link-btn" onClick={clearFilters}>×</button>}
          </div>
          <label className={`quick-row ${levelFilter ? 'on' : ''}`}>
            <span className="quick-label">{c.level}</span>
            <select value={levelFilter} onChange={(e) => setLevelFilter(e.target.value)}>
              <option value="">{tr.all}</option>
              {!classMode && <option value="__unplaced__">{tr.unplacedLabel}</option>}
              {courses.map((co) => <option key={co.id} value={co.id}>{co.levelCode || co.title}</option>)}
            </select>
          </label>
          {!classMode && (
            <label className={`quick-row ${classFilter ? 'on' : ''}`}>
              <span className="quick-label">{c.class}</span>
              <select value={classFilter} onChange={(e) => setClassFilter(e.target.value)}>
                <option value="">{tr.all}</option>
                {allClasses.map((cl) => <option key={cl.id} value={cl.id}>{cl.name}</option>)}
              </select>
            </label>
          )}
          <label className={`quick-row ${teacherFilter ? 'on' : ''}`}>
            <span className="quick-label">{c.teacher}</span>
            <select value={teacherFilter} onChange={(e) => setTeacherFilter(e.target.value)}>
              <option value="">{tr.all}</option>
              {teachers.map((tName) => <option key={tName} value={tName}>{tName}</option>)}
            </select>
          </label>
          <label className={`quick-row ${statusFilter ? 'on' : ''}`}>
            <span className="quick-label">{c.status}</span>
            <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
              <option value="">{tr.all}</option>
              {classMode
                ? (['in_progress', 'open', 'full', 'completed', 'cancelled'] as const).map((s) => <option key={s} value={s}>{a.classStatus[s] || s}</option>)
                : (['active', 'pending', 'paused', 'none'] as const).map((s) => <option key={s} value={s}>{s === 'none' ? '—' : (a.enrollStatus[s] || s)}</option>)}
            </select>
          </label>
          {!classMode && (
            <label className={`quick-row ${attBand ? 'on' : ''}`}>
              <span className="quick-label">{tr.ws.sheetAttBand}</span>
              <select value={attBand} onChange={(e) => setAttBand(e.target.value as AttBand)}>
                <option value="">{tr.all}</option>
                <option value="low">{tr.ws.sheetAttLow}</option>
                <option value="mid">{tr.ws.sheetAttMid}</option>
                <option value="good">{tr.ws.sheetAttGood}</option>
              </select>
            </label>
          )}
        </div>

        {showLegacySwitch && (
          <div className="views-foot" style={{ borderTop: '1px solid var(--border)', marginTop: 8 }}>
            <button type="button" className="btn btn-sm" style={{ width: '100%' }} onClick={() => setLegacyCrm(true)}>
              {tr.ws.sheetLegacyCrm}
            </button>
          </div>
        )}
      </aside>

      <section className="sheet-main">
        <header className="sheet-head">
          <div className="sheet-title">
            <h1>{tr.ws.sheetPresets[preset]}</h1>
            <div className="sheet-sub">
              <span>{tr.ws.sheetSub}</span>
              <span className="count tnum">{classMode ? filteredClasses.length : filteredStudents.length}</span>
            </div>
          </div>
          {file.allowed && <div className="sheet-head-actions">
            <button type="button" className="btn btn-sm" onClick={() => void handleCopyTsv()}>
              <Copy size={14} /> {tr.ws.sheetCopyTsv}
            </button>
            <button type="button" className="btn btn-primary btn-sm" onClick={handleExportXlsx}>
              <Download size={14} /> {tr.ws.sheetExportXlsx}
            </button>
          </div>}
        </header>

        <div className="toolbar">
          <div className="tb-row">
            <div className="tb-group tb-find">
              <div className="toolbar-search">
                <Search size={15} aria-hidden />
                <input type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder={tr.ws.sheetSearchPh} aria-label={tr.ws.sheetSearchPh} />
              </div>
              {!classMode && (
                <select className="input" style={{ width: 'auto', minWidth: 150, height: 30, minHeight: 30, fontSize: 13 }} aria-label="Group by" value={groupBy} onChange={(e) => setGroupBy(e.target.value as GroupKey)}>
                  <option value="">{tr.ws.sheetGroupNone}</option>
                  <option value="level">{tr.ws.sheetGroupLevel}</option>
                  <option value="class">{tr.ws.sheetGroupClass}</option>
                  <option value="teacher">{tr.ws.sheetGroupTeacher}</option>
                  <option value="status">{tr.ws.sheetGroupStatus}</option>
                </select>
              )}
            </div>
          </div>
        </div>

        {!classMode && studentsQ.data?.truncated && (
          <div style={{ padding: '0 0 8px' }}><Callout tone="warning">{tr.ws.listTruncatedNote}</Callout></div>
        )}
        {loading ? (
          <div style={{ padding: 16 }}><Skeleton lines={8} height={36} /></div>
        ) : err ? (
          <div style={{ padding: 16 }}><AppError error={err} onRetry={() => { studentsQ.refetch(); classesQ.refetch(); coursesQ.refetch(); }} /></div>
        ) : classMode ? (
          filteredClasses.length === 0 ? <EmptyState title={a.noClasses} /> : (
            <div className="grid-wrap">
              <table className="grid tr-sheet-table">
                <thead>
                  <tr>
                    {sortTh('name', c.class, 'col-name')}
                    {sortTh('level', c.level)}
                    <th>{c.teacher}</th>
                    <th>{c.status}</th>
                    {sortTh('seats', c.seats, 'num')}
                    <th className="num">{c.sessions}</th>
                    {sortTh('unmarked', c.unmarked, 'num')}
                    <th className="num">{c.pending}</th>
                    <th>{c.startsOn}</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredClasses.map((cl) => (
                    <tr key={cl.id} onClick={() => openClass(cl.id)}>
                      <td className="col-name">
                        <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); openClass(cl.id); }}>
                          <b>{cl.name}</b>
                        </button>
                      </td>
                      <td><span className="tr-mini-level" style={{ '--lc': levelColor(cl.levelCode) } as React.CSSProperties}>{cl.levelCode || '–'}</span></td>
                      <td>{cl.teacherName || '—'}</td>
                      <td className={toneClass(cl.status === 'open' || cl.status === 'in_progress' ? 'good' : cl.status === 'cancelled' ? 'bad' : 'none')}>
                        {a.classStatus[cl.status] || cl.status}
                      </td>
                      <td className={`num tnum ${toneClass(cl.seats && cl.seatsTaken >= cl.seats ? 'wait' : 'none')}`}>
                        {cl.seats ? `${cl.seatsTaken}/${cl.seats}` : cl.seatsTaken}
                      </td>
                      <td className="num tnum">{cl.sessionCount}</td>
                      {(() => {
                        const showUnmarked = cl.status === 'in_progress' || cl.status === 'completed';
                        const showPending = cl.status === 'open' || cl.status === 'full' || cl.status === 'in_progress';
                        return (
                          <>
                            <td className={`num tnum ${showUnmarked ? toneClass(cl.unmarkedSessionCount > 0 ? 'bad' : 'good') : 'muted'}`}>
                              {showUnmarked ? cl.unmarkedSessionCount : '—'}
                            </td>
                            <td className={`num tnum ${showPending ? toneClass(cl.pendingCount > 0 ? 'wait' : 'none') : 'muted'}`}>
                              {showPending ? cl.pendingCount : '—'}
                            </td>
                          </>
                        );
                      })()}
                      <td className="muted">{cl.startsOn ? shortDate(cl.startsOn, lang) : '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : filteredStudents.length === 0 ? (
          <EmptyState title={tr.noStudentsForLevels} />
        ) : (
          <div className="grid-wrap">
            <table className="grid tr-sheet-table">
              <thead>
                <tr>
                  {sortTh('name', c.name, 'col-name')}
                  <th>{c.phone}</th>
                  {sortTh('level', c.level)}
                  {sortTh('class', c.class)}
                  {sortTh('teacher', c.teacher)}
                  {sortTh('status', c.status)}
                  {sortTh('attendance', c.attendance, 'num')}
                  <th className="num">{c.progress}</th>
                  {canViewAll && <th>{c.payment}</th>}
                  {canViewAll && <th>{c.contract}</th>}
                  <th>{c.levelSource}</th>
                </tr>
              </thead>
              <tbody>
                {groupedStudents.map((g) => (
                  <Fragment key={g.label || '__all__'}>
                    {g.label && (
                      <tr className="tr-sheet-group-row">
                        <td colSpan={canViewAll ? 11 : 9}><b>{g.label}</b> <span className="count">{g.rows.length}</span></td>
                      </tr>
                    )}
                    {g.rows.map((s) => {
                      const attTone = attendanceTone(s.attendanceRate);
                      return (
                        <tr key={s.accountId} onClick={() => openStudent(s.accountId, s.activeClassId || undefined)}>
                          <td className="col-name">
                            <button type="button" className="link-btn" onClick={(e) => { e.stopPropagation(); openStudent(s.accountId, s.activeClassId || undefined); }}>
                              <b>{s.fullName}</b>
                            </button>
                          </td>
                          <td className="muted tnum">{s.phone || '—'}</td>
                          <td className={s.eligibleCourseId ? '' : 'tr-cell-wait'}>
                            {s.eligibleLevelCode
                              ? <span className="tr-mini-level" style={{ '--lc': levelColor(s.eligibleLevelCode) } as React.CSSProperties}>{s.eligibleLevelCode}</span>
                              : tr.unplacedLabel}
                          </td>
                          <td>{s.activeClassName || '—'}</td>
                          <td>{s.teacherName || '—'}</td>
                          <td className={toneClass(s.enrollmentStatus === 'active' ? 'good' : s.enrollmentStatus === 'pending' ? 'wait' : 'none')}>
                            {s.enrollmentStatus ? (a.enrollStatus[s.enrollmentStatus] || s.enrollmentStatus) : '—'}
                          </td>
                          <td className={`num tnum ${toneClass(attTone)}`}>
                            {s.attendanceRate != null ? `${Math.round(s.attendanceRate * 100)}%` : '—'}
                          </td>
                          <td className="num tnum">{s.totalSteps > 0 ? `${s.completedSteps}/${s.totalSteps}` : '—'}</td>
                          {canViewAll && (
                            <td className={toneClass(s.activeClassId ? (s.paidAt ? 'good' : 'wait') : 'none')}>
                              {s.activeClassId ? (s.paidAt ? tr.paid : s.paymentReportedAt ? tr.ws.deals.reportedChip : tr.unpaid) : '—'}
                            </td>
                          )}
                          {canViewAll && (
                            <td className={toneClass(s.activeClassId ? (s.contractStatus === 'signed' ? 'good' : s.contractStatus === 'pending_guardian' ? 'wait' : 'bad') : 'none')}>
                              {s.activeClassId ? contractLabel(s.contractStatus) : '—'}
                            </td>
                          )}
                          <td>
                            {s.eligibilitySource ? (tr.eligibilitySources[s.eligibilitySource] || s.eligibilitySource) : '—'}
                          </td>
                        </tr>
                      );
                    })}
                  </Fragment>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}

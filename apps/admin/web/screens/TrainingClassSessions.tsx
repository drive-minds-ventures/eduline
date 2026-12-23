// Class Workspace Tab 2: Expandable Sessions list with inline Attendance, Recurring Generator & Session Editor.
import { useEffect, useRef, useState, type Dispatch, type MutableRefObject, type SetStateAction } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRight, CalendarClock, CalendarPlus, ChevronDown, ChevronRight, History, Pencil, Plus, Repeat, Trash2 } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { toLocalInput } from '../lib';
import { Badge, Callout, Segmented, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ConfirmButton } from '../components/TrainingConfirm';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { TeacherSelect } from './TrainingClasses';
import { InlinePanel } from './TrainingClassWorkspace';
import {
  buildAttendanceMarksPayload, isClassAttendanceOpen, isSessionAttendanceOpen, localeFor, nextAttendanceMarkCycle, sessionUlatYmd, splitSessionsForAttendance, todayUlatYmd, validateGenerateSessions, type AttendanceDraft,
} from './trainingHelpers';
import type {
  AdminTrainingClassDetail, AttendanceMark, ClassAttendanceMatrix, ClassSessionItem, Page, SessionAttendance, TrainingTeacher,
} from '../../shared/appapi';

const SESSION_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  scheduled: 'brand', in_progress: 'warning', completed: 'success', cancelled: 'neutral',
};
const LOW_RATE = 0.8;
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];

export function ClassSessionsAndAttendance({ detail, active = true, initialSessionId, readOnly, canManageSessions = !readOnly, draftBySession, setDraftBySession, closePanelRef }: {
  detail: AdminTrainingClassDetail;
  active?: boolean;
  initialSessionId?: string | null;
  readOnly: boolean;
  canManageSessions?: boolean;
  draftBySession: Record<string, AttendanceDraft>;
  setDraftBySession: Dispatch<SetStateAction<Record<string, AttendanceDraft>>>;
  closePanelRef?: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();

  const [viewMode, setViewMode] = useState<'list' | 'matrix'>('list');
  const [panel, setPanel] = useState<'none' | 'generate' | 'create' | { edit: ClassSessionItem }>('none');
  const [expandedId, setExpandedId] = useState<string | null>(initialSessionId || null);
  const [openPast, setOpenPast] = useState(false);
  const [openFuture, setOpenFuture] = useState(false);
  const userToggledRef = useRef(false);

  useEffect(() => {
    userToggledRef.current = false;
    setExpandedId(initialSessionId || null);
    setOpenPast(false);
    setOpenFuture(false);
  }, [detail.id, initialSessionId]);

  useEffect(() => {
    if (!closePanelRef) return;
    closePanelRef.current = () => {
      if (panel !== 'none') { setPanel('none'); return true; }
      return false;
    };
    return () => { closePanelRef.current = null; };
  }, [closePanelRef, panel]);

  const q = useQuery({
    queryKey: ['training', 'sessions', detail.id],
    queryFn: () => api.get<Page<ClassSessionItem>>(`/api/app/training/classes/${detail.id}/sessions`),
  });
  const teachers = useQuery({
    queryKey: ['training', 'teachers'],
    queryFn: () => api.get<Page<TrainingTeacher>>('/api/app/training/teachers'),
  });

  const invalidateSessions = () => {
    qc.invalidateQueries({ queryKey: ['training', 'sessions', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'session-attendance'] });
    qc.invalidateQueries({ queryKey: ['training', 'attendance-matrix', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'class', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
    qc.invalidateQueries({ queryKey: ['training', 'roster', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'students'] });
    qc.invalidateQueries({ queryKey: ['training', 'student'] });
    qc.invalidateQueries({ queryKey: ['training', 'student-attendance'] });
  };

  const delMut = useMutation({
    mutationFn: (id: string) => api.del(`/api/app/training/sessions/${id}`),
    onSuccess: (_, id) => {
      if (expandedId === id) setExpandedId(null);
      setPanel((p) => (typeof p === 'object' && p.edit.id === id ? 'none' : p));
      setDraftBySession((cur) => {
        if (!(id in cur)) return cur;
        const next = { ...cur };
        delete next[id];
        return next;
      });
      invalidateSessions();
      toast(tr.sessionDeleted);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const items = q.data?.items || [];
  const loc = localeFor(lang);
  const todayYmd = todayUlatYmd();
  const attendanceOpen = isClassAttendanceOpen(detail.status);
  const canEditSessions = canManageSessions && detail.status !== 'completed' && detail.status !== 'cancelled';
  const fmtRange = (s: ClassSessionItem) => {
    const start = new Date(s.startsAt);
    const end = new Date(s.endsAt);
    const datePart = start.toLocaleDateString(loc, { month: 'short', day: 'numeric', weekday: 'short' });
    const t1 = start.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', hour12: false });
    const t2 = end.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', hour12: false });
    return `${datePart} · ${t1}–${t2}`;
  };

  const updateDraft = (sessionId: string, updater: (prev: AttendanceDraft) => AttendanceDraft) =>
    setDraftBySession((cur) => {
      const nextDraft = updater(cur[sessionId] || {});
      if (Object.keys(nextDraft).length === 0) {
        if (!(sessionId in cur)) return cur;
        const copy = { ...cur };
        delete copy[sessionId];
        return copy;
      }
      return { ...cur, [sessionId]: nextDraft };
    });

  const renderSessionCard = (s: ClassSessionItem, isCurrent = false) => {
    const sessionAttOpen = isSessionAttendanceOpen(s, detail.status, todayYmd);
    const isPastOrToday = sessionUlatYmd(s.startsAt) <= todayYmd;
    const showUnmarked = sessionAttOpen && s.attendanceCount === 0 && Date.parse(s.startsAt) <= Date.now();
    const isOpen = sessionAttOpen && expandedId === s.id;
    const sessionDraft = draftBySession[s.id] || {};
    const sessionLocked = readOnly || !s.canOperate || s.status === 'cancelled';
    const hasUnsaved = sessionAttOpen && !sessionLocked && Object.keys(sessionDraft).length > 0;
    const headContent = (
      <span className="att-who" style={{ gap: 3, flex: 1, minWidth: 0 }}>
        {isCurrent && sessionAttOpen && <span className="tr-current-session-eyebrow">{tr.ws.sessionsCurrentLabel}</span>}
        <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <b>{s.title}</b>
          <Badge tone={SESSION_TONE[s.status] || 'neutral'}>{tr.sessionStatus[s.status] || s.status}</Badge>
          {attendanceOpen && s.attendanceCount > 0 ? (
            <Badge tone="success">{tr.hasAttendanceHint(s.attendanceCount)}</Badge>
          ) : showUnmarked ? (
            <span className="xtag">{a.unmarked}</span>
          ) : null}
          {hasUnsaved && <Badge tone="warning">*</Badge>}
        </span>
        <small className="muted">
          {[fmtRange(s), s.teacherName, s.locationOrLink, attendanceOpen && !isPastOrToday && s.status !== 'cancelled' ? tr.futureSessionHint : ''].filter(Boolean).join(' · ')}
        </small>
      </span>
    );
    return (
      <section key={s.id} className={`tr-session ${isOpen ? 'tr-session-open' : ''} ${isCurrent && sessionAttOpen ? 'tr-current-session' : ''}`}>
        <div className="tr-session-head">
          {sessionAttOpen ? (
            <button
              type="button"
              className="tr-session-toggle"
              aria-expanded={isOpen}
              onClick={() => {
                userToggledRef.current = true;
                setExpandedId(isOpen ? null : s.id);
              }}>
              {headContent}
              <ChevronDown size={16} className="tr-session-chev" />
            </button>
          ) : (
            <div className="tr-session-toggle" style={{ cursor: 'default' }}>
              {headContent}
            </div>
          )}
          {canEditSessions && (
            <span className="row-actions" style={{ flexShrink: 0 }}>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => setPanel({ edit: s })} aria-label={a.edit}>
                <Pencil size={13} />
              </button>
              <ConfirmButton
                tone="danger"
                label={<Trash2 size={13} />}
                ariaLabel={tr.removeStep}
                title={s.attendanceCount > 0 ? tr.errors.session_has_attendance : tr.removeStep}
                confirmLabel={tr.removeStep}
                busy={s.attendanceCount > 0 || delMut.isPending}
                onConfirm={() => { if (s.attendanceCount === 0) delMut.mutate(s.id); }}
              />
            </span>
          )}
        </div>
        {isOpen && (
          <SessionAttendancePanel
            session={s}
            active={active && viewMode === 'list'}
            readOnly={sessionLocked}
            draft={sessionDraft}
            setDraft={(u) => updateDraft(s.id, u)}
            onSaved={invalidateSessions}
          />
        )}
      </section>
    );
  };

  const { current, past, future, draftExtras } = splitSessionsForAttendance(
    items,
    Date.now(),
    new Set(Object.keys(draftBySession)),
    initialSessionId,
    attendanceOpen,
  );
  const pastUnmarkedCount = attendanceOpen
    ? past.filter((s) => s.status !== 'cancelled' && s.attendanceCount === 0).length
    : 0;

  useEffect(() => {
    if (!initialSessionId || !future.some((s) => s.id === initialSessionId)) return;
    setOpenFuture(true);
  }, [initialSessionId, future]);

  useEffect(() => {
    if (userToggledRef.current || !attendanceOpen || !current) return;
    setExpandedId((prev) => prev || initialSessionId || current.id);
  }, [attendanceOpen, current, initialSessionId]);

  const effectiveViewMode = attendanceOpen ? viewMode : 'list';

  return (
    <div className="stack">
      {!attendanceOpen && detail.status !== 'cancelled' && (
        <Callout tone="info">{tr.preStartAttendanceHint}</Callout>
      )}
      {(attendanceOpen || canEditSessions) && (
        <div className="row-actions" style={{ justifyContent: attendanceOpen ? 'space-between' : 'flex-end', flexWrap: 'wrap' }}>
          {attendanceOpen && (
            <Segmented
              size="sm"
              value={effectiveViewMode}
              onChange={setViewMode}
              options={[
                { value: 'list', label: tr.ws.listView },
                { value: 'matrix', label: tr.ws.matrixView },
              ]}
            />
          )}
          {canEditSessions && effectiveViewMode === 'list' && (
            <div className="row-actions" style={{ flexWrap: 'wrap' }}>
              <button type="button" className="btn btn-sm" onClick={() => setPanel(panel === 'create' ? 'none' : 'create')}>
                <CalendarPlus size={14} /> {tr.addSession}
              </button>
              <button type="button" className="btn btn-primary btn-sm" onClick={() => setPanel(panel === 'generate' ? 'none' : 'generate')}>
                <Repeat size={14} /> {tr.generateSessions}
              </button>
            </div>
          )}
        </div>
      )}

      {effectiveViewMode === 'matrix' ? (
        <ClassAttendanceMatrixView
          classId={detail.id}
          readOnly={readOnly || detail.status === 'cancelled'}
          onChanged={invalidateSessions}
        />
      ) : (
        <>

      {panel === 'generate' && canEditSessions && (
        <GenerateSessionsPanel
          detail={detail}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onDone={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {panel === 'create' && canEditSessions && (
        <SessionFormPanel
          detail={detail}
          session={null}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onSaved={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {typeof panel === 'object' && 'edit' in panel && canEditSessions && (
        <SessionFormPanel
          key={panel.edit.id}
          detail={detail}
          session={panel.edit}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onSaved={(saved) => {
            if (saved.status === 'cancelled') updateDraft(saved.id, () => ({}));
            invalidateSessions();
            setPanel('none');
          }}
        />
      )}

      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <Callout tone="info">{tr.noSessions}</Callout>
      ) : !attendanceOpen ? (
        <div className="tr-sessions">{[...items].sort((x, y) => Date.parse(x.startsAt) - Date.parse(y.startsAt)).map((s) => renderSessionCard(s))}</div>
      ) : (
        <>
          {current && (
            <div className="tr-sessions">{renderSessionCard(current, true)}</div>
          )}
          {draftExtras.length > 0 && (
            <div className="tr-sessions">{draftExtras.map((s) => renderSessionCard(s))}</div>
          )}
          {past.length > 0 && (
            <section className={`ref-fold ref-neutral ${openPast ? 'ref-open' : ''}`}>
              <button type="button" className="ref-fold-head" aria-expanded={openPast} onClick={() => setOpenPast((v) => !v)}>
                <ChevronRight size={16} className="ref-chev" />
                <span className="ref-ico" aria-hidden><History size={16} /></span>
                <span className="ref-title">{tr.ws.sessionsPastTitle}</span>
                {pastUnmarkedCount > 0 && <Badge tone="danger">{tr.ws.unmarkedBadge(pastUnmarkedCount)}</Badge>}
                <span className="ref-sum">{past.length}</span>
              </button>
              {openPast && (
                <div className="ref-body">
                  <div className="tr-sessions">{past.map((s) => renderSessionCard(s))}</div>
                </div>
              )}
            </section>
          )}
          {future.length > 0 && (
            <section className={`ref-fold ref-neutral ${openFuture ? 'ref-open' : ''}`}>
              <button type="button" className="ref-fold-head" aria-expanded={openFuture} onClick={() => setOpenFuture((v) => !v)}>
                <ChevronRight size={16} className="ref-chev" />
                <span className="ref-ico" aria-hidden><CalendarClock size={16} /></span>
                <span className="ref-title">{tr.ws.sessionsFutureTitle}</span>
                <span className="ref-sum">{future.length}</span>
              </button>
              {openFuture && (
                <div className="ref-body">
                  <div className="tr-sessions">{future.map((s) => renderSessionCard(s))}</div>
                </div>
              )}
            </section>
          )}
        </>
      )}
        </>
      )}
    </div>
  );
}

const MATRIX_GLYPH: Record<string, string> = { present: '●', late: '▲', absent: '✕', excused: '○' };

function ClassAttendanceMatrixView({ classId, readOnly, onChanged }: { classId: string; readOnly: boolean; onChanged: () => void }) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { openStudent } = useOpenTraining();
  const loc = localeFor(lang);
  const key = ['training', 'attendance-matrix', classId];

  const q = useQuery({
    queryKey: key,
    queryFn: () => api.get<ClassAttendanceMatrix>(`/api/app/training/classes/${classId}/attendance-matrix`),
  });

  const cycleMut = useMutation({
    mutationFn: ({ sessionId, accountId, mark }: { sessionId: string; accountId: string; mark: AttendanceMark | null }) =>
      // Omit `reason` so cycling a mark never overwrites an existing teacher note.
      api.put<SessionAttendance>(`/api/app/training/sessions/${sessionId}/attendance`, {
        marks: [{ accountId, mark }],
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: key });
      onChanged();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const mx = q.data;
  if (!mx || mx.sessions.length === 0) return <Callout tone="info">{tr.noSessions}</Callout>;
  if (mx.students.length === 0) return <p className="muted small">{a.nobodyYet}</p>;
  const todayYmd = todayUlatYmd();
  const futureSessionIds = new Set(mx.sessions.filter((s) => sessionUlatYmd(s.startsAt) > todayYmd).map((s) => s.id));

  return (
    <div className="tr-matrix-wrap">
      <table className="tr-matrix">
        <thead>
          <tr>
            <th className="tr-matrix-sticky">{a.tabPeople}</th>
            <th className="num">%</th>
            {mx.sessions.map((s) => {
              const dt = new Date(s.startsAt);
              const label = dt.toLocaleDateString(loc, { month: 'numeric', day: 'numeric' });
              return (
                <th key={s.id} title={`${s.title} · ${dt.toLocaleString(loc)}`}>
                  <span>{label}</span>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {mx.students.map((st) => {
            const pct = st.rate != null ? Math.round(st.rate * 100) : null;
            return (
              <tr key={st.accountId}>
                <td className="tr-matrix-sticky">
                  <button type="button" className="link-btn" onClick={() => openStudent(st.accountId, classId)}>
                    <b>{st.fullName}</b>
                  </button>
                  {st.consecutiveAbsences >= 2 && (
                    <Badge tone="danger" title={tr.ws.streakAlert(st.consecutiveAbsences)}>{st.consecutiveAbsences}!</Badge>
                  )}
                </td>
                <td className={`num tnum ${pct != null && pct < LOW_RATE * 100 ? 'text-danger' : 'muted'}`}>
                  {pct != null ? `${pct}%` : '—'}
                </td>
                {mx.sessions.map((s) => {
                  const mark = st.marks[s.id] as AttendanceMark | undefined;
                  const next = nextAttendanceMarkCycle(mark);
                  const isFuture = futureSessionIds.has(s.id);
                  const showFutureDisabled = !mark && isFuture;
                  const cellLocked = readOnly || !s.canOperate || showFutureDisabled || cycleMut.isPending;
                  const tip = showFutureDisabled
                    ? `${st.fullName} · ${s.title}: ${tr.ws.futureSessionHint}`
                    : `${st.fullName} · ${s.title}: ${mark ? a.marks[mark] : a.unmarked}`;
                  return (
                    <td key={s.id} className="tr-matrix-cell-td">
                      <button
                        type="button"
                        disabled={cellLocked}
                        className={`tr-mcell ${showFutureDisabled ? 'tr-mcell-future' : `tr-mcell-${mark || 'empty'}`}`}
                        title={tip}
                        aria-label={tip}
                        onClick={() => cycleMut.mutate({ sessionId: s.id, accountId: st.accountId, mark: next })}>
                        {showFutureDisabled ? '–' : mark ? MATRIX_GLYPH[mark] : '·'}
                      </button>
                    </td>
                  );
                })}
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="tr-matrix-legend">
        <span className="tr-mcell-present">● {a.marks.present}</span>
        <span className="tr-mcell-late">▲ {a.marks.late}</span>
        <span className="tr-mcell-absent">✕ {a.marks.absent}</span>
        <span className="tr-mcell-excused">○ {a.marks.excused}</span>
        <span className="tr-mcell-empty">· {tr.ws.matrixClearLegend}</span>
      </div>
    </div>
  );
}

export function SessionAttendancePanel({ session, active = true, readOnly, draft, setDraft, onSaved }: {
  session: ClassSessionItem;
  active?: boolean;
  readOnly: boolean;
  draft: AttendanceDraft;
  setDraft: (updater: (prev: AttendanceDraft) => AttendanceDraft) => void;
  onSaved: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { openStudent } = useOpenTraining();
  const key = ['training', 'session-attendance', session.id];
  const [focusIdx, setFocusIdx] = useState(-1);

  const q = useQuery({
    queryKey: key,
    queryFn: () => api.get<SessionAttendance>(`/api/app/training/sessions/${session.id}/attendance`),
  });

  const items = q.data?.items || [];
  const activeDraft = readOnly ? {} : draft;
  const baseOf = (id: string) => items.find((x) => x.accountId === id);
  const markOf = (id: string) => activeDraft[id]?.mark ?? baseOf(id)?.mark ?? null;
  const reasonOf = (id: string) => activeDraft[id]?.reason ?? baseOf(id)?.reason ?? '';
  const set = (id: string, patch: Partial<{ mark: AttendanceMark; reason: string }>) =>
    setDraft((d) => {
      const prev = d[id];
      const base = baseOf(id);
      return {
        ...d,
        [id]: {
          mark: patch.mark ?? prev?.mark ?? base?.mark ?? 'present',
          reason: patch.reason ?? prev?.reason ?? base?.reason ?? '',
        },
      };
    });
  const markAllPresent = () =>
    setDraft((d) => {
      const next = { ...d };
      for (const x of items) {
        if (!next[x.accountId]?.mark && !x.mark) {
          next[x.accountId] = { mark: 'present', reason: '' };
        }
      }
      return next;
    });

  const save = useMutation({
    mutationFn: async (opts?: { overrideDraft?: AttendanceDraft }) => {
      const payloadDraft = opts?.overrideDraft ?? activeDraft;
      return api.put<SessionAttendance>(`/api/app/training/sessions/${session.id}/attendance`, {
        marks: buildAttendanceMarksPayload(payloadDraft),
      });
    },
    onSuccess: (d) => {
      qc.setQueryData(key, d);
      setDraft(() => ({}));
      onSaved();
      toast(a.attendanceSaved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const handleAllPresentAndSave = () => {
    const nextDraft: AttendanceDraft = { ...activeDraft };
    for (const x of items) {
      if (!nextDraft[x.accountId]?.mark && !x.mark) {
        nextDraft[x.accountId] = { mark: 'present', reason: '' };
      }
    }
    if (Object.keys(nextDraft).length === 0) return;
    save.mutate({ overrideDraft: nextDraft });
  };

  useEffect(() => {
    if (!active || readOnly || save.isPending || items.length === 0) return;
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target?.isContentEditable || e.metaKey || e.ctrlKey || e.altKey) return;
      if (document.querySelectorAll('[role="dialog"][aria-modal="true"]').length > 1) return;
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        setFocusIdx((i) => Math.min(items.length - 1, i + 1));
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        setFocusIdx((i) => Math.max(0, i - 1));
      } else if (focusIdx >= 0 && focusIdx < items.length) {
        const lower = e.key.toLowerCase();
        const map: Record<string, AttendanceMark> = { p: 'present', l: 'late', a: 'absent', e: 'excused' };
        if (map[lower]) {
          e.preventDefault();
          set(items[focusIdx].accountId, { mark: map[lower] });
        }
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [active, readOnly, save.isPending, items, focusIdx]); // eslint-disable-line react-hooks/exhaustive-deps

  const locked = readOnly || save.isPending;
  const countMark = (k: AttendanceMark) => items.filter((x) => markOf(x.accountId) === k).length;
  const unmarkedCount = items.filter((x) => !markOf(x.accountId)).length;
  const hasDraft = Object.keys(activeDraft).length > 0;

  return (
    <div className="tr-session-body">
      {session.status === 'cancelled' && <Callout tone="info">{tr.cancelledSessionAtt}</Callout>}
      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted small" style={{ margin: 0 }}>{a.nobodyYet}</p>
      ) : (
        <>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
            <small className="muted">{!readOnly ? tr.ws.keyboardHint : a.tabAttendance}</small>
            {!readOnly && unmarkedCount > 0 && (
              <div className="row-actions">
                <button type="button" className="btn btn-ghost btn-sm" disabled={save.isPending} onClick={markAllPresent}>
                  {a.allPresent}
                </button>
                <button type="button" className="btn btn-sm" disabled={save.isPending} onClick={handleAllPresentAndSave}>
                  {tr.ws.allPresentSave}
                </button>
              </div>
            )}
          </div>
          <ul className="att-list">
            {items.map((x, idx) => {
              const m = markOf(x.accountId);
              const low = x.rate !== null && x.rate < LOW_RATE;
              return (
                <li key={x.accountId} className={`att-row ${idx === focusIdx ? 'tr-att-focus' : ''}`} onClick={() => setFocusIdx(idx)}>
                  <button type="button" className="link-btn att-who" style={{ textAlign: 'left' }} onClick={(e) => { e.stopPropagation(); openStudent(x.accountId, session.classId); }}>
                    <b>{x.fullName}</b>
                    {x.rate !== null && <small className={low ? 'text-danger' : 'muted'} title={low ? a.lowRate : undefined}>{a.rate(Math.round(x.rate * 100))}</small>}
                  </button>
                  <span className="att-marks" role="group" aria-label={x.fullName}>
                    {MARKS.map((k) => (
                      <button key={k} type="button" disabled={locked} className={`chip att-${k} ${m === k ? 'chip-on' : ''}`} aria-pressed={m === k} onClick={() => set(x.accountId, { mark: k })}>
                        {a.marks[k]}
                      </button>
                    ))}
                  </span>
                  {m && m !== 'present' && (
                    <input className="input att-reason" disabled={locked} value={reasonOf(x.accountId)} placeholder={a.reasonPh} aria-label={a.reason}
                      onChange={(e) => set(x.accountId, { reason: e.target.value })} />
                  )}
                </li>
              );
            })}
          </ul>
          <div className="tr-att-sticky">
            <div className="tr-badge-row" style={{ marginTop: 0 }}>
              <span className="small"><b className="text-success">{countMark('present')}</b> {a.marks.present}</span>
              <span className="small"><b className="text-warning">{countMark('late')}</b> {a.marks.late}</span>
              <span className="small"><b className="text-danger">{countMark('absent')}</b> {a.marks.absent}</span>
              <span className="small"><b>{countMark('excused')}</b> {a.marks.excused}</span>
            </div>
            {!readOnly && hasDraft && (
              <div className="row-actions" style={{ flexWrap: 'wrap' }}>
                <button type="button" className="btn btn-ghost btn-sm" disabled={save.isPending} onClick={() => setDraft(() => ({}))}>{a.cancel}</button>
                <button type="button" className="btn btn-primary btn-sm" disabled={save.isPending} onClick={() => save.mutate({})}>{a.saveAttendance}</button>
              </div>
            )}
          </div>
        </>
      )}
    </div>
  );
}

function GenerateSessionsPanel({ detail, teachers, onClose, onDone }: {
  detail: AdminTrainingClassDetail; teachers: TrainingTeacher[]; onClose: () => void; onDone: () => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const defaultLoc = typeof detail.schedule?.location === 'string' ? detail.schedule.location : '';
  const defaultDays = detail.scheduleType?.code === '5day' ? [1, 2, 3, 4, 5] : detail.scheduleType?.code === 'evening' ? [1, 2, 3, 4] : [1, 3, 5];

  const [startDate, setStartDate] = useState(detail.startsOn || todayUlatYmd());
  const [weekdays, setWeekdays] = useState<number[]>(defaultDays);
  const [startTime, setStartTime] = useState(detail.scheduleType?.code === 'evening' ? '18:30' : '10:00');
  const [endTime, setEndTime] = useState(detail.scheduleType?.code === 'evening' ? '20:30' : '12:00');
  const [count, setCount] = useState('12');
  const [locationOrLink, setLocationOrLink] = useState(defaultLoc);
  const [titlePrefix, setTitlePrefix] = useState('');
  const [teacherId, setTeacherId] = useState(detail.teacherId || '');

  const toggleDay = (d: number) =>
    setWeekdays((cur) => (cur.includes(d) ? cur.filter((x) => x !== d) : [...cur, d].sort((x, y) => x - y)));

  const canGenerate = validateGenerateSessions({ startDate, weekdays, startTime, endTime, count });

  const gen = useMutation({
    mutationFn: () => api.post<{ created: number; skipped: number }>(`/api/app/training/classes/${detail.id}/sessions/generate`, {
      startDate,
      weekdays,
      startTime,
      endTime,
      count: Number(count),
      locationOrLink: locationOrLink.trim(),
      titlePrefix: titlePrefix.trim(),
      ...(teacherId ? { teacherId } : {}),
    }),
    onSuccess: (res) => { toast(tr.genResult(res.created, res.skipped)); onDone(); },
    onError: (e) => toast(errText(e), 'error'),
  });

  return (
    <InlinePanel title={tr.generateSessions} onClose={onClose}>
      <div className="tr-grid-4">
        <label className="form-row"><span className="form-label">{tr.genStartDate}</span>
          <input className="input" type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genStartTime}</span>
          <input className="input" type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genEndTime}</span>
          <input className="input" type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genCount}</span>
          <input className="input" type="number" min={1} max={60} step={1} value={count} onChange={(e) => setCount(e.target.value)} /></label>
      </div>
      <div className="form-row">
        <span className="form-label">{tr.genWeekdays}</span>
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          {tr.weekdays.map((wd) => (
            <button
              key={wd.value}
              type="button"
              className={`chip ${weekdays.includes(wd.value) ? 'chip-on' : ''}`}
              aria-pressed={weekdays.includes(wd.value)}
              onClick={() => toggleDay(wd.value)}>
              {wd.label}
            </button>
          ))}
        </div>
      </div>
      <div className="tr-grid-3">
        <label className="form-row"><span className="form-label">{tr.sessionLocation}</span>
          <input className="input" value={locationOrLink} placeholder={tr.scheduleLocationPh} onChange={(e) => setLocationOrLink(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.genPrefix}</span>
          <input className="input" value={titlePrefix} placeholder={tr.genPrefixPh} onChange={(e) => setTitlePrefix(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.teacher}</span>
          <TeacherSelect
            value={teacherId}
            onChange={setTeacherId}
            teachers={teachers}
            fallbackId={detail.teacherId}
            fallbackName={detail.teacherName}
            emptyLabel={tr.teacherNone}
          />
        </label>
      </div>
      <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn btn-sm" onClick={onClose}>{a.cancel}</button>
        <button type="button" className="btn btn-primary btn-sm" disabled={!canGenerate || gen.isPending} onClick={() => gen.mutate()}>
          <Plus size={13} /> {tr.genSubmit}
        </button>
      </div>
    </InlinePanel>
  );
}

function SessionFormPanel({ detail, session, teachers, onClose, onSaved }: {
  detail: AdminTrainingClassDetail; session: ClassSessionItem | null; teachers: TrainingTeacher[]; onClose: () => void; onSaved: (saved: ClassSessionItem) => void;
}) {
  const tr = useTrainingT();
  const a = useAppT();
  const toast = useToast();
  const errText = useTrainingError();
  const defaultLoc = typeof detail.schedule?.location === 'string' ? detail.schedule.location : '';

  const [title, setTitle] = useState(session?.title || '');
  const [startsAt, setStartsAt] = useState(session ? toLocalInput(session.startsAt) : `${todayUlatYmd()}T18:30`);
  const [endsAt, setEndsAt] = useState(session ? toLocalInput(session.endsAt) : `${todayUlatYmd()}T20:30`);
  const [locationOrLink, setLocationOrLink] = useState(session ? session.locationOrLink : defaultLoc);
  const [teacherId, setTeacherId] = useState(session?.teacherId || detail.teacherId || '');
  const [status, setStatus] = useState<string>(session?.status || 'scheduled');

  const startMs = Date.parse(startsAt);
  const endMs = Date.parse(endsAt);
  const validRange = !Number.isNaN(startMs) && !Number.isNaN(endMs) && endMs > startMs;

  const save = useMutation({
    mutationFn: () => {
      const body: Record<string, unknown> = {
        title: title.trim(),
        startsAt: new Date(startMs).toISOString(),
        endsAt: new Date(endMs).toISOString(),
        locationOrLink: locationOrLink.trim(),
        status,
        ...(teacherId ? { teacherId } : {}),
      };
      return session
        ? api.patch<ClassSessionItem>(`/api/app/training/sessions/${session.id}`, body)
        : api.post<ClassSessionItem>(`/api/app/training/classes/${detail.id}/sessions`, body);
    },
    onSuccess: (saved) => { toast(tr.sessionSaved); onSaved(saved); },
    onError: (e) => toast(errText(e), 'error'),
  });

  return (
    <InlinePanel title={session ? a.edit : tr.addSession} onClose={onClose}>
      <div className="tr-grid-2">
        <label className="form-row"><span className="form-label">{tr.sessionTitle}</span>
          <input className="input" value={title} placeholder={tr.sessionTitlePh} onChange={(e) => setTitle(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.status}</span>
          <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
            {((detail.status === 'open' || detail.status === 'full')
              ? (['scheduled', 'cancelled'] as const)
              : (['scheduled', 'in_progress', 'completed', 'cancelled'] as const)).map((s) => (
              <option key={s} value={s}>{tr.sessionStatus[s]}</option>
            ))}
          </select></label>
      </div>
      <div className="tr-grid-2">
        <label className="form-row"><span className="form-label">{tr.sessionStarts} *</span>
          <input className="input" type="datetime-local" value={startsAt} onChange={(e) => setStartsAt(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.sessionEnds} *</span>
          <input className="input" type="datetime-local" value={endsAt} onChange={(e) => setEndsAt(e.target.value)} /></label>
      </div>
      <div className="tr-grid-2">
        <label className="form-row"><span className="form-label">{tr.sessionLocation}</span>
          <input className="input" value={locationOrLink} placeholder={tr.scheduleLocationPh} onChange={(e) => setLocationOrLink(e.target.value)} /></label>
        <label className="form-row"><span className="form-label">{tr.teacher}</span>
          <TeacherSelect
            value={teacherId}
            onChange={setTeacherId}
            teachers={teachers}
            fallbackId={session ? session.teacherId : detail.teacherId}
            fallbackName={session ? session.teacherName : detail.teacherName}
            emptyLabel={tr.teacherNone}
          />
        </label>
      </div>
      <div className="row-actions" style={{ justifyContent: 'flex-end' }}>
        <button type="button" className="btn btn-sm" onClick={onClose}>{a.cancel}</button>
        <button type="button" className="btn btn-primary btn-sm" disabled={!validRange || save.isPending} onClick={() => save.mutate()}>
          {a.save}
        </button>
      </div>
    </InlinePanel>
  );
}

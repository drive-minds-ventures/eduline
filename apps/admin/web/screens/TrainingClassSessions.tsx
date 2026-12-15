// Class Workspace Tab 2: Expandable Sessions list with inline Attendance, Recurring Generator & Session Editor.
import { useState, type MutableRefObject } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { CalendarPlus, ChevronDown, Pencil, Plus, Repeat, Trash2 } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { toLocalInput } from '../lib';
import { Badge, Callout, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { TeacherSelect } from './TrainingClasses';
import { InlinePanel } from './TrainingClassWorkspace';
import {
  buildAttendanceMarksPayload, localeFor, validateGenerateSessions, type AttendanceDraft,
} from './trainingHelpers';
import type {
  AdminTrainingClassDetail, AttendanceMark, ClassSessionItem, Page, SessionAttendance, TrainingTeacher,
} from '../../shared/appapi';

const SESSION_TONE: Record<string, 'success' | 'warning' | 'brand' | 'neutral' | 'danger'> = {
  scheduled: 'brand', in_progress: 'warning', completed: 'success', cancelled: 'neutral',
};
const LOW_RATE = 0.8;
const MARKS: AttendanceMark[] = ['present', 'late', 'absent', 'excused'];

const todayYmd = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

export function ClassSessionsAndAttendance({ detail, readOnly, closePanelRef }: {
  detail: AdminTrainingClassDetail; readOnly: boolean; closePanelRef: MutableRefObject<(() => boolean) | null>;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const { lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();

  const [panel, setPanel] = useState<'none' | 'generate' | 'create' | { edit: ClassSessionItem }>('none');
  const [expandedId, setExpandedId] = useState<string | null>(null);
  // Lift unsaved attendance drafts across expand/collapse so switching sessions never discards marks.
  const [draftBySession, setDraftBySession] = useState<Record<string, AttendanceDraft>>({});

  closePanelRef.current = () => {
    if (panel !== 'none') { setPanel('none'); return true; }
    return false;
  };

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
    qc.invalidateQueries({ queryKey: ['training', 'class', detail.id] });
    qc.invalidateQueries({ queryKey: ['training', 'classes'] });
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

  return (
    <div className="stack">
      {!readOnly && (
        <div className="row-actions" style={{ justifyContent: 'flex-end', flexWrap: 'wrap' }}>
          <button type="button" className="btn btn-sm" onClick={() => setPanel(panel === 'create' ? 'none' : 'create')}>
            <CalendarPlus size={14} /> {tr.addSession}
          </button>
          <button type="button" className="btn btn-primary btn-sm" onClick={() => setPanel(panel === 'generate' ? 'none' : 'generate')}>
            <Repeat size={14} /> {tr.generateSessions}
          </button>
        </div>
      )}

      {panel === 'generate' && (
        <GenerateSessionsPanel
          detail={detail}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onDone={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {panel === 'create' && (
        <SessionFormPanel
          detail={detail}
          session={null}
          teachers={teachers.data?.items || []}
          onClose={() => setPanel('none')}
          onSaved={() => { invalidateSessions(); setPanel('none'); }}
        />
      )}
      {typeof panel === 'object' && 'edit' in panel && (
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
      ) : (
        <div className="tr-sessions">
          {items.map((s) => {
            const isOpen = expandedId === s.id;
            const sessionDraft = draftBySession[s.id] || {};
            const hasUnsaved = !readOnly && s.status !== 'cancelled' && Object.keys(sessionDraft).length > 0;
            return (
              <section key={s.id} className={`tr-session ${isOpen ? 'tr-session-open' : ''}`}>
                <div className="tr-session-head">
                  <button
                    type="button"
                    className="tr-session-toggle"
                    aria-expanded={isOpen}
                    onClick={() => setExpandedId(isOpen ? null : s.id)}>
                    <span className="att-who" style={{ gap: 3, flex: 1, minWidth: 0 }}>
                      <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                        <b>{s.title}</b>
                        <Badge tone={SESSION_TONE[s.status] || 'neutral'}>{tr.sessionStatus[s.status] || s.status}</Badge>
                        {s.attendanceCount > 0 ? (
                          <Badge tone="success">{tr.hasAttendanceHint(s.attendanceCount)}</Badge>
                        ) : (
                          <span className="xtag">{a.unmarked}</span>
                        )}
                        {hasUnsaved && <Badge tone="warning">*</Badge>}
                      </span>
                      <small className="muted">
                        {[fmtRange(s), s.teacherName, s.locationOrLink].filter(Boolean).join(' · ')}
                      </small>
                    </span>
                    <ChevronDown size={16} className="tr-session-chev" />
                  </button>
                  {!readOnly && (
                    <span className="row-actions" style={{ flexShrink: 0 }}>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => setPanel({ edit: s })} aria-label={a.edit}>
                        <Pencil size={13} />
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        disabled={s.attendanceCount > 0 || delMut.isPending}
                        aria-label={tr.removeStep}
                        title={s.attendanceCount > 0 ? tr.hasAttendanceHint(s.attendanceCount) : tr.removeStep}
                        onClick={() => { if (window.confirm(tr.deleteSessionConfirm(s.title))) delMut.mutate(s.id); }}>
                        <Trash2 size={13} />
                      </button>
                    </span>
                  )}
                </div>
                {isOpen && (
                  <SessionAttendanceBody
                    session={s}
                    readOnly={readOnly || s.status === 'cancelled'}
                    draft={sessionDraft}
                    setDraft={(u) => updateDraft(s.id, u)}
                    onSaved={invalidateSessions}
                  />
                )}
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}

function SessionAttendanceBody({ session, readOnly, draft, setDraft, onSaved }: {
  session: ClassSessionItem;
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
  const key = ['training', 'session-attendance', session.id];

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
    mutationFn: () => api.put<SessionAttendance>(`/api/app/training/sessions/${session.id}/attendance`, {
      marks: buildAttendanceMarksPayload(activeDraft),
    }),
    onSuccess: (d) => {
      qc.setQueryData(key, d);
      setDraft(() => ({}));
      onSaved();
      toast(a.attendanceSaved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const locked = readOnly || save.isPending;
  const came = items.filter((x) => ['present', 'late'].includes(markOf(x.accountId) || '')).length;

  return (
    <div className="tr-session-body">
      {session.status === 'cancelled' && <Callout tone="info">{tr.cancelledSessionAtt}</Callout>}
      {q.isLoading ? <Skeleton lines={3} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : items.length === 0 ? (
        <p className="muted small" style={{ margin: 0 }}>{a.nobodyYet}</p>
      ) : (
        <>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, flexWrap: 'wrap' }}>
            <span className="muted small">{a.tabAttendance}: <b>{came}/{items.length}</b></span>
            {!readOnly && (
              <button type="button" className="btn btn-ghost btn-sm" disabled={save.isPending} onClick={markAllPresent}>
                {a.allPresent}
              </button>
            )}
          </div>
          <ul className="att-list">
            {items.map((x) => {
              const m = markOf(x.accountId);
              const low = x.rate !== null && x.rate < LOW_RATE;
              return (
                <li key={x.accountId} className="att-row">
                  <span className="att-who">
                    <b>{x.fullName}</b>
                    {x.rate !== null && <small className={low ? 'text-danger' : 'muted'} title={low ? a.lowRate : undefined}>{a.rate(Math.round(x.rate * 100))}</small>}
                  </span>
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
          {!readOnly && Object.keys(activeDraft).length > 0 && (
            <div className="row-actions att-save">
              <button type="button" className="btn btn-ghost" disabled={save.isPending} onClick={() => setDraft(() => ({}))}>{a.cancel}</button>
              <button type="button" className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>{a.saveAttendance}</button>
            </div>
          )}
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

  const [startDate, setStartDate] = useState(detail.startsOn || todayYmd());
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
  const [startsAt, setStartsAt] = useState(session ? toLocalInput(session.startsAt) : `${todayYmd()}T18:30`);
  const [endsAt, setEndsAt] = useState(session ? toLocalInput(session.endsAt) : `${todayYmd()}T20:30`);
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
            {(['scheduled', 'in_progress', 'completed', 'cancelled'] as const).map((s) => (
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

// Integrated Training Workspace Home (/ and /team when team.id === 'surgalt').
//   - Teacher view: HomeHero + Up Next hero card + ranked Today queue + Low-attendance Follow-Up + My Classes.
//   - Manager / Admin view: HomeHero + Action-Inbox (Needs Attention) + 3 Quick Actions + Demand-vs-Supply Level
//     Distribution + Teacher Load & Attendance Health table + subtle CRM C3 admissions fold.
import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertCircle, ArrowRight, CalendarCheck, CalendarClock, ChevronRight, FileSpreadsheet, GraduationCap, Play, Plus, Users } from 'lucide-react';
import { api, qs } from '../api';
import { useAppT } from '../appText';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { type Me } from '../lib';
import { SocialWaiting } from '../components/social/SocialChats';
import { Avatar, Badge, Callout, Card, EmptyState, Skeleton, Stat, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { HomeHero, WinsStrip } from '../components/Cheer';
import { useOpenTraining } from '../components/TrainingDrawerHost';
import { Fold, MyTasks } from './Homes';
import { useOpenAssessments, useUnmarkedSessions } from './Training';
import { WaitingPayments } from './TrainingPayments';
import { ClassModal } from './TrainingClasses';
import { levelColor } from './trainingColors';
import { activeClassCount, computeLevelCapacity, fetchAllPages, isClassStartOverdue, isStudyingTrainingStudent, localeFor, meetingsWaiting, scopeStudentsForCaller, sessionUlatYmd, todayUlatYmd, trainingPerms } from './trainingHelpers';
import type { Team } from '../../shared/teams';
import type {
  AdminTrainingClass, AdminTrainingSession, Page, TrainingClass, TrainingOverview, TrainingStudentOption,
} from '../../shared/appapi';

const LOW_RATE = 0.8;

export function TrainingHome({ me, team }: { me: Me; team: Team }) {
  const tr = useTrainingT();
  const a = useAppT();
  const { t, lang } = useT();
  const nav = useNavigate();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const { openClass, openStudent } = useOpenTraining();
  const { canManageClass, canViewAll } = trainingPerms(me);
  const todayYmd = todayUlatYmd();
  const loc = localeFor(lang);
  const [newClassCourseId, setNewClassCourseId] = useState<string | null>(null);

  const startClassMut = useMutation({
    mutationFn: (id: string) => api.patch<TrainingClass>(`/api/app/training/classes/${id}`, { status: 'in_progress' }),
    onSuccess: (_, id) => {
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class', id] });
      qc.invalidateQueries({ queryKey: ['training', 'sessions'] });
      qc.invalidateQueries({ queryKey: ['training', 'courses'] });
      toast(a.saved);
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const classesQ = useQuery({
    queryKey: ['training', 'classes'],
    queryFn: () => api.get<Page<AdminTrainingClass>>('/api/app/training/classes'),
  });
  const coursesQ = useQuery({
    queryKey: ['training', 'courses'],
    queryFn: () => api.get<TrainingOverview>('/api/app/training/courses'),
  });
  const studentsQ = useQuery({
    queryKey: ['training', 'students', 'levels', canViewAll ? 'all' : 'mine'],
    queryFn: () => fetchAllPages<TrainingStudentOption>(
      (cursor) => api.get<Page<TrainingStudentOption>>(
        `/api/app/training/students?${qs({ limit: 200, ...(canViewAll ? {} : { mine: 1 }), cursor })}`,
      ),
    ),
  });
  const unmarkedQ = useUnmarkedSessions(true, !canViewAll);
  const meetings = meetingsWaiting(useOpenAssessments(canViewAll).data?.items || []);
  const todaySessQ = useQuery({
    queryKey: ['training', 'sessions', 'today', todayYmd, canViewAll ? 'all' : 'mine'],
    queryFn: () => fetchAllPages<AdminTrainingSession>(
      (cursor) => api.get<Page<AdminTrainingSession>>(
        `/api/app/training/sessions?${qs({ from: todayYmd, to: todayYmd, ...(canViewAll ? {} : { mine: 1 }), limit: 100, cursor })}`,
      ),
    ),
  });
  const classes = classesQ.data?.items || [];
  const courses = (coursesQ.data?.items || []).filter((c) => c.active);
  const students = scopeStudentsForCaller(studentsQ.data?.items || [], canViewAll);
  const unmarked = unmarkedQ.data?.items || [];
  const todaySessions = (todaySessQ.data?.items || []).filter((s) => s.status !== 'cancelled');

  const loading = classesQ.isLoading || coursesQ.isLoading || studentsQ.isLoading;
  const err = classesQ.error || coursesQ.error || studentsQ.error || unmarkedQ.error || todaySessQ.error;

  const myClasses = useMemo(
    () => classes.filter((c) => c.isMine && c.status !== 'cancelled' && (c.status !== 'completed' || activeClassCount(c) > 0)),
    [classes],
  );
  const lowAttStudents = useMemo(
    () => students.filter((s) => s.attendanceRate != null && s.attendanceRate < LOW_RATE)
      .sort((x, y) => (x.attendanceRate ?? 0) - (y.attendanceRate ?? 0)),
    [students],
  );
  const pendingTotal = classes.reduce((sum, c) => sum + (c.status === 'cancelled' ? 0 : c.pendingCount), 0);
  // The same number as the Classes page: classes open for registration are not running yet, and teachers count their own
  const activeClassesTotal = classes.filter((c) => c.status === 'in_progress' && (canViewAll || c.isMine || !c.teacherId)).length;

  const capacityMap = useMemo(
    () => computeLevelCapacity(courses, classes, students),
    [courses, classes, students],
  );
  const shortages = useMemo(
    () => courses.filter((c) => capacityMap.get(c.id)?.shortage),
    [courses, capacityMap],
  );

  const levelBuckets = useMemo(() => {
    const counts = new Map<string, number>();
    let studyingTotal = 0;
    for (const s of students) {
      if (!isStudyingTrainingStudent(s) || !s.eligibleCourseId) continue;
      studyingTotal += 1;
      counts.set(s.eligibleCourseId, (counts.get(s.eligibleCourseId) || 0) + 1);
    }
    return {
      total: studyingTotal,
      rows: courses.map((c) => ({
        id: c.id,
        label: c.levelCode || c.title,
        color: levelColor(c.levelCode, c.sortOrder),
        n: counts.get(c.id) || 0,
        cap: capacityMap.get(c.id) || null,
      })),
    };
  }, [students, courses, capacityMap]);
  const maxLevel = Math.max(1, ...levelBuckets.rows.map((b) => b.n));

  const teacherLoad = useMemo(() => {
    const map = new Map<string, { id: string; name: string; classes: number; students: number; unmarked: number; rateSum: number; rateN: number }>();
    for (const c of classes) {
      if (c.status === 'cancelled' || c.status === 'completed') continue;
      const key = c.teacherId || '__none__';
      const entry = map.get(key) || {
        id: c.teacherId || '',
        name: c.teacherName || tr.teacherNone,
        classes: 0,
        students: 0,
        unmarked: 0,
        rateSum: 0,
        rateN: 0,
      };
      entry.classes += 1;
      entry.students += c.seatsTaken;
      entry.unmarked += c.unmarkedSessionCount;
      map.set(key, entry);
    }
    for (const s of students) {
      if (!s.teacherName || s.attendanceRate == null) continue;
      const entry = [...map.values()].find((x) => x.name === s.teacherName);
      if (entry) {
        entry.rateSum += s.attendanceRate;
        entry.rateN += 1;
      }
    }
    return [...map.values()].sort((x, y) => y.unmarked - x.unmarked || y.students - x.students);
  }, [classes, students, tr.teacherNone]);

  const fmtTime = (s: AdminTrainingSession) => {
    const start = new Date(s.startsAt);
    const end = new Date(s.endsAt);
    const t1 = start.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', hour12: false });
    const t2 = end.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', hour12: false });
    return `${t1}–${t2}`;
  };

  const hero = <><HomeHero me={me} team={team} /><WinsStrip me={me} team={team} /><SocialWaiting /></>;

  if (err) {
    return (
      <div className="page home-focus home-anim">
        {hero}
        <AppError error={err} onRetry={() => { classesQ.refetch(); coursesQ.refetch(); studentsQ.refetch(); unmarkedQ.refetch(); todaySessQ.refetch(); }} />
      </div>
    );
  }

  /* ───────────── Teacher Today View ───────────── */
  if (!canViewAll) {
    const liveTodaySessions = todaySessions.filter((s) => s.classStatus === 'in_progress');
    const upNext = liveTodaySessions.find((s) => s.attendanceCount === 0) || liveTodaySessions[0] || null;
    const actionItems: { key: string; title: string; sub: string; when: string; late?: boolean; color: string; onClick: () => void }[] = [];
    for (const c of myClasses.filter((cl) => isClassStartOverdue(cl, todayYmd))) {
      actionItems.push({
        key: `ovd:${c.id}`,
        title: c.name,
        sub: tr.ws.startOverdueTeacher(c.startsOn!),
        when: tr.ws.startOverdueBadge,
        late: true,
        color: levelColor(c.levelCode),
        onClick: () => openClass(c.id),
      });
    }
    for (const s of unmarked) {
      actionItems.push({
        key: `unm:${s.id}`,
        title: `${s.className} · ${s.title}`,
        sub: tr.ws.unmarkedPast,
        when: sessionUlatYmd(s.startsAt),
        late: true,
        color: levelColor(s.levelCode),
        onClick: () => openClass(s.classId, s.id),
      });
    }
    for (const s of liveTodaySessions) {
      if (unmarked.some((u) => u.id === s.id) || (upNext && s.id === upNext.id)) continue;
      actionItems.push({
        key: `tod:${s.id}`,
        title: `${s.className} · ${s.title}`,
        sub: s.attendanceCount > 0 ? tr.hasAttendanceHint(s.attendanceCount) : tr.ws.markNow,
        when: fmtTime(s),
        color: levelColor(s.levelCode),
        onClick: () => openClass(s.classId, s.id),
      });
    }
    for (const c of myClasses.filter((cl) => cl.status === 'completed' && activeClassCount(cl) > 0)) {
      const cnt = activeClassCount(c);
      actionItems.push({
        key: `grd:${c.id}`,
        title: c.name,
        sub: tr.ws.gradingReadySub(cnt),
        when: tr.ws.gradingStartBtn,
        color: levelColor(c.levelCode),
        onClick: () => openClass(c.id),
      });
    }

    return (
      <div className="page home-focus home-anim">
        {hero}
        <div className="xbar" style={{ flexWrap: 'wrap' }}>
          <div>
            <h1 style={{ fontSize: 22 }}>{tr.ws.today}</h1>
            <p className="muted small">{tr.ws.todaySub}</p>
          </div>
          <button
            type="button"
            className="btn btn-primary btn-sm"
            onClick={() => (upNext ? openClass(upNext.classId, upNext.id) : unmarked[0] ? openClass(unmarked[0].classId, unmarked[0].id) : nav('/classes'))}>
            <CalendarCheck size={15} /> {tr.ws.markNow}
          </button>
        </div>

        {/* Highlighted Up Next session card */}
        {upNext && (
          <section className="tr-upnext" style={{ '--lc': levelColor(upNext.levelCode) } as React.CSSProperties}>
            <span className="xcourse-level tr-level-pill" style={{ '--lc': levelColor(upNext.levelCode) } as React.CSSProperties}>
              {upNext.levelCode || '–'}
            </span>
            <div className="tr-upnext-main">
              <div className="eyebrow">{tr.ws.upNextLabel} · {fmtTime(upNext)}</div>
              <b>{upNext.className} · {upNext.title}</b>
              {upNext.locationOrLink && <small className="muted">{upNext.locationOrLink}</small>}
            </div>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => openClass(upNext.classId, upNext.id)}>
              <Play size={15} /> {tr.ws.markNow}
            </button>
          </section>
        )}

        <WaitingPayments onOpen={openStudent} />

        <div className="tr-kpi-strip">
          <Stat label={tr.ws.todaySessions} value={loading ? '…' : liveTodaySessions.length} tone="brand" icon={<CalendarCheck size={18} />} onClick={() => (liveTodaySessions[0] ? openClass(liveTodaySessions[0].classId, liveTodaySessions[0].id) : nav('/classes'))} />
          <Stat label={tr.ws.unmarkedPast} value={loading ? '…' : unmarked.length} tone={unmarked.length > 0 ? 'warning' : 'neutral'} icon={<AlertCircle size={18} />} onClick={() => (unmarked[0] ? openClass(unmarked[0].classId, unmarked[0].id) : nav('/classes'))} />
          <Stat label={tr.ws.myActiveStudents} value={loading ? '…' : students.filter((s) => s.enrollmentStatus === 'active').length} tone="success" icon={<Users size={18} />} onClick={() => nav('/students')} />
        </div>

        {loading ? (
          <Skeleton lines={4} height={54} />
        ) : actionItems.length === 0 && !upNext ? (
          <Card><EmptyState icon={<GraduationCap size={24} />} title={tr.ws.allCaughtUp} /></Card>
        ) : actionItems.length > 0 ? (
          <Card flush>
            <ul className="today-list today-list-plain">
              {actionItems.map((item) => (
                <li key={item.key}>
                  <button type="button" className="today-row" onClick={item.onClick}>
                    <span className="tr-dot" style={{ background: item.color }} aria-hidden />
                    <span className="today-who">
                      <b className="today-name">{item.title}</b>
                      <span className="today-do">{item.sub}</span>
                    </span>
                    <span className={`today-when ${item.late ? 'today-late' : ''}`}>{item.when}</span>
                    <ChevronRight size={17} className="muted" aria-hidden />
                  </button>
                </li>
              ))}
            </ul>
          </Card>
        ) : null}

        <MyTasks me={me} />

        <div className="folds">
          {lowAttStudents.length > 0 && (
            <Fold title={tr.ws.followUpTitle} hint={lowAttStudents.length}>
              <ul className="today-list today-list-plain">
                {lowAttStudents.slice(0, 10).map((s) => (
                  <li key={s.accountId}>
                    <button type="button" className="today-row" onClick={() => openStudent(s.accountId, s.activeClassId || undefined)}>
                      <Avatar name={s.fullName} size={28} />
                      <span className="today-who">
                        <b className="today-name">{s.fullName}</b>
                        <span className="today-do">{[s.eligibleLevelCode, s.activeClassName].filter(Boolean).join(' · ')}</span>
                      </span>
                      <Badge tone="danger">{Math.round((s.attendanceRate || 0) * 100)}%</Badge>
                      <ChevronRight size={16} className="muted" aria-hidden />
                    </button>
                  </li>
                ))}
              </ul>
            </Fold>
          )}
          {myClasses.length > 0 && (
            <Fold defaultOpen title={tr.ws.myClassesFold} hint={myClasses.length}>
              <div className="tr-class-list" style={{ padding: '4px 0' }}>
                {myClasses.map((cl) => (
                  <button key={cl.id} type="button" className="app-class app-class-with-level" onClick={() => openClass(cl.id)}>
                    <span className="xcourse-level tr-level-pill" style={{ '--lc': levelColor(cl.levelCode) } as React.CSSProperties}>{cl.levelCode || '–'}</span>
                    <span className="app-class-main">
                      <span className="app-class-title">
                        <b>{cl.name}</b>
                        <Badge tone={cl.status === 'in_progress' ? 'brand' : cl.status === 'completed' ? 'neutral' : 'success'}>{a.classStatus[cl.status] || cl.status}</Badge>
                        {isClassStartOverdue(cl, todayYmd) && <Badge tone="danger">{tr.ws.startOverdueBadge}</Badge>}
                        {cl.status === 'in_progress' && cl.unmarkedSessionCount > 0 && <Badge tone="warning">{tr.ws.unmarkedBadge(cl.unmarkedSessionCount)}</Badge>}
                      </span>
                      <small className="muted">{[cl.scheduleType?.label, a.seatsOf(cl.seatsTaken, cl.seats)].filter(Boolean).join(' · ')}</small>
                    </span>
                    <ChevronRight size={16} className="muted" aria-hidden />
                  </button>
                ))}
              </div>
            </Fold>
          )}
        </div>
      </div>
    );
  }

  /* ───────────── Manager / Admin Overview (Finance-inspired Action Inbox + Quick Actions + Demand vs Supply) ───────────── */
  const inboxItems: { key: string; text: string; tone: 'warning' | 'danger' | 'brand'; icon: React.ReactNode; onClick: () => void; actionLabel?: string; onAction?: () => void; actionPrimary?: boolean; actionBusy?: boolean }[] = [];
  for (const c of classes.filter((cl) => isClassStartOverdue(cl, todayYmd))) {
    inboxItems.push({
      key: `ovd:${c.id}`,
      text: tr.ws.startOverdueManager(c.name, c.startsOn!),
      tone: 'danger',
      icon: <AlertCircle size={18} />,
      onClick: () => openClass(c.id),
      ...(canManageClass ? {
        actionLabel: tr.ws.startClassBtn,
        onAction: () => startClassMut.mutate(c.id),
        actionPrimary: true,
        actionBusy: startClassMut.isPending,
      } : {}),
    });
  }
  // Placement meetings: one opens the student straight away, more open the list of them.
  for (const [key, text, list] of [
    ['meet', tr.placementTest.meetingsToSchedule, meetings.toSchedule], ['meetDone', tr.placementTest.meetingsToPlace, meetings.toPlace],
  ] as const) {
    if (!list.length) continue;
    inboxItems.push({
      key,
      text: list.length === 1 ? `${text}: ${list[0].studentName || 1}` : `${text}: ${list.length}`,
      tone: 'warning',
      icon: <CalendarClock size={18} />,
      actionLabel: key === 'meet' ? tr.placementTest.legacyScheduleBtn : undefined,
      onClick: () => (list.length === 1 ? openStudent(list[0].studentId) : nav('/flow/deal?meeting=1')),
    });
  }
  const reportedTotal = students.filter((s) => !s.paidAt && !!s.paymentReportedAt).length;
  if (reportedTotal > 0) {
    inboxItems.push({
      key: 'reported',
      text: `${tr.ws.deals.reportedChip}: ${reportedTotal}`,
      tone: 'warning',
      icon: <Users size={18} />,
      onClick: () => nav('/flow/deal?stage=payment'),
    });
  }
  if (pendingTotal > 0) {
    inboxItems.push({
      key: 'pending',
      text: `${tr.flowKpi.pendingEnroll}: ${pendingTotal}`,
      tone: 'warning',
      icon: <Users size={18} />,
      onClick: () => nav('/flow/deal?stage=contract'),
    });
  }
  if (unmarked.length > 0) {
    inboxItems.push({
      key: 'unmarked',
      text: `${tr.ws.unmarkedPast}: ${unmarked.length}`,
      tone: 'danger',
      icon: <AlertCircle size={18} />,
      onClick: () => nav('/classes?unmarked=1'),
    });
  }
  for (const c of classes.filter((cl) => cl.status === 'completed' && activeClassCount(cl) > 0)) {
    const cnt = activeClassCount(c);
    inboxItems.push({
      key: `grd:${c.id}`,
      text: `${c.name} — ${tr.ws.gradingReadySub(cnt)}`,
      tone: 'brand',
      icon: <GraduationCap size={18} />,
      actionLabel: tr.ws.gradingStartBtn,
      onClick: () => openClass(c.id),
    });
  }
  for (const c of shortages) {
    const cap = capacityMap.get(c.id)!;
    const lbl = c.levelCode || c.title;
    inboxItems.push({
      key: `cap:${c.id}`,
      text: `${lbl} — ${tr.ws.demandShortage(cap.waiting, cap.openSeats)}`,
      tone: 'warning',
      icon: <GraduationCap size={18} />,
      actionLabel: canManageClass ? tr.ws.openNewLevelClass(lbl) : undefined,
      onClick: () => (canManageClass ? setNewClassCourseId(c.id) : nav('/flow/deal?stage=placed')),
    });
  }

  return (
    <div className="page home-focus home-anim">
      {hero}
      <div className="xbar" style={{ flexWrap: 'wrap' }}>
        <div>
          <h1 style={{ fontSize: 22 }}>{tr.ws.overview}</h1>
          <p className="muted small">{tr.ws.overviewSub}</p>
        </div>
      </div>

      {/* Action-Inbox */}
      {(studentsQ.data?.truncated || todaySessQ.data?.truncated || unmarkedQ.data?.truncated) && (
        <Callout tone="warning">{tr.ws.listTruncatedNote}</Callout>
      )}
      {inboxItems.length > 0 && (
        <Card title={tr.ws.needsAttentionTitle} count={inboxItems.length}>
          <div className="fin-todo">
            {inboxItems.map((x) => (
              x.onAction ? (
                <div key={x.key} className={`fin-todo-item tone-${x.tone === 'danger' ? 'warning' : x.tone}`}>
                  <span className="fin-todo-icon">{x.icon}</span>
                  <button type="button" className="link-btn" style={{ flex: 1, textAlign: 'left', fontWeight: 560, color: 'inherit' }} onClick={x.onClick}>
                    {x.text}
                  </button>
                  <button type="button" className={`btn btn-sm ${x.actionPrimary ? 'btn-primary' : ''}`} disabled={x.actionBusy} onClick={x.onAction}>
                    {x.actionLabel}
                  </button>
                </div>
              ) : (
                <button key={x.key} type="button" className={`fin-todo-item tone-${x.tone === 'danger' ? 'warning' : x.tone}`} onClick={x.onClick}>
                  <span className="fin-todo-icon">{x.icon}</span>
                  <span>{x.text}</span>
                  <span className="btn btn-sm">{x.actionLabel || t.open}</span>
                </button>
              )
            ))}
          </div>
        </Card>
      )}

      <WaitingPayments onOpen={openStudent} />

      <MyTasks me={me} />

      {/* 3 Big Quick Actions */}
      <Card title={tr.ws.quickActionsTitle}>
        <div className="fin-quick">
          <button type="button" className="btn btn-lg btn-primary" onClick={() => nav('/flow/deal')}>
            <Users size={18} /> 1 {tr.ws.deals.navDeal}
          </button>
          {canManageClass && (
            <button type="button" className="btn btn-lg" onClick={() => setNewClassCourseId('')}>
              <Plus size={18} /> {tr.newClass}
            </button>
          )}
          <button type="button" className="btn btn-lg" onClick={() => nav('/sheet')}>
            <FileSpreadsheet size={18} /> {tr.ws.hubOpenSheet}
          </button>
        </div>
      </Card>

      <div className="tr-kpi-strip">
        <Stat label={tr.flowKpi.pendingEnroll} value={loading ? '…' : pendingTotal} tone={pendingTotal > 0 ? 'warning' : 'neutral'} icon={<Users size={18} />} onClick={() => nav('/flow/deal?stage=contract')} />
        <Stat label={tr.ws.unmarkedPast} value={loading ? '…' : unmarked.length} tone={unmarked.length > 0 ? 'danger' : 'neutral'} icon={<AlertCircle size={18} />} onClick={() => nav('/classes?unmarked=1')} />
        <Stat label={tr.flowKpi.inProgress} value={loading ? '…' : activeClassesTotal} tone="brand" icon={<GraduationCap size={18} />} onClick={() => nav('/classes')} />
      </div>

      <Card title={tr.ws.levelDistribution} count={levelBuckets.total}
        actions={<Link className="btn btn-ghost btn-sm" to="/flow/spa">{tr.ws.deals.navSpa} <ArrowRight size={14} /></Link>}>
        {loading ? <Skeleton lines={4} /> : (
          <ul className="bars">
            {levelBuckets.rows.map((b) => (
              <li key={b.id}>
                <button
                  type="button"
                  className="bar-row"
                  onClick={() => nav(`/flow/spa?courseId=${encodeURIComponent(b.id)}`)}>
                  <span className="bar-label" style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                    <span className="tr-dot" style={{ background: b.color }} aria-hidden />
                    {b.label}
                  </span>
                  <span className="bar-track">
                    <span className="bar-fill" style={{ width: `${(b.n / maxLevel) * 100}%`, background: b.color }} />
                  </span>
                  <span className="bar-n tnum">{b.n}</span>
                </button>
                {b.cap?.shortage && canManageClass && (
                  <div style={{ display: 'flex', justifyContent: 'flex-end', marginTop: 2 }}>
                    <button type="button" className="link-btn small text-warning" onClick={() => setNewClassCourseId(b.id)}>
                      {tr.ws.demandShortage(b.cap.waiting, b.cap.openSeats)} · {tr.ws.openNewLevelClass(b.label)}
                    </button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Card title={tr.ws.teacherLoad} count={teacherLoad.length} flush>
        {loading ? <Skeleton lines={4} /> : teacherLoad.length === 0 ? (
          <p className="muted small" style={{ padding: 16 }}>{a.noClasses}</p>
        ) : (
          <table className="table table-click">
            <thead>
              <tr>
                <th>{tr.ws.colTeacher}</th>
                <th className="num">{tr.ws.colClasses}</th>
                <th className="num">{tr.ws.colStudents}</th>
                <th className="num">{tr.ws.colUnmarked}</th>
                <th className="num">{tr.ws.colAvgAttendance}</th>
              </tr>
            </thead>
            <tbody>
              {teacherLoad.map((t) => {
                const avg = t.rateN > 0 ? t.rateSum / t.rateN : null;
                return (
                  <tr key={t.id || '__none__'} onClick={() => nav(t.id ? `/classes?teacherId=${encodeURIComponent(t.id)}` : '/classes')}>
                    <td>
                      <button
                        type="button"
                        className="link-btn person"
                        onClick={(e) => { e.stopPropagation(); nav(t.id ? `/classes?teacherId=${encodeURIComponent(t.id)}` : '/classes'); }}>
                        <Avatar name={t.name} size={26} />{t.name}
                      </button>
                    </td>
                    <td className="num tnum">{t.classes}</td>
                    <td className="num tnum">{t.students}</td>
                    <td className="num">{t.unmarked > 0 ? <Badge tone="warning">{t.unmarked}</Badge> : <span className="muted">0</span>}</td>
                    <td className="num">
                      {avg == null ? <span className="muted">—</span> : (
                        <Badge tone={avg < LOW_RATE ? 'danger' : 'success'}>{Math.round(avg * 100)}%</Badge>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </Card>

      {lowAttStudents.length > 0 && (
        <div className="folds">
          <Fold title={tr.ws.lowAttendanceStudents} hint={lowAttStudents.length}>
            <ul className="today-list today-list-plain">
              {lowAttStudents.slice(0, 15).map((s) => (
                <li key={s.accountId}>
                  <button type="button" className="today-row" onClick={() => openStudent(s.accountId, s.activeClassId || undefined)}>
                    <Avatar name={s.fullName} size={28} />
                    <span className="today-who">
                      <b className="today-name">{s.fullName}</b>
                      <span className="today-do">{[s.eligibleLevelCode, s.activeClassName, s.teacherName].filter(Boolean).join(' · ')}</span>
                    </span>
                    <Badge tone="danger">{Math.round((s.attendanceRate || 0) * 100)}%</Badge>
                    <ChevronRight size={16} className="muted" aria-hidden />
                  </button>
                </li>
              ))}
            </ul>
          </Fold>
        </div>
      )}

      {newClassCourseId !== null && (
        <ClassModal
          courseId={newClassCourseId || undefined}
          courses={courses}
          cls={null}
          onClose={() => setNewClassCourseId(null)}
        />
      )}
    </div>
  );
}

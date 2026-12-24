// Global URL-driven right-hand <Drawer> for training Class (?class=&session=) and Student (?student=) side cards,
// plus Focus Queue stepping (‹ Prev / Next ›) for fast Exam Grading and Pending Approvals.
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { useTrainingT } from '../trainingText';
import type { Me } from '../lib';
import { Drawer } from './ui';
import { useAppAccess } from './AppPanel';
import { TrainingConfirmModal } from './TrainingConfirm';
import { TrainingClassDrawer } from '../screens/TrainingClassWorkspace';
import { TrainingStudentDrawer } from '../screens/TrainingStudentDrawer';
import { trainingPerms, type AttendanceDraft } from '../screens/trainingHelpers';

export interface TrainingFocusQueue {
  studentIds: string[];
  classId?: string;
  label?: string;
}

interface TrainingFocusCtxValue {
  queue: TrainingFocusQueue | null;
  setQueue: (q: TrainingFocusQueue | null) => void;
}

const TrainingFocusCtx = createContext<TrainingFocusCtxValue>({ queue: null, setQueue: () => {} });

export function TrainingFocusProvider({ children }: { children: ReactNode }) {
  const [queue, setQueue] = useState<TrainingFocusQueue | null>(null);
  return (
    <TrainingFocusCtx.Provider value={{ queue, setQueue }}>
      {children}
    </TrainingFocusCtx.Provider>
  );
}

export function useOpenTraining() {
  const [params, setParams] = useSearchParams();
  const { setQueue } = useContext(TrainingFocusCtx);
  const updateParams = (mutate: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(params);
    mutate(next);
    setParams(next);
  };
  return {
    openClass: (classId: string, sessionId?: string) => {
      setQueue(null);
      updateParams((p) => {
        p.set('class', classId);
        if (sessionId) p.set('session', sessionId);
        else p.delete('session');
        p.delete('student');
      });
    },
    openStudent: (studentId: string, fromClassId?: string) => {
      updateParams((p) => {
        if (fromClassId) p.set('class', fromClassId);
        else p.delete('class');
        p.delete('session');
        p.set('student', studentId);
      });
    },
    startStudentFocus: (studentIds: string[], opts?: { classId?: string; label?: string }) => {
      if (studentIds.length === 0) return;
      setQueue({ studentIds, classId: opts?.classId, label: opts?.label });
      updateParams((p) => {
        if (opts?.classId) p.set('class', opts.classId);
        else p.delete('class');
        p.delete('session');
        p.set('student', studentIds[0]);
      });
    },
  };
}

export function TrainingDrawerHost({ me }: { me: Me }) {
  const tr = useTrainingT();
  const access = useAppAccess();
  const { queue, setQueue } = useContext(TrainingFocusCtx);
  const [params, setParams] = useSearchParams();
  const closePanelRef = useRef<(() => boolean) | null>(null);
  const [draftBySession, setDraftBySession] = useState<Record<string, AttendanceDraft>>({});
  const [pendingDiscard, setPendingDiscard] = useState<(() => void) | null>(null);

  const classId = params.get('class');
  const sessionId = params.get('session');
  const studentId = params.get('student');
  const prevClassIdRef = useRef<string | null>(classId);

  // Clear stale unsaved drafts and focus queues whenever URL params change externally (sidebar/back/Cmd+K).
  useEffect(() => {
    if (prevClassIdRef.current !== classId) {
      prevClassIdRef.current = classId;
      setDraftBySession({});
    }
  }, [classId]);

  useEffect(() => {
    if (!studentId || (queue && !queue.studentIds.includes(studentId))) {
      setQueue(null);
    }
  }, [studentId, queue, setQueue]);

  if (!access.data?.training || (!classId && !studentId)) return null;

  const { canManage, readOnly, canManageClass, canViewAll } = trainingPerms(me);
  const hasUnsaved = Object.keys(draftBySession).length > 0;

  const runWithDraftGuard = (action: () => void) => {
    if (!hasUnsaved) {
      action();
      return;
    }
    setPendingDiscard(() => action);
  };

  const updateParams = (mutate: (next: URLSearchParams) => void) => {
    const next = new URLSearchParams(params);
    mutate(next);
    setParams(next);
  };

  const openClass = (id: string, nextSessionId?: string) => {
    const go = () => {
      if (id !== classId) setDraftBySession({});
      setQueue(null);
      updateParams((p) => {
        p.set('class', id);
        if (nextSessionId) p.set('session', nextSessionId);
        else p.delete('session');
        p.delete('student');
      });
    };
    if (id !== classId) runWithDraftGuard(go);
    else go();
  };

  const openStudent = (id: string, fromClassId?: string) => {
    updateParams((p) => {
      if (fromClassId) p.set('class', fromClassId);
      else p.delete('class');
      p.delete('session');
      p.set('student', id);
    });
  };

  const backToClass = () => {
    setQueue(null);
    updateParams((p) => { p.delete('student'); });
  };

  const closeDrawer = () => {
    runWithDraftGuard(() => {
      setDraftBySession({});
      setQueue(null);
      updateParams((p) => { p.delete('class'); p.delete('session'); p.delete('student'); });
    });
  };

  const handleDrawerEscapeOrClose = () => {
    if (closePanelRef.current?.()) return;
    if (studentId && classId && !queue) {
      backToClass();
      return;
    }
    closeDrawer();
  };

  const openCrmDeal = (dealId: number) => {
    runWithDraftGuard(() => {
      setDraftBySession({});
      setQueue(null);
      updateParams((p) => {
        p.delete('class');
        p.delete('session');
        p.delete('student');
        p.set('r', `2:${dealId}`);
      });
    });
  };

  const focusIdx = queue && studentId ? queue.studentIds.indexOf(studentId) : -1;
  const focusBar = queue && focusIdx >= 0
    ? {
      index: focusIdx,
      total: queue.studentIds.length,
      label: queue.label || '',
      onPrev: focusIdx > 0 ? () => openStudent(queue.studentIds[focusIdx - 1], queue.classId) : undefined,
      onNext: focusIdx < queue.studentIds.length - 1 ? () => openStudent(queue.studentIds[focusIdx + 1], queue.classId) : undefined,
      onExit: () => setQueue(null),
    }
    : undefined;

  return (
    <>
      <Drawer onClose={handleDrawerEscapeOrClose} label={studentId ? tr.registrationCard : tr.tabs.classes}>
        {studentId ? (
          <TrainingStudentDrawer
            key={`${studentId}:${classId || ''}`}
            studentId={studentId}
            classId={classId}
            canManage={canManage}
            canManageClass={canManageClass}
            canViewAll={canViewAll}
            readOnly={readOnly}
            focus={focusBar}
            onBackToClass={classId ? backToClass : undefined}
            onOpenClass={openClass}
            onTransferredToClass={(targetClassId) => openStudent(studentId, targetClassId)}
            onOpenCrmDeal={openCrmDeal}
            onClose={closeDrawer}
            closePanelRef={closePanelRef}
          />
        ) : classId ? (
          <TrainingClassDrawer
            key={`${classId}:${sessionId || ''}`}
            classId={classId}
            initialSessionId={sessionId}
            canManage={canManage}
            canManageClass={canManageClass}
            readOnly={readOnly}
            draftBySession={draftBySession}
            setDraftBySession={setDraftBySession}
            onOpenStudent={(sid) => openStudent(sid, classId)}
            onClose={closeDrawer}
            closePanelRef={closePanelRef}
          />
        ) : null}
      </Drawer>
      <TrainingConfirmModal
        open={!!pendingDiscard}
        message={tr.unsavedAttendanceConfirm}
        danger
        onClose={() => setPendingDiscard(null)}
        onConfirm={() => {
          const fn = pendingDiscard;
          setPendingDiscard(null);
          fn?.();
        }}
      />
    </>
  );
}

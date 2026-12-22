// Class Workspace Modal:
//   - Tab 1 (Сурагчид): Roster, Direct Enroll, Same-Level Transfer, Bulk Chapter Pacing, Exam Grading, Per-student Chapter
//   - Tab 2 (Хичээл ба ирц): Chronological Sessions list — expand any session to mark attendance inline.
import { useRef, useState, type MutableRefObject, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { X } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { Badge, Callout, Modal, Segmented, Skeleton } from '../components/ui';
import { AppError } from '../components/AppPanel';
import { ClassPeople } from './TrainingClassRoster';
import { ClassSessionsAndAttendance } from './TrainingClassSessions';
import type { AdminTrainingClassDetail } from '../../shared/appapi';

export function InlinePanel({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const { t } = useT();
  return (
    <div className="tr-panel">
      <div className="tr-panel-head">
        <b style={{ fontSize: 'calc(13px * var(--fs))' }}>{title}</b>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClose} aria-label={t.close}><X size={14} /></button>
      </div>
      {children}
    </div>
  );
}

export function ClassWorkspaceModal({ classId, initialTitle, readOnly, onClose }: {
  classId: string; initialTitle?: string; readOnly: boolean; onClose: () => void;
}) {
  const a = useAppT();
  const tr = useTrainingT();
  const [tab, setTab] = useState<'people' | 'sessions'>('people');
  const closePanelRef: MutableRefObject<(() => boolean) | null> = useRef(null);
  const detailQ = useQuery({
    queryKey: ['training', 'class', classId],
    queryFn: () => api.get<AdminTrainingClassDetail>(`/api/app/training/classes/${classId}`),
  });
  const detail = detailQ.data;
  // Teachers change only their own classes; the API says so per class.
  const locked = readOnly || !detail?.canOperate;

  const handleRequestClose = () => {
    if (closePanelRef.current?.()) return;
    onClose();
  };

  return (
    <Modal title={detail?.name || initialTitle || tr.tabs.classes} onClose={handleRequestClose} size="lg">
      {detailQ.isLoading ? (
        <Skeleton lines={4} />
      ) : detailQ.error ? (
        <AppError error={detailQ.error} onRetry={() => detailQ.refetch()} />
      ) : detail ? (
        <div className="stack">
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center', fontSize: 'calc(12px * var(--fs))' }}>
            <Badge tone="brand">{detail.levelCode || detail.courseTitle}</Badge>
            <span className="xtag">{tr.pinnedCurriculum(detail.curriculumVersion, detail.steps.length)}</span>
            {detail.teacherName && <span className="muted">{a.teacher}: {detail.teacherName}</span>}
          </div>
          {!readOnly && !detail.canOperate && <Callout tone="info">{tr.notYourClass}</Callout>}
          <Segmented value={tab} onChange={setTab} options={[
            { value: 'people', label: a.tabPeople },
            { value: 'sessions', label: `${tr.tabSessions} (${detail.sessionCount})` },
          ]} />
          {tab === 'people'
            ? <ClassPeople detail={detail} readOnly={locked} closePanelRef={closePanelRef} />
            : <ClassSessionsAndAttendance detail={detail} readOnly={locked} closePanelRef={closePanelRef} />}
        </div>
      ) : null}
    </Modal>
  );
}

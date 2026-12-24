// Graded Placement Test Attempt Review Modal (opened from TrainingStudentDrawer).
import { useQuery } from '@tanstack/react-query';
import { Check, CheckCircle2, X, XCircle } from 'lucide-react';
import { api } from '../api';
import { useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, Modal, Skeleton } from '../components/ui';
import { AppError } from '../components/AppPanel';
import type { PlacementTestAttemptDetail } from '../../shared/appapi';

export function PlacementAttemptModal({ attemptId, onClose }: { attemptId: string; onClose: () => void }) {
  const tr = useTrainingT();
  const pt = tr.placementTest;
  const { lang } = useT();
  const q = useQuery({
    queryKey: ['training', 'placement-attempt', attemptId],
    queryFn: () => api.get<PlacementTestAttemptDetail>(`/api/app/training/placement-test/attempts/${attemptId}`),
  });

  const data = q.data;
  const placedLabel = data ? [data.placedLevelCode, data.placedCourseTitle].filter(Boolean).join(' · ') : '';

  return (
    <Modal title={pt.reviewTitle} size="lg" onClose={onClose}
      footer={<button type="button" className="btn" onClick={onClose}>{pt.closePreview}</button>}
    >
      {q.isLoading ? <Skeleton lines={4} /> : q.error ? <AppError error={q.error} onRetry={() => q.refetch()} /> : data ? (
        <div className="stack">
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <b>{data.studentName}</b>
            <Badge tone="brand">v{data.version}</Badge>
            <Badge tone="success">{data.score ?? 0} / {data.maxScore}</Badge>
            {placedLabel && <Badge tone="success">{placedLabel}</Badge>}
            {data.submittedAt && <span className="muted small">{shortDate(data.submittedAt, lang)}</span>}
          </div>
          {data.items.map((item, idx) => (
            <div key={item.questionId} style={{ padding: 12, border: '1px solid var(--border)', borderRadius: 8 }} className="stack-sm">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
                <b>{idx + 1}. {item.prompt}</b>
                <Badge tone={item.isCorrect ? 'success' : 'danger'}>
                  {item.isCorrect ? <CheckCircle2 size={12} aria-hidden="true" /> : <XCircle size={12} aria-hidden="true" />} {item.earnedPoints}/{item.points}
                </Badge>
              </div>
              {item.passage && <p style={{ margin: 0, padding: 8, background: 'var(--surface-2)', borderRadius: 6, whiteSpace: 'pre-wrap' }}>{item.passage}</p>}
              {item.imageUrl && <img src={item.imageUrl} alt={item.imageAlt || ''} style={{ maxHeight: 160, objectFit: 'contain' }} />}
              {item.audioUrl && <audio controls src={item.audioUrl} style={{ width: '100%' }} />}
              <ul style={{ listStyle: 'none', margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: 4 }}>
                {item.options.map((opt, oi) => {
                  const chosen = item.selectedOptionId === opt.id;
                  const right = item.correctOptionId === opt.id;
                  return (
                    <li
                      key={opt.id}
                      style={{
                        display: 'flex', alignItems: 'center', gap: 8, padding: '6px 8px', borderRadius: 6,
                        background: right ? 'var(--success-50, #ecfdf5)' : chosen ? 'var(--danger-50, #fef2f2)' : 'transparent',
                        border: '1px solid var(--border)',
                      }}
                    >
                      {right ? <Check size={14} aria-hidden="true" /> : chosen ? <X size={14} aria-hidden="true" /> : <span style={{ width: 14 }} aria-hidden="true" />}
                      {opt.imageUrl && (
                        <img
                          src={opt.imageUrl}
                          alt={opt.text ? '' : `${pt.optionPh} ${oi + 1}`}
                          style={{ maxHeight: opt.text ? 32 : 72, maxWidth: 160, objectFit: 'contain', borderRadius: 4 }}
                        />
                      )}
                      {opt.text && <span style={{ flex: 1 }}>{opt.text}</span>}
                      {!opt.text && <span style={{ flex: 1 }} />}
                      {right && <span className="sr-only">{pt.markCorrect}</span>}
                      {chosen && <span className="xtag">{pt.studentPicked}</span>}
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
      ) : null}
    </Modal>
  );
}

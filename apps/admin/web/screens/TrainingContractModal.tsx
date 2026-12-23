// Compact read-only preview & manager void modal for a training class contract.
// Only fetches /api/app/students/{id}/contract when contractStatus !== 'unsigned' (server returns 404 otherwise).
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, FileText, Trash2 } from 'lucide-react';
import { api, ApiError, qs } from '../api';
import { useTrainingError, useTrainingT } from '../trainingText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Badge, Callout, Modal, Skeleton, useToast } from '../components/ui';
import { TrainingConfirmModal } from '../components/TrainingConfirm';

interface ContractViewResponse {
  status: 'pending_guardian' | 'signed';
  guardianRequired: boolean;
  version: string;
  draft: boolean;
  title: string;
  documentUrl: string | null;
  signedDocumentUrl: string | null;
  signerName: string;
  signedAt: string;
  guardianSignature: { signerName: string; relation: string; signedAt: string } | null;
  classId?: string;
}

export function TrainingContractModal({
  studentId,
  studentName,
  classId,
  canVoid,
  onClose,
}: {
  studentId: string;
  studentName: string;
  classId: string;
  canVoid: boolean;
  onClose: () => void;
}) {
  const tr = useTrainingT();
  const { t, lang } = useT();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [confirmVoid, setConfirmVoid] = useState(false);

  const d = tr.ws.deals;
  const query = qs({ classId, scope: 'training' });

  const q = useQuery({
    queryKey: ['training', 'contract', studentId, classId],
    queryFn: () => api.get<ContractViewResponse>(`/api/app/students/${studentId}/contract?${query}`),
    retry: false,
  });

  const voidMut = useMutation({
    mutationFn: () => api.post(`/api/app/students/${studentId}/contract/void?${query}`, {}),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['training', 'contract', studentId, classId] });
      qc.invalidateQueries({ queryKey: ['training', 'student', studentId] });
      qc.invalidateQueries({ queryKey: ['training', 'students'] });
      qc.invalidateQueries({ queryKey: ['training', 'classes'] });
      qc.invalidateQueries({ queryKey: ['training', 'class', classId] });
      qc.invalidateQueries({ queryKey: ['training', 'roster', classId] });
      toast(d.contractVoided);
      onClose();
    },
    onError: (e) => toast(errText(e), 'error'),
  });

  const is404 = q.error instanceof ApiError && q.error.status === 404;
  const data = q.data;

  return (
    <>
      <Modal
        title={`${d.contractModalTitle} · ${studentName}`}
        size="sm"
        onClose={onClose}
        footer={
          <>
            {canVoid && data && (
              <button type="button" className="btn btn-danger-soft btn-sm" disabled={voidMut.isPending} onClick={() => setConfirmVoid(true)}>
                <Trash2 size={14} /> {d.voidContract}
              </button>
            )}
            <button type="button" className="btn btn-sm" onClick={onClose}>{t.close}</button>
          </>
        }
      >
        {q.isLoading ? (
          <Skeleton lines={4} />
        ) : is404 ? (
          <Callout tone="neutral">{d.contractNotFound}</Callout>
        ) : q.error ? (
          <Callout tone="danger">{errText(q.error)}</Callout>
        ) : data ? (
          <div className="stack">
            <div className="tr-badge-row" style={{ marginTop: 0 }}>
              <Badge tone={data.status === 'signed' ? 'success' : 'warning'}>
                {data.status === 'signed' ? tr.contractSigned : tr.contractPendingGuardian}
              </Badge>
              {data.draft && <Badge tone="neutral">{d.contractDraftTag}</Badge>}
              <span className="xtag">{data.version}</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <FileText size={16} className="muted" aria-hidden />
              <b>{data.title}</b>
            </div>
            <dl className="kv" style={{ margin: 0 }}>
              <div className="kv-row">
                <dt>{d.contractSigner}</dt>
                <dd>{data.signerName} · {shortDate(data.signedAt, lang)}</dd>
              </div>
              {data.guardianRequired && (
                <div className="kv-row">
                  <dt>{d.contractGuardian}</dt>
                  <dd>
                    {data.guardianSignature
                      ? `${data.guardianSignature.signerName} (${data.guardianSignature.relation}) · ${shortDate(data.guardianSignature.signedAt, lang)}`
                      : tr.contractPendingGuardian}
                  </dd>
                </div>
              )}
            </dl>
            {(data.signedDocumentUrl || data.documentUrl) && (
              <div>
                <a
                  className="btn btn-primary btn-sm"
                  href={data.signedDocumentUrl || data.documentUrl || '#'}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <Download size={14} /> {d.contractDownloadPdf}
                </a>
              </div>
            )}
          </div>
        ) : null}
      </Modal>
      <TrainingConfirmModal
        open={confirmVoid}
        message={d.voidContractConfirm(studentName)}
        danger
        busy={voidMut.isPending}
        onClose={() => setConfirmVoid(false)}
        onConfirm={() => {
          setConfirmVoid(false);
          voidMut.mutate();
        }}
      />
    </>
  );
}

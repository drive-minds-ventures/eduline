import { useEffect, useId, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { X } from 'lucide-react';
import type { FsIndexFilters, FsNode, FsStudentsResponse } from '@eduline/api';
import { api, qs } from '../api';
import { useFilesT } from '../filesText';
import { Modal, useToast } from './ui';

export function FileMetaModal({ node, onClose }: { node: FsNode; onClose: () => void }) {
  const ft = useFilesT();
  const toast = useToast();
  const qc = useQueryClient();
  const studentFieldId = useId();
  const schoolFieldId = useId();
  const stageFieldId = useId();

  const [studentQuery, setStudentQuery] = useState('');
  const [debouncedQ, setDebouncedQ] = useState('');
  const [studentId, setStudentId] = useState<string | null>(node.studentId ?? null);
  const [contactId, setContactId] = useState<number | null>(node.bitrixContactId ?? null);
  const [selectedName, setSelectedName] = useState('');
  const [schoolName, setSchoolName] = useState(node.schoolName || '');
  const [stageId, setStageId] = useState(node.stageId || '');

  useEffect(() => {
    const h = setTimeout(() => setDebouncedQ(studentQuery.trim()), 200);
    return () => clearTimeout(h);
  }, [studentQuery]);

  const studentsQ = useQuery({
    queryKey: ['files', 'students', debouncedQ],
    queryFn: () => api.get<FsStudentsResponse>(`/api/files/students?${qs({ q: debouncedQ })}`),
  });
  const filtersQ = useQuery({
    queryKey: ['files', 'index', 'filters'],
    queryFn: () => api.get<FsIndexFilters>('/api/files/index/filters'),
    staleTime: 60_000,
  });

  const allStages = (filtersQ.data?.pipelines || []).flatMap((p) =>
    p.stages.map((s) => ({ id: s.id, label: `${p.name} · ${s.name}` })),
  );

  const studentChanged = (studentId ?? null) !== (node.studentId ?? null) || (contactId ?? null) !== (node.bitrixContactId ?? null);
  const schoolChanged = schoolName.trim() !== (node.schoolName || '');
  const stageChanged = stageId.trim() !== (node.stageId || '');
  const hasChanges = studentChanged || schoolChanged || stageChanged;

  const saveM = useMutation({
    mutationFn: () => {
      const payload: Record<string, string | number | null> = {};
      if (studentChanged) {
        payload.studentId = studentId || null;
        payload.bitrixContactId = studentId ? null : (contactId || null);
      }
      if (schoolChanged) {
        payload.schoolName = schoolName.trim() || null;
      }
      if (stageChanged) {
        payload.stageId = stageId.trim() || null;
      }
      return api.patch<FsNode>(`/api/files/nodes/${encodeURIComponent(node.id)}`, payload);
    },
    onSuccess: () => {
      toast(ft.saved);
      void qc.invalidateQueries({ queryKey: ['files'] });
      onClose();
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });

  const matchedLabel = (studentsQ.data?.items || []).find(
    (s) => (studentId && s.studentId === studentId) || (!studentId && contactId && s.bitrixContactId === contactId),
  )?.name;
  const selectedStudentLabel = (() => {
    if (!studentId && !contactId) return '';
    if (selectedName) return selectedName;
    if (matchedLabel) return matchedLabel;
    if (studentId) return studentId;
    return `#${contactId}`;
  })();

  return (
    <Modal
      size="md"
      title={ft.tagsTitle(node.name)}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>{ft.cancel}</button>
          <button type="button" className="btn btn-primary" disabled={!hasChanges || saveM.isPending} onClick={() => saveM.mutate()}>
            {ft.save}
          </button>
        </>
      }
    >
      <div className="fs-meta-form">
        <div className="form-row">
          <label className="form-label" htmlFor={studentFieldId}>{ft.student}</label>
          {selectedStudentLabel && (
            <div className="fs-meta-selected">
              <span>{selectedStudentLabel}</span>
              <button
                type="button"
                className="icon-btn"
                aria-label={ft.clear}
                onClick={() => { setStudentId(null); setContactId(null); setSelectedName(''); }}
              >
                <X size={14} />
              </button>
            </div>
          )}
          <input
            id={studentFieldId}
            value={studentQuery}
            onChange={(e) => setStudentQuery(e.target.value)}
            placeholder={ft.searchStudentPh}
          />
          <select
            value=""
            aria-label={ft.student}
            onChange={(e) => {
              const v = e.target.value;
              if (!v) return;
              const [kind, id] = v.split(':');
              const hit = (studentsQ.data?.items || []).find((s) =>
                kind === 's' ? s.studentId === id : String(s.bitrixContactId) === id,
              );
              setSelectedName(hit?.name || '');
              if (kind === 's') { setStudentId(id); setContactId(null); }
              else { setStudentId(null); setContactId(Number(id)); }
            }}
          >
            <option value="">{ft.searchStudentPh}</option>
            {(studentsQ.data?.items || []).map((s) => {
              const val = s.studentId ? `s:${s.studentId}` : `c:${s.bitrixContactId}`;
              return <option key={val} value={val}>{s.name}{s.phone ? ` · ${s.phone}` : ''}</option>;
            })}
          </select>
        </div>

        <div className="form-row">
          <label className="form-label" htmlFor={schoolFieldId}>{ft.school}</label>
          <div className="fs-meta-row">
            <input
              id={schoolFieldId}
              list="fs-school-list"
              value={schoolName}
              onChange={(e) => setSchoolName(e.target.value)}
              placeholder={ft.customSchoolPh}
            />
            {schoolName && (
              <button type="button" className="icon-btn" aria-label={ft.clear} onClick={() => setSchoolName('')}>
                <X size={15} />
              </button>
            )}
          </div>
          <datalist id="fs-school-list">
            {(filtersQ.data?.schools || []).map((s) => <option key={s.key} value={s.name} />)}
          </datalist>
        </div>

        <div className="form-row">
          <label className="form-label" htmlFor={stageFieldId}>{ft.stage}</label>
          <div className="fs-meta-row">
            <select id={stageFieldId} value={stageId} onChange={(e) => setStageId(e.target.value)}>
              <option value="">—</option>
              {allStages.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
            </select>
            {stageId && (
              <button type="button" className="icon-btn" aria-label={ft.clear} onClick={() => setStageId('')}>
                <X size={15} />
              </button>
            )}
          </div>
        </div>
      </div>
    </Modal>
  );
}

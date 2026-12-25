// Setup → Teachers: who can be given a class, and the staff account they sign in with. Admins and training managers.
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Pencil, Plus, Users } from 'lucide-react';
import type { TeacherSetup } from '@eduline/api';
import { api, ApiError } from '../api';
import { useClassPay } from '../classPayText';
import { useTrainingError } from '../trainingText';
import { Badge, EmptyState, Modal, Skeleton, useToast } from '../components/ui';
import { AppError } from '../components/AppPanel';

interface Staff { accountId: string; name: string; inTeam: boolean }

export function TeachersTab({ readOnly }: { readOnly: boolean }) {
  const w = useClassPay();
  const q = useQuery({ queryKey: ['training', 'teachers', 'setup'], queryFn: () => api.get<{ teachers: TeacherSetup[]; staff: Staff[] }>('/api/app/training/teachers/setup') });
  const [edit, setEdit] = useState<TeacherSetup | 'new' | null>(null);
  if (q.isLoading) return <Skeleton lines={4} />;
  if (q.error) return <AppError error={q.error} onRetry={() => q.refetch()} />;
  const { teachers, staff } = q.data!;
  return (
    <div className="stack">
      <div className="xbar"><p className="xbar-text">{w.teachersHint}</p>
        {!readOnly && <button className="btn btn-primary" onClick={() => setEdit('new')}><Plus size={16} />{w.addTeacher}</button>}</div>
      {teachers.length === 0 ? <EmptyState icon={<Users size={22} />} title={w.noTeachers} /> : (
        <ul className="pay-list">
          {teachers.map((x) => (
            <li key={x.id} className="pay-row">
              <div className="pay-who"><span><b>{x.fullName}</b> {x.status !== 'active' && <Badge>{w.inactive}</Badge>}{!x.accountId ? <Badge tone="warning">{w.accountMissing}</Badge> : !x.accountOk && <Badge tone="warning">{w.accountOff}</Badge>}</span>
                <span className="muted small">{[x.accountName !== x.fullName && x.accountName, w.classes(x.classes)].filter(Boolean).join(' · ')}</span></div>
              {!readOnly && <button className="btn btn-sm" onClick={() => setEdit(x)} aria-label={`${w.edit}: ${x.fullName}`}><Pencil size={14} />{w.edit}</button>}
            </li>
          ))}
        </ul>
      )}
      {edit && <TeacherModal teacher={edit === 'new' ? null : edit} staff={staff} onClose={() => setEdit(null)} />}
    </div>
  );
}

function TeacherModal({ teacher, staff, onClose }: { teacher: TeacherSetup | null; staff: Staff[]; onClose: () => void }) {
  const w = useClassPay();
  const toast = useToast();
  const errText = useTrainingError();
  const qc = useQueryClient();
  const [name, setName] = useState(teacher?.fullName || '');
  const [account, setAccount] = useState(teacher?.accountId || '');
  const [stopping, setStopping] = useState(false);
  const save = useMutation({
    mutationFn: (body: Record<string, unknown>) => (teacher ? api.patch(`/api/app/training/teachers/${teacher.id}`, body) : api.post('/api/app/training/teachers', body)),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['training'] }); toast(w.saved); onClose(); },
    onError: (e) => toast((e instanceof ApiError && w.errors[e.code]) || errText(e), 'error'),
  });
  if (stopping && teacher) {
    return (
      <Modal size="sm" title={w.turnOffTitle(teacher.fullName)} onClose={() => setStopping(false)} footer={<><button className="btn" onClick={() => setStopping(false)}>{w.cancel}</button>
        <button className="btn btn-danger" disabled={save.isPending} onClick={() => save.mutate({ status: 'inactive' })}>{w.turnOff}</button></>}><p>{w.turnOffText(teacher.classes)}</p></Modal>
    );
  }
  const option = (s: Staff) => <option key={s.accountId} value={s.accountId}>{s.name}</option>;
  return (
    <Modal size="sm" title={teacher ? w.editTeacher : w.addTeacher} onClose={onClose} footer={(
      <>
        {teacher && <button className="btn btn-ghost" disabled={save.isPending} onClick={() => (teacher.status === 'active' ? setStopping(true) : save.mutate({ status: 'active' }))}>{teacher.status === 'active' ? w.turnOff : w.turnOn}</button>}
        <button className="btn" onClick={onClose}>{w.cancel}</button>
        <button className="btn btn-primary" disabled={!name.trim() || save.isPending} onClick={() => save.mutate({ fullName: name.trim(), accountId: account })}>{w.save}</button>
      </>
    )}>
      <div className="stack">
        <label className="form-row"><span className="form-label">{w.account}</span>
          <select value={account} onChange={(e) => { setAccount(e.target.value); const s = staff.find((x) => x.accountId === e.target.value); if (s && !name.trim()) setName(s.name); }}>
            <option value="">{w.noAccount}</option>
            {teacher?.accountId && <option value={teacher.accountId}>{teacher.accountName || teacher.fullName}</option>}
            <optgroup label={w.teamStaff}>{staff.filter((s) => s.inTeam).map(option)}</optgroup>
            <optgroup label={w.otherStaff}>{staff.filter((s) => !s.inTeam).map(option)}</optgroup>
          </select>
          {staff.some((s) => s.accountId === account && !s.inTeam) && <span className="muted small">{w.notInTeam}</span>}</label>
        <label className="form-row"><span className="form-label">{w.teacherName}</span><input value={name} onChange={(e) => setName(e.target.value)} /></label>
      </div>
    </Modal>
  );
}

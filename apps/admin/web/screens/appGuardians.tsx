// A student's guardians in the app-accounts list: who they are, whether they joined, and an edit form for staff.
// Saving goes to PATCH /admin/v1/guardians/{id}; the API then writes the student's deal company in Bitrix24 (the
// contracts print it as the parent), when changes to Bitrix24 are on.

import type { AdminGuardianLink, GuardianLink } from '@eduline/api';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Pencil, UserRound } from 'lucide-react';
import { useState } from 'react';

import { api } from '../api';
import { useAppT } from '../appText';
import { useToast } from '../components/ui';

type Relation = GuardianLink['relation'];

export function StudentGuardians({ studentId }: { studentId: string }) {
  const t = useAppT().x.guardians;
  const list = useQuery({
    queryKey: ['app', 'guardians', studentId],
    queryFn: () => api.get<{ items: GuardianLink[] }>(`/api/app/students/${studentId}/guardians`),
    retry: false,
  });
  const items = (list.data?.items || []).filter((g) => g.status !== 'revoked');
  return (
    <div className="xguardians">
      <div className="form-label">{t.title}</div>
      {list.isLoading && <p className="muted small">…</p>}
      {list.error && <p className="muted small">{t.loadFail}</p>}
      {list.data && items.length === 0 && <p className="muted small">{t.none}</p>}
      {items.map((g) => <GuardianItem key={g.id} g={g} studentId={studentId} />)}
    </div>
  );
}

function GuardianItem({ g, studentId }: { g: GuardianLink; studentId: string }) {
  const a = useAppT();
  const t = a.x.guardians;
  const toast = useToast();
  const qc = useQueryClient();
  const [edit, setEdit] = useState(false);
  const fromLink = () => ({ fullName: g.fullName, relation: g.relation, phone: g.phone, email: g.email ?? '' });
  const [f, setF] = useState(fromLink);
  // Each edit starts from the guardian as saved (the server tidies phones and e-mails), not from a cancelled draft.
  const open = () => {
    setF(fromLink());
    setEdit(true);
  };
  const save = useMutation({
    mutationFn: () => api.patch<AdminGuardianLink>(`/api/app/guardians/${g.id}`, f),
    onSuccess: (r) => {
      toast(r.bitrix === 'queued' ? t.savedBitrix : t.saved);
      qc.invalidateQueries({ queryKey: ['app', 'guardians', studentId] });
      setEdit(false);
    },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  const status = g.status === 'active' ? t.active : t.invited;
  if (!edit) {
    return (
      <div className="xguardian">
        <UserRound size={16} />
        <span className="xguardian-text">
          <b>{g.fullName}</b> <span className="muted">· {t.relations[g.relation]}</span>
          <span className="muted small">{[g.phone, g.email].filter(Boolean).join(' · ')}</span>
        </span>
        <span className={`xtag ${g.status === 'active' ? 'xtag-ok' : 'xtag-warn'}`}>{status}</span>
        <button type="button" className="btn btn-sm btn-ghost" onClick={open}><Pencil size={14} /> {a.edit}</button>
      </div>
    );
  }
  return (
    <form className="xguardian-form" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
      <label className="form-row"><span className="form-label">{t.name}</span>
        <input value={f.fullName} maxLength={80} required onChange={(e) => setF({ ...f, fullName: e.target.value })} /></label>
      <label className="form-row"><span className="form-label">{t.relation}</span>
        <select value={f.relation} onChange={(e) => setF({ ...f, relation: e.target.value as Relation })}>
          {(['mother', 'father', 'other'] as Relation[]).map((r) => <option key={r} value={r}>{t.relations[r]}</option>)}
        </select></label>
      <label className="form-row"><span className="form-label">{t.phone}</span>
        <input value={f.phone} inputMode="tel" required onChange={(e) => setF({ ...f, phone: e.target.value })} /></label>
      <label className="form-row"><span className="form-label">{t.email}</span>
        <input value={f.email} type="email" onChange={(e) => setF({ ...f, email: e.target.value })} /></label>
      <p className="muted small">{t.bitrixHint}</p>
      <div className="xguardian-act">
        <button type="button" className="btn btn-sm" onClick={() => setEdit(false)}>{a.cancel}</button>
        <button type="submit" className="btn btn-sm btn-primary" disabled={save.isPending}>{a.save}</button>
      </div>
    </form>
  );
}

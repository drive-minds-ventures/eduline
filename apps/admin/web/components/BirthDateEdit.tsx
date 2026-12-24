// A student's birth date in their app account, and its correction. The app doesn't let someone under 18 change it to 18
// or older (their parent co-signs the contract), so a wrong one is corrected here.
import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Check, Pencil, X } from 'lucide-react';
import type { AppStudent } from '../../shared/appapi';
import { api } from '../api';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { useToast } from './ui';

export function BirthDateEdit({ s }: { s: AppStudent }) {
  const a = useAppT();
  const { t } = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const [value, setValue] = useState<string>();
  const save = useMutation({
    mutationFn: (birthDate: string) => api.patch<AppStudent>(`/api/app/students/${s.id}`, { birthDate }),
    onSuccess: () => { setValue(undefined); toast(a.birthDate.saved); qc.invalidateQueries({ queryKey: ['app', 'students'] }); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (value === undefined) {
    return <button type="button" className="xcopy" title={a.birthDate.edit} onClick={() => setValue(s.birthDate || '')}>{s.birthDate || '-'} <Pencil size={12} /></button>;
  }
  return (
    <span className="row-actions">
      <input type="date" style={{ width: 170 }} value={value} aria-label={a.birthDate.label} onChange={(e) => setValue(e.target.value)} />
      <button type="button" className="btn btn-sm btn-primary" disabled={!value || save.isPending} onClick={() => save.mutate(value)}><Check size={13} /> {t.save}</button>
      <button type="button" className="btn btn-sm" disabled={save.isPending} onClick={() => setValue(undefined)}><X size={13} /> {t.cancel}</button>
      <span className="muted small">{a.birthDate.hint}</span>
    </span>
  );
}

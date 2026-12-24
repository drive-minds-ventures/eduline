// "Is this the same person?": someone signed up in the app with a phone number (or an unproven e-mail) that a student in
// the CRM already has. Until staff answer, the app shows them nothing of that student. Shown on the student's card
// (AppPanel) and in the list of app users (MobileApp).
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { UserCheck, UserPlus } from 'lucide-react';
import type { ReactNode } from 'react';
import type { AppStudent } from '../../shared/appapi';
import { api, ApiError } from '../api';
import { useAppT } from '../appText';
import { Callout, useToast } from './ui';

export function MatchQuestion({ studentId, children, action }: { studentId: string; children?: ReactNode; action?: ReactNode }) {
  const a = useAppT();
  const toast = useToast();
  const qc = useQueryClient();
  const answer = useMutation({
    mutationFn: (match: 'same' | 'new') => api.post<AppStudent>(`/api/app/students/${studentId}/relink`, { match }),
    onSuccess: (_, match) => { toast(match === 'same' ? a.match.saidSame : a.match.saidNew); qc.invalidateQueries({ queryKey: ['app'] }); },
    onError: (e) => { toast((e instanceof ApiError && a.match.errors[e.code]) || (e as Error).message, 'error'); qc.invalidateQueries({ queryKey: ['app'] }); },
  });
  return (
    <Callout tone="warning" title={a.match.title}>
      <p>{a.match.body}</p>
      {children}
      <div className="row-actions" style={{ marginTop: 10 }}>
        <button type="button" className="btn btn-sm btn-primary" disabled={answer.isPending} onClick={() => answer.mutate('same')}><UserCheck size={14} /> {a.match.same}</button>
        <button type="button" className="btn btn-sm" disabled={answer.isPending} onClick={() => answer.mutate('new')}><UserPlus size={14} /> {a.match.other}</button>
        {action}
      </div>
    </Callout>
  );
}

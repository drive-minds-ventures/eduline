// A refused visa or a school's no: the student was only told that their consultant would like to talk with them. The
// consultant calls or writes, then says so here, and the app shows the student the real answer (crm/result_talks.go).
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { MessageCircle } from 'lucide-react';
import { api } from '../api';
import { useMessageText } from '../messageText';
import { Callout, useToast } from './ui';

export function ResultTalk({ r }: { r: { entityTypeId: number; id: number; canEdit: boolean; resultWaits?: boolean } }) {
  const w = useMessageText().talk;
  const toast = useToast();
  const qc = useQueryClient();
  const talked = useMutation({
    mutationFn: () => api.post(`/api/record/${r.entityTypeId}/${r.id}/talked`),
    onSuccess: () => { toast(w.saved); qc.invalidateQueries(); },
    onError: (e) => toast((e as Error).message, 'error'),
  });
  if (!r.resultWaits) return null;
  return (
    <Callout tone="warning" icon={<MessageCircle size={18} />} title={w.title}
      action={r.canEdit && <button type="button" className="btn btn-primary btn-sm" disabled={talked.isPending} onClick={() => { if (window.confirm(w.confirm)) talked.mutate(); }}>{w.button}</button>}>
      {w.body}
    </Callout>
  );
}

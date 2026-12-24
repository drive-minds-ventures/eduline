import { useQuery } from '@tanstack/react-query';
import { CircleCheck, Clock } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Callout } from './ui';

/** The stage at which each pipeline's contract is read and signed (backend: bitrix.ContractStage). */
const CONTRACT_STAGES = ['C5:PREPARATION', 'C7:PREPAYMENT_INVOICE', 'C9:EXECUTING'];

/** At its contract stage, a deal says that the student signed in the app and what is next. Nothing before they sign. */
export function SignedInApp({ r }: { r: { entityTypeId: number; id: number; stageId: string } }) {
  const a = useAppT().signed;
  const { lang } = useT();
  const here = r.entityTypeId === 2 && CONTRACT_STAGES.includes(r.stageId);
  // The same query as the flow card's extras (StudentFlow.tsx); a signature's alert refreshes it (useTodoAlerts.ts).
  const q = useQuery({ queryKey: ['extras', 2, r.id], enabled: here,
    queryFn: () => api.get<{ appContract?: { status: 'signed' | 'pending_guardian'; at: string } }>(`/api/flow/extras/2/${r.id}`) });
  const c = here ? q.data?.appContract : undefined;
  if (!c) return null;
  const parent = c.status === 'pending_guardian';
  return (
    <Callout tone={parent ? 'warning' : 'success'} icon={parent ? <Clock size={18} /> : <CircleCheck size={18} />}
      title={`${parent ? a.student : a.done} · ${shortDate(c.at, lang)}`}>
      {parent ? a.parentNext : r.stageId === 'C9:EXECUTING' ? a.confirmNext : a.next}
    </Callout>
  );
}

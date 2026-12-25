import { useQuery } from '@tanstack/react-query';
import { CircleCheck, Clock, FileText, TriangleAlert } from 'lucide-react';
import { api } from '../api';
import { useAppT } from '../appText';
import { useT } from '../i18n';
import { shortDate } from '../lib';
import { Callout, useToast } from './ui';

/** The stage at which each pipeline's contract is read and signed (backend: bitrix.ContractStage). */
const CONTRACT_STAGES = ['C5:PREPARATION', 'C7:PREPAYMENT_INVOICE', 'C9:EXECUTING'];

/** The deal's contract as signed in the app (backend: crm appContract). contractName only when the student typed another name. */
export interface AppContract { status: 'signed' | 'pending_guardian'; at: string; studentId: string; signerName: string; contractName?: string }

/** Says that the student signed the deal's contract in the app, with a button that opens the signed PDF: at the contract
 *  stage with what is next, at any other stage in one line. Nothing before they sign. */
export function SignedInApp({ r }: { r: { entityTypeId: number; id: number; stageId: string } }) {
  const a = useAppT().signed;
  const { lang } = useT();
  const toast = useToast();
  // The same query as the flow card's extras (StudentFlow.tsx); a signature's alert refreshes it (useTodoAlerts.ts).
  const q = useQuery({ queryKey: ['extras', 2, r.id], enabled: r.entityTypeId === 2,
    queryFn: () => api.get<{ appContract?: AppContract }>(`/api/flow/extras/2/${r.id}`) });
  const c = r.entityTypeId === 2 ? q.data?.appContract : undefined;
  if (!c) return null;

  // The tab is opened first (a pop-up blocker allows it only straight from the click), then pointed at the file.
  const open = async () => {
    const w = window.open('', '_blank');
    try {
      const { signedDocumentUrl: url } = await api.get<{ signedDocumentUrl: string | null }>(`/api/app/students/${c.studentId}/contract?scope=deal&dealId=${r.id}`);
      if (!url) throw new Error(a.building);
      if (w) { w.opener = null; w.location.href = url; } else window.location.assign(url);
    } catch (e) {
      w?.close();
      toast((e as Error).message, 'error');
    }
  };
  const parent = c.status === 'pending_guardian';
  const title = `${parent ? a.student : a.done} · ${shortDate(c.at, lang)}`;
  const button = <button className="btn btn-sm" onClick={() => void open()}><FileText size={14} /> {a.openPdf}</button>;
  const otherName = c.contractName && <p className="signed-name"><TriangleAlert size={14} aria-hidden /> {a.otherName(c.signerName, c.contractName)}</p>;
  if (!parent && !CONTRACT_STAGES.includes(r.stageId)) {
    return (
      <div className="signed-line">
        <CircleCheck size={16} className="text-success" aria-hidden /><span>{title}</span>{button}
        {otherName}
      </div>
    );
  }
  return (
    <Callout tone={parent || otherName ? 'warning' : 'success'} icon={parent ? <Clock size={18} /> : <CircleCheck size={18} />} title={title} action={button}>
      {parent ? a.parentNext : r.stageId === 'C9:EXECUTING' ? a.confirmNext : a.next}
      {otherName}
    </Callout>
  );
}

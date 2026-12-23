import type { AdvisorReview, ContractInfo as Info } from '@eduline/api';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, CircleDashed } from 'lucide-react';
import { useState } from 'react';
import { CONTRACT_FIELDS } from '../../shared/portal';
import { api } from '../api';
import { useT } from '../i18n';
import { AdvisorForms, useAdvisorForms } from './AdvisorForms';
import { useAppLink } from './AppPanel';
import { Callout, Modal, useToast } from './ui';

const words = {
  mn: { title: 'Гэрээнд хэрэгтэй мэдээлэл', left: (n: number) => `${n} дутуу`, done: 'Гэрээний мэдээлэл бүрэн', save: 'Мэдээлэл хадгалах', saved: 'Хадгаллаа',
    ask: 'Сурагчаас асуух', again: 'Сурагчид дахин сануулах', asked: 'Сурагчид хүсэлт илгээлээ', review: 'Сурагчийн хариуг шалгах', sent: 'Сурагч бөглөж илгээсэн. Баталсны дараа гэрээнд орно.',
    locked: 'Танд харах эрхгүй. Сурагчаас асууна уу.' },
  en: { title: 'Details the contract needs', left: (n: number) => `${n} missing`, done: 'Contract details complete', save: 'Save details', saved: 'Saved',
    ask: 'Ask the student', again: 'Remind the student', asked: 'Request sent to the student', review: 'Review the student’s answers', sent: 'The student has sent their answers. They go into the contract once you approve them.',
    locked: 'You can’t see this one. Ask the student.' },
  ko: { title: '계약에 필요한 정보', left: (n: number) => `${n}개 누락`, done: '계약 정보 완료', save: '정보 저장', saved: '저장했습니다',
    ask: '학생에게 요청', again: '학생에게 다시 알림', asked: '학생에게 요청을 보냈습니다', review: '학생 답변 검토', sent: '학생이 답변을 보냈습니다. 승인하면 계약에 반영됩니다.',
    locked: '열람 권한이 없습니다. 학생에게 요청하세요.' },
};

/** The student's and parents' details the contract needs, while the contract is the deal's next stage. The API refuses
 *  the move without them (crm/contract_info.go); `left` is null until they are read. */
export function useContractInfo(et: number, id: number, nextStage?: string) {
  const on = et === 2 && !!nextStage && nextStage in CONTRACT_FIELDS;
  const q = useQuery({ queryKey: ['contract-info', id], enabled: on, queryFn: () => api.get<Info>(`/api/record/2/${id}/contract-info`) });
  return { on, info: q.data, error: q.error, left: !on ? 0 : q.data ? q.data.fields.filter((f) => !f.filled).length : null };
}

export function ContractInfo({ id, state }: { id: number; state: ReturnType<typeof useContractInfo> }) {
  const { lang } = useT();
  const t = words[lang];
  const toast = useToast();
  const qc = useQueryClient();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [review, setReview] = useState(false);
  const link = useAppLink(2, id, state.on).data;
  const studentId = link?.canWrite ? link.student?.id : undefined;
  const forms = useAdvisorForms(2, id, studentId ?? '', !!studentId && !!state.left);
  const form = forms.data?.find((f) => f.key === state.info?.formKey);
  const save = useMutation({
    mutationFn: () => api.put<Info>(`/api/record/2/${id}/contract-info`, { answers: draft }),
    onSuccess: (d) => { qc.setQueryData(['contract-info', id], d); setDraft({}); toast(t.saved, 'ok'); void qc.invalidateQueries({ queryKey: ['record'] }); },
    onError: (e: Error) => toast(e.message, 'error'),
  });
  const ask = useMutation({
    mutationFn: (b: AdvisorReview) => api.post(`/api/record/2/${id}/advisor-forms`, b),
    onSuccess: () => toast(t.asked, 'ok'),
    onError: (e: Error) => toast(e.message, 'error'),
    onSettled: () => forms.refetch(),
  });
  if (!state.on) return null;
  if (state.error) return <Callout tone="warning">{state.error.message}</Callout>;
  if (!state.info) return null;
  if (!state.left) return <p className="muted small"><Check size={14} /> {t.done}</p>;
  const typed = Object.values(draft).some((v) => v.trim());
  return (
    <div className="stack-sm">
      <b>{t.title} · {t.left(state.left)}</b>
      {form?.status === 'submitted' && <Callout tone="success">{t.sent}</Callout>}
      <div className="req-list">
        {state.info.fields.filter((f) => !f.filled).map((f) => (
          <label key={f.key} className={`req-row ${draft[f.key]?.trim() ? 'req-ok' : ''}`}>
            <span className="req-icon">{draft[f.key]?.trim() ? <Check size={14} /> : <CircleDashed size={14} />}</span>
            <span className="req-label">{f.label}</span>
            <span className="req-input">{f.locked ? <span className="muted small">{t.locked}</span>
              : <input className="input" autoComplete="off" maxLength={255} value={draft[f.key] ?? ''} onChange={(e) => setDraft({ ...draft, [f.key]: e.target.value })} />}</span>
          </label>
        ))}
      </div>
      <div className="nextstep-actions">
        <button type="button" className="btn" disabled={!typed || save.isPending} onClick={() => save.mutate()}>{t.save}</button>
        {form && studentId && (form.status === 'submitted' ? <button type="button" className="btn btn-primary" onClick={() => setReview(true)}>{t.review}</button>
          : form.status !== 'approved' && <button type="button" className="btn" disabled={ask.isPending || forms.isFetching}
            onClick={() => ask.mutate({ key: form.key, revision: form.revision, studentId, action: form.status === 'new' ? 'request' : 'resend' })}>
            {form.status === 'new' ? t.ask : t.again}</button>)}
      </div>
      {review && studentId && <Modal title={t.title} onClose={() => setReview(false)} size="xl">
        <AdvisorForms expanded admissions first={form?.key} et={2} id={id} studentId={studentId} />
      </Modal>}
    </div>
  );
}

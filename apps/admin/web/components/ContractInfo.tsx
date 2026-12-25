import type { AdvisorReview, ContractInfo as Info } from '@eduline/api';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, CircleDashed } from 'lucide-react';
import { Fragment, useState } from 'react';
import { CONTRACT_FIELDS } from '../../shared/portal';
import { api } from '../api';
import { useT } from '../i18n';
import { fieldDef, stageInfo, usePortal } from '../lib';
import { EditableField, type Rec } from './RecordView';
import { AdvisorForms, useAdvisorForms } from './AdvisorForms';
import { StudentSchoolChoices, useAppLink } from './AppPanel';
import { Callout, Modal, useToast } from './ui';

const words = {
  mn: { title: 'Гэрээнд хэрэгтэй мэдээлэл', left: (n: number) => `${n} дутуу`, done: 'Гэрээний мэдээлэл бүрэн', save: 'Мэдээлэл хадгалах', saved: 'Хадгаллаа',
    ask: 'Сурагчаас асуух', again: 'Сурагчид дахин сануулах', asked: 'Сурагчид хүсэлт илгээлээ', review: 'Сурагчийн хариуг шалгах', answers: 'Сурагчийн хариуг харах',
    locked: 'Танд харах эрхгүй. Сурагчаас асууна уу.', prints: 'Гэрээнд ингэж бичигдэнэ. Илгээхээс өмнө шалгаарай.', edit: 'Засах', cancel: 'Болих', onFile: 'Бүртгэлтэй',
    newNumber: 'Буруу бол зөв дугаарыг бичнэ үү', reason: 'Менежерийн шалтгаан', reasonPh: 'Яагаад гэрээ хийж болох вэ?', never: 'Эцэг эх нь Солонгост хууль бусаар оршин сууж байгаа эсвэл G-1 виз хүссэн сурагчийг Эдүлайн бүртгэдэггүй. Менежер ч зөвшөөрөх боломжгүй. Хариулт буруу бол эхлээд хариултыг засна уу.', askManager: 'Гэрээ хийхийн тулд менежер шалтгаан бичиж зөвшөөрнө.',
    stops: {
      choices_pending: 'Сурагчийн сонгосон сургуулийг эхлээд зөвшөөрөх эсвэл буцаана уу',
      form_unread: 'Сурагч мэдээллээ илгээсэн. Шалгаж баталсны дараа гэрээнд орно',
      form_correction: 'Сурагчаас засвар хүссэн. Хариуг хүлээх эсвэл доор өөрөө засаж хадгална уу',
      two_numbers: 'Анкет болон гэрээний дугаар зөрж байна. Паспорт, иргэний үнэмлэхтэй тулгаад зөвийг нь доор бичнэ үү',
      visa_risk: 'Визний эрсдэлтэй хариулт байна',
      never_register: 'Энэ сурагчийг бүртгэх боломжгүй',
    } },
  en: { title: 'Details the contract needs', left: (n: number) => `${n} missing`, done: 'Contract details complete', save: 'Save details', saved: 'Saved',
    ask: 'Ask the student', again: 'Remind the student', asked: 'Request sent to the student', review: 'Review the student’s answers', answers: 'See the student’s answers',
    locked: 'You can’t see this one. Ask the student.', prints: 'The contract will say this. Check it before you send it.', edit: 'Correct', cancel: 'Cancel', onFile: 'On file',
    newNumber: 'If it is wrong, type the right number', reason: 'Manager’s reason', reasonPh: 'Why can the contract go ahead?', never: 'Eduline doesn’t register a student whose parent stays in Korea illegally or asked for a G-1 visa. A manager can’t allow it either. If the answer is wrong, correct it first.', askManager: 'A manager has to allow this contract and write why.',
    stops: {
      choices_pending: 'First approve or decline the schools the student chose',
      form_unread: 'The student has sent their answers. They go into the contract once you approve them',
      form_correction: 'The student was asked for a correction. Wait for it, or correct it below yourself',
      two_numbers: 'The anket and the contract have different numbers. Compare with the passport or ID card and type the right one below',
      visa_risk: 'An answer is a visa risk',
      never_register: 'This student can’t be registered',
    } },
  ko: { title: '계약에 필요한 정보', left: (n: number) => `${n}개 누락`, done: '계약 정보 완료', save: '정보 저장', saved: '저장했습니다',
    ask: '학생에게 요청', again: '학생에게 다시 알림', asked: '학생에게 요청을 보냈습니다', review: '학생 답변 검토', answers: '학생 답변 보기',
    locked: '열람 권한이 없습니다. 학생에게 요청하세요.', prints: '계약서에 이렇게 표시됩니다. 보내기 전에 확인하세요.', edit: '수정', cancel: '취소', onFile: '등록됨',
    newNumber: '틀리면 올바른 번호를 입력하세요', reason: '관리자 사유', reasonPh: '계약을 진행해도 되는 이유', never: '부모가 한국에 불법 체류 중이거나 G-1 비자를 신청한 학생은 등록하지 않습니다. 관리자도 승인할 수 없습니다. 답변이 틀렸다면 먼저 수정하세요.', askManager: '관리자가 사유를 적고 승인해야 합니다.',
    stops: {
      choices_pending: '학생이 선택한 학교를 먼저 승인하거나 반려하세요',
      form_unread: '학생이 답변을 보냈습니다. 승인하면 계약에 반영됩니다',
      form_correction: '학생에게 수정을 요청했습니다. 기다리거나 아래에서 직접 수정하세요',
      two_numbers: '신청서와 계약의 번호가 다릅니다. 여권이나 신분증과 비교해 올바른 번호를 아래에 입력하세요',
      visa_risk: '비자 위험이 있는 답변입니다',
      never_register: '이 학생은 등록할 수 없습니다',
    } },
};

/** The student's and parents' details the contract needs, and what else stops it, while the contract is the deal's
 *  next stage. The API refuses the move the same way (crm/contract_info.go, contract_stops.go); `left` is null until
 *  they are read. A manager passes a visa risk with a reason, so for them it doesn't block. */
export function useContractInfo(et: number, id: number, nextStage?: string) {
  const on = et === 2 && !!nextStage && nextStage in CONTRACT_FIELDS;
  const q = useQuery({ queryKey: ['contract-info', id], enabled: on, queryFn: () => api.get<Info>(`/api/record/2/${id}/contract-info`) });
  const stops = (on && q.data?.stops) || [];
  return { on, info: q.data, error: q.error, left: !on ? 0 : q.data ? q.data.fields.filter((f) => !f.filled).length : null,
    blocked: stops.some((s) => s.code !== 'visa_risk' || !q.data?.canOverride), risk: stops.find((s) => s.code === 'visa_risk')?.about,
    /** Nobody can go on, a manager neither */ never: stops.some((s) => s.code === 'never_register') };
}

export function RiskCallout({ about, manager }: { about: string[]; manager: boolean }) {
  const t = words[useT().lang];
  return <Callout tone="danger" title={t.stops.visa_risk}>{about.map((x) => <div key={x}>{x}</div>)}{!manager && <div>{t.askManager}</div>}</Callout>;
}

export function NeverCallout({ about }: { about: string[] }) {
  const t = words[useT().lang];
  return <Callout tone="danger" title={t.stops.never_register}>{about.map((x) => <div key={x}><b>{x}</b></div>)}<div>{t.never}</div></Callout>;
}

// The answers nobody goes past (backend crm/contract_info.go, Never): a parent stays illegally now, or asked for G-1.
const NEVER: Record<string, string> = { UF_CRM_1779949846: '161', UF_CRM_1792212830688: '2637' };

/** On a D2 Mongolia or D4 card before its contract: said as soon as the answer is in, not after every other question. */
export function NeverRegister({ r }: { r: Rec }) {
  const portal = usePortal().data;
  if (r.entityTypeId !== 2 || ![5, 7].includes(r.categoryId) || stageInfo(portal, r.stageId).stage?.semantics !== 'process') return null;
  const codes = Object.keys(NEVER).filter((c) => String(r.values[c] ?? '') === NEVER[c]);
  if (!codes.length) return null;
  return <><NeverCallout about={[]} />
    <dl className="kv kv-compact">{codes.map((c) => <Fragment key={c}><dt>{fieldDef(portal, 2, c)?.label}</dt><dd><EditableField r={r} code={c} /></dd></Fragment>)}</dl></>;
}

export function RiskReason({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const t = words[useT().lang];
  return <label className="form-row"><span className="form-label">{t.reason}</span>
    <textarea className="input" rows={2} maxLength={500} placeholder={t.reasonPh} value={value} onChange={(e) => onChange(e.target.value)} /></label>;
}

export function ContractInfo({ id, state }: { id: number; state: ReturnType<typeof useContractInfo> }) {
  const { lang } = useT();
  const t = words[lang];
  const toast = useToast();
  const qc = useQueryClient();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [editing, setEditing] = useState(false);
  const [review, setReview] = useState(false);
  const link = useAppLink(2, id, state.on).data;
  const studentId = link?.canWrite ? link.student?.id : undefined;
  const forms = useAdvisorForms(2, id, studentId ?? '', !!studentId && state.on);
  const form = forms.data?.find((f) => f.key === state.info?.formKey);
  const save = useMutation({
    mutationFn: () => api.put<Info>(`/api/record/2/${id}/contract-info`, { answers: draft }),
    onSuccess: (d) => {
      qc.setQueryData(['contract-info', id], d); setDraft({}); setEditing(false); toast(t.saved, 'ok');
      for (const queryKey of [['record'], ['advisor-forms']]) void qc.invalidateQueries({ queryKey });
    },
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
  const { fields, stops, canOverride } = state.info;
  const missing = fields.filter((f) => !f.filled);
  const filled = fields.filter((f) => f.filled);
  // Two different numbers: the right one is asked for at once, not behind "Correct"
  const wrong = stops.find((s) => s.code === 'two_numbers')?.about ?? [];
  const typed = Object.values(draft).some((v) => v.trim());
  const input = (f: Info['fields'][number], placeholder?: string) => f.locked ? <span className="muted small">{t.locked}</span>
    : <input className="input" autoComplete="off" maxLength={255} aria-label={f.label} placeholder={placeholder} value={draft[f.key] ?? (f.filled ? f.value : '')}
      onChange={(e) => setDraft({ ...draft, [f.key]: e.target.value })} />;
  return (
    <div className="stack-sm">
      {missing.length > 0 ? <b>{t.title} · {t.left(missing.length)}</b>
        : <b><Check size={14} /> {t.done}</b>}
      {stops.map((s) => s.code === 'visa_risk' ? <RiskCallout key={s.code} about={s.about} manager={canOverride} />
        : s.code === 'never_register' ? <NeverCallout key={s.code} about={s.about} />
        : <Callout key={s.code} tone={s.code === 'form_unread' ? 'success' : 'warning'} title={t.stops[s.code]}>
          {s.code === 'choices_pending' ? <StudentSchoolChoices et={2} id={id} /> : s.about.join(', ')}
        </Callout>)}
      {missing.length > 0 && <div className="req-list">
        {missing.map((f) => (
          <label key={f.key} className={`req-row ${draft[f.key]?.trim() ? 'req-ok' : ''}`}>
            <span className="req-icon">{draft[f.key]?.trim() ? <Check size={14} /> : <CircleDashed size={14} />}</span>
            <span className="req-label">{f.label}</span>
            <span className="req-input">{input(f)}</span>
          </label>
        ))}
      </div>}
      {filled.length > 0 && <>
        <p className="muted small">{t.prints}</p>
        <dl className="kv kv-compact">
          {filled.map((f) => <Fragment key={f.key}><dt>{f.label}</dt>
            <dd>{editing || wrong.includes(f.label) ? input(f, f.hidden ? t.newNumber : undefined) : f.hidden ? <span className="muted">{t.onFile}</span> : f.value}</dd></Fragment>)}
        </dl>
      </>}
      <div className="nextstep-actions">
        {(missing.length > 0 || editing || wrong.length > 0) && <button type="button" className="btn" disabled={!typed || save.isPending} onClick={() => save.mutate()}>{t.save}</button>}
        {filled.length > 0 && <button type="button" className="btn btn-ghost" onClick={() => { setEditing(!editing); setDraft({}); }}>{editing ? t.cancel : t.edit}</button>}
        {form && studentId && (form.status === 'submitted' ? <button type="button" className="btn btn-primary" onClick={() => setReview(true)}>{t.review}</button>
          : form.status === 'approved' ? <button type="button" className="btn btn-ghost" onClick={() => setReview(true)}>{t.answers}</button>
            : missing.length > 0 && <button type="button" className="btn" disabled={ask.isPending || forms.isFetching}
              onClick={() => ask.mutate({ key: form.key, revision: form.revision, studentId, action: form.status === 'new' ? 'request' : 'resend' })}>
              {form.status === 'new' ? t.ask : t.again}</button>)}
      </div>
      {review && studentId && <Modal title={t.title} onClose={() => setReview(false)} size="xl">
        <AdvisorForms expanded admissions first={form?.key} et={2} id={id} studentId={studentId} />
      </Modal>}
    </div>
  );
}

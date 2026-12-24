import type { AdvisorForm, AdvisorReview, Checklist } from '@eduline/api';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ClipboardList, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { useFT } from '../flowText';
import { visibleAdmissionFields } from '../admissionAnswers';
import { api } from '../api';
import { useT } from '../i18n';
import { useToast } from './ui';

const words = {
  mn: {
    title: 'Анкет хүсэх, шалгах', request: 'Сануулах', resend: 'Дахин сануулах', correct: 'Засвар хүсэх', approve: 'Батлах',
    feedback: 'Юуг засах шаардлагатай вэ?', sent: 'Карт илгээгдлээ', refresh: 'Шинэчлэх', restricted: 'Хариулт харах эрхгүй',
    new: 'Эхлээгүй', requested: 'Сануулсан', draft: 'Ноорог', submitted: 'Шалгах', correction: 'Засвар хүссэн', approved: 'Баталсан',
  },
  en: {
    title: 'Request and review forms', request: 'Send reminder', resend: 'Resend card', correct: 'Request changes', approve: 'Approve',
    feedback: 'What needs changing?', sent: 'Card sent', refresh: 'Refresh', restricted: 'No access to answers',
    new: 'Not started', requested: 'Requested', draft: 'Private draft', submitted: 'Ready for review', correction: 'Changes requested', approved: 'Approved',
  },
  ko: {
    title: '신청서 요청 및 검토', request: '채팅으로 요청', resend: '카드 다시 보내기', correct: '수정 요청', approve: '승인',
    feedback: '수정할 내용', sent: '카드를 보냈습니다', refresh: '새로고침', restricted: '답변 열람 권한이 없습니다',
    new: '미요청', requested: '요청됨', draft: '작성 중', submitted: '검토 대기', correction: '수정 요청됨', approved: '승인됨',
  },
};

export function useAdvisorForms(et: number, id: number, studentId: string, enabled: boolean) {
  return useQuery({
    queryKey: ['advisor-forms', et, id, studentId], enabled, gcTime: 0, retry: false, refetchInterval: 30_000,
    queryFn: () => api.get<AdvisorForm[]>(`/api/record/${et}/${id}/advisor-forms`),
  });
}

export function AdvisorForms({ et, id, studentId, expanded, admissions, checklist, first }: { first?: string; checklist?: Checklist; admissions?: boolean; expanded?: boolean; et: number; id: number; studentId: string }) {
  const { lang } = useT();
  const t = words[lang];
  const [open, setOpen] = useState(!!expanded);
  const [selected, setSelected] = useState(first ?? '');
  const [feedback, setFeedback] = useState('');
  const qc = useQueryClient();
  const toast = useToast();
  const path = `/api/record/${et}/${id}/advisor-forms`;
  const query = useAdvisorForms(et, id, studentId, open);
  const schools = query.data?.filter(row => row.key.startsWith('admission_portal')) ?? [];
  const grouped = schools.length > 1;
  const ft = useFT();
  const sections = query.data ?? [];
  const f = admissions ? sections.find(row => row.key === selected) ?? sections[0]
    : query.data?.find(row => row.key === selected);
  const send = useMutation({
    mutationFn: (input: AdvisorReview) => api.post(path, input),
    onSuccess: () => {
      setFeedback('');
      void qc.invalidateQueries({ queryKey: ['advisor-forms'] });
      toast(t.sent, 'ok');
      for (const queryKey of [['checklists'], ['contract-info', id], ['record'], ['app', 'cardmsgs', et, id], ['app', 'link', et, id], ['app', 'msgs'], ['app', 'convs']]) {
        void qc.invalidateQueries({ queryKey });
      }
    },
    onSettled: () => query.refetch(),
  });
  const busy = send.isPending || query.isFetching;
  const run = (action: AdvisorReview['action']) => {
    if (!f || busy) return;
    send.mutate({ key: f.key, revision: f.revision, studentId, action, feedback: action === 'correct' ? feedback.trim() : undefined });
  };
  return (
    <div className={admissions ? "adm" : open ? "advisor-forms expanded" : "advisor-forms"}>
      {!expanded && <button type="button" className="btn btn-sm" aria-expanded={open} onClick={() => setOpen(!open)}>
        <ClipboardList size={16} /> {t.title}
      </button>}
      {open && <>
        {admissions ? <nav className="adm-nav" aria-label={ft.admissionsTitle}>
          {sections.map((row, i) => {
            return <button type="button" key={row.key} disabled={busy}
              className={`adm-step ${row === f ? 'on' : ''}`} aria-current={row === f ? 'step' : undefined}
              onClick={() => { setSelected(row.key); setFeedback(''); send.reset(); }}>
              <span className={`adm-n ${checklist?.rows.find(item => item.id === row.key)?.done ? 'adm-n-done' : ''}`}>{i + 1}</span>
              <span className="adm-step-text">{row.title}<span className="muted small tnum">{t[row.status]}</span></span>
            </button>;
          })}
        </nav> : <>
        <div className="app-panel-head">
          <div className="advisor-options" role="group" aria-label={t.title}>
            {query.data?.filter(row => !grouped || !row.key.startsWith('admission_portal')).map(row => <button type="button" key={row.key} disabled={busy}
              aria-pressed={selected === row.key} className={`btn btn-sm${selected === row.key ? ' btn-primary' : ''}`}
              onClick={() => { setSelected(row.key); setFeedback(''); send.reset(); }}>
              {row.title}
              {row.status !== 'new' && <small>{t[row.status]}</small>}
            </button>)}
            {grouped && <button className="btn btn-sm" type="button" disabled={busy}
              onClick={() => { setSelected('schools'); setFeedback(''); send.reset(); }}>
              Сургуулийн онлайн бүртгэл ({schools.length})
            </button>}
          </div>
          <button className="btn btn-sm" type="button" aria-label={t.refresh} disabled={busy} onClick={() => void query.refetch()}><RefreshCw size={15}/></button>
        </div>
        {grouped && (selected === 'schools' || selected.startsWith('admission_portal')) &&
          <div className="advisor-options">{schools.map(row =>
            <button key={row.key} className="btn btn-sm" type="button" disabled={busy} aria-pressed={selected === row.key}
              onClick={() => { setSelected(row.key); setFeedback(''); send.reset(); }}>
              {row.title} · {t[row.status]}
            </button>)}</div>}
        </>}
        <div className={admissions ? 'adm-form' : 'advisor-review'}>
        {(query.error || send.error) && <span role="alert">{(query.error || send.error)?.message}</span>}
        {admissions && query.isLoading && <span>{ft.admissionsTitle}…</span>}
        {f && !query.error && <>
          <strong>{f.title}</strong>
          <span className="muted small">{t[f.status]}</span>
          {f.feedback && <p>{f.feedback}</p>}
          {admissions && !f.canReview ? <span>{t.restricted}</span> : admissions ? <dl className="advisor-answers">{visibleAdmissionFields(f).map(({ field, value }) =>
            <div key={field.code}><dt>{field.label}</dt><dd>{value || '-'}</dd></div>)}</dl>
            : ['submitted', 'approved'].includes(f.status) && (f.canReview ?
            <dl className="advisor-answers">{f.fields.filter(({ showIf }) =>
              !showIf || f.answers[showIf.code]?.[0]?.toLowerCase() === showIf.value).map(field => <div key={field.code}>
              <dt>{field.label}</dt><dd>{f.answers[field.code]?.join(', ') || '-'}</dd>
            </div>)}</dl> : <span>{t.restricted}</span>)}
          {['submitted', 'approved'].includes(f.status) && f.canReview && <>
            <textarea className="input" placeholder={t.feedback} aria-label={t.feedback} maxLength={500}
              value={feedback} onChange={e => setFeedback(e.target.value)} disabled={busy}/>
            <div className="nextstep-actions">
              {f.status === 'submitted' && <button type="button" className="btn btn-primary" disabled={busy || !!feedback.trim()} onClick={() => run('approve')}>{t.approve}</button>}
              <button type="button" className="btn" disabled={busy || !feedback.trim()} onClick={() => run('correct')}>{t.correct}</button>
            </div>
          </>}
          {!['submitted','approved'].includes(f.status) && <button type="button" className={f.status === 'new' ? 'btn btn-primary' : 'btn btn-ghost'}
            disabled={busy} onClick={() => run(f.status === 'new' ? 'request' : 'resend')}>{f.status === 'new' ? t.request : t.resend}</button>}
        </>}
        </div>
      </>}
    </div>
  );
}

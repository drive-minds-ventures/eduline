import type { AdvisorForm, AdvisorReview } from '@eduline/api';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ClipboardList, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { api } from '../api';
import { useT } from '../i18n';
import { useToast } from './ui';

const words = {
  mn: {
    suggested: 'Сонгосон сургуульд үндэслэсэн санал',
    title: 'Анкет хүсэх, шалгах', request: 'Чатаар хүсэх', resend: 'Картыг дахин илгээх', correct: 'Засвар хүсэх', approve: 'Батлах',
    feedback: 'Юуг засах шаардлагатай вэ?', sent: 'Карт илгээгдлээ', refresh: 'Шинэчлэх', restricted: 'Хариулт харах эрхгүй',
    new: 'Хүсээгүй', requested: 'Хүсэлт илгээсэн', draft: 'Ноорог', submitted: 'Шалгах', correction: 'Засвар хүссэн', approved: 'Баталсан',
  },
  en: {
    suggested: 'Suggested based on selected schools',
    title: 'Request and review forms', request: 'Request in chat', resend: 'Resend card', correct: 'Request changes', approve: 'Approve',
    feedback: 'What needs changing?', sent: 'Card sent', refresh: 'Refresh', restricted: 'No access to answers',
    new: 'Not requested', requested: 'Requested', draft: 'Private draft', submitted: 'Ready for review', correction: 'Changes requested', approved: 'Approved',
  },
  ko: {
    suggested: '선택한 학교 기준 추천',
    title: '신청서 요청 및 검토', request: '채팅으로 요청', resend: '카드 다시 보내기', correct: '수정 요청', approve: '승인',
    feedback: '수정할 내용', sent: '카드를 보냈습니다', refresh: '새로고침', restricted: '답변 열람 권한이 없습니다',
    new: '미요청', requested: '요청됨', draft: '작성 중', submitted: '검토 대기', correction: '수정 요청됨', approved: '승인됨',
  },
};

export function AdvisorForms({ et, id, studentId }: { et: number; id: number; studentId: string }) {
  const { lang } = useT();
  const t = words[lang];
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState('');
  const [feedback, setFeedback] = useState('');
  const qc = useQueryClient();
  const toast = useToast();
  const path = `/api/record/${et}/${id}/advisor-forms`;
  const query = useQuery({
    queryKey: ['advisor-forms', et, id, studentId], enabled: open, gcTime: 0, retry: false,
    queryFn: () => api.get<AdvisorForm[]>(path),
  });
  const f = query.data?.find(row => row.key === selected);
  const send = useMutation({
    mutationFn: (input: AdvisorReview) => api.post(path, input),
    onSuccess: () => {
      setFeedback('');
      toast(t.sent, 'ok');
      for (const queryKey of [['app', 'cardmsgs', et, id], ['app', 'link', et, id], ['app', 'msgs'], ['app', 'convs']]) {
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
    <div className="advisor-forms">
      <button type="button" className="link-btn" aria-expanded={open} onClick={() => setOpen(!open)}>
        <ClipboardList size={16} /> {t.title}
      </button>
      {open && <>
        <div className="app-panel-head">
          <select className="input" value={selected} disabled={busy} aria-label={t.title}
            onChange={e => { setSelected(e.target.value); setFeedback(''); send.reset(); }}>
            <option value="">{t.title}</option>
            {query.data?.map(row => <option key={row.key} value={row.key}>{row.suggestedSchools?.length ? '★ ' : ''}{t[row.status]} · {row.title}</option>)}
          </select>
          <button className="btn btn-sm" type="button" aria-label={t.refresh} disabled={busy} onClick={() => void query.refetch()}><RefreshCw size={15}/></button>
        </div>
        {(query.error || send.error) && <span role="alert">{(query.error || send.error)?.message}</span>}
        {f && !query.error && <>
          <strong>{f.title}</strong>
          {!!f.suggestedSchools?.length && <span className="muted small">★ {t.suggested} · {f.suggestedSchools.join(', ')}</span>}
          <span className="muted small">{t[f.status]}</span>
          {f.feedback && <p>{f.feedback}</p>}
          {['submitted', 'approved'].includes(f.status) && (f.canReview ?
            <dl className="advisor-answers">{f.fields.filter(({ showIf }) =>
              !showIf || f.answers[showIf.code]?.[0]?.toLowerCase() === showIf.value).map(field => <div key={field.code}>
              <dt>{field.label}</dt><dd>{f.answers[field.code]?.join(', ') || '—'}</dd>
            </div>)}</dl> : <span>{t.restricted}</span>)}
          {f.status === 'submitted' && f.canReview && <>
            <textarea className="input" placeholder={t.feedback} aria-label={t.feedback} maxLength={500}
              value={feedback} onChange={e => setFeedback(e.target.value)} disabled={busy}/>
            <div className="nextstep-actions">
              <button type="button" className="btn btn-primary" disabled={busy || !!feedback.trim()} onClick={() => run('approve')}>{t.approve}</button>
              <button type="button" className="btn" disabled={busy || !feedback.trim()} onClick={() => run('correct')}>{t.correct}</button>
            </div>
          </>}
          <button type="button" className={f.status === 'new' ? 'btn btn-primary' : 'btn btn-ghost'}
            disabled={busy} onClick={() => run(f.status === 'new' ? 'request' : 'resend')}>{f.status === 'new' ? t.request : t.resend}</button>
        </>}
      </>}
    </div>
  );
}

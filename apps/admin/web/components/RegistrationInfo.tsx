// The school's online registration, on the application's card: its number, when it was sent, and the interview, exam and
// result dates. Eduline registers the student and hears these first, so staff fill them in and the student sees them
// in the app (backend crm/registration.go). Kept in our own database, except D2 Mongolia's interview date, which
// Bitrix24 has a field for.
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, TriangleAlert } from 'lucide-react';
import { api } from '../api';
import { useT } from '../i18n';
import { admissionsField } from '../../shared/admissions';
import { isEmpty } from '../../shared/portal';
import { EditableField, type Rec } from './RecordView';
import { useToast } from './ui';

const MN_INTERVIEW = 'UF_CRM_11_INTERVIEW_AT';
const FORMS: Record<string, { stages: string[]; interview: string; exam?: string; keys: string[] }> = {
  'DT1050_27': { stages: ['UC_LCDFHV', 'PREPARATION', 'CLIENT', 'UC_O5ALGL', 'UC_658QFR'], interview: 'CLIENT', exam: 'UC_O5ALGL',
    keys: ['applicationNo', 'appliedAt', 'interviewAt', 'examAt', 'resultAt'] },
  'DT1046_25': { stages: ['PREPARATION', 'UC_67QD00', 'UC_D3WEKG', 'CLIENT', 'UC_EP0QW9'], interview: 'CLIENT',
    keys: ['applicationNo', 'appliedAt', 'examAt', 'resultAt'] },
};

const TEXT = {
  mn: { title: 'Сургуулийн бүртгэл', hint: 'Энд бичсэнийг сурагч аппаасаа харна.', save: 'Хадгалах', saved: 'Хадгалагдлаа', interview: 'Ярилцлагын огноо',
    noInterview: 'Ярилцлагын өдрийг оруулна уу. Сурагч хэзээ болохыг мэдэхгүй байна.', noExam: 'Шалгалтын өдрийг оруулна уу. Сурагч хэзээ болохыг мэдэхгүй байна.' },
  en: { title: 'School registration', hint: 'The student sees these in the app.', save: 'Save', saved: 'Saved', interview: 'Interview date',
    noInterview: 'Fill in the interview date. The student doesn’t know when it is.', noExam: 'Fill in the exam date. The student doesn’t know when it is.' },
  ko: { title: '학교 접수', hint: '학생이 앱에서 볼 수 있습니다.', save: '저장', saved: '저장되었습니다', interview: '면접일',
    noInterview: '면접일을 입력하세요. 학생이 날짜를 모릅니다.', noExam: '시험일을 입력하세요. 학생이 날짜를 모릅니다.' },
};

export function RegistrationInfo({ r }: { r: Rec }) {
  const [pipe, stage] = r.stageId.split(':');
  const form = FORMS[pipe];
  return form?.stages.includes(stage) ? <Registration r={r} form={form} stage={stage} /> : null;
}

function Registration({ r, form, stage }: { r: Rec; form: (typeof FORMS)[string]; stage: string }) {
  const { lang } = useT();
  const x = TEXT[lang];
  const toast = useToast();
  const qc = useQueryClient();
  // The same query as the flow card's extras (StudentFlow.tsx)
  const q = useQuery({ queryKey: ['extras', r.entityTypeId, r.id], queryFn: () => api.get<{ admissions?: Record<string, string> }>(`/api/flow/extras/${r.entityTypeId}/${r.id}`) });
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  if (!q.data) return null;
  const saved = q.data.admissions || {};
  const val = (k: string) => (k in draft ? draft[k] : saved[k] || '');
  const dirty = Object.keys(draft).some((k) => draft[k] !== (saved[k] || ''));
  const mongolia = r.entityTypeId === 1046;
  const interview = mongolia ? !isEmpty(r.values[MN_INTERVIEW], 'datetime') : !!val('interviewAt');
  const warn = stage === form.interview && !interview ? x.noInterview : stage === form.exam && !val('examAt') ? x.noExam : null;
  const save = async () => {
    setBusy(true);
    try {
      await api.put(`/api/flow/extras/${r.entityTypeId}/${r.id}/admissions`, { value: draft });
      await qc.invalidateQueries({ queryKey: ['extras', r.entityTypeId, r.id] });
      setDraft({});
      toast(x.saved);
    } catch (e) { toast((e as Error).message, 'error'); }
    setBusy(false);
  };
  return (
    <div className="reg-info">
      <div><b>{x.title}</b> <span className="muted small">{x.hint}</span></div>
      {warn && <p className="small text-warning reg-warn"><TriangleAlert size={14} aria-hidden /> {warn}</p>}
      <div className="adm-grid">
        {mongolia && MN_INTERVIEW in r.values && (
          <div className="form-row"><span className="form-label">{x.interview}</span><EditableField r={r} code={MN_INTERVIEW} /></div>
        )}
        {form.keys.map((k) => {
          const f = admissionsField(k)!;
          const v = val(k);
          return (
            <label key={k} className="form-row">
              <span className="form-label">{f.label[lang]}</span>
              <input disabled={!r.canEdit || busy} type={f.type === 'datetime' ? 'datetime-local' : f.type === 'date' ? 'date' : 'text'}
                value={f.type === 'datetime' ? dateTimeInput(v) : v} onChange={(e) => setDraft({ ...draft, [k]: e.target.value })} />
            </label>
          );
        })}
      </div>
      {dirty && <div><button type="button" className="btn btn-sm btn-primary" disabled={busy} onClick={save}><Check size={14} /> {x.save}</button></div>}
    </div>
  );
}

/** A date saved before times were kept has none: midnight in the input, which the student doesn't see as a time. */
export const dateTimeInput = (v: string) => (/^\d{4}-\d{2}-\d{2}$/.test(v) ? `${v}T00:00` : v.slice(0, 16));

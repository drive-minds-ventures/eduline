import type { AdvisorForm } from '@eduline/api';
import type { AdmissionsSection } from '../shared/admissions';

// Only exact equivalents. A planned exam date is not a test result, and
// a passport's full name cannot reliably be split into given and family names.
const sharedQuestions: Record<string, Record<string, string>> = {
  school_application: {
    birthDate: 'төрсөн-он-сар-өдөр', email: 'имэйл-хаяг', nameKorean: 'овог-нэр-солонгосоор-бичих',
    passportNo: 'гадаад-пасспорт-дугаар', passportExpiry: 'гадаад-пасспорны-дуусах-он-сар-өдөр',
    arcNo: 'цэнхэр-үнэмлэхний-дугаар', visaExpiry: 'виз-дуусах-он-сар-өдөр',
    phoneKr: 'утасны-дугаар-өөрийн-солонгос', highSchool: 'төгссөн-ахлах-сургуулийн-нэр',
    langSchool: 'хэлний-бэлтгэлийн-сургуулийн-нэр',
  },

};

export function admissionAdditions(section: AdmissionsSection, forms: AdvisorForm[], current: (key: string) => string) {
  const approved = forms.filter(f => f.status === 'approved' && f.canReview);
  const additions: Record<string, string> = {};
  for (const field of section.fields) {
    if (field.perItem || field.sensitive === 'credentials' || current(field.key).trim()) continue;
    const candidates = new Set<string>();
    for (const form of approved) {
      const code = form.key === 'admission_' + section.id ? field.key : sharedQuestions[form.key]?.[field.key];
      const value = code && form.answers[code]?.[0]?.trim();
      if (value) candidates.add(value);
    }
    const [answer] = candidates;
    if (candidates.size === 1 && answer.length <= (field.type === 'textarea' ? 2000 : 200)) additions[field.key] = answer;
  }
  return additions;
}

// The student workflow exposes submitted answers only. Keep drafts private.
export function visibleAdmissionFields(form: AdvisorForm) {
  if (!form.canReview) return [];
  const shared = form.status === 'approved' || form.status === 'submitted';
  return form.fields.filter(({ showIf }) => !showIf || (shared &&
    form.answers[showIf.code]?.[0]?.toLowerCase() === showIf.value))
    .map(field => ({ field, value: shared ? form.answers[field.code]?.join(', ').trim() : undefined }));
}

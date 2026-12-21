import type { Group } from '@/data/types';

const base = 'https://student.eduline.mn';

// Only an exact final-line destination from the advisor can open an app screen.
export function studentAction(body: string, fromAdvisor: boolean, group?: Group) {
  if (!fromAdvisor) return;
  const lines = body.trim().split(/\r?\n/);
  const link = lines.pop();
  if (!link) return;
  const title = lines.pop()?.trim() || '';
  const text = lines.join('\n');
  if (link === base + '/advisor-forms' || (group === 'higher' && link === base + '/step3/form'))
    return { text, title: title || 'Элсэлтийн мэдээлэл', label: 'Форм бөглөх', href: '/advisor-forms' } as const;
  const formKey = link.startsWith(base + '/') && /^advisor-form\?key=([a-z_]+|admission_portal_[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12})$/.exec(link.slice(base.length + 1))?.[1];
  if (formKey === 'topik' && !title) return { text, title: 'TOPIK', label: 'Форм бөглөх', href: '/advisor-forms' } as const;
  if (formKey === 'school_application') return { text, title: 'Сургуулийн онлайн бүртгэл', label: 'Форм бөглөх', href: '/advisor-forms' } as const;
  if (formKey) return { text, title: title || 'Элсэлтийн анкет', label: 'Анкет нээх', href: { pathname: '/advisor-form', params: { key: formKey } } } as const;
  if (link === base + '/documents' || link === base + '/step3/documents' || /^https:\/\/student\.eduline\.mn\/documents\?requirement=[^&\s#]+$/.test(link))
    return { text, title: title || 'Бүрдүүлэх материал', label: 'Материал бөглөх', href: '/documents' } as const;
  if (group === 'academy' && link === base + '/training/register')
    return { text, title, label: 'Бүртгүүлэх', href: '/training/register' } as const;
  if ((group === 'higher' || group === 'language') && link === base + '/choose')
    return { text, title, label: 'Сургууль сонгох', href: '/choose' } as const;
  if (group === 'higher' && link === base + '/my-schools')
    return { text, title, label: 'Сонголтоо харах', href: '/my-schools' } as const;
  if (group === 'higher' && link === base + '/step3/form?part=visa')
    return { text, title, label: 'Мэдээлэл бөглөх', href: { pathname: '/step3/form', params: { part: 'visa' } } } as const;
  if (group && link === base + '/step3/form')
    return { text, title, label: 'Мэдээлэл бөглөх', href: '/step3/form' } as const;
}

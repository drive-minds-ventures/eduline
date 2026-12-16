import type { User } from '@/data/types';

type Profile = Pick<User, 'group' | 'degree'>;

const training = {
  route: '/training/register', title: 'Сургалтын төв', label: 'Сургалтад бүртгүүлэх',
  hint: 'Түвшиндээ тохирох сургалт болон хичээлийн хуваариа сонгоорой.',
} as const;

function selection(profile: Profile) {
  if (profile.group === 'academy') return training;
  if (profile.group === 'language') return {
    route: '/choose', title: 'Хэлний бэлтгэл', label: 'Сургууль сонгох',
    hint: 'Хэлний бэлтгэлийн сургуулиудыг харьцуулж сонгоорой.',
  } as const;
  return {
    route: '/choose', title: profile.degree === 'ba' ? 'Бакалавр' : profile.degree === 'ma' ? 'Магистр' : 'Доктор',
    label: 'Их сургууль сонгох', hint: 'Их сургуулиудын элсэлтийн шаардлага, хөтөлбөрүүдийг харьцуулаарай.',
  } as const;
}

// Only these exact final lines in a message from an advisor can navigate inside the app.
function resolveAction(url: string, profile: Profile) {
  const templates = {
    consultation: 'Зөвлөгөөний анкет', school_application: 'Сургуулийн бүртгэл',
    school_placement_test: 'Түвшин тогтоох шалгалт', topik: 'TOPIK', ielts_toefl: 'IELTS / TOEFL',
  };
  const template = Object.entries(templates).find(([key]) => url === 'https://student.eduline.mn/advisor-form?key=' + key);
  if (template) return {
    route: '/advisor-form', key: template[0], title: template[1], label: 'Анкет нээх',
    hint: 'Анкетаа бөглөж илгээх эсвэл зөвлөхийн хариуг шалгаарай.',
  } as const;
  switch (url) {
    case 'https://student.eduline.mn/training/register':
      return profile.group === 'academy' ? training : undefined;
    case 'https://student.eduline.mn/choose':
      return selection(profile);
    case 'https://student.eduline.mn/my-schools':
      // The original selection card was sent to all groups.
      return profile.group !== 'higher' ? selection(profile) : {
        route: '/my-schools', label: 'Сонголтоо харах', title: 'Миний сургуулиуд',
        hint: 'Тав хүртэлх сургууль сонгож, хүссэн дарааллаар нь эрэмбэлээрэй.',
      } as const;
    case 'https://student.eduline.mn/step3/form':
      return {
        route: '/step3/form', label: 'Анкет бөглөх', title: 'Элсэлтийн анкет',
        hint: 'Хувийн мэдээллээ шалгаад дутуу хэсгээ бөглөөрэй.',
      } as const;
    case 'https://student.eduline.mn/step3/documents':
      return profile.group === 'academy' ? undefined : {
        route: '/step3/documents', label: 'Материал оруулах', title: 'Бичиг баримт',
        hint: 'Жагсаалтын дагуу бичиг баримтаа шалгаж, файлаа оруулаарай.',
      } as const;
  }
}

export function parseChatAction(body: string, senderId: string | null, mine: boolean, profile: Profile | null) {
  const lastLine = body.slice(body.lastIndexOf('\n') + 1);
  const action = !mine && senderId && profile ? resolveAction(lastLine, profile) : undefined;
  return { action, text: action ? body.slice(0, -lastLine.length).trimEnd() : body };
}

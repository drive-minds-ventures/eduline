import { palette } from '@/theme';

import type { AcademyCourse, LanguageSchool, NewsItem, University } from '../types';

/** Copy and names come from artboards M09–M11. Bracketed values are placeholders kept on purpose. */

export const academyCourses: AcademyCourse[] = [
  {
    id: 'beginner',
    title: 'Анхан шат',
    subtitle: 'Солонгос хэлийг эхнээс нь',
    schedule: 'Өглөө · Орой · Хуваан төлөх',
    tag: { label: 'Элсэлт явагдаж байна', tone: 'accent' },
    tint: palette.eggshell,
  },
  {
    id: 'intermediate',
    title: 'Дунд шат',
    subtitle: 'TOPIK 3–4-т бэлдэнэ',
    schedule: 'Өдөр · Орой',
    tag: { label: 'Танд тохирно', tone: 'primary' },
    tint: palette.greenSoft,
  },
  {
    id: 'topik',
    title: 'TOPIK бэлтгэл',
    subtitle: 'Шалгалтын стратеги, дасгал',
    schedule: 'Амралтын өдөр',
    tag: { label: 'Элсэлт явагдаж байна', tone: 'accent' },
    tint: palette.blueSoft,
  },
];

export const koreanCities = ['Сөүл', 'Пусан', 'Тэжон', 'Инчон', 'Тэгү'] as const;

export const languageSchools: LanguageSchool[] = [
  {
    id: 'yonsei-klc',
    name: 'Ёнсэй их сургуулийн хэлний төв',
    city: 'Сөүл',
    district: 'Сэдэмүн',
    tags: [
      { label: 'Дотуур байртай', tone: 'success' },
      { label: 'D-4', tone: 'info' },
    ],
    tint: palette.blueSoft,
  },
  {
    id: 'hanyang-klc',
    name: 'Ханян их сургуулийн хэлний төв',
    city: 'Сөүл',
    district: 'Сондон',
    tags: [
      { label: 'Хуваан төлөх', tone: 'warning' },
      { label: 'D-4', tone: 'info' },
    ],
    tint: palette.greenSoft,
  },
  {
    id: 'pusan-klc',
    name: 'Пусаны үндэсний их сургуулийн хэлний төв',
    city: 'Пусан',
    district: 'Кымжон',
    tags: [
      { label: 'Дотуур байртай', tone: 'success' },
      { label: 'D-4', tone: 'info' },
    ],
    tint: palette.eggshell,
  },
  {
    id: 'chungnam-klc',
    name: 'Чуннам их сургуулийн хэлний төв',
    city: 'Тэжон',
    district: 'Юсон',
    tags: [
      { label: 'Хуваан төлөх', tone: 'warning' },
      { label: 'D-4', tone: 'info' },
    ],
    tint: palette.blueSoft,
  },
  {
    id: 'inha-klc',
    name: 'Инха их сургуулийн хэлний төв',
    city: 'Инчон',
    district: 'Мичухол',
    tags: [{ label: 'D-4', tone: 'info' }],
    tint: palette.greenSoft,
  },
  {
    id: 'kyungpook-klc',
    name: 'Кёнбук их сургуулийн хэлний төв',
    city: 'Тэгү',
    district: 'Бук',
    tags: [
      { label: 'Дотуур байртай', tone: 'success' },
      { label: 'D-4', tone: 'info' },
    ],
    tint: palette.eggshell,
  },
];

export const matchedUniversities: University[] = [
  {
    id: 'yonsei',
    name: 'Ёнсэй их сургууль',
    city: 'Сөүл',
    district: 'Сэдэмүн',
    topTag: { label: 'Танд тохирно', tone: 'accent' },
    bottomTag: { label: 'Шилдэг магадлан итгэмжлэгдсэн', tone: 'primary' },
    tint: palette.blueSoft,
  },
  {
    id: 'kyunghee',
    name: 'Кёнхи их сургууль',
    city: 'Сөүл',
    district: 'Тондэмүн',
    topTag: { label: 'Тэтгэлэгтэй', tone: 'white' },
    bottomTag: { label: 'TOPIK 3+', tone: 'info' },
    tint: palette.greenSoft,
  },
  {
    id: 'hanyang',
    name: 'Ханян их сургууль',
    city: 'Сөүл',
    district: 'Сондон',
    topTag: { label: 'Тэтгэлэгтэй', tone: 'white' },
    bottomTag: { label: 'TOPIK 4+', tone: 'info' },
    tint: palette.eggshell,
  },
];

export const latestNews: Record<'academy' | 'default', NewsItem> = {
  academy: { id: 'winter-intake', title: 'Өвлийн ээлжийн бүртгэл эхэллээ', date: '11.04' },
  default: { id: 'scholarships-2027', title: '2027 оны гадаад оюутны тэтгэлгүүд', date: '11.03' },
};

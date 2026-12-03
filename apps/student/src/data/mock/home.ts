import type { NewsItem } from '../types';

/** Copy from artboards M09–M11. Courses → ./academy.ts, schools → ./languageSchools.ts, universities → ./universities.ts */

export const latestNews: Record<'academy' | 'default', NewsItem> = {
  academy: { id: 'winter-intake', title: 'Өвлийн ээлжийн бүртгэл эхэллээ', date: '11.04' },
  default: { id: 'scholarships-2027', title: '2027 оны гадаад оюутны тэтгэлгүүд', date: '11.03' },
};

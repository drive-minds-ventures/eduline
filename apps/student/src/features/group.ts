import type { Href } from 'expo-router';
import {
  BedDouble,
  BookOpen,
  Building2,
  Calendar,
  ChartColumn,
  CreditCard,
  FileText,
  GraduationCap,
  MessageSquare,
  Heart,
  type LucideIcon,
} from 'lucide-react-native';

import type { User } from '@/data/types';
import { groupThemes, palette, type Group } from '@/theme';

/**
 * Everything that changes between the three groups, in one place.
 * Screens read from here instead of branching on `user.group`.
 */

export type QuickAction = {
  label: string;
  icon: LucideIcon;
  bg: string;
  fg: string;
  href: Href;
};

type HomeCopy = {
  heroTag: string;
  heroSubtitle: string;
  nextStepTitle: string;
  nextStepIcon: LucideIcon;
  quickActions: QuickAction[];
};

const blue = { bg: palette.blueSoft, fg: palette.navy };
const green = { bg: palette.greenSoft, fg: palette.navy };
const egg = { bg: palette.eggshell, fg: palette.eggshellText };
const purple = { bg: palette.purpleSoft, fg: palette.purple };

const homeCopy: Record<Group, HomeCopy> = {
  academy: {
    heroTag: 'Сургалтын төв · УБ',
    heroSubtitle: 'Eduline сургалтын төвийн хөтөлбөрүүдийг бэлдлээ.',
    nextStepTitle: 'Түвшин тогтоох шалгалт',
    nextStepIcon: BookOpen,
    quickActions: [
      { label: 'Хөтөлбөр', icon: BookOpen, ...blue, href: '/choose' },
      { label: 'Хичээлийн хуваарь', icon: Calendar, ...green, href: '/choose' },
      { label: 'Түвшин шалгах', icon: ChartColumn, ...purple, href: '/training/register' },
      { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...egg, href: '/chat' },
    ],
  },
  language: {
    heroTag: 'Хэлний бэлтгэл · Солонгос',
    heroSubtitle: 'Хот, дотуур байр, төлбөрөөр нь хэлний сургууль харьцуулаарай.',
    nextStepTitle: 'Хэлний сургуулиа сонгох',
    nextStepIcon: Building2,
    quickActions: [
      { label: 'Сургуулиуд', icon: Building2, ...blue, href: '/choose' },
      { label: 'Дотуур байр', icon: BedDouble, ...green, href: '/choose' },
      { label: 'Хадгалсан', icon: Heart, ...purple, href: '/saved' },
      { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...egg, href: '/chat' },
    ],
  },
  higher: {
    heroTag: 'Үндсэн анги · Монголоос',
    heroSubtitle: 'Бакалаврт элсэх их сургуулиа шаардлага, тэтгэлгээр нь сонгоорой.',
    nextStepTitle: 'Их сургууль сонгох',
    nextStepIcon: GraduationCap,
    quickActions: [
      { label: 'Их сургууль', icon: GraduationCap, ...blue, href: '/choose' },
      { label: 'Хадгалсан', icon: Heart, ...green, href: '/saved' },
      { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...egg, href: '/chat' },
    ],
  },
};

/** Quick actions after the contract (language, higher). */
export const afterContractActions: QuickAction[] = [
  { label: 'Материал', icon: FileText, ...blue, href: '/documents' },
  { label: 'Төлбөр', icon: CreditCard, ...green, href: '/payments' },
  { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...egg, href: '/chat' },
];

const degreeLabel = { ba: 'Бакалавр', ma: 'Магистр', phd: 'Доктор' } as const;

export function getHomeCopy(user: User): HomeCopy {
  const copy = homeCopy[user.group];
  if (user.group !== 'higher') return copy;

  const from = user.applyFrom === 'kr' ? 'Солонгосоос' : 'Монголоос';
  return {
    ...copy,
    heroTag: `Үндсэн анги · ${from}`,
    heroSubtitle: `${degreeLabel[user.degree]}т элсэх их сургуулиа шаардлага, тэтгэлгээр нь сонгоорой.`,
  };
}

export function greeting(user: User) {
  return user.firstName ? `Сайн уу, ${user.firstName}!` : 'Сайн уу!';
}

export function journeyLabels(group: Group) {
  return groupThemes[group].steps;
}

export function chooseLabel(group: Group) {
  return groupThemes[group].chooseLabel;
}

export function topikSummary(user: User) {
  return `${user.topik === 'Мэдэхгүй' ? 'TOPIK 3–4' : user.topik} · ${degreeLabel[user.degree]}`;
}

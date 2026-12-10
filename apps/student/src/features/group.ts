import type { Href } from 'expo-router';
import {
  BedDouble,
  BookOpen,
  Building2,
  Calendar,
  ChartColumn,
  ClipboardList,
  CreditCard,
  FileText,
  GraduationCap,
  MessageSquare,
  Award,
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
  /** Screen to open. Without it the tile opens the "coming soon" page titled `soonTitle`. */
  href?: Href;
  soonTitle: string;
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
    heroTag: 'Хэлний бэлтгэл академи · УБ',
    heroSubtitle: 'Eduline академийн хөтөлбөрүүдийг бэлдлээ.',
    nextStepTitle: 'Хөтөлбөрөө сонгох',
    nextStepIcon: BookOpen,
    quickActions: [
      { label: 'Хөтөлбөр', icon: BookOpen, ...blue, href: '/choose', soonTitle: 'Академийн хөтөлбөрүүд' },
      { label: 'Хичээлийн хуваарь', icon: Calendar, ...green, href: '/choose', soonTitle: 'Хичээлийн хуваарь' },
      { label: 'Түвшин шалгах', icon: ChartColumn, ...purple, href: '/training/register', soonTitle: 'Түвшин тогтоох шалгалт' },
      { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...egg, href: '/chat', soonTitle: 'Зөвлөхтэй чат' },
    ],
  },
  language: {
    heroTag: 'Хэлний сургууль · Солонгос',
    heroSubtitle: 'Хот, дотуур байр, төлбөрөөр нь хэлний сургууль харьцуулаарай.',
    nextStepTitle: 'Хэлний сургуулиа сонгох',
    nextStepIcon: Building2,
    quickActions: [
      { label: 'Сургуулиуд', icon: Building2, ...blue, href: '/choose', soonTitle: 'Хэлний сургуулиуд' },
      { label: 'Дотуур байр', icon: BedDouble, ...green, soonTitle: 'Дотуур байр' },
      { label: 'Төлбөр', icon: CreditCard, ...egg, soonTitle: 'Төлбөр ба хуваарь' },
      { label: 'Визийн мэдээлэл', icon: FileText, ...purple, soonTitle: 'Визийн мэдээлэл' },
    ],
  },
  higher: {
    heroTag: 'Үндсэн хөтөлбөр · Монголоос',
    heroSubtitle: 'Бакалаврт элсэх их сургуулиа шаардлага, тэтгэлгээр нь сонгоорой.',
    nextStepTitle: 'Их сургууль сонгох',
    nextStepIcon: GraduationCap,
    quickActions: [
      { label: 'Их сургууль', icon: GraduationCap, ...blue, href: '/choose', soonTitle: 'Их сургуулиуд' },
      { label: 'Мэргэжлийн тест', icon: ClipboardList, ...green, soonTitle: 'Мэргэжлийн тест' },
      { label: 'Тэтгэлэг', icon: Award, ...egg, soonTitle: 'Тэтгэлэг' },
      { label: 'D-2 виз', icon: FileText, ...purple, soonTitle: 'D-2 визийн мэдээлэл' },
    ],
  },
};

const degreeLabel = { ba: 'Бакалавр', ma: 'Магистр', phd: 'Доктор' } as const;

export function getHomeCopy(user: User): HomeCopy {
  const copy = homeCopy[user.group];
  if (user.group !== 'higher') return copy;

  const from = user.applyFrom === 'kr' ? 'Солонгосоос' : 'Монголоос';
  const quickActions =
    user.applyFrom === 'kr' // applying from Korea hides visa info
      ? copy.quickActions.map((a) =>
          a.label === 'D-2 виз' ? { label: 'Зөвлөхөөс асуух', icon: MessageSquare, ...purple, soonTitle: 'Зөвлөхтэй чат' } : a,
        )
      : copy.quickActions;
  return {
    ...copy,
    heroTag: `Үндсэн хөтөлбөр · ${from}`,
    heroSubtitle: `${degreeLabel[user.degree]}т элсэх их сургуулиа шаардлага, тэтгэлгээр нь сонгоорой.`,
    quickActions,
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

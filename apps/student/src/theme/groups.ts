import type { ImageSourcePropType } from 'react-native';

import { palette } from './colors';

/** The three student groups. "Mascot = group" — the dino grows with the student. */
export type Group = 'academy' | 'language' | 'higher';

export type GroupTheme = {
  id: Group;
  /** Display name (mn) */
  title: string;
  /** Uppercase eyebrow shown above the title on group cards */
  kicker: string;
  description: string;
  mascot: ImageSourcePropType;
  /** Soft background behind the mascot / group cards */
  soft: string;
  /** Text colour for kickers on `soft` */
  accentText: string;
  /** Deeper body text on `soft` */
  softText: string;
  /** Label for the 2nd tab ("Choose") */
  chooseLabel: string;
  /** Short journey step labels, 1..5 */
  steps: [string, string, string, string, string];
};

export const mascots = {
  academy: require('@/assets/images/mascots/dino-egg-academy.png'),
  language: require('@/assets/images/mascots/dino-young-language.png'),
  higher: require('@/assets/images/mascots/dino-graduate-higher.png'),
} satisfies Record<Group, ImageSourcePropType>;

export const groupThemes: Record<Group, GroupTheme> = {
  academy: {
    id: 'academy',
    title: 'Хэлний бэлтгэл академи',
    kicker: 'Монголд · Eduline академи',
    description: 'Улаанбаатар дахь богино хугацааны хэлний сургалт',
    mascot: mascots.academy,
    soft: palette.eggshell,
    accentText: palette.eggshellText,
    softText: palette.eggshellTextDeep,
    chooseLabel: 'Хөтөлбөр',
    steps: ['Бүртгэл', 'Хөтөлбөр', 'Мэдээлэл', 'Түвшин', 'Гэрээ'],
  },
  language: {
    id: 'language',
    title: 'Хэлний сургууль',
    kicker: 'Солонгост',
    description: 'Солонгосын их сургуулийн хэлний төвд суралцах',
    mascot: mascots.language,
    soft: palette.greenSoft,
    accentText: palette.greenText,
    softText: '#2B3A1E',
    chooseLabel: 'Сургуулиуд',
    steps: ['Бүртгэл', 'Сургууль', 'Мэдээлэл', 'Виз', 'Гэрээ'],
  },
  higher: {
    id: 'higher',
    title: 'Үндсэн хөтөлбөр',
    kicker: 'Их, дээд сургууль',
    description: 'Бакалавр, магистр, докторт элсэх',
    mascot: mascots.higher,
    soft: palette.blueSoft,
    accentText: palette.navy,
    softText: '#1E2A44',
    chooseLabel: 'Сургуулиуд',
    steps: ['Бүртгэл', 'Сургууль', 'Мэдээлэл', 'Зөвлөгөө', 'Гэрээ'],
  },
};

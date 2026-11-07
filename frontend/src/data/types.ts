import type { Group } from '@/theme';

export type { Group };

/** Where a higher-ed student applies from. Korea hides all visa info. */
export type ApplyFrom = 'mn' | 'kr';
export type Degree = 'ba' | 'ma' | 'phd';
export type PhoneCountry = 'mn' | 'kr';

export type User = {
  id: string;
  /** May be empty — M08 (name/profile) is skipped for now. */
  firstName: string;
  phone: string;
  group: Group;
  applyFrom: ApplyFrom;
  degree: Degree;
  topik: string;
  /** 1-based journey step currently in progress. */
  journeyStep: number;
  /** Completion date per finished step, "MM.DD". */
  stepDates: Record<number, string>;
  /** Step 2 result for higher-ed students. */
  choice?: { universityId: string; programId: string };
  unreadMessages: number;
  unreadNotifications: boolean;
};

export type DemoAccount = {
  user: User;
  /** Demo-only credentials — not real accounts. */
  password: string;
  /** Short label for the login screen picker. */
  label: string;
};

export type AcademyCourse = {
  id: string;
  title: string;
  subtitle: string;
  schedule: string;
  tag: { label: string; tone: 'accent' | 'primary' };
  tint: string;
};

export type LanguageSchool = {
  id: string;
  name: string;
  city: string;
  district: string;
  tags: { label: string; tone: 'success' | 'info' | 'warning' }[];
  tint: string;
};

/* ───────────── Universities (will come from the backend) ───────────── */

export type City = 'Сөүл' | 'Кёнги' | 'Пусан' | 'Тэжон' | 'Бусад';
export type FieldOfStudy = 'business' | 'engineering' | 'it' | 'arts' | 'social' | 'medicine';
export type Intake = 'Хавар' | 'Намар';

export type University = {
  id: string;
  name: string;
  city: City;
  district: string;
  /** eg. "Хувийн их сургууль" */
  ownership: string;
  /** Top-accredited for international students — matters only for D-2 visa (applying from Mongolia). */
  accredited: boolean;
  /** Minimum TOPIK level across programs; null = no Korean requirement. */
  topikMin: number | null;
  ieltsMin: number | null;
  hasScholarship: boolean;
  hasDorm: boolean;
  dormNote?: string;
  englishTaught: boolean;
  intakes: Intake[];
  degrees: Degree[];
  fields: FieldOfStudy[];
  /** Display string until the backend sends real amounts, eg. "₩ [төлбөр]". */
  tuitionPerTerm: string;
  /** Application deadlines per intake. */
  deadlines: { label: string; date: string }[];
};

export type RequirementKind = 'education' | 'topik' | 'ielts' | 'gpa' | 'essay';

export type ProgramRequirement = {
  kind: RequirementKind;
  title: string;
  detail: string;
  /** For topik / ielts: the minimum level. */
  level?: number;
};

export type UniProgram = {
  id: string;
  universityId: string;
  degree: Degree;
  name: string;
  /** Faculty / school, eg. "Бизнесийн сургууль" */
  school: string;
  field: FieldOfStudy;
  /** Short requirement label, eg. "TOPIK 4+" or "IELTS 6.0+" */
  languageLabel: string;
  teachingLanguage: 'Солонгос' | 'Англи';
  durationYears: number;
  tuitionPerTerm: string;
  /** Career-quiz match (Phase 2); static for now. */
  quizMatch: boolean;
  requirements: ProgramRequirement[];
  scholarships: { name: string; value: string }[];
  scholarshipsUpdated: string;
};

export type NewsItem = {
  id: string;
  title: string;
  date: string;
};

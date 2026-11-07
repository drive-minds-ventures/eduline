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

export type University = {
  id: string;
  name: string;
  city: string;
  district: string;
  topTag: { label: string; tone: 'accent' | 'white' };
  bottomTag: { label: string; tone: 'primary' | 'info' };
  tint: string;
};

export type NewsItem = {
  id: string;
  title: string;
  date: string;
};

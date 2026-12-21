import { getUniversities } from '../universityData';
import type { Choice, DemoAccount, Group } from '../types';

import { academyCourses } from './academy';
import { languageSchools } from './languageSchools';

/**
 * Three demo profiles, one per group, for jumping between experiences in a demo.
 * They are real API accounts, created by `eduline seed-demo` (backend/cmd/eduline/main.go, which must match
 * these emails and password). Bitrix24 test records for them are named "test …", so staff can delete them.
 * `user` is only used to draw the picker; the signed-in profile comes from the database.
 */
export const demoAccounts: DemoAccount[] = [
  {
    label: 'Сургалтын төв',
    email: 'test.academy@example.com',
    password: 'demo1234',
    user: {
      id: 'demo-academy',
      firstName: 'test Тэмүүлэн',
      birthDate: '2009.02.21',
      phone: '+976 8800 1122',
      group: 'academy',
      applyFrom: 'mn',
      degree: 'ba',
      topik: 'Мэдэхгүй',
      journeyStep: 2,
      stepDates: { 1: '10.18' },
      unreadMessages: 1,
      unreadNotifications: true,
    },
  },
  {
    label: 'Хэлний бэлтгэл',
    email: 'test.language@example.com',
    password: 'demo1234',
    user: {
      id: 'demo-language',
      firstName: 'test Номин',
      birthDate: '2005.09.03',
      phone: '+976 9500 3344',
      group: 'language',
      applyFrom: 'mn',
      degree: 'ba',
      topik: 'TOPIK 1–2',
      journeyStep: 2,
      stepDates: { 1: '10.18' },
      unreadMessages: 1,
      unreadNotifications: true,
    },
  },
  {
    label: 'Үндсэн анги',
    email: 'test.higher@example.com',
    password: 'demo1234',
    user: {
      id: 'demo-higher',
      firstName: 'test Анужин',
      birthDate: '2006.04.12',
      phone: '+976 9911 2233',
      group: 'higher',
      applyFrom: 'mn',
      degree: 'ba',
      topik: 'TOPIK 3–4',
      journeyStep: 2,
      stepDates: { 1: '10.18' },
      unreadMessages: 1,
      unreadNotifications: true,
    },
  },
];

/** The demo parent: an active guardian of test.academy (backend/cmd/eduline/seed_content.go). */
export const demoGuardian = {
  label: 'Эцэг эх',
  name: 'test Ээж',
  email: 'test.guardian@example.com',
  password: 'demo1234',
};

/**
 * Test accounts at each journey step (`eduline seed-demo` → test.<slug>.<step>@example.com, password
 * demo1234). Their step comes from the API (Profile.demoJourneyStep); the login screen picks one by group and
 * step. Slugs must match stageProfiles in backend/cmd/eduline/main.go.
 */
export const stageProfiles = [
  { slug: 'academy', label: 'Сургалтын төв', group: 'academy' },
  { slug: 'language', label: 'Хэлний бэлтгэл', group: 'language' },
  { slug: 'university-mn', label: 'Үндсэн анги · Монголоос', group: 'higher' },
  { slug: 'university-kr', label: 'Үндсэн анги · Солонгосоос', group: 'higher' },
] as const satisfies readonly { slug: string; label: string; group: Group }[];

/** 6 = past the contract: the school applications after it (on the demo portal the linked student's, else a fixed set from the API). */
export const stageSteps = [2, 3, 4, 5, 6] as const;
export const stageStepLabel = (n: number) => (n === 6 ? 'Гэрээний дараа' : `${n}-р алхам`);
export const DEMO_PASSWORD = 'demo1234';
export const stageEmail = (slug: string, step: number) => `test.${slug}.${step}@example.com`;

/** What a stage account "picked" in step 2, so step 3+ screens have a course, school or program to show. */
export function demoChoice(group: Group): Choice | undefined {
  if (group === 'academy') {
    const course = academyCourses[0];
    const slot = course?.slots.find((s) => s.seats > 0) ?? course?.slots[0];
    return course && slot ? { kind: 'course', courseId: course.id, slotId: slot.id } : undefined;
  }
  if (group === 'language') {
    const school = languageSchools[0];
    return school ? { kind: 'school', schoolId: school.id, intake: school.terms[0].term } : undefined;
  }
  // The first page of the guide; before the list is read, the page that was first when the data moved to the backend.
  const id = getUniversities()[0]?.id ?? 'u-sungshin-women-s-university';
  return { kind: 'program', universityId: id, programId: `${id}~0` };
}

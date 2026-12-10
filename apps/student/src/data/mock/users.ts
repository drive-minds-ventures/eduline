import type { DemoAccount } from '../types';

/**
 * Three demo profiles, one per group, for jumping between experiences in a demo.
 * They are real API accounts, created by `eduline seed-demo` (backend/cmd/eduline/main.go, which must match
 * these emails and password). Bitrix24 test records for them are named "test …", so staff can delete them.
 * `user` is only used to draw the picker; the signed-in profile comes from the database.
 */
export const demoAccounts: DemoAccount[] = [
  {
    label: 'Академи',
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
    label: 'Хэлний сургууль',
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
    label: 'Үндсэн хөтөлбөр',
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

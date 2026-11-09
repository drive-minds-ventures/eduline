import type { DemoAccount } from '../types';

/**
 * Three static demo profiles — one per group — so the manager demo can jump between experiences.
 * Credentials are fake and only work against this mock layer.
 */
export const demoAccounts: DemoAccount[] = [
  {
    label: 'Академи',
    password: 'demo1234',
    user: {
      id: 'demo-academy',
      firstName: 'Тэмүүлэн',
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
    password: 'demo1234',
    user: {
      id: 'demo-language',
      firstName: 'Номин',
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
    password: 'demo1234',
    user: {
      id: 'demo-higher',
      firstName: 'Анужин',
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

/** Strip spaces and the country code so "+976 9911 2233" and "99112233" match. */
export function normalizePhone(phone: string) {
  return phone.replace(/\D/g, '').replace(/^(976|82)/, '');
}

import { palette } from '@/theme';

import type { LanguageSchool, SchoolTerm } from '../types';

/**
 * STATIC EXAMPLE DATA — Korean university language centres (M10, M14, M15). Replaced by the backend later.
 * The fees aren't known yet, so they say "Заагаагүй", as a university without a fee does.
 */

export const koreanCities = ['Сөүл', 'Пусан', 'Тэжон', 'Инчон', 'Тэгү', 'Кванжу'] as const;

const terms = (open: string): SchoolTerm[] =>
  [
    { term: 'Хавар', month: '3 сар' },
    { term: 'Зун', month: '6 сар' },
    { term: 'Намар', month: '9 сар' },
    { term: 'Өвөл', month: '12 сар' },
  ].map((t) => ({ ...t, open: t.term === open }));

const NO_FEE = 'Заагаагүй';
const fees = (dorm: boolean) => ({ registration: NO_FEE, tuition: NO_FEE, dorm: dorm ? NO_FEE : undefined });

const d4 = { label: 'D-4', tone: 'info' } as const;
const dormTag = { label: 'Дотуур байртай', tone: 'success' } as const;
const splitTag = { label: 'Хуваан төлөх', tone: 'warning' } as const;

export const languageSchools: LanguageSchool[] = [
  {
    id: 'yonsei-klc',
    name: 'Ёнсэй их сургуулийн хэлний төв',
    shortName: 'Ёнсэй хэлний төв',
    fullName: 'Ёнсэй их сургуулийн Солонгос хэлний төв',
    city: 'Сөүл',
    district: 'Сэдэмүн',
    tags: [dormTag, d4],
    tint: palette.blueSoft,
    hasDorm: true,
    dormNote: '2 хүний өрөө · кампус дотор',
    installments: false,
    terms: terms('Хавар'),
    fees: fees(true),
    paymentNote: '1 эсвэл 2 улирлаар',
    photos: 6,
  },
  {
    id: 'hanyang-klc',
    name: 'Ханян их сургуулийн хэлний төв',
    shortName: 'Ханян хэлний төв',
    fullName: 'Ханян их сургуулийн Солонгос хэлний төв',
    city: 'Сөүл',
    district: 'Сондон',
    tags: [splitTag, d4],
    tint: palette.greenSoft,
    hasDorm: false,
    installments: true,
    terms: terms('Хавар'),
    fees: fees(false),
    paymentNote: 'Улирал бүр 2 хуваан',
    photos: 4,
  },
  {
    id: 'kyunghee-klc',
    name: 'Кёнхи их сургуулийн хэлний төв',
    shortName: 'Кёнхи хэлний төв',
    fullName: 'Кёнхи их сургуулийн Солонгос хэлний төв',
    city: 'Сөүл',
    district: 'Тондэмүн',
    tags: [dormTag, d4],
    tint: palette.eggshell,
    hasDorm: true,
    dormNote: '4 хүний өрөө · кампусын ойролцоо',
    installments: true,
    terms: terms('Намар'),
    fees: fees(true),
    paymentNote: '1 эсвэл 2 улирлаар',
    photos: 5,
  },
  {
    id: 'pusan-klc',
    name: 'Пусаны үндэсний их сургуулийн хэлний төв',
    shortName: 'Пусан хэлний төв',
    fullName: 'Пусаны үндэсний их сургуулийн Солонгос хэлний төв',
    city: 'Пусан',
    district: 'Кымжон',
    tags: [dormTag, d4],
    tint: palette.eggshell,
    hasDorm: true,
    dormNote: '2 хүний өрөө · кампус дотор',
    installments: false,
    terms: terms('Хавар'),
    fees: fees(true),
    paymentNote: '1 улирлаар',
    photos: 6,
  },
  {
    id: 'chungnam-klc',
    name: 'Чуннам их сургуулийн хэлний төв',
    shortName: 'Чуннам хэлний төв',
    fullName: 'Чуннам их сургуулийн Солонгос хэлний төв',
    city: 'Тэжон',
    district: 'Юсон',
    tags: [splitTag, d4],
    tint: palette.blueSoft,
    hasDorm: true,
    dormNote: '2 хүний өрөө · кампус дотор',
    installments: true,
    terms: terms('Хавар'),
    fees: fees(true),
    paymentNote: 'Улирал бүр 2 хуваан',
    photos: 3,
  },
  {
    id: 'inha-klc',
    name: 'Инха их сургуулийн хэлний төв',
    shortName: 'Инха хэлний төв',
    fullName: 'Инха их сургуулийн Солонгос хэлний төв',
    city: 'Инчон',
    district: 'Мичухол',
    tags: [d4],
    tint: palette.greenSoft,
    hasDorm: false,
    installments: false,
    terms: terms('Зун'),
    fees: fees(false),
    paymentNote: '1 улирлаар',
    photos: 4,
  },
  {
    id: 'kyungpook-klc',
    name: 'Кёнбук их сургуулийн хэлний төв',
    shortName: 'Кёнбук хэлний төв',
    fullName: 'Кёнбук их сургуулийн Солонгос хэлний төв',
    city: 'Тэгү',
    district: 'Бук',
    tags: [dormTag, d4],
    tint: palette.eggshell,
    hasDorm: true,
    dormNote: '2 хүний өрөө · кампус дотор',
    installments: false,
    terms: terms('Хавар'),
    fees: fees(true),
    paymentNote: '1 эсвэл 2 улирлаар',
    photos: 5,
  },
  {
    id: 'chonnam-klc',
    name: 'Чоннам их сургуулийн хэлний төв',
    shortName: 'Чоннам хэлний төв',
    fullName: 'Чоннам их сургуулийн Солонгос хэлний төв',
    city: 'Кванжу',
    district: 'Бук',
    tags: [splitTag, d4],
    tint: palette.purpleSoft,
    hasDorm: true,
    dormNote: '2 хүний өрөө · кампус дотор',
    installments: true,
    terms: terms('Намар'),
    fees: fees(true),
    paymentNote: 'Улирал бүр 2 хуваан',
    photos: 2,
  },
];

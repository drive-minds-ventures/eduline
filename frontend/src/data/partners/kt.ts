/**
 * KT partner offers (M42 list, M43 detail). Static content, edited here and shipped with an OTA update.
 * DEMO CONTENT: not confirmed with KT. Prices are deliberately left out ("KT сайтаас") and every offer links to
 * KT Global Shop until Eduline gives us its partner/referral link. Replace `KT_URL` and the copy then.
 */

export const KT_URL = 'https://globalshop.kt.com/global/mobile_sub.do';

export type KtOfferIcon = 'sim' | 'rental' | 'purchase';

export type KtOffer = {
  id: string;
  icon: KtOfferIcon;
  title: string;
  subtitle: string;
  popular?: boolean;
  /** Short facts on the list card. */
  pills: string[];
  /** Fact tiles on the detail screen. */
  facts: { label: string; value: string }[];
  documents: string[];
  steps: string[];
  url: string;
};

const signUpSteps = [
  'Доорх товчоор KT-ийн сайт руу орно',
  'Багцаа сонгож, бичиг баримтаа оруулна',
  'KT-д төлбөрөө төлнө',
  'SIM картаа хүлээж авна',
];

export const ktOffers: KtOffer[] = [
  {
    id: 'sim',
    icon: 'sim',
    title: 'Шинэ дугаар (SIM)',
    subtitle: 'Урьдчилсан төлбөрт эсвэл сарын багц',
    popular: true,
    pills: ['Паспортоор', '30 хоног', 'Үнэ: KT сайтаас'],
    facts: [
      { label: 'Төрөл', value: 'Урьдчилсан / сарын' },
      { label: 'Хугацаа', value: '30 хоног' },
      { label: 'Бүртгэл', value: 'Паспорт' },
      { label: 'Үнэ', value: 'KT сайтаас' },
    ],
    documents: ['Гадаад паспорт', 'Гадаадын иргэний үнэмлэх (ARC) — сарын багцад', 'Солонгос дахь хаяг'],
    steps: signUpSteps,
    url: KT_URL,
  },
  {
    id: 'rental',
    icon: 'rental',
    title: 'Утас түрээслэх',
    subtitle: 'Сургалтын хугацаандаа сараар',
    pills: ['1 сараас', 'Үнэ: KT сайтаас'],
    facts: [
      { label: 'Хугацаа', value: '1 сараас' },
      { label: 'Төлбөр', value: 'Сар бүр' },
      { label: 'Бүртгэл', value: 'Паспорт' },
      { label: 'Үнэ', value: 'KT сайтаас' },
    ],
    documents: ['Гадаад паспорт', 'Солонгос дахь хаяг'],
    steps: ['Доорх товчоор KT-ийн сайт руу орно', 'Утас, хугацаагаа сонгоно', 'KT-д төлбөрөө төлнө', 'Утсаа хүлээж авна'],
    url: KT_URL,
  },
  {
    id: 'purchase',
    icon: 'purchase',
    title: 'Утас худалдаж авах',
    subtitle: 'Хуваан төлөх нөхцөлтэй',
    pills: ['Хуваан төлөх', 'ARC шаардлагатай'],
    facts: [
      { label: 'Төлбөр', value: 'Хуваан төлөх' },
      { label: 'Гэрээ', value: 'Сарын багцтай' },
      { label: 'Бүртгэл', value: 'ARC' },
      { label: 'Үнэ', value: 'KT сайтаас' },
    ],
    documents: ['Гадаад паспорт', 'Гадаадын иргэний үнэмлэх (ARC)', 'Солонгос банкны данс'],
    steps: ['Доорх товчоор KT-ийн сайт руу орно', 'Утас, багцаа сонгоно', 'Гэрээ байгуулж, төлбөрийн нөхцлөө сонгоно', 'Утсаа хүлээж авна'],
    url: KT_URL,
  },
];

export function getKtOffer(id: string | undefined) {
  return ktOffers.find((o) => o.id === id);
}

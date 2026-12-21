// Words for Settings → Prices: the D2 registration fee our app puts on a deal at 4.1 (CRM_CONTRACTS).
import { useT } from './i18n';

interface PriceText {
  nav: string; intro: string; korea: string; mongolia: string; language: string; academy: string;
  halfNote: string; mnNote: string; languageNote: string; academyNote: string; classType: string;
  find: string; school: string; program: string; feeType: string; fee: string; pays: string; discount: string; anyProgram: string;
  free: string; changedBy: (who: string, when: string) => string;
  add: string; addTitle: string; editTitle: string; pickSchool: string;
  save: string; cancel: string; remove: string; removeConfirm: (school: string) => string;
  saved: string; added: string; removed: string; empty: string; noMatch: string;
}

const mn: PriceText = {
  nav: 'Үнэ',
  intro: 'Сурагчийг 4.1 гэрээ шатанд оруулахад гэрээнд орох бүртгэлийн хураамж. Энд солисон үнэ дараагийн гэрээнээс мөрдөгдөнө.',
  korea: 'Солонгос', mongolia: 'Монгол', language: 'Хэлний бэлтгэл', academy: 'Сургалт',
  halfNote: 'Хэд хэдэн төлбөртэй сургууль сонговол эхнийх нь бүтэн, дараагийнх нь хагас үнээр бодогдоно.',
  mnNote: 'Хураамжийн төрлөөр бодогдоно. Хөнгөлөлт нь үнээс хасагдах хувь.',
  languageNote: 'Хураамжийн төрлөөр бодогдоно. Гэрээнд урамшуулалтай бол сурагчийн урамшууллын хувь хасагдана, үгүй бол энд байгаа хөнгөлөлт.',
  academyNote: 'Сурагчийг «Төлбөр нэхэмжлэх» шатанд оруулахад гэрээнд орох ангийн нэг сарын төлбөр. Ангийн төрлөөр бодогдоно.', classType: 'Ангийн төрөл',
  find: 'Сургууль хайх', school: 'Сургууль', program: 'Хөтөлбөр', feeType: 'Хураамжийн төрөл', fee: 'Хураамж', pays: 'Төлөх дүн',
  discount: 'Хөнгөлөлт (%)', anyProgram: 'Бүх хөтөлбөр', free: 'Үнэгүй',
  changedBy: (who, when) => `${who} · ${when}`,
  add: 'Сургууль нэмэх', addTitle: 'Сургуулийн үнэ нэмэх', editTitle: 'Үнэ солих', pickSchool: 'Сургууль сонгоно уу',
  save: 'Хадгалах', cancel: 'Болих', remove: 'Хасах',
  removeConfirm: (s) => `${s}-ийн үнийг хасах уу? Энэ сургууль гэрээнд хураамжгүй орно.`,
  saved: 'Үнэ хадгалагдлаа', added: 'Нэмэгдлээ', removed: 'Хасагдлаа',
  empty: 'Үнэ алга.', noMatch: 'Ийм сургууль алга.',
};

const en: PriceText = {
  nav: 'Prices',
  intro: 'The registration fee that goes into the contract when a student moves to 4.1. A change here applies from the next contract.',
  korea: 'Korea', mongolia: 'Mongolia', language: 'Language course', academy: 'Academy',
  halfNote: 'With several paid schools, the first costs the full fee and every later one half.',
  mnNote: 'Charged by fee type. The discount is the % taken off the price.',
  languageNote: "Charged by fee type. A student with a discount (Урамшуулал) gets their own %; otherwise the discount here applies.",
  academyNote: 'The class fee for one month that goes into the contract when a student moves to «Төлбөр нэхэмжлэх». Charged by class type.', classType: 'Class type',
  find: 'Find a school', school: 'School', program: 'Program', feeType: 'Fee type', fee: 'Fee', pays: 'Student pays',
  discount: 'Discount (%)', anyProgram: 'Any program', free: 'Free',
  changedBy: (who, when) => `${who} · ${when}`,
  add: 'Add a school', addTitle: 'Add a school price', editTitle: 'Change price', pickSchool: 'Pick a school',
  save: 'Save', cancel: 'Cancel', remove: 'Remove',
  removeConfirm: (s) => `Remove the price of ${s}? This school then adds no fee to the contract.`,
  saved: 'Price saved', added: 'Added', removed: 'Removed',
  empty: 'No prices.', noMatch: 'No school matches.',
};

const ko: PriceText = {
  nav: '가격',
  intro: '학생이 4.1 계약 단계로 넘어갈 때 계약서에 들어가는 등록비입니다. 변경은 다음 계약부터 적용됩니다.',
  korea: '한국', mongolia: '몽골', language: '어학 과정', academy: '학원',
  halfNote: '유료 학교를 여러 곳 선택하면 첫 학교는 전액, 이후 학교는 반액입니다.',
  mnNote: '등록비 유형별로 계산합니다. 할인은 가격에서 빼는 %입니다.',
  languageNote: '등록비 유형별로 계산합니다. 학생에게 할인(Урамшуулал)이 있으면 그 %가, 없으면 여기 할인이 적용됩니다.',
  academyNote: '학생이 «Төлбөр нэхэмжлэх» 단계로 넘어갈 때 계약서에 들어가는 한 달 수강료입니다. 반 유형별로 계산합니다.', classType: '반 유형',
  find: '학교 찾기', school: '학교', program: '과정', feeType: '등록비 유형', fee: '등록비', pays: '납부액',
  discount: '할인 (%)', anyProgram: '모든 과정', free: '무료',
  changedBy: (who, when) => `${who} · ${when}`,
  add: '학교 추가', addTitle: '학교 가격 추가', editTitle: '가격 변경', pickSchool: '학교를 선택하세요',
  save: '저장', cancel: '취소', remove: '삭제',
  removeConfirm: (s) => `${s}의 가격을 삭제할까요? 이 학교는 계약서에 등록비 없이 들어갑니다.`,
  saved: '저장했습니다', added: '추가했습니다', removed: '삭제했습니다',
  empty: '가격이 없습니다.', noMatch: '해당 학교가 없습니다.',
};

const ALL = { mn, en, ko };
export const usePrices = () => ALL[useT().lang];

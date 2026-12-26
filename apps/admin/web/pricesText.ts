// Words for Settings → Prices: the D2 registration fee our app puts on a deal at 4.1 (CRM_CONTRACTS).
import { useT } from './i18n';

interface PriceText {
  nav: string; intro: string; korea: string; mongolia: string; language: string; academy: string;
  halfNote: string; mnNote: string; languageNote: string; academyNote: string; classType: string;
  feeType: string; fee: string; pays: string; discount: string;
  free: string; changedBy: (who: string, when: string) => string;
  editTitle: string;
  save: string; cancel: string;
  saved: string; empty: string;
  regFee: string; agencyFee: string; packageName: string; fromNow: string;
  agencyWhenMn: string; agencyWhenD4: string; contractSays: (v: string) => string;
}

const mn: PriceText = {
  nav: 'Үнэ',
  intro: 'Сурагчийн бидэнд төлөх үнэ. Энд солисон үнэ дараагийн гэрээнээс мөрдөгдөнө.',
  korea: 'D2 Солонгос', mongolia: 'D2 Монгол', language: 'D4 Хэлний бэлтгэл', academy: 'Сургалтын төв',
  halfNote: 'Эхний үнэгүй сургууль 0₩, дараагийн үнэгүй сургууль бүр нэмэгдэнэ. Бүтэн үнэтэй сургуулийн хоёр дахиас нь хөнгөлнө. Дунд багцын сургуульд хөнгөлөлтгүй. Багийн хүснэгт, гэрээ хоёр ижил бодогдоно.',
  mnNote: 'Хураамжийн төрлөөр бодогдоно. Хөнгөлөлт нь үнээс хасагдах хувь. Сурагчид урамшууллын хувь бичсэн бол энэ хоёрын их нь хасагдана.',
  languageNote: 'Хураамжийн төрлөөр бодогдоно. Сурагчид урамшууллын хувь бичсэн бол энэ хоёрын их нь хасагдана.',
  academyNote: 'Сурагчийг «Төлбөр нэхэмжлэх» шатанд оруулахад гэрээнд орох ангийн нэг сарын төлбөр. Ангийн төрлөөр бодогдоно.', classType: 'Ангийн төрөл',
  feeType: 'Хураамжийн төрөл', fee: 'Хураамж', pays: 'Төлөх дүн',
  discount: 'Хөнгөлөлт (%)', free: 'Үнэгүй',
  changedBy: (who, when) => `${who} · ${when}`,
  editTitle: 'Үнэ солих',
  save: 'Хадгалах', cancel: 'Болих',
  saved: 'Үнэ хадгалагдлаа',
  empty: 'Үнэ алга.',
  regFee: 'Бүртгэлийн хураамж', agencyFee: 'Зуучлалын төлбөр', packageName: 'Багцын нэр',
  fromNow: 'Шинэ үнэ одооноос үйлчилнэ. Гэрээгээ хийсэн сурагчийн үнэ хэвээр үлдэнэ.',
  agencyWhenMn: 'Сургуульд тэнцсэнээс хойш төлнө (гэрээний 2.3). Хэд хэдэн сургуульд тэнцсэн ч нэг удаа.', agencyWhenD4: 'Визний код эсвэл урилга ирснээс хойш төлнө (гэрээний 3.2).',
  contractSays: (v) => `Гэрээний загварт ${v} гэж бичсэн хэвээр. Үнийг солихоос өмнө гэрээний загвараа солиулна уу.`,
};

const en: PriceText = {
  nav: 'Prices',
  intro: 'What students pay us. A change here applies from the next contract.',
  korea: 'D2 Korea', mongolia: 'D2 Mongolia', language: 'D4 language course', academy: 'Academy',
  halfNote: "The first free school costs ₩0 and each further one adds a little. Full-fee schools cost less from the second one on. Schools on the middle package get no discount. The team's sheet and the contract work it out the same way.",
  mnNote: 'Charged by fee type. The discount is the % taken off the price; a student with their own discount gets the larger of the two.',
  languageNote: "Charged by fee type. A student with their own discount gets the larger of the two.",
  academyNote: 'The class fee for one month that goes into the contract when a student moves to «Төлбөр нэхэмжлэх». Charged by class type.', classType: 'Class type',
  feeType: 'Fee type', fee: 'Fee', pays: 'Student pays',
  discount: 'Discount (%)', free: 'Free',
  changedBy: (who, when) => `${who} · ${when}`,
  editTitle: 'Change price',
  save: 'Save', cancel: 'Cancel',
  saved: 'Price saved',
  empty: 'No prices.',
  regFee: 'Registration fee', agencyFee: 'Agency fee', packageName: 'Package name',
  fromNow: 'The new price applies from now on. Students who already have a contract keep theirs.',
  agencyWhenMn: 'Due after a school accepts the student (contract 2.3), once however many schools accept.', agencyWhenD4: 'Due after the visa code or invitation comes (contract 3.2).',
  contractSays: (v) => `The contract template still says ${v}. Have the template changed before you change this price.`,
};

const ko: PriceText = {
  nav: '가격',
  intro: '학생이 우리에게 내는 금액입니다. 변경은 다음 계약부터 적용됩니다.',
  korea: 'D2 한국', mongolia: 'D2 몽골', language: 'D4 어학 과정', academy: '학원',
  halfNote: '첫 무료 학교는 0원이고 이후 무료 학교마다 금액이 더해집니다. 전액 학교는 두 번째부터 할인됩니다. 중간 패키지 학교는 할인이 없습니다. 팀 시트와 계약서는 같은 방식으로 계산됩니다.',
  mnNote: '등록비 유형별로 계산합니다. 할인은 가격에서 빼는 %이며, 학생 할인이 있으면 둘 중 큰 쪽이 적용됩니다.',
  languageNote: '등록비 유형별로 계산합니다. 학생 할인이 있으면 둘 중 큰 쪽이 적용됩니다.',
  academyNote: '학생이 «Төлбөр нэхэмжлэх» 단계로 넘어갈 때 계약서에 들어가는 한 달 수강료입니다. 반 유형별로 계산합니다.', classType: '반 유형',
  feeType: '등록비 유형', fee: '등록비', pays: '납부액',
  discount: '할인 (%)', free: '무료',
  changedBy: (who, when) => `${who} · ${when}`,
  editTitle: '가격 변경',
  save: '저장', cancel: '취소',
  saved: '저장했습니다',
  empty: '가격이 없습니다.',
  regFee: '등록비', agencyFee: '중개 수수료', packageName: '패키지 이름',
  fromNow: '새 가격은 지금부터 적용됩니다. 이미 계약한 학생의 가격은 그대로입니다.',
  agencyWhenMn: '학교 합격 후 납부합니다(계약서 2.3). 여러 학교에 합격해도 한 번만 냅니다.', agencyWhenD4: '비자 코드 또는 초청장이 온 뒤 납부합니다(계약서 3.2).',
  contractSays: (v) => `계약서 양식에는 여전히 ${v}로 되어 있습니다. 가격을 바꾸기 전에 양식을 먼저 바꾸세요.`,
};

const ALL = { mn, en, ko };
export const usePrices = () => ALL[useT().lang];

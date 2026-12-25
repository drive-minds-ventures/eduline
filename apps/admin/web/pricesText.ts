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
  rulesTitle: string; schoolPrices: string; regFee: string; agencyFee: string; packageName: string; fromNow: string; zeroIsFree: string;
  missing: (n: number) => string; missingHint: string; inSheet: (v: string) => string; addPrice: string;
  agencyWhenMn: string; agencyWhenD4: string; contractSays: (v: string) => string;
}

const mn: PriceText = {
  nav: 'Үнэ',
  intro: 'Сурагчийн бидэнд төлөх үнэ. Энд солисон үнэ дараагийн гэрээнээс мөрдөгдөнө.',
  korea: 'D2 Солонгос', mongolia: 'D2 Монгол', language: 'D4 Хэлний бэлтгэл', academy: 'Сургалтын төв',
  halfNote: 'Эхний үнэгүй сургууль 0₩, дараагийн үнэгүй сургууль бүр нэмэгдэнэ. Бүтэн үнэтэй сургуулийн хоёр дахиас нь хөнгөлнө. ₩100,000-ын сургуульд хөнгөлөлтгүй. Багийн хүснэгт, гэрээ хоёр ижил бодогдоно.',
  mnNote: 'Хураамжийн төрлөөр бодогдоно. Хөнгөлөлт нь үнээс хасагдах хувь. Сурагчид урамшууллын хувь бичсэн бол энэ хоёрын их нь хасагдана.',
  languageNote: 'Хураамжийн төрлөөр бодогдоно. Сурагчид урамшууллын хувь бичсэн бол энэ хоёрын их нь хасагдана.',
  academyNote: 'Сурагчийг «Төлбөр нэхэмжлэх» шатанд оруулахад гэрээнд орох ангийн нэг сарын төлбөр. Ангийн төрлөөр бодогдоно.', classType: 'Ангийн төрөл',
  find: 'Сургууль хайх', school: 'Сургууль', program: 'Хөтөлбөр', feeType: 'Хураамжийн төрөл', fee: 'Хураамж', pays: 'Төлөх дүн',
  discount: 'Хөнгөлөлт (%)', anyProgram: 'Бүх хөтөлбөр', free: 'Үнэгүй',
  changedBy: (who, when) => `${who} · ${when}`,
  add: 'Сургууль нэмэх', addTitle: 'Сургуулийн үнэ нэмэх', editTitle: 'Үнэ солих', pickSchool: 'Сургууль сонгоно уу',
  save: 'Хадгалах', cancel: 'Болих', remove: 'Хасах',
  removeConfirm: (s) => `${s}-ийн үнийг хасах уу? Үнэгүй болохгүй: гэрээнд «жагсаалтад байхгүй сургууль»-ийн үнэ орно.`,
  saved: 'Үнэ хадгалагдлаа', added: 'Нэмэгдлээ', removed: 'Хасагдлаа',
  empty: 'Үнэ алга.', noMatch: 'Ийм сургууль алга.',
  rulesTitle: 'Хураамжийн дүрэм', schoolPrices: 'Сургуулийн үнэ', regFee: 'Бүртгэлийн хураамж', agencyFee: 'Зуучлалын төлбөр', packageName: 'Багцын нэр',
  fromNow: 'Шинэ үнэ одооноос үйлчилнэ. Гэрээгээ хийсэн сурагчийн үнэ хэвээр үлдэнэ.', zeroIsFree: '0 гэж бичвэл үнэгүй сургууль болно.',
  missing: (n) => `Үнэ нь ороогүй ${n} хөтөлбөр`, missingHint: 'Үнэ оруулах хүртэл гэрээнд дээрх «жагсаалтад байхгүй сургууль»-ийн үнэ орно. Үнэгүй сургууль бол 0 гэж нэмнэ үү.', inSheet: (v) => `Багийн хүснэгтэд ${v}`, addPrice: 'Үнэ нэмэх',
  agencyWhenMn: 'Сургуульд тэнцсэнээс хойш төлнө (гэрээний 2.3). Хэд хэдэн сургуульд тэнцсэн ч нэг удаа.', agencyWhenD4: 'Визний код эсвэл урилга ирснээс хойш төлнө (гэрээний 3.2).',
  contractSays: (v) => `Гэрээний загварт ${v} гэж бичсэн хэвээр. Үнийг солихоос өмнө гэрээний загвараа солиулна уу.`,
};

const en: PriceText = {
  nav: 'Prices',
  intro: 'What students pay us. A change here applies from the next contract.',
  korea: 'D2 Korea', mongolia: 'D2 Mongolia', language: 'D4 language course', academy: 'Academy',
  halfNote: "The first free school costs ₩0 and each further one adds a little. Full-fee schools cost less from the second one on. ₩100,000 schools get no discount. The team's sheet and the contract work it out the same way.",
  mnNote: 'Charged by fee type. The discount is the % taken off the price; a student with their own discount gets the larger of the two.',
  languageNote: "Charged by fee type. A student with their own discount gets the larger of the two.",
  academyNote: 'The class fee for one month that goes into the contract when a student moves to «Төлбөр нэхэмжлэх». Charged by class type.', classType: 'Class type',
  find: 'Find a school', school: 'School', program: 'Program', feeType: 'Fee type', fee: 'Fee', pays: 'Student pays',
  discount: 'Discount (%)', anyProgram: 'Any program', free: 'Free',
  changedBy: (who, when) => `${who} · ${when}`,
  add: 'Add a school', addTitle: 'Add a school price', editTitle: 'Change price', pickSchool: 'Pick a school',
  save: 'Save', cancel: 'Cancel', remove: 'Remove',
  removeConfirm: (s) => `Remove the price of ${s}? It does not become free: the contract then takes the price for a school that is not in the list.`,
  saved: 'Price saved', added: 'Added', removed: 'Removed',
  empty: 'No prices.', noMatch: 'No school matches.',
  rulesTitle: 'Fee rules', schoolPrices: 'School prices', regFee: 'Registration fee', agencyFee: 'Agency fee', packageName: 'Package name',
  fromNow: 'The new price applies from now on. Students who already have a contract keep theirs.', zeroIsFree: 'Write 0 for a free school.',
  missing: (n) => `${n} programmes without a price`, missingHint: 'Until you add one, the contract takes the price for a school that is not in the list. Add a free school as 0.', inSheet: (v) => `${v} in the team's sheet`, addPrice: 'Add price',
  agencyWhenMn: 'Due after a school accepts the student (contract 2.3), once however many schools accept.', agencyWhenD4: 'Due after the visa code or invitation comes (contract 3.2).',
  contractSays: (v) => `The contract template still says ${v}. Have the template changed before you change this price.`,
};

const ko: PriceText = {
  nav: '가격',
  intro: '학생이 우리에게 내는 금액입니다. 변경은 다음 계약부터 적용됩니다.',
  korea: 'D2 한국', mongolia: 'D2 몽골', language: 'D4 어학 과정', academy: '학원',
  halfNote: '첫 무료 학교는 0원이고 이후 무료 학교마다 금액이 더해집니다. 전액 학교는 두 번째부터 할인됩니다. 10만원 학교는 할인이 없습니다. 팀 시트와 계약서는 같은 방식으로 계산됩니다.',
  mnNote: '등록비 유형별로 계산합니다. 할인은 가격에서 빼는 %이며, 학생 할인이 있으면 둘 중 큰 쪽이 적용됩니다.',
  languageNote: '등록비 유형별로 계산합니다. 학생 할인이 있으면 둘 중 큰 쪽이 적용됩니다.',
  academyNote: '학생이 «Төлбөр нэхэмжлэх» 단계로 넘어갈 때 계약서에 들어가는 한 달 수강료입니다. 반 유형별로 계산합니다.', classType: '반 유형',
  find: '학교 찾기', school: '학교', program: '과정', feeType: '등록비 유형', fee: '등록비', pays: '납부액',
  discount: '할인 (%)', anyProgram: '모든 과정', free: '무료',
  changedBy: (who, when) => `${who} · ${when}`,
  add: '학교 추가', addTitle: '학교 가격 추가', editTitle: '가격 변경', pickSchool: '학교를 선택하세요',
  save: '저장', cancel: '취소', remove: '삭제',
  removeConfirm: (s) => `${s}의 가격을 삭제할까요? 무료가 되지 않습니다. 계약서에는 «목록에 없는 학교» 가격이 들어갑니다.`,
  saved: '저장했습니다', added: '추가했습니다', removed: '삭제했습니다',
  empty: '가격이 없습니다.', noMatch: '해당 학교가 없습니다.',
  rulesTitle: '등록비 규칙', schoolPrices: '학교별 가격', regFee: '등록비', agencyFee: '중개 수수료', packageName: '패키지 이름',
  fromNow: '새 가격은 지금부터 적용됩니다. 이미 계약한 학생의 가격은 그대로입니다.', zeroIsFree: '무료 학교는 0으로 적습니다.',
  missing: (n) => `가격이 없는 과정 ${n}개`, missingHint: '가격을 추가하기 전까지 계약서에는 «목록에 없는 학교» 가격이 들어갑니다. 무료 학교는 0으로 추가하세요.', inSheet: (v) => `팀 시트: ${v}`, addPrice: '가격 추가',
  agencyWhenMn: '학교 합격 후 납부합니다(계약서 2.3). 여러 학교에 합격해도 한 번만 냅니다.', agencyWhenD4: '비자 코드 또는 초청장이 온 뒤 납부합니다(계약서 3.2).',
  contractSays: (v) => `계약서 양식에는 여전히 ${v}로 되어 있습니다. 가격을 바꾸기 전에 양식을 먼저 바꾸세요.`,
};

const ALL = { mn, en, ko };
export const usePrices = () => ALL[useT().lang];

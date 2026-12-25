// Words for the discount on a contract (components/Discount.tsx): open for events, closed the rest of the time.
import { useT } from './i18n';

interface DiscountText {
  title: string; none: string; open: string; openUntil: (day: string) => string; closed: string; whyClosed: string; manager: string; late: string; replaces: string;
  save: string; edit: string; change: string; on: string; off: string; ends: string; endsHint: string; today: string; noEnd: string; effect: string;
}

const mn: DiscountText = {
  title: 'Хөнгөлөлт', none: 'Хөнгөлөлтгүй', open: 'Нээлттэй', openUntil: (d) => `${d} хүртэл нээлттэй`, closed: 'Хаалттай',
  whyClosed: 'Хөнгөлөлт бичих талбар одоо хаалттай. Багийн менежер урамшууллын үед нээнэ.', manager: 'Зөвлөхүүдэд хаалттай. Та бичиж болно.',
  late: 'Гэрээ хийгдсэн тул дүн өөрчлөгдөхгүй.', replaces: '0-100 хувь. Гэрээний хураамжаас хасагдана.',
  save: 'Хадгалах', edit: 'Хувь бичих', change: 'Нээх, хаах', on: 'Нээлттэй', off: 'Хаалттай', ends: 'Сүүлийн өдөр', endsHint: 'Энэ өдөр дуусаад өөрөө хаагдана. Хоосон бол та хаах хүртэл нээлттэй.',
  today: 'Зөвхөн өнөөдөр', noEnd: 'Дуусах өдөргүй', effect: 'Багийн зөвлөх бүр гэрээ хийхээс өмнө 0-100 хүртэл дурын хувь бичиж чадна.',
};
const en: DiscountText = {
  title: 'Discount', none: 'No discount', open: 'Open', openUntil: (d) => `Open until ${d}`, closed: 'Closed',
  whyClosed: 'Discounts are closed right now. The team’s manager opens them for a promotion.', manager: 'Closed for consultants. You can still type one.',
  late: 'The contract is made, so its amount won’t change.', replaces: '0-100%. It comes off the fee on the contract.',
  save: 'Save', edit: 'Set a percentage', change: 'Open or close', on: 'Open', off: 'Closed', ends: 'Last day', endsHint: 'It closes by itself after this day. Leave it empty to keep it open until you close it.',
  today: 'Today only', noEnd: 'No end date', effect: 'Every consultant of the team can type any percentage from 0 to 100 before the contract is made.',
};
const ko: DiscountText = {
  title: '할인', none: '할인 없음', open: '열림', openUntil: (d) => `${d}까지 열림`, closed: '닫힘',
  whyClosed: '지금은 할인을 입력할 수 없습니다. 팀 매니저가 프로모션 기간에 엽니다.', manager: '상담사에게는 닫혀 있습니다. 매니저는 입력할 수 있습니다.',
  late: '계약서가 이미 작성되어 금액은 바뀌지 않습니다.', replaces: '0-100%. 계약서의 수수료에서 차감됩니다.',
  save: '저장', edit: '할인율 입력', change: '열기 / 닫기', on: '열림', off: '닫힘', ends: '마지막 날', endsHint: '이 날이 지나면 자동으로 닫힙니다. 비워 두면 직접 닫을 때까지 열려 있습니다.',
  today: '오늘만', noEnd: '종료일 없음', effect: '팀의 모든 상담사가 계약 전에 0~100% 사이의 할인율을 입력할 수 있습니다.',
};
const words = { mn, en, ko };
export const discountWords = (lang: string) => words[lang as keyof typeof words] ?? en;
export const useDiscountText = () => discountWords(useT().lang);

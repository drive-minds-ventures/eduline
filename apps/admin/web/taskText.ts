// What the consultant does to bring a student into a stage, in plain words, for the card's "Одоо хийх" headline.
// Keyed by the stage the student moves INTO (stages.csv ids). A stage without a line here shows its Bitrix24 name.
// D2 Mongolia (1046), D4 (1042) and D2 Korea (1050) only; the academy works in classes.
import { useT } from './i18n';

type Line = { mn: string; en: string; ko: string };
const L = (mn: string, en: string, ko: string): Line => ({ mn, en, ko });

const DOCS = L('Материал бүрдүүлж эхлэх', 'Start collecting the documents', '서류 준비 시작');
const ONLINE_INFO = L('Онлайн бүртгэлийн мэдээллийг цуглуулах', 'Collect the details for the online application', '온라인 지원 정보 수집');
const ONLINE = L('Сургуулийн онлайн бүртгэлийг хийх', 'Submit the school’s online application', '학교 온라인 지원서 제출');
const INTERVIEW = L('Ярилцлагад бэлдэж оруулах', 'Prepare the student for the interview', '면접 준비 및 응시');
const ANSWER = L('Ярилцлага дууссаныг тэмдэглэх', 'Mark the interview as done', '면접 완료 표시');
const ACCEPTED = L('Тэнцсэн хариуг бүртгэх', 'Record the acceptance', '합격 결과 기록');
const TUITION = L('Сургалтын төлбөрийг төлүүлэх', 'Get the tuition paid', '등록금 납부 진행');
const DORM = L('Дотуур байранд бүртгүүлэх', 'Register the student for the dorm', '기숙사 신청');
const VISA = L('Визийн мэдүүлэг өгөх', 'File the visa application', '비자 신청');
const PROPERTY = L('Үл хөдлөхийн гэрээг эхлүүлэх', 'Start the property contract', '부동산 계약 시작');

const TASKS: Record<string, Line> = {
  // D2 Mongolia · 1. Сургууль
  'DT1046_25:UC_DGBEVJ': DOCS,
  'DT1046_25:PREPARATION': ONLINE_INFO,
  'DT1046_25:UC_67QD00': ONLINE,
  'DT1046_25:UC_D3WEKG': L('Материалыг сургууль руу шуудангаар илгээх', 'Post the documents to the school', '학교로 서류 우편 발송'),
  'DT1046_25:CLIENT': INTERVIEW,
  'DT1046_25:UC_EP0QW9': ANSWER,
  'DT1046_25:UC_1NFBPZ': ACCEPTED,
  'DT1046_25:UC_N5RWDO': TUITION,
  'DT1046_25:UC_BKCXGD': L('Soongsil-ийн үл хөдлөхийн гэрээ хийх', 'Arrange Soongsil’s property contract', '숭실대 부동산 계약 진행'),
  'DT1046_25:UC_3V444Z': DORM,
  // D2 Mongolia · 2. Виз
  'DT1046_31:UC_N7DNTQ': VISA,
  'DT1046_31:PREPARATION': L('Виз гарсныг тэмдэглэж, зуучлалын төлбөр авах', 'Record the visa and collect the agency fee', '비자 발급 기록 및 수수료 수납'),
  'DT1046_31:UC_1U747V': L('Тийз захиалж, хилээр гарах зөвлөгөө өгөх', 'Book the ticket and brief the student for departure', '항공권 예약 및 출국 안내'),
  // D4 · 1. Сургууль
  'DT1042_19:UC_RSS1BZ': DOCS,
  'DT1042_19:PREPARATION': ONLINE,
  'DT1042_19:CLIENT': INTERVIEW,
  'DT1042_19:UC_T9JOE9': ANSWER,
  'DT1042_19:UC_4C7R12': ACCEPTED,
  'DT1042_19:UC_SA20MK': TUITION,
  'DT1042_19:UC_JJ0W19': PROPERTY,
  'DT1042_19:UC_IVPHZN': L('Үл хөдлөхийн гэрээг Сайн цахимаар хийх', 'Do the property contract online (Sain)', '부동산 계약 온라인 진행'),
  'DT1042_19:UC_0CK6X6': DORM,
  'DT1042_19:UC_0NQF10': L('Түвшин тогтоох шалгалтад оруулах', 'Book the placement test', '레벨 테스트 응시'),
  'DT1042_19:UC_C8L9ZE': L('Дотуур байрны төлбөрийг төлүүлэх', 'Get the dorm fee paid', '기숙사비 납부 진행'),
  // D4 · 2. Виз
  'DT1042_21:UC_41LF8J': PROPERTY,
  'DT1042_21:CLIENT': L('Цаасан үл хөдлөхийн гэрээ хийх', 'Do the paper property contract', '서면 부동산 계약 진행'),
  'DT1042_21:PREPARATION': L('Зуучлалын хөлс авах', 'Collect the agency fee', '수수료 수납'),
  'DT1042_21:UC_DKSYXZ': VISA,
  'DT1042_21:UC_PPYECO': L('Онгоцны тийз захиалах', 'Book the flight', '항공권 예약'),
  // D4 · 3. Солонгос явах
  'DT1042_41:UC_605N4R': L('Хилээр гарах зөвлөгөө өгөх', 'Brief the student for departure', '출국 안내'),
  'DT1042_41:CLIENT': L('Сим карт холбох', 'Connect the SIM card', '유심 개통'),
  'DT1042_41:NEW': L('Тосох үйлчилгээ зохион байгуулах', 'Arrange the airport pickup', '공항 픽업 준비'),
  // D2 Korea · 2. Солонгос
  'DT1050_27:UC_LCDFHV': ONLINE_INFO,
  'DT1050_27:PREPARATION': ONLINE,
  'DT1050_27:CLIENT': INTERVIEW,
  'DT1050_27:UC_O5ALGL': L('Шалгалтад бэлдэж оруулах', 'Prepare the student for the exam', '시험 준비 및 응시'),
  'DT1050_27:UC_658QFR': L('Ярилцлага, шалгалт дууссаныг тэмдэглэх', 'Mark the interview or exam as done', '면접·시험 완료 표시'),
  'DT1050_27:UC_ME3XE2': ACCEPTED,
  // D2 Korea · 1. Монгол (documents from Mongolia)
  'DT1050_33:UC_0E6F5U': L('Дутуу материалыг тэмдэглэх', 'Mark the documents as incomplete', '서류 미비 표시'),
  'DT1050_33:UC_T0Q802': L('Материал бүрэн болсныг тэмдэглэх', 'Mark the documents as complete', '서류 완비 표시'),
  'DT1050_33:UC_XU3GY2': L('Материалыг Солонгос руу явуулахад бэлдэх', 'Get the documents ready to send to Korea', '한국 발송 준비'),
  // D2 Korea · 3. Сонгосон сургууль
  'DT1050_35:CLIENT': L('Визийн ангилал өөрчлөх', 'Change the visa category', '비자 변경'),
};

/** The plain-words task for moving into `stageId`, or undefined when there is none (show the stage name then). */
export function useTask() {
  const { lang } = useT();
  return (stageId: string | undefined) => (stageId && TASKS[stageId] ? TASKS[stageId][lang] : undefined);
}

/** Stages where the student waits on the school or another team, not on the consultant. */
export const isWaitStage = (name: string) => /ХҮЛЭЭ/i.test(name);

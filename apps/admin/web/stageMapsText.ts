// Words for Settings → Stages: which Bitrix24 stage means what in the student app.
import { useT } from './i18n';

interface StageMapsText {
  nav: string; intro: string; problems: (n: number) => string;
  korea: string; mongolia: string; language: string;
  consult: string; consultHint: string; contract: string; contractHint: string; contractNote: string;
  students: (n: number) => string; gone: string;
  consultFallback: (name: string) => string; consultNone: string; contractFallback: (name: string) => string; contractNone: string;
  order: string; save: string; cancel: string; saved: string; changedBy: (who: string, when: string) => string;
  confirmTitle: string; confirmNow: string;
  opens: (n: number) => string; closes: (n: number) => string; nobody: string; unknown: string;
}

const mn: StageMapsText = {
  nav: 'Шат',
  intro: 'Bitrix24-ийн аль шат аппад юу гэсэн үг болохыг эндээс сонгоно. Багийнхан Bitrix24-д шат сольсон бол шинэ шатыг нь энд сонгоорой. Шатын нэр өөрчлөгдвөл апп өөрөө шинэчилнэ.',
  problems: (n) => `${n} хөтөлбөрийн сонгосон шат Bitrix24-д алга`,
  korea: 'Солонгос', mongolia: 'Монгол', language: 'Хэлний бэлтгэл',
  consult: 'Зөвлөгөө эхлэх шат', consultHint: 'Сурагч энэ шатанд ороход зөвлөх нь ажиллаж эхэлснийг апп мэдэгдлээр хэлнэ.',
  contract: 'Гэрээ нээгдэх шат', contractHint: 'Энэ шатнаас эхлээд сурагч гэрээгээ аппаас уншиж, гарын үсэг зурна.',
  contractNote: 'Энд зөвхөн аппад гэрээ нээгдэх үе солигдоно. Гэрээний файл, и-мэйл, төлбөрийн нэхэмжлэх үүсэх шат солигдохгүй тул гэрээний шатыг солих бол хөгжүүлэгчид бас хэлээрэй.',
  students: (n) => `${n} сурагч`, gone: 'Bitrix24-д алга болсон шат',
  consultFallback: (s) => `Сонгосон шат Bitrix24-д алга. Апп түр «${s}» шатаар ажиллаж байна. Шинэ шатыг сонгоно уу.`,
  consultNone: 'Сонгосон шат Bitrix24-д алга. Зөвлөгөө эхлэхэд сурагчид мэдэгдэл очихгүй байна. Шинэ шатыг сонгоно уу.',
  contractFallback: (s) => `Сонгосон шат Bitrix24-д алга. Гэрээ түр «${s}» шатнаас нээгдэж байна. Шинэ шатыг сонгоно уу.`,
  contractNone: 'Сонгосон шат Bitrix24-д алга. Энэ хөтөлбөрийн хэн ч аппаас гэрээ байгуулж чадахгүй байна. Шинэ шатыг сонгоно уу.',
  order: 'Гэрээ нээгдэх шат нь зөвлөгөө эхлэх шатны дараа байх ёстой.',
  save: 'Хадгалах', cancel: 'Болих', saved: 'Хадгаллаа', changedBy: (who, when) => `Сүүлд: ${who} · ${when}`,
  confirmTitle: 'Аппад шууд өөрчлөгдөнө', confirmNow: 'Одоо апптай сурагчдаас:',
  opens: (n) => `${n} сурагчид гэрээ нээгдэнэ.`, closes: (n) => `${n} сурагчид гэрээ хаагдана.`,
  nobody: 'Одоо байгаа сурагчдын гэрээнд өөрчлөлт орохгүй.', unknown: 'Хэдэн сурагчид нөлөөлөхийг одоо тоолох боломжгүй.',
};

const en: StageMapsText = {
  nav: 'Stages',
  intro: 'Choose which Bitrix24 stage means what in the app. When the team replaces a stage in Bitrix24, pick the new one here. A renamed stage needs nothing: the app follows the name.',
  problems: (n) => `${n} program(s) use a stage that is gone from Bitrix24`,
  korea: 'Korea', mongolia: 'Mongolia', language: 'Language course',
  consult: 'Consultation starts at', consultHint: 'When a student reaches this stage, the app sends them the notification for it.',
  contract: 'Contract opens at', contractHint: 'From this stage on the student reads and signs the contract in the app.',
  contractNote: 'This only changes when the contract opens in the app. The stage where the contract file, e-mail and invoice are made stays the same, so tell a developer too if you replace the contract stage.',
  students: (n) => `${n} student${n === 1 ? '' : 's'}`, gone: 'A stage that is gone from Bitrix24',
  consultFallback: (s) => `The chosen stage is gone from Bitrix24. For now the app goes by "${s}". Pick the new stage.`,
  consultNone: 'The chosen stage is gone from Bitrix24. Students get no notification when the consultation starts. Pick the new stage.',
  contractFallback: (s) => `The chosen stage is gone from Bitrix24. For now contracts open at "${s}". Pick the new stage.`,
  contractNone: 'The chosen stage is gone from Bitrix24. Nobody in this program can sign a contract in the app. Pick the new stage.',
  order: 'The contract has to open after the consultation starts.',
  save: 'Save', cancel: 'Cancel', saved: 'Saved', changedBy: (who, when) => `Last changed: ${who} · ${when}`,
  confirmTitle: 'The app changes right away', confirmNow: 'Of the students with the app now:',
  opens: (n) => `The contract opens for ${n}.`, closes: (n) => `The contract closes for ${n}.`,
  nobody: "No current student's contract opens or closes.", unknown: "Can't count the students this touches right now.",
};

const ko: StageMapsText = {
  nav: '단계',
  intro: 'Bitrix24의 어떤 단계가 앱에서 무엇을 뜻하는지 정합니다. Bitrix24에서 단계를 교체했다면 여기서 새 단계를 선택하세요. 단계 이름만 바뀌면 앱이 자동으로 따라갑니다.',
  problems: (n) => `과정 ${n}개의 선택된 단계가 Bitrix24에 없습니다`,
  korea: '한국', mongolia: '몽골', language: '어학 과정',
  consult: '상담 시작 단계', consultHint: '학생이 이 단계에 들어가면 앱이 알림을 보냅니다.',
  contract: '계약 열림 단계', contractHint: '이 단계부터 학생이 앱에서 계약서를 읽고 서명합니다.',
  contractNote: '앱에서 계약이 열리는 시점만 바뀝니다. 계약서 파일, 이메일, 청구서가 만들어지는 단계는 그대로이므로 계약 단계를 교체한다면 개발자에게도 알려 주세요.',
  students: (n) => `학생 ${n}명`, gone: 'Bitrix24에서 없어진 단계',
  consultFallback: (s) => `선택한 단계가 Bitrix24에 없습니다. 지금은 "${s}" 단계를 기준으로 합니다. 새 단계를 선택하세요.`,
  consultNone: '선택한 단계가 Bitrix24에 없습니다. 상담이 시작되어도 학생에게 알림이 가지 않습니다. 새 단계를 선택하세요.',
  contractFallback: (s) => `선택한 단계가 Bitrix24에 없습니다. 지금은 "${s}" 단계부터 계약이 열립니다. 새 단계를 선택하세요.`,
  contractNone: '선택한 단계가 Bitrix24에 없습니다. 이 과정에서는 아무도 앱에서 계약할 수 없습니다. 새 단계를 선택하세요.',
  order: '계약 열림 단계는 상담 시작 단계 뒤에 있어야 합니다.',
  save: '저장', cancel: '취소', saved: '저장했습니다', changedBy: (who, when) => `마지막 변경: ${who} · ${when}`,
  confirmTitle: '앱에 바로 적용됩니다', confirmNow: '현재 앱을 쓰는 학생 중:',
  opens: (n) => `${n}명에게 계약이 열립니다.`, closes: (n) => `${n}명에게 계약이 닫힙니다.`,
  nobody: '현재 학생의 계약에는 변화가 없습니다.', unknown: '지금은 영향을 받는 학생 수를 셀 수 없습니다.',
};

const words = { mn, en, ko };
export const useStageMapsText = () => words[useT().lang];

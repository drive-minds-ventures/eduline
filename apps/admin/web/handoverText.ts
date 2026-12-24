// Words for handing a student over between consultants (components/Handover.tsx).
import { useT } from './i18n';

const mn = {
  // the student's card
  give: 'Өөр зөвлөхөд шилжүүлэх', giveTitle: (n: string) => `${n}: өөр зөвлөхөд шилжүүлэх`,
  giveText: 'Хэний сурагч вэ? Тэр хүн зөвшөөрсний дараа сурагч шилжинэ.', giveTextManager: 'Шинэ хариуцагчийг сонгоно уу. Сурагч шууд шилжинэ.',
  to: 'Зөвлөх', pick: 'Сонгоно уу', note: 'Тайлбар', optional: 'заавал биш', notePlaceholder: 'Жишээ нь: анх тантай ярилцсан гэсэн',
  send: 'Санал илгээх', sending: 'Илгээж байна…', change: 'Шууд солих', changing: 'Сольж байна…', askFirst: 'Эхлээд асуух',
  sent: (n: string) => `${n} руу илгээлээ. Хариу ирэхэд танд мэдэгдэнэ.`, changed: (n: string) => `Хариуцагч: ${n}`,
  nobody: 'Энэ багт өөр зөвлөх алга.',
  signed: 'Гэрээ нь байгуулагдсан сурагч', signedText: (n: string) => `Энэ гэрээний урамшуулал ${n || 'одоогийн зөвлөх'} дээр хэвээр үлдэнэ. Өөрчлөх бол нягтлан Санхүү хэсэгт засна.`,
  // the window
  button: 'Сурагч хүсэх', buttonManager: 'Сурагч шилжүүлэлт', title: 'Сурагч шилжүүлэх, хүсэх', open: (n: number) => `Сурагч шилжүүлэлт: ${n} хүлээгдэж байна`,
  findTitle: 'Таны сурагч өөр зөвлөхөд бүртгэгдсэн үү?', findText: 'Сурагчийн утсыг бүтнээр нь эсвэл и-мэйлийг бичнэ үү.',
  contact: 'Утас эсвэл и-мэйл', find: 'Хайх', finding: 'Хайж байна…',
  none: 'Ийм утас, и-мэйлтэй сурагч олдсонгүй.', has: (n: string) => `Хариуцагч: ${n}`, noOwner: 'Хариуцагчгүй', mine: 'Таны сурагч',
  request: 'Хүсэх', requested: 'Хүсэлт илгээлээ. Хариу ирэхэд танд мэдэгдэнэ.', waits: 'Хариу хүлээж байна', otherTeam: 'Өөр багийн хөтөлбөр. Менежертээ хандана уу.',
  forYou: 'Таны хариуг хүлээж байна', yours: 'Таны илгээсэн', history: 'Түүх', noHistory: 'Одоогоор шилжүүлэлт алга.',
  // the question
  offerAsk: (who: string) => `${who}: «Энэ таны сурагч уу?»`, requestAsk: (who: string) => `${who} энэ сурагчийг хүсэж байна`,
  acceptOffer: 'Тийм, миний сурагч', declineOffer: 'Үгүй', acceptRequest: 'Зөвшөөрөх', declineRequest: 'Татгалзах',
  later: 'Дараа', why: 'Шалтгаан', confirmDecline: 'Татгалзах', back: 'Буцах', cancel: 'Болих', takeBack: 'Буцаан авах',
  accepted: (n: string) => `${n} таны сурагч боллоо`, given: (n: string, to: string) => `${n} одоо ${to}-н сурагч`, declined: 'Татгалзлаа', tookBack: 'Буцаан авлаа',
  more: (n: number) => `Өөр ${n} хүсэлт`, openCard: 'Карт нээх', ok: 'Ойлголоо',
  // the answers
  offerAccepted: (who: string, n: string) => `${who} сурагч ${n}-г хүлээж авлаа`, offerDeclined: (who: string, n: string) => `${who}: ${n} миний сурагч биш`,
  requestAccepted: (n: string) => `${n} таны сурагч боллоо`, requestDeclined: (who: string, n: string) => `${who} ${n} сурагчийг өгөхөөс татгалзлаа`,
  directGiven: (n: string) => `Менежер танд ${n} сурагчийг шилжүүллээ`, outdated: (n: string) => `${n}: хариуцагч нь өөрөөр солигдсон тул хүсэлт хаагдлаа`,
  status: { pending: 'Хүлээгдэж байна', accepted: 'Шилжсэн', declined: 'Татгалзсан', cancelled: 'Буцаан авсан', outdated: 'Хаагдсан' } as Record<string, string>,
  kinds: { offer: 'Санал', request: 'Хүсэлт', direct: 'Менежер сольсон' } as Record<string, string>, bonusStays: (n: string) => `Гэрээтэй: урамшуулал ${n} дээр`,
  errors: {
    already_pending: 'Энэ сурагчийн талаарх өмнөх хүсэлт хариу хүлээж байна.', outdated: 'Хариуцагч нь аль хэдийн солигдсон байна.',
    already_answered: 'Үүнд аль хэдийн хариулсан байна.', bad_consultant: 'Энэ багаас өөр зөвлөх сонгоно уу.',
    bad_contact: 'Утасны дугаарыг бүтнээр нь эсвэл и-мэйлийг зөв бичнэ үү.', no_owner: 'Энэ сурагч хариуцагчгүй байна. Менежертээ хандана уу.',
    no_bitrix_user: 'Таны бүртгэл Bitrix24 хэрэглэгчтэй холбогдоогүй байна. Админд хандана уу.', busy: 'Түр хүлээгээд дахин оролдоно уу.',
  } as Record<string, string>,
  failed: 'Болсонгүй. Интернэтээ шалгаад дахин оролдоно уу.',
};

const en: typeof mn = {
  give: 'Hand over to another consultant', giveTitle: (n) => `${n}: hand over to another consultant`,
  giveText: 'Whose student is this? They move once that person accepts.', giveTextManager: 'Choose the new consultant. The student moves at once.',
  to: 'Consultant', pick: 'Choose', note: 'Note', optional: 'optional', notePlaceholder: 'For example: says they talked with you first',
  send: 'Send offer', sending: 'Sending…', change: 'Change now', changing: 'Changing…', askFirst: 'Ask them first',
  sent: (n) => `Sent to ${n}. You’ll be told when they answer.`, changed: (n) => `Consultant: ${n}`,
  nobody: 'There is no other consultant in this team.',
  signed: 'This student’s contract is signed', signedText: (n) => `The bonus for this contract stays with ${n || 'the current consultant'}. The accountant can change that in Finance.`,
  button: 'Request a student', buttonManager: 'Student handovers', title: 'Hand over or request a student', open: (n) => `Student handovers: ${n} waiting`,
  findTitle: 'Is your student with another consultant?', findText: 'Type the student’s whole phone number, or their e-mail.',
  contact: 'Phone or e-mail', find: 'Find', finding: 'Finding…',
  none: 'No student with that phone or e-mail.', has: (n) => `Consultant: ${n}`, noOwner: 'No consultant', mine: 'Your student',
  request: 'Request', requested: 'Request sent. You’ll be told when they answer.', waits: 'Waiting for an answer', otherTeam: 'Another team’s programme. Ask your manager.',
  forYou: 'Waiting for your answer', yours: 'Sent by you', history: 'History', noHistory: 'No handovers yet.',
  offerAsk: (who) => `${who}: “Is this your student?”`, requestAsk: (who) => `${who} asks for this student`,
  acceptOffer: 'Yes, my student', declineOffer: 'No', acceptRequest: 'Hand over', declineRequest: 'Decline',
  later: 'Later', why: 'Reason', confirmDecline: 'Decline', back: 'Back', cancel: 'Cancel', takeBack: 'Take back',
  accepted: (n) => `${n} is now your student`, given: (n, to) => `${n} is now ${to}’s student`, declined: 'Declined', tookBack: 'Taken back',
  more: (n) => `${n} more`, openCard: 'Open card', ok: 'Got it',
  offerAccepted: (who, n) => `${who} took over ${n}`, offerDeclined: (who, n) => `${who}: ${n} isn’t my student`,
  requestAccepted: (n) => `${n} is now your student`, requestDeclined: (who, n) => `${who} declined to hand over ${n}`,
  directGiven: (n) => `Your manager gave you ${n}`, outdated: (n) => `${n}: the consultant was changed another way, so this was closed`,
  status: { pending: 'Waiting', accepted: 'Handed over', declined: 'Declined', cancelled: 'Taken back', outdated: 'Closed' },
  kinds: { offer: 'Offer', request: 'Request', direct: 'Changed by a manager' }, bonusStays: (n) => `Signed: bonus stays with ${n}`,
  errors: {
    already_pending: 'An earlier question about this student is still waiting for an answer.', outdated: 'The consultant was already changed.',
    already_answered: 'This was already answered.', bad_consultant: 'Choose another consultant from this team.',
    bad_contact: 'Type the whole phone number, or a correct e-mail.', no_owner: 'Nobody is responsible for this student. Ask your manager.',
    no_bitrix_user: 'Your account isn’t linked to a Bitrix24 user. Ask an admin.', busy: 'Wait a moment and try again.',
  },
  failed: 'That didn’t work. Check your internet and try again.',
};

const ko: typeof mn = {
  give: '다른 상담사에게 넘기기', giveTitle: (n) => `${n}: 다른 상담사에게 넘기기`,
  giveText: '누구의 학생인가요? 상대방이 수락하면 학생이 이동합니다.', giveTextManager: '새 상담사를 선택하세요. 학생이 바로 이동합니다.',
  to: '상담사', pick: '선택하세요', note: '메모', optional: '선택', notePlaceholder: '예: 처음에 상담사님과 상담했다고 합니다',
  send: '제안 보내기', sending: '보내는 중…', change: '바로 변경', changing: '변경 중…', askFirst: '먼저 물어보기',
  sent: (n) => `${n}에게 보냈습니다. 답변이 오면 알려 드립니다.`, changed: (n) => `상담사: ${n}`,
  nobody: '이 팀에 다른 상담사가 없습니다.',
  signed: '계약이 체결된 학생입니다', signedText: (n) => `이 계약의 보너스는 ${n || '현재 상담사'}에게 그대로 남습니다. 변경은 회계 담당자가 재무에서 합니다.`,
  button: '학생 요청', buttonManager: '학생 인계', title: '학생 인계 및 요청', open: (n) => `학생 인계: ${n}건 대기 중`,
  findTitle: '내 학생이 다른 상담사에게 있나요?', findText: '학생의 전체 전화번호나 이메일을 입력하세요.',
  contact: '전화번호 또는 이메일', find: '찾기', finding: '찾는 중…',
  none: '해당 전화번호나 이메일의 학생이 없습니다.', has: (n) => `상담사: ${n}`, noOwner: '상담사 없음', mine: '내 학생',
  request: '요청', requested: '요청을 보냈습니다. 답변이 오면 알려 드립니다.', waits: '답변 대기 중', otherTeam: '다른 팀의 프로그램입니다. 매니저에게 문의하세요.',
  forYou: '내 답변을 기다리는 중', yours: '내가 보낸 요청', history: '기록', noHistory: '아직 인계 기록이 없습니다.',
  offerAsk: (who) => `${who}: “상담사님 학생인가요?”`, requestAsk: (who) => `${who} 님이 이 학생을 요청합니다`,
  acceptOffer: '네, 제 학생입니다', declineOffer: '아니요', acceptRequest: '넘기기', declineRequest: '거절',
  later: '나중에', why: '이유', confirmDecline: '거절', back: '뒤로', cancel: '취소', takeBack: '요청 취소',
  accepted: (n) => `${n} 학생을 맡았습니다`, given: (n, to) => `${n} 학생이 ${to} 님에게 이동했습니다`, declined: '거절했습니다', tookBack: '요청을 취소했습니다',
  more: (n) => `${n}건 더`, openCard: '카드 열기', ok: '확인',
  offerAccepted: (who, n) => `${who} 님이 ${n} 학생을 맡았습니다`, offerDeclined: (who, n) => `${who}: ${n}은(는) 제 학생이 아닙니다`,
  requestAccepted: (n) => `${n} 학생을 맡았습니다`, requestDeclined: (who, n) => `${who} 님이 ${n} 학생 요청을 거절했습니다`,
  directGiven: (n) => `매니저가 ${n} 학생을 배정했습니다`, outdated: (n) => `${n}: 상담사가 다른 방법으로 변경되어 종료되었습니다`,
  status: { pending: '대기 중', accepted: '인계됨', declined: '거절됨', cancelled: '취소됨', outdated: '종료됨' },
  kinds: { offer: '제안', request: '요청', direct: '매니저 변경' }, bonusStays: (n) => `계약 체결: 보너스는 ${n}`,
  errors: {
    already_pending: '이 학생에 대한 이전 요청이 아직 답변을 기다리고 있습니다.', outdated: '상담사가 이미 변경되었습니다.',
    already_answered: '이미 답변된 요청입니다.', bad_consultant: '이 팀의 다른 상담사를 선택하세요.',
    bad_contact: '전체 전화번호나 올바른 이메일을 입력하세요.', no_owner: '담당 상담사가 없는 학생입니다. 매니저에게 문의하세요.',
    no_bitrix_user: '계정이 Bitrix24 사용자와 연결되어 있지 않습니다. 관리자에게 문의하세요.', busy: '잠시 후 다시 시도하세요.',
  },
  failed: '처리하지 못했습니다. 인터넷 연결을 확인하고 다시 시도하세요.',
};

export function useHandoverText() {
  const { lang } = useT();
  return { mn, en, ko }[lang];
}

// Words for the two states of a fee (backend crm/fee_state.go): "the student says they paid" and "accounting confirmed".
import { useT } from './i18n';

const mn = {
  said: 'Төлсөн гэсэн', saidApp: (d: string) => `Сурагч апп-аар мэдэгдсэн · ${d}`, saidBy: (who: string, d: string) => `${who} тэмдэглэсэн · ${d}`,
  saidWait: 'Нягтлан данснаас шалгаж баталгаажуулна.', saidYou: 'Данснаасаа шалгаад баталгаажуулна уу.',
  waiting: 'Төлбөр хүлээж байна', waitingHint: 'Сурагч апп-даа «Төлбөр төлсөн» дарахад нягтланд харагдана. Апп-гүй сурагчийн өмнөөс та дарна.',
  sayPaid: 'Сурагч төлсөн гэсэн', sayPaidAsk: 'Нягтланд «Төлсөн гэсэн» гэж харагдана. Мөнгө орсныг нягтлан шалгаж баталгаажуулна.', saidDone: 'Нягтланд мэдэгдлээ',
  takeBack: 'Буруу дарсан, буцаах', takenBack: 'Тэмдэглэгээг арилгалаа',
  notFound: 'Дансанд алга', notFoundAsk: 'Зөвлөхөд мэдэгдэж, сурагч апп-даа дахин «Төлбөр төлсөн» дарах боломжтой болно.', notFoundWhy: 'Тайлбар (жишээ нь: дүн зөрүүтэй)', notFoundDone: 'Зөвлөхөд мэдэгдлээ',
  all: 'Бүгд', cancel: 'Болих', send: 'Мэдэгдэх',
  unpaidTitle: 'Төлбөргүй үргэлжилсэн', unpaidHint: 'Хураамжаа төлөөгүй байхад зөвлөх нь ажлыг үргэлжлүүлсэн сурагчид.', due: (d: string) => `Төлөх: ${d}`, late: (d: string) => `Хугацаа хэтэрсэн: ${d}`,
  confirm: 'Төлбөр орсон', confirmAsk: 'Дансанд орсныг шалгасан уу? «Төлөгдөөгүй» тэмдэг арилна.', confirmed: 'Төлбөр баталгаажлаа', open: 'Нээх',
  tellsThem: 'Багийн менежер, нягтланд мэдэгдэнэ. Төлтөл картад «Хураамж төлөгдөөгүй» гэж харагдана.',
  credit: (v: string) => `Өмнөх гэрээгээр ${v} төлсөн`,
};
type Text = typeof mn;
const en: Text = {
  said: 'Says paid', saidApp: (d) => `The student said so in the app · ${d}`, saidBy: (who, d) => `Marked by ${who} · ${d}`,
  saidWait: 'Accounting checks the bank account and confirms.', saidYou: 'Check the bank account, then confirm.',
  waiting: 'Waiting for the payment', waitingHint: 'When the student presses “I paid” in the app, accounting sees it. Press it for a student without the app.',
  sayPaid: 'Student says they paid', sayPaidAsk: 'Accounting will see “Says paid”. They check that the money arrived and confirm.', saidDone: 'Accounting was told',
  takeBack: 'Pressed by mistake, take back', takenBack: 'The mark was removed',
  notFound: 'Not in the account', notFoundAsk: 'The consultant is told, and the student can press “I paid” again in the app.', notFoundWhy: 'Note (e.g. the amount is different)', notFoundDone: 'The consultant was told',
  all: 'All', cancel: 'Cancel', send: 'Tell them',
  unpaidTitle: 'Went ahead unpaid', unpaidHint: 'Students whose consultant went on before the fee was paid.', due: (d) => `Due ${d}`, late: (d) => `Overdue since ${d}`,
  confirm: 'Payment received', confirmAsk: 'Did you check that the money arrived? The “unpaid” mark goes away.', confirmed: 'Payment confirmed', open: 'Open',
  tellsThem: 'The team’s managers and accounting are told. The card shows “Fee not paid” until it is.',
  credit: (v) => `${v} paid under the earlier contract`,
};
const ko: Text = {
  said: '납부했다고 함', saidApp: (d) => `학생이 앱에서 알림 · ${d}`, saidBy: (who, d) => `${who} 표시 · ${d}`,
  saidWait: '회계팀이 계좌를 확인한 뒤 확정합니다.', saidYou: '계좌를 확인한 뒤 확정하세요.',
  waiting: '입금 대기 중', waitingHint: '학생이 앱에서 «납부 완료»를 누르면 회계팀에 표시됩니다. 앱이 없는 학생은 대신 눌러 주세요.',
  sayPaid: '학생이 납부했다고 함', sayPaidAsk: '회계팀에 «납부했다고 함»으로 표시됩니다. 입금 확인은 회계팀이 합니다.', saidDone: '회계팀에 알렸습니다',
  takeBack: '잘못 눌렀어요, 취소', takenBack: '표시를 지웠습니다',
  notFound: '입금 내역 없음', notFoundAsk: '상담사에게 알리고, 학생은 앱에서 다시 누를 수 있습니다.', notFoundWhy: '메모 (예: 금액이 다름)', notFoundDone: '상담사에게 알렸습니다',
  all: '전체', cancel: '취소', send: '알리기',
  unpaidTitle: '미납 상태로 진행', unpaidHint: '납부 전에 상담사가 진행한 학생입니다.', due: (d) => `기한 ${d}`, late: (d) => `기한 지남 ${d}`,
  confirm: '입금 확인', confirmAsk: '입금된 것을 확인했나요? «미납» 표시가 사라집니다.', confirmed: '입금이 확인되었습니다', open: '열기',
  tellsThem: '팀 매니저와 회계팀에 알립니다. 납부할 때까지 카드에 «미납»으로 표시됩니다.',
  credit: (v) => `이전 계약에서 ${v} 납부`,
};
export const useFeeText = (): Text => ({ mn, en, ko })[useT().lang];

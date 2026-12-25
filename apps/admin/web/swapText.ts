// Words for changing a Seoul student's schools after the contract is out, and for the separate contract that follows
// when every school said no (backend crm/school_change.go).
import { useT } from './i18n';

const mn = {
  change: 'Сургууль солих', title: 'Сургууль солих', pick: 'Аль сургуулиа солих вэ?',
  instead: 'Оронд нь', insteadHint: 'Одоо мэдэхгүй бол хоосон үлдээгээд дараа нь карт дээр сонгож болно.',
  sent: 'Бүртгэл илгээсэн',
  lockedTitle: 'Гэрээ түгжигдсэн', locked: 'Сургуульд бүртгэл илгээсэн тул сургууль солих, төлбөр буцаах боломжгүй.',
  lockedNext: 'Бүх сургууль татгалзвал өөр сургуульд шинэ гэрээгээр бүртгүүлнэ. Буруу бичсэн сургуулийг менежер карт дээр шалтгаантай засна.',
  fee: 'Шинэ хураамж', paid: 'Төлсөн', pays: 'Сурагч нэмж төлнө', back: 'Сурагчид буцаана', owes: 'Сурагч төлнө', same: 'Зөрүү байхгүй',
  notFinal: 'Оронд нь сургууль сонгоогүй тул дүн өөрчлөгдөж болно.',
  why: 'Яагаад солих болсон бэ?', after: 'Одоогийн гэрээ хүчингүй болно. Сурагч шинэ гэрээнд гарын үсэг зурна.',
  done: 'Сургууль солигдлоо. Мэдээллээ шалгаад шинэ гэрээгээ явуулна уу.', none: 'Энэ картад сургууль алга.',
  newContract: 'Өөр сургуульд шинэ гэрээ', newTitle: 'Өөр сургуульд шинэ гэрээ нээх үү?',
  newBody: 'Сурагчид шинэ карт нээгдэнэ. Шинэ гэрээ, шинэ хураамжтай байна. Энэ карт сургуулиудтайгаа хэвээр үлдэнэ. Сурагчийн апп шинэ картыг дагана.',
  note: 'Тайлбар (заавал биш)', open: 'Шинэ карт нээх', opened: 'Шинэ карт нээгдлээ. Сургуулиа сонгоод гэрээгээ явуулна уу.',
  hasNext: 'Өөр сургуульд шинэ гэрээгээр үргэлжилж байна', goNext: 'Шинэ картыг нээх', hasFrom: 'Энэ бол дараагийн гэрээ', goFrom: 'Өмнөх картыг нээх', cancel: 'Болих', close: 'Хаах',
  given: 'Зөрүүг буцаасан', giveBack: 'Буцаах зөрүү', left: 'Үлдсэн төлбөр', paidBefore: 'Өмнөх гэрээгээр төлсөн',
  giveAsk: 'Сурагчид мөнгийг нь шилжүүлсэн үү? Санхүүд «Буцаалт» гэж бүртгэгдэж, сурагчийн ажил үргэлжилнэ.',
};
type Text = typeof mn;
const en: Text = {
  change: 'Change school', title: 'Change school', pick: 'Which schools change?',
  instead: 'Instead', insteadHint: 'Not decided yet? Leave it empty and pick it on the card later.',
  sent: 'Application sent',
  lockedTitle: 'The contract is locked', locked: 'An application was sent to a school, so schools can’t change and nothing is refunded.',
  lockedNext: 'If every school says no, the student applies to others under a new contract. A manager can correct a school typed wrong on the card, with a reason.',
  fee: 'New fee', paid: 'Paid', pays: 'The student pays', back: 'Returned to the student', owes: 'The student pays', same: 'No difference',
  notFinal: 'No replacement picked yet, so the amount may change.',
  why: 'Why is it changing?', after: 'The current contract stops being valid. The student signs a new one.',
  done: 'Schools changed. Check the card and send the new contract.', none: 'This card has no schools.',
  newContract: 'New contract for other schools', newTitle: 'Open a new contract for other schools?',
  newBody: 'The student gets a new card with its own contract and fee. This card stays as it is with its schools. The student’s app follows the new card.',
  note: 'Note (optional)', open: 'Open the new card', opened: 'The new card is open. Pick the schools and send the contract.',
  hasNext: 'Continues under a new contract for other schools', goNext: 'Open the new card', hasFrom: 'This is the next contract', goFrom: 'Open the earlier card', cancel: 'Cancel', close: 'Close',
  given: 'Difference returned', giveBack: 'To return', left: 'Left to pay', paidBefore: 'Paid under the earlier contract',
  giveAsk: 'Did you send the money to the student? Finance records it as a refund and the student goes on.',
};
const ko: Text = {
  change: '학교 변경', title: '학교 변경', pick: '어느 학교를 바꾸나요?',
  instead: '대신 지원할 학교', insteadHint: '아직 모르면 비워 두고 나중에 카드에서 선택하세요.',
  sent: '지원서 제출됨',
  lockedTitle: '계약이 잠겼습니다', locked: '이미 지원서를 제출한 학교가 있어 학교 변경과 환불이 불가능합니다.',
  lockedNext: '모든 학교에서 불합격하면 새 계약으로 다른 학교에 지원합니다. 잘못 입력한 학교는 매니저가 사유를 적고 카드에서 고칩니다.',
  fee: '새 수수료', paid: '납부액', pays: '학생 추가 납부', back: '학생에게 환불', owes: '학생 납부', same: '차액 없음',
  notFinal: '대신할 학교를 아직 고르지 않아 금액이 바뀔 수 있습니다.',
  why: '변경 사유', after: '현재 계약은 무효가 되고, 학생이 새 계약서에 서명합니다.',
  done: '학교를 변경했습니다. 카드를 확인하고 새 계약서를 보내세요.', none: '이 카드에는 학교가 없습니다.',
  newContract: '다른 학교로 새 계약', newTitle: '다른 학교로 새 계약을 열까요?',
  newBody: '새 카드가 열리며 계약과 수수료도 새로 정해집니다. 이 카드는 학교와 함께 그대로 남습니다. 학생 앱은 새 카드를 따라갑니다.',
  note: '메모 (선택)', open: '새 카드 열기', opened: '새 카드가 열렸습니다. 학교를 선택하고 계약서를 보내세요.',
  hasNext: '다른 학교로 새 계약 진행 중', goNext: '새 카드 보기', hasFrom: '이전 계약에 이은 계약입니다', goFrom: '이전 카드 보기', cancel: '취소', close: '닫기',
  given: '차액 환불 완료', giveBack: '환불할 금액', left: '남은 금액', paidBefore: '이전 계약에서 납부',
  giveAsk: '학생에게 송금했나요? 재무에 환불로 기록되고 다음 단계로 넘어갑니다.',
};
export const useSwapText = (): Text => ({ mn, en, ko })[useT().lang];

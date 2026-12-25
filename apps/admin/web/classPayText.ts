// Words for the academy's class payments (each class is paid before it starts) and its list of teachers.
import { useT } from './i18n';

const mn = {
  tab: 'Төлбөр', waiting: 'Төлбөр хүлээж буй сурагчид', waitingHint: 'Анги бүрийг эхлэхээс нь өмнө төлнө. Төлөөгүй сурагч зогсож, багш шийднэ.', none: 'Төлбөр хүлээж буй сурагч алга.', noneYet: 'Энэ ангийн төлбөр анги эхлэх өдөр гарч ирнэ. Ангийн эхлэх өдрийг оруулсан эсэхийг шалгаарай.',
  state: { paid: 'Төлсөн', waiting: 'Хүлээж буй', late: 'Хугацаа хэтэрсэн', stopped: 'Зогссон', allowed: 'Төлөөгүй ч сууж байгаа' } as Record<string, string>,
  period: (a: string, b: string) => `${a} – ${b}`, due: (d: string) => `${d}-ний дотор төлнө`, paidOn: (d: string, who: string) => `${d}${who ? ` · ${who}` : ''}`, byInvoice: 'Нэхэмжлэхээр', invoiceSent: 'Нэхэмжлэх илгээсэн',
  markPaid: 'Төлсөн', markPaidTitle: (n: string) => `${n} төлсөн үү?`, markPaidText: 'Төлсөн гэж тэмдэглэвэл зогссон сурагч шууд ангидаа буцаж орно.', markPaidInvoice: 'Илгээсэн нэхэмжлэхийг нягтлан тусад нь баталгаажуулна.', paidDay: 'Төлсөн өдөр',
  undo: 'Төлөөгүй болгох', undoTitle: (n: string) => `${n}: төлсөн тэмдгийг болих уу?`, undoText: 'Андуурч тэмдэглэсэн бол болино. Хугацаа нь өнгөрсөн бол сурагч дахин зогсоно.',
  goOn: 'Үргэлжлүүлэх', out: 'Ангиас гаргах', goOnTitle: (n: string) => `${n} төлөөгүй ч үргэлжлүүлэх үү?`, outTitle: (n: string) => `${n}-г ангиас гаргах уу?`,
  goOnText: 'Сурагч ангидаа буцаж орно. Төлбөр нь төлөгдөөгүй хэвээр үлдэнэ.', outText: 'Сурагч ангийн жагсаалтаас гарч, мэдэгдэл очно. Дараа нь дахин бүртгэж болно.', reason: 'Шалтгаан', reasonPh: 'Жишээ нь: Баасан гарагт төлнө', cancel: 'Болих', saved: 'Хадгаллаа',
  decided: (who: string, why: string) => `${who}: ${why}`, more: (n: number) => `Өмнөх төлбөрүүд (${n})`,
  errors: { already_paid: 'Энэ төлбөр аль хэдийн төлөгдсөн байна.', not_marked_by_staff: 'Зөвхөн ажилтны тэмдэглэснийг болино. Нэхэмжлэхийг нягтлан цуцална.', not_stopped: 'Сурагч төлбөрөөс болж зогсоогүй байна.', already_teacher: 'Энэ хүн аль хэдийн багшийн жагсаалтад байна.' } as Record<string, string>,

  teachers: 'Багш нар', teachersHint: 'Ангид хариуцуулах багш нар. Самбарт нэвтэрч ирц, төлбөрөө тэмдэглэдэг байхын тулд ажилтны бүртгэлтэй нь холбоно.', addTeacher: 'Багш нэмэх', editTeacher: 'Багш засах', teacherName: 'Багшийн нэр', account: 'Ажилтны бүртгэл', noAccount: 'Бүртгэлгүй (нэвтрэхгүй)', pickStaff: 'Ажилтнаас сонгох',
  accountMissing: 'Нэвтрэх бүртгэл алга', accountOff: 'Бүртгэл хаагдсан', classes: (n: number) => `${n} анги`, inactive: 'Хичээл заахгүй', turnOff: 'Хичээл заахаа больсон', turnOn: 'Дахин заана', turnOffTitle: (n: string) => `${n} хичээл заахаа больсон уу?`, turnOffText: (n: number) => (n ? `Шинэ ангид сонгогдохгүй болно. Одоо ${n} ангитай, тэдгээрт өөр багш сонгоорой.` : 'Шинэ ангид сонгогдохгүй болно. Өмнөх ангиуд хэвээр үлдэнэ.'),
  noTeachers: 'Багш бүртгээгүй байна', save: 'Хадгалах', edit: 'Засах', otherStaff: 'Бусад ажилтан', teamStaff: 'Сургалтын баг', notInTeam: 'Энэ хүн Сургалтын багт байхгүй. Админ Ажилтнууд хэсэгт багт нь нэмсний дараа ангиудаа харна.',
};
type Text = typeof mn;

const en: Text = {
  tab: 'Payments', waiting: 'Students whose payment is waiting', waitingHint: 'Each class is paid before it starts. A student who hasn’t paid is stopped and the teacher decides.', none: 'Nobody’s payment is waiting.', noneYet: 'Payments show here from the day the class starts. Check that the class has a start date.',
  state: { paid: 'Paid', waiting: 'Waiting', late: 'Late', stopped: 'Stopped', allowed: 'Attending unpaid' },
  period: (a, b) => `${a} – ${b}`, due: (d) => `Due by ${d}`, paidOn: (d, w) => `${d}${w ? ` · ${w}` : ''}`, byInvoice: 'By invoice', invoiceSent: 'Invoice sent',
  markPaid: 'Paid', markPaidTitle: (n) => `Has ${n} paid?`, markPaidText: 'A stopped student goes back into the class at once.', markPaidInvoice: 'The accountant confirms the invoice that was sent separately.', paidDay: 'Paid on',
  undo: 'Not paid after all', undoTitle: (n) => `${n}: take the paid mark off?`, undoText: 'For a mark made by mistake. If the day has passed, the student is stopped again.',
  goOn: 'Let them go on', out: 'Take out of the class', goOnTitle: (n) => `Let ${n} go on without paying?`, outTitle: (n) => `Take ${n} out of the class?`,
  goOnText: 'The student goes back into the class. The payment stays unpaid.', outText: 'The student leaves the class list and gets a notice. You can enrol them again later.', reason: 'Reason', reasonPh: 'For example: pays on Friday', cancel: 'Cancel', saved: 'Saved',
  decided: (w, y) => `${w}: ${y}`, more: (n) => `Earlier payments (${n})`,
  errors: { already_paid: 'This payment is already marked as paid.', not_marked_by_staff: 'Only a mark made by staff can be taken back. The accountant voids an invoice.', not_stopped: 'This student isn’t stopped for a payment.', already_teacher: 'This person is already a teacher.' },
  teachers: 'Teachers', teachersHint: 'Who can be given a class. Link them to their staff account so they can sign in and mark attendance and payments.', addTeacher: 'Add a teacher', editTeacher: 'Edit teacher', teacherName: 'Teacher’s name', account: 'Staff account', noAccount: 'None (can’t sign in)', pickStaff: 'Choose from staff',
  accountMissing: 'No sign-in', accountOff: 'Account is off', classes: (n) => `${n} class${n === 1 ? '' : 'es'}`, inactive: 'Not teaching', turnOff: 'Stopped teaching', turnOn: 'Teaching again', turnOffTitle: (n) => `Has ${n} stopped teaching?`, turnOffText: (n) => (n ? `They can’t be chosen for new classes. They still have ${n}; choose another teacher there.` : 'They can’t be chosen for new classes. Earlier classes stay as they are.'),
  noTeachers: 'No teachers yet', save: 'Save', edit: 'Edit', otherStaff: 'Other staff', teamStaff: 'Training team', notInTeam: 'They aren’t on the Training team. They see their classes once an admin adds them to it under Staff.',
};

const ko: Text = {
  tab: '수강료', waiting: '납부 대기 중인 학생', waitingHint: '수강료는 수업 시작 전에 냅니다. 내지 않은 학생은 중지되고 선생님이 결정합니다.', none: '납부 대기 중인 학생이 없습니다.', noneYet: '수업 시작일부터 표시됩니다. 수업 시작일이 입력되어 있는지 확인하세요.',
  state: { paid: '납부', waiting: '대기', late: '기한 지남', stopped: '중지됨', allowed: '미납 상태로 수강' },
  period: (a, b) => `${a} – ${b}`, due: (d) => `${d}까지 납부`, paidOn: (d, w) => `${d}${w ? ` · ${w}` : ''}`, byInvoice: '청구서', invoiceSent: '청구서 발송됨',
  markPaid: '납부함', markPaidTitle: (n) => `${n} 학생이 납부했나요?`, markPaidText: '중지된 학생은 바로 수업에 복귀합니다.', markPaidInvoice: '발송된 청구서는 회계 담당자가 따로 확인합니다.', paidDay: '납부일',
  undo: '미납으로 되돌리기', undoTitle: (n) => `${n}: 납부 표시를 취소할까요?`, undoText: '실수로 표시한 경우입니다. 기한이 지났으면 학생이 다시 중지됩니다.',
  goOn: '계속 수강', out: '수업에서 제외', goOnTitle: (n) => `${n} 학생을 미납 상태로 계속 수강하게 할까요?`, outTitle: (n) => `${n} 학생을 수업에서 제외할까요?`,
  goOnText: '학생이 수업에 복귀합니다. 수강료는 미납으로 남습니다.', outText: '학생이 명단에서 빠지고 알림을 받습니다. 나중에 다시 등록할 수 있습니다.', reason: '이유', reasonPh: '예: 금요일에 납부 예정', cancel: '취소', saved: '저장했습니다',
  decided: (w, y) => `${w}: ${y}`, more: (n) => `이전 납부 (${n})`,
  errors: { already_paid: '이미 납부로 표시되어 있습니다.', not_marked_by_staff: '직원이 표시한 것만 취소할 수 있습니다. 청구서는 회계 담당자가 취소합니다.', not_stopped: '수강료로 중지된 학생이 아닙니다.', already_teacher: '이미 선생님 목록에 있습니다.' },
  teachers: '선생님', teachersHint: '수업을 맡길 수 있는 선생님입니다. 로그인해서 출석과 수강료를 표시하려면 직원 계정과 연결하세요.', addTeacher: '선생님 추가', editTeacher: '선생님 수정', teacherName: '선생님 이름', account: '직원 계정', noAccount: '없음 (로그인 불가)', pickStaff: '직원에서 선택',
  accountMissing: '로그인 계정 없음', accountOff: '계정 꺼짐', classes: (n) => `수업 ${n}개`, inactive: '수업 안 함', turnOff: '수업 종료', turnOn: '다시 수업함', turnOffTitle: (n) => `${n} 선생님이 수업을 그만두었나요?`, turnOffText: (n) => (n ? `새 수업에 선택할 수 없습니다. 현재 수업 ${n}개에는 다른 선생님을 지정하세요.` : '새 수업에 선택할 수 없습니다. 이전 수업은 그대로입니다.'),
  noTeachers: '등록된 선생님이 없습니다', save: '저장', edit: '수정', otherStaff: '다른 직원', teamStaff: '교육팀', notInTeam: '교육팀에 속해 있지 않습니다. 관리자가 직원 화면에서 팀에 추가하면 수업을 볼 수 있습니다.',
};

const words = { mn, en, ko };
export const useClassPay = () => words[useT().lang];

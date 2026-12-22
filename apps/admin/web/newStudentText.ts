// Words for "New student" (components/NewStudent.tsx).
import { useT } from './i18n';

const mn = {
  button: 'Шинэ сурагч', title: 'Шинэ сурагч нэмэх',
  programme: 'Хөтөлбөр', programmes: { 3: 'Сургалтын төв', 5: 'Хэлний бэлтгэл', 7: 'Үндсэн анги · Монголоос', 9: 'Үндсэн анги · Солонгосоос' } as Record<number, string>,
  lastName: 'Овог', firstName: 'Нэр', phone: 'Утас', country: 'Улсын код', other: 'Бусад', email: 'И-мэйл', optional: 'заавал биш',
  consultant: 'Зөвлөх', pick: 'Сонгоно уу',
  cancel: 'Болих', back: 'Буцах', add: 'Сурагч нэмэх', adding: 'Нэмж байна…',
  added: (n: string) => `${n} нэмэгдлээ`,
  found: 'Энэ утас эсвэл и-мэйл бүртгэлтэй байна', foundText: 'Нэг хүнийг хоёр удаа бүртгэхгүйн тулд доорхыг шалгана уу.',
  hidden: 'Бүртгэлтэй сурагч', sameName: 'Нэр нь таарч байна', otherName: 'Нэр нь өөр байна',
  active: 'идэвхтэй', ended: 'дууссан', with: (n: string) => `зөвлөх: ${n}`, noProgramme: 'Хөтөлбөрт бүртгэгдээгүй',
  open: 'Нээх', already: 'Энэ хөтөлбөрт аль хэдийн бүртгэлтэй.', addTo: (p: string) => `«${p}» хөтөлбөрт нэмэх`,
  separate: 'Өөр хүн, шинээр нэмэх',
  noUser: 'Таны бүртгэл Bitrix24 хэрэглэгчтэй холбогдоогүй байна. Админд хандана уу.',
  needName: 'Нэрийг оруулна уу.', needPhone: 'Утасны дугаарыг шалгана уу.', needEmail: 'И-мэйл хаягийг шалгана уу.', needConsultant: 'Зөвлөх сонгоно уу.',
  errors: {
    programme_forbidden: 'Та энэ хөтөлбөрт сурагч нэмэх эрхгүй байна.', bad_consultant: 'Энэ хөтөлбөрийн багаас зөвлөх сонгоно уу.',
    copy_not_ready: 'Сурагчдын жагсаалт бэлтгэгдэж байна. Хэдэн минутын дараа дахин оролдоно уу.',
    already_adding: 'Энэ утастай сурагчийг яг одоо нэмж байна. Түр хүлээгээд дахин оролдоно уу.',
    match_changed: 'Сурагчийг дахин олж чадсангүй. Утсыг шалгаад дахин оролдоно уу.', already_open: 'Энэ сурагч уг хөтөлбөрт аль хэдийн бүртгэлтэй байна.',
  } as Record<string, string>,
  failed: 'Нэмж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.',
};

const en: typeof mn = {
  button: 'New student', title: 'Add a new student',
  programme: 'Programme', programmes: { 3: 'Training centre', 5: 'Language course', 7: 'Degree · from Mongolia', 9: 'Degree · from Korea' },
  lastName: 'Last name', firstName: 'First name', phone: 'Phone', country: 'Country code', other: 'Other', email: 'E-mail', optional: 'optional',
  consultant: 'Consultant', pick: 'Choose',
  cancel: 'Cancel', back: 'Back', add: 'Add student', adding: 'Adding…',
  added: (n) => `${n} added`,
  found: 'This phone or e-mail is already registered', foundText: 'Check below, so the same person isn’t registered twice.',
  hidden: 'A registered student', sameName: 'Same name', otherName: 'Different name',
  active: 'active', ended: 'ended', with: (n) => `with ${n}`, noProgramme: 'Not in a programme yet',
  open: 'Open', already: 'Already registered in this programme.', addTo: (p) => `Add to “${p}”`,
  separate: 'Someone else, add as new',
  noUser: 'Your account isn’t linked to a Bitrix24 user. Ask an admin.',
  needName: 'Enter the first name.', needPhone: 'Check the phone number.', needEmail: 'Check the e-mail address.', needConsultant: 'Choose a consultant.',
  errors: {
    programme_forbidden: 'You can’t add students to this programme.', bad_consultant: 'Choose a consultant from this programme’s team.',
    copy_not_ready: 'The student list is still being prepared. Try again in a few minutes.',
    already_adding: 'Someone is adding a student with this phone right now. Try again in a moment.',
    match_changed: 'This student could not be found again. Check the phone and try once more.', already_open: 'This student is already registered in this programme.',
  },
  failed: 'The student wasn’t added. Check your internet and try again.',
};

const ko: typeof mn = {
  button: '새 학생', title: '새 학생 추가',
  programme: '프로그램', programmes: { 3: '교육 센터', 5: '어학연수', 7: '학위 과정 · 몽골', 9: '학위 과정 · 한국' },
  lastName: '성', firstName: '이름', phone: '전화번호', country: '국가 번호', other: '기타', email: '이메일', optional: '선택',
  consultant: '상담사', pick: '선택하세요',
  cancel: '취소', back: '뒤로', add: '학생 추가', adding: '추가 중…',
  added: (n) => `${n} 학생이 추가되었습니다`,
  found: '이미 등록된 전화번호 또는 이메일입니다', foundText: '같은 사람이 두 번 등록되지 않도록 아래를 확인하세요.',
  hidden: '등록된 학생', sameName: '이름이 같음', otherName: '이름이 다름',
  active: '진행 중', ended: '종료', with: (n) => `상담사: ${n}`, noProgramme: '등록된 프로그램 없음',
  open: '열기', already: '이미 이 프로그램에 등록되어 있습니다.', addTo: (p) => `“${p}”에 추가`,
  separate: '다른 사람입니다. 새로 추가',
  noUser: '계정이 Bitrix24 사용자와 연결되어 있지 않습니다. 관리자에게 문의하세요.',
  needName: '이름을 입력하세요.', needPhone: '전화번호를 확인하세요.', needEmail: '이메일 주소를 확인하세요.', needConsultant: '상담사를 선택하세요.',
  errors: {
    programme_forbidden: '이 프로그램에 학생을 추가할 수 없습니다.', bad_consultant: '이 프로그램 팀의 상담사를 선택하세요.',
    copy_not_ready: '학생 목록을 준비하고 있습니다. 몇 분 후 다시 시도하세요.',
    already_adding: '지금 이 전화번호로 학생을 추가하고 있습니다. 잠시 후 다시 시도하세요.',
    match_changed: '학생을 다시 찾을 수 없습니다. 전화번호를 확인하고 다시 시도하세요.', already_open: '이미 이 프로그램에 등록된 학생입니다.',
  },
  failed: '추가하지 못했습니다. 인터넷 연결을 확인하고 다시 시도하세요.',
};

export function useNewStudentText() {
  const { lang } = useT();
  return { mn, en, ko }[lang];
}

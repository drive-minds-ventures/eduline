// The student's admissions details: what the online registration form (Үндсэн ангийн онлайн бүртгэл) asks for,
// kept per university item because Bitrix24 has no fields for most of it. Consultants can type it in by hand,
// and copy it from one university item to the student's others.
//
// The sections follow the form's steps. The fields are our best reading of what university portals ask for;
// change them here (labels, order, new fields) and the screen follows.
import type { SensitiveGroup } from './teams';

export type AdmissionsFieldType = 'text' | 'date' | 'datetime' | 'select' | 'textarea' | 'email' | 'phone' | 'yesno';
export interface L { mn: string; en: string; ko: string }
export interface AdmissionsField {
  key: string;
  label: L;
  type: AdmissionsFieldType;
  options?: L[];
  /** Only roles that may see this group get the value (shared/sensitive.ts). */
  sensitive?: SensitiveGroup;
  /** Belongs to one university only (portal login, exam number): never copied to other items. */
  perItem?: boolean;
  half?: boolean;
  /** The student can't send this part of their anket without it. Staff can still save without it. */
  required?: boolean;
}
export interface AdmissionsSection { id: string; title: L; hint?: L; fields: AdmissionsField[] }

const l = (mn: string, en: string, ko: string): L => ({ mn, en, ko });
const f = (key: string, label: L, type: AdmissionsFieldType = 'text', extra: Partial<AdmissionsField> = {}): AdmissionsField => ({ key, label, type, ...extra });
const YES_NO = [l('Тийм', 'Yes', '예'), l('Үгүй', 'No', '아니오')];

export const ADMISSIONS: AdmissionsSection[] = [
  {
    id: 'personal', title: l('Хувийн мэдээлэл', 'Personal details', '개인 정보'),
    fields: [
      f('lastNameLatin', l('Овог (латинаар)', 'Surname (Latin)', '성 (영문)'), 'text', { required: true, half: true }),
      f('firstNameLatin', l('Нэр (латинаар)', 'Given name (Latin)', '이름 (영문)'), 'text', { required: true, half: true }),
      f('nameKorean', l('Нэр (солонгосоор)', 'Name in Korean', '한글 이름'), 'text', { half: true }),
      f('gender', l('Хүйс', 'Sex', '성별'), 'select', { required: true, half: true, options: [l('Эрэгтэй', 'Male', '남'), l('Эмэгтэй', 'Female', '여')] }),
      f('birthDate', l('Төрсөн огноо', 'Date of birth', '생년월일'), 'date', { required: true, half: true }),
      f('nationality', l('Иргэншил', 'Nationality', '국적'), 'text', { required: true, half: true }),
      f('passportNo', l('Гадаад пасспортын дугаар', 'Passport number', '여권번호'), 'text', { required: true, half: true, sensitive: 'identity' }),
      f('passportExpiry', l('Пасспорт дуусах огноо', 'Passport expiry', '여권 만료일'), 'date', { required: true, half: true, sensitive: 'identity' }),
      f('registrationNo', l('Регистрийн дугаар', 'National ID number', '주민등록번호'), 'text', { half: true, sensitive: 'identity' }),
      f('arcNo', l('Гадаадын иргэний үнэмлэхний дугаар (Солонгос)', 'Alien registration no. (Korea)', '외국인등록번호'), 'text', { half: true, sensitive: 'identity' }),
      f('phoneKr', l('Солонгос дахь утас', 'Phone in Korea', '한국 연락처'), 'phone', { half: true }),
      f('email', l('И-мэйл', 'E-mail', '이메일'), 'email', { required: true, half: true }),
      f('addressKr', l('Солонгос дахь хаяг', 'Address in Korea', '한국 주소'), 'textarea'),
      f('addressMn', l('Монгол дахь хаяг', 'Address in Mongolia', '몽골 주소'), 'textarea', { required: true }),
    ],
  },
  {
    id: 'education', title: l('Боловсрол', 'Education', '학력'),
    fields: [
      f('highSchool', l('Төгссөн ахлах сургууль', 'High school', '출신 고등학교'), 'text', { required: true }),
      f('highSchoolYear', l('Төгссөн он', 'Year graduated', '졸업 연도'), 'text', { required: true, half: true }),
      f('highSchoolGpa', l('Голч дүн (GPA)', 'GPA', '내신 평점'), 'text', { half: true }),
      f('university', l('Их, дээд сургууль (байгаа бол)', 'University (if any)', '대학교 (해당 시)'), 'text'),
      f('universityMajor', l('Мэргэжил', 'Major', '전공'), 'text', { half: true }),
      f('universityYears', l('Суралцсан хугацаа', 'Years attended', '재학 기간'), 'text', { half: true }),
      f('universityGpa', l('Голч дүн (их сургууль)', 'University GPA', '대학 평점'), 'text', { half: true }),
      f('langSchool', l('Хэлний бэлтгэлийн сургууль', 'Language school', '어학당'), 'text', { half: true }),
      f('langSchoolPeriod', l('Хэлний бэлтгэлд суралцсан хугацаа', 'Language school period', '어학연수 기간'), 'text'),
    ],
  },
  {
    id: 'family', title: l('Гэр бүл, холбоо барих', 'Family and contacts', '가족 및 연락처'),
    fields: [
      f('fatherName', l('Эцгийн овог нэр', "Father's name", '부 성명'), 'text', { half: true }),
      f('fatherPhone', l('Эцгийн утас', "Father's phone", '부 연락처'), 'phone', { half: true }),
      f('fatherJob', l('Эцгийн ажил', "Father's occupation", '부 직업'), 'text', { half: true }),
      f('fatherBirth', l('Эцгийн төрсөн огноо', "Father's date of birth", '부 생년월일'), 'date', { half: true }),
      f('motherName', l('Эхийн овог нэр', "Mother's name", '모 성명'), 'text', { half: true }),
      f('motherPhone', l('Эхийн утас', "Mother's phone", '모 연락처'), 'phone', { half: true }),
      f('motherJob', l('Эхийн ажил', "Mother's occupation", '모 직업'), 'text', { half: true }),
      f('motherBirth', l('Эхийн төрсөн огноо', "Mother's date of birth", '모 생년월일'), 'date', { half: true }),
      f('emergencyName', l('Яаралтай үед холбоо барих хүн', 'Emergency contact', '비상 연락처 성명'), 'text', { required: true, half: true }),
      f('emergencyRelation', l('Таны хэн болох', 'Relationship', '관계'), 'text', { required: true, half: true }),
      f('emergencyPhone', l('Яаралтай үеийн утас', 'Emergency phone', '비상 연락처'), 'phone', { required: true, half: true }),
    ],
  },
  {
    id: 'language', title: l('Хэлний мэдээлэл', 'Language', '어학 능력'),
    fields: [
      f('topikLevel', l('TOPIK түвшин', 'TOPIK level', 'TOPIK 급수'), 'select', { half: true, options: ['1', '2', '3', '4', '5', '6'].map((n) => l(`${n}-р түвшин`, `Level ${n}`, `${n}급`)) }),
      f('topikDate', l('TOPIK өгсөн огноо', 'TOPIK date', 'TOPIK 응시일'), 'date', { half: true }),
      f('topikNo', l('TOPIK шалгалтын дугаар', 'TOPIK test number', 'TOPIK 수험번호'), 'text', { half: true }),
      f('englishTest', l('Англи хэлний оноо (IELTS/TOEFL)', 'English score (IELTS/TOEFL)', '영어 성적'), 'text', { half: true }),
      f('otherLanguage', l('Бусад хэлний мэдлэг', 'Other languages', '기타 언어'), 'text'),
    ],
  },
  {
    id: 'finance', title: l('Санхүү, батлан даагч', 'Finances and sponsor', '재정 및 보증인'),
    fields: [
      f('sponsorName', l('Батлан даагчийн овог нэр', "Sponsor's name", '재정보증인 성명'), 'text', { required: true, half: true }),
      f('sponsorRelation', l('Таны хэн болох', 'Relationship', '관계'), 'text', { required: true, half: true }),
      f('sponsorJob', l('Батлан даагчийн ажил, албан тушаал', "Sponsor's job", '보증인 직업'), 'text', { required: true }),
      f('bankBalanceOwner', l('Банкны баталгаа хэний нэр дээр', 'Bank statement holder', '잔고증명 명의'), 'text', { half: true, sensitive: 'financial' }),
      f('bankBalance', l('Банкны баталгааны дүн', 'Bank statement amount', '잔고 금액'), 'text', { half: true, sensitive: 'financial' }),
    ],
  },
  {
    id: 'history', title: l('Виз, өмнөх түүх', 'Visa and history', '비자 및 이력'),
    hint: l('Зөвхөн эрх бүхий ажилтанд харагдана.', 'Visible only to staff allowed to see it.', '권한이 있는 직원만 볼 수 있습니다.'),
    fields: [
      f('visaType', l('Одоогийн визний ангилал', 'Current visa type', '현재 체류자격'), 'text', { half: true, sensitive: 'immigration' }),
      f('visaExpiry', l('Виз дуусах огноо', 'Visa expiry', '체류 만료일'), 'date', { half: true, sensitive: 'immigration' }),
      f('visaRefused', l('Солонгосын виз татгалзуулж байсан эсэх', 'Ever refused a Korean visa', '비자 거절 이력'), 'yesno', { required: true, half: true, sensitive: 'immigration', options: YES_NO }),
      f('illegalStay', l('Хууль бусаар оршин сууж байсан эсэх', 'Ever overstayed', '불법체류 이력'), 'yesno', { required: true, half: true, sensitive: 'immigration', options: YES_NO }),
    ],
  },
  {
    id: 'portal', title: l('Энэ сургуулийн онлайн бүртгэл', 'This university’s online application', '이 대학 온라인 접수'),
    hint: l('Зөвхөн энэ сургуульд хамаарна, бусад сургууль руу хуулагдахгүй.', 'For this university only; not copied to others.', '이 대학에만 해당하며 복사되지 않습니다.'),
    fields: [
      f('portalId', l('Портал нэвтрэх нэр', 'Portal login', '포털 아이디'), 'text', { half: true, perItem: true }),
      f('portalPassword', l('Портал нууц үг', 'Portal password', '포털 비밀번호'), 'text', { half: true, perItem: true, sensitive: 'credentials' }),
      f('applicationNo', l('Бүртгэлийн / шалгалтын дугаар', 'Application / exam number', '수험번호'), 'text', { half: true, perItem: true }),
      f('appliedAt', l('Бүртгэл илгээсэн огноо', 'Submitted on', '접수일'), 'date', { half: true, perItem: true }),
      f('interviewAt', l('Ярилцлагын огноо', 'Interview date', '면접일'), 'datetime', { half: true, perItem: true }),
      f('examAt', l('Шалгалтын огноо', 'Exam date', '시험일'), 'datetime', { half: true, perItem: true }),
      f('resultAt', l('Хариу гарах огноо', 'Result date', '합격 발표일'), 'date', { half: true, perItem: true }),
      f('portalNote', l('Тэмдэглэл', 'Notes', '메모'), 'textarea', { perItem: true }),
    ],
  },
];

export const ADMISSIONS_FIELDS = ADMISSIONS.flatMap((s) => s.fields);
export const admissionsField = (key: string) => ADMISSIONS_FIELDS.find((x) => x.key === key);

/** Keep only known keys, as short strings; drop what the person may not see. */
export function cleanAdmissions(input: unknown, allowed: SensitiveGroup[]): Record<string, string> {
  const out: Record<string, string> = {};
  if (!input || typeof input !== 'object') return out;
  for (const [k, v] of Object.entries(input as Record<string, unknown>)) {
    const d = admissionsField(k);
    if (!d || (d.sensitive && !allowed.includes(d.sensitive))) continue;
    out[k] = v === null || v === undefined ? '' : String(v).slice(0, d.type === 'textarea' ? 2000 : 200);
  }
  return out;
}

/** How many of the fields this person can see are filled. */
export function admissionsProgress(data: Record<string, string> | undefined, allowed: SensitiveGroup[]) {
  const fields = ADMISSIONS_FIELDS.filter((x) => !x.sensitive || allowed.includes(x.sensitive));
  return { done: fields.filter((x) => (data?.[x.key] || '').trim()).length, total: fields.length };
}

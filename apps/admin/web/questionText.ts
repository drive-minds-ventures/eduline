// The simple view asks one question at a time. Bitrix24's field labels are written for the portal ("⭐ Онлайн бүртгэл
// хийсэн эсэх", "Comment", "... - FILE"); these are the same questions in plain words. Keyed by "<entityTypeId>:<code>"
// (fields.csv). A field without a line here shows its label with the robot marks (⭐ ❤️) and suffixes taken off.
import { useT } from './i18n';
import { nice } from '../shared/text';

type Q = { mn: string; en: string };
const Q = (mn: string, en: string): Q => ({ mn, en });

export const QUESTIONS: Record<string, Q> = {
  // D2 Mongolia (1046)
  '1046:UF_CRM_11_1785668237': Q('Оюутан энэ сургуулийг сонгосон уу?', 'Did the student choose this school?'),
  '1046:UF_CRM_11_1786349816': Q('Шуудангийн тухай тэмдэглэл (жишээ нь илгээмжийн дугаар)', 'A note about the post (e.g. tracking number)'),
  '1046:UF_CRM_11_1786948853': Q('Шуудан сургууль дээр хэзээ очих вэ?', 'When will the post reach the school?'),
  '1046:UF_CRM_11_1786949557': Q('Материал бүрэн үү?', 'Are the documents complete?'),
  '1046:UF_CRM_11_1788692381632': Q('Сургуульдаа тэнцсэн үү?', 'Was the student accepted?'),
  '1046:UF_CRM_11_1792007956428': Q('Материал бүрдүүлж дууссан уу?', 'Are all the documents collected?'),
  '1046:UF_CRM_11_1792007986355': Q('Онлайн бүртгэлийг хийсэн үү?', 'Is the online application submitted?'),
  '1046:UF_CRM_11_1792008011254': Q('Ярилцлагад орсон уу?', 'Did the student have the interview?'),
  '1046:UF_CRM_11_1792008430332': Q('Материалыг илгээсэн үү?', 'Have the documents been sent?'),
  '1046:UF_CRM_11_1792008453819': Q('Материалыг хэзээ илгээсэн бэ?', 'When were the documents sent?'),
  '1046:UF_CRM_11_1792013433652': Q('Дотуур байрны бүртгэлийг хийсэн үү?', 'Is the dorm registration done?'),
  '1046:UF_CRM_11_1792013597956': Q('Сургалтын төлбөрөө төлсөн үү?', 'Is the tuition paid?'),
  '1046:UF_CRM_11_1792013666372': Q('Сургалтын төлбөрийн баримтыг оруулна уу', 'Upload the tuition receipt'),
  '1046:UF_CRM_11_1792015589588': Q('Зуучлалын төлбөрийг яаж төлсөн бэ?', 'How was the agency fee paid?'),
  '1046:UF_CRM_11_1792015603677': Q('Зуучлалын төлбөрийг хэзээ төлсөн бэ?', 'When was the agency fee paid?'),
  '1046:UF_CRM_11_1792016893294': Q('Визний материал бүрэн үү?', 'Are the visa documents complete?'),
  '1046:UF_CRM_11_1792016967010': Q('Онгоцны тийз захиалах уу?', 'Should we book the flight?'),
  '1046:UF_CRM_11_1792017834774': Q('Виз гарсан уу?', 'Was the visa issued?'),
  '1046:UF_CRM_11_1792220306710': Q('Soongsil-ийн үл хөдлөхийн гэрээ хийсэн үү?', 'Is Soongsil’s property contract signed?'),
  '1046:UF_CRM_11_1792220886542': Q('Сургуулийн тэнцсэн бичгийг оруулна уу', 'Upload the acceptance letter'),
  '1046:UF_CRM_11_KR_NUMBER': Q('Солонгос утасны дугаар', 'Korean phone number'),
  '1046:UF_CRM_11_KR_NUM_FEE': Q('Дугаар холбосны төлбөр хэд вэ?', 'How much was the SIM connection fee?'),
  // D4 (1042)
  '1042:UF_CRM_9_1787546916': Q('Дотуур байранд орох уу?', 'Will the student live in the dorm?'),
  '1042:UF_CRM_9_1787827666520': Q('Сургалтын төлбөрийн нэхэмжлэлийг оруулна уу', 'Upload the tuition invoice'),
  '1042:UF_CRM_9_1787827741481': Q('Сургалтын төлбөрийн баримтыг оруулна уу', 'Upload the tuition receipt'),
  '1042:UF_CRM_9_1787827791660': Q('Дотуур байрны нэхэмжлэлийг оруулна уу', 'Upload the dorm invoice'),
  '1042:UF_CRM_9_1787827811776': Q('Дотуур байрны төлбөрийн баримтыг оруулна уу', 'Upload the dorm fee receipt'),
  '1042:UF_CRM_9_DORM_RECEIPT': Q('Дотуур байрны төлбөрийн баримтыг оруулна уу', 'Upload the dorm fee receipt'),
  '1042:UF_CRM_9_1787829180581': Q('Сургуулийн урилгыг оруулна уу', 'Upload the school’s invitation'),
  '1042:UF_CRM_9_1787829470836': Q('Энэ сургууль ярилцлага авдаг уу?', 'Does this school hold an interview?'),
  '1042:UF_CRM_9_1787832157192': Q('Үл хөдлөхийн барьцааны гэрээг оруулна уу', 'Upload the property collateral contract'),
  '1042:UF_CRM_9_1787832204279': Q('Үл хөдлөхийн гэрээг хэзээ хийсэн бэ?', 'When was the property contract signed?'),
  '1042:UF_CRM_9_1787845538613': Q('Түвшин тогтоох шалгалт өгөх үү?', 'Will the student take the placement test?'),
  '1042:UF_CRM_9_1787908663068': Q('Зуучлалын төлбөрийг яаж төлөх вэ?', 'How will the agency fee be paid?'),
  '1042:UF_CRM_9_1788074866': Q('Сургуулийн сайтын нэвтрэх нэр, нууц үг', 'Login and password for the school’s site'),
  '1042:UF_CRM_9_1788075919': Q('Суралцуулах гэрээний дугаар', 'Study contract number'),
  '1042:UF_CRM_9_1788077676': Q('Үл хөдлөхийн гэрээ хийсэн үү?', 'Is the property contract signed?'),
  '1042:UF_CRM_9_1788694781584': Q('Сургууль ямар хариу өгсөн бэ?', 'What did the school answer?'),
  '1042:UF_CRM_9_1788697631068': Q('Аль ээлжид суралцах вэ?', 'Which intake is the student in?'),
  '1042:UF_CRM_9_1789662424167': Q('Визний ангилал аль вэ?', 'Which visa type?'),
  '1042:UF_CRM_9_1790840119624': Q('Элсэлтийн материал бүрэн үү?', 'Are the admission documents complete?'),
  '1042:UF_CRM_9_1790853128642': Q('Онлайн бүртгэлийг хийсэн үү?', 'Is the online application submitted?'),
  '1042:UF_CRM_9_1790853995437': Q('Ярилцлагад орсон уу?', 'Did the student have the interview?'),
  '1042:UF_CRM_9_1790878221624': Q('Визний материал бүрэн үү?', 'Are the visa documents complete?'),
  '1042:UF_CRM_9_1790878470090': Q('Виз гарсан уу?', 'Was the visa issued?'),
  '1042:UF_CRM_9_1790883872247': Q('Зуучлалын төлбөрөө төлсөн үү?', 'Is the agency fee paid?'),
  '1042:UF_CRM_9_1790891565250': Q('Сим карт авах уу?', 'Does the student want a SIM card?'),
  '1042:UF_CRM_9_1790891881935': Q('Солонгос руу явсан уу?', 'Has the student left for Korea?'),
  '1042:UF_CRM_9_DORM_REG_DONE': Q('Дотуур байрны бүртгэлийг хийсэн үү?', 'Is the dorm registration done?'),
  '1042:UF_CRM_9_LEVEL_TEST_DONE': Q('Түвшин тогтоох шалгалтаа өгсөн үү?', 'Did the student take the placement test?'),
  '1042:UF_CRM_9_KR_NUMBER': Q('Солонгос утасны дугаар', 'Korean phone number'),
  '1042:UF_CRM_9_KR_NUM_FEE': Q('Дугаар холбосны төлбөр хэд вэ?', 'How much was the SIM connection fee?'),
  // D2 Korea (1050)
  '1050:UF_CRM_13_1789177741402': Q('Монголоос материалыг илгээсэн үү?', 'Were the documents sent from Mongolia?'),
  '1050:UF_CRM_13_1791989696842': Q('Солонгосоос бүрдүүлэх материал бүрэн үү?', 'Are the documents from Korea complete?'),
  '1050:UF_CRM_13_1791991270094': Q('Онлайн бүртгэлийг хийсэн үү?', 'Is the online application submitted?'),
  '1050:UF_CRM_13_1791991306425': Q('Сургууль ямар хариу өгсөн бэ?', 'What did the school answer?'),
  '1050:UF_CRM_13_1791996847059': Q('Оюутан энэ сургуулийг сонгосон уу?', 'Did the student choose this school?'),
  '1050:UF_CRM_13_1792000384759': Q('Сургалтын төлбөрөө төлсөн үү?', 'Is the tuition paid?'),
  '1050:UF_CRM_13_1792000467223': Q('Сургуульдаа элсэн орсон уу?', 'Did the student enrol?'),
  '1050:UF_CRM_13_1792001051030': Q('Яагаад элсэн ороогүй вэ?', 'Why didn’t the student enrol?'),
  '1050:UF_CRM_13_1792002447043': Q('Ярилцлагад орсон уу?', 'Did the student have the interview?'),
  // Deals (D2 Mongolia, D2 Korea, D4)
  '2:UF_CRM_1779887855': Q('Өмнө нь Солонгосын виз мэдүүлж байсан уу?', 'Has the student applied for a Korean visa before?'),
  '2:UF_CRM_1779949846': Q('Эцэг эх нь Солонгост хууль бусаар байж байсан уу?', 'Did a parent ever stay in Korea illegally?'),
  '2:UF_CRM_1785406192': Q('Аль сургуульд орох вэ?', 'Which school will the student apply to?'),
  '2:UF_CRM_1787655271': Q('Аль сургуульд орох вэ?', 'Which school will the student apply to?'),
  '2:UF_CRM_1785654583': Q('Аль онд элсэх вэ?', 'Which year will the student start?'),
  '2:UF_CRM_1785654620': Q('Аль улиралд элсэх вэ?', 'Which semester will the student start?'),
  '2:UF_CRM_1785657202': Q('Ямар хөтөлбөрт элсэх вэ?', 'Which programme?'),
  '2:UF_CRM_1785660288': Q('Хариуцах зөвлөх хэн бэ?', 'Who is the consultant?'),
  '2:UF_CRM_1787840057199': Q('Бүртгэлийн хураамжийг яаж төлсөн бэ?', 'How was the registration fee paid?'),
  '2:UF_CRM_1789377157591': Q('Бүртгэлийн хураамжийг яаж төлсөн бэ?', 'How was the registration fee paid?'),
  '2:UF_CRM_1788509955192': Q('Яагаад бүртгэх боломжгүй вэ?', 'Why can’t the student be registered?'),
  '2:UF_CRM_1789181770267': Q('Бүртгэлийн хураамжийг хэзээ төлсөн бэ?', 'When was the registration fee paid?'),
  '2:UF_CRM_1789722943': Q('Ямар мэргэжлээр суралцах вэ?', 'Which major?'),
  '2:UF_CRM_1790060023414': Q('Зөвлөгөөг хэзээ өгсөн бэ?', 'When was the consultation?'),
  '2:UF_CRM_1790518341559': Q('Гэрээг яаж байгуулах вэ?', 'How will the contract be signed?'),
  '2:UF_CRM_1795160621745': Q('Гэрээ баталгаажсан уу?', 'Is the contract confirmed?'),
  '2:UF_CRM_1795352324': Q('Ямар хэлээр суралцах вэ?', 'In which language will the student study?'),
};

/** A Bitrix24 label without the robot marks and export suffixes: "⭐ Онлайн бүртгэл - FILE" → "Онлайн бүртгэл". */
export const cleanLabel = (label: string) => nice(label).replace(/[⭐❤️\uFE0F]/gu, '').replace(/\s*-\s*FILE\s*$/i, '').replace(/\s+/g, ' ').trim();

/** The plain question for a field, or its cleaned label. Korean screens use the English line. */
export function useQuestion() {
  const { lang } = useT();
  return (et: number, code: string, label: string | undefined) => {
    const q = QUESTIONS[`${et}:${code}`];
    return q ? (lang === 'mn' ? q.mn : q.en) : cleanLabel(label || code);
  };
}

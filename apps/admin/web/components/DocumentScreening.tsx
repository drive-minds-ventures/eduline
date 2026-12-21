import type { StaffDocument } from '@eduline/api';

const reasons: Record<string, [string, string, string]> = {
  implausible: ['Дуусах огноог нягтална уу', 'Unusually distant expiry. Confirm the date', '만료일 재확인'],
  mrz: ['Паспортын доод хоёр мөрийг нягтална уу', 'Check passport machine-readable lines', '여권 기계판독 영역 확인'],
  police: ['Эрүүгийн лавлагааны огноо, агуулгыг шалгана уу', 'Check police certificate date and contents', '범죄경력 증명서 확인'],
  tb: ['Сүрьеэгийн шинжилгээний огноо, эмнэлгийг нягтална уу', 'Check TB test date and issuing clinic', '결핵 검사일 및 기관 확인'],
  fee: ['Хураамжийн дүн, валют, төлсөн баримтыг нягтална уу', 'Check fee receipt, amount and currency', '납부 금액, 통화 및 영수증 확인'],
  invitation: ['Урилга, сургууль, элсэлтийн хугацааг нягтална уу', 'Confirm invitation, school and intake', '초청장, 학교 및 입학 시기 확인'],
  achievement: ['Шагнал, сайн дурын ажил, онооны нотолгоог нягтална уу', 'Check award, volunteer or score evidence', '수상, 봉사 및 성적 증빙 확인'],
  pending: ['Огноог шалгаж байна', 'Reading dates', '날짜 확인 중'],
  delayed: ['Шалгалт саатсан', 'Scan delayed', '분석 지연'],
  date_ok: ['Дуусах хугацаа хэтрээгүй', 'Expiry date has not passed', '유효기간 이내'],
  expired: ['Хугацаа дууссан', 'Expired', '기간 만료'],
  future: ['Олгосон эсвэл шалгалтын огноо ирээдүйд байна', 'Future issue or test date', '발급일 또는 시험일이 미래입니다'],
  inverted: ['Дуусах огноо олгосон огнооноос өмнө байна', 'Expiry precedes issue', '만료일이 발급일보다 빠릅니다'],
  unclear: ['Огноо тодорхойгүй эсвэл зөрүүтэй', 'Unclear or conflicting dates', '날짜 불명확 또는 불일치'],
  missing: ['Дуусах огноо олдсонгүй', 'Expiry date missing', '만료일 없음'],
  unreadable: ['Файлыг уншиж чадсангүй', 'Could not read file', '파일 판독 실패'],
  type: ['Баримтын төрлийг баталгаажуулна уу', 'Check document type', '문서 종류 확인'],
  visa: ['Виз мэдүүлэхээс өмнөх 10 хоногт багтсан эсэх', 'Check 10-day window before visa appointment', '비자 신청 전 10일 이내인지 확인'],
  visual: ['Зураг, хэмжээ, агуулгыг шалгана уу', 'Inspect image, dimensions and content', '사진, 크기 및 내용 확인'],
  balance: ['Үлдэгдэл сургуулийн шаардсан дүнгээс бага байна', 'Balance below school minimum', '학교 기준 잔액 미달'],
  application: ['Маягтын бүрдэл, гарын үсгийг шалгана уу', 'Check completeness and signature', '작성 내용 및 서명 확인'],
  travel: ['Хил нэвтэрсэн бүртгэлийн хугацааг шалгана уу', 'Check travel history period', '출입국 기록 기간 확인'],
  finance: ['Дүн, хугацаа, данс эзэмшигчийг шалгана уу', 'Check amount, period and account holder', '금액, 기간 및 예금주 확인'],
  employment: ['Ажил олгогч, огноо, гарын үсгийг шалгана уу', 'Check employer, date and signature', '고용주, 날짜 및 서명 확인'],
  score: ['Оноо болон хүчинтэй хугацааг шалгана уу', 'Check score and validity period', '점수 및 유효기간 확인'],
  ielts: ['IELTS өгснөөс хойш 2 жил өнгөрсөн', 'IELTS test over two years old', 'IELTS 시험 후 2년 경과'],
  academic: ['Сургууль, дүн, тамгыг шалгана уу', 'Check institution, grades and seal', '학교, 성적 및 직인 확인'],
  family: ['Гэр бүлийн мэдээлэл, бүрдлийг шалгана уу', 'Check family details and completeness', '가족 정보 및 구비 서류 확인'],
  health: ['Хамрах хугацаа, шаардлагыг шалгана уу', 'Check coverage dates and requirements', '적용 기간과 요건 확인'],
  apostille: ['Апостиль болон хавсралтыг шалгана уу', 'Check apostille and attachments', '아포스티유 및 첨부 서류 확인'],
  manual: ['Тусгай шаардлагыг шалгана уу', 'Check specific requirements', '세부 요건 확인'],
};

export function DocumentScreening({ file, lang }: { file?: StaffDocument; lang: 'mn' | 'en' | 'ko' }) {
  if (!file?.ocrReason) return null;
  const i = { mn: 0, en: 1, ko: 2 }[lang];
  const review = !['pending', 'date_ok'].includes(file.ocrReason);
  return <small style={{ display: 'block', whiteSpace: 'normal', color: review ? '#994300' : undefined }}>
    <strong>{review ? ['Гараар шалгана уу', 'Manual review requested', '수동 검토 요청'][i] : 'OCR'}</strong>
    {' · '}{(reasons[file.ocrReason] ?? reasons.manual)[i]}
    {file.issuedOn && ' · ' + ['Олгосон', 'Issued', '발급'][i] + ' ' + file.issuedOn}
    {file.expiresOn && ' · ' + ['Дуусах', 'Expires', '만료'][i] + ' ' + file.expiresOn}
  </small>;
}

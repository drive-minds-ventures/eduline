// Words for Settings → Form links: the registration forms' links, and consultants' own links (backend crm/forms*.go).
import { useT } from './i18n';

interface FormLinksText {
  nav: string; intro: string; general: string; generalHint: string; consultants: string; consultantsHint: string;
  add: string; addTitle: string; person: string; pickPerson: string; forms: string; save: string; cancel: string;
  copy: string; copied: string; off: string; on: string; turnOff: string; turnOn: string; newLink: string; remove: string;
  confirmNewLink: (name: string) => string; confirmRemove: (name: string) => string; offHint: string;
  empty: string; saved: string; added: string; edit: string;
  closed: string; closedHint: string;
}

const mn: FormLinksText = {
  nav: 'Формын холбоос',
  intro: 'Бүртгэлийн формуудыг оюутанд илгээх холбоосууд. Зөвлөхийн холбоосоор бөглөсөн шинэ оюутан тэр зөвлөхөд очно.',
  general: 'Ерөнхий холбоос', generalHint: 'Хэн ч бөглөж болно. Шинэ хэлэлцээр урсгалын энгийн хариуцагчид очно.',
  consultants: 'Зөвлөхийн холбоос', consultantsHint: 'Ажлаас гарсан зөвлөхийг устгалгүй унтраана. Холбоос гадагш алдагдвал «Шинэ холбоос» дарна.',
  add: 'Зөвлөх нэмэх', addTitle: 'Зөвлөхөд холбоос өгөх', person: 'Хүн (Bitrix24)', pickPerson: 'Сонгоно уу', forms: 'Формууд',
  save: 'Хадгалах', cancel: 'Болих', copy: 'Хуулах', copied: 'Холбоос хуулагдлаа',
  off: 'Идэвхгүй', on: 'Идэвхтэй', turnOff: 'Унтраах', turnOn: 'Идэвхжүүлэх', newLink: 'Шинэ холбоос', remove: 'Устгах',
  confirmNewLink: (n) => `${n}-д шинэ холбоос үүсгэх үү? Хуучин холбоос ажилласаар байх ч оюутныг энэ зөвлөхөд оноохоо болино.`,
  confirmRemove: (n) => `${n}-г жагсаалтаас устгах уу? Ажлаас гарсан бол устгахын оронд унтраана уу.`,
  offHint: 'Холбоос нь ажиллана, гэхдээ шинэ оюутныг энэ зөвлөхөд оноохгүй.',
  empty: 'Одоогоор зөвлөхийн холбоос алга.', saved: 'Хадгаллаа', added: 'Зөвлөх нэмэгдлээ', edit: 'Засах',
  closed: 'Формууд одоогоор хаалттай байна', closedHint: 'Холбоосыг оюутанд бүү илгээгээрэй: нээгдэх хүртэл «Хуудас олдсонгүй» гэж гарна.',
};

const en: FormLinksText = {
  nav: 'Form links',
  intro: "Links to send students for the registration forms. A new student who fills a consultant's link goes to that consultant.",
  general: 'General links', generalHint: "Anyone can fill these. A new deal goes to the pipeline's usual responsible person.",
  consultants: "Consultants' links", consultantsHint: 'Switch off someone who leaves instead of removing them. If a link leaks, make a new one.',
  add: 'Add consultant', addTitle: 'Give a consultant their links', person: 'Person (Bitrix24)', pickPerson: 'Choose', forms: 'Forms',
  save: 'Save', cancel: 'Cancel', copy: 'Copy', copied: 'Link copied',
  off: 'Off', on: 'On', turnOff: 'Switch off', turnOn: 'Switch on', newLink: 'New link', remove: 'Remove',
  confirmNewLink: (n) => `Make new links for ${n}? The old ones keep working but no longer give students to this consultant.`,
  confirmRemove: (n) => `Remove ${n} from the list? If they left, switch them off instead.`,
  offHint: 'The links still work, but new students are not given to this consultant.',
  empty: "No consultants' links yet.", saved: 'Saved', added: 'Consultant added', edit: 'Edit',
  closed: 'The forms are not open yet', closedHint: "Don't send these links to students yet: until the forms are opened they show \"page not found\".",
};

export function useFormLinksText(): FormLinksText {
  const { lang } = useT();
  return lang === 'mn' ? mn : en;
}

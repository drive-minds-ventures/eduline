// Words for the guided tours (tour.ts says what each step points at). Mongolian first; Korean uses English.
import { useT } from './i18n';
import type { TourCtx, TourId } from './tour';

export interface StepText { title: string; body: string | ((c: TourCtx) => string) }

const mnHomes: Record<string, string> = {
  consultant: 'Өнөөдөр хийх ажил: таны хамгийн яаралтай ажил дээрээ. «Эхлэх» дарвал нэг нэгээр нь нээнэ.',
  manager: 'Багийн тойм: шат бүрт хэдэн сурагч, энэ долоо хоногийн гэрээ, удааширсан сурагчид. «Миний ажил» таны өөрийн сурагчид.',
  payments: 'Төлбөрийн дараалал: шалгах ёстой шилжүүлэг, нэхэмжлэл. Хамгийн хуучин нь дээрээ.',
  documents: 'Бичиг баримтын дараалал: орчуулах, шалгах, Солонгос руу илгээх материал.',
  phones: 'KT утасны хүсэлтүүд: шинэ хүсэлт, төлбөр, шилжүүлэг.',
  intake: 'Шинэ хүсэлтүүд: аппаас болон сайтаас ирсэн сурагчид. Холбогдоод зөвлөх рүү шилжүүлнэ.',
  schools: 'Сургуулийн дараалал: сургууль руу илгээх, хариу хүлээж буй материал.',
  collateral: 'Барьцааны дараалал: хүлээн авах, буцаах барьцаа.',
  approvals: 'Батлах хүсэлтүүд: таны шийдвэр хүлээж буй зүйлс.',
  director: 'Бүх багийн тойм: идэвхтэй сурагч, энэ долоо хоногийн гэрээ, хоцорсон сурагчид. Мөр дээр дарвал тэр багийг нээнэ.',
};

const enHomes: Record<string, string> = {
  consultant: 'Today: your most urgent work on top. «Start» opens them one by one.',
  manager: "Team overview: students per stage, this week's contracts, students who stalled. «My work» is your own students.",
  payments: 'Payments queue: transfers and invoices to check, oldest first.',
  documents: 'Documents queue: papers to translate, check and send to Korea.',
  phones: 'KT phone requests: new requests, bills, transfers.',
  intake: 'New requests: students from the app and the website. Reach them, then pass them to a consultant.',
  schools: 'Schools queue: papers to send to schools and answers to wait for.',
  collateral: 'Collateral queue: deposits to take in and give back.',
  approvals: 'Approvals: things waiting for your decision.',
  director: "Every team's numbers: active students, this week's contracts, late students. Click a row to open that team.",
};

const mn = {
  ui: {
    next: 'Дараагийнх', back: 'Буцах', skip: 'Алгасах', done: 'Дуусгах', close: 'Хаах',
    step: (i: number, n: number) => `${i}/${n}`,
    clickHint: 'Тодруулсан хэсэг дээр дарна уу',
    waitHint: 'Хийж дуусахад автоматаар үргэлжилнэ',
    nextTour: (title: string) => `Дараагийнх: ${title}`,
    guidesTitle: 'Гарын авлага', guidesLead: 'Товч бүрийг зааж, алхам алхмаар хөтөлнө. Хүссэн үедээ дахин үзнэ.',
    start: 'Эхлэх', again: 'Дахин үзэх', finished: 'Үзсэн',
  },
  tours: {
    start: { title: 'Системтэй танилцах', summary: 'Цэсийн товч бүр юунд зориулагдсан бэ. 1 минут.' },
    student: { title: 'Сурагчтай ажиллах', summary: 'Сурагчийн карт нээж, дараагийн алхмаа хийж, шат хөдөлгөх.' },
    process: { title: 'Сурагчийн явц', summary: 'Гэрээ хүртэлх ба гэрээний дараах шатууд, аппад сурагч юу харах вэ.' },
  } satisfies Record<TourId, { title: string; summary: string }>,
  steps: {
    'start.welcome': { title: 'Тавтай морил!', body: (c) => `${c.name ? `Сайн байна уу, ${c.name}. ` : ''}Энэ бол Eduline Team: Bitrix24-ийн мэдээллийг илүү энгийн харуулдаг ажлын самбар. Гол товчнуудтай нэг минутад танилцуулъя.` },
    'start.team': { title: 'Таны баг', body: 'Цэс, нүүр хуудас таны багаас хамаарна. Хэд хэдэн багт байгаа бол энд дарж солино.' },
    'start.home': { title: 'Нүүр хуудас', body: (c) => mnHomes[c.home] || mnHomes.consultant },
    'start.students': { title: 'Сурагчид', body: 'Таны бүх сурагч. Дээд талын товчоор шатаар нь шүүж, нэр, утсаар хайна.' },
    'start.classes': { title: 'Ангиуд', body: 'Таны ангиуд: ирц бүртгэх, хичээлийн явц, сурагчдын жагсаалт.' },
    'start.calendar': { title: 'Хуваарь', body: 'Ойрын ярилцлага, төлбөрийн хугацаа, материалын эцсийн хугацаа, нислэг. Хугацаа хэтэрсэн нь улаанаар.' },
    'start.journey': { title: 'Сурагчийн явц', body: '1. Гэрээ хүртэл, 2. Гэрээний дараа. Шат бүрт хэдэн сурагч байгааг харна. Дэлгэрэнгүйг «Сурагчийн явц» гарын авлагаас үзнэ.' },
    'start.sheet': { title: 'Хүснэгт', body: 'Excel шиг хүснэгт: шүүлтүүр, багана, олноор нь засах. «Татах» товчоор Excel, CSV руу гаргана.' },
    'start.search': { title: 'Хайлт', body: 'Нэр, утас, имэйлээр хэнийг ч олно. Товчлол: Ctrl K (Mac дээр ⌘ K).' },
    'start.mode': { title: 'Энгийн ба Дэлгэрэнгүй', body: 'Энгийн горим зөвхөн хэрэгтэйг харуулна. Дэлгэрэнгүй горим шатны дугаар, олон шүүлтүүр, нэмэлт хуудсыг нээнэ.' },
    'start.files': { title: 'Файлууд', body: 'Сурагчдын илгээсэн бүх файл нэг дор. Паспорт, ARC, банкны хуулбар энд хадгалагдаж, Bitrix24-т очихгүй.' },
    'start.finance': { title: 'Санхүү', body: 'Төсвийн хүсэлт, төлбөр, цалин. Таны батлах зүйл улаан тоогоор гарна.' },
    'start.kt': { title: 'KT утас', body: 'Сурагчдын KT утасны хүсэлт, төлбөр.' },
    'start.training': { title: 'Сургалт', body: 'Сургалтын анги, түвшин тогтоох шалгалт, ирц.' },
    'start.app': { title: 'Апп', body: 'Оюутны апп: мэдээ нийтлэх, мэдэгдэл илгээх, сургуулиуд, сурагчидтай чатлах. Шинэ мессеж улаан тоогоор гарна.' },
    'start.help': { title: 'Тусламж', body: 'Энэ танилцуулга болон бусад гарын авлагыг эндээс хүссэн үедээ дахин үзнэ.' },
    'start.user': { title: 'Таны бүртгэл', body: 'Хэл солих (Монгол, English, 한국어), мэдэгдэл асаах, гарах.' },
    'start.done': { title: 'Бэлэн боллоо!', body: 'Одоо сурагчтай хэрхэн ажиллахыг үзье: картыг нээж, дараагийн алхмаа хийж, шат хөдөлгөх.' },

    'student.open': { title: 'Сурагч нээх', body: 'Жагсаалтаас нэг сурагч дээр дарж картыг нь нээнэ үү. Жагсаалт хоосон бол дээд талын хайлтаас нэгийг олж нээнэ.' },
    'student.head': { title: 'Сурагчийн карт', body: 'Нэр, утас, имэйл. Утас, имэйл дээр дарвал хуулна. Баруун талын товчоор Bitrix24 дээр нээнэ.' },
    'student.track': { title: 'Хаана явааг', body: 'Шатны зураас: хэдэн шат дууссан, одоо аль шатанд байгаа.' },
    'student.next': { title: 'Одоо хийх', body: 'Дараагийн шатанд хэрэгтэй зүйлсийг асуулт болгон нэг нэгээр нь асууна. Роботууд эдгээрийг уншдаг тул заавал бөглөнө. Бүгдийг бөглөсний дараа доорх товчоор дараагийн шат руу шилжүүлнэ: самбар юу болохыг хэлж, баталгаажуулахыг асууна.' },
    'student.other': { title: 'Өөр шат', body: 'Алгасах, буцаах, эсвэл цуцлах бол энд дарж шатаа сонгоно.' },
    'student.tabs': { title: 'Бүх мэдээлэл', body: 'Дэлгэрэнгүй: бүх талбар. Тэмдэглэл: тэмдэглэл, өөрчлөлтийн түүх. Апп: сурагчийн аппад бөглөсөн мэдээлэл (ногоон цэг = апп ашигладаг).' },
    'student.chat': { title: 'Аппын чат', body: 'Сурагчтай аппаар нь чатлана. Шинэ мессеж ирэхэд цэсэнд улаан тоо гарна.' },
    'student.done': { title: 'Ингээд л болоо', body: 'Шат хөдөлгөхөд сурагчид мэдэгдэл очиж, аппад нь шинэ алхам гарна. Сурагч аппаас шат хөдөлгөж чадахгүй: зөвхөн та.' },

    'process.intro': { title: 'Сурагчийн явц', body: 'Сурагч хоёр үе шат дамжина: 1. Гэрээ хүртэл, 2. Гэрээний дараа. Нэг дүрэм: шатыг зөвхөн ажилтан хөдөлгөнө, апп зөвхөн харуулна.' },
    'process.deal': { title: '1. Гэрээ хүртэл', body: 'Бүртгэл, зөвлөгөө, материал, гэрээ. Энд дарж үзье.' },
    'process.lanes': { title: 'Шат бүр нэг багана', body: 'Шат бүрт хэдэн сурагч байгаа. Шат дээр дарвал тэр шатны сурагчид гарна.' },
    'process.appSteps': { title: 'Аппад сурагч юу харах вэ', body: 'Сурагч 5 алхам харна: Бүртгэл, Сургууль сонгох, Мэдээлэл, Зөвлөгөө, Гэрээ. Эхний 4 нь сурагчийн өөрийн хийснээр явна. 5-р алхамд таны шат нийлнэ: гэрээний шат (4.1) руу шилжүүлэхэд аппад гэрээ нээгдэнэ.' },
    'process.contract': { title: 'Гэрээний өмнө шалгана', body: 'Гэрээний шат руу оруулахын өмнө самбар заавал бөглөх талбаруудыг шалгана: овог нэр, утас, регистр, эцэг эхийн утас, сургууль, элсэх хугацаа. Дутуу бол картан дээр бөглөх эсвэл «Сурагчаас асуух» дарна. 18 хүрээгүй сурагчийн гэрээнд эцэг эх нь гарын үсэг зурна.' },
    'process.payment': { title: 'Төлбөр', body: 'Сурагч төлбөрөө шилжүүлээд аппаас «Төлбөр төлсөн» дарна, зөвлөхөд нь чатаар мэдэгдэл очно. Та шилжүүлгийг шалгаад БАТАЛГААЖСАН болгоно: сургууль бүрт карт үүсч, апп 2-р хэсэгт шилжинэ.' },
    'process.spa': { title: '2. Гэрээний дараа', body: 'Сургууль бүрт нэг карт. Энд дарж үзье.' },
    'process.cards': { title: 'Хэний ээлж вэ', body: 'Картын шошго хэний ээлж болохыг харуулна: ажилтан, сурагч эсвэл сургууль. Баримт бичгийн жагсаалттай шатанд сурагч аппаас файлаа илгээнэ.' },
    'process.dates': { title: 'Чухал огноо', body: 'Ярилцлага, төлбөрийн хугацаа, нислэгийн огноог бөглөвөл сурагчийн аппын нүүрэнд «Чухал огноо» болж гарна. Ойрын огноонуудыг Хуваарь хуудаснаас харна.' },
    'process.done': { title: 'Явцыг ойлголоо', body: 'Тодорхой шатанд юу хийхийг өөрийн багийн гарын авлагаас (docs/staff-guide) уншина уу.' },
  } as Record<string, StepText>,
  homes: mnHomes,
};

export type TourText = typeof mn;

const en: TourText = {
  ui: {
    next: 'Next', back: 'Back', skip: 'Skip', done: 'Finish', close: 'Close',
    step: (i, n) => `${i}/${n}`,
    clickHint: 'Click the highlighted part',
    waitHint: 'Goes on by itself once done',
    nextTour: (title) => `Next: ${title}`,
    guidesTitle: 'Guides', guidesLead: 'Points at each button and walks you through, step by step. Take them again any time.',
    start: 'Start', again: 'Take again', finished: 'Done',
  },
  tours: {
    start: { title: 'Get to know the dashboard', summary: 'What each menu button is for. One minute.' },
    student: { title: 'Work with a student', summary: "Open a student's card, do the next step, move the stage." },
    process: { title: 'Student progress', summary: 'The stages before and after the contract, and what the student sees in the app.' },
  },
  steps: {
    'start.welcome': { title: 'Welcome!', body: (c) => `${c.name ? `Hi ${c.name}. ` : ''}This is Eduline Team: a simpler view of Bitrix24 for your daily work. Here are the main buttons, in one minute.` },
    'start.team': { title: 'Your team', body: 'The menu and the home page follow your team. In more than one team? Switch here.' },
    'start.home': { title: 'Home', body: (c) => enHomes[c.home] || enHomes.consultant },
    'start.students': { title: 'Students', body: 'All your students. Filter by stage with the buttons on top, find by name or phone.' },
    'start.classes': { title: 'Classes', body: 'Your classes: attendance, lessons, the class list.' },
    'start.calendar': { title: 'Calendar', body: 'Upcoming interviews, fee deadlines, paper deadlines, flights. Overdue ones are red.' },
    'start.journey': { title: "Student progress", body: '1. Before the contract, 2. After the contract, with how many students are in each stage. The «Student progress» guide explains it.' },
    'start.sheet': { title: 'Sheet', body: 'A spreadsheet: filters, columns, bulk edit. «Download» exports to Excel or CSV.' },
    'start.search': { title: 'Search', body: 'Find anyone by name, phone or e-mail. Shortcut: Ctrl K (⌘ K on a Mac).' },
    'start.mode': { title: 'Simple and Advanced', body: 'Simple shows only what you need. Advanced adds stage numbers, more filters and extra pages.' },
    'start.files': { title: 'Files', body: 'Every file students sent, in one place. Passport, ARC and bank scans stay here and never go to Bitrix24.' },
    'start.finance': { title: 'Finance', body: 'Budget requests, payments, payroll. What waits for you shows as a red number.' },
    'start.kt': { title: 'KT phones', body: "Students' KT phone requests and bills." },
    'start.training': { title: 'Training', body: 'Training classes, placement tests, attendance.' },
    'start.app': { title: 'App', body: 'The student app: posts, push notifications, schools, chat with students. New messages show as a red number.' },
    'start.help': { title: 'Help', body: 'Take this tour and the other guides again from here.' },
    'start.user': { title: 'Your account', body: 'Change the language (Монгол, English, 한국어), turn on alerts, sign out.' },
    'start.done': { title: 'All set!', body: "Next, working with a student: open the card, do the next step, move the stage." },

    'student.open': { title: 'Open a student', body: 'Click a student in the list to open their card. List empty? Find one with the search on top.' },
    'student.head': { title: "The student's card", body: 'Name, phone, e-mail. Click a phone or e-mail to copy it. The button on the right opens it in Bitrix24.' },
    'student.track': { title: 'Where they are', body: 'The stage bar: how many stages are done and which one they are in now.' },
    'student.next': { title: 'Do now', body: 'What the next stage needs, asked one question at a time. Robots read these fields, so fill them in. Once all are filled, the button below moves to the next stage: the dashboard says what will happen and asks you to confirm.' },
    'student.other': { title: 'Another stage', body: 'To skip, go back or cancel, pick the stage here.' },
    'student.tabs': { title: 'Everything else', body: "Details: every field. Notes: notes and history. App: what the student filled in the app (green dot = uses the app)." },
    'student.chat': { title: 'App chat', body: 'Chat with the student in the app. New messages show as a red number in the menu.' },
    'student.done': { title: "That's it", body: 'When you move a stage the student gets a notification and sees the new step in the app. Students cannot move stages: only you can.' },

    'process.intro': { title: 'Student progress', body: 'Two phases: 1. Before the contract, 2. After the contract. One rule: only staff move stages, the app only shows them.' },
    'process.deal': { title: '1. Before the contract', body: "Sign-up, advice, papers, contract. Click it to see." },
    'process.lanes': { title: 'One column per stage', body: 'How many students are in each stage. Click a stage to see its students.' },
    'process.appSteps': { title: 'What the student sees', body: 'Five steps: Sign-up, Choose schools, Information, Advice, Contract. The first four follow what the student did. At step 5 your stage joins in: moving the deal to the contract stage (4.1) opens the contract in the app.' },
    'process.contract': { title: 'Checked before the contract', body: "Before the contract stage the dashboard checks the required fields: name, phone, register number, parents' phones, school, intake. If something is missing, fill it in on the card or press «Ask the student». Under 18, a parent signs the contract too." },
    'process.payment': { title: 'Payment', body: 'The student transfers the fee and presses «Төлбөр төлсөн» in the app; their consultant gets a chat message. You check the transfer and move it to БАТАЛГААЖСАН: a card is made for each school and the app moves to section 2.' },
    'process.spa': { title: '2. After the contract', body: 'One card per school. Click it to see.' },
    'process.cards': { title: 'Whose turn', body: "The tag on a card says whose turn it is: staff, the student or the school. In stages with a document list, the student sends files from the app." },
    'process.dates': { title: 'Key dates', body: "Interview, fee deadline and flight dates you fill in show on the student's app home as «Чухал огноо». The Calendar page lists the upcoming ones." },
    'process.done': { title: 'That is the whole path', body: "For what to do at each stage, read your team's part of the staff guide (docs/staff-guide)." },
  },
  homes: enHomes,
};

const DICTS: Record<string, TourText> = { mn, en, ko: en };

export function useTourT(): TourText {
  const { lang } = useT();
  return DICTS[lang] || mn;
}

export const tourDicts = DICTS;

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
    guideBtn: 'Заавар', guideBtnHint: 'Энэ хуудасны зааврыг дахин үзэх',
    noAuto: 'Дахиж автоматаар бүү харуул',
    pagesTitle: 'Хуудас бүрийн заавар', pagesLead: 'Хуудас бүр өөрийн богино зааврыг анх нээхэд харуулна. Баруун доод булангийн «Заавар» товчоор хүссэн үедээ дахин үзнэ.',
    autoLabel: 'Хуудсыг анх нээхэд зааврыг автоматаар харуулах', open: 'Үзэх',
    teamGuide: 'Багийн гарын авлага', teamGuideLead: 'Таны багийн ажил алхам алхмаар. Эхлээд бүх хүнд хамаатай хэсэг, дараа нь таны багийнх.', otherTeam: 'Бусад багийнх…',
    start: 'Эхлэх', again: 'Дахин үзэх', finished: 'Үзсэн',
  },
  tours: {
    start: { title: 'Системтэй танилцах', summary: 'Цэсийн товч бүр юунд зориулагдсан бэ. 1 минут.' },
    student: { title: 'Сурагчтай ажиллах', summary: 'Сурагчийн карт нээж, дараагийн алхмаа хийж, шат хөдөлгөх.' },
    process: { title: 'Сурагчийн явц', summary: 'Гэрээ хүртэлх ба гэрээний дараах шатууд, аппад сурагч юу харах вэ.' },
    'page.today': { title: 'Өнөөдөр', summary: 'Өнөөдөр хийх ажлын жагсаалт.' },
    'page.manager': { title: 'Багийн тойм', summary: 'Багийн тоо, анхаарах сурагчид.' },
    'page.queue': { title: 'Ажлын дараалал', summary: 'Танай багийн хийх ажлын дараалал.' },
    'page.overview': { title: 'Ерөнхий тойм', summary: 'Бүх багийн гол тоо.' },
    'page.trainingHome': { title: 'Сургалтын нүүр', summary: 'Ангиуд, ирц, хүлээгдэж буй ажил.' },
    'page.students': { title: 'Сурагчид', summary: 'Шүүх, хайх, шинэ сурагч нэмэх.' },
    'page.calendar': { title: 'Хуваарь', summary: 'Ойрын огноо, хугацаа.' },
    'page.flow': { title: 'Шатны самбар', summary: 'Гэрээ хүртэл ба гэрээний дараах шат бүрийн сурагчид.' },
    'page.sheet': { title: 'Хүснэгт', summary: 'Шүүх, багана сонгох, олноор засах, татах.' },
    'page.files': { title: 'Файлууд', summary: 'Хавтас, хайлт, файл байршуулах.' },
    'page.finance': { title: 'Санхүү', summary: 'Хүсэлт, төлбөр, батлах.' },
    'page.kt': { title: 'KT утас', summary: 'Хүсэлт, сарын төлбөр, багц.' },
    'page.app': { title: 'Апп', summary: 'Хэрэглэгч, чат, мэдээ, мэдэгдэл, сургууль.' },
    'page.training': { title: 'Сургалт', summary: 'Анги, түвшин тогтоох шалгалт, тохиргоо.' },
    'page.classes': { title: 'Ангиуд', summary: 'Ангиудын жагсаалт, ирц.' },
    'page.curriculum': { title: 'Хөтөлбөр', summary: 'Түвшин, хичээлийн хөтөлбөр.' },
    'page.settings': { title: 'Тохиргоо', summary: 'Ажилтан, үнэ, автоматжуулалт, түүх.' },
    'page.search': { title: 'Хайх', summary: 'Нэр, утас, имэйлээр хайх.' },
    'page.record': { title: 'Сурагчийн карт', summary: 'Карт, дараагийн алхам, шат, чат.' },
    'page.help': { title: 'Тусламж', summary: 'Гарын авлагууд, тохиргоо.' },
  } as Record<TourId, { title: string; summary: string }>,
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
    'start.app': { title: 'Апп', body: 'Оюутны апп: мэдээ нийтлэх, мэдэгдэл илгээх, сурагчидтай чатлах. Шинэ мессеж улаан тоогоор гарна.' },
    'start.help': { title: 'Тусламж', body: 'Энэ танилцуулга болон бусад гарын авлагыг эндээс хүссэн үедээ дахин үзнэ.' },
    'start.user': { title: 'Таны бүртгэл', body: 'Хэл солих (Монгол, English, 한국어), мэдэгдэл асаах, гарах.' },
    'start.done': { title: 'Бэлэн боллоо!', body: (c) => (c.training
      ? 'Одоо ажлаа эхэлж болно. Дэлгэрэнгүйг Тусламж хуудасны «Багийн гарын авлага»-аас уншина уу.'
      : 'Одоо сурагчтай хэрхэн ажиллахыг үзье: картыг нээж, дараагийн алхмаа хийж, шат хөдөлгөх.') },

    'student.open': { title: 'Сурагч нээх', body: 'Жагсаалтаас нэг сурагч дээр дарж картыг нь нээнэ үү. Жагсаалт хоосон бол дээд талын хайлтаас нэгийг олж нээнэ.' },
    'student.head': { title: 'Сурагчийн карт', body: 'Нэр, утас, имэйл. Утас, имэйл дээр дарвал хуулна. Баруун талын товчоор Bitrix24 дээр нээнэ.' },
    'student.track': { title: 'Хаана явааг', body: 'Шатны зураас: хэдэн шат дууссан, одоо аль шатанд байгаа.' },
    'student.next': { title: 'Одоо хийх', body: 'Дараагийн шатанд хэрэгтэй зүйлсийг асуулт болгон нэг нэгээр нь асууна. Роботууд эдгээрийг уншдаг тул заавал бөглөнө. Бүгдийг бөглөсний дараа доорх товчоор дараагийн шат руу шилжүүлнэ: самбар юу болохыг хэлж, баталгаажуулахыг асууна.' },
    'student.other': { title: 'Өөр шат', body: 'Алгасах, буцаах, эсвэл цуцлах бол энд дарж шатаа сонгоно.' },
    'student.more': { title: 'Бусад мэдээлэл', body: 'Энд дарвал сурагчийн зам, бүх мэдээлэл, тэмдэглэл, аппаас илгээсэн зүйлс (Апп) гарна.' },
    'student.tabs': { title: 'Бүх мэдээлэл', body: 'Дэлгэрэнгүй: бүх талбар. Тэмдэглэл: тэмдэглэл, өөрчлөлтийн түүх. Апп: сурагчийн аппад бөглөсөн мэдээлэл (ногоон цэг = апп ашигладаг).' },
    'student.chat': { title: 'Аппын чат', body: 'Энэ дүрс дээр дарж сурагчтай аппаар нь чатлана.' },
    'student.done': { title: 'Ингээд л болоо', body: 'Шат хөдөлгөхөд сурагчийн аппад шинэ алхам нь гарна. Чухал шатанд (гэрээ, төлбөр гэх мэт) мэдэгдэл бас очно. Сурагч аппаас шат хөдөлгөж чадахгүй: зөвхөн та.' },

    'process.intro': { title: 'Сурагчийн явц', body: 'Сурагч хоёр үе шат дамжина: 1. Гэрээ хүртэл, 2. Гэрээний дараа. Нэг дүрэм: шатыг зөвхөн ажилтан хөдөлгөнө, апп зөвхөн харуулна.' },
    'process.deal': { title: '1. Гэрээ хүртэл', body: 'Бүртгэл, зөвлөгөө, материал, гэрээ. Энд дарж үзье.' },
    'process.lanes': { title: 'Шат бүр нэг багана', body: 'Шат бүрт хэдэн сурагч байгаа. Шат дээр дарвал тэр шатны сурагчид гарна.' },
    'process.appSteps': { title: 'Аппад сурагч юу харах вэ', body: 'Сурагч 5 алхам харна: Бүртгэл, Сургууль сонгох, Мэдээлэл, Зөвлөгөө, Гэрээ. Эхний 4 нь сурагчийн өөрийн хийснээр явна. 5-р алхамд таны шат нийлнэ: гэрээний шат (4.1) руу шилжүүлэхэд аппад гэрээ нээгдэнэ.' },
    'process.contract': { title: 'Гэрээний өмнө шалгана', body: 'Гэрээний шат руу оруулахын өмнө самбар заавал бөглөх талбаруудыг шалгана: овог нэр, утас, регистр, эцэг эхийн утас, сургууль, элсэх хугацаа. Дутуу бол картан дээр бөглөх эсвэл «Сурагчаас асуух» дарна. 18 хүрээгүй сурагчийн гэрээнд эцэг эх нь гарын үсэг зурна.' },
    'process.payment': { title: 'Төлбөр', body: 'Сурагч төлбөрөө шилжүүлээд аппаас «Төлбөр төлсөн» дарна, зөвлөхөд нь чатаар мэдэгдэл очно. Та шилжүүлгийг шалгаад БАТАЛГААЖСАН болгоно: сургууль бүрт карт үүсч, апп 2-р хэсэгт шилжинэ.' },
    'process.spa': { title: '2. Гэрээний дараа', body: 'Сургууль бүрт нэг карт. Энд дарж үзье.' },
    'process.cards': { title: 'Хэний ээлж вэ', body: 'Картын шошго хэний ээлж болохыг харуулна: ажилтан, сурагч эсвэл сургууль. Баримт бичгийн жагсаалттай шатанд сурагч аппаас файлаа илгээнэ.' },
    'process.dates': { title: 'Чухал огноо', body: 'Ярилцлага, төлбөрийн хугацаа, нислэгийн огноог бөглөвөл сурагчийн аппын нүүрэнд «Чухал огноо» болж гарна. Ойрын огноонуудыг Хуваарь хуудаснаас харна.' },
    'process.done': { title: 'Явцыг ойлголоо', body: 'Тодорхой шатанд юу хийхийг Тусламж хуудасны «Багийн гарын авлага»-аас уншина уу.' },
    'page.today.head': { title: 'Өнөөдөр', body: 'Таны өнөөдөр хийх ажил. Хамгийн яаралтай нь хамгийн дээрээ.' },
    'page.today.start': { title: 'Эхлэх', body: 'Дарвал жагсаалтын сурагчдыг нэг нэгээр нь нээнэ: нэгийг дуусгаад дараагийнх руу шилжинэ.' },
    'page.today.list': { title: 'Хийх ажил', body: 'Мөр бүр нэг сурагч, хийх зүйл нь доор нь. Дарвал картыг нээнэ.' },
    'page.today.folds': { title: 'Бусад', body: 'Үлдсэн ажил, бусдыг хүлээж буй сурагчид, энэ долоо хоногийн амжилт. Дарж дэлгэнэ.' },

    'page.manager.head': { title: 'Багийн тойм', body: 'Танай багийн байдал нэг дор.' },
    'page.manager.stats': { title: 'Гол тоо', body: 'Идэвхтэй сурагч, энэ долоо хоногийн шинэ, ахисан, анхаарах сурагчид.' },
    'page.manager.list': { title: 'Зөвлөхүүд', body: 'Зөвлөх бүрийн идэвхтэй, анхаарах сурагчид, хамгийн удаан хүлээлт. Мөр дээр дарвал тэр зөвлөхийн сурагчид гарна.' },
    'page.manager.folds': { title: 'Дэлгэрэнгүй', body: 'Ойрын хуваарь, хамгийн удаан хүлээж буй сурагчид, шат бүрийн тоо. Дарж дэлгэнэ.' },

    'page.queue.head': { title: 'Ажлын дараалал', body: 'Танай багийн хийх ажил. Хамгийн хуучин нь дээрээ.' },
    'page.queue.summary': { title: 'Товч', body: 'Хэдэн ажил хүлээгдэж, хэд нь хугацаа хэтэрснийг харуулна.' },
    'page.queue.list': { title: 'Жагсаалт', body: 'Мөр дээр дарж сурагчийн картыг нээгээд ажлаа хийнэ.' },

    'page.overview.head': { title: 'Ерөнхий тойм', body: 'Бүх багийн гол тоо нэг дор.' },
    'page.overview.teams': { title: 'Баг бүр', body: 'Идэвхтэй сурагч, энэ долоо хоногийн гэрээ, төлбөр, хоцорсон. Мөр дээр дарвал тэр багийг нээнэ.' },
    'page.overview.where': { title: 'Сурагчид хаана явна', body: 'Сурагч бүр хамгийн хол хүрсэн шатандаа нэг удаа тоологдоно.' },

    'page.trainingHome.head': { title: 'Сургалт', body: 'Сургалтын өнөөдрийн байдал.' },
    'page.trainingHome.kpi': { title: 'Гол тоо', body: 'Ангиуд, сурагчид, ирц, төлбөрийн товч тоо.' },
    'page.trainingHome.next': { title: 'Дараагийн ажил', body: 'Ойрын хичээл эсвэл таны хийх ёстой ажил. Дарвал шууд нээнэ.' },
    'page.trainingHome.list': { title: 'Жагсаалт', body: 'Ангиуд эсвэл сурагчид. Дарвал дэлгэрэнгүйг нээнэ.' },

    'page.students.head': { title: 'Сурагчид', body: 'Таны бүх сурагч шатаар нь.' },
    'page.students.chips': { title: 'Шүүх', body: 'Шат эсвэл бүлгээр шүүнэ. Тоо нь тэр шатанд хэдэн сурагч байгааг.' },
    'page.students.find': { title: 'Хайх', body: 'Нэр эсвэл утсаар шууд хайна.' },
    'page.students.new': { title: 'Шинэ сурагч', body: 'Шинэ сурагч бүртгэнэ: Bitrix24-т карт нь үүснэ.' },
    'page.students.list': { title: 'Жагсаалт', body: 'Сурагч дээр дарвал карт нь нээгдэнэ. «Шатаар бүлэглэх» дарвал шат бүрээр нь хуваана.' },

    'page.calendar.head': { title: 'Хуваарь', body: 'Ойрын ярилцлага, төлбөрийн хугацаа, материалын эцсийн хугацаа, нислэг.' },
    'page.calendar.chips': { title: 'Шүүх', body: 'Төлбөр, материал, нислэг гэх мэт төрлөөр шүүнэ.' },
    'page.calendar.list': { title: 'Огноонууд', body: 'Хугацаа хэтэрсэн нь улаанаар. Дарвал сурагчийн картыг нээнэ.' },

    'page.flow.phases': { title: 'Хоёр үе шат', body: '1. Гэрээ хүртэл, 2. Гэрээний дараа. Энд дарж хооронд нь шилжинэ.' },
    'page.flow.head': { title: 'Энэ үе шат', body: 'Энэ үе шатны бүх сурагч шатаар нь.' },
    'page.flow.who': { title: 'Хэнийг харах', body: 'Бүх баг эсвэл зөвхөн өөрийн сурагчид. «Хүснэгтээр харах» дарвал Excel шиг харагдана.' },
    'page.flow.lanes': { title: 'Шатууд', body: 'Шат бүрт хэдэн сурагч, хэд нь удааширсан. Шат дээр дарвал доорх жагсаалт тэр шатаар шүүгдэнэ.' },
    'page.flow.list': { title: 'Жагсаалт', body: 'Сурагчид, хэр удаан тухайн шатандаа байгаа. Дарвал картыг нээнэ.' },

    'page.sheet.head': { title: 'Хүснэгт', body: 'Сурагчдыг Excel шиг хүснэгтээр. Нүдэн дээр дарж шууд засна, өөрчлөлт Bitrix24-т очно.' },
    'page.sheet.views': { title: 'Харагдац', body: 'Бэлэн жагсаалтууд, шатууд. Өөрийн шүүлтүүрээ харагдац болгож хадгална.' },
    'page.sheet.find': { title: 'Хайх', body: 'Хүснэгт дотроос нэр, утсаар хайна.' },
    'page.sheet.filters': { title: 'Шүүлтүүр', body: 'Аль ч баганаар шүүнэ. Баганын толгой дээр дарвал эрэмбэлэх, нуух цэс гарна.' },
    'page.sheet.download': { title: 'Татах', body: 'Харж буй мөрүүдээ Excel, CSV эсвэл Google Sheets руу гаргана.' },
    'page.sheet.grid': { title: 'Мөрүүд', body: 'Мөрүүдийг чагталбал олноор нь засах, шат шилжүүлэх товч гарна.' },

    'page.files.head': { title: 'Файлууд', body: 'Сурагчдын илгээсэн болон багийн файлууд. Нууц хуулбарууд энд хадгалагдаж, Bitrix24-т очихгүй.' },
    'page.files.crumbs': { title: 'Хаана байна', body: 'Одоо нээсэн хавтас. Дээд хавтас руу буцахдаа дарна.' },
    'page.files.search': { title: 'Хайх', body: 'Файл, хавтсыг нэрээр нь хайна.' },
    'page.files.toolbar': { title: 'Хэсгүүд', body: 'Таны файл, тантай хуваалцсан файл, сурагчдын файл. Шинэ хавтас, файл нэмэх товч дээд баруун талд бий.' },
    'page.files.table': { title: 'Жагсаалт', body: 'Дарвал нээнэ. Мөрийн цэснээс зөөх, нэр солих, хуваалцах, устгах.' },

    'page.finance.head': { title: 'Санхүү', body: 'Төсвийн хүсэлт, төлбөр, цалин.' },
    'page.finance.tabs': { title: 'Хэсгүүд', body: 'Хийх ажил, хүсэлтүүд, төлбөр, тайлан. Таны эрхээс хамаарч харагдана.' },
    'page.finance.todo': { title: 'Таны хийх', body: 'Таны батлах эсвэл төлөх хүсэлтүүд. Дарвал дэлгэрэнгүйг нээнэ.' },
    'page.finance.quick': { title: 'Шинэ хүсэлт', body: 'Төсөв, зардлын шинэ хүсэлт эндээс гаргана.' },

    'page.kt.head': { title: 'KT утас', body: 'Сурагчдын Солонгос дугаарын хүсэлт, төлбөр.' },
    'page.kt.tabs': { title: 'Хэсгүүд', body: 'Хүсэлтүүд, чат, сарын төлбөр, багцууд, санал, шимтгэл, тохиргоо. Улаан тоо нь шинэ хүсэлт, хариулаагүй чат.' },
    'page.kt.search': { title: 'Хайх', body: 'Сурагчийг нэр, утсаар хайна.' },
    'page.kt.table': { title: 'Жагсаалт', body: 'Мөр дээр дарж дугаар, төлбөрийг оруулна.' },

    'page.app.head': { title: 'Апп', body: 'Оюутны аппыг эндээс удирдана.' },
    'page.app.tabs': { title: 'Хэсгүүд', body: 'Хэрэглэгчид, чат, мэдээ, мэдэгдэл. Админд сургууль, бүлэг бас харагдана. Улаан тоо нь уншаагүй мессеж.' },
    'page.app.search': { title: 'Хайх', body: 'Нэр, утас, имэйлээр хайна.' },
    'page.app.list': { title: 'Жагсаалт', body: 'Мөрийн баруун талын товчоор нээж, засна.' },

    'page.training.head': { title: 'Сургалт', body: 'Сургалтын анги, түвшин тогтоох шалгалт.' },
    'page.training.tabs': { title: 'Хэсгүүд', body: 'Ангиуд, шалгалтууд, тохиргоо. Улаан тоо нь хүлээгдэж буй шалгалт.' },

    'page.classes.head': { title: 'Ангиуд', body: 'Бүх анги, суудал, ирц.' },
    'page.classes.filters': { title: 'Шүүх', body: 'Түвшин, салбар, багшаар шүүнэ.' },
    'page.classes.grid': { title: 'Анги бүр', body: 'Картан дээр дарж ангийн сурагчид, хичээл, ирцийг нээнэ.' },

    'page.curriculum.head': { title: 'Хөтөлбөр', body: 'Түвшин бүрийн хичээлийн хөтөлбөр.' },
    'page.curriculum.tabs': { title: 'Хэсгүүд', body: 'Түвшингээр нь сонгоно.' },

    'page.settings.head': { title: 'Тохиргоо', body: 'Зөвхөн админд: ажилтан, үнэ, автоматжуулалт.' },
    'page.settings.tabs': { title: 'Хэсгүүд', body: 'Өөр хүнээр харах, туршилтын сурагч, ажилтан, үнэ, сургалт, шат, автоматжуулалт, маягтын холбоос, түүх, төлөв.' },

    'page.search.box': { title: 'Хайх', body: 'Нэр, утас, имэйлийн хэсгийг бичээд Enter дарна. Хаанаас ч Ctrl K (Mac: ⌘ K) дарж хайна.' },

    'page.record.head': { title: 'Сурагчийн карт', body: 'Нэр, утас, имэйл. Дарвал хуулна. Баруун талын товчоор Bitrix24 дээр нээнэ.' },
    'page.record.track': { title: 'Хаана явааг', body: 'Шатны зураас: хэдэн шат дууссан, одоо хаана байгаа.' },
    'page.record.next': { title: 'Одоо хийх', body: 'Дараагийн шатанд хэрэгтэй зүйлсийг нэг нэгээр нь асууна. Бүгдийг бөглөөд доорх товчоор шилжүүлнэ.' },
    'page.record.other': { title: 'Өөр шат', body: 'Алгасах, буцаах, цуцлах бол энд дарна.' },
    'page.record.more': { title: 'Бусад мэдээлэл', body: 'Энд дарвал сурагчийн зам, бүх мэдээлэл, тэмдэглэл, аппаас илгээсэн зүйлс (Апп) гарна.' },
    'page.record.tabs': { title: 'Бүх мэдээлэл', body: 'Дэлгэрэнгүй, тэмдэглэл ба түүх, аппад бөглөсөн мэдээлэл.' },
    'page.record.chat': { title: 'Аппын чат', body: 'Энэ дүрс дээр дарж сурагчтай аппаар нь чатлана.' },

    'page.help.head': { title: 'Тусламж', body: 'Гарын авлага, зааврууд нэг дор.' },
    'page.help.guides': { title: 'Гарын авлага', body: 'Бүх самбарыг алхам алхмаар заана. «Эхлэх» дарна.' },
    'page.help.pages': { title: 'Хуудас бүрийн заавар', body: 'Хуудсын зааврыг эндээс эсвэл тухайн хуудсын баруун доод «Заавар» товчоос үзнэ.' },
    'page.help.auto': { title: 'Автоматаар харуулах', body: 'Унтраавал заавар өөрөө гарч ирэхгүй. Хүссэн үедээ эндээс дахин асаана.' },
    'page.help.teamGuide': { title: 'Багийн гарын авлага', body: 'Таны багийн ажил шат шатаар. Бусад багийнхыг баруун талын жагсаалтаас сонгоно.' },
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
    guideBtn: 'Guide', guideBtnHint: "Show this page's guide again",
    noAuto: "Don't show guides by themselves",
    pagesTitle: 'A guide for each page', pagesLead: 'Each page shows its short guide the first time you open it. The «Guide» button at the bottom right shows it again.',
    autoLabel: 'Show a page’s guide the first time it opens', open: 'Show',
    teamGuide: 'Team guide', teamGuideLead: "Your team's work, step by step: first what applies to everyone, then your team's part (in Mongolian).", otherTeam: 'Another team…',
    start: 'Start', again: 'Take again', finished: 'Done',
  },
  tours: {
    start: { title: 'Get to know the dashboard', summary: 'What each menu button is for. One minute.' },
    student: { title: 'Work with a student', summary: "Open a student's card, do the next step, move the stage." },
    process: { title: 'Student progress', summary: 'The stages before and after the contract, and what the student sees in the app.' },
    'page.today': { title: 'Today', summary: "Today's work list." },
    'page.manager': { title: 'Team overview', summary: "The team's numbers and students to look at." },
    'page.queue': { title: 'Work queue', summary: "Your team's queue." },
    'page.overview': { title: 'Company overview', summary: "Every team's key numbers." },
    'page.trainingHome': { title: 'Training home', summary: 'Classes, attendance, what waits.' },
    'page.students': { title: 'Students', summary: 'Filter, find, add a student.' },
    'page.calendar': { title: 'Calendar', summary: 'Upcoming dates and deadlines.' },
    'page.flow': { title: 'Stage board', summary: 'Students in each stage, before and after the contract.' },
    'page.sheet': { title: 'Sheet', summary: 'Filter, pick columns, bulk edit, download.' },
    'page.files': { title: 'Files', summary: 'Folders, search, upload.' },
    'page.finance': { title: 'Finance', summary: 'Requests, payments, approvals.' },
    'page.kt': { title: 'KT phones', summary: 'Requests, monthly bills, plans.' },
    'page.app': { title: 'App', summary: 'Users, chat, posts, notifications, schools.' },
    'page.training': { title: 'Training', summary: 'Classes, placement tests, setup.' },
    'page.classes': { title: 'Classes', summary: 'All classes and attendance.' },
    'page.curriculum': { title: 'Curriculum', summary: 'Levels and lessons.' },
    'page.settings': { title: 'Settings', summary: 'Staff, prices, automation, log.' },
    'page.search': { title: 'Search', summary: 'Find by name, phone, e-mail.' },
    'page.record': { title: "Student's card", summary: 'The card, next step, stage, chat.' },
    'page.help': { title: 'Help', summary: 'Guides and settings.' },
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
    'start.app': { title: 'App', body: 'The student app: posts, push notifications, chat with students. New messages show as a red number.' },
    'start.help': { title: 'Help', body: 'Take this tour and the other guides again from here.' },
    'start.user': { title: 'Your account', body: 'Change the language (Монгол, English, 한국어), turn on alerts, sign out.' },
    'start.done': { title: 'All set!', body: (c) => (c.training
      ? 'You can start working. For the details, read the «Team guide» on the Help page.'
      : 'Next, working with a student: open the card, do the next step, move the stage.') },

    'student.open': { title: 'Open a student', body: 'Click a student in the list to open their card. List empty? Find one with the search on top.' },
    'student.head': { title: "The student's card", body: 'Name, phone, e-mail. Click a phone or e-mail to copy it. The button on the right opens it in Bitrix24.' },
    'student.track': { title: 'Where they are', body: 'The stage bar: how many stages are done and which one they are in now.' },
    'student.next': { title: 'Do now', body: 'What the next stage needs, asked one question at a time. Robots read these fields, so fill them in. Once all are filled, the button below moves to the next stage: the dashboard says what will happen and asks you to confirm.' },
    'student.other': { title: 'Another stage', body: 'To skip, go back or cancel, pick the stage here.' },
    'student.more': { title: 'Everything else', body: 'Click here for the student’s path, every detail, notes, and what they sent from the app (App).' },
    'student.tabs': { title: 'Everything else', body: "Details: every field. Notes: notes and history. App: what the student filled in the app (green dot = uses the app)." },
    'student.chat': { title: 'App chat', body: 'Click this icon to chat with the student in the app.' },
    'student.done': { title: 'That’s it', body: 'When you move a stage the student sees the new step in the app. At the important stages (contract, payment and so on) they also get a notification. Students cannot move stages: only you can.' },

    'process.intro': { title: 'Student progress', body: 'Two phases: 1. Before the contract, 2. After the contract. One rule: only staff move stages, the app only shows them.' },
    'process.deal': { title: '1. Before the contract', body: "Sign-up, advice, papers, contract. Click it to see." },
    'process.lanes': { title: 'One column per stage', body: 'How many students are in each stage. Click a stage to see its students.' },
    'process.appSteps': { title: 'What the student sees', body: 'Five steps: Sign-up, Choose schools, Information, Advice, Contract. The first four follow what the student did. At step 5 your stage joins in: moving the deal to the contract stage (4.1) opens the contract in the app.' },
    'process.contract': { title: 'Checked before the contract', body: "Before the contract stage the dashboard checks the required fields: name, phone, register number, parents' phones, school, intake. If something is missing, fill it in on the card or press «Ask the student». Under 18, a parent signs the contract too." },
    'process.payment': { title: 'Payment', body: 'The student transfers the fee and presses «Төлбөр төлсөн» in the app; their consultant gets a chat message. You check the transfer and move it to БАТАЛГААЖСАН: a card is made for each school and the app moves to section 2.' },
    'process.spa': { title: '2. After the contract', body: 'One card per school. Click it to see.' },
    'process.cards': { title: 'Whose turn', body: "The tag on a card says whose turn it is: staff, the student or the school. In stages with a document list, the student sends files from the app." },
    'process.dates': { title: 'Key dates', body: "Interview, fee deadline and flight dates you fill in show on the student's app home as «Чухал огноо». The Calendar page lists the upcoming ones." },
    'process.done': { title: 'That is the whole path', body: "For what to do at each stage, read your team's guide under Help." },
    'page.today.head': { title: 'Today', body: 'Your work for today, most urgent first.' },
    'page.today.start': { title: 'Start', body: 'Opens the students in the list one by one: finish one, go on to the next.' },
    'page.today.list': { title: 'To do', body: 'One student per row, what to do under the name. Click to open the card.' },
    'page.today.folds': { title: 'The rest', body: "Other work, students waiting on someone else, this week's wins. Click to open." },

    'page.manager.head': { title: 'Team overview', body: "Your team's state in one place." },
    'page.manager.stats': { title: 'Key numbers', body: 'Active students, new and moved on this week, students to look at.' },
    'page.manager.list': { title: 'Consultants', body: 'Each consultant’s active students, students to look at, and the longest wait. Click a row for that consultant’s students.' },
    'page.manager.folds': { title: 'More', body: 'Upcoming dates, the students who have waited longest, students per stage. Click to open.' },

    'page.queue.head': { title: 'Work queue', body: "Your team's work, oldest first." },
    'page.queue.summary': { title: 'Summary', body: 'How much is waiting and how much is overdue.' },
    'page.queue.list': { title: 'The list', body: "Click a row to open the student's card and do the work." },

    'page.overview.head': { title: 'Company overview', body: "Every team's key numbers in one place." },
    'page.overview.teams': { title: 'Each team', body: "Active students, this week's contracts, fees, late. Click a row to open that team." },
    'page.overview.where': { title: 'Where students are', body: 'Each student counts once, at the furthest stage they reached.' },

    'page.trainingHome.head': { title: 'Training', body: "Today's state of the training team." },
    'page.trainingHome.kpi': { title: 'Key numbers', body: 'Classes, students, attendance, payments.' },
    'page.trainingHome.next': { title: 'Up next', body: 'The next lesson or what you need to do. Click to open it.' },
    'page.trainingHome.list': { title: 'The list', body: 'Classes or students. Click to open.' },

    'page.students.head': { title: 'Students', body: 'All your students, by stage.' },
    'page.students.chips': { title: 'Filter', body: 'Filter by stage or group. The number is how many students are there.' },
    'page.students.find': { title: 'Find', body: 'Search by name or phone.' },
    'page.students.new': { title: 'New student', body: 'Register a new student: their card is made in Bitrix24.' },
    'page.students.list': { title: 'The list', body: 'Click a student to open their card. «Group by stage» splits the list by stage.' },

    'page.calendar.head': { title: 'Calendar', body: 'Upcoming interviews, fee deadlines, paper deadlines, flights.' },
    'page.calendar.chips': { title: 'Filter', body: 'By kind: payments, papers, flights and so on.' },
    'page.calendar.list': { title: 'Dates', body: "Overdue ones are red. Click to open the student's card." },

    'page.flow.phases': { title: 'Two phases', body: '1. Before the contract, 2. After the contract. Click to switch.' },
    'page.flow.head': { title: 'This phase', body: 'All students in this phase, by stage.' },
    'page.flow.who': { title: 'Whose students', body: 'The whole team or only yours. «Open as table» shows them like Excel.' },
    'page.flow.lanes': { title: 'Stages', body: 'How many students are in each stage, and how many stalled. Click a stage to filter the list below.' },
    'page.flow.list': { title: 'The list', body: 'Students, and how long they have been in their stage. Click to open the card.' },

    'page.sheet.head': { title: 'Sheet', body: 'Students as a spreadsheet. Click a cell to edit it; the change goes to Bitrix24.' },
    'page.sheet.views': { title: 'Views', body: 'Ready-made lists and stages. Save your own filters as a view.' },
    'page.sheet.find': { title: 'Find', body: 'Search the sheet by name or phone.' },
    'page.sheet.filters': { title: 'Filters', body: 'Filter by any column. Click a column header to sort or hide it.' },
    'page.sheet.download': { title: 'Download', body: 'Export the rows you see to Excel, CSV or Google Sheets.' },
    'page.sheet.grid': { title: 'Rows', body: 'Tick rows to edit them together or move their stage.' },

    'page.files.head': { title: 'Files', body: "Students' and the team's files. Private scans are kept here and never go to Bitrix24." },
    'page.files.crumbs': { title: 'Where you are', body: 'The folder you have open. Click to go back up.' },
    'page.files.search': { title: 'Search', body: 'Find files and folders by name.' },
    'page.files.toolbar': { title: 'Sections', body: 'Your files, files shared with you, students’ files. The buttons for a new folder or file are at the top right.' },
    'page.files.table': { title: 'The list', body: "Click to open. The row's menu moves, renames, shares or deletes." },

    'page.finance.head': { title: 'Finance', body: 'Budget requests, payments, payroll.' },
    'page.finance.tabs': { title: 'Sections', body: 'To do, requests, payments, reports, depending on your access.' },
    'page.finance.todo': { title: 'Yours to do', body: 'Requests waiting for you to approve or pay. Click to open.' },
    'page.finance.quick': { title: 'New request', body: 'Make a new budget or expense request here.' },

    'page.kt.head': { title: 'KT phones', body: "Students' Korean phone requests and bills." },
    'page.kt.tabs': { title: 'Sections', body: 'Requests, chat, monthly bills, plans, offers, commission, settings. A red number is new requests and unanswered chats.' },
    'page.kt.search': { title: 'Find', body: 'Find a student by name or phone.' },
    'page.kt.table': { title: 'The list', body: 'Click a row to enter the number and payment.' },

    'page.app.head': { title: 'App', body: 'Run the student app from here.' },
    'page.app.tabs': { title: 'Sections', body: 'Users, chat, posts, notifications. Admins also see schools and groups. A red number is unread messages.' },
    'page.app.search': { title: 'Find', body: 'Search by name, phone or e-mail.' },
    'page.app.list': { title: 'The list', body: 'Open or edit a row with the button on its right.' },

    'page.training.head': { title: 'Training', body: 'Training classes and placement tests.' },
    'page.training.tabs': { title: 'Sections', body: 'Classes, tests, setup. A red number is tests waiting.' },

    'page.classes.head': { title: 'Classes', body: 'Every class, its seats and attendance.' },
    'page.classes.filters': { title: 'Filter', body: 'By level, branch or teacher.' },
    'page.classes.grid': { title: 'Each class', body: "Click a card to open the class's students, lessons and attendance." },

    'page.curriculum.head': { title: 'Curriculum', body: "Each level's lessons." },
    'page.curriculum.tabs': { title: 'Sections', body: 'Pick a level.' },

    'page.settings.head': { title: 'Settings', body: 'Admins only: staff, prices, automation.' },
    'page.settings.tabs': { title: 'Sections', body: 'View as, test students, staff, prices, training, stages, automation, form links, log, status.' },

    'page.search.box': { title: 'Search', body: 'Type part of a name, phone or e-mail and press Enter. From anywhere: Ctrl K (⌘ K on a Mac).' },

    'page.record.head': { title: "The student's card", body: 'Name, phone, e-mail. Click to copy. The button on the right opens it in Bitrix24.' },
    'page.record.track': { title: 'Where they are', body: 'The stage bar: how many stages are done and where they are now.' },
    'page.record.next': { title: 'Do now', body: 'What the next stage needs, one question at a time. Fill them in, then the button below moves the stage.' },
    'page.record.other': { title: 'Another stage', body: 'To skip, go back or cancel, click here.' },
    'page.record.more': { title: 'Everything else', body: 'Click here for the student’s path, every detail, notes, and what they sent from the app (App).' },
    'page.record.tabs': { title: 'Everything else', body: 'Details, notes and history, what they filled in the app.' },
    'page.record.chat': { title: 'App chat', body: 'Click this icon to chat with the student in the app.' },

    'page.help.head': { title: 'Help', body: 'Guides in one place.' },
    'page.help.guides': { title: 'Guides', body: 'Walk through the whole dashboard, step by step. Press «Start».' },
    'page.help.pages': { title: 'A guide for each page', body: "Open a page's guide here, or with the «Guide» button at the page's bottom right." },
    'page.help.auto': { title: 'Show by themselves', body: "Turn this off and guides won't open by themselves. Turn it back on here any time." },
    'page.help.teamGuide': { title: 'Team guide', body: "Your team's work, stage by stage. Pick another team's on the right." },
  },
  homes: enHomes,
};

const DICTS: Record<string, TourText> = { mn, en, ko: en };

export function useTourT(): TourText {
  const { lang } = useT();
  return DICTS[lang] || mn;
}

export const tourDicts = DICTS;

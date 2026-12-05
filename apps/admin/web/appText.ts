// Words for the mobile-app admin (screens/MobileApp.tsx, components/AppPanel.tsx), kept apart from i18n.tsx.
import { useT } from './i18n';

const mn = {
  menu: 'Апп',
  menuHint: 'Сурагчдын гар утасны апп',
  title: 'Гар утасны апп',
  subtitle: 'Аппын хэрэглэгч, мэдээ, мэдэгдэл, чат. Сурагчийн үндсэн мэдээлэл Bitrix24-т хэвээр.',
  tabs: { users: 'Хэрэглэгчид', chat: 'Чат', posts: 'Мэдээ', announce: 'Мэдэгдэл', training: 'Сургалт', schools: 'Сургууль', groups: 'Бүлэг, багц' },
  intro: {
    users: 'Аппад бүртгүүлсэн хүмүүс. Bitrix24-ийн карттай холбогдсон бол нэр дээр нь дарж картыг нээнэ.',
    chat: 'Сурагчид аппаас бичсэн чат. Хариу нь сурагчийн утсанд очно.',
    posts: 'Аппын «Мэдээ» хэсэгт гарах нийтлэл. Эхлээд ноорог болж хадгалагдана, «Нийтлэх» дарвал сурагчдад харагдана.',
    announce: 'Сонгосон бүлгийн бүх сурагчийн утсанд мэдэгдэл (push) илгээнэ.',
    schools: 'Аппын сургуулийн жагсаалт.',
    groups: 'Сурагч бүртгүүлэхдээ сонгодог бүлэг, багцууд.',
    training: 'Сургалтын төвийн курс, анги, суудал. Ангийн нэр дээр дарж хэн сууж байгааг харна.',
  },
  notReadyTitle: 'Аппын серверт энэ хэсэг хараахан бэлэн болоогүй',
  notReadyBody: (owner?: string) => `${owner ? `Хариуцагч: ${owner}. ` : ''}Сервер бэлэн болмогц энэ хуудас өөрөө ажиллана.`,
  notConfiguredTitle: 'Аппын сервер холбогдоогүй байна',
  notConfiguredBody: 'Админ: Тохиргоо → Төлөв хэсгийг шалгаарай (APP_API_URL, APP_API_EMAIL, APP_API_PASSWORD).',
  link: { pending: 'Холбогдож байна', matched: 'Bitrix24-тэй холбогдсон', created: 'Bitrix24-д шинээр үүссэн', skipped: 'Холбоогүй', error: 'Холбоход алдаа' },
  relink: 'Дахин холбох', relinked: 'Дахин холбохоор илгээлээ', openCard: 'Картыг нээх',
  search: 'Нэр, утас, и-мэйлээр хайх', allGroups: 'Бүх бүлэг', allStatuses: 'Бүх төлөв', onlyProblems: 'Асуудалтай',
  signedUp: 'Бүртгүүлсэн', lastSeen: 'Сүүлд орсон', contract: 'Гэрээтэй', noContract: 'Гэрээгүй', more: 'Цааш харах',
  noUsers: 'Хэрэглэгч олдсонгүй',
  kinds: { blog: 'Блог', news: 'Мэдээ', kt: 'KT' },
  statuses: { draft: 'Ноорог', published: 'Нийтэлсэн', archived: 'Архивласан' },
  newPost: 'Шинэ нийтлэл', edit: 'Засах', publish: 'Нийтлэх', archive: 'Архивлах', published: 'Нийтэллээ', archived: 'Архивлалаа', saved: 'Хадгаллаа',
  postTitle: 'Гарчиг', summary: 'Товч тайлбар', body: 'Агуулга', kind: 'Төрөл', forGroups: 'Хэнд харагдах', everyone: 'Бүгд',
  contractOnly: 'Зөвхөн гэрээ байгуулсан сурагчдад', save: 'Хадгалах', cancel: 'Болих', noPosts: 'Нийтлэл алга',
  archiveConfirm: (t: string) => `«${t}» нийтлэлийг аппаас авах уу?`,
  newAnnouncement: 'Мэдэгдэл илгээх', annTitle: 'Гарчиг', annBody: 'Мессеж', sendTo: 'Хэнд', opens: 'Дарахад нээгдэх',
  routes: { '': 'Мэдэгдлүүд', '/journey': 'Миний аялал', '/chat': 'Чат', '/partners/kt': 'KT утас' } as Record<string, string>,
  send: 'Илгээх', sendConfirm: (who: string) => `${who} сурагчийн утсанд одоо очно. Илгээсний дараа буцаах боломжгүй.`,
  sentTo: (n: number) => `${n} хүнд илгээлээ`, recipients: (n: number) => `${n} хүн`, noAnnouncements: 'Илгээсэн мэдэгдэл алга',
  chatEmpty: 'Чат алга', pickChat: 'Зүүн талаас чат сонгоно уу', reply: 'Хариу бичих…', you: 'Ажилтан', unread: (n: number) => `${n} шинэ`,
  schoolsPartial: 'Нийтэлсэн сургуулиуд л харагдаж байна: нуусан сургуулийг харуулах хэсэг серверт хараахан алга.',
  visible: 'Апп-д харагдана', hidden: 'Нуусан', show: 'Харуулах', hide: 'Нуух', scholarship: 'Тэтгэлэгтэй', dorm: 'Дотуур байртай',
  noSchools: 'Сургууль олдсонгүй', packages: 'Багцууд', addPackage: 'Багц нэмэх', name: 'Нэр', description: 'Тайлбар', remove: 'Хасах', rename: 'Нэр солих',
  modes: { online: 'Онлайн', offline: 'Танхим', hybrid: 'Холимог' } as Record<string, string>,
  classStatus: { open: 'Бүртгэл нээлттэй', full: 'Дүүрсэн', in_progress: 'Хичээллэж байна', completed: 'Дууссан', cancelled: 'Цуцалсан' } as Record<string, string>,
  enrollStatus: { pending: 'Хүлээгдэж буй', active: 'Сууж байгаа', paused: 'Түр зогссон', completed: 'Төгссөн', withdrawn: 'Гарсан', rejected: 'Татгалзсан', cancelled: 'Цуцалсан' } as Record<string, string>,
  openClasses: (n: number) => (n ? `${n} анги бүртгэлтэй` : 'Нээлттэй анги алга'), seatsOf: (a: number, b: number | null) => (b ? `${a}/${b} суудал` : `${a} сурагч`),
  starts: 'Эхлэх', teacher: 'Багш', noCourses: 'Курс алга', noClasses: 'Анги алга', whoIsIn: 'Ангийн сурагчид', nobodyYet: 'Одоогоор сурагч алга',
  // student card
  cardTab: 'Апп',
  notInApp: 'Аппад бүртгэлгүй',
  notInAppHint: 'Сурагч аппад энэ картын утас эсвэл и-мэйлээр бүртгүүлбэл автоматаар холбогдоно.',
  inApp: 'Аппад бүртгэлтэй', chatTitle: 'Аппын чат', noMessages: 'Одоогоор чат алга. Доор бичиж эхлүүлээрэй.', readOnlyChat: 'Та энэ сурагчид бичих эрхгүй.',
};

type AppDict = typeof mn;

const en: AppDict = {
  ...mn,
  menu: 'App', menuHint: 'The students’ mobile app', title: 'Mobile app',
  subtitle: 'App users, posts, notifications and chat. Student records stay in Bitrix24.',
  tabs: { users: 'Users', chat: 'Chat', posts: 'Posts', announce: 'Notifications', training: 'Training', schools: 'Schools', groups: 'Groups & packages' },
  intro: {
    users: 'People who signed up in the app. If they are linked to Bitrix24, click the name to open their card.',
    chat: 'Messages students wrote in the app. Replies go to the student’s phone.',
    posts: 'Articles for the app’s news feed. They are saved as drafts; Publish shows them to students.',
    announce: 'Sends a push notification to every student in the groups you pick.',
    schools: 'The school list in the app.', groups: 'The groups and packages students choose when they sign up.',
    training: 'Training centre courses, classes and seats. Click a class to see who is in it.',
  },
  modes: { online: 'Online', offline: 'In person', hybrid: 'Hybrid' },
  classStatus: { open: 'Open', full: 'Full', in_progress: 'In progress', completed: 'Finished', cancelled: 'Cancelled' },
  enrollStatus: { pending: 'Pending', active: 'Active', paused: 'Paused', completed: 'Completed', withdrawn: 'Withdrawn', rejected: 'Rejected', cancelled: 'Cancelled' },
  openClasses: (n: number) => (n ? `${n} open classes` : 'No open classes'), seatsOf: (a: number, b: number | null) => (b ? `${a}/${b} seats` : `${a} students`),
  starts: 'Starts', teacher: 'Teacher', noCourses: 'No courses', noClasses: 'No classes', whoIsIn: 'Students in this class', nobodyYet: 'No students yet',
  notReadyTitle: 'This part of the app server isn’t built yet',
  notReadyBody: (owner?: string) => `${owner ? `Owner: ${owner}. ` : ''}This page starts working as soon as the server does.`,
  notConfiguredTitle: 'The app server isn’t connected',
  notConfiguredBody: 'Admin: see Settings → Health (APP_API_URL, APP_API_EMAIL, APP_API_PASSWORD).',
  link: { pending: 'Linking', matched: 'Linked to Bitrix24', created: 'Created in Bitrix24', skipped: 'Not linked', error: 'Link failed' },
  relink: 'Link again', relinked: 'Asked the server to link again', openCard: 'Open card',
  search: 'Search name, phone, e-mail', allGroups: 'All groups', allStatuses: 'All statuses', onlyProblems: 'Problems',
  signedUp: 'Signed up', lastSeen: 'Last seen', contract: 'Contract', noContract: 'No contract', more: 'Show more', noUsers: 'No users found',
  kinds: { blog: 'Blog', news: 'News', kt: 'KT' }, statuses: { draft: 'Draft', published: 'Published', archived: 'Archived' },
  newPost: 'New post', edit: 'Edit', publish: 'Publish', archive: 'Archive', published: 'Published', archived: 'Archived', saved: 'Saved',
  postTitle: 'Title', summary: 'Summary', body: 'Text', kind: 'Type', forGroups: 'Who sees it', everyone: 'Everyone',
  contractOnly: 'Only students with a signed contract', save: 'Save', cancel: 'Cancel', noPosts: 'No posts',
  archiveConfirm: (t: string) => `Take “${t}” out of the app?`,
  newAnnouncement: 'Send a notification', annTitle: 'Title', annBody: 'Message', sendTo: 'To', opens: 'Opens',
  routes: { '': 'Notifications', '/journey': 'My journey', '/chat': 'Chat', '/partners/kt': 'KT phone' },
  send: 'Send', sendConfirm: (who: string) => `This goes to the phones of ${who} now. It can’t be taken back.`,
  sentTo: (n: number) => `Sent to ${n} people`, recipients: (n: number) => `${n} people`, noAnnouncements: 'No notifications sent yet',
  chatEmpty: 'No chats', pickChat: 'Pick a chat on the left', reply: 'Write a reply…', you: 'Staff', unread: (n: number) => `${n} new`,
  schoolsPartial: 'Only published schools are shown: the server can’t list hidden ones yet.',
  visible: 'Shown in the app', hidden: 'Hidden', show: 'Show', hide: 'Hide', scholarship: 'Scholarship', dorm: 'Dormitory',
  noSchools: 'No schools found', packages: 'Packages', addPackage: 'Add package', name: 'Name', description: 'Description', remove: 'Remove', rename: 'Rename',
  cardTab: 'App', notInApp: 'Not in the app',
  notInAppHint: 'When the student signs up in the app with this card’s phone or e-mail, they are linked automatically.',
  inApp: 'Uses the app', chatTitle: 'App chat', noMessages: 'No messages yet. Write below to start.', readOnlyChat: 'You can’t write to this student.',
};

const ko: AppDict = {
  ...en,
  menu: '앱', menuHint: '학생 모바일 앱', title: '모바일 앱',
  subtitle: '앱 사용자, 게시물, 알림, 채팅. 학생 정보는 Bitrix24에 그대로 있습니다.',
  tabs: { users: '사용자', chat: '채팅', posts: '게시물', announce: '알림', training: '교육', schools: '학교', groups: '그룹·패키지' },
  notReadyTitle: '앱 서버에서 아직 준비되지 않은 기능입니다', notConfiguredTitle: '앱 서버가 연결되지 않았습니다',
  link: { pending: '연결 중', matched: 'Bitrix24 연결됨', created: 'Bitrix24에 생성됨', skipped: '연결 안 됨', error: '연결 오류' },
  relink: '다시 연결', openCard: '카드 열기', search: '이름, 전화, 이메일 검색', allGroups: '모든 그룹', allStatuses: '모든 상태',
  newPost: '새 게시물', edit: '수정', publish: '게시', archive: '보관', save: '저장', cancel: '취소', send: '보내기',
  newAnnouncement: '알림 보내기', everyone: '전체', cardTab: '앱', notInApp: '앱 미가입', inApp: '앱 사용 중', chatTitle: '앱 채팅',
  reply: '답장 쓰기…', you: '직원',
};

const DICTS = { mn, en, ko };

export function useAppT() {
  const { lang } = useT();
  return DICTS[lang] || mn;
}

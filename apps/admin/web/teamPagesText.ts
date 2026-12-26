// Words of the setting "which team sees which page" (rules/teamPages.tsx) and of the customer centre's list per person.
import { useT } from './i18n';

const mn = {
  pages: {
    customers: ['Харилцагч', 'Багт хуваарилаагүй байгаа шинэ чат, дуудлага. Тэмдэглэсэн баг эдгээр хүмүүсийн нэр, утсыг харж, хариулж чадна.'],
    kt: ['KT', 'KT дугаарын хүсэлт, төлбөр. Нягтлан багийг тэмдэглэвэл цэсэнд нь төлбөрийн хуудас гарна.'],
    shipping: ['Илгээмж', 'Сөүл рүү явуулах бичиг баримт.'],
    arrivals: ['Тосолт', 'Солонгост очих сурагчид, тосох унаа.'],
    universities: ['Сургуулиуд', 'Их сургууль бүрт өргөдөл өгсөн сурагчид.'],
    files: ['Файлууд', 'Багийн файлууд.'],
    training: ['Сургалтын төв', 'Анги, багш, тест. «Дэлгэрэнгүй» горимд гарна.'],
  } as Record<string, [string, string]>,
  all: 'Бүгд', managers: 'Зөвхөн менежер', always: 'Үргэлж', whoOf: (team: string) => `${team}: хэн харах`, nobody: 'Хэн ч харахгүй', managerTag: 'менежер',
  personHint: 'Энд жагсаалт сонговол баг нь хардаггүй ч энэ хүн харилцагчдыг харна.',
};
const en: typeof mn = {
  pages: {
    customers: ['Customers', 'New chats and calls that belong to no team yet. A ticked team reads these people’s names and phones, and can answer them.'],
    kt: ['KT', 'KT number requests and bills. A ticked accounting team gets the bills on its menu.'],
    shipping: ['Parcels', 'Papers sent to Seoul.'],
    arrivals: ['Arrivals', 'Students arriving in Korea and their pick-up.'],
    universities: ['University lists', 'Who applied to each university.'],
    files: ['Files', 'The teams’ files.'],
    training: ['Training centre', 'Classes, teachers and tests. Shown in “Detailed” mode.'],
  },
  all: 'Everyone', managers: 'Managers only', always: 'Always', whoOf: (team) => `${team}: who sees it`, nobody: 'Nobody', managerTag: 'managers',
  personHint: 'With a list chosen here this person sees the customers even when their team doesn’t.',
};
const ko: typeof mn = {
  pages: {
    customers: ['고객', '아직 팀에 배정되지 않은 새 채팅과 전화입니다. 선택한 팀은 이름과 전화번호를 보고 답할 수 있습니다.'],
    kt: ['KT', 'KT 번호 신청과 요금. 회계팀을 선택하면 메뉴에 요금 페이지가 표시됩니다.'],
    shipping: ['우편물', '서울로 보내는 서류.'],
    arrivals: ['입국', '한국에 도착하는 학생과 픽업.'],
    universities: ['대학별 명단', '대학별 지원 학생.'],
    files: ['파일', '팀 파일.'],
    training: ['교육 센터', '반, 강사, 시험. “상세” 모드에서 표시됩니다.'],
  },
  all: '전체', managers: '매니저만', always: '항상', whoOf: (team) => `${team}: 볼 수 있는 사람`, nobody: '없음', managerTag: '매니저',
  personHint: '여기서 목록을 선택하면 팀에 표시되지 않아도 이 사람은 고객을 볼 수 있습니다.',
};

export const TEAM_PAGES_WORDS = { mn, en, ko };
export const useTeamPagesText = () => TEAM_PAGES_WORDS[useT().lang];

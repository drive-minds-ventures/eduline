// The "Make it yours" panel's frame, in the dashboard's three languages. Each tab keeps its own words beside it.
import { useT, type Lang } from '../i18n';

const mn = {
  title: 'Өөрийн болгох', menu: 'Өөрийн болгох', menuHint: 'Өнгө, зураг, товчны дараалал', close: 'Хаах', more: 'Дэлгэрэнгүй тохиргоо',
  tabs: { look: 'Харагдац', home: 'Нүүр', nav: 'Цэс', data: 'Хүснэгт, карт', alerts: 'Мэдэгдэл, чат', fun: 'Хөгжилтэй', share: 'Хуваалцах' },
  surprise: 'Гайхшруул', reset: 'Энэ хэсгийг анхных болгох', resetSure: 'Анхных болгох уу?', resetYes: 'Тийм', keep: 'Үгүй', resetDone: 'Анхныхаараа боллоо',
  standard: 'Энгийн харагдацаар харуулах', standardHint: 'Хамт олон тусалж байхад. Таны тохиргоо устахгүй.', standardOn: 'Одоо энгийн харагдац байна.', backToMine: 'Минийх рүү буцах',
  state: { saved: 'Хадгалсан', saving: 'Хадгалж байна…', local: 'Зөвхөн энэ хөтөч дээр хадгалсан', failed: 'Хадгалж чадсангүй. Дахин оролдоно.' },
};
type Text = typeof mn;
const en: Text = {
  title: 'Make it yours', menu: 'Make it yours', menuHint: 'Colours, picture, button order', close: 'Close', more: 'More options',
  tabs: { look: 'Look', home: 'Home', nav: 'Sidebar', data: 'Tables and cards', alerts: 'Alerts and chat', fun: 'Fun', share: 'Share' },
  surprise: 'Surprise me', reset: 'Reset this tab to normal', resetSure: 'Back to normal?', resetYes: 'Yes, reset', keep: 'No', resetDone: 'Back to normal',
  standard: 'Show the standard look', standardHint: 'For when a colleague helps you. Nothing of yours is lost.', standardOn: 'You see the standard look now.', backToMine: 'Back to mine',
  state: { saved: 'Saved', saving: 'Saving…', local: 'Saved in this browser only', failed: 'Not saved. Trying again soon.' },
};
const ko: Text = {
  title: '내 스타일로 꾸미기', menu: '내 스타일로 꾸미기', menuHint: '색상, 그림, 버튼 순서', close: '닫기', more: '자세한 설정',
  tabs: { look: '화면', home: '홈', nav: '메뉴', data: '표와 카드', alerts: '알림과 채팅', fun: '재미', share: '공유' },
  surprise: '랜덤으로 꾸미기', reset: '이 탭을 기본값으로', resetSure: '기본값으로 되돌릴까요?', resetYes: '네', keep: '아니요', resetDone: '기본값으로 되돌렸어요',
  standard: '기본 화면으로 보기', standardHint: '동료가 도와줄 때 켜세요. 내 설정은 그대로 남아요.', standardOn: '지금은 기본 화면이에요.', backToMine: '내 화면으로 돌아가기',
  state: { saved: '저장됨', saving: '저장 중…', local: '이 브라우저에만 저장됨', failed: '저장하지 못했어요. 곧 다시 시도합니다.' },
};
const ALL: Record<Lang, Text> = { mn, en, ko };
export const useCz = () => ALL[useT().lang] || mn;

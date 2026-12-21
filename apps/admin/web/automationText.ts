// Words for Settings → Automation (the robot engine: Bitrix24's robots run by our app, pipeline by pipeline) and the
// robots' to-dos on the home page.
import { useT } from './i18n';

interface AutomationText {
  nav: string; intro: string; engineOff: string; engineTest: string;
  off: string; preview: string; on: string;
  offHint: string; previewHint: string; onHint: string;
  stagesHere: (n: number, all: number) => string;
  lastWeek: (done: number, would: number, failed: number) => string;
  stays: string; runsHere: string; steps: (n: number) => string;
  confirmOn: (name: string) => string; switched: string;
  recent: string; noSteps: string; record: string; step: string; status: string; when: string;
  statuses: Record<string, string>;
  since: (who: string, when: string) => string;
  todoDo: string; todoDone: string; todoTick: string; todosFold: (n: number) => string;
}

const mn: AutomationText = {
  nav: 'Автомат',
  intro: 'Bitrix24-ийн роботуудыг манай апп шат бүрээр ажиллуулна. Урсгал бүрийг тусад нь асаана: эхлээд «Туршиж харах» горимд юу хийхийг нь шалгаад, дараа нь асаана.',
  engineOff: 'Сервер дээр CRM_RULES унтраастай тул одоохондоо юу ч ажиллахгүй. Асаахын тулд CRM_RULES=all хэрэгтэй.',
  engineTest: 'Сервер дээр CRM_RULES=test: урсгалуудыг зөвхөн «Туршиж харах» горимд ажиллуулна. Асаахын тулд CRM_RULES=all хэрэгтэй, тэр болтол Bitrix24-ийн роботууд ажилласаар байна.',
  off: 'Унтраастай', preview: 'Туршиж харах', on: 'Асаастай',
  offHint: 'Bitrix24-ийн роботууд ажиллана.',
  previewHint: 'Юу хийхийг нь бичиж авна, юу ч өөрчлөхгүй.',
  onHint: 'Манай апп ажиллуулна. Тэр өдөртөө Bitrix24 дээрх энэ урсгалын роботуудыг унтраана.',
  stagesHere: (n, all) => `${all} шатны ${n} нь энд ажиллана`,
  lastWeek: (d, w, f) => `7 хоногт: ${d} хийсэн · ${w} туршсан${f ? ` · ${f} алдаа` : ''}`,
  stays: 'Bitrix24 дээр үлдэнэ', runsHere: 'Энд ажиллана', steps: (n) => `${n} алхам`,
  confirmOn: (name) => `«${name}» урсгалын роботуудыг манай апп ажиллуулах уу? Bitrix24 дээр энэ урсгалын роботуудыг өнөөдөртөө унтраагаарай, эс бөгөөс хоёр удаа ажиллана.`,
  switched: 'Солигдлоо',
  recent: 'Сүүлийн алхмууд', noSteps: 'Одоохондоо алхам алга.', record: 'Карт', step: 'Алхам', status: 'Төлөв', when: 'Хэзээ',
  statuses: { done: 'Хийсэн', would: 'Туршсан', waiting: 'Хүлээж байна', failed: 'Алдаа', skipped: 'Алгассан' },
  since: (who, when) => `${who} · ${when}`,
  todoDo: 'Роботын сануулга', todoDone: 'Хийсэн', todoTick: 'Хийсэн гэж тэмдэглэх', todosFold: (n) => `Роботын сануулга ${n}`,
};

const en: AutomationText = {
  nav: 'Automation',
  intro: "Bitrix24's robots, run by our app stage by stage. Switch each pipeline on by itself: first preview what it would do, then turn it on.",
  engineOff: 'CRM_RULES is off on the server, so nothing runs yet. Switching a pipeline on needs CRM_RULES=all.',
  engineTest: "CRM_RULES=test on the server: pipelines can only be previewed. Switching one on needs CRM_RULES=all; until then Bitrix24's robots keep running.",
  off: 'Off', preview: 'Preview', on: 'On',
  offHint: "Bitrix24's robots run it.",
  previewHint: 'Writes down what it would do and changes nothing.',
  onHint: "Our app runs it. Switch this pipeline's robots off in Bitrix24 the same day.",
  stagesHere: (n, all) => `${n} of ${all} stages run here`,
  lastWeek: (d, w, f) => `Last 7 days: ${d} done · ${w} previewed${f ? ` · ${f} failed` : ''}`,
  stays: 'Stays in Bitrix24', runsHere: 'Runs here', steps: (n) => `${n} steps`,
  confirmOn: (name) => `Let our app run the robots of «${name}»? Switch this pipeline's robots off in Bitrix24 today, or they run twice.`,
  switched: 'Switched',
  recent: 'Last steps', noSteps: 'No steps yet.', record: 'Record', step: 'Step', status: 'Status', when: 'When',
  statuses: { done: 'Done', would: 'Previewed', waiting: 'Waiting', failed: 'Failed', skipped: 'Skipped' },
  since: (who, when) => `${who} · ${when}`,
  todoDo: 'Robot reminder', todoDone: 'Done', todoTick: 'Mark as done', todosFold: (n) => `Robot reminders · ${n}`,
};

export function useAutomationText(): AutomationText {
  const { lang } = useT();
  return lang === 'mn' ? mn : en;
}

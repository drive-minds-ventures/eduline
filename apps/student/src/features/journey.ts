import { router } from 'expo-router';
import { BookOpen, Building2, FileText, GraduationCap, MessageSquare, type LucideIcon } from 'lucide-react-native';

import { academyCourses } from '@/data/mock/academy';
import { languageSchools } from '@/data/mock/languageSchools';
import { findProgram } from '@/data/universityData';
import type { User } from '@/data/types';
import type { Group } from '@/theme';
import type { StepState, TimelineStep } from '@/ui';

import { useSchoolChoices } from './schoolChoices/store';
import { partSections, splitsVisa } from './step3/definitions';
import { programName } from './universities/logic';

/** The five steps per group (M24). Titles are long-form; short labels live in groupThemes[g].steps. */
type StepDef = { title: string; description: string; estimate?: string; icon: LucideIcon };

const steps: Record<Group, StepDef[]> = {
  academy: [
    { title: 'Бүртгэл', description: 'Бүртгэл, хувийн мэдээлэл баталгаажсан', icon: FileText },
    { title: 'Түвшин тогтоох', description: 'Танхим эсвэл онлайн шалгалт өгч түвшнээ тогтоолгоно', icon: MessageSquare },
    { title: 'Анги сонгох', description: 'Түвшинд тохирох анги, цагийн хуваариа сонгоно', icon: BookOpen },
    { title: 'Гэрээ ба төлбөр', description: 'Сургалтын гэрээ байгуулж, төлбөр баталгаажуулна', icon: FileText },
    { title: 'Хичээл эхлэх', description: 'Анги идэвхжсэний дараа хичээлийн хуваарь, ирц нээгдэнэ', icon: GraduationCap },
  ],
  language: [
    { title: 'Бүртгэл', description: 'Бүлэг, түвшингээ сонгосон', icon: FileText },
    { title: 'Хэлний сургууль сонгох', description: 'Хот, дотуур байр, төлбөрөөр харьцуулна', icon: Building2 },
    { title: 'Элсэлтийн мэдээлэл', description: 'Паспорт, санхүүгийн батлан даагч, байр', estimate: '≈ 10 мин', icon: FileText },
    { title: 'Виз ба зөвлөгөө', description: 'D-4 визийн бичиг баримт, зөвлөхтэй уулзалт', icon: MessageSquare },
    { title: 'Гэрээ ба төлбөр', description: 'Элсэлтийн үйлчилгээний гэрээ', icon: FileText },
  ],
  higher: [
    { title: 'Бүртгэл', description: 'Бүлэг, түвшин, хаанаас өргөдөл гаргахаа сонгосон', icon: FileText },
    { title: 'Их сургууль сонгох', description: 'Шаардлага, тэтгэлгээр нь харьцуулж сонгоно', icon: GraduationCap },
    { title: 'Мэдээлэл ба бичиг баримт', description: 'Хувийн мэдээлэл, боловсрол, хэлний оноо', estimate: '≈ 5 мин', icon: FileText },
    { title: 'Зөвлөгөө авах', description: 'Зөвлөхтэйгөө: батлан даагч, D-2 визийн бичиг баримт', icon: MessageSquare },
    { title: 'Гэрээ ба төлбөр', description: 'Элсэлтийн үйлчилгээний гэрээ', icon: FileText },
  ],
};

/** Applying from Korea hides visa wording. */
function stepDefs(user: User): StepDef[] {
  const defs = steps[user.group];
  if (user.group !== 'higher' || user.applyFrom !== 'kr') return defs;
  return defs.map((d, i) =>
    i === 3 ? { ...d, description: 'Зөвлөхтэйгөө: батлан даагч, өргөдлийн бичиг баримт' } : d,
  );
}

/** What was picked in step 2, eg. "Ёнсэй их сургууль · Бизнесийн удирдлага". */
export function choiceSummary(user: User) {
  const c = user.choice;
  if (!c) return null;
  if (c.kind === 'course') {
    const course = academyCourses.find((x) => x.id === c.courseId);
    const slot = course?.slots.find((s) => s.id === c.slotId);
    return course && slot ? `${course.title} · ${slot.label} ${slot.time}` : (c.label || null);
  }
  if (c.kind === 'school') {
    const school = languageSchools.find((x) => x.id === c.schoolId);
    return school ? `${school.shortName} · 2027 ${c.intake.toLowerCase()}` : null;
  }
  const found = findProgram(c.programId);
  return found ? `${found.university.name} · ${programName(found.program)}` : null;
}

function stateFor(n: number, current: number): StepState {
  if (n < current) return 'done';
  if (n === current) return 'now';
  if (n === current + 1) return 'next';
  return 'locked';
}

/** Where the "continue" button of each step goes. Anything else (no screen of its own) opens the journey tab. */
export function openStep(user: User, n: number) {
  if (n === 2) return router.navigate(user.group === 'higher' && useSchoolChoices.getState().choices.length > 0 ? '/my-schools' : '/choose');
  if (n === 3) return router.push('/step3/form');
  if (n === 4 && splitsVisa(user)) return router.push({ pathname: '/step3/form', params: { part: 'visa' } });
  if (n === 4) return router.navigate('/chat'); // the step is the advisor's: visa, guarantor, the meeting
  if (n === 5) return router.push('/contract');
  router.navigate('/journey');
}

/** Progress of a form step ("1/2 хэсэг"): step 3 = the info part, step 4 = higher-ed's visa part. */
function formProgress(user: User, n: number, done: number[]) {
  const part = n === 3 ? 'info' : n === 4 && splitsVisa(user) ? 'visa' : null;
  if (!part) return undefined;
  const shown = partSections(user, part);
  const k = shown.filter((i) => done.includes(i)).length;
  return { value: k / shown.length, label: `${k}/${shown.length} хэсэг` };
}

/** `formDone` = indexes of the form sections finished (see useStep3Progress). */
export function timelineSteps(user: User, formDone: number[] = []): TimelineStep[] {
  const current = user.journeyStep;
  return stepDefs(user).map((def, i) => {
    const n = i + 1;
    const state = stateFor(n, current);
    const description = n === 2 && state === 'done' ? (choiceSummary(user) ?? def.description) : def.description;
    const meta =
      state === 'done' ? user.stepDates[n] : state === 'now' ? def.estimate : state === 'locked' ? `${n - 1}-р алхмын дараа` : undefined;
    return {
      n,
      title: def.title,
      description,
      state,
      meta,
      progress: state === 'now' ? formProgress(user, n, formDone) : undefined,
      action: state === 'now' ? { label: n === 2 ? 'Сонгох' : 'Үргэлжлүүлэх', onPress: () => openStep(user, n) } : undefined,
    };
  });
}

/** The current step, for the Home "next step" card. */
export function currentStep(user: User) {
  const def = stepDefs(user)[Math.min(user.journeyStep, 5) - 1];
  return { n: user.journeyStep, title: def.title, icon: def.icon };
}

export function journeyEncouragement(user: User) {
  if (user.journeyStep <= 2) return { title: 'Сайн эхэллээ!', body: 'Сургуулиа сонгоод мэдээллээ бөглөөрэй.' };
  if (user.journeyStep === 3) return { title: 'Сайн явж байна!', body: 'Мэдээллээ бөглөөд зөвлөхтэйгөө уулзаарай.' };
  return { title: 'Бараг боллоо!', body: 'Зөвлөхтэйгөө ярилцаад гэрээгээ байгуулаарай.' };
}

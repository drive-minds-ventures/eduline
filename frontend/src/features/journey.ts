import { router } from 'expo-router';
import { BookOpen, Building2, FileText, GraduationCap, MessageSquare, type LucideIcon } from 'lucide-react-native';

import { academyCourses } from '@/data/mock/academy';
import { languageSchools } from '@/data/mock/languageSchools';
import { findProgram } from '@/data/universityData';
import type { User } from '@/data/types';
import type { Group } from '@/theme';
import type { StepState, TimelineStep } from '@/ui';

import { openSoon } from './home/navigation';
import { programName } from './universities/logic';

/** The five steps per group (M24). Titles are long-form; short labels live in groupThemes[g].steps. */
type StepDef = { title: string; description: string; estimate?: string; icon: LucideIcon };

const steps: Record<Group, StepDef[]> = {
  academy: [
    { title: 'Бүртгэл', description: 'Бүлэг, түвшингээ сонгосон', icon: FileText },
    { title: 'Хөтөлбөр сонгох', description: 'Анги, цагийн хуваариа сонгоно', icon: BookOpen },
    { title: 'Бүртгэлийн мэдээлэл', description: 'Одоогийн сургалт, түвшин, тохиромжтой цаг', estimate: '≈ 5 мин', icon: FileText },
    { title: 'Түвшин тогтоох', description: 'Үнэгүй 20 минутын уулзалт', icon: MessageSquare },
    { title: 'Гэрээ ба төлбөр', description: 'Сургалтын гэрээ · хуваан төлөх боломжтой', icon: FileText },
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
    { title: 'Мэдээлэл ба бичиг баримт', description: 'Боловсрол, TOPIK, батлан даагч, визийн бичиг баримт', estimate: '≈ 10 мин', icon: FileText },
    { title: 'Зөвлөгөө авах', description: 'Сургууль, тэтгэлэг, D-2 виз, визийн бичиг баримт', icon: MessageSquare },
    { title: 'Гэрээ ба төлбөр', description: 'Элсэлтийн үйлчилгээний гэрээ', icon: FileText },
  ],
};

/** Applying from Korea hides visa wording. */
function stepDefs(user: User): StepDef[] {
  const defs = steps[user.group];
  if (user.group !== 'higher' || user.applyFrom !== 'kr') return defs;
  return defs.map((d, i) =>
    i === 2 ? { ...d, description: 'Боловсрол, TOPIK, хэлний сургуулийн тодорхойлолт' } : i === 3 ? { ...d, description: 'Сургууль, тэтгэлэг, өргөдлийн материал' } : d,
  );
}

/** What was picked in step 2, eg. "Ёнсэй их сургууль · Бизнесийн удирдлага". */
export function choiceSummary(user: User) {
  const c = user.choice;
  if (!c) return null;
  if (c.kind === 'course') {
    const course = academyCourses.find((x) => x.id === c.courseId);
    const slot = course?.slots.find((s) => s.id === c.slotId);
    return course && slot ? `${course.title} · ${slot.label} ${slot.time}` : null;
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

/** Where the "continue" button of each step goes. Unbuilt screens open the placeholder. */
export function openStep(user: User, n: number) {
  if (n === 2) return router.navigate('/choose');
  if (n === 3) return router.push('/step3/form');
  const def = stepDefs(user)[n - 1];
  openSoon(def.title);
}

/** `step3Done` = sections finished in the step 3 form (see useStep3Progress). */
export function timelineSteps(user: User, step3Done = 0): TimelineStep[] {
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
      progress: state === 'now' && n === 3 ? { value: step3Done / 4, label: `${step3Done}/4 хэсэг` } : undefined,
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

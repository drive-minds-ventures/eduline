import { router } from 'expo-router';
import { BookOpen, Building2, FileText, GraduationCap, MessageSquare, type LucideIcon } from 'lucide-react-native';

import { programs, universities } from '@/data/mock/universities';
import type { User } from '@/data/types';
import type { Group } from '@/theme';
import type { StepState, TimelineStep } from '@/ui';

import { openSoon } from './home/navigation';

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

/** "Ёнсэй их сургууль · Бизнесийн удирдлага" once the student picked a program. */
export function choiceSummary(user: User) {
  if (!user.choice) return null;
  const uni = universities.find((u) => u.id === user.choice!.universityId);
  const program = programs.find((p) => p.id === user.choice!.programId);
  return uni && program ? `${uni.name} · ${program.name}` : null;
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
  const def = stepDefs(user)[n - 1];
  openSoon(def.title);
}

export function timelineSteps(user: User): TimelineStep[] {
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
      progress: state === 'now' && n === 3 ? { value: 0, label: '0/4 хэсэг' } : undefined,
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

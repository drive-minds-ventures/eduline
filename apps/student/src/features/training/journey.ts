import type { TrainingMe } from '@eduline/api';
import { router } from 'expo-router';
import { BookOpen, ClipboardCheck, FileSignature, FileText, GraduationCap, type LucideIcon } from 'lucide-react-native';

import type { User } from '@/data/types';
import { monthDay } from '@/features/account';
import { formatDateTime, formatDay } from '@/features/training/logic';
import type { StepState, TimelineStep } from '@/ui';

export type TrainingJourney = {
  currentStep: number;
  doneCount: number;
  nextStep: { n: number; title: string; icon: LucideIcon; onPress: () => void };
  encouragement: { title: string; body: string };
  steps: TimelineStep[];
};

type StepSpec = {
  n: number;
  title: string;
  description: string;
  state: StepState;
  meta?: string;
  action?: TimelineStep['action'];
  heroTitle: string;
  heroIcon: LucideIcon;
  onPress: () => void;
};

/**
 * Derives the 5-step training journey directly from GET /v1/training/me (or the guardian mirror)
 * so both Student and Guardian screens stay in lockstep with live placement, enrollment, contract,
 * payment, and active class state.
 */
export function deriveTrainingJourney(
  me: TrainingMe | null | undefined,
  user: Pick<User, 'stepDates'>,
  opts?: { readOnly?: boolean },
): TrainingJourney {
  const readOnly = Boolean(opts?.readOnly);

  const openEnrollment =
    me?.enrollments.find((e) => e.enrollmentStatus === 'active' || e.enrollmentStatus === 'paused') ??
    me?.enrollments.find((e) => e.enrollmentStatus === 'pending');
  const activeEnrollment =
    openEnrollment && (openEnrollment.enrollmentStatus === 'active' || openEnrollment.enrollmentStatus === 'paused')
      ? openEnrollment
      : undefined;
  const pendingEnrollment = openEnrollment?.enrollmentStatus === 'pending' ? openEnrollment : undefined;

  const graduated = me?.eligibility.source === 'exam_passed' && !me.eligibility.eligibleCourseId;
  const hasEligibleLevel = Boolean(me?.eligibility.eligibleCourseId);
  const openAssessment =
    me?.latestAssessment && (me.latestAssessment.status === 'requested' || me.latestAssessment.status === 'scheduled')
      ? me.latestAssessment
      : null;

  const step1Done = true;
  const step2Done = hasEligibleLevel || graduated || Boolean(openEnrollment);
  const step3Done = Boolean(openEnrollment) || graduated;
  const step4Done = Boolean(activeEnrollment) || graduated;
  const step5Done = graduated;

  const step2Desc = step2Done
    ? graduated
      ? 'Бүх түвшин амжилттай дууссан'
      : me?.eligibility.eligibleLevelCode
        ? `${me.eligibility.eligibleLevelCode} түвшин нээлттэй`
        : openEnrollment?.levelCode
          ? `${openEnrollment.levelCode} түвшин баталгаажсан`
          : 'Таны түвшин баталгаажсан'
    : openAssessment?.scheduledAt
      ? `${formatDateTime(openAssessment.scheduledAt)} · ${openAssessment.format === 'online' ? 'Онлайн шалгалт' : 'Танхимын уулзалт'}`
      : openAssessment
        ? 'Шалгалтын хүсэлт илгээгдсэн · багш цаг товлоно'
        : 'Онлайн тест өгөх эсвэл анхан шатнаас шууд эхлэнэ';

  const step3Desc = openEnrollment
    ? `${openEnrollment.levelCode ? `${openEnrollment.levelCode} · ` : ''}${openEnrollment.className}`
    : graduated
      ? 'Бүх түвшний сургалт амжилттай дүүрсэн'
      : me?.eligibility.source === 'repeat_required'
        ? `${me.eligibility.eligibleLevelCode ?? 'Одоогийн'} түвшинд шинэ анги сонгоно уу`
        : me?.eligibility.source === 'exam_passed' && me.eligibility.eligibleLevelCode
          ? `${me.eligibility.eligibleLevelCode} түвшний анги, хуваариа сонгоно уу`
          : 'Түвшинд тохирох анги, цагийн хуваариа сонгоно';

  let step4Desc = 'Сургалтын гэрээ байгуулж, төлбөр баталгаажуулна';
  let step4ActionLabel = 'Гэрээ зурах';
  if (step4Done) {
    step4Desc =
      activeEnrollment && (activeEnrollment.contractStatus !== 'signed' || !activeEnrollment.paidAt)
        ? 'Анги идэвхжсэн · Гэрээ/төлбөр дутуу'
        : 'Гэрээ болон сургалтын төлбөр баталгаажсан';
  } else if (pendingEnrollment) {
    if (pendingEnrollment.contractStatus === 'unsigned') {
      step4Desc = 'Сонгосон ангийн сургалтын гэрээнд гарын үсэг зурна уу';
      step4ActionLabel = 'Гэрээ зурах';
    } else if (pendingEnrollment.contractStatus === 'pending_guardian') {
      step4Desc = 'Эцэг, эхийн хамтын гарын үсэг хүлээгдэж байна';
      step4ActionLabel = 'Гэрээ харах';
    } else if (!pendingEnrollment.paidAt) {
      step4Desc = 'Гэрээ баталгаажсан · Төлбөр баталгаажихыг хүлээж байна';
      step4ActionLabel = 'Гэрээ харах';
    } else {
      step4Desc = 'Анги идэвхжүүлэлт хүлээгдэж байна';
      step4ActionLabel = 'Гэрээ харах';
    }
  }

  const activeProgress =
    (activeEnrollment ? me?.progress.find((p) => p.courseId === activeEnrollment.courseId) : undefined) ??
    me?.progress[0];
  let step5Desc = 'Анги идэвхжсэний дараа хичээлийн хуваарь, ирц нээгдэнэ';
  if (step5Done) {
    step5Desc = 'Солонгос хэлний хөтөлбөр амжилттай дууслаа';
  } else if (activeEnrollment) {
    const classLabel = `${activeEnrollment.levelCode ? `${activeEnrollment.levelCode} · ` : ''}${activeEnrollment.className}`;
    if (activeEnrollment.enrollmentStatus === 'paused') {
      step5Desc = `${classLabel} · Түр зогссон`;
    } else if (activeProgress && activeProgress.totalSteps > 0) {
      step5Desc = `${classLabel} · ${activeProgress.completedSteps}/${activeProgress.totalSteps} бүлэг`;
    } else if (activeEnrollment.startsOn) {
      step5Desc = `${classLabel} · Эхлэх ${formatDay(activeEnrollment.startsOn)}`;
    } else {
      step5Desc = classLabel;
    }
  }

  const openRegister = () => router.push('/training/register');
  const openChoose = () => router.navigate('/choose');
  const openContract = () =>
    router.push({
      pathname: '/contract',
      params: pendingEnrollment ? { classId: pendingEnrollment.classId } : {},
    });

  const step2State: StepState = step2Done ? 'done' : 'now';
  const step3State: StepState = step3Done ? 'done' : step2Done ? 'now' : 'next';
  const step4State: StepState = step4Done ? 'done' : pendingEnrollment ? 'now' : step3State === 'now' ? 'next' : 'locked';
  const step5State: StepState = step5Done ? 'done' : activeEnrollment ? 'now' : step4State === 'now' ? 'next' : 'locked';

  const specs: StepSpec[] = [
    {
      n: 1,
      title: 'Бүртгэл',
      description: 'Бүртгэл, хувийн мэдээлэл баталгаажсан',
      state: 'done',
      meta: user.stepDates[1],
      heroTitle: 'Бүртгэл дууссан',
      heroIcon: FileText,
      onPress: openRegister,
    },
    {
      n: 2,
      title: 'Түвшин тогтоох',
      description: step2Desc,
      state: step2State,
      meta: step2Done && me?.eligibility.updatedAt ? monthDay(me.eligibility.updatedAt) : undefined,
      action:
        step2State === 'now' && !readOnly
          ? { label: openAssessment ? 'Шалгалт харах' : 'Шалгалт өгөх', onPress: openRegister }
          : undefined,
      heroTitle: openAssessment ? 'Түвшин тогтоох хүсэлт' : 'Түвшин тогтоох шалгалт',
      heroIcon: ClipboardCheck,
      onPress: openRegister,
    },
    {
      n: 3,
      title: 'Анги сонгох',
      description: step3Desc,
      state: step3State,
      meta: step3Done && openEnrollment ? monthDay(openEnrollment.enrolledAt) : undefined,
      action: step3State === 'now' && !readOnly ? { label: 'Анги сонгох', onPress: openRegister } : undefined,
      heroTitle: 'Анги ба хуваарь сонгох',
      heroIcon: BookOpen,
      onPress: openRegister,
    },
    {
      n: 4,
      title: 'Гэрээ ба төлбөр',
      description: step4Desc,
      state: step4State,
      meta:
        step4Done && (activeEnrollment?.contractSignedAt ?? activeEnrollment?.paidAt)
          ? monthDay((activeEnrollment.contractSignedAt ?? activeEnrollment.paidAt)!)
          : undefined,
      action: step4State === 'now' && !readOnly ? { label: step4ActionLabel, onPress: openContract } : undefined,
      heroTitle: pendingEnrollment?.contractStatus === 'signed' ? 'Төлбөр баталгаажуулах' : 'Сургалтын гэрээ зурах',
      heroIcon: FileSignature,
      onPress: openContract,
    },
    {
      n: 5,
      title: 'Хичээл эхлэх',
      description: step5Desc,
      state: step5State,
      meta: activeEnrollment?.startsOn?.slice(5).replace('-', '.'),
      action: step5State === 'now' && !readOnly ? { label: 'Миний сургалт', onPress: openChoose } : undefined,
      heroTitle: step5Done ? 'Хөтөлбөр дууссан' : 'Хичээл ба ирц харах',
      heroIcon: GraduationCap,
      onPress: openChoose,
    },
  ];

  const doneCount = [step1Done, step2Done, step3Done, step4Done, step5Done].filter(Boolean).length;
  const activeSpec = specs.find((s) => s.state === 'now') ?? specs[specs.length - 1];

  const encouragement = step5Done
    ? { title: 'Баяр хүргэе!', body: 'Та солонгос хэлний сургалтын бүх түвшнийг амжилттай дүүргэлээ.' }
    : activeSpec.n === 5
      ? { title: 'Амжилт хүсье!', body: 'Хичээлийн хуваарь, ирц болон бүлгийн явцаа эндээс хянаарай.' }
      : activeSpec.n === 4
        ? { title: 'Бараг бэлэн боллоо!', body: 'Гэрээгээ баталгаажуулж, төлбөр төлөгдмөгц таны анги шууд идэвхжинэ.' }
        : activeSpec.n === 3
          ? { title: 'Түвшин тогтоогдлоо!', body: 'Өөрт тохирох цагийн хуваарьтай ангиа сонгож бүртгүүлээрэй.' }
          : { title: 'Сайн эхэллээ!', body: 'Түвшин тогтоох шалгалт өгч өөрт тохирох ангиа нээгээрэй.' };

  const steps: TimelineStep[] = specs.map((s) => ({
    n: s.n,
    title: s.title,
    description: s.description,
    state: s.state,
    meta:
      readOnly && s.state === 'now'
        ? 'Одоо энэ алхам дээр'
        : s.state === 'locked' && !s.meta
          ? `${s.n - 1}-р алхмын дараа`
          : s.meta,
    action: s.action,
  }));

  return {
    currentStep: activeSpec.n,
    doneCount,
    nextStep: {
      n: activeSpec.n,
      title: activeSpec.heroTitle,
      icon: activeSpec.heroIcon,
      onPress: activeSpec.onPress,
    },
    encouragement,
    steps,
  };
}

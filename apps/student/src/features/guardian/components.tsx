import type { GuardianChild } from '@eduline/api';
import { router } from 'expo-router';
import { ChevronRight, FileSignature, ShieldCheck } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { useUniversityDataVersion } from '@/data/universityData';
import { formatDate, type ContractScope } from '@/features/contract/contract';
import { type AttendanceStatusFilter, useTrainingAttendance } from '@/features/training/api';
import {
  ATTENDANCE_FILTERS,
  AttendanceRow,
  AttendanceSummaryRow,
  CurriculumTrackerCard,
  EnrolledClassCard,
  SessionCard,
} from '@/features/training/components';
import { deriveTrainingJourney } from '@/features/training/journey';
import { hasTrainingRecords, trainingSummaryLine } from '@/features/training/logic';
import { useReloadOnFocus } from '@/lib/useGet';
import { groupThemes, mascots, palette, radius, screen, type Group } from '@/theme';
import {
  Avatar,
  Button,
  Card,
  Chip,
  Icon,
  IconTile,
  JourneyTimeline,
  ProgressRing,
  ProgressSegments,
  SectionHeader,
  SegmentedControl,
  Tag,
  Text,
  type TagTone,
} from '@/ui';

import { relationLabel, useChildTraining } from './api';
import { useChildContract, type GuardianContractState } from './contract';

import { childAsUser, childTimeline, isGroup } from './journey';
import type { PendingSignature } from './todo';
import { metaFor, unknownTag } from '@/lib/known';

export function childName(c: GuardianChild) {
  return [c.firstName, c.lastName].filter(Boolean).join(' ') || 'Таны хүүхэд';
}

/** Reloads only when `tick` increments (pull to refresh), never on initial mount or callback identity changes. */
function useReloadOn(tick: number, reload: () => void) {
  const lastTick = useRef(tick);
  useEffect(() => {
    if (tick === lastTick.current) return;
    lastTick.current = tick;
    reload();
  }, [tick, reload]);
}

/** Who the child is: avatar, name, programme. `summary` is a line under it (eg. active class or current stage). */
export function ChildCard({ child, summary, step, onPress }: { child: GuardianChild; summary?: string; step?: number; onPress?: () => void }) {
  const group = isGroup(child.group) ? child.group : undefined;
  const name = childName(child);
  return (
    <Card style={styles.row} onPress={onPress} accessibilityLabel={onPress ? `${name}, явцыг харах` : name}>
      <Avatar group={group} initial={group ? undefined : name.charAt(0)} size={52} ring />
      <View style={{ flex: 1, gap: 3 }}>
        <Text variant="h4" color="primary" numberOfLines={1}>
          {name}
        </Text>
        <Text variant="caption" color="textMuted" numberOfLines={1}>
          {group ? groupThemes[group].title : `Та: ${metaFor(relationLabel, child.relation, relationLabel.other)}`}
        </Text>
        {summary && (
          <Text variant="captionStrong" color="success" numberOfLines={1}>
            {summary}
          </Text>
        )}
        {step !== undefined && (
          <View style={{ marginTop: 4 }}>
            <ProgressSegments total={5} current={step} showLabel={false} />
          </View>
        )}
      </View>
      {onPress && <Icon icon={ChevronRight} size={20} color="textMuted" />}
    </Card>
  );
}

/** Home: the child with one line on active training class/attendance, or app step. */
export function ChildSummary({ child, tick, onPress }: { child: GuardianChild; tick: number; onPress: () => void }) {
  const isAcademy = child.group === 'academy';
  const training = useChildTraining(child.studentId);
  useReloadOn(tick, training.reload);
  const user = childAsUser(child);
  const tj = isAcademy && user && training.data ? deriveTrainingJourney(training.data, user, { readOnly: true }) : null;
  const currentStep = tj ? tj.currentStep : !isAcademy && user ? Math.min(user.journeyStep, 5) : undefined;
  const step =
    user && currentStep !== undefined
      ? `${currentStep}/5 алхам · ${groupThemes[user.group].steps[currentStep - 1]}`
      : undefined;

  let summary: string | undefined;
  if (training.data && (isAcademy || hasTrainingRecords(training.data))) {
    summary = trainingSummaryLine(training.data);
  } else if (training.loading) {
    summary = 'Ачаалж байна…';
  } else {
    summary = step;
  }

  return <ChildCard child={child} summary={summary} step={currentStep} onPress={onPress} />;
}

/** Read-only Korean language training section for a linked child: classes, sessions, progress, and attendance. */
export function ChildTrainingView({
  child,
  tick,
  training,
}: {
  child: GuardianChild;
  tick: number;
  training: ReturnType<typeof useChildTraining>;
}) {
  const [attFilter, setAttFilter] = useState<AttendanceStatusFilter>('');
  const showTraining = child.group === 'academy' || hasTrainingRecords(training.data);
  const attPath = showTraining ? `/v1/guardian/children/${encodeURIComponent(child.studentId)}/training/attendance` : null;
  const attendance = useTrainingAttendance(attFilter, attPath);

  useReloadOn(tick, attendance.refresh);

  if (training.loading && !training.data) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={palette.navy} />
      </View>
    );
  }
  if (training.error && !training.data) {
    return (
      <Card variant="dashed" style={{ gap: 8 }}>
        <Text variant="caption" color="textMuted">
          Сургалтын мэдээлэл ачаалж чадсангүй.
        </Text>
      </Card>
    );
  }
  if (!training.data || !showTraining) return null;

  const data = training.data;
  const attSummary = attendance.data?.summary ?? data.attendanceSummary;

  return (
    <View style={{ gap: 16 }}>
      <View style={styles.section}>
        <SectionHeader title="Сургалтын ангиуд" />
        {data.enrollments.length > 0 ? (
          data.enrollments.map((en) => (
            <EnrolledClassCard
              key={en.classId}
              item={en}
              onOpenContract={
                en.contractStatus === 'pending_guardian'
                  ? (classId) => router.push({ pathname: '/guardian/contract/[id]', params: { id: child.studentId, classId } })
                  : undefined
              }
            />
          ))
        ) : (
          <Card variant="dashed">
            <Text variant="caption" color="textMuted">
              Одоогоор бүртгүүлсэн сургалтын анги алга.
            </Text>
          </Card>
        )}
      </View>

      {data.upcomingSessions.length > 0 && (
        <View style={styles.section}>
          <SectionHeader title="Ойрын хичээлийн хуваарь" />
          {data.upcomingSessions.map((s) => (
            <SessionCard key={s.id} session={s} />
          ))}
        </View>
      )}

      {data.progress.length > 0 && (
        <View style={styles.section}>
          <SectionHeader title="Сургалтын ахиц" />
          {data.progress.map((p) => (
            <CurriculumTrackerCard key={p.courseId} progress={p} />
          ))}
        </View>
      )}

      <View style={styles.section}>
        <SectionHeader title="Ирцийн мэдээлэл" />
        <AttendanceSummaryRow summary={attSummary} />
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.filterRow}>
          {ATTENDANCE_FILTERS.map((f) => (
            <Chip
              key={f.value || 'all'}
              label={f.label}
              selected={attFilter === f.value}
              onPress={() => setAttFilter(f.value)}
            />
          ))}
        </ScrollView>
        {attendance.loading && !attendance.data ? (
          <ActivityIndicator color={palette.navy} />
        ) : attendance.error && !attendance.data ? (
          <Card variant="dashed">
            <Text variant="caption" color="textMuted">
              {attendance.error}
            </Text>
          </Card>
        ) : (attendance.data?.items.length ?? 0) === 0 ? (
          <Card variant="dashed">
            <Text variant="caption" color="textMuted">
              Ирцийн бүртгэл одоогоор алга.
            </Text>
          </Card>
        ) : (
          <View style={{ gap: 8 }}>
            {attendance.data!.items.map((item) => (
              <AttendanceRow key={item.id} item={item} />
            ))}
            {attendance.error && (
              <Text variant="caption" color="danger">
                {attendance.error}
              </Text>
            )}
            {attendance.data!.nextCursor !== '' && (
              <Button
                label="Цааш харах"
                variant="secondary"
                size="sm"
                loading={attendance.loadingMore}
                onPress={attendance.loadMore}
              />
            )}
          </View>
        )}
      </View>
    </View>
  );
}

/**
 * Явц tab, one child: the same picture the child has on Үйл явц (M24) — steps done, the contract,
 * read-only training/attendance, and the five steps.
 */
export function ChildProgress({ child, tick }: { child: GuardianChild; tick: number }) {
  useUniversityDataVersion(); // the timeline names the chosen programme
  const programs = (child.programs?.length ? child.programs : [child.group]).filter(isGroup);
  const [selected, setSelected] = useState<Group | null>(null);
  const activeGroup: Group | undefined = selected && programs.includes(selected) ? selected : programs[0];
  const activeChild: GuardianChild = programs.length > 1 && activeGroup ? { ...child, group: activeGroup } : child;
  const isAcademy = activeChild.group === 'academy';
  const contractScope: ContractScope | undefined = programs.length > 1 ? (isAcademy ? 'training' : 'deal') : undefined;
  const training = useChildTraining(child.studentId);
  useReloadOn(tick, training.reload);
  const user = childAsUser(activeChild);
  const tj = isAcademy && user && training.data ? deriveTrainingJourney(training.data, user, { readOnly: true }) : null;
  const done = tj ? tj.doneCount : !isAcademy && user ? Math.min(user.journeyStep - 1, 5) : null;

  return (
    <View style={{ gap: 12 }}>
      <ChildCard child={activeChild} />

      {programs.length > 1 && activeGroup && (
        <SegmentedControl<Group>
          accessibilityLabel="Хөтөлбөр солих"
          options={programs.map((g) => ({ value: g, label: groupThemes[g].title }))}
          value={activeGroup}
          onChange={setSelected}
        />
      )}

      {user && done !== null && (
        <View style={styles.hero}>
          <ProgressRing value={done} total={5} />
          <View style={{ flex: 1, gap: 4, maxWidth: 160, zIndex: 1 }}>
            <Text variant="h3" color={palette.white}>
              {done}/5 алхам дууссан
            </Text>
            <Text variant="caption" color="onPrimaryMuted">
              {groupThemes[user.group].kicker}
            </Text>
          </View>
          <Image source={mascots[user.group]} style={styles.mascot} resizeMode="contain" />
        </View>
      )}

      <ChildContractCard child={activeChild} tick={tick} scope={contractScope} />

      {(isAcademy || programs.length === 1) && <ChildTrainingView child={activeChild} tick={tick} training={training} />}

      {user && (!isAcademy || tj) && (
        <View style={{ gap: 10 }}>
          <Text variant="kicker" color="textMuted">
            Алхмууд
          </Text>
          <JourneyTimeline steps={tj ? tj.steps : childTimeline(user)} />
        </View>
      )}
    </View>
  );
}

const contractTag: Record<GuardianContractState['status'], { label: string; tone: TagTone }> = {
  waiting_child: { label: 'Хүүхэд гарын үсэг зураагүй', tone: 'neutral' },
  ready: { label: 'Таны гарын үсэг хэрэгтэй', tone: 'warning' },
  signed: { label: 'Хоёулаа баталгаажуулсан', tone: 'success' },
};
const childSignedTag: { label: string; tone: TagTone } = { label: 'Хүүхэд гарын үсэг зурсан', tone: 'success' };

/** The contract: whether the child signed, and the parent's own co-signature (contract §8, under 18). */
function ChildContractCard({ child, tick, scope }: { child: GuardianChild; tick: number; scope?: ContractScope }) {
  const { data, reload } = useChildContract(child.studentId, undefined, scope);
  useReloadOn(tick, reload);
  useReloadOnFocus(reload);
  if (!data) return null;
  // Over 18 with nothing signed yet: no contract business for the parent.
  if (!data.guardianRequired && data.status === 'waiting_child') return null;

  // Follow-up to PR 68: a child of 18 or over signs alone, so "ready" isn't a request for the parent's signature.
  const childOnly = data.status === 'ready' && !data.guardianRequired;
  const tag = childOnly ? childSignedTag : metaFor(contractTag, data.status, unknownTag);
  const open = () =>
    router.push({
      pathname: '/guardian/contract/[id]',
      params: {
        id: child.studentId,
        ...(data.classId ? { classId: data.classId } : {}),
        ...(scope ? { scope } : {}),
      },
    });
  const childSigned = `${childName(child)} ${data.studentSignature ? formatDate(data.studentSignature.signedAt) + '-нд ' : ''}гарын үсэг зурсан.`;
  const body =
    data.status === 'waiting_child'
      ? child.group === 'academy'
        ? 'Хүүхэд тань ангиа сонгоод гэрээнд гарын үсэг зурсны дараа та энд хамт баталгаажуулна.'
        : 'Зөвлөх гэрээг бэлтгэсний дараа хүүхэд тань эхэлж гарын үсэг зурна. Дараа нь та энд хамт баталгаажуулна.'
      : childOnly
        ? `${childSigned} 18 нас хүрсэн тул таны гарын үсэг шаардлагагүй.`
        : data.status === 'ready'
          ? `${childSigned} 18 нас хүрээгүй тул таны гарын үсэг хэрэгтэй.`
          : `Та ${data.guardianSignature ? formatDate(data.guardianSignature.signedAt) + '-нд ' : ''}гэрээг хамт баталгаажуулсан.`;

  return (
    <Card style={{ gap: 12 }} accessibilityLabel={`Гэрээ: ${tag.label}`}>
      <View style={styles.row}>
        <IconTile
          icon={data.status === 'signed' || childOnly ? ShieldCheck : FileSignature}
          size={40}
          radius={20}
          bg={data.status === 'signed' || childOnly ? palette.greenSoft : palette.blueSoft}
          fg={palette.navy}
          iconSize={20}
        />
        <View style={{ flex: 1, gap: 4 }}>
          <Text variant="kicker" color="textMuted">
            Гэрээ
          </Text>
          <Tag label={tag.label} tone={tag.tone} size="sm" />
        </View>
      </View>
      <Text variant="body" color="textMuted">
        {body}
      </Text>
      {data.status === 'ready' && !childOnly && <Button label="Гэрээ уншаад гарын үсэг зурах" iconLeft={FileSignature} onPress={open} />}
      {(data.status === 'signed' || childOnly) && <Button label="Гэрээ харах" variant="outline" onPress={open} />}
    </Card>
  );
}

/** Явц with more than one child: a row of pills, one per child (avatar + first name). */
export function ChildPicker({ items, selected, onSelect }: { items: GuardianChild[]; selected: string; onSelect: (id: string) => void }) {
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      style={{ marginHorizontal: -screen.paddingX }}
      contentContainerStyle={styles.picker}
      accessibilityRole="tablist">
      {items.map((c) => {
        const on = c.studentId === selected;
        const group = isGroup(c.group) ? c.group : undefined;
        const name = c.firstName.replace(/^test\s+/i, '') || childName(c);
        return (
          <Pressable
            key={c.studentId}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            accessibilityLabel={childName(c)}
            onPress={() => onSelect(c.studentId)}
            style={({ pressed }) => [styles.pill, on && styles.pillOn, pressed && { opacity: 0.7 }]}>
            <Avatar group={group} initial={group ? undefined : name.charAt(0)} size={28} bg={on ? palette.white : undefined} />
            <Text variant="bodyStrong" color={on ? palette.white : 'primary'} numberOfLines={1}>
              {name}
            </Text>
          </Pressable>
        );
      })}
    </ScrollView>
  );
}

/** Home, on top: what waits for the parent (a contract to co-sign), one card per child. */
export function ActionBanner({ items }: { items: PendingSignature[] }) {
  if (!items.length) return null;
  return (
    <View style={{ gap: 10 }}>
      {items.map((p) => {
        const label =
          p.scope === 'training' ? 'сургалтын гэрээ' : p.scope === 'deal' ? 'элсэлтийн гэрээ' : 'гэрээ';
        return (
          <Card
            key={`${p.studentId}:${p.scope ?? ''}`}
            style={styles.action}
            onPress={() =>
              router.push({
                pathname: '/guardian/contract/[id]',
                params: {
                  id: p.studentId,
                  ...(p.classId ? { classId: p.classId } : {}),
                  ...(p.scope ? { scope: p.scope } : {}),
                },
              })
            }
            accessibilityLabel={`${p.name}-ийн ${label}нд таны гарын үсэг хэрэгтэй`}>
            <IconTile icon={FileSignature} size={44} radius={22} bg={palette.white} fg={palette.amberText} iconSize={22} />
            <View style={{ flex: 1, gap: 2 }}>
              <Text variant="kicker" color={palette.amberText}>
                Таны гарын үсэг хэрэгтэй
              </Text>
              <Text variant="bodyStrong" color="primary">
                {p.name}-ийн {label}г хамт баталгаажуулна уу
              </Text>
            </View>
            <Icon icon={ChevronRight} size={20} color={palette.amberText} />
          </Card>
        );
      })}
    </View>
  );
}

/** "No children linked yet" (the invite isn't accepted, or the student removed the link). */
export function NoChildren() {
  return (
    <Card variant="dashed" style={{ gap: 6 }}>
      <Text variant="bodyStrong" color="primary">
        Холбогдсон хүүхэд алга
      </Text>
      <Text variant="caption" color="textMuted">
        Хүүхэд тань аппаас урилга илгээж, та кодыг нь оруулсны дараа энд харагдана.
      </Text>
    </Card>
  );
}

const styles = StyleSheet.create({
  picker: { paddingHorizontal: screen.paddingX, gap: 8 },
  pill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    paddingVertical: 6,
    paddingLeft: 6,
    paddingRight: 14,
    borderRadius: 999,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
    maxWidth: 200,
  },
  pillOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  row: { flexDirection: 'row', alignItems: 'center', gap: 14 },
  action: { flexDirection: 'row', alignItems: 'center', gap: 12, backgroundColor: palette.amberSoft, borderColor: palette.amberSoft },
  hero: {
    backgroundColor: palette.navy,
    borderRadius: radius.hero - 2,
    padding: 18,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 16,
    overflow: 'hidden',
  },
  mascot: { position: 'absolute', right: -10, bottom: -8, height: 110, width: 100 },
  center: { paddingVertical: 16, alignItems: 'center' },
  section: { gap: 10 },
  filterRow: { gap: 8, paddingVertical: 2 },
});

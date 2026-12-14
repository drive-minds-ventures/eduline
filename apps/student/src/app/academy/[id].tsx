import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Check, Info } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useAcademyCourse } from '@/data/hooks';
import type { CourseSlot } from '@/data/types';
import { isRecommended, levelTarget } from '@/features/academy/logic';
import { openSoon } from '@/features/home/navigation';
import { goBack } from '@/features/navigation';
import { SaveButton } from '@/features/saved/SaveButton';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, CheckItem, FactTile, Icon, IconButton, Mascot, Screen, ScreenHeader, Tag, Text } from '@/ui';

/** M13 — Академийн хөтөлбөрийн дэлгэрэнгүй: pick a time slot and register (step 2 for academy). */
export default function CourseScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const user = useSession((s) => s.user);
  const choose = useSession((s) => s.choose);
  const { data: course } = useAcademyCourse(id);
  const insets = useSafeAreaInsets();
  const chosenSlot = user?.choice?.kind === 'course' && user.choice.courseId === id ? user.choice.slotId : undefined;
  const [slotId, setSlotId] = useState(chosenSlot ?? course?.slots.find((s) => s.seats > 0)?.id);

  if (!user) return null;
  if (!course) {
    return (
      <Screen header={<ScreenHeader title="Олдсонгүй" onBack={() => goBack('/choose')} />}>
        <Text variant="bodyLg" color="textMuted">
          Энэ хөтөлбөрийн мэдээлэл олдсонгүй.
        </Text>
      </Screen>
    );
  }

  const chosen = chosenSlot != null && chosenSlot === slotId;
  const register = () => {
    if (!slotId) return;
    choose({ kind: 'course', courseId: course.id, slotId });
    router.dismissAll();
    router.navigate('/journey');
  };

  return (
    <Screen
      padding="none"
      safeTop={false}
      gap={16}
      contentStyle={{ paddingTop: 0 }}
      footer={
        <View style={styles.footer}>
          <View>
            <Text variant="small" color="textMuted">
              Сургалтын төлбөр
            </Text>
            <Text variant="h5" style={{ fontSize: 17 }}>
              {course.price}
            </Text>
            {course.installments && (
              <Text variant="smallStrong" color="success">
                Хуваан төлөх боломжтой
              </Text>
            )}
          </View>
          {chosen ? (
            <Button label="Бүртгүүлсэн · Үйл явц" variant="accent" iconLeft={Check} flex onPress={() => router.navigate('/journey')} />
          ) : (
            <Button label="Энэ ангид бүртгүүлэх" flex disabled={!slotId} onPress={register} />
          )}
        </View>
      }>
      <View style={[styles.hero, { paddingTop: insets.top + 12, height: 220 + insets.top }]}>
        <View style={styles.heroBar}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
          <View style={styles.saveWrap}>
            <SaveButton kind="course" id={course.id} variant="square" />
          </View>
        </View>
        <View style={{ alignSelf: 'flex-start', marginTop: 8 }}>
          {isRecommended(course, user) ? (
            <Tag label={`Танд тохирно · ${levelTarget[course.level]}`} tone="primary" />
          ) : (
            <Tag label={course.tag.label} tone={course.tag.tone} />
          )}
        </View>
        <Text variant="display">{course.title}</Text>
        <Text variant="body" color={palette.eggshellTextDeep} style={{ maxWidth: 220 }}>
          {course.address}
        </Text>
        <View style={styles.mascot} pointerEvents="none">
          <Mascot group="academy" height={130} />
        </View>
      </View>

      <View style={styles.pad}>
        <View style={styles.gridRow}>
          <FactTile label="Хугацаа" value={course.duration} />
          <FactTile label="Эхлэх" value={course.start} />
        </View>
        <View style={styles.gridRow}>
          <FactTile label="Хэлбэр" value={course.format} />
          <FactTile label="Сул суудал" value={`${course.seatsLeft} / ${course.seatsTotal}`} />
        </View>

        <View style={{ gap: 10, marginTop: 6 }}>
          <Text variant="h5" style={{ fontSize: 17 }}>
            Цагаа сонгох
          </Text>
          {course.slots.map((s) => (
            <SlotRow key={s.id} slot={s} selected={s.id === slotId} onPress={() => setSlotId(s.id)} />
          ))}
        </View>

        <Card style={{ gap: 10, marginTop: 6 }}>
          <Text variant="bodyBold" color="primary">
            Хөтөлбөрт багтсан
          </Text>
          {course.included.map((t) => (
            <CheckItem key={t}>{t}</CheckItem>
          ))}
        </Card>

        <Pressable accessibilityRole="button" onPress={() => openSoon('Уулзалт товлох')} style={styles.info}>
          <Icon icon={Info} size={20} color="primary" />
          <Text variant="caption" color="primary" style={{ flex: 1 }}>
            Түвшингээ мэдэхгүй байна уу?{' '}
            <Text variant="captionStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
              Үнэгүй түвшин тогтоох уулзалт
            </Text>{' '}
            товлоорой.
          </Text>
        </Pressable>
      </View>
    </Screen>
  );
}

/** Radio row with seat availability; full slots are disabled. */
function SlotRow({ slot, selected, onPress }: { slot: CourseSlot; selected: boolean; onPress: () => void }) {
  const full = slot.seats === 0;
  return (
    <Pressable
      accessibilityRole="radio"
      accessibilityState={{ selected, disabled: full }}
      accessibilityLabel={`${slot.label} ${slot.time}, ${slot.days}`}
      disabled={full}
      onPress={onPress}
      style={[styles.slot, selected && styles.slotOn, full && { opacity: 0.7 }]}>
      <View style={[styles.radio, selected ? styles.radioOn : styles.radioOff]} />
      <View style={{ flex: 1 }}>
        <Text variant="bodyBold" color="primary">
          {slot.label} · {slot.time}
        </Text>
        <Text variant="caption" color="textMuted">
          {slot.days}
        </Text>
      </View>
      {full ? (
        <Tag label="Дүүрсэн" tone="neutral" />
      ) : (
        <Tag label={`${slot.seats} суудал`} tone={slot.seats <= 3 ? 'warning' : 'success'} />
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  hero: { backgroundColor: palette.eggshell, paddingHorizontal: 20, gap: 8, overflow: 'hidden' },
  heroBar: { flexDirection: 'row', justifyContent: 'space-between' },
  saveWrap: { borderWidth: 1, borderColor: palette.line, borderRadius: radius.lg, backgroundColor: palette.white },
  mascot: { position: 'absolute', right: 16, bottom: -4 },
  pad: { paddingHorizontal: 20, gap: 8 },
  gridRow: { flexDirection: 'row', gap: 8 },
  slot: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
    borderRadius: radius.xl,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
  },
  slotOn: { borderWidth: 2, borderColor: palette.forest, backgroundColor: palette.greenWash, paddingVertical: 11, paddingHorizontal: 13 },
  radio: { width: 22, height: 22, borderRadius: 11 },
  radioOn: { borderWidth: 6, borderColor: palette.navy },
  radioOff: { borderWidth: 2, borderColor: palette.dotIdle },
  info: { flexDirection: 'row', gap: 10, alignItems: 'center', backgroundColor: palette.blueSoft, borderRadius: radius.lg, padding: 12, marginTop: 6 },
  footer: { flexDirection: 'row', alignItems: 'center', gap: 14 },
});

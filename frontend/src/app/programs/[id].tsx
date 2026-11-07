import { router, useLocalSearchParams } from 'expo-router';
import { ArrowLeft, Check, Clock, MessageSquare, TriangleAlert, type LucideIcon } from 'lucide-react-native';
import { Image, Pressable, StyleSheet, View } from 'react-native';

import { useProgram, useUniversity } from '@/data/hooks';
import type { User, UniProgram } from '@/data/types';
import { openSoon } from '@/features/home/navigation';
import { goBack } from '@/features/navigation';
import { SaveButton } from '@/features/universities/components';
import { degreeLabel, requirementStatus, type RequirementStatus } from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { mascots, palette, radius } from '@/theme';
import { Button, Card, FactTile, Icon, IconButton, Screen, Tag, Text } from '@/ui';

/** M20 — Хөтөлбөрийн дэлгэрэнгүй */
export default function ProgramScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const user = useSession((s) => s.user);
  const chooseProgram = useSession((s) => s.chooseProgram);
  const { data: program } = useProgram(id);
  const { data: uni } = useUniversity(program?.universityId);

  if (!user) return null;
  if (!program || !uni) {
    return (
      <Screen header={<Header />}>
        <Text variant="bodyLg" color="textMuted">
          Энэ хөтөлбөрийн мэдээлэл олдсонгүй.
        </Text>
      </Screen>
    );
  }

  const chosen = user.choice?.programId === program.id;
  const choose = () => {
    chooseProgram(uni.id, program.id);
    router.dismissAll();
    router.navigate('/journey');
  };

  return (
    <Screen
      header={<Header saveId={uni.id} />}
      gap={16}
      footer={
        <View style={styles.footer}>
          <Pressable accessibilityRole="button" accessibilityLabel="Зөвлөхөөс асуух" onPress={() => openSoon('Зөвлөхтэй чат')} style={styles.chatBtn}>
            <Icon icon={MessageSquare} size={22} color="primary" />
          </Pressable>
          {chosen ? (
            <Button label="Сонгосон · Үйл явц руу" variant="accent" iconLeft={Check} flex onPress={() => router.navigate('/journey')} />
          ) : (
            <Button label="Энэ хөтөлбөрийг сонгох" flex onPress={choose} />
          )}
        </View>
      }>
      <View style={{ gap: 6 }}>
        <Text variant="captionStrong" color="success">
          {uni.name} · {degreeLabel[program.degree]}
        </Text>
        <Text variant="h1">{program.name}</Text>
        <Text variant="caption" color="textMuted">
          {program.school}
        </Text>
      </View>

      <View style={styles.facts}>
        <FactTile label="Хугацаа" value={`${program.durationYears} жил`} />
        <FactTile label="Хичээл заах хэл" value={program.teachingLanguage} />
        <FactTile label="Төлбөр / улирал" value={program.tuitionPerTerm} />
      </View>

      {program.quizMatch && (
        <Pressable accessibilityRole="button" onPress={() => openSoon('Тестийн үр дүн')} style={styles.quiz}>
          <Image source={mascots.language} style={{ height: 52, width: 46 }} resizeMode="contain" />
          <Text variant="caption" color="#2B3A1E" style={{ flex: 1 }}>
            <Text variant="captionStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }}>
              Мэргэжлийн тесттэй тохирлоо.
            </Text>{' '}
            Таны сонирхолд хамгийн ойр 3 чиглэлийн нэг.
          </Text>
        </Pressable>
      )}

      <Requirements program={program} user={user} />

      <Card padding={16} style={{ gap: 10 }}>
        <Text variant="bodyBold" color="primary">
          Тэтгэлэг
        </Text>
        {program.scholarships.map((s) => (
          <View key={s.name} style={styles.scholarship}>
            <Text variant="body" style={{ flex: 1 }}>
              {s.name}
            </Text>
            <Tag label={s.value} tone="success" />
          </View>
        ))}
        <Text variant="small" color="textMuted">
          Нөхцөл жил бүр шинэчлэгдэнэ. Сүүлд шинэчилсэн: {program.scholarshipsUpdated}
        </Text>
      </Card>
    </Screen>
  );
}

function Header({ saveId }: { saveId?: string }) {
  return (
    <View style={styles.header}>
      <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => goBack('/choose')} />
      {saveId && (
        <View style={styles.saveWrap}>
          <SaveButton id={saveId} variant="square" />
        </View>
      )}
    </View>
  );
}

const statusVisual: Record<RequirementStatus, { icon: LucideIcon; bg: string; fg: string; text: string }> = {
  ok: { icon: Check, bg: palette.green, fg: palette.navy, text: palette.slate },
  warn: { icon: TriangleAlert, bg: palette.amberSoft, fg: palette.amberText, text: palette.amberText },
  pending: { icon: Clock, bg: palette.divider, fg: palette.slate, text: palette.slate },
};

/** "Элсэлтийн шаардлага ба таны байдал" — each requirement checked against the student. */
function Requirements({ program, user }: { program: UniProgram; user: User }) {
  return (
    <Card padding={0} style={{ paddingHorizontal: 16, paddingVertical: 4 }}>
      <Text variant="bodyBold" color="primary" style={{ paddingTop: 12, paddingBottom: 4 }}>
        Элсэлтийн шаардлага ба таны байдал
      </Text>
      {program.requirements.map((req, i) => {
        const { status, detail } = requirementStatus(req, user);
        const v = statusVisual[status];
        return (
          <View key={req.title} style={[styles.req, i < program.requirements.length - 1 && styles.reqDivider]}>
            <View style={[styles.reqDot, { backgroundColor: v.bg }]}>
              <Icon icon={v.icon} size={14} color={v.fg} strokeWidth={status === 'ok' ? 3 : 2.4} />
            </View>
            <View style={{ flex: 1, gap: 2 }}>
              <Text variant="bodyBold">{req.title}</Text>
              <Text variant="caption" color={v.text}>
                {detail}
              </Text>
            </View>
          </View>
        );
      })}
    </Card>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', paddingHorizontal: 20, paddingTop: 8 },
  saveWrap: { borderWidth: 1, borderColor: palette.line, borderRadius: radius.lg },
  facts: { flexDirection: 'row', gap: 8 },
  quiz: { backgroundColor: palette.greenSoft, borderRadius: radius.card, paddingVertical: 12, paddingHorizontal: 14, flexDirection: 'row', gap: 12, alignItems: 'center' },
  req: { flexDirection: 'row', gap: 12, alignItems: 'flex-start', paddingVertical: 12 },
  reqDivider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  reqDot: { width: 24, height: 24, borderRadius: 12, alignItems: 'center', justifyContent: 'center', marginTop: 1 },
  scholarship: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 10 },
  footer: { flexDirection: 'row', gap: 12 },
  chatBtn: {
    width: 52,
    height: 52,
    borderRadius: radius.xl,
    borderWidth: 1.5,
    borderColor: palette.lineStrong,
    alignItems: 'center',
    justifyContent: 'center',
  },
});

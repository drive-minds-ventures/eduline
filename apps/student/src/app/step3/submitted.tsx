import { router, useLocalSearchParams } from 'expo-router';
import { Check } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';

import { currentStep } from '@/features/journey';
import { advisorFor } from '@/features/step3/definitions';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Icon, Mascot, Screen, Text } from '@/ui';

/**
 * M29 — Мэдээлэл илгээгдлээ: step 3 done, advisor card, next step → chat.
 * `?part=visa`: higher-ed's step 4 documents were sent; the step ends when the consultant moves the deal.
 */
export default function SubmittedScreen() {
  const { part } = useLocalSearchParams<{ part?: string }>();
  const visa = part === 'visa';
  const user = useSession((s) => s.user);
  if (!user) return null;

  const advisor = advisorFor(user);
  const next = currentStep(user);

  return (
    <Screen
      padding="form"
      gap={20}
      contentStyle={{ paddingTop: 32 }}
      footer={
        <View style={{ gap: 10 }}>
          <Button label="Зөвлөхтэйгөө чатлах" onPress={() => router.navigate('/chat')} />
          <Button label="Үйл явц руу буцах" variant="outline" onPress={() => router.navigate('/journey')} />
        </View>
      }>
      <View style={styles.hero}>
        <Mascot group={user.group} height={200} />
        <View style={styles.check}>
          <Icon icon={Check} size={26} color="primary" strokeWidth={3} />
        </View>
      </View>

      <View style={{ gap: 8 }}>
        <Text variant="h1" align="center">
          {visa ? 'Бичиг баримт илгээгдлээ!' : 'Мэдээлэл илгээгдлээ!'}
        </Text>
        <Text variant="bodyLg" color="textMuted" align="center">
          {visa
            ? 'Зөвлөх тань батлан даагч, бичиг баримтыг шалгаад тантай холбогдоно.'
            : '3-р алхам дууслаа. Зөвлөх тань мэдээллийг тань хараад холбогдоно.'}
        </Text>
      </View>

      <Card padding={14} style={styles.advisor}>
        <View style={styles.avatar}>
          <Text variant="h5" color={palette.white}>
            {advisor.initial}
          </Text>
          <View style={styles.online} />
        </View>
        <View style={{ flex: 1, gap: 2 }}>
          <Text variant="bodyBold" color="primary">
            Зөвлөх {advisor.name}
          </Text>
          <Text variant="caption" color="textMuted">
            {advisor.role} · {advisor.reply}
          </Text>
        </View>
      </Card>

      <View style={styles.next}>
        <View style={styles.pill}>
          <Text variant="kicker" color={palette.eggshellText}>
            {Math.min(next.n, 5)}/5
          </Text>
        </View>
        <Text variant="body" color="#5C3B00" style={{ flex: 1 }}>
          Дараагийн алхам:{' '}
          <Text variant="bodyBold" color="#5C3B00">
            {next.title}
          </Text>
        </Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  hero: {
    alignSelf: 'center',
    width: 230,
    height: 230,
    borderRadius: 115,
    backgroundColor: palette.greenSoft,
    alignItems: 'center',
    justifyContent: 'flex-end',
  },
  check: {
    position: 'absolute',
    top: 14,
    right: 6,
    width: 52,
    height: 52,
    borderRadius: 26,
    backgroundColor: palette.green,
    borderWidth: 4,
    borderColor: palette.ground,
    alignItems: 'center',
    justifyContent: 'center',
  },
  advisor: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  avatar: { width: 48, height: 48, borderRadius: 24, backgroundColor: palette.navy, alignItems: 'center', justifyContent: 'center' },
  online: {
    position: 'absolute',
    right: 0,
    bottom: 0,
    width: 12,
    height: 12,
    borderRadius: 6,
    backgroundColor: '#3DBA4E',
    borderWidth: 2,
    borderColor: palette.white,
  },
  next: { backgroundColor: palette.amberSoft, borderRadius: radius.xl, paddingVertical: 12, paddingHorizontal: 14, flexDirection: 'row', gap: 10, alignItems: 'center' },
  pill: { backgroundColor: palette.white, borderRadius: radius.pill, paddingHorizontal: 8, paddingVertical: 4 },
});

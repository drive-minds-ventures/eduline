import type { TrainingMe } from '@eduline/api';
import { router } from 'expo-router';
import { Bell, ClipboardList, GraduationCap } from 'lucide-react-native';
import { Image, Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';

import type { User } from '@/data/types';
import { useDocumentBox, useDocumentBoxOnFocus } from '@/features/documents/box';
import { getHomeCopy, greeting } from '@/features/group';
import { trackEnded, type ApplicationTrack } from '@/features/applications/applications';
import { currentStep, openStep } from '@/features/journey';
import { useNotifications } from '@/features/notifications/notifications';
import { deriveTrainingJourney } from '@/features/training/journey';
import { mascots, palette, radius } from '@/theme';
import { Avatar, IconButton, Logo, NextStepCard, Tag, Text } from '@/ui';

/** Header row: logo · bell · mascot avatar (M09–M11). */
export function HomeHeader({ user }: { user: User }) {
  const { width } = useWindowDimensions();
  const isAcademy = user.group === 'academy';
  useDocumentBoxOnFocus(isAcademy ? null : user);
  const outstanding = useDocumentBox((s) => (isAcademy ? 0 : (s.data?.outstanding ?? 0)));
  const requested = useDocumentBox((s) => !isAcademy && !!s.data?.groups.some((g) => g.items.some((l) => l.requested)));
  const unread = useNotifications((s) => s.unread);
  return (
    <View style={styles.header}>
      <Logo size={width < 360 ? 'sm' : 'md'} />
      <View style={{ flexDirection: 'row', gap: width < 360 ? 0 : 8 }}>
        <IconButton
          icon={ClipboardList}
          accessibilityLabel={outstanding ? `Материал ба анкет, ${outstanding} бичиг баримт дутуу` : 'Материал ба анкет'}
          dot={outstanding > 0 || requested}
          onPress={() => router.push('/documents')}
        />
        <IconButton
          icon={Bell}
          accessibilityLabel={unread ? `Мэдэгдэл, ${unread} уншаагүй` : 'Мэдэгдэл'}
          dot={unread > 0}
          onPress={() => router.push('/notifications')}
        />
        <Pressable accessibilityRole="button" accessibilityLabel="Профайл" onPress={() => router.navigate('/profile')}>
          <Avatar group={user.group} size={44} ring />
        </Pressable>
      </View>
    </View>
  );
}

/** Navy hero: group tag, greeting, mascot and the "next step" card. */
export function HomeHero({
  user,
  trainingMe,
  trainingPending = false,
  tracks = [],
}: {
  user: User;
  trainingMe?: TrainingMe | null;
  trainingPending?: boolean;
  tracks?: ApplicationTrack[];
}) {
  const copy = getHomeCopy(user);
  const next = currentStep(user);
  const academyNext = user.group === 'academy' && trainingMe ? deriveTrainingJourney(trainingMe, user).nextStep : null;
  // After the contract (language / higher): the current milestone of the first track (Journey shows them all).
  const after = user.group === 'academy' ? undefined : tracks[0];
  const milestone = after && !after.finished && !trackEnded(after) ? after.milestones[Math.max(after.current, 0)] : null;
  return (
    <View style={styles.hero}>
      <Image source={mascots[user.group]} style={styles.mascot} resizeMode="contain" accessibilityIgnoresInvertColors />
      <Tag label={copy.heroTag} tone="onPrimary" />
      <View style={{ gap: 6, maxWidth: 220 }}>
        <Text variant="h1" color={palette.white}>
          {greeting(user)}
        </Text>
        <Text variant="body" color="onPrimaryMuted">
          {after ? 'Өргөдлийн явц, дараагийн алхмаа эндээс хараарай.' : copy.heroSubtitle}
        </Text>
      </View>
      {user.group === 'academy' ? (
        !trainingPending && academyNext ? (
          <NextStepCard step={academyNext.n} title={academyNext.title} icon={academyNext.icon} onPress={academyNext.onPress} />
        ) : null
      ) : after ? (
        milestone && (
          <NextStepCard
            step={Math.max(after.current, 0) + 1}
            total={after.milestones.length}
            title={milestone.title}
            icon={GraduationCap}
            onPress={() => router.navigate('/journey')}
          />
        )
      ) : user.journeyStep === 2 ? (
        <NextStepCard step={2} title={copy.nextStepTitle} icon={copy.nextStepIcon} onPress={() => router.navigate('/choose')} />
      ) : (
        <NextStepCard step={next.n} title={next.title} icon={next.icon} onPress={() => openStep(user, next.n)} />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  hero: { backgroundColor: palette.navy, borderRadius: radius.hero, padding: 20, gap: 16, overflow: 'hidden' },
  mascot: { position: 'absolute', right: 0, top: 10, height: 118, width: 110 },
});

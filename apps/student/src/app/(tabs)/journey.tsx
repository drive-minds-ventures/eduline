import { CircleHelp } from 'lucide-react-native';
import { Image, StyleSheet, View } from 'react-native';

import { useApplicationStatusOnFocus } from '@/features/application/status';
import { AfterContractJourney, milestoneProgress, useApplications } from '@/features/applications/applications';
import { getHomeCopy } from '@/features/group';
import { openSoon } from '@/features/home/navigation';
import { journeyEncouragement, timelineSteps } from '@/features/journey';
import { useUniversityDataVersion } from '@/data/universityData';
import { useSession } from '@/state/session';
import { useStep3Progress } from '@/state/step3';
import { mascots, palette, radius } from '@/theme';
import { IconButton, JourneyTimeline, ProgressRing, Screen, Text } from '@/ui';

/**
 * M24 — Үйл явц. Five steps per group; the current one is highlighted with a "continue" action. After the contract
 * (once Bitrix24 has the student's smart-process items) the milestones after it take their place.
 */
export default function JourneyScreen() {
  const user = useSession((s) => s.user);
  useUniversityDataVersion(); // step 2's summary names the chosen programme
  const formDone = useStep3Progress(user);
  const { refresh, refreshing } = useApplicationStatusOnFocus(user);
  const after = useApplications(user);
  if (!user) return null;

  const phase2 = after.tracks.length > 0;
  const ring = phase2 ? milestoneProgress(after.tracks) : { done: Math.min(user.journeyStep - 1, 5), total: 5 };
  const cheer = phase2
    ? { title: 'Гэрээ байгуулсан!', body: 'Одоо сургууль, виз, Солонгос руу явах хүртэл хамтдаа.' }
    : journeyEncouragement(user);
  const onRefresh = () => {
    refresh?.();
    after.reload();
  };

  return (
    <Screen inTabs gap={16} onRefresh={refresh ? onRefresh : undefined} refreshing={refreshing || after.refreshing}>
      <View style={styles.header}>
        <View style={{ flex: 1 }}>
          <Text variant="h1">Үйл явц</Text>
          <Text variant="captionStrong" color="success">
            {getHomeCopy(user).heroTag}
          </Text>
        </View>
        <IconButton icon={CircleHelp} accessibilityLabel="Тусламж" onPress={() => openSoon('Түгээмэл асуулт')} />
      </View>

      <View style={styles.hero}>
        <ProgressRing value={ring.done} total={ring.total} caption={phase2 ? 'шат' : undefined} />
        <View style={{ flex: 1, gap: 4, maxWidth: 150, zIndex: 1 }}>
          <Text variant="h3" color={palette.white}>
            {cheer.title}
          </Text>
          <Text variant="caption" color="onPrimaryMuted">
            {cheer.body}
          </Text>
        </View>
        <Image source={mascots[user.group]} style={styles.mascot} resizeMode="contain" />
      </View>

      {phase2 ? <AfterContractJourney tracks={after.tracks} /> : <JourneyTimeline steps={timelineSteps(user, formDone)} />}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'flex-start', gap: 12 },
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
});

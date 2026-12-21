import { Redirect, Stack } from 'expo-router';

import { useSession } from '@/state/session';
import { colors } from '@/theme';

/** Student-only guard for /training/* screens (redirects guardians and signed-out users). */
export default function TrainingLayout() {
  const user = useSession((s) => s.user);
  const guardian = useSession((s) => s.guardian);
  if (guardian) return <Redirect href="/guardian" />;
  if (!user) return <Redirect href="/welcome" />;
  const programs = user.programs ?? [user.group];
  if (!programs.includes('academy')) return <Redirect href="/" />;
  return <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }} />;
}

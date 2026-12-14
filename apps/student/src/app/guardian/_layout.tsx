import { Redirect, Stack } from 'expo-router';

import { useSession } from '@/state/session';
import { colors } from '@/theme';

/**
 * Parents and guardians (Module 2): their tabs, and the child's contract pushed on top. Everyone else is
 * sent away.
 */
export default function GuardianLayout() {
  const guardian = useSession((s) => s.guardian);
  const user = useSession((s) => s.user);
  if (user) return <Redirect href="/" />;
  if (!guardian) return <Redirect href="/welcome" />;
  return <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }} />;
}

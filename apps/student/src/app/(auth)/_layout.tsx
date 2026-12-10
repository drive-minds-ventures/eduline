import { Redirect, Stack } from 'expo-router';

import { useSession } from '@/state/session';
import { colors } from '@/theme';

/** Keep Welcome underneath any auth screen opened directly (reload / deep link), so back has a target. */
export const unstable_settings = { anchor: 'welcome' };

export default function AuthLayout() {
  const user = useSession((s) => s.user);
  const guardian = useSession((s) => s.guardian);
  if (guardian) return <Redirect href="/guardian" />;
  if (user) return <Redirect href="/" />;
  return <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }} />;
}

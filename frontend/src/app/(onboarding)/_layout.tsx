import { Redirect, Stack } from 'expo-router';

import { useSession } from '@/state/session';
import { colors } from '@/theme';

export default function OnboardingLayout() {
  const user = useSession((s) => s.user);
  const draft = useSession((s) => s.draft);
  if (user) return <Redirect href="/" />;
  if (!draft) return <Redirect href="/welcome" />;
  return <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }} />;
}

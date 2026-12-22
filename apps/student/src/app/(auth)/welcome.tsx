import { Redirect } from 'expo-router';

import { useSkipWelcome } from '@/features/welcomePreference';
import { SignupIntro } from '@/features/SignupIntro';

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

export default function WelcomeScreen() {
  const skip = useSkipWelcome();
  if (skip === undefined) return null;
  if (skip) return <Redirect href="/login" />;
  return <SignupIntro />;
}

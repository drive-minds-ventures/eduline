import { Redirect } from 'expo-router';

// Temporary entry until Phase 1 adds the auth/onboarding gate and tabs.
export default function Index() {
  return <Redirect href="/dev/design-system" />;
}

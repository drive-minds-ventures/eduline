import { useFonts } from 'expo-font';
import { Stack, useSegments } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { useSession } from '@/state/session';
import { observeDiagnosticsConsent, setDiagnosticsArea } from '@/features/diagnostics/reporting';
import { colors, fontAssets } from '@/theme';

SplashScreen.preventAutoHideAsync();

/**
 * Route groups guard themselves:
 *  (auth)        — signed out only (welcome, sign-up, verify, login, reset, consent)
 *  (onboarding)  — mid sign-up, before a group is chosen (choose-group)
 *  (tabs)        — signed in as a student
 *  guardian/     — signed in as a parent or guardian (read-only)
 */
export default function RootLayout() {
  const [loaded, error] = useFonts(fontAssets);
  const segments = useSegments();
  const sessionReady = useSession((s) => s.ready);
  const fontsDone = loaded || !!error;

  // Restore the saved session before any route guard runs.
  useEffect(() => {
    useSession.getState().init();
  }, []);
  useEffect(observeDiagnosticsConsent, []);
  useEffect(() => setDiagnosticsArea(segments), [segments]);

  useEffect(() => {
    if (fontsDone && sessionReady) SplashScreen.hideAsync();
  }, [fontsDone, sessionReady]);

  if (!fontsDone || !sessionReady) return null;

  return (
    <SafeAreaProvider>
      <StatusBar style="dark" />
      <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }}>
        <Stack.Screen name="(tabs)" />
        <Stack.Screen name="(auth)" />
        <Stack.Screen name="(onboarding)" />
        <Stack.Screen name="filters" options={{ presentation: 'modal' }} />
      </Stack>
    </SafeAreaProvider>
  );
}

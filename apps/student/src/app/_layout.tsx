import { useFonts } from 'expo-font';
import { Stack, useSegments } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { OfflineScreen } from '@/features/OfflineScreen';
import { UpdateRequiredScreen } from '@/features/appUpdate/UpdateRequiredScreen';
import { useAppUpdate, watchAppUpdate } from '@/features/appUpdate/store';
import { useSession } from '@/state/session';
import { observeDiagnosticsConsent, setDiagnosticsArea } from '@/features/diagnostics/reporting';
import { colors, fontAssets } from '@/theme';

SplashScreen.preventAutoHideAsync();

/**
 * Route groups guard themselves:
 *  (auth)        — signed out only (welcome, sign-up, login, reset, consent)
 *  (onboarding)  — mid sign-up, before a group is chosen (choose-group)
 *  (tabs)        — signed in as a student
 *  guardian/     — signed in as a parent or guardian (read-only)
 */
export default function RootLayout() {
  const [loaded, error] = useFonts(fontAssets);
  const segments = useSegments();
  const sessionReady = useSession((s) => s.ready);
  const offline = useSession((s) => s.offline);
  const fontsDone = loaded || !!error;

  // Restore the saved session before any route guard runs.
  useEffect(() => {
    useSession.getState().init();
  }, []);
  useEffect(observeDiagnosticsConsent, []);
  // Is this build still served by the API? (features/appUpdate)
  useEffect(watchAppUpdate, []);
  const updateRequired = useAppUpdate((s) => s.required !== null);
  useEffect(() => setDiagnosticsArea(segments), [segments]);

  useEffect(() => {
    if (fontsDone && sessionReady) SplashScreen.hideAsync();
  }, [fontsDone, sessionReady]);

  if (!fontsDone || !sessionReady) return null;

  // The API no longer serves this build: nothing else in the app can work until it is updated.
  if (updateRequired) {
    return (
      <SafeAreaProvider>
        <StatusBar style="dark" />
        <UpdateRequiredScreen />
      </SafeAreaProvider>
    );
  }

  // Signed in, but the account couldn't be loaded: not the welcome screen, which looks like being signed out.
  if (offline) {
    return (
      <SafeAreaProvider>
        <StatusBar style="dark" />
        <OfflineScreen />
      </SafeAreaProvider>
    );
  }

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

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

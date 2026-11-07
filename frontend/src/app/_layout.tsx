import { useFonts } from 'expo-font';
import { Stack } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { StatusBar } from 'expo-status-bar';
import { useEffect } from 'react';
import { SafeAreaProvider } from 'react-native-safe-area-context';

import { colors, fontAssets } from '@/theme';

SplashScreen.preventAutoHideAsync();

/**
 * Route groups guard themselves:
 *  (auth)        — signed out only (welcome, sign-up, verify, login, reset, consent)
 *  (onboarding)  — mid sign-up, before a group is chosen (choose-group)
 *  (tabs)        — signed in
 */
export default function RootLayout() {
  const [loaded, error] = useFonts(fontAssets);

  useEffect(() => {
    if (loaded || error) SplashScreen.hideAsync();
  }, [loaded, error]);

  if (!loaded && !error) return null;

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

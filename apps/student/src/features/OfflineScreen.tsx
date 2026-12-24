import { useEffect, useState } from 'react';
import { AppState, View } from 'react-native';

import { useSession } from '@/state/session';
import { Button, Logo, Screen, Text } from '@/ui';

/** How often the app tries again by itself while this screen is open. */
const RETRY_MS = 10_000;

/**
 * Shown on launch when the student is signed in but the server can't be reached. Tries again by itself, and when the
 * app comes back to the front, so nobody has to restart the app or sign in again.
 */
export function OfflineScreen() {
  const restore = useSession((s) => s.restore);
  const signOut = useSession((s) => s.signOut);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const timer = setInterval(() => void restore(), RETRY_MS);
    const sub = AppState.addEventListener('change', (s) => {
      if (s === 'active') void restore();
    });
    return () => {
      clearInterval(timer);
      sub.remove();
    };
  }, [restore]);

  const retry = async () => {
    setBusy(true);
    await restore();
    setBusy(false);
  };

  return (
    <Screen scroll={false} padding="form">
      <View style={{ flex: 1, justifyContent: 'center', alignItems: 'center', gap: 16 }}>
        <Logo size="lg" />
        <Text variant="h1" align="center">
          Холбогдож чадсангүй
        </Text>
        <Text variant="bodyLg" color="textMuted" align="center" style={{ maxWidth: 300 }}>
          Интернэт холболтоо шалгаарай. Та нэвтэрсэн хэвээр байгаа, холбогдмогц үргэлжилнэ.
        </Text>
      </View>
      <View style={{ gap: 12, paddingBottom: 16 }}>
        <Button label="Дахин оролдох" loading={busy} onPress={() => void retry()} />
        <Button label="Гарах" variant="ghost" disabled={busy} onPress={signOut} />
      </View>
    </Screen>
  );
}

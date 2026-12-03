import { router } from 'expo-router';
import { MessageSquareText } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { View } from 'react-native';

import { formatPhone } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, IconTile, OtpInput, Screen, ScreenHeader, Text } from '@/ui';

const RESEND_SECONDS = 42;

/** M03 — Утас баталгаажуулах. Demo: any 6 digits are accepted. */
export default function VerifyScreen() {
  const draft = useSession((s) => s.draft);
  const [code, setCode] = useState('');
  const [left, setLeft] = useState(RESEND_SECONDS);

  useEffect(() => {
    if (left <= 0) return;
    const t = setTimeout(() => setLeft((s) => s - 1), 1000);
    return () => clearTimeout(t);
  }, [left]);

  const phone = draft ? `${draft.country === 'kr' ? '+82' : '+976'} ${formatPhone(draft.phone)}` : '';
  const timer = `0:${String(left).padStart(2, '0')}`;

  return (
    <Screen
      keyboard
      padding="form"
      gap={24}
      header={<ScreenHeader onBack={() => goBack('/sign-up')} padding={24} />}
      footer={<Button label="Баталгаажуулах" disabled={code.length < 6} onPress={() => router.push('/consent')} />}>
      <IconTile icon={MessageSquareText} size={72} radius={20} bg={palette.greenSoft} fg={palette.greenText} iconSize={32} />
      <View style={{ gap: 8 }}>
        <Text variant="display">Кодоо оруулна уу</Text>
        <Text variant="bodyLg" color="textMuted">
          <Text variant="bodyLgStrong">{phone}</Text> дугаарт 6 оронтой код илгээлээ.
        </Text>
      </View>
      <OtpInput value={code} onChange={setCode} />
      {left > 0 ? (
        <Text variant="body" color="textMuted">
          Код ирээгүй юу? <Text variant="bodyStrong">{timer}</Text>-ийн дараа <Text variant="bodyBold" color="textMuted">дахин илгээх</Text>
        </Text>
      ) : (
        <Text variant="body" color="textMuted">
          Код ирээгүй юу?{' '}
          <Text variant="bodyBold" color="link" onPress={() => setLeft(RESEND_SECONDS)}>
            Дахин илгээх
          </Text>
        </Text>
      )}
    </Screen>
  );
}

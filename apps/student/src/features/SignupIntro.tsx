import { router } from 'expo-router';
import { ArrowRight } from 'lucide-react-native';

import { SignupSheet } from '@/features/SignupSheet';
import { radius } from '@/theme';
import { Button, Text } from '@/ui';

export function SignupIntro() {
  return (
    <SignupSheet step={0} title="Солонгост суралцах замаа эхлүүлье"
      actions={<>
        <Button variant="primary" label="Эхлэх" iconRight={ArrowRight} style={{ borderRadius: radius.card }}
          onPress={() => router.push('/sign-up')} />
        <Button variant="ghost" label="Нэвтрэх" size="sm" onPress={() => router.push('/login')} />
      </>}>
      <Text variant="bodyLg" color="textMuted">Имэйлээ баталгаажуулаад бүртгэлээ үүсгээрэй.</Text>
    </SignupSheet>
  );
}

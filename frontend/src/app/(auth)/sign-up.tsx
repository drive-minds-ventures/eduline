import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';

import type { PhoneCountry } from '@/data/types';
import { isValidPassword, passwordScore } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { Button, PasswordStrength, Screen, ScreenHeader, SegmentedControl, Text, TextField } from '@/ui';

const phoneLength: Record<PhoneCountry, number> = { mn: 8, kr: 10 };

/** M02 — Бүртгүүлэх */
export default function SignUpScreen() {
  const startSignUp = useSession((s) => s.startSignUp);
  const [country, setCountry] = useState<PhoneCountry>('mn');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitted, setSubmitted] = useState(false);

  const digits = phone.replace(/\D/g, '');
  const phoneError = digits.length < phoneLength[country] ? 'Утасны дугаараа бүтэн оруулна уу' : undefined;
  const passwordError = !isValidPassword(password) ? '8-аас дээш тэмдэгт, нэг тоо агуулсан байх' : undefined;

  const submit = () => {
    setSubmitted(true);
    if (phoneError || passwordError) return;
    startSignUp({ country, phone: digits, email: email || undefined });
    router.push('/verify');
  };

  return (
    <Screen
      keyboard
      padding="form"
      gap={22}
      header={<ScreenHeader onBack={() => goBack('/welcome')} padding={24} />}
      footer={
        <>
          <Button label="Код авах" onPress={submit} />
          <Text variant="body" color="textMuted" align="center">
            Бүртгэлтэй юу?{' '}
            <Text variant="bodyBold" color="link" onPress={() => router.replace('/login')}>
              Нэвтрэх
            </Text>
          </Text>
        </>
      }>
      <View style={{ gap: 8 }}>
        <Text variant="display">Бүртгэл үүсгэх</Text>
        <Text variant="bodyLg" color="textMuted">
          Утасны дугаараар бүртгүүлнэ. Баталгаажуулах код SMS-ээр очно.
        </Text>
      </View>

      <View style={{ gap: 8 }}>
        <Text variant="label">Та одоо хаана байна?</Text>
        <SegmentedControl
          height={40}
          value={country}
          onChange={setCountry}
          options={[
            { value: 'mn', label: 'Монголд · +976' },
            { value: 'kr', label: 'Солонгост · +82' },
          ]}
        />
      </View>

      <TextField
        label="Утасны дугаар"
        prefix={country === 'mn' ? '+976' : '+82'}
        placeholder={country === 'mn' ? '9911 2233' : '10 1234 5678'}
        keyboardType="phone-pad"
        textContentType="telephoneNumber"
        value={phone}
        onChangeText={setPhone}
        error={submitted ? phoneError : undefined}
      />
      <TextField
        label="Имэйл"
        optional
        placeholder="ner@gmail.com"
        keyboardType="email-address"
        autoCapitalize="none"
        value={email}
        onChangeText={setEmail}
      />
      <View style={{ gap: 8 }}>
        <TextField
          label="Нууц үг"
          password
          placeholder="8-аас дээш тэмдэгт"
          textContentType="newPassword"
          value={password}
          onChangeText={setPassword}
          error={submitted ? passwordError : undefined}
        />
        <PasswordStrength score={passwordScore(password)} />
      </View>
    </Screen>
  );
}

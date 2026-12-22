import { router } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';

import type { PhoneCountry } from '@/data/types';
import { birthDateISO } from '@/features/account';
import { isValidPassword, passwordScore } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { Button, PasswordStrength, Screen, ScreenHeader, SegmentedControl, Text, TextField } from '@/ui';

const phoneLength: Record<PhoneCountry, number> = { mn: 8, kr: 10 };
const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/**
 * M02 — Бүртгүүлэх. Email + password create the Eduline account (on choose-group).
 * The phone is optional for now and not verified (no SMS provider yet); it is used to match the Bitrix24 contact.
 * Last name and name are not on the artboard; they are added because Bitrix24 contacts need them.
 */
export default function SignUpScreen() {
  const startSignUp = useSession((s) => s.startSignUp);
  const [lastName, setLastName] = useState('');
  const [firstName, setFirstName] = useState('');
  const [birth, setBirth] = useState('');
  const [country, setCountry] = useState<PhoneCountry>('mn');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [submitted, setSubmitted] = useState(false);

  const digits = phone.replace(/\D/g, '');
  const lastNameError = !lastName.trim() ? 'Овгоо оруулна уу' : undefined;
  const nameError = !firstName.trim() ? 'Нэрээ оруулна уу' : undefined;
  const birthDate = birthDateISO(birth);
  const birthError = !birthDate ? 'Төрсөн огноогоо ОООО.СС.ӨӨ хэлбэрээр оруулна уу' : undefined;
  const emailError = !emailPattern.test(email.trim()) ? 'Имэйл хаягаа зөв оруулна уу' : undefined;
  const phoneError = digits && digits.length < phoneLength[country] ? 'Утасны дугаараа бүтэн оруулна уу' : undefined;
  const passwordError = !isValidPassword(password) ? '8-аас дээш тэмдэгт, нэг тоо агуулсан байх' : undefined;

  const submit = () => {
    setSubmitted(true);
    if (lastNameError || nameError || birthError || emailError || phoneError || passwordError || !birthDate) return;
    startSignUp({ lastName: lastName.trim(), firstName: firstName.trim(), birthDate, email: email.trim(), password, country, phone: digits });
    router.push('/consent');
  };

  return (
    <Screen
      keyboard
      padding="form"
      gap={22}
      header={<ScreenHeader onBack={() => goBack('/welcome')} padding={24} />}
      footer={
        <>
          <Button label="Үргэлжлүүлэх" onPress={submit} />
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
          Имэйлээр бүртгүүлнэ. Утасны дугаараар таны мэдээллийг Eduline-ий зөвлөхтэй холбоно.
        </Text>
      </View>

      <TextField
        label="Овог"
        placeholder="Батболд"
        textContentType="familyName"
        autoComplete="family-name"
        value={lastName}
        onChangeText={setLastName}
        error={submitted ? lastNameError : undefined}
      />
      <TextField
        label="Нэр"
        placeholder="Анужин"
        textContentType="givenName"
        autoComplete="given-name"
        value={firstName}
        onChangeText={setFirstName}
        error={submitted ? nameError : undefined}
      />
      <TextField
        label="Төрсөн огноо"
        placeholder="2007.05.14"
        keyboardType="numbers-and-punctuation"
        autoComplete="birthdate-full"
        value={birth}
        onChangeText={setBirth}
        hint="18 нас хүрээгүй бол гэрээг тань эцэг, эх эсвэл асран хамгаалагч хамт баталгаажуулна."
        error={submitted ? birthError : undefined}
      />
      <TextField
        label="Имэйл"
        placeholder="ner@gmail.com"
        keyboardType="email-address"
        textContentType="emailAddress"
        autoComplete="email"
        autoCapitalize="none"
        value={email}
        onChangeText={setEmail}
        error={submitted ? emailError : undefined}
      />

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
        optional
        prefix={country === 'mn' ? '+976' : '+82'}
        placeholder={country === 'mn' ? '9911 2233' : '10 1234 5678'}
        keyboardType="phone-pad"
        textContentType="telephoneNumber"
        value={phone}
        onChangeText={setPhone}
        error={submitted ? phoneError : undefined}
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

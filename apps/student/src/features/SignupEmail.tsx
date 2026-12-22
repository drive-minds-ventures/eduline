import { router, useFocusEffect } from 'expo-router';
import { ArrowRight } from 'lucide-react-native';
import { useCallback, useState } from 'react';
import { BackHandler, Keyboard, Platform } from 'react-native';

import { confirmSignupEmail } from '@/features/account';
import { goBack } from '@/features/navigation';
import { useSignupCode } from '@/features/SignupCode';
import { SignupSheet } from '@/features/SignupSheet';
import { palette, radius } from '@/theme';
import { Button, OtpInput, Text, TextField } from '@/ui';

export function SignupEmail({ initialEmail, verified }: { initialEmail: string; verified: (email: string, token: string) => void }) {
  const [email, setEmail] = useState(initialEmail);
  const otp = useSignupCode(email);
  const [editing, setEditing] = useState(false);
  const [existingCode, setExistingCode] = useState(false);
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState('');
  const showingCode = (otp.sent || existingCode) && !editing;
  const busy = checking || otp.sending;
  const valid = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim());
  const back = useCallback(() => {
    if (busy) return;
    if (!showingCode) return goBack('/welcome');
    setError('');
    setExistingCode(false);
    setEditing(true);
    otp.change('');
  }, [busy, otp, showingCode]);
  useFocusEffect(useCallback(() => {
    if (Platform.OS !== 'android' || !showingCode) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => { back(); return true; });
    return () => sub.remove();
  }, [showingCode, back]));

  const submit = async () => {
    if (busy || !valid) return;
    setError('');
    if (!showingCode) {
      setEditing(false);
      if (otp.sent) return;
      return otp.send();
    }
    if (otp.code.length !== 6) return;
    setChecking(true);
    const result = await confirmSignupEmail(otp.address, otp.code);
    setChecking(false);
    if ('error' in result) return setError(result.error);
    Keyboard.dismiss();
    verified(otp.address, result.signupToken);
  };

  return (
    <SignupSheet key={showingCode ? 'code' : 'email'} step={showingCode ? 2 : 1} back={back}
      title={showingCode ? 'Имэйлээ баталгаажуулах' : 'Имэйлээ оруулна уу'}
      actions={<>
        <Button variant="primary" label={showingCode ? 'Баталгаажуулах' : 'Үргэлжлүүлэх'} iconRight={ArrowRight}
          disabled={!valid || (showingCode && otp.code.length !== 6)} loading={busy} onPress={submit} style={{ borderRadius: radius.card }} />
        {!showingCode && <Button label="Бүртгэлтэй юу? Нэвтрэх" size="sm" variant="ghost" disabled={busy} onPress={() => router.replace('/login')} />}
      </>}>
      {showingCode ? <>
        <Text color="textMuted"><Text variant="bodyBold">{otp.address}</Text> хаягт хамгийн сүүлд илгээсэн 6 оронтой кодыг оруулна уу. Код 10 минут хүчинтэй.</Text>
        <OtpInput animated value={otp.code} onChange={value => { if (!busy) { otp.change(value); setError(''); } }} />
        <Button variant="ghost" size="sm" disabled={busy || otp.seconds > 0}
          label={otp.seconds ? 'Дахин илгээх · ' + Math.floor(otp.seconds / 60) + ':' + String(otp.seconds % 60).padStart(2, '0') : 'Код дахин илгээх'}
          onPress={() => { setError(''); void otp.send(); }} />
      </> : <>
        <Text color="textMuted">Баталгаажуулах кодыг таны имэйл рүү илгээнэ.</Text>
        <TextField underline autoFocus editable={!busy} accessibilityLabel="Имэйл" placeholder="ner@gmail.com"
          keyboardType="email-address" autoCapitalize="none" autoCorrect={false} autoComplete="email" textContentType="emailAddress"
          value={email} onChangeText={value => { setEmail(value); if (otp.sent && value.trim().toLowerCase() !== otp.address) otp.reset(); else otp.change(''); }} onSubmitEditing={submit} />
        {valid && <Button variant="ghost" size="sm" label="Авсан кодоо оруулах" disabled={busy}
          onPress={() => { setError(''); otp.change(''); setExistingCode(true); setEditing(false); }} />}
      </>}
      {!!(error || otp.error) && <Text color={palette.redDeep} accessibilityRole="alert">{error || otp.error}</Text>}
    </SignupSheet>
  );
}

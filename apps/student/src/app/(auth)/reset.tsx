import { router } from 'expo-router';
import { Check, Circle } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { requestPasswordReset } from '@/features/account';
import { passwordRules } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Icon, OtpInput, Screen, ScreenHeader, Text, TextField } from '@/ui';

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

type Step = 1 | 2 | 3;

/** M05 — Нууц үг сэргээх: email → code → submit code and new password together. */
export default function ResetScreen() {
  const [step, setStep] = useState<Step>(1);
  const signIn = useSession((s) => s.signIn);
  const [email, setEmail] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const [seconds, setSeconds] = useState(0);
  const [sentTo, setSentTo] = useState('');
  const [code, setCode] = useState('');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');

  const address = email.trim().toLowerCase();
  const cooldown = sentTo === address && seconds > 0;
  useEffect(() => {
    if (!seconds) return;
    const timer = setTimeout(() => setSeconds((s) => s - 1), 1000);
    return () => clearTimeout(timer);
  }, [seconds]);

  const send = async () => {
    if (busy) return;
    setError(undefined);
    if (!cooldown) {
      setBusy(true);
      const message = await requestPasswordReset(address);
      setBusy(false);
      if (message) return setError(message);
      setSentTo(address);
      setSeconds(60);
    }
    setCode('');
    setStep(2);
  };

  const reset = async () => {
    if (busy || code.length !== 6) return;
    setBusy(true);
    setError(undefined);
    const message = await signIn(address, pw, code);
    setBusy(false);
    if (message) setError(message);
    else if (useSession.getState().unfinished) router.replace('/sign-up');
  };

  const rules = [
    { ok: passwordRules.length(pw), label: '8-аас дээш тэмдэгт' },
    { ok: passwordRules.digit(pw), label: 'Нэг тоо агуулсан' },
    { ok: !!pw && pw === pw2, label: 'Хоёр нууц үг таарч байна' },
  ];

  const back = () => {
    if (busy) return;
    setError(undefined);
    if (step === 1) goBack('/login');
    else setStep(step === 3 ? 2 : 1);
  };

  const footer = {
    1: <Button label={cooldown ? 'Код оруулах' : 'Код авах'} loading={busy} disabled={!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(address)} onPress={send} />,
    2: <Button label="Үргэлжлүүлэх" disabled={busy || code.length !== 6} onPress={() => { setError(undefined); setStep(3); }} />,
    3: <Button label="Хадгалаад нэвтрэх" loading={busy} disabled={!rules.every((r) => r.ok)} onPress={reset} />,
  }[step];

  return (
    <Screen
      keyboard
      padding="form"
      gap={22}
      header={<ScreenHeader onBack={back} padding={24} right={<Steps step={step} />} />}
      footer={footer}>
      {step === 1 && (
        <>
          <Title title="Нууц үг сэргээх" body="Бүртгэлтэй имэйл хаягаа оруулна уу." />
          <TextField label="Имэйл" placeholder="ner@gmail.com" keyboardType="email-address" autoCapitalize="none"
            autoCorrect={false} editable={!busy} value={email}
            onChangeText={(value) => { setEmail(value); setError(undefined); setPw(''); setPw2(''); }} />
        </>
      )}
      {step === 2 && (
        <>
          <Title title="Кодоо оруулна уу" body={`${address} хаяг руу 6 оронтой код илгээлээ. Код 15 минут хүчинтэй.`} />
          <OtpInput value={code} onChange={setCode} />
          <Button variant="outline" label={cooldown ? `Дахин илгээх (${seconds} сек)` : 'Код дахин илгээх'}
            disabled={cooldown} loading={busy} onPress={send} />
        </>
      )}
      {step === 3 && (
        <>
          <Title title="Шинэ нууц үг" body="Хадгалах үед кодыг шалгаж, нууц үгийг шинэчилнэ." />
          <TextField label="Шинэ нууц үг" password placeholder="8-аас дээш тэмдэгт" value={pw} onChangeText={setPw} textContentType="newPassword" />
          <TextField label="Нууц үг давтах" password placeholder="Дахин оруулна уу" value={pw2} onChangeText={setPw2} />
          <View style={{ gap: 6 }}>
            {rules.map((r) => (
              <View key={r.label} style={styles.rule}>
                <Icon icon={r.ok ? Check : Circle} size={16} color={r.ok ? 'success' : 'textMuted'} strokeWidth={r.ok ? 3 : 2} />
                <Text variant="caption" color={r.ok ? 'success' : 'textMuted'}>
                  {r.label}
                </Text>
              </View>
            ))}
          </View>
        </>
      )}
      {error && (
        <View style={{ gap: 8 }}>
          <Text variant="body" color={palette.redDeep} accessibilityLiveRegion="polite">{error}</Text>
          {step === 3 && <Button variant="outline" label="Код дахин оруулах" onPress={back} />}
        </View>
      )}
    </Screen>
  );
}

function Title({ title, body }: { title: string; body: string }) {
  return (
    <View style={{ gap: 8 }}>
      <Text variant="display">{title}</Text>
      <Text variant="bodyLg" color="textMuted">
        {body}
      </Text>
    </View>
  );
}

function Steps({ step }: { step: Step }) {
  return (
    <View style={styles.steps} accessibilityLabel={`${step}/3`}>
      {[1, 2, 3].map((i) => (
        <View key={i} style={[styles.seg, { backgroundColor: i < step ? palette.forest : i === step ? palette.navy : palette.line }]} />
      ))}
      <Text variant="caption" color="textMuted" style={{ marginLeft: 6 }}>
        {step}/3
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  rule: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  steps: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  seg: { width: 28, height: 5, borderRadius: 3 },
});

import { Check, Circle } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { requestPasswordReset, resetPassword } from '@/features/account';
import { passwordRules } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Icon, InfoBanner, OtpInput, Screen, ScreenHeader, Text, TextField } from '@/ui';

type Step = 1 | 2 | 3;

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** M05 — Нууц үг сэргээх: e-mail → 6-digit code from the e-mail → new password, then signed in. */
export default function ResetScreen() {
  const signIn = useSession((s) => s.signIn);
  const [step, setStep] = useState<Step>(1);
  const [email, setEmail] = useState('');
  const [code, setCode] = useState('');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const rules = [
    { ok: passwordRules.length(pw), label: '8-аас дээш тэмдэгт' },
    { ok: passwordRules.digit(pw), label: 'Нэг тоо агуулсан' },
    { ok: !!pw && pw === pw2, label: 'Хоёр нууц үг таарч байна' },
  ];

  const back = () => {
    setError(null);
    if (step === 1) goBack('/login');
    else setStep((s) => (s - 1) as Step);
  };

  const sendCode = async () => {
    setBusy(true);
    setError(null);
    const message = await requestPasswordReset(email);
    setBusy(false);
    if (message) setError(message);
    else setStep(2);
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    const failed = await resetPassword(email, code, pw);
    if (failed) {
      setBusy(false);
      setError(failed.error);
      if (failed.code === 'invalid_code') setStep(2);
      return;
    }
    // The (auth) layout leaves for the app once the session has a user.
    const message = await signIn(email.trim(), pw);
    setBusy(false);
    if (message) setError(message);
  };

  const footer = {
    1: <Button label="Код авах" loading={busy} disabled={!emailPattern.test(email.trim())} onPress={() => void sendCode()} />,
    2: <Button label="Үргэлжлүүлэх" disabled={code.length < 6} onPress={() => {
          setError(null);
          setStep(3);
        }} />,
    3: <Button label="Хадгалаад нэвтрэх" loading={busy} disabled={!rules.every((r) => r.ok)} onPress={() => void save()} />,
  }[step];

  return (
    <Screen
      keyboard
      padding="form"
      gap={22}
      header={<ScreenHeader onBack={back} padding={24} right={<Steps step={step} />} />}
      footer={footer}>
      {error && <InfoBanner title="Анхаар" body={error} tint={palette.redSoft} fg={palette.redDeep} />}
      {step === 1 && (
        <>
          <Title title="Нууц үг сэргээх" body="Бүртгэлтэй имэйл хаягаа оруулна уу. Баталгаажуулах код имэйлээр очно." />
          <TextField
            label="Имэйл"
            placeholder="name@example.com"
            keyboardType="email-address"
            autoCapitalize="none"
            autoComplete="email"
            textContentType="emailAddress"
            value={email}
            onChangeText={setEmail}
          />
        </>
      )}
      {step === 2 && (
        <>
          <Title
            title="Кодоо оруулна уу"
            body={`${email.trim()} хаягт бүртгэл байвал 6 оронтой код илгээлээ. Ирээгүй бол спам хавтсаа шалгана уу.`}
          />
          <OtpInput value={code} onChange={setCode} />
          <Text variant="bodyStrong" color="link" accessibilityRole="button" onPress={busy ? undefined : () => void sendCode()}>
            Код дахин илгээх
          </Text>
        </>
      )}
      {step === 3 && (
        <>
          <Title title="Шинэ нууц үг" body="Шинэ нууц үгээ үүсгэнэ үү. Бусад төхөөрөмжөөс гарах болно." />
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

import { router } from 'expo-router';
import { Check, Circle, ShieldCheck } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { formatPhone, passwordRules } from '@/features/auth';
import { goBack } from '@/features/navigation';
import { palette, radius } from '@/theme';
import { Button, Icon, OtpInput, Screen, ScreenHeader, Text, TextField } from '@/ui';

type Step = 1 | 2 | 3;

/** M05 — Нууц үг сэргээх: phone → code → new password (the artboard shows step 3/3). */
export default function ResetScreen() {
  const [step, setStep] = useState<Step>(1);
  const [phone, setPhone] = useState('');
  const [code, setCode] = useState('');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');

  const digits = phone.replace(/\D/g, '');
  const rules = [
    { ok: passwordRules.length(pw), label: '8-аас дээш тэмдэгт' },
    { ok: passwordRules.digit(pw), label: 'Нэг тоо агуулсан' },
    { ok: !!pw && pw === pw2, label: 'Хоёр нууц үг таарч байна' },
  ];

  const back = () => (step === 1 ? goBack('/login') : setStep((s) => (s - 1) as Step));

  const footer = {
    1: <Button label="Код авах" disabled={digits.length < 8} onPress={() => setStep(2)} />,
    2: <Button label="Баталгаажуулах" disabled={code.length < 6} onPress={() => setStep(3)} />,
    3: <Button label="Хадгалаад нэвтрэх" disabled={!rules.every((r) => r.ok)} onPress={() => router.replace('/login')} />,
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
          <Title title="Нууц үг сэргээх" body="Бүртгэлтэй утасны дугаараа оруулна уу. Баталгаажуулах код SMS-ээр очно." />
          <TextField label="Утасны дугаар" prefix="+976" placeholder="9911 2233" keyboardType="phone-pad" value={phone} onChangeText={setPhone} />
        </>
      )}
      {step === 2 && (
        <>
          <Title title="Кодоо оруулна уу" body={`+976 ${formatPhone(digits)} дугаарт 6 оронтой код илгээлээ.`} />
          <OtpInput value={code} onChange={setCode} />
        </>
      )}
      {step === 3 && (
        <>
          <Title title="Шинэ нууц үг" body="Дугаар баталгаажлаа. Одоо шинэ нууц үгээ үүсгэнэ үү." />
          <View style={styles.verified}>
            <Icon icon={ShieldCheck} size={18} color="success" />
            <Text variant="bodyStrong" color="success">
              +976 {formatPhone(digits)} баталгаажсан
            </Text>
          </View>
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
  verified: { flexDirection: 'row', alignItems: 'center', gap: 10, backgroundColor: palette.greenSoft, borderRadius: radius.lg, paddingVertical: 12, paddingHorizontal: 14 },
  rule: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  steps: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  seg: { width: 28, height: 5, borderRadius: 3 },
});

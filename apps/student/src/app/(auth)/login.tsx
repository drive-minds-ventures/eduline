import { router } from 'expo-router';
import { Users } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { DEMO_PASSWORD, demoGuardian, stageEmail, stageProfiles, stageStepLabel, stageSteps } from '@/data/mock/users';
import { saveSkipWelcome, useSkipWelcome } from '@/features/welcomePreference';
import { IS_PRODUCTION } from '@/lib/auth';
import { useSession } from '@/state/session';
import { colors, groupThemes, palette, radius } from '@/theme';
import { Avatar, Button, Checkbox, IconTile, Logo, Mascot, Screen, SegmentedControl, Text, TextField } from '@/ui';

/** M04 — Нэвтрэх (email + password via the Eduline API while there is no SMS), plus a test-profile picker (not in the mockup): a group at any journey step 2–5 (`eduline seed-demo`). */
export default function LoginScreen() {
  const saved = useSkipWelcome();
  const [choice, setChoice] = useState<boolean>();
  const signIn = useSession((s) => s.signIn);
  const signInDemoGuardian = useSession((s) => s.signInDemoGuardian);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [demoBusy, setDemoBusy] = useState<string>();
  const [step, setStep] = useState<number>(stageSteps[0]);

  const pickDemo = async (demoEmail: string) => {
    if (demoBusy) return;
    setDemoBusy(demoEmail);
    setError(undefined);
    const message = demoEmail === 'guardian' ? await signInDemoGuardian() : await signIn(demoEmail, DEMO_PASSWORD);
    // On success the (auth) layout redirects home.
    setDemoBusy(undefined);
    if (message) setError(message);
  };

  const submit = async () => {
    if (busy || !email || !password) return;
    setBusy(true);
    const message = await signIn(email, password);
    setBusy(false);
    setError(message ?? undefined);
    if (!message && useSession.getState().unfinished) router.replace('/sign-up');
  };

  return (
    <Screen
      keyboard
      padding="form"
      gap={20}
      footer={
        <>
          <Button label="Нэвтрэх" onPress={submit} loading={busy} disabled={!email || !password} />
          <Text variant="body" color="textMuted" align="center">
            Шинэ хэрэглэгч үү?{' '}
            <Text variant="bodyBold" color="link" onPress={() => router.replace('/sign-up')}>
              Бүртгүүлэх
            </Text>
          </Text>
          <Text variant="caption" color="textMuted" align="center">
            Эцэг эх үү?{' '}
            <Text variant="captionStrong" color="link" onPress={() => router.push('/guardian-join')}>
              Урилгын кодоор нэгдэх
            </Text>
          </Text>
        </>
      }>
      <View style={{ paddingTop: 24 }}>
        <Logo size="lg" />
      </View>

      <View style={styles.banner}>
        <View style={{ flex: 1, gap: 6, paddingBottom: 14 }}>
          <Text variant="h2">Эргээд тавтай морил!</Text>
          <Text variant="body" color={groupThemes.language.softText}>
            Аяллаа зогссон газраасаа үргэлжлүүлээрэй.
          </Text>
        </View>
        <Mascot group="language" height={130} />
      </View>

      <TextField
        label="Имэйл"
        placeholder="ner@gmail.com"
        keyboardType="email-address"
        textContentType="emailAddress"
        autoComplete="email"
        autoCapitalize="none"
        value={email}
        onChangeText={(t) => {
          setEmail(t);
          setError(undefined);
        }}
      />
      <View style={{ gap: 6 }}>
        <TextField
          label="Нууц үг"
          password
          placeholder="Нууц үгээ оруулна уу"
          textContentType="password"
          value={password}
          onChangeText={(t) => {
            setPassword(t);
            setError(undefined);
          }}
          error={error}
          onSubmitEditing={submit}
        />
        <Pressable onPress={() => router.push('/reset')} style={{ alignSelf: 'flex-end', paddingVertical: 6 }} accessibilityRole="link">
          <Text variant="bodyStrong" color="link">
            Нууц үгээ мартсан уу?
          </Text>
        </Pressable>
      </View>

      {saved !== undefined && (
        <Checkbox
          label="Энэ төхөөрөмж дээр танилцуулгыг дахин харуулахгүй"
          checked={choice ?? saved}
          onChange={next => {
            setChoice(next);
            void saveSkipWelcome(next).catch(() => {
              setChoice(!next);
              setError('Тохиргоог хадгалж чадсангүй.');
            });
          }}
        />
      )}

      {!IS_PRODUCTION && (
      <View style={styles.demo}>
        <Text variant="kicker" color="textMuted">
          Тест профайл · алхам
        </Text>
        <SegmentedControl
          accessibilityLabel="Аяллын алхам"
          options={stageSteps.map((n) => ({ value: String(n), label: stageStepLabel(n) }))}
          value={String(step)}
          onChange={(v) => setStep(Number(v))}
        />
        <View style={styles.demoGrid}>
          {stageProfiles.map((p) => {
            const email = stageEmail(p.slug, step);
            return (
              <Pressable
                key={p.slug}
                accessibilityRole="button"
                accessibilityLabel={`${p.label}, ${stageStepLabel(step)}: тест профайлаар нэвтрэх`}
                accessibilityState={{ busy: demoBusy === email, disabled: !!demoBusy }}
                disabled={!!demoBusy}
                onPress={() => pickDemo(email)}
                style={({ pressed }) => [
                  styles.demoCard,
                  { backgroundColor: groupThemes[p.group].soft },
                  (pressed || demoBusy === email) && { opacity: 0.6 },
                ]}>
                <Avatar group={p.group} size={36} bg={palette.white} />
                <Text variant="smallStrong" color="primary" align="center" numberOfLines={2}>
                  {p.label}
                </Text>
                <Text variant="small" color="textMuted" style={{ fontSize: 11 }} numberOfLines={1}>
                  {email.replace('@example.com', '')}
                </Text>
              </Pressable>
            );
          })}
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Эцэг эхийн демо профайлаар нэвтрэх"
          accessibilityState={{ busy: demoBusy === 'guardian', disabled: !!demoBusy }}
          disabled={!!demoBusy}
          onPress={() => pickDemo('guardian')}
          style={({ pressed }) => [styles.guardianCard, (pressed || demoBusy === 'guardian') && { opacity: 0.6 }]}>
          <IconTile icon={Users} size={40} radius={20} bg={palette.white} fg={palette.navy} iconSize={20} />
          <View style={{ flex: 1, gap: 2 }}>
            <Text variant="smallStrong" color="primary">
              {demoGuardian.label}
            </Text>
            <Text variant="small" color="textMuted" style={{ fontSize: 11 }} numberOfLines={1}>
              {demoGuardian.name} · test Тэмүүлэнгийн ээж
            </Text>
          </View>
        </Pressable>
      </View>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  banner: {
    backgroundColor: palette.greenSoft,
    borderRadius: 20,
    paddingTop: 18,
    paddingLeft: 20,
    paddingRight: 18,
    height: 150,
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: 12,
    overflow: 'hidden',
  },
  demo: { gap: 10, paddingTop: 4, borderTopWidth: 1, borderTopColor: colors.border, marginTop: 4 },
  guardianCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    paddingVertical: 10,
    paddingHorizontal: 12,
    borderRadius: radius.card,
    backgroundColor: palette.blueSoft,
  },
  demoGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  demoCard: { flexBasis: '48%', flexGrow: 1, alignItems: 'center', gap: 4, paddingVertical: 12, paddingHorizontal: 6, borderRadius: radius.card },
});

import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { demoAccounts } from '@/data/mock/users';
import { useSession } from '@/state/session';
import { colors, groupThemes, palette, radius } from '@/theme';
import { Avatar, Button, Logo, Mascot, Screen, Text, TextField } from '@/ui';

/** M04 — Нэвтрэх, plus a demo-profile picker (not in the mockup) for quick switching during demos. */
export default function LoginScreen() {
  const signIn = useSession((s) => s.signIn);
  const signInDemo = useSession((s) => s.signInDemo);
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string>();

  const submit = () => setError(signIn(phone, password) ?? undefined);

  return (
    <Screen
      keyboard
      padding="form"
      gap={20}
      footer={
        <>
          <Button label="Нэвтрэх" onPress={submit} disabled={!phone || !password} />
          <Text variant="body" color="textMuted" align="center">
            Шинэ хэрэглэгч үү?{' '}
            <Text variant="bodyBold" color="link" onPress={() => router.replace('/sign-up')}>
              Бүртгүүлэх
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
        label="Утасны дугаар"
        placeholder="+976 9911 2233"
        keyboardType="phone-pad"
        textContentType="telephoneNumber"
        value={phone}
        onChangeText={(t) => {
          setPhone(t);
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

      <View style={styles.demo}>
        <Text variant="kicker" color="textMuted">
          Демо профайл
        </Text>
        <View style={{ flexDirection: 'row', gap: 8 }}>
          {demoAccounts.map((a) => (
            <Pressable
              key={a.user.id}
              accessibilityRole="button"
              accessibilityLabel={`${a.label} демо профайлаар нэвтрэх`}
              onPress={() => signInDemo(a.user.id)}
              style={({ pressed }) => [styles.demoCard, { backgroundColor: groupThemes[a.user.group].soft }, pressed && { opacity: 0.8 }]}>
              <Avatar group={a.user.group} size={40} bg={palette.white} />
              <Text variant="smallStrong" color="primary" align="center" numberOfLines={2}>
                {a.label}
              </Text>
              <Text variant="small" color="textMuted" style={{ fontSize: 11 }} numberOfLines={1}>
                {a.user.firstName}
              </Text>
            </Pressable>
          ))}
        </View>
      </View>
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
  demoCard: { flex: 1, alignItems: 'center', gap: 4, paddingVertical: 12, paddingHorizontal: 6, borderRadius: radius.card },
});

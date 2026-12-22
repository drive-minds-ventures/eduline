import { router, useNavigation } from 'expo-router';
import { ArrowLeft, Users } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { authenticateForGuardian } from '@/features/account';
import { openPrivacyPolicy } from '@/features/privacy';
import { isValidPassword } from '@/features/auth';
import { validateInviteCode } from '@/features/guardian/api';
import { signOut } from '@/lib/auth';
import { useSession } from '@/state/session';
import { palette } from '@/theme';
import { Button, Checkbox, IconButton, InfoBanner, Logo, Screen, SegmentedControl, Text, TextField } from '@/ui';

type JoinMode = 'signup' | 'login';

/** Parent join flow: create (or sign in to) an account and accept a student's XXXX-XXXX invite code. */
export default function GuardianJoinScreen() {
  const navigation = useNavigation();
  const completeGuardianJoin = useSession((s) => s.completeGuardianJoin);
  const [mode, setMode] = useState<JoinMode>('signup');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [privacy, setPrivacy] = useState(false);
  const [authenticated, setAuthenticated] = useState(false);
  const [accepted, setAccepted] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const authRef = useRef(false);
  const acceptedRef = useRef(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    navigation.setOptions({ gestureEnabled: !busy });
  }, [navigation, busy]);

  // If the user leaves before accepting an invite, clear any unlinked tokens so they are not stranded.
  // Check Zustand's guardian state synchronously — (auth)/_layout.tsx unmounts this screen as soon as guardian is set.
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (authRef.current && !acceptedRef.current && !useSession.getState().guardian) {
        void signOut();
      }
    };
  }, []);

  const handleBack = async () => {
    if (busy) return;
    if (authRef.current && !acceptedRef.current && !useSession.getState().guardian) {
      authRef.current = false;
      await signOut();
    }
    router.back();
  };

  const handleResetAccount = async () => {
    if (busy) return;
    setBusy(true);
    authRef.current = false;
    acceptedRef.current = false;
    await signOut();
    setAuthenticated(false);
    setAccepted(false);
    setPassword('');
    setError(null);
    setBusy(false);
  };

  const handleSubmit = async () => {
    if (busy) return;
    if (!acceptedRef.current) {
      const codeErr = validateInviteCode(code);
      if (codeErr) {
        setError(codeErr);
        return;
      }
    }
    if (!authenticated) {
      if (!email.trim() || !password) {
        setError('Имэйл болон нууц үгээ оруулна уу.');
        return;
      }
      if (mode === 'signup' && !isValidPassword(password)) {
        setError('Нууц үг 8-аас дээш тэмдэгт, нэг тоо агуулсан байх ёстой.');
        return;
      }
    }

    setBusy(true);
    setError(null);
    if (!authenticated) {
      const authRes = await authenticateForGuardian(mode, email, password);
      if (!mountedRef.current) {
        if (!authRes.error) await signOut();
        return;
      }
      if (authRes.error) {
        setBusy(false);
        setError(authRes.error);
        return;
      }
      authRef.current = true;
      setAuthenticated(true);
    }

    const joinRes = await completeGuardianJoin(code, acceptedRef.current);
    if (!mountedRef.current) return;
    if (joinRes) {
      if (joinRes.accepted) {
        acceptedRef.current = true;
        setAccepted(true);
      }
      if (joinRes.resetAuth) {
        authRef.current = false;
        acceptedRef.current = false;
        await signOut();
        setAuthenticated(false);
        setAccepted(false);
      }
      setBusy(false);
      setError(joinRes.error);
      return;
    }
    // (auth)/_layout.tsx redirects to /guardian as soon as guardian is set in session.
  };

  return (
    <Screen
      keyboard
      padding="form"
      gap={16}
      header={
        <View style={styles.header}>
          <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => void handleBack()} />
          <Logo size="sm" />
          <View style={{ width: 44 }} />
        </View>
      }
      footer={
        <Button
          label={accepted ? 'Дахин ачаалах' : authenticated ? 'Код дахин шалгах' : 'Эцэг эхээр нэгдэх'}
          iconLeft={Users}
          loading={busy}
          disabled={!accepted && (!code.trim() || (!authenticated && (!email.trim() || !password || !privacy)))}
          onPress={() => void handleSubmit()}
        />
      }>
      <View style={{ gap: 6 }}>
        <Text variant="h1">Эцэг эхийн бүртгэл</Text>
        <Text variant="body" color="textMuted">
          Хүүхдийнхээ апп-аас авсан 8 оронтой урилгын кодоор холбогдож сургалтын анги, ирц, явцыг харна уу.
        </Text>
      </View>

      {error && <InfoBanner title="Анхаар" body={error} tint={palette.redSoft} fg={palette.redDeep} />}

      {!authenticated && (
        <SegmentedControl
          accessibilityLabel="Бүртгэлийн төрөл"
          options={[
            { value: 'signup', label: 'Шинэ бүртгэл' },
            { value: 'login', label: 'Бүртгэлтэй имэйл' },
          ]}
          value={mode}
          onChange={(v) => {
            setMode(v as JoinMode);
            setError(null);
          }}
        />
      )}

      {authenticated && (
        <View style={{ gap: 8 }}>
          <InfoBanner
            title={accepted ? 'Урилга баталгаажлаа' : 'Бүртгэл баталгаажлаа'}
            body={
              accepted
                ? `${email.trim()} хаяг амжилттай холбогдлоо. Профайлаа дахин ачаалж орно уу.`
                : `${email.trim()} хаяг баталгаажлаа. Урилгын кодоо шалгаад дахин илгээнэ үү.`
            }
          />
          {!accepted && (
            <Button
              label="Өөр имэйл ашиглах"
              variant="outline"
              size="sm"
              disabled={busy}
              onPress={() => void handleResetAccount()}
            />
          )}
        </View>
      )}

      <TextField
        label="Имэйл"
        placeholder="parent@example.com"
        keyboardType="email-address"
        autoCapitalize="none"
        editable={!authenticated}
        value={email}
        onChangeText={(t) => {
          setEmail(t);
          setError(null);
        }}
      />
      <TextField
        label="Нууц үг"
        password
        placeholder={mode === 'signup' ? '8+ тэмдэгт, нэг тоо агуулсан' : 'Нууц үгээ оруулна уу'}
        editable={!authenticated}
        value={password}
        onChangeText={(t) => {
          setPassword(t);
          setError(null);
        }}
      />
      <TextField
        label="Урилгын код"
        placeholder="ABCD-EFGH"
        autoCapitalize="characters"
        autoCorrect={false}
        editable={!accepted}
        value={code}
        onChangeText={(t) => {
          setCode(t);
          setError(null);
        }}
        onSubmitEditing={() => void handleSubmit()}
      />
      {!authenticated && (
        <Checkbox
          checked={privacy}
          onChange={setPrivacy}
          label={
            <Text variant="body">
              Хувийн мэдээллээ Eduline-д боловсруулуулахыг зөвшөөрч,{' '}
              <Text variant="bodyStrong" color="link" accessibilityRole="link" onPress={openPrivacyPolicy}>
                нууцлалын бодлого
              </Text>
              -той танилцсан.{' '}
              <Text variant="bodyStrong" color={palette.redDeep}>
                *
              </Text>
            </Text>
          }
        />
      )}
      {!authenticated && mode === 'signup' && (
        <Text variant="caption" color="textMuted" align="center">
          Өмнө нь бүртгэл үүсгэсэн бол дээрх «Бүртгэлтэй имэйл» сонголтоор орно уу.
        </Text>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 20,
    paddingTop: 8,
  },
});

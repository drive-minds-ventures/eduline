import { router } from 'expo-router';
import { ArrowLeft, Users } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { authenticateForGuardian } from '@/features/account';
import { signOut } from '@/lib/auth';
import { useSession } from '@/state/session';
import { Button, IconButton, InfoBanner, Logo, Screen, SegmentedControl, Text, TextField } from '@/ui';

type JoinMode = 'signup' | 'login';

/** Parent join flow: create (or sign in to) an account and accept a student's XXXX-XXXX invite code. */
export default function GuardianJoinScreen() {
  const completeGuardianJoin = useSession((s) => s.completeGuardianJoin);
  const [mode, setMode] = useState<JoinMode>('signup');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [authenticated, setAuthenticated] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const authRef = useRef(false);
  const mountedRef = useRef(true);

  // If the user leaves before accepting an invite, clear any unlinked tokens so they are not stranded.
  // Check Zustand's guardian state synchronously — (auth)/_layout.tsx unmounts this screen as soon as guardian is set.
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (authRef.current && !useSession.getState().guardian) {
        void signOut();
      }
    };
  }, []);

  const handleBack = async () => {
    if (busy) return;
    if (authRef.current && !useSession.getState().guardian) {
      authRef.current = false;
      await signOut();
    }
    router.back();
  };

  const handleResetAccount = async () => {
    if (busy) return;
    setBusy(true);
    authRef.current = false;
    await signOut();
    setAuthenticated(false);
    setPassword('');
    setError(null);
    setBusy(false);
  };

  const handleSubmit = async () => {
    if (busy) return;
    const cleanCode = code.replace(/[\s-]/g, '');
    if (cleanCode.length !== 8) {
      setError('8 оронтой урилгын кодыг зөв оруулна уу (жишээ: ABCD-EFGH).');
      return;
    }
    if (!authenticated) {
      if (!email.trim() || !password) {
        setError('Имэйл болон нууц үгээ оруулна уу.');
        return;
      }
      if (mode === 'signup' && password.length < 8) {
        setError('Нууц үг хамгийн багадаа 8 тэмдэгттэй байна.');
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

    const joinRes = await completeGuardianJoin(code);
    if (!mountedRef.current) return;
    if (joinRes) {
      if (joinRes.resetAuth) {
        authRef.current = false;
        await signOut();
        setAuthenticated(false);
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
          label={authenticated ? 'Код дахин шалгах' : 'Эцэг эхээр нэгдэх'}
          iconLeft={Users}
          loading={busy}
          disabled={!code.trim() || (!authenticated && (!email.trim() || !password))}
          onPress={() => void handleSubmit()}
        />
      }>
      <View style={{ gap: 6 }}>
        <Text variant="h1">Эцэг эхийн бүртгэл</Text>
        <Text variant="body" color="textMuted">
          Хүүхдийнхээ апп-аас авсан 8 оронтой урилгын кодоор холбогдож сургалтын анги, ирц, явцыг харна уу.
        </Text>
      </View>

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
            title="Бүртгэл баталгаажлаа"
            body={`${email.trim()} хаяг баталгаажлаа. Урилгын кодоо шалгаад дахин илгээнэ үү.`}
          />
          <Button
            label="Өөр имэйл ашиглах"
            variant="outline"
            size="sm"
            disabled={busy}
            onPress={() => void handleResetAccount()}
          />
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
        placeholder={mode === 'signup' ? 'Хамгийн багадаа 8 тэмдэгт' : 'Нууц үгээ оруулна уу'}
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
        value={code}
        onChangeText={(t) => {
          setCode(t);
          setError(null);
        }}
        error={error ?? undefined}
        onSubmitEditing={() => void handleSubmit()}
      />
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

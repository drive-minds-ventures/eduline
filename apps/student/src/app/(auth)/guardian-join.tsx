import { router, useNavigation } from 'expo-router';
import { ArrowLeft, Users } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';

import { openPrivacyPolicy } from '@/features/privacy';
import { SignupCode, useSignupCode } from '@/features/SignupCode';
import { authenticateForGuardian, checkGuardianInvite } from '@/features/account';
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
  const [inviteChecked, setInviteChecked] = useState(false);
  const otp = useSignupCode(email, code);
  const [authenticated, setAuthenticated] = useState(false);
  const needsCode = mode === 'signup' && !authenticated;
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
    if (busy || otp.sending) return;
    if (inviteChecked && !authenticated) {
      otp.reset();
      setPassword('');
      setError(null);
      setInviteChecked(false);
      return;
    }
    if (authRef.current && !acceptedRef.current && !useSession.getState().guardian) {
      authRef.current = false;
      await signOut();
    }
    router.back();
  };

  const handleResetAccount = async () => {
    if (busy || otp.sending) return;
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
    if (busy || otp.sending) return;
    if (!acceptedRef.current) {
      const codeErr = validateInviteCode(code);
      if (codeErr) {
        setError(codeErr);
        return;
      }
    }
    if (!inviteChecked) {
      setBusy(true);
      setError(null);
      const message = await checkGuardianInvite(code);
      if (!mountedRef.current) return;
      setBusy(false);
      if (message) setError(message);
      else setInviteChecked(true);
      return;
    }
    if (!authenticated) {
      if (!privacy) {
        setError('Нууцлалын бодлоготой танилцаж, зөвшөөрнө үү.');
        return;
      }
      if (!email.trim() || !password) {
        setError('Имэйл болон нууц үгээ оруулна уу.');
        return;
      }
      if (mode === 'signup' && !isValidPassword(password)) {
        setError('Нууц үг 8-аас дээш тэмдэгт, нэг тоо агуулсан байх ёстой.');
        return;
      }
    }

    setError(null);
    if (needsCode && !otp.sent) return otp.send();
    if (needsCode && otp.code.length !== 6) return;
    setBusy(true);
    if (!authenticated) {
      const authRes = await authenticateForGuardian(mode, email, password, otp.code, code);
      if (!mountedRef.current) {
        if (!authRes.error) await signOut();
        return;
      }
      if (authRes.error) {
        setBusy(false);
        setError(authRes.error);
        return;
      }
      otp.reset();
      if (mode === 'signup') {
        // The API already redeemed the invitation in the signup transaction.
        acceptedRef.current = true;
        setAccepted(true);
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

  const inviteField = (
    <TextField
      label="Урилгын код"
      placeholder="ABCD-EFGH"
      autoCapitalize="characters"
      autoCorrect={false}
      editable={!accepted && !busy && !otp.sending}
      value={code}
      onChangeText={(t) => {
        otp.reset();
        setCode(t);
        setError(null);
      }}
      onSubmitEditing={() => void handleSubmit()}
    />
  );

  const header = (
    <View style={styles.header}>
      <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={() => void handleBack()} />
      <Logo size="sm" />
      <View style={{ width: 44 }} />
    </View>
  );

  if (!inviteChecked) {
    return (
      <Screen
        keyboard
        padding="form"
        gap={16}
        header={header}
        footer={
          <Button
            label="Урилгын код шалгах"
            loading={busy}
            disabled={!code.trim()}
            onPress={() => void handleSubmit()}
          />
        }>
        <Text variant="h1">Эцэг эхийн бүртгэл</Text>
        <Text variant="body" color="textMuted">
          Хүүхдийнхээ аппын «Профайл» → «Эцэг эх, асран хамгаалагч» хэсгээс үүсгэсэн 8 тэмдэгттэй урилгын кодыг оруулна уу.
        </Text>
        {inviteField}
        {error && <InfoBanner title="Анхаар" body={error} tint={palette.redSoft} fg={palette.redDeep} />}
      </Screen>
    );
  }

  return (
    <Screen
      keyboard
      padding="form"
      gap={16}
      header={header}
      footer={
        <Button
          label={accepted ? 'Дахин ачаалах' : authenticated ? 'Код дахин шалгах' : needsCode && !otp.sent ? 'Имэйлээр код авах' : 'Эцэг эхээр нэгдэх'}
          iconLeft={Users}
          loading={busy || otp.sending}
          disabled={!accepted && ((needsCode && otp.sent && otp.code.length !== 6) || !code.trim() || (!authenticated && (!email.trim() || !password || !privacy)))}
          onPress={() => void handleSubmit()}
        />
      }>
      <View style={{ gap: 6 }}>
        <Text variant="h1">Эцэг эхийн бүртгэл</Text>
        <Text variant="body" color="textMuted">
          {mode === 'signup'
            ? 'Урилгын код зөв байна. Имэйлээ баталгаажуулсны дараа таны бүртгэл үүсэж, хүүхдийн тань бүртгэлтэй холбогдоно.'
            : 'Хүүхдийнхээ бүртгэлтэй холбогдохын тулд нэвтэрнэ үү.'}
        </Text>
      </View>

      {error && <InfoBanner title="Анхаар" body={error} tint={palette.redSoft} fg={palette.redDeep} />}

      {!authenticated && (
        <Button label="Урилгын код солих" variant="outline" size="sm" disabled={busy || otp.sending} onPress={() => void handleBack()} />
      )}

      {!authenticated && (
        <SegmentedControl
          accessibilityLabel="Бүртгэлийн төрөл"
          options={[
            { value: 'signup', label: 'Шинэ бүртгэл' },
            { value: 'login', label: 'Бүртгэлтэй имэйл' },
          ]}
          value={mode}
          onChange={(v) => {
            if (busy || otp.sending) return;
            otp.reset();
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

      {!authenticated && !otp.sent && (
        <>
          <TextField
            label="Имэйл"
            placeholder="parent@example.com"
            keyboardType="email-address"
            autoCapitalize="none"
            editable={!authenticated && !busy && !otp.sending}
            value={email}
            onChangeText={(t) => {
              otp.reset();
              setEmail(t);
              setError(null);
            }}
          />
          <TextField
            label="Нууц үг"
            password
            placeholder={mode === 'signup' ? '8+ тэмдэгт, нэг тоо агуулсан' : 'Нууц үгээ оруулна уу'}
            editable={!authenticated && !busy && !otp.sending}
            value={password}
            onChangeText={(t) => {
              setPassword(t);
              setError(null);
            }}
          />
        </>
      )}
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
      {authenticated && !accepted && inviteField}
      {needsCode && otp.sent && (
        <Button label="Имэйл солих" variant="outline" size="sm" disabled={busy || otp.sending} onPress={() => { otp.reset(); setError(null); }} />
      )}
      {needsCode && <SignupCode otp={otp} busy={busy} />}
      {needsCode && !otp.sent && (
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

import { router, useFocusEffect } from 'expo-router';
import { ArrowRight } from 'lucide-react-native';
import { useCallback, useState } from 'react';
import { BackHandler, Keyboard, Platform } from 'react-native';

import type { PhoneCountry } from '@/data/types';
import { birthDateISO } from '@/features/account';
import { isValidPassword, passwordScore } from '@/features/auth';
import { SignupEmail } from '@/features/SignupEmail';
import { SignupSheet } from '@/features/SignupSheet';
import { useSession } from '@/state/session';
import { radius } from '@/theme';
import { BirthDateField, Button, PasswordStrength, SegmentedControl, TextField } from '@/ui';

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

const titles = ['Овгоо оруулна уу', 'Таны нэр хэн бэ?', 'Та хэзээ төрсөн бэ?', 'Та одоо хаана байна?', 'Утасны дугаар', 'Нууц үгээ үүсгээрэй', 'Нууц үгээ давтан оруулна уу'];
const phoneLength: Record<PhoneCountry, number> = { mn: 8, kr: 10 };
/** The password page: an account that already exists (an interrupted sign-up) stops before it. */
const PASSWORD_PAGE = 5;

/**
 * M02 — Бүртгүүлэх. Email + password create the Eduline account (on choose-group).
 * The phone is optional contact information only; it is used to match the Bitrix24 contact.
 * Last name and name are not on the artboard; they are added because Bitrix24 contacts need them.
 */
export default function SignUpScreen() {
  const startSignUp = useSession((s) => s.startSignUp);
  // Signed in to an account whose sign-up stopped half-way: its e-mail and password exist, the rest is asked again.
  const unfinished = useSession((s) => s.unfinished);
  const signOut = useSession((s) => s.signOut);
  const started = !!unfinished;
  const [lastName, setLastName] = useState('');
  const [firstName, setFirstName] = useState('');
  const [birth, setBirth] = useState('');
  const [country, setCountry] = useState<PhoneCountry>('mn');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [signupToken, setSignupToken] = useState('');
  const [password, setPassword] = useState('');
  const [confirmation, setConfirmation] = useState('');
  const [submitted, setSubmitted] = useState(false);

  const [page, setPage] = useState(0);
  const lastPage = started ? PASSWORD_PAGE - 1 : titles.length - 1;
  const back = useCallback(() => {
    if (page === 0 && started) {
      signOut();
      return router.replace('/login');
    }
    if (page === 4) Keyboard.dismiss();
    setConfirmation('');
    if (page === 0) { setSignupToken(''); setPassword(''); }
    setSubmitted(false);
    setPage(Math.max(0, page - 1));
  }, [page, started, signOut]);

  useFocusEffect(useCallback(() => {
    if ((!signupToken && !started) || Platform.OS !== 'android') return;
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => { back(); return true; });
    return () => subscription.remove();
  }, [signupToken, started, back]));

  // Korean numbers are written 010-1234-5678 at home; the 0 is not part of the +82 number.
  const typed = phone.replace(/\D/g, '');
  const digits = country === 'kr' ? typed.replace(/^0/, '') : typed;
  const lastNameError = !lastName.trim() ? 'Овгоо оруулна уу' : undefined;
  const nameError = !firstName.trim() ? 'Нэрээ оруулна уу' : undefined;
  const birthDate = birthDateISO(birth);
  const birthError = !birthDate ? 'Төрсөн он, сар, өдрөө сонгоно уу' : undefined;
  const phoneError = digits && digits.length !== phoneLength[country] ? 'Утасны дугаараа бүтэн оруулна уу' : undefined;
  const passwordError = !isValidPassword(password) ? 'Доод тал нь 8 тэмдэгт, нэг тоо оруулна уу' : undefined;

  const confirmationError = !confirmation ? 'Нууц үгээ давтан оруулна уу.' :
    confirmation !== password ? 'Нууц үг таарахгүй байна. Дахин оруулна уу.' : undefined;

  const submit = () => {
    setSubmitted(true);
    if ([lastNameError, nameError, birthError, undefined, phoneError, passwordError, confirmationError][page]) return;
    if (page === 1 || page === lastPage) Keyboard.dismiss();
    if (page < lastPage) {
      setSubmitted(false);
      setPage(page + 1);
      return;
    }
    if (!birthDate) return;
    startSignUp({ createdAccountId: unfinished?.accountId, signupToken, lastName: lastName.trim(), firstName: firstName.trim(), birthDate, email: unfinished?.email ?? email.trim(), password, country, phone: digits });
    router.push('/consent');
  };

  if (!signupToken && !started) return <SignupEmail initialEmail={email} verified={(address, token) => {
    setEmail(address);
    setSignupToken(token);
  }} />;

  return (
    <SignupSheet step={page + 3} title={titles[page]} back={back}
      actions={<Button variant="primary" label={page === 4 && !phone ? 'Алгасах' : 'Үргэлжлүүлэх'}
        style={{ borderRadius: radius.card }} iconRight={ArrowRight} onPress={submit} />}>
      {page === 0 && (
        <TextField underline autoFocus submitBehavior="submit" accessibilityLabel="Овог" placeholder="Батболд"
          textContentType="familyName" autoComplete="family-name" returnKeyType="next"
          value={lastName} onChangeText={setLastName} onSubmitEditing={submit}
          error={submitted ? lastNameError : undefined} />
      )}
      {page === 1 && (
        <TextField underline autoFocus submitBehavior="submit" accessibilityLabel="Нэр" placeholder="Анужин"
          textContentType="givenName" autoComplete="given-name" returnKeyType="next"
          value={firstName} onChangeText={setFirstName} onSubmitEditing={submit}
          error={submitted ? nameError : undefined} />
      )}
      {page === 2 && (
        <BirthDateField value={birth} onChange={setBirth}
          hint="18 нас хүрээгүй бол гэрээг тань эцэг, эх эсвэл асран хамгаалагч хамт баталгаажуулна."
          error={submitted ? birthError : undefined} />
      )}
      {page === 3 && (
        <SegmentedControl height={40} value={country} accessibilityLabel={titles[page]}
          onChange={value => { if (country !== value) setPhone(''); setCountry(value); }}
          options={[{ value: 'mn', label: 'Монголд · +976' }, { value: 'kr', label: 'Солонгост · +82' }]} />
      )}
      {page === 4 && (
        <TextField underline autoFocus submitBehavior="submit" accessibilityLabel="Утасны дугаар" hint="Зөвлөх тантай холбогдоход ашиглана. Код илгээхгүй."
          prefix={country === 'mn' ? '+976' : '+82'} placeholder={country === 'mn' ? '9911 2233' : '10 1234 5678'}
          keyboardType="phone-pad" textContentType="telephoneNumber" value={phone}
          onChangeText={setPhone} onSubmitEditing={submit} error={submitted ? phoneError : undefined} />
      )}
      {page === 5 && <>
        <TextField underline autoFocus submitBehavior="submit" accessibilityLabel="Нууц үг" password
          placeholder="8+ тэмдэгт, 1 тоо" autoComplete="new-password" textContentType="newPassword"
          autoCapitalize="none" autoCorrect={false} value={password} onChangeText={setPassword} onSubmitEditing={submit}
          error={submitted ? passwordError : undefined} />
        <PasswordStrength score={passwordScore(password)} />
      </>}
      {page === 6 && (
        <TextField underline autoFocus submitBehavior="submit" password accessibilityLabel="Нууц үгээ давтах"
          placeholder="Нууц үгээ давтах" autoComplete="new-password" textContentType="newPassword"
          autoCapitalize="none" autoCorrect={false} value={confirmation} onChangeText={setConfirmation}
          onSubmitEditing={submit} error={submitted ? confirmationError : undefined} />
      )}
    </SignupSheet>
  );
}

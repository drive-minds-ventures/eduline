import { useEffect, useState } from 'react';

import { requestSignupCode } from '@/features/account';
import { palette } from '@/theme';
import { Button, OtpInput, Text } from '@/ui';

export function useSignupCode(email: string, guardianInvite?: string) {
  const [sentTo, setSentTo] = useState('');
  const [code, setCode] = useState('');
  const [seconds, setSeconds] = useState(0);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string>();
  const address = email.trim().toLowerCase();
  const sent = !!address && sentTo === address;

  useEffect(() => {
    if (!seconds) return;
    const timer = setTimeout(() => setSeconds(s => s - 1), 1000);
    return () => clearTimeout(timer);
  }, [seconds]);

  const reset = () => {
    setSentTo('');
    setCode('');
    setError(undefined);
    setSeconds(0);
  };

  const send = async () => {
    if (sending || seconds > 0) return;
    setSending(true);
    setError(undefined);
    const message = await requestSignupCode(address, guardianInvite);
    setSending(false);
    if (message) {
      setError(message);
      return;
    }
    setSentTo(address);
    setCode('');
    setSeconds(60);
  };

  return { sent, sending, address, seconds, send, code, reset,
    change: (value: string) => { setCode(value); setError(undefined); }, error };
}

export function SignupCode({ otp, busy }: { otp: ReturnType<typeof useSignupCode>; busy: boolean }) {
  return (
    <>
      {otp.sent && (
        <>
          <Text variant="h1">Имэйлээ баталгаажуулах</Text>
          <Text variant="body" color="textMuted">
            {otp.address} хаягт илгээсэн 6 оронтой кодыг оруулна уу. Код 10 минут хүчинтэй.
          </Text>
          <OtpInput value={otp.code} onChange={otp.change} />
          <Button
            variant="outline"
            label={otp.seconds ? `Дахин илгээх (${otp.seconds} сек)` : 'Код дахин илгээх'}
            disabled={busy || otp.seconds > 0}
            loading={otp.sending}
            onPress={otp.send}
          />
        </>
      )}
      {otp.error && <Text variant="body" color={palette.redDeep} accessibilityLiveRegion="polite">{otp.error}</Text>}
    </>
  );
}

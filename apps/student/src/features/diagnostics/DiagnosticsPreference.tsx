import { useState } from 'react';

import { useSession } from '@/state/session';
import { Card, ListRow, Switch, Text } from '@/ui';
import { diagnosticsAvailable, eligibleAccount, setDiagnostics, useDiagnostics } from './reporting';

const label = 'Алдааны мэдээлэл илгээх';

export function DiagnosticsPreference() {
  const eligible = useSession(eligibleAccount);
  const { accountId, granted } = useDiagnostics();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState(false);
  if (!diagnosticsAvailable || !accountId || accountId !== eligible) return null;

  async function change(value: boolean) {
    if (pending || !accountId) return;
    setPending(true);
    setError(false);
    try {
      await setDiagnostics(accountId, value);
    } catch {
      setError(true);
    } finally {
      setPending(false);
    }
  }

  return (
    <Card>
      <ListRow title={label} subtitle="Аппын алдааг засахад тусална."
        divider={false} chevron={false}
        right={<Switch value={granted} onValueChange={change} accessibilityLabel={label} disabled={pending} />} />
      {error && <Text variant="small" color="textMuted">Тохиргоо хадгалагдсангүй. Дахин оролдоно уу.</Text>}
    </Card>
  );
}

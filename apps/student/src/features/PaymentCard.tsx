import type { QPayList } from '@eduline/api';
import { router, useFocusEffect } from 'expo-router';
import { useCallback, useState } from 'react';
import { AppState } from 'react-native';

import { useApplicationStatus } from '@/features/application/status';
import { api } from '@/lib/api';
import { Button, Card, Text } from '@/ui';

export function PaymentCard({ owner, training }: { owner: string; training: boolean }) {
  const step = useApplicationStatus(s => s.userId === owner && s.data?.linked ? s.data.deal.paymentStep : undefined);
  const [list, setList] = useState<QPayList>();
  useFocusEffect(useCallback(() => {
    if (!owner) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const load = async (initial: boolean) => {
      let poll = !initial;
      try {
        if (initial || AppState.currentState === 'active') {
          const data = initial
            ? await api<QPayList>('/v1/payments/refresh?summary=1', { method: 'POST' })
            : await api<QPayList>('/v1/payments?summary=1');
          if (active) setList(data);
          poll = data.mode === 'mock' || data.mode === 'bank';
        }
      } catch {
        // Keep the last successful list during a temporary connection failure.
      }
      if (active && poll) timer = setTimeout(() => void load(false), 10000);
    };
    setList(undefined);
    void load(true);
    return () => { active = false; clearTimeout(timer); };
  }, [owner]));
  const pending = list?.invoices.filter(i => !i.paidAt) ?? [];
  if (!list || list.mode === 'off' || (!pending.length && (list.mode === 'mock' || list.mode === 'bank' || (!step && !training)))) return null;
  return (
    <Card style={{ gap: 10 }}>
      <Text variant="h4">{pending.length ? 'Төлбөр' : step === 'registration' ? 'Бүртгэлийн хураамж' : training || step === 'training' ? 'Сургалтын төлбөр' : 'Төлбөр'}</Text>
      {pending.map(i => (
        <Text key={i.id}>{i.description} · № {i.reference} · {i.amount.toLocaleString()} {i.currency === 'KRW' ? '₩' : '₮'}</Text>
      ))}
      {!pending.length && <Text>Гэрээний төлбөрийн заавар болон нэхэмжлэхээ шалгана уу.</Text>}
      <Button label="Төлбөр харах" onPress={() => router.push('/payments')} />
    </Card>
  );
}

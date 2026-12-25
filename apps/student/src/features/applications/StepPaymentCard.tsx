import type { Application, StepPayment } from '@eduline/api';
import { Check, FileUp } from 'lucide-react-native';
import { useState } from 'react';

import { fmtSize, pickAndUpload, useDocumentBox } from '@/features/documents/box';
import { TransferRows } from '@/features/TransferRows';
import { groupDigits } from '@/features/partners/kt';
import { Button, Card, InfoBanner, KeyValueRow, Text } from '@/ui';
import { palette } from '@/theme';

/** How to pay a step after the contract, and where its receipt goes: a line of the document box. */
export function StepPaymentCard({ a, payment }: { a: Application; payment: StepPayment }) {
  const line = useDocumentBox((s) => s.data?.groups.flatMap((g) => g.items).find((l) => l.id === payment.receipt));
  const sending = useDocumentBox((s) => s.sending[payment.receipt] !== undefined);
  const [error, setError] = useState<string | null>(null);
  const ours = payment.to === 'eduline';
  const sent = line?.files ?? [];
  const send = async () => {
    if (!line) return;
    setError(null);
    setError(await pickAndUpload(line));
  };
  return (
    <Card padding={18} style={{ gap: 12 }}>
      <Text variant="h3">
        {a.school ? `${a.school} · ` : ''}
        {a.step}
      </Text>
      <Text variant="body" color="textMuted">
        {ours
          ? 'Доорх данс руу шилжүүлж, гүйлгээний утгыг яг доорх шиг бичнэ үү. Дараа нь баримтаа энд илгээвэл хурдан баталгаажна.'
          : 'Энэ төлбөрийг сургуулийн нэхэмжлэх дээрх дүн, дансаар төлнө. Нэхэмжлэх аваагүй бол зөвлөхөөсөө асуугаарай. Төлсний дараа баримтаа энд илгээнэ үү.'}
      </Text>
      {!!payment.amount && <KeyValueRow label="Төлөх дүн" value={`${groupDigits(payment.amount)}₮`} strong />}
      {!!payment.deadline && <KeyValueRow label="Төлөх хугацаа" value={payment.deadline.replaceAll('-', '.')} strong />}
      {ours && (payment.accountNumber
        ? <TransferRows {...payment} />
        : <Text variant="body">Дансаа зөвлөхөөсөө асуугаарай.</Text>)}
      {sent.length > 0 && (
        <InfoBanner
          icon={Check}
          title={line?.received ? 'Баримтыг шалгасан' : 'Баримт илгээсэн. Зөвлөх тань шалгаж байна.'}
          body={sent.map((f) => [f.filename, fmtSize(f.sizeBytes)].filter(Boolean).join(' · ')).join('\n')}
          tint={palette.greenSoft}
        />
      )}
      {line && !line.received && (
        <Button label={sent.length > 0 ? 'Өөр баримт нэмэх' : 'Баримт илгээх'} variant={sent.length > 0 ? 'outline' : 'primary'}
          iconLeft={FileUp} loading={sending} onPress={() => void send()} />
      )}
      {error && (
        <Text variant="body" color="danger">
          {error}
        </Text>
      )}
    </Card>
  );
}

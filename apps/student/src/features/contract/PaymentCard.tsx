import { Check } from 'lucide-react-native';
import { useState } from 'react';

import type { ContractPayment } from '@eduline/api';

import { formatDate } from '@/features/contract/contract';
import { groupDigits } from '@/features/partners/kt';
import { Button, Card, KeyValueRow, Text } from '@/ui';

/** Where to transfer the fee, until online payment (QPay) exists. Values are selectable, to copy into a bank app. */
export function PaymentCard({ payment, onReport }: { payment: ContractPayment; onReport: () => Promise<boolean> }) {
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState(false);
  const report = async () => {
    setSending(true);
    setFailed(!(await onReport()));
    setSending(false);
  };
  const rows = [
    ['Банк', payment.bankName],
    ['Дансны дугаар', payment.accountNumber],
    ['Хүлээн авагч', payment.accountName],
    ['Гүйлгээний утга', payment.reference],
  ];
  return (
    <Card padding={18} style={{ gap: 12 }}>
      <Text variant="h3">Төлбөр төлөх</Text>
      <Text variant="body" color="textMuted">
        Доорх данс руу шилжүүлж, гүйлгээний утга дээр имэйл хаягаа яг доорх шиг бичнэ үү.
      </Text>
      <KeyValueRow label="Төлөх дүн" value={payment.amount ? `${groupDigits(payment.amount)}${payment.currency === 'KRW' ? '₩' : '₮'}` : 'Нэхэмжлэлийн дагуу'} strong />
      {rows.map(([label, value], i) => (
        <KeyValueRow
          key={label}
          label={label}
          divider={i < rows.length - 1}
          value={
            <Text variant="bodyBold" color="primary" align="right" selectable style={{ flexShrink: 1 }}>
              {value}
            </Text>
          }
        />
      ))}
      {!payment.reportedAt && <Button label="Төлбөр төлсөн" iconLeft={Check} loading={sending} onPress={report} />}
      {failed && (
        <Text variant="body" color="danger">
          Илгээж чадсангүй. Интернэтээ шалгаад дахин оролдоно уу.
        </Text>
      )}
      <Text variant="small" color="textMuted">
        {payment.reportedAt
          ? `${formatDate(payment.reportedAt)}-нд төлсөн гэж мэдэгдсэн. Зөвлөх тань гүйлгээг шалгаж баталгаажуулмагц дараагийн алхам нээгдэнэ.`
          : 'Шилжүүлсний дараа «Төлбөр төлсөн» дарна уу. Зөвлөх тань шалгаж баталгаажуулмагц дараагийн алхам нээгдэнэ.'}
      </Text>
    </Card>
  );
}

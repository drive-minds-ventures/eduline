import { KeyValueRow, Text } from '@/ui';

/** What to type into the bank app. Values are selectable, to copy. */
export function TransferRows({ bankName, accountNumber, accountName, note }: { bankName?: string; accountNumber?: string; accountName?: string; note?: string }) {
  const rows = [
    ['Банк', bankName],
    ['Дансны дугаар', accountNumber],
    ['Хүлээн авагч', accountName],
    ['Гүйлгээний утга', note],
  ].filter(([, value]) => !!value);
  return rows.map(([label, value], i) => (
    <KeyValueRow
      key={label}
      label={label!}
      divider={i < rows.length - 1}
      value={
        <Text variant="bodyBold" color="primary" align="right" selectable style={{ flexShrink: 1 }}>
          {value}
        </Text>
      }
    />
  ));
}

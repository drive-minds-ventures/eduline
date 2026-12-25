import { IdCard } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import type { TrainingContractDetails } from '@eduline/api';

import { saveTrainingDetails } from '@/features/contract/contract';
import { palette } from '@/theme';
import { Button, Card, InfoBanner, KeyValueRow, Text, TextField } from '@/ui';

const REGISTER = /^[А-ЯЁӨҮ]{2}[0-9]{8}$/;
const PHONE = /^\+?\(?[0-9](?:[ ()-]*[0-9]){5,14}$/;

/**
 * The register number and a parent's phone the class contract prints. Missing: a form, before the student can sign.
 * Known (they gave them in a form before, or staff did): what the contract says, with a way to correct it.
 */
export function TrainingDetailsCard({
  details,
  missing,
  classId,
  onSaved,
}: {
  details: TrainingContractDetails;
  missing: boolean;
  classId?: string;
  onSaved: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const [register, setRegister] = useState(details.registrationNo);
  const [phone, setPhone] = useState(details.parentPhone);
  const [tried, setTried] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!missing && !editing) {
    return (
      <Card padding={18} style={{ gap: 12 }}>
        <KeyValueRow label="Регистрийн дугаар" value={details.registrationNo} />
        <KeyValueRow label="Эцэг эхийн утас" value={details.parentPhone} divider={false} />
        <Button
          label="Засах"
          variant="outline"
          size="sm"
          inline
          onPress={() => {
            setRegister(details.registrationNo);
            setPhone(details.parentPhone);
            setTried(false);
            setError(null);
            setEditing(true);
          }}
        />
      </Card>
    );
  }

  const registrationNo = register.replace(/\s/g, '').toUpperCase();
  const parentPhone = phone.trim();
  const registerOk = REGISTER.test(registrationNo);
  const phoneOk = PHONE.test(parentPhone);

  const save = async () => {
    setTried(true);
    if (!registerOk || !phoneOk) return;
    setSaving(true);
    setError(null);
    const err = await saveTrainingDetails({ registrationNo, parentPhone }, classId);
    setSaving(false);
    if (err) return setError(err);
    setEditing(false);
    onSaved();
  };

  return (
    <View style={{ gap: 12 }}>
      {missing && (
        <InfoBanner
          icon={IdCard}
          kicker="Гэрээний мэдээлэл"
          body="Гэрээнд бичигдэх регистрийн дугаар, эцэг эхийнхээ утсыг оруулна уу. Дараа нь гэрээгээ уншаад гарын үсэг зурна."
          tint={palette.amberSoft}
          fg={palette.amberText}
        />
      )}
      <TextField
        label="Регистрийн дугаар"
        value={register}
        onChangeText={setRegister}
        placeholder="УБ99112233"
        autoCapitalize="characters"
        autoCorrect={false}
        error={tried && !registerOk ? 'Хоёр кирилл үсэг, 8 тоо оруулна уу. Жишээ: УБ99112233' : undefined}
      />
      <TextField
        label="Эцэг эх, асран хамгаалагчийн утас"
        value={phone}
        onChangeText={setPhone}
        placeholder="99112233"
        keyboardType="phone-pad"
        hint="Яаралтай үед холбоо барих дугаар болж гэрээнд бичигдэнэ."
        error={tried && !phoneOk ? 'Утасны дугаараа шалгана уу.' : undefined}
      />
      <Button label="Хадгалах" inline loading={saving} onPress={save} />
      {error && (
        <Text variant="body" color="danger">
          {error}
        </Text>
      )}
    </View>
  );
}

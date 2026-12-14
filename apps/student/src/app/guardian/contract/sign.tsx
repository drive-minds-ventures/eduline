import { router, useLocalSearchParams } from 'expo-router';
import { RotateCcw } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import { SignaturePad, type Signature } from '@/features/contract/SignaturePad';
import { coSignContract, useChildContract } from '@/features/guardian/contract';
import { goBack } from '@/features/navigation';
import { Button, Screen, ScreenHeader, Text, TextField } from '@/ui';

/**
 * The parent's signature: typed full name + drawn signature, sent with the version and hash of the copy the
 * child signed (POST /v1/guardian/children/{id}/contract/sign). Same pad as the child's /contract/sign.
 */
export default function GuardianContractSignScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { data } = useChildContract(id);
  const contract = data?.status === 'ready' ? data.contract : null;
  const [name, setName] = useState('');
  const [signature, setSignature] = useState<Signature | null>(null);
  const [padKey, setPadKey] = useState(0);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const nameOk = name.trim().length >= 3;

  const submit = async () => {
    if (!id || !contract || !signature || !nameOk) return;
    setSending(true);
    setError(null);
    const res = await coSignContract(id, { version: contract.version, hash: contract.hash, signerName: name.trim(), agreed: true, signature });
    setSending(false);
    if (res.ok || res.reload) router.dismissTo({ pathname: '/guardian/contract/[id]', params: { id } });
    if (!res.ok) setError(res.message);
  };

  return (
    <Screen
      header={<ScreenHeader title="Гарын үсэг" subtitle={contract?.title} onBack={() => goBack('/guardian/progress')} />}
      scroll={false}
      keyboard
      padding="form"
      gap={18}
      footer={<Button label="Хамт баталгаажуулах" disabled={!contract || !signature || !nameOk} loading={sending} onPress={submit} />}>
      <TextField
        label="Таны овог нэр"
        value={name}
        onChangeText={setName}
        placeholder="Бат Болд"
        autoCapitalize="words"
        hint="Эцэг, эх эсвэл асран хамгаалагчийн бүтэн нэр."
      />
      <View style={{ gap: 8 }}>
        <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
          <Text variant="label">Гарын үсэг</Text>
          <Button
            label="Арилгах"
            variant="ghost"
            size="xs"
            inline
            iconLeft={RotateCcw}
            disabled={!signature}
            onPress={() => {
              setSignature(null);
              setPadKey((k) => k + 1);
            }}
          />
        </View>
        <SignaturePad key={padKey} onChange={setSignature} />
      </View>
      <Text variant="small" color="textMuted">
        «Хамт баталгаажуулах» дарснаар та хүүхдийнхээ гэрээг уншиж, зөвшөөрснөө цахимаар баталгаажуулна. Энэ нь цаасан
        гэрээнд гарын үсэг зурахтай адил хүчинтэй.
      </Text>
      {error && (
        <Text variant="body" color="danger">
          {error}
        </Text>
      )}
    </Screen>
  );
}

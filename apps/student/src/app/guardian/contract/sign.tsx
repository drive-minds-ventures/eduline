import { router, Stack, useLocalSearchParams } from 'expo-router';
import { RotateCcw } from 'lucide-react-native';
import { useState } from 'react';
import { View } from 'react-native';

import type { ContractScope } from '@/features/contract/contract';
import { SignaturePad, type Signature } from '@/features/contract/SignaturePad';
import { coSignContract, useChildContract } from '@/features/guardian/contract';
import { goBack } from '@/features/navigation';
import { Button, Screen, ScreenHeader, Text, TextField } from '@/ui';

/**
 * The parent's signature: typed full name + drawn signature, sent with the version and hash of the copy the
 * child signed (POST /v1/guardian/children/{id}/contract/sign). Same pad as the child's /contract/sign.
 *
 * Follow-up to PR 68: the version and hash come from the contract screen, the copy the parent just read, not
 * from a new fetch here, so the server's contract_changed check compares against the text they read.
 */
export default function GuardianContractSignScreen() {
  const { id, version, hash, classId, scope } = useLocalSearchParams<{ id: string; version: string; hash: string; classId?: string; scope?: ContractScope }>();
  const { data } = useChildContract(id, classId, scope);
  const title = data?.contract?.title;
  const [name, setName] = useState('');
  const [signature, setSignature] = useState<Signature | null>(null);
  const [padKey, setPadKey] = useState(0);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // The contract changed or is no longer for the parent to sign: they go back to read it again.
  const [stale, setStale] = useState(!version || !hash);

  const nameOk = name.trim().length >= 3;
  const backToContract = () =>
    router.dismissTo({
      pathname: '/guardian/contract/[id]',
      params: { id, ...(classId ? { classId } : {}), ...(scope ? { scope } : {}) },
    });

  const submit = async () => {
    if (!id || !version || !hash || !signature || !nameOk) return;
    setSending(true);
    setError(null);
    const res = await coSignContract(id, { version, hash, signerName: name.trim(), agreed: true, signature }, classId, scope);
    setSending(false);
    if (res.ok) {
      backToContract();
      return;
    }
    // Stay here so the parent sees why it didn't go through.
    setError(res.message);
    if (res.reload) setStale(true);
  };

  return (
    <>
      {/* iOS 26 goes back on a swipe anywhere on the screen, which drawing a signature is. */}
      <Stack.Screen options={{ gestureEnabled: false }} />
      <Screen
        header={<ScreenHeader title="Гарын үсэг" subtitle={title} onBack={() => goBack('/guardian/progress')} />}
        scroll={false}
        keyboard
        padding="form"
        gap={18}
        footer={
          stale ? (
            <Button label="Гэрээг дахин унших" variant="outline" onPress={backToContract} />
          ) : (
            <Button label="Хамт баталгаажуулах" disabled={!version || !hash || !signature || !nameOk} loading={sending} onPress={submit} />
          )
        }>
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
    </>
  );
}

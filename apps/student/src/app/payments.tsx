import type { QPayList } from '@eduline/api';
import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';
import { AppState, Image, Linking, View } from 'react-native';

import { useApplicationStatus } from '@/features/application/status';
import { NoticeCards, useApplications } from '@/features/applications/applications';
import { StepPaymentCard } from '@/features/applications/StepPaymentCard';
import { goBack } from '@/features/navigation';
import { api } from '@/lib/api';
import { appendFile } from '@/lib/formFile';
import { pickFrom } from '@/lib/pickFile';
import { useSession } from '@/state/session';
import { Button, Card, Screen, ScreenHeader, Tag, Text, TextField } from '@/ui';

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

export default function Payments() {
  const owner = useSession(s => s.user?.id);
  return owner ? <Invoices key={owner} /> : null;
}

function Invoices() {
  const user = useSession(s => s.user);
  const after = useApplications(user?.group === 'academy' ? null : user);
  const steps = after.tracks.flatMap(t => t.applications.filter(a => a.action === 'pay' && !a.outcome));
  const { reload: reloadSteps } = after;
  const pendingIds = useRef(new Set<string>());
  const [list, setList] = useState<QPayList>();
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState('');
  const [amount, setAmount] = useState('');
  const [notice, setNotice] = useState('');
  const revision = useRef(0);
  const load = useCallback(async (readOnly = false) => {
    const request = ++revision.current;
    try {
      const data = readOnly
        ? await api<QPayList>('/v1/payments')
        : await api<QPayList>('/v1/payments/refresh', { method: 'POST' });
      if (request === revision.current) {
        if (data.invoices.some(i => i.paidAt && !i.progressPending && pendingIds.current.has(i.id))) {
          // The portal transition is queued after the receipt commits.
          reloadSteps();
          useApplicationStatus.setState({ fetchedAt: 0 });
        }
        pendingIds.current = new Set(data.invoices.filter(i => !i.paidAt || i.progressPending).map(i => i.id));
        setList(data);
        setError('');
      }
    } catch {
      if (request === revision.current) setError('Төлбөрийн мэдээлэл шинэчлэгдсэнгүй. Дахин шалгана уу.');
    }
  }, [reloadSteps, setError, setList]);
  useFocusEffect(useCallback(() => {
    void load();
    const subscription = AppState.addEventListener('change', state => {
      if (state === 'active') void load();
    });
    return () => { revision.current++; subscription.remove(); };
  }, [load]));
  const watching = list?.invoices.some(i => !i.paidAt);
  useFocusEffect(useCallback(() => {
    if (!watching && list?.mode !== 'mock' && list?.mode !== 'bank') return;
    const timer = setInterval(() => {
      if (AppState.currentState === 'active') void load(true);
    }, watching ? 5000 : 10000);
    return () => clearInterval(timer);
  }, [load, watching, list?.mode]));
  const changeMethod = async (id: string, method: 'bank' | 'qpay') => {
    setBusy(true);
    setNotice('');
    try {
      await api('/v1/payments/' + id + '/method', { method: 'POST', body: { method } });
      await load();
    } catch {
      setNotice('Төлбөрийн хэлбэр солигдсонгүй. Дахин шалгана уу.');
    } finally { setBusy(false); }
  };
  const upload = async (purpose: 'tuition' | 'dorm') => {
    setBusy(true);
    setNotice('');
    try {
      const file = await pickFrom(['image/png', 'image/jpeg', 'application/pdf']);
      if (!file) return;
      if (typeof file === 'string') {
        setNotice(file);
        return;
      }
      if (file.size && file.size > 10 * 1024 * 1024) {
        setNotice('Баримтын хэмжээ 10 МБ-аас их байна.');
        return;
      }
      const form = new FormData();
      form.append('purpose', purpose);
      form.append('amount', amount);
      await appendFile(form, 'file', file);
      await api('/v1/payments/proofs', { method: 'POST', body: form });
      setAmount('');
      setNotice('Баримтыг нягтлан бодогчид илгээлээ.');
      await load();
    } catch {
      setNotice('Баримт илгээгдсэнгүй. PDF, JPG, PNG файл сонгоно уу.');
    } finally { setBusy(false); }
  };
  const refresh = async () => {
    after.reload();
    setBusy(true);
    try {
      await load();
    } finally {
      setBusy(false);
    }
  };
  return (
    <Screen header={<ScreenHeader title="Төлбөр" onBack={() => goBack('/profile')} />}
      refreshing={busy} onRefresh={() => void refresh()}>
      {notice ? <Text>{notice}</Text> : null}
      {error ? <Text>{error}</Text> : null}
      {list && list.mode !== 'off' && list.mode !== 'live' && list.mode !== 'bank' && (
        <Tag tone="warning" label="Туршилтын горим · Бодит төлбөр хийхгүй" />
      )}
      {steps.map(a => a.payment ? <StepPaymentCard key={a.key} a={a} payment={a.payment} /> : (
        <Card key={a.key} style={{ gap: 8 }}>
          <Text variant="h4">{a.school ? a.school + ' · ' : ''}{a.step}</Text>
          <Text>Сургууль эсвэл зөвлөхөөс ирсэн нэхэмжлэхийн дүн, валют, дансыг шалгана уу. Өөр төлбөрийн QR код бүү ашиглаарай.</Text>
        </Card>
      ))}
      <NoticeCards notices={after.notices} />
      {(!list || after.loading) && !error && <Text>Уншиж байна…</Text>}
      {list?.invoices.length === 0 && !after.loading && !steps.some(a => a.payment) && <Text>Аппад нэхэмжлэх хараахан ирээгүй байна. Төлбөрийн заавраа зөвлөхөөсөө лавлана уу.</Text>}
      {list?.invoices.map(i => (
        <Card key={i.id} style={{ gap: 12 }}>
          <Tag tone={i.paidAt ? 'success' : 'warning'} label={i.paidAt ? 'Төлсөн' : 'Төлбөр хүлээгдэж байна'} />
          <Text variant="h4">{i.description}</Text>
          <Text color="textMuted">№ {i.reference}</Text>
          <Text variant="h2">{i.amount.toLocaleString()} {i.currency === 'KRW' ? '₩' : '₮'}</Text>
          {i.dueOn && <Text>{i.overdue ? 'Хугацаа хэтэрсэн' : 'Төлөх хугацаа'} · {i.dueOn}</Text>}
          {!i.paidAt && list.mode === 'mock' && list.transferEnabled && i.currency === 'MNT' && i.reference.startsWith('AUTO-') &&
            <Button variant="outline" disabled={busy} label={i.transfer ? 'QPay сонгох' : 'Дансаар шилжүүлэх'} onPress={() => void changeMethod(i.id, i.transfer ? 'qpay' : 'bank')} />}
          {i.paidAt ? (
            <View style={{ gap: 6 }}>
              {i.mockReceipt && <Text selectable>Туршилтын баримт · {i.mockReceipt} (и-баримт биш)</Text>}
              {i.voided && <Text>Санхүүгийн бичилт хүчингүй болсон. Зөвлөхтэйгөө холбогдоно уу.</Text>}
              <Text>{new Date(i.paidAt).toLocaleString()}</Text>
              <Text color="textMuted">{i.currency === 'KRW' || i.transfer || i.paymentId?.startsWith('bank-') ? 'Банкны шилжүүлэг' : 'QPay'} · {i.paymentId}</Text>
            </View>
          ) : i.contractPending ? (
            <Text>Гэрээгээ баталгаажуулсны дараа төлбөр төлөх боломжтой.</Text>
          ) : i.transfer ? (
            <View style={{ gap: 8 }}>
              <Text variant="h4">Дансаар шилжүүлэх</Text>
              <Text>{i.transfer.bank} · {i.transfer.beneficiary}</Text>
              <Text selectable>Данс · {i.transfer.account}</Text>
              <Text selectable>Гүйлгээний утга · {i.reference}</Text>
              <Text color="textMuted">{list.mode === 'live' || list.mode === 'bank' ? 'Банкны аппдаа дүн болон гүйлгээний утгыг яг хэвээр оруулна уу. Санхүүгийн ажилтан орлогыг шалгасны дараа төлөв шинэчлэгдэнэ.' : 'Жишээ данс. Мөнгө шилжүүлэхгүй.'}</Text>
            </View>
          ) : i.currency === 'KRW' ? (
            <Text>Шилжүүлэх дансны мэдээллийг зөвлөхөөсөө лавлана уу.</Text>
          ) : list.mode === 'mock' ? (
            <View style={{ gap: 12 }}>
              {i.qr && (
                <>
                  <Image accessibilityLabel="QPay туршилтын QR" style={{ width: 240, height: 240, alignSelf: 'center' }}
                    source={{ uri: 'data:image/png;base64,' + i.qr }} />
                  <Text align="center">Утсаа компьютертой ижил Wi-Fi сүлжээнд холбоод камераараа QR кодыг уншуулна уу.</Text>
                </>
              )}
              <Text align="center" color="textMuted">Утсан дээрээ баталгаажуулсны дараа төлөв автоматаар шинэчлэгдэнэ.</Text>
            </View>
          ) : selected !== i.id ? (
            <Button label="QPay-аар төлөх" onPress={() => setSelected(i.id)} />
          ) : (
            <View style={{ gap: 10 }}>
              {i.qr && <Image accessibilityLabel="QPay QR" style={{ width: 220, height: 220, alignSelf: 'center' }}
                source={{ uri: 'data:image/png;base64,' + i.qr }} />}
              <Text>QR код уншуулах эсвэл банкны апп сонгоно уу.</Text>
              {i.links?.map(bank => (
                <Button key={bank.link} variant="secondary" label={bank.name}
                  onPress={() => void Linking.openURL(bank.link).catch(() => setError('Банкны апп нээгдсэнгүй. QR код ашиглана уу.'))} />
              ))}
              <Button label="Төлсөн — шалгах" loading={busy} onPress={() => void refresh()} />
            </View>
          )}
        </Card>
      ))}
      {(list?.mode === 'mock' || list?.mode === 'bank') && <Card style={{ gap: 12 }}>
        <Text variant="h4">Сургуульд шилжүүлсэн төлбөр</Text>
        <Text>{list.mode === 'mock' ? 'Зөвхөн туршилтын баримт' : 'Шилжүүлгийн баримт'} · PDF, JPG, PNG · 10 МБ хүртэл</Text>
        <TextField label="Шилжүүлсэн дүн (₩)" keyboardType="number-pad" value={amount} maxLength={12} onChangeText={setAmount} />
        {(['tuition', 'dorm'] as const).map(kind => <Button key={kind} variant="outline" disabled={busy || !/^[1-9][0-9]{0,11}$/.test(amount)}
          label={kind === 'tuition' ? 'Сургалтын баримт илгээх' : 'Дотуур байрны баримт илгээх'} onPress={() => void upload(kind)} />)}
        {list.proofs?.map(p => <View key={p.id}>
          <Text>{p.purpose === 'dorm' ? 'Дотуур байр' : 'Сургалт'} · {p.amount.toLocaleString()} ₩</Text>
          <Text color="textMuted">{new Date(p.createdAt).toLocaleDateString()} · {p.status === 'approved' ? 'Баталгаажсан' : p.status === 'rejected' ? 'Буцаасан' : 'Шалгаж байна'}</Text>
        </View>)}
      </Card>}
      <Button label="Шинэчлэх" variant="outline" loading={busy} onPress={() => void refresh()} />
    </Screen>
  );
}

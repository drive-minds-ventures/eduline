import type { AdvisorAnswers, AdvisorForm, StudentForm } from '@eduline/api';
import { Redirect, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, View } from 'react-native';

import { advisorState, formPages, profileAnswers } from '@/features/chat/advisorFields';
import { goBack } from '@/features/navigation';
import { api, ApiError } from '@/lib/api';
import { metaFor, unknownTag } from '@/lib/known';
import { useSession } from '@/state/session';
import { colors, palette, radius, space } from '@/theme';
import { Button, Card, Screen, ScreenHeader, Text, TextField } from '@/ui';

const status = {
  new: 'Эхлээгүй', requested: 'Бөглөх', draft: 'Ноорог хадгалагдсан', correction: 'Засвар хүссэн',
  submitted: 'Зөвлөхөд илгээсэн', approved: 'Баталсан',
};
const exam = 'шалгалт-өгөх-эсэх';
const level = 'if-yes-хэддүгээр-топик-өгөх-эсэх';
const resultDate = 'шалгалтын-хариу-гарах-огноо';
const questions: Record<string, string> = {
  [exam]: 'Та TOPIK шалгалт өгөх үү?',
  [level]: 'Ямар шалгалт өгөх вэ?',
  [resultDate]: 'Хариу хэзээ гарах вэ?',
};

function formatDate(value: string) {
  const digits = value.replace(/\D/g, '').slice(0, 8);
  return [digits.slice(0, 4), digits.slice(4, 6), digits.slice(6)].filter(Boolean).join('-');
}

const examples: Record<string, string> = {
  phone: '+976 99112233', passport: 'E1234567', arc: '990101-5123456', register: 'УБ99112233', email: 'name@example.com', date: 'YYYY-MM-DD', link: 'https://…',
};

export default function AdvisorFormScreen() {
  const { key, from } = useLocalSearchParams<{ key?: string; from?: string }>();
  const student = useSession(s => s.user);
  if (!student) return <Redirect href="/login" />;
  return <RequestedForm fromList={from === 'forms'} key={student.id + ':' + key} formKey={key ?? ''} />;
}

function RequestedForm({ formKey, fromList }: { formKey: string; fromList: boolean }) {
  const back = () => goBack(fromList ? '/documents' : '/chat');
  const student = useSession(s => s.user);
  const [prior, setPrior] = useState<StudentForm['answers']>({});
  const [page, setPage] = useState(0);
  const path = '/v1/advisor-forms/' + encodeURIComponent(formKey);
  const [form, setForm] = useState<AdvisorForm>();
  const [answers, setAnswers] = useState<AdvisorAnswers['answers']>({});
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);
  const [confirm, setConfirm] = useState(false);
  useEffect(() => {
    let active = true;
    api<AdvisorForm>(path).then(data => {
      if (!active) return;
      setForm(data);
      setAnswers(data.answers);
      if (data.key.startsWith('admission_') && advisorState(data.status).editable) {
        void api<StudentForm>('/v1/me/form').then(saved => {
          if (active) setPrior(saved.answers);
        }).catch(() => { /* Optional prefill. The requested form remains usable offline after loading. */ });
      }
    }).catch(() => { if (active) setError('Анкетыг нээж чадсангүй. Зөвлөхтэйгөө холбогдоно уу.'); });
    return () => { active = false; };
  }, [path, reload]);

  const header = <ScreenHeader variant="compact" title="Зөвлөхийн анкет" onBack={back} />;
  if (!form) return (
    <Screen header={header}>
      {error ? <><Text>{error}</Text><Button label="Дахин оролдох" onPress={() => { setError(''); setReload(n => n + 1); }} /></> : <ActivityIndicator />}
    </Screen>
  );
  const locked = !advisorState(form.status).editable;
  const topik = formKey === 'topik';
  const pages = formPages(form, answers);
  const fields = pages.flatMap(p => p.fields);
  const current = pages[page] ?? pages[0];
  const more = page < pages.length - 1;
  const lacks = (f: AdvisorForm['fields'][number]) => !!f.required && !answers[f.code]?.some(v => v.trim());
  const additions = student ? profileAnswers(form, answers, student, prior) : {};
  const filled = fields.filter(f => answers[f.code]?.some(v => v.trim())).length;
  const change = (code: string, value: string[]) => {
    setAnswers(prev => ({ ...prev, [code]: value }));
    setDirty(true);
    setConfirm(false);
    setError('');
  };
  const save = async (submit: boolean) => {
    if (busy || locked) return;
    setBusy(true);
    setError('');
    try {
      const payload = Object.fromEntries(fields.filter(f => answers[f.code]).map(f => [f.code, answers[f.code]]));
      const body: AdvisorAnswers = { answers: payload, revision: form.revision, submit, strict: true };
      const saved = await api<AdvisorForm>(path, { method: 'PUT', body });
      setForm(saved);
      setAnswers(saved.answers);
      setDirty(false);
      setConfirm(false);
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.status === 422) {
        const invalid = pages.findIndex(p => p.fields.some(f => f.label === e.message));
        if (invalid >= 0) setPage(invalid);
      }
      setError(e instanceof ApiError && e.status === 422 ? 'Хариултаа шалгана уу · ' + e.message
        : e instanceof ApiError && e.status === 409 ? 'Анкет өөрчлөгдсөн байна. Анкетыг дахин нээнэ үү.'
          : 'Хадгалж чадсангүй. Дахин оролдоно уу.');
      setConfirm(false);
    } finally {
      setBusy(false);
    }
  };

  const advance = async () => {
    if (confirm) return save(true);
    // Before the last look: open the first required question left blank, instead of a button that does nothing.
    const blank = more ? undefined : fields.find(lacks);
    if (blank) {
      setPage(pages.findIndex(p => p.fields.includes(blank)));
      setError('Заавал бөглөнө үү · ' + blank.label);
      return;
    }
    if (pages.length > 1 && dirty && !(await save(false))) return;
    if (more) setPage(page + 1);
    else setConfirm(true);
  };

  return (
    <Screen key={locked ? 'locked' : confirm ? 'review' : page} keyboard gap={space[4]} header={header} footer={
      <View style={{ gap: space[2] }}>
        {!!error && <Text variant="smallStrong" color="danger">{error}</Text>}
        {locked ? <Button label={fromList ? 'Жагсаалт руу буцах' : 'Чат руу буцах'} onPress={back} /> : <>
          <Text variant="small" color="textMuted">{confirm ? 'Илгээсний дараа зөвлөх засвар хүссэн үед л өөрчилнө.' :
            dirty ? 'Хадгалаагүй өөрчлөлт байна.' : 'Нооргийг зөвхөн та харна.'}</Text>
          <View style={{ flexDirection: 'row', gap: space[2] }}>
            <Button flex size="md" label={confirm ? 'Засах' : 'Ноорог хадгалах'} variant="secondary" disabled={busy || (!confirm && !dirty)}
              onPress={() => confirm ? setConfirm(false) : void save(false)} />
            <Button flex size="md" label={confirm ? 'Илгээх' : more ? 'Дараах' : 'Хянах'} disabled={busy || (!more && !filled)}
              onPress={() => void advance()} />
          </View>
        </>}
      </View>
    }>
      <Card variant="soft" style={{ gap: space[3], borderLeftWidth: 4, borderLeftColor: colors.primary }}>
        <Text variant="h3">{topik ? 'TOPIK шалгалт' : form.title}</Text>
        <Text variant="smallStrong" color="primary">{confirm ? 'Хариултаа шалгана уу' : dirty ? 'Хадгалаагүй' : metaFor(status, form.status, unknownTag.label)} · {filled}/{fields.length} бөглөсөн</Text>
        <View style={{ height: 6, borderRadius: 3, backgroundColor: palette.white }}>
          <View style={{ height: 6, borderRadius: 3, backgroundColor: colors.primary, width: `${100 * filled / fields.length}%` }} />
        </View>
        {topik && !locked && !confirm && <Text variant="small" color="textMuted">Таны зөвлөх шалгалтын мэдээллийг ашиглан өргөдлийн хугацааг төлөвлөнө. Энэ нь шалгалтын бүртгэл биш.</Text>}
      </Card>
      {form.status === 'correction' && !!form.feedback && <Card><Text variant="bodyBold">Зөвлөхийн тайлбар</Text><Text>{form.feedback}</Text></Card>}
      {!topik && !locked && <Text variant="small" color="textMuted">Өөрт хамаарах асуултад хариулаарай.{fields.some(f => f.required) ? ' * тэмдэгтэй асуултыг заавал бөглөнө.' : ''} Нооргийг зөвхөн та харна. Илгээсэн хариултыг эрх бүхий ажилтан шалгана.</Text>}
      {!locked && !confirm && pages.length > 1 && <>
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: space[2] }}>
          {page > 0 && <Button size="md" variant="secondary" label="Өмнөх" disabled={busy} onPress={() => setPage(page - 1)} />}
          <Text variant="bodyBold">{page + 1}/{pages.length} · {current.title}</Text>
        </View>
        <Text variant="small" color="textMuted">Дараагийн хэсэгт шилжихэд ноорог хадгалагдана.</Text>
      </>}
      {!locked && !confirm && page === 0 && Object.keys(additions).length > 0 && <Button size="md" variant="secondary"
          label="Өмнөх мэдээллээс нөхөх" disabled={busy} onPress={() => {
            setAnswers(prev => ({ ...prev, ...additions }));
            setDirty(true);
            setError('');
          }} />}
      {(locked || confirm ? fields : current?.fields ?? []).map(field => {
        const index = fields.indexOf(field);
        const values = answers[field.code] ?? [];
        const label = (index + 1) + '. ' + ((topik && metaFor(questions, field.code, '')) || field.label.replace(/^if (yes|no) *[/] */i, '')) + (field.required ? ' *' : '');
        const display = (value: string) => field.type !== 'yesno' ? value :
          value.toLowerCase() === 'yes' ? 'Тийм' : value.toLowerCase() === 'no' ? 'Үгүй' : value;
        if (locked || confirm) return (
          <Card key={field.code} style={{ gap: space[1] }}>
            <Text variant="small" color="textMuted">{label}</Text>
            <Text variant="bodyBold">{values.map(display).join(', ') || '-'}</Text>
          </Card>
        );
        const date = field.type === 'date' || field.format === 'date';
        if (!field.options.length) return (
          <Card key={field.code} style={{ gap: space[2] }}>
          <TextField label={label} accessibilityLabel={label}
            keyboardType={date ? 'number-pad' : field.format === 'phone' ? 'phone-pad' : field.format === 'email' ? 'email-address' : 'default'} placeholder={date ? 'ЖЖЖЖ-СС-ӨӨ' : undefined} editable={!busy} maxLength={1000}
            hint={date ? 'Он, сар, өдөр · 8 орон' : metaFor<string | undefined>(examples, field.format || field.type, undefined)} value={values[0] ?? ''} autoCapitalize="none" autoCorrect={false}
            onChangeText={value => change(field.code, [date ? formatDate(value) : value])} />
          {topik && field.code === level && <View style={{ flexDirection: 'row', gap: space[2] }}>
            {['TOPIK I', 'TOPIK II'].map(choice => (
              <Pressable key={choice} accessibilityRole="button" accessibilityState={{ selected: values[0] === choice }}
                disabled={busy} onPress={() => change(field.code, [choice])}
                style={{ flex: 1, padding: space[3], alignItems: 'center', borderRadius: radius.lg,
                  backgroundColor: values[0] === choice ? palette.blueSoft : palette.white,
                  borderWidth: 1, borderColor: values[0] === choice ? colors.primary : colors.border }}>
                <Text variant="smallStrong" color="primary">{choice}</Text>
              </Pressable>
            ))}
          </View>}
          </Card>
        );
        const multi = field.type === 'multiselect';
        return (
          <Card key={field.code} style={{ gap: space[3] }}>
            <Text variant="bodyBold">{label}</Text>
            <View style={{ flexDirection: field.type === 'yesno' ? 'row' : 'column', gap: space[2] }}>
            {field.options.map(option => {
              const on = values.includes(option);
              return (
                <Pressable key={option} accessibilityRole={multi ? 'checkbox' : 'radio'} accessibilityState={{ checked: on }} disabled={busy}
                  onPress={() => change(field.code, on && (multi || field.code !== exam) ? values.filter(v => v !== option) : multi ? [...values, option] : [option])}
                  style={{ flex: field.type === 'yesno' ? 1 : undefined, alignItems: field.type === 'yesno' ? 'center' : 'flex-start', padding: space[3], borderRadius: radius.lg, borderWidth: 1, borderColor: on ? colors.primary : colors.border,
                    backgroundColor: on ? palette.blueSoft : palette.white }}>
                  <Text variant="body" color="primary">{on ? '✓  ' : ''}{display(option)}</Text>
                </Pressable>
              );
            })}
            </View>
          </Card>
        );
      })}
    </Screen>
  );
}

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

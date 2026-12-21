import type { AdvisorFormSummary, StudentChecklists } from '@eduline/api';
import { Redirect, router } from 'expo-router';
import { ChevronRight, ClipboardList, MessageCircle, RefreshCw } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, View } from 'react-native';

import { advisorState } from '@/features/chat/advisorFields';
import { goBack } from '@/features/navigation';
import { useGet, useReloadOnFocus } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { colors, palette, radius, space } from '@/theme';
import { Button, Card, Icon, IconButton, IconTile, Screen, ScreenHeader, Tag, Text } from '@/ui';

function FormRow({ item }: { item: AdvisorFormSummary }) {
  const state = advisorState(item.status);
  const count = `${item.filled}/${item.total} бөглөсөн`;
  return (
    <Card
      style={{ gap: space[3] }}
      accessibilityLabel={[item.title, state.label, count, item.feedback].filter(Boolean).join('. ')}
      onPress={() => router.push({ pathname: '/advisor-form', params: { key: item.key, from: 'forms' } })}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: space[2] }}>
        <Text variant="bodyBold" style={{ flex: 1 }}>{item.title}</Text>
        <Icon icon={ChevronRight} />
      </View>
      <View style={{ flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: space[2] }}>
        <Tag label={state.label} tone={state.tone} />
        <Text variant="small" color="textMuted">{count}</Text>
      </View>
      {state.editable && <View style={{ height: space[1], backgroundColor: palette.divider, borderRadius: radius.lg }}>
        <View style={{ height: '100%', borderRadius: radius.lg, backgroundColor: colors.primary,
          width: `${100 * item.filled / Math.max(1, item.total)}%` }} />
      </View>}
      {!!item.feedback && <View style={{ gap: space[1] }}>
        <Text variant="smallStrong" color="danger">Зөвлөхийн тайлбар</Text>
        <Text variant="body">{item.feedback}</Text>
      </View>}
    </Card>
  );
}

export default function AdvisorFormsScreen() {
  const user = useSession(s => s.user);
  if (!user) return <Redirect href="/login" />;
  return <FormList key={user.id} connected={!!user.account} />;
}

function FormList({ connected }: { connected: boolean }) {
  const { data, error, loading, refreshing, reload: reloadForms } = useGet<AdvisorFormSummary[]>(connected ? '/v1/advisor-forms' : null);
  const lists = useGet<StudentChecklists>(connected ? '/v1/checklists' : null);
  useReloadOnFocus(reloadForms);
  useReloadOnFocus(lists.reload);
  const reload = () => { reloadForms(); lists.reload(); };
  const ordered = [...(data ?? [])].sort((a, b) => advisorState(a.status).rank - advisorState(b.status).rank);
  const [expanded, setExpanded] = useState(false);
  const schools = ordered.filter(item => item.key.startsWith('admission_portal'));
  const grouped = schools.length > 1;
  const visible = grouped ? ordered.filter(item => !schools.includes(item) || item === schools[0]) : ordered;
  const row = (item: AdvisorFormSummary) => grouped && item === schools[0] ? (
    <View key="schools" style={{ gap: space[2] }}>
      <Card onPress={() => setExpanded(!expanded)} accessibilityLabel="Сургуулийн онлайн бүртгэл" style={{ gap: space[2] }}>
        <Text variant="bodyBold">Сургуулийн онлайн бүртгэл</Text>
        <Text color="primary">{schools.length} анкет · {expanded ? 'Хураах' : 'Дэлгэх'}</Text>
        <Tag label={advisorState(item.status).label} tone={advisorState(item.status).tone} />
      </Card>
      {expanded && schools.map(school => <FormRow key={school.key} item={school} />)}
    </View>
  ) : <FormRow key={item.key} item={item} />;
  const todo = visible.filter(item => advisorState(item.status).editable);
  const sent = visible.filter(item => {
    const state = advisorState(item.status);
    return !state.editable && !state.unknown;
  });
  const other = visible.filter(item => advisorState(item.status).unknown);
  return (
    <Screen gap={space[4]} onRefresh={connected ? reload : undefined} refreshing={refreshing}
      header={<ScreenHeader title="Миний анкетууд" onBack={() => goBack('/')}
        right={connected ? <IconButton icon={RefreshCw} accessibilityLabel="Шинэчлэх" onPress={reload} /> : undefined} />}>
      {lists.data && !lists.error && <Text variant="bodyBold">Илгээсэн анкет · {lists.data.forms.done}/{lists.data.forms.total}</Text>}
      {loading && <ActivityIndicator color={colors.primary} accessibilityLabel="Уншиж байна" />}
      {!!error && <Card style={{ gap: space[3] }}>
        <Text variant="body" color="danger">Анкетуудыг шинэчилж чадсангүй.</Text>
        <Button label="Дахин оролдох" onPress={reload} variant="secondary" />
      </Card>}
      {!loading && !error && !ordered.length && <Card variant="soft" style={{ gap: space[3], alignItems: 'center' }}>
        <IconTile icon={ClipboardList} />
        <Text variant="h4">Одоогоор анкет алга</Text>
        <Text align="center" color="textMuted">Анкет бөглөхийн тулд сурагчийн бүртгэлээр нэвтэрнэ үү.</Text>
        <Button label="Зөвлөхтэй чатлах" onPress={() => router.navigate('/chat')} />
      </Card>}
      {todo.length > 0 && <View style={{ gap: space[3] }}>
        <Text variant="h4">Бөглөх анкетууд</Text>
        {todo.map(row)}
      </View>}
      {sent.length > 0 && <View style={{ gap: space[3] }}>
        <Text variant="h4">Илгээсэн анкетууд</Text>
        {sent.map(row)}
      </View>}
      {other.length > 0 && <View style={{ gap: space[3] }}>
        <Text variant="h4">Бусад анкетууд</Text>
        {other.map(row)}
      </View>}
      {!!ordered.length && <Card variant="soft" onPress={() => router.navigate('/chat')} accessibilityLabel="Зөвлөхтэй чатлах"
        style={{ flexDirection: 'row', alignItems: 'center', gap: space[3] }}>
        <Icon icon={MessageCircle} />
        <Text variant="bodyBold" style={{ flex: 1 }}>Зөвлөхтэй чатлах</Text>
        <Icon icon={ChevronRight} />
      </Card>}
    </Screen>
  );
}

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

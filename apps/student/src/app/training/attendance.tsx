import { useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, View } from 'react-native';

import { goBack } from '@/features/navigation';
import { type AttendanceStatusFilter, useTrainingAttendance } from '@/features/training/api';
import { AttendanceRow, AttendanceSummaryRow } from '@/features/training/components';
import { palette, screen } from '@/theme';
import { Button, Card, Chip, Screen, ScreenHeader, Text } from '@/ui';

const filterOptions: { value: AttendanceStatusFilter; label: string }[] = [
  { value: '', label: 'Бүгд' },
  { value: 'present', label: 'Ирсэн' },
  { value: 'late', label: 'Хоцорсон' },
  { value: 'absent', label: 'Тасалсан' },
  { value: 'excused', label: 'Чөлөөтэй' },
];

export default function TrainingAttendanceScreen() {
  const [status, setStatus] = useState<AttendanceStatusFilter>('');
  const { data, loading, loadingMore, refreshing, error, refresh, loadMore } = useTrainingAttendance(status);

  return (
    <Screen
      header={<ScreenHeader title="Ирцийн түүх" onBack={() => goBack('/training')} />}
      onRefresh={refresh}
      refreshing={refreshing}>
      {data && <AttendanceSummaryRow summary={data.summary} />}

      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={{ marginHorizontal: -screen.paddingX }}
        contentContainerStyle={{ paddingHorizontal: screen.paddingX, gap: 8 }}>
        {filterOptions.map((o) => (
          <Chip key={o.value || 'all'} label={o.label} selected={status === o.value} onPress={() => setStatus(o.value)} />
        ))}
      </ScrollView>

      {loading && !data ? (
        <View style={styles.center}>
          <ActivityIndicator color={palette.navy} />
        </View>
      ) : error && !data ? (
        <Card style={{ gap: 10 }}>
          <Text variant="body" color={palette.redDeep}>
            {error}
          </Text>
          <Button label="Дахин оролдох" variant="outline" size="sm" onPress={refresh} />
        </Card>
      ) : data && data.items.length === 0 ? (
        <Card variant="dashed">
          <Text variant="caption" color="textMuted" align="center">
            Сонгосон шүүлтүүрээр ирцийн бүртгэл олдсонгүй.
          </Text>
        </Card>
      ) : (
        <View style={{ gap: 10 }}>
          {data?.items.map((item) => <AttendanceRow key={item.id} item={item} />)}
          {data?.nextCursor ? (
            <Button label="Цааш харах" variant="outline" size="sm" loading={loadingMore} onPress={loadMore} />
          ) : null}
        </View>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  center: { paddingVertical: 48, alignItems: 'center' },
});

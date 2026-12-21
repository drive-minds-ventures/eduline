import type { AttendanceRecord, TrainingAttendanceHistory, UpcomingSession } from '@eduline/api';
import { ChevronLeft, ChevronRight } from 'lucide-react-native';
import { useEffect, useMemo, useRef, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import { api } from '@/lib/api';
import { errorText } from '@/features/training/api';
import { AttendanceRow, AttendanceSummaryRow } from '@/features/training/components';
import {
  WEEKDAYS_SHORT,
  byDay,
  dayKey,
  dayStatus,
  monthGrid,
  monthLabel,
  monthStart,
} from '@/features/training/calendar';
import { formatSessionDate, formatSessionTimeRange } from '@/features/training/logic';
import { palette, radius } from '@/theme';
import { Card, Icon, Text } from '@/ui';

/** Each mark's colours on the calendar. A status the server adds later shows as a plain marked day. */
const TONE: Record<string, { bg: string; dot: string; label: string }> = {
  present: { bg: palette.greenSoft, dot: palette.forest, label: 'Ирсэн' },
  late: { bg: palette.amberSoft, dot: palette.amberText, label: 'Хоцорсон' },
  absent: { bg: palette.redSoft, dot: palette.red, label: 'Тасалсан' },
  excused: { bg: palette.blueSoft, dot: palette.navy, label: 'Чөлөөтэй' },
};
const OTHER = { bg: palette.blueSoft, dot: palette.blueMuted, label: '' };

const PAGE = 100;

type Loaded = { key: string; items: AttendanceRecord[]; summary: TrainingAttendanceHistory['summary'] | null; cursor: string; done: boolean };

/**
 * The attendance history (newest first, in pages), loaded back as far as the month on screen. Months already seen
 * stay loaded; a new tick (pull to refresh) loads it again from the start.
 */
function useAttendanceBack(basePath: string, until: Date, tick: number) {
  const key = `${basePath}|${tick}`;
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [failed, setFailed] = useState<{ key: string; message: string } | null>(null);
  const inFlight = useRef<string | null>(null);

  const cur: Loaded = loaded?.key === key ? loaded : { key, items: [], summary: null, cursor: '', done: false };
  const error = failed?.key === key ? failed.message : null;
  const oldest = cur.items.length ? new Date(cur.items[cur.items.length - 1].startsAt) : null;
  const covered = cur.done || (oldest !== null && oldest < until);

  useEffect(() => {
    if (covered || error) return;
    const req = `${key}#${cur.cursor}`;
    if (inFlight.current === req) return;
    inFlight.current = req;
    const params = new URLSearchParams({ limit: String(PAGE) });
    if (cur.cursor) params.set('cursor', cur.cursor);
    api<TrainingAttendanceHistory>(`${basePath}?${params.toString()}`)
      .then((res) => {
        if (inFlight.current !== req) return;
        setLoaded((s) => {
          const base = s?.key === key ? s.items : [];
          return { key, items: [...base, ...res.items], summary: res.summary, cursor: res.nextCursor, done: res.nextCursor === '' };
        });
      })
      .catch((e) => {
        if (inFlight.current === req) setFailed({ key, message: errorText(e) });
      })
      .finally(() => {
        if (inFlight.current === req) inFlight.current = null;
      });
  }, [basePath, key, cur.cursor, covered, error]);

  return { items: cur.items, summary: cur.summary, loading: !covered && !error, error, retry: () => setFailed(null) };
}

/** The child's language classes as a month calendar: each day coloured by its attendance mark, planned classes ringed. */
export function AttendanceCalendar({
  basePath,
  upcoming,
  fallbackSummary,
  tick,
}: {
  basePath: string;
  upcoming: readonly UpcomingSession[];
  fallbackSummary: TrainingAttendanceHistory['summary'];
  tick: number;
}) {
  const today = new Date();
  const [ym, setYm] = useState({ y: today.getFullYear(), m: today.getMonth() });
  const [picked, setPicked] = useState<string>(dayKey(today));
  const att = useAttendanceBack(basePath, monthStart(ym.y, ym.m), tick);

  const marks = useMemo(() => byDay(att.items), [att.items]);
  const planned = useMemo(() => byDay(upcoming), [upcoming]);
  const weeks = useMemo(() => monthGrid(ym.y, ym.m), [ym]);
  const todayKey = dayKey(today);

  const move = (step: number) => {
    const d = monthStart(ym.y, ym.m + step);
    setYm({ y: d.getFullYear(), m: d.getMonth() });
  };
  const canNext = monthStart(ym.y, ym.m + 1) <= monthStart(today.getFullYear(), today.getMonth() + 2); // up to next month

  const dayMarks = marks.get(picked) ?? [];
  const dayPlanned = (planned.get(picked) ?? []).filter((s) => !dayMarks.some((r) => r.sessionId === s.id));
  const pickedDate = new Date(`${picked}T12:00:00`);

  return (
    <View style={{ gap: 12 }}>
      <AttendanceSummaryRow summary={att.summary ?? fallbackSummary} />

      <Card style={styles.card}>
        <View style={styles.head}>
          <Pressable onPress={() => move(-1)} hitSlop={10} accessibilityRole="button" accessibilityLabel="Өмнөх сар" style={styles.nav}>
            <Icon icon={ChevronLeft} size={20} color="primary" />
          </Pressable>
          <Text variant="bodyBold" color="primary">{monthLabel(ym.y, ym.m)}</Text>
          <Pressable onPress={() => canNext && move(1)} hitSlop={10} accessibilityRole="button" accessibilityLabel="Дараагийн сар"
            style={[styles.nav, !canNext && { opacity: 0.3 }]} disabled={!canNext}>
            <Icon icon={ChevronRight} size={20} color="primary" />
          </Pressable>
        </View>

        <View style={styles.week}>
          {WEEKDAYS_SHORT.map((w) => (
            <Text key={w} variant="small" color="textMuted" style={styles.weekday}>{w}</Text>
          ))}
        </View>
        {weeks.map((week, i) => (
          <View key={i} style={styles.week}>
            {week.map((d, j) => {
              if (!d) return <View key={j} style={styles.cell} />;
              const k = dayKey(d);
              const status = dayStatus((marks.get(k) ?? []).map((r) => r.status));
              const tone = status ? (TONE[status] ?? OTHER) : null;
              const isPlanned = !status && planned.has(k);
              const selected = k === picked;
              return (
                <Pressable key={j} style={styles.cell} onPress={() => setPicked(k)} accessibilityRole="button"
                  accessibilityLabel={`${formatSessionDate(d.toISOString())}${tone?.label ? `, ${tone.label}` : isPlanned ? ', хичээлтэй' : ''}`}>
                  <View style={[styles.day, tone && { backgroundColor: tone.bg }, isPlanned && styles.planned,
                    k === todayKey && styles.today, selected && styles.selected]}>
                    <Text variant="captionStrong" color={tone ? tone.dot : 'text'}>{d.getDate()}</Text>
                  </View>
                  {tone && <View style={[styles.dot, { backgroundColor: tone.dot }]} />}
                </Pressable>
              );
            })}
          </View>
        ))}

        <View style={styles.legend}>
          {Object.values(TONE).map((t) => (
            <View key={t.label} style={styles.legendItem}>
              <View style={[styles.dot, { backgroundColor: t.dot }]} />
              <Text variant="small" color="textMuted">{t.label}</Text>
            </View>
          ))}
          <View style={styles.legendItem}>
            <View style={[styles.dot, styles.plannedDot]} />
            <Text variant="small" color="textMuted">Товлосон</Text>
          </View>
        </View>
        {att.loading && <ActivityIndicator color={palette.navy} style={{ marginTop: 4 }} />}
        {att.error && (
          <Pressable onPress={att.retry} accessibilityRole="button">
            <Text variant="caption" color="danger">{att.error} · Дахин оролдох</Text>
          </Pressable>
        )}
      </Card>

      <Text variant="captionStrong" color="textMuted">{formatSessionDate(pickedDate.toISOString())}</Text>
      {dayMarks.length === 0 && dayPlanned.length === 0 ? (
        <Card variant="dashed">
          <Text variant="caption" color="textMuted">Энэ өдөр хичээл байхгүй.</Text>
        </Card>
      ) : (
        <View style={{ gap: 8 }}>
          {dayMarks.map((r) => <AttendanceRow key={r.id} item={r} />)}
          {/* Planned classes in one line each: their full cards are in "Ойрын хичээлийн хуваарь" above. */}
          {dayPlanned.map((s) => (
            <View key={s.id} style={styles.plannedRow}>
              <View style={[styles.dot, styles.plannedDot]} />
              <Text variant="caption" color="text" style={{ flex: 1 }} numberOfLines={1}>
                Товлосон · {formatSessionTimeRange(s.startsAt, s.endsAt)} · {s.title || s.className}
              </Text>
            </View>
          ))}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  card: { gap: 6, paddingHorizontal: 10 },
  head: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginBottom: 4 },
  nav: { padding: 6 },
  week: { flexDirection: 'row' },
  weekday: { flex: 1, textAlign: 'center' },
  cell: { flex: 1, alignItems: 'center', paddingVertical: 3, minHeight: 46 },
  day: { width: 36, height: 36, borderRadius: radius.md, alignItems: 'center', justifyContent: 'center', borderWidth: 1.5, borderColor: 'transparent' },
  planned: { borderColor: palette.navy, borderStyle: 'dashed' },
  today: { borderColor: palette.lime },
  selected: { borderColor: palette.navy, borderStyle: 'solid' },
  dot: { width: 6, height: 6, borderRadius: 3, marginTop: 2 },
  plannedDot: { backgroundColor: 'transparent', borderWidth: 1, borderColor: palette.navy, borderStyle: 'dashed', width: 8, height: 8, borderRadius: 4 },
  plannedRow: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingHorizontal: 4 },
  legend: { flexDirection: 'row', flexWrap: 'wrap', gap: 10, justifyContent: 'center', marginTop: 6 },
  legendItem: { flexDirection: 'row', alignItems: 'center', gap: 4 },
});

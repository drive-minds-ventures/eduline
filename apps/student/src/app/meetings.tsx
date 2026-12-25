import { router } from 'expo-router';
import { Clock, Globe, MapPin, MessageCircle, Video } from 'lucide-react-native';
import { useCallback, useState } from 'react';
import { Alert, Linking, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { byDay, hhmm, partsOf, span, WEEKDAYS, WEEKDAYS_SHORT, useMyMeetings, zoneLabel, type Meeting, type Slots } from '@/features/meetings/meetings';
import { useApplicationStatus, useApplicationStatusOnFocus } from '@/features/application/status';
import { goBack } from '@/features/navigation';
import { api, ApiError } from '@/lib/api';
import { useGet } from '@/lib/useGet';
import { useSession } from '@/state/session';
import { colors, palette, radius, screen } from '@/theme';
import { Avatar, Button, Card, Screen, ScreenHeader, Text, TextField } from '@/ui';

const ERRORS: Record<string, string> = {
  slot_taken: 'Энэ цаг дөнгөж сая захиалагдсан байна. Өөр цаг сонгоно уу.',
  meeting_exists: 'Танд аль хэдийн уулзалт байна. Өөр цаг авах бол эхлээд түүнийг цуцлаарай.',
  no_consultant: 'Одоогоор аппаар цаг захиалах боломжгүй байна. Чатаар бичээрэй.',
};

const message = (e: unknown) => (e instanceof ApiError && ERRORS[e.code]) || 'Хүсэлт амжилтгүй боллоо. Дахин оролдоно уу.';

function confirm(title: string, body: string, ok: string, onOk: () => void) {
  if (Platform.OS === 'web') {
    if (window.confirm(`${title}\n${body}`)) onOk();
    return;
  }
  Alert.alert(title, body, [{ text: 'Болих', style: 'cancel' }, { text: ok, style: 'destructive', onPress: onOk }]);
}

const dayLabel = (d: Date) => `${WEEKDAYS[d.getDay()]}, ${d.getMonth() + 1}-р сарын ${d.getDate()}`;

/** Уулзалт: pick a day, then a time, and book a meeting with my consultant; or see and cancel the one I have. */
export default function MeetingsScreen() {
  const user = useSession((s) => s.user);
  useApplicationStatusOnFocus(user);
  const meetings = useMyMeetings();
  const slots = useGet<Slots>('/v1/meetings/slots');
  const reloadMeetings = meetings.reload;
  const reloadSlots = slots.reload;
  const reload = useCallback(() => {
    reloadMeetings();
    reloadSlots();
  }, [reloadMeetings, reloadSlots]);
  const [dayKey, setDayKey] = useState<string | null>(null);
  const [picked, setPicked] = useState<string | null>(null);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
      setPicked(null);
      setNote('');
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
      reload();
    }
  };
  const book = () => run(() => api('/v1/meetings', { method: 'POST', body: { startsAt: picked, note } }));
  const cancel = (id: string) =>
    confirm('Уулзалт цуцлах уу?', 'Дараа нь өөр цаг захиалж болно.', 'Цуцлах', () => void run(() => api(`/v1/meetings/${id}`, { method: 'DELETE' })));

  const next = meetings.data?.meetings[0];
  const consultant = slots.data?.consultant;
  // A consultant without an active dashboard account has no calendar to book in: the deal still says who they are.
  const status = useApplicationStatus((s) => (s.userId === user?.id ? s.data : null));
  const named = status?.linked ? status.deal.consultant?.name : undefined;
  const minutes = slots.data?.slotMinutes ?? 30;
  const days = byDay(slots.data?.slots ?? []);
  const day = days.find((d) => d.key === dayKey) ?? days[0];
  const choosing = !next && !!consultant && days.length > 0;

  const footer =
    choosing && picked ? (
      <View style={styles.footer}>
        <View style={{ flex: 1 }}>
          <Text variant="small" color="textMuted">{dayLabel(new Date(picked))}</Text>
          <Text variant="bodyLgStrong" color="primary">{span(picked, new Date(new Date(picked).getTime() + minutes * 60_000).toISOString())}</Text>
        </View>
        <Button label="Цаг захиалах" size="md" inline loading={busy} disabled={busy} onPress={book} />
      </View>
    ) : undefined;

  return (
    <Screen
      header={<ScreenHeader title="Зөвлөхтэй уулзах" onBack={() => goBack('/')} />}
      footer={footer}
      gap={20}
      onRefresh={reload}
      refreshing={meetings.refreshing || slots.refreshing}>
      {error && (
        <View style={styles.error}>
          <Text variant="caption" color="danger">{error}</Text>
        </View>
      )}

      {next ? (
        <Booked meeting={next} busy={busy} onCancel={() => cancel(next.id)} />
      ) : slots.loading || meetings.loading ? (
        <Text color="textMuted">Ачаалж байна…</Text>
      ) : slots.error ? (
        <Text color="danger">{slots.error}</Text>
      ) : !consultant && named ? (
        <Empty title={`Таны зөвлөх: ${named}`} body="Энэ зөвлөхийн цагийг аппаар захиалах боломжгүй байна. Чатаар бичээд уулзах цагаа тохироорой." chat />
      ) : !consultant ? (
        <Empty title="Зөвлөх хараахан хуваарилагдаагүй" body="Зөвлөх тань хуваарилагдмагц энд уулзах цагаа захиална. Одоо асуух зүйл байвал чатаар бичээрэй, манай баг хариулна." chat />
      ) : !days.length ? (
        <Empty title="Одоогоор сул цаг алга" body="Зөвлөхтэйгөө чатаар холбогдож тохирох цагаа асуугаарай." chat />
      ) : (
        <>
          <ConsultantRow name={consultant.name} minutes={minutes} />

          <View style={{ gap: 12 }}>
            <Text variant="bodyLgStrong">Өдөр сонгох</Text>
            <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ marginHorizontal: -screen.paddingX }} contentContainerStyle={styles.strip}>
              {days.map((d) => {
                const on = d.key === day.key;
                return (
                  <Pressable
                    key={d.key}
                    accessibilityRole="button"
                    accessibilityState={{ selected: on }}
                    accessibilityLabel={dayLabel(d.date)}
                    onPress={() => {
                      setDayKey(d.key);
                      setPicked(null);
                    }}
                    style={({ pressed }) => [styles.day, on && styles.dayOn, pressed && !on && { backgroundColor: palette.divider }]}>
                    <Text variant="small" style={{ color: on ? palette.onNavyMuted : palette.slate }}>{WEEKDAYS_SHORT[d.date.getDay()]}</Text>
                    <Text style={[styles.dayNum, { color: on ? palette.white : palette.ink }]}>{d.date.getDate()}</Text>
                    <Text variant="small" style={{ color: on ? palette.onNavyMuted : palette.slate }}>{`${d.date.getMonth() + 1}-р сар`}</Text>
                  </Pressable>
                );
              })}
            </ScrollView>
          </View>

          <View style={{ gap: 16 }}>
            <View style={styles.timesHead}>
              <Text variant="bodyLgStrong">Цаг сонгох</Text>
              <Zone />
            </View>
            {partsOf(day.times).map((part) => (
              <View key={part.label} style={{ gap: 8 }}>
                <Text variant="captionStrong" color="textMuted">{part.label}</Text>
                <View style={styles.times}>
                  {part.times.map((t) => {
                    const on = t === picked;
                    return (
                      <Pressable
                        key={t}
                        accessibilityRole="button"
                        accessibilityState={{ selected: on }}
                        onPress={() => setPicked(on ? null : t)}
                        style={({ pressed }) => [styles.time, on && styles.timeOn, pressed && !on && { backgroundColor: palette.blueSoft }]}>
                        <Text variant="captionStrong" style={{ color: on ? palette.white : palette.navy }}>{hhmm(new Date(t))}</Text>
                      </Pressable>
                    );
                  })}
                </View>
              </View>
            ))}
          </View>

          {picked && (
            <TextField label="Юуны талаар ярих вэ?" optional value={note} onChangeText={setNote} maxLength={500} multiline placeholder="Жишээ нь: визний материал" />
          )}
        </>
      )}
    </Screen>
  );
}

/** Which clock the times are in: the phone's own (a student in Seoul sees Korean time). */
function Zone() {
  return (
    <View style={styles.zone} accessibilityLabel={`Цагийг ${zoneLabel()}-аар харуулж байна`}>
      <Globe size={13} color={palette.slate} />
      <Text variant="small" color="textMuted">{zoneLabel()}</Text>
    </View>
  );
}

function ConsultantRow({ name, minutes }: { name: string; minutes: number }) {
  return (
    <View style={styles.consultant}>
      <Avatar initial={(name || 'З').slice(0, 1)} size={44} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyLgStrong">{name || 'Таны зөвлөх'}</Text>
        <View style={styles.meta}>
          <Clock size={14} color={palette.slate} />
          <Text variant="caption" color="textMuted">{`${minutes} минутын уулзалт`}</Text>
        </View>
      </View>
    </View>
  );
}

function Booked({ meeting, busy, onCancel }: { meeting: Meeting; busy: boolean; onCancel: () => void }) {
  const d = new Date(meeting.startsAt);
  return (
    <View style={{ gap: 16 }}>
      <Card padding={0} style={{ overflow: 'hidden' }}>
        <View style={styles.bookedTop}>
          <View style={styles.dateTile}>
            <Text variant="small" style={{ color: palette.navy }}>{`${d.getMonth() + 1}-р сар`}</Text>
            <Text style={[styles.dayNum, { color: palette.navy }]}>{d.getDate()}</Text>
          </View>
          <View style={{ flex: 1, gap: 2 }}>
            <Text variant="small" style={{ color: palette.onNavyMuted }}>Таны уулзалт</Text>
            <Text variant="bodyLgStrong" style={{ color: palette.white }}>{WEEKDAYS[d.getDay()]}</Text>
            <Text variant="caption" style={{ color: palette.onNavyMuted }}>{`${span(meeting.startsAt, meeting.endsAt)} · ${zoneLabel(d)}`}</Text>
          </View>
        </View>
        <View style={{ padding: 16, gap: 12 }}>
          <View style={styles.meta}>
            <Avatar initial={(meeting.consultant || 'З').slice(0, 1)} size={28} />
            <Text variant="body">{meeting.consultant || 'Таны зөвлөх'}</Text>
          </View>
          <View style={styles.meta}>
            <MapPin size={16} color={palette.slate} />
            <Text variant="caption" color="textMuted" style={{ flex: 1 }}>{meeting.location || 'Байршлыг зөвлөх тань мэдэгдэнэ'}</Text>
          </View>
          {meeting.location.startsWith('https://') && (
            <Button label="Уулзалтад нэгдэх" size="md" iconLeft={Video} onPress={() => Linking.openURL(meeting.location)} />
          )}
          {!!meeting.note && (
            <View style={styles.noteBox}>
              <Text variant="caption" color="textMuted">{meeting.note}</Text>
            </View>
          )}
        </View>
      </Card>
      <View style={{ flexDirection: 'row', gap: 12 }}>
        <Button label="Зөвлөхөд бичих" variant="outline" size="md" flex iconLeft={MessageCircle} onPress={() => router.navigate('/chat')} />
        <Button label="Цуцлах" variant="danger" size="md" flex disabled={busy} onPress={onCancel} />
      </View>
    </View>
  );
}

function Empty({ title, body, chat }: { title: string; body: string; chat?: boolean }) {
  return (
    <Card style={{ gap: 8, alignItems: 'flex-start' }}>
      <Text variant="bodyLgStrong">{title}</Text>
      <Text variant="caption" color="textMuted">{body}</Text>
      {chat && <Button label="Чатаар бичих" variant="soft" size="sm" inline iconLeft={MessageCircle} onPress={() => router.navigate('/chat')} />}
    </Card>
  );
}

const styles = StyleSheet.create({
  error: { padding: 12, borderRadius: radius.lg, backgroundColor: palette.redSoft },
  consultant: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 14, borderRadius: radius.card, backgroundColor: palette.white, borderWidth: 1, borderColor: colors.border },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  strip: { paddingHorizontal: screen.paddingX, gap: 8 },
  day: { width: 60, paddingVertical: 10, borderRadius: 16, alignItems: 'center', gap: 2, backgroundColor: palette.white, borderWidth: 1, borderColor: palette.line },
  dayOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  dayNum: { fontFamily: 'Inter_700Bold', fontSize: 20, lineHeight: 24 },
  timesHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8 },
  zone: { flexDirection: 'row', alignItems: 'center', gap: 5, paddingHorizontal: 10, paddingVertical: 4, borderRadius: 999, backgroundColor: palette.divider },
  times: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  time: { width: '31.5%', height: 44, borderRadius: 12, alignItems: 'center', justifyContent: 'center', backgroundColor: palette.white, borderWidth: 1, borderColor: palette.lineStrong },
  timeOn: { backgroundColor: palette.navy, borderColor: palette.navy },
  footer: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: screen.paddingX, paddingVertical: 12, backgroundColor: palette.white, borderTopWidth: 1, borderTopColor: palette.line },
  bookedTop: { flexDirection: 'row', alignItems: 'center', gap: 14, padding: 16, backgroundColor: palette.navy },
  dateTile: { width: 56, height: 60, borderRadius: 14, backgroundColor: palette.lime, alignItems: 'center', justifyContent: 'center' },
  noteBox: { padding: 12, borderRadius: radius.lg, backgroundColor: palette.ground },
});

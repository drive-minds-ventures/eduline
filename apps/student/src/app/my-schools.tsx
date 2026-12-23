import { router } from 'expo-router';
import { Check, ChevronDown, ChevronUp, Info, Plus, Send, X } from 'lucide-react-native';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { findUniversity, loadUniversityDetail, useUniversityDataVersion } from '@/data/universityData';
import { goBack } from '@/features/navigation';
import {
  MAX_CHOICES,
  moveChoice,
  removeChoice,
  statusLabel,
  useSchoolChoices,
  useSchoolChoicesOnFocus,
  type SchoolChoice,
} from '@/features/schoolChoices/store';
import { goToProgram, goToUniversity } from '@/features/universities/components';
import { programName } from '@/features/universities/logic';
import { useSession } from '@/state/session';
import { palette, radius } from '@/theme';
import { Button, Card, Icon, Screen, ScreenHeader, Tag, Text, type TagTone } from '@/ui';

const statusTone: Record<SchoolChoice['status'], TagTone> = { pending: 'warning', approved: 'success', declined: 'danger' };

/**
 * Миний сургуулиуд: the universities the student chose (up to five, in their order of preference) and what their
 * consultant decided on each. Approved ones are on the student's contract file and can only be changed by the
 * consultant; the rest the student may reorder or remove. When done
 * choosing they send the list to the consultant; once all are approved the journey goes on to step 3 (store.ts).
 */
export default function MySchoolsScreen() {
  const user = useSession((s) => s.user);
  useUniversityDataVersion(); // names and programmes come from the university pages as they load
  const { refresh, refreshing } = useSchoolChoicesOnFocus(user);
  const choices = useSchoolChoices((s) => s.choices);
  const loaded = useSchoolChoices((s) => s.loaded);
  const loadError = useSchoolChoices((s) => s.error);
  const saving = useSchoolChoices((s) => s.saving);
  const local = useSchoolChoices((s) => s.local);
  const submitted = useSchoolChoices((s) => s.submittedAt != null);
  const submit = useSchoolChoices((s) => s.submit);
  const [error, setError] = useState<string | null>(null);

  if (!user) return null;
  const full = choices.length >= MAX_CHOICES;
  const choosing = user.journeyStep < 3 && choices.length > 0;
  const declined = choices.some((c) => c.status === 'declined');
  const run = async (p: Promise<string | null>) => setError(await p);

  return (
    <Screen
      header={<ScreenHeader variant="compact" title="Миний сургуулиуд" subtitle={`${choices.length}/${MAX_CHOICES}`} onBack={() => goBack('/choose')} />}
      gap={16}
      onRefresh={refresh}
      refreshing={refreshing}
      footer={
        <View style={{ gap: 8 }}>
          <Button
            label={full ? `${MAX_CHOICES} сургууль сонгосон` : 'Сургууль нэмэх'}
            iconLeft={full ? undefined : Plus}
            variant={choosing ? 'outline' : undefined}
            disabled={full}
            onPress={() => router.navigate('/choose')}
          />
          {choosing && (
            <Button
              label={submitted && !declined ? 'Зөвлөхөд илгээсэн' : 'Баталгаажуулж зөвлөхөд илгээх'}
              iconLeft={submitted && !declined ? Check : Send}
              loading={saving}
              disabled={saving || submitted || declined}
              onPress={() => run(submit())}
            />
          )}
          {choosing && (submitted || declined) && (
            <Text variant="caption" color="textMuted" align="center">
              {declined
                ? 'Татгалзсан сургуулиа хасах эсвэл солиод дахин илгээнэ үү.'
                : 'Зөвлөх тань бүх сургуулийг зөвшөөрмөгц дараагийн алхам нээгдэнэ.'}
            </Text>
          )}
        </View>
      }>
      <View style={styles.note}>
        <Icon icon={Info} size={18} color="textMuted" />
        <Text variant="caption" color="textMuted" style={{ flex: 1, lineHeight: 19 }}>
          {local
            ? `Хамгийн ихдээ ${MAX_CHOICES} сургууль сонгоно. Энэ жишээ профайлын сонголт зөвхөн энэ утсанд хадгалагдана.`
            : `Хамгийн ихдээ ${MAX_CHOICES} сургууль сонгоно. Зөвлөх тань сонголт бүрийг шалгаж, зөвшөөрсөн сургуулиудыг гэрээнд тань оруулна. Эхнийх нь таны хамгийн их хүсэж буй сургууль.`}
        </Text>
      </View>

      {error && (
        <Text variant="caption" color={palette.redDeep}>
          {error}
        </Text>
      )}

      {choices.length > 0 ? (
        <Card padding={0} style={{ overflow: 'hidden' }}>
          {choices.map((c, i) => (
            <ChoiceRow
              key={c.id}
              choice={c}
              first={i === 0}
              last={i === choices.length - 1}
              busy={saving}
              unsent={choosing && !submitted}
              onMove={(by) => run(moveChoice(c.id, by))}
              onRemove={() => run(removeChoice(c.id))}
            />
          ))}
        </Card>
      ) : (
        <Card style={{ gap: 6, alignItems: 'center' }}>
          <Text variant="bodyBold" align="center">
            {!loaded ? 'Ачаалж байна…' : loadError ? 'Жагсаалтыг ачаалж чадсангүй' : 'Сургууль сонгоогүй байна'}
          </Text>
          {loaded && !loadError && (
            <Text variant="caption" color="textMuted" align="center">
              Сургууль эсвэл хөтөлбөрийн хуудаснаас «Сонгох» товчийг дарж нэмнэ.
            </Text>
          )}
          {loadError && <Button label="Дахин оролдох" variant="outline" size="sm" inline onPress={refresh} />}
        </Card>
      )}
    </Screen>
  );
}

function ChoiceRow({
  choice: c,
  first,
  last,
  busy,
  unsent,
  onMove,
  onRemove,
}: {
  choice: SchoolChoice;
  first: boolean;
  last: boolean;
  busy: boolean;
  /** Waiting for the student to send the list, not for the consultant. */
  unsent: boolean;
  onMove: (by: -1 | 1) => void;
  onRemove: () => void;
}) {
  const uni = c.pageId ? findUniversity(c.pageId) : null;
  const program = c.pageId != null && c.programIndex != null ? loadUniversityDetail(c.pageId)?.programs[c.programIndex] : undefined;
  const title = uni?.name ?? c.school.name;
  const subtitle = program ? programName(program) : (c.programName ?? 'Хөтөлбөр сонгоогүй');
  const open = () => {
    if (!c.pageId) return;
    if (c.programIndex != null) goToProgram(`${c.pageId}~${c.programIndex}`);
    else goToUniversity(c.pageId);
  };
  const locked = c.status === 'approved';
  return (
    <View style={[styles.row, !last && styles.divider]}>
      <View style={styles.rank}>
        <Text variant="bodyBold" color="primary">
          {c.rank}
        </Text>
      </View>
      <Pressable accessibilityRole="link" onPress={open} style={{ flex: 1, gap: 4 }}>
        <Text variant="bodyBold">{title}</Text>
        <Text variant="caption" color="textMuted" numberOfLines={2}>
          {subtitle}
        </Text>
        <View style={{ flexDirection: 'row' }}>
          {unsent && c.status === 'pending' ? (
            <Tag label="Илгээгээгүй" tone="neutral" size="sm" />
          ) : (
            <Tag label={statusLabel[c.status]} tone={statusTone[c.status]} size="sm" />
          )}
        </View>
        {c.status === 'declined' && c.declineReason && (
          <Text variant="caption" color={palette.redDeep}>
            {c.declineReason}
          </Text>
        )}
        {locked && (
          <Text variant="caption" color="textMuted">
            Гэрээнд тань орсон. Өөрчлөх бол зөвлөхтэйгөө холбогдоно уу.
          </Text>
        )}
      </Pressable>
      <View style={styles.actions}>
        <SmallButton icon={ChevronUp} label="Дээш" disabled={first || busy} onPress={() => onMove(-1)} />
        <SmallButton icon={ChevronDown} label="Доош" disabled={last || busy} onPress={() => onMove(1)} />
        {!locked && <SmallButton icon={X} label={`${title} хасах`} disabled={busy} onPress={onRemove} />}
      </View>
    </View>
  );
}

function SmallButton({ icon, label, disabled, onPress }: { icon: typeof X; label: string; disabled: boolean; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={onPress}
      hitSlop={6}
      style={[styles.small, disabled && { opacity: 0.3 }]}>
      <Icon icon={icon} size={18} color="primary" />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  note: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
  row: { flexDirection: 'row', gap: 12, padding: 14, alignItems: 'flex-start' },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
  rank: { width: 32, height: 32, borderRadius: radius.md, backgroundColor: palette.blueSoft, alignItems: 'center', justifyContent: 'center' },
  actions: { gap: 4, alignItems: 'center' },
  small: { width: 32, height: 28, alignItems: 'center', justifyContent: 'center' },
});

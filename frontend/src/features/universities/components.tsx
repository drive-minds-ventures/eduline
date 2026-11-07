import { router } from 'expo-router';
import { Award, BookOpen, Briefcase, ChevronRight, Cpu, Heart, Palette, Stethoscope, Users, Wrench, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';

import type { FieldOfStudy, University, UniProgram, User } from '@/data/types';
import { useUniversityUi } from '@/state/universities';
import { palette, radius } from '@/theme';
import { Button, Card, FactTile, Icon, IconTile, KeyValueRow, Tag, Text } from '@/ui';

import { isMatched, languageRequirementLabel } from './logic';

/** Soft header colour per university, stable by id. */
const tints = [palette.blueSoft, palette.greenSoft, palette.eggshell, palette.purpleSoft];
export function uniTint(id: string) {
  let h = 0;
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return tints[h % tints.length];
}

export function goToUniversity(id: string) {
  router.push({ pathname: '/universities/[id]', params: { id } });
}

export function goToProgram(id: string) {
  router.push({ pathname: '/programs/[id]', params: { id } });
}

/** "Танд тохирно" (green) or "Тэтгэлэгтэй" (white pill) shown on the card header. */
export function UniversityTopTag({ university, user }: { university: University; user: User }) {
  if (isMatched(university, user)) return <Tag label="Танд тохирно" tone="accent" />;
  if (university.hasScholarship)
    return (
      <View style={styles.whiteTag}>
        <Text variant="smallStrong" color="success">
          Тэтгэлэгтэй
        </Text>
      </View>
    );
  return <View />;
}

/** Accredited badge — only relevant (and only shown) when applying from Mongolia. */
export function AccreditedTag({ university, user }: { university: University; user: User }) {
  if (!university.accredited || user.applyFrom !== 'mn') return null;
  return <Tag label="Шилдэг магадлан итгэмжлэгдсэн" tone="primary" icon={Award} />;
}

/** Heart toggle backed by the saved list. */
export function SaveButton({ id, variant = 'circle' }: { id: string; variant?: 'circle' | 'plain' | 'square' }) {
  const saved = useUniversityUi((s) => s.saved.includes(id));
  const toggle = useUniversityUi((s) => s.toggleSaved);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={saved ? 'Хадгалснаас хасах' : 'Хадгалах'}
      accessibilityState={{ selected: saved }}
      onPress={() => toggle(id)}
      hitSlop={8}
      style={[
        variant === 'circle' && styles.saveCircle,
        variant === 'square' && styles.saveSquare,
      ]}>
      <Heart size={20} color={saved ? palette.red : palette.navy} fill={saved ? palette.red : 'transparent'} strokeWidth={2} />
    </Pressable>
  );
}

/** Compact card for the Home carousel (M11). */
export function UniversityMiniCard({ university: u, user }: { university: University; user: User }) {
  return (
    <Card padding={0} onPress={() => goToUniversity(u.id)} style={styles.mini} accessibilityLabel={u.name}>
      <View style={[styles.miniTop, { backgroundColor: uniTint(u.id) }]}>
        <UniversityTopTag university={u} user={user} />
        <SaveButton id={u.id} variant="plain" />
      </View>
      <View style={styles.body}>
        <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }} numberOfLines={1}>
          {u.name}
        </Text>
        <Text variant="caption" color="textMuted">
          {u.city} · {u.district}
        </Text>
        {u.accredited && user.applyFrom === 'mn' ? (
          <Tag label="Шилдэг магадлан итгэмжлэгдсэн" tone="primary" />
        ) : (
          <Tag label={languageRequirementLabel(u)} tone="info" />
        )}
      </View>
    </Card>
  );
}

/** Full list card (M16 / M17). */
export function UniversityCard({ university: u, user }: { university: University; user: User }) {
  return (
    <Card padding={0} style={{ overflow: 'hidden' }}>
      <Pressable accessibilityRole="button" accessibilityLabel={u.name} onPress={() => goToUniversity(u.id)}>
        <View style={[styles.cardTop, { backgroundColor: uniTint(u.id) }]}>
          <UniversityTopTag university={u} user={user} />
          <SaveButton id={u.id} />
        </View>
        <View style={[styles.cardBody, { paddingBottom: 0 }]}>
          <View style={{ gap: 4 }}>
            <Text variant="title" color="primary" style={{ fontSize: 17 }}>
              {u.name}
            </Text>
            <Text variant="caption" color="textMuted">
              {u.city} · {u.district}
            </Text>
            <View style={{ marginTop: 4 }}>
              <AccreditedTag university={u} user={user} />
            </View>
          </View>
          <View style={styles.tiles}>
            <FactTile size="sm" tint={palette.blueSoft} label="Хэлний шаардлага" value={u.topikMin != null ? `TOPIK ${u.topikMin}+` : (languageRequirementLabel(u))} />
            <FactTile size="sm" tint={palette.greenSoft} label="Тэтгэлэг" value={u.hasScholarship ? 'Бий' : 'Байхгүй'} />
            <FactTile size="sm" tint={palette.eggshell} label="Дотуур байр" value={u.hasDorm ? 'Бий' : 'Байхгүй'} />
          </View>
          <KeyValueRow label="Сургалтын төлбөр / улирал" value={u.tuitionPerTerm} strong divider={false} />
        </View>
      </Pressable>
      <View style={styles.actions}>
        <Button label="Дэлгэрэнгүй" variant="outline" size="md" flex onPress={() => goToUniversity(u.id)} />
        <Button
          label="Хөтөлбөрүүд ›"
          size="md"
          flex
          onPress={() => router.push({ pathname: '/universities/[id]', params: { id: u.id, tab: 'programs' } })}
        />
      </View>
    </Card>
  );
}

/* ───────────── Program row (M19) ───────────── */

const fieldVisual: Record<FieldOfStudy, { icon: LucideIcon; bg: string; fg: string }> = {
  business: { icon: Briefcase, bg: palette.greenSoft, fg: palette.greenText },
  social: { icon: Users, bg: palette.blueSoft, fg: palette.navy },
  it: { icon: Cpu, bg: palette.eggshell, fg: palette.eggshellText },
  engineering: { icon: Wrench, bg: palette.eggshell, fg: palette.eggshellText },
  arts: { icon: Palette, bg: palette.purpleSoft, fg: palette.purple },
  medicine: { icon: Stethoscope, bg: palette.redSoft, fg: palette.redDeep },
};

export function ProgramRow({ program: p, divider = true }: { program: UniProgram; divider?: boolean }) {
  const v = fieldVisual[p.field] ?? { icon: BookOpen, bg: palette.blueSoft, fg: palette.navy };
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={p.name}
      onPress={() => goToProgram(p.id)}
      style={({ pressed }) => [styles.programRow, divider && styles.divider, pressed && { backgroundColor: palette.ground }]}>
      <IconTile icon={v.icon} bg={v.bg} fg={v.fg} size={40} iconSize={20} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyBold" color="primary">
          {p.name}
        </Text>
        <Text variant="caption" color="textMuted">
          {p.school} · {p.languageLabel}
        </Text>
      </View>
      {p.quizMatch ? <Tag label="Тест" tone="accent" /> : <Icon icon={ChevronRight} size={18} color="textMuted" />}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  whiteTag: { backgroundColor: palette.white, borderRadius: radius.pill, height: 24, paddingHorizontal: 10, justifyContent: 'center' },
  saveCircle: { width: 36, height: 36, borderRadius: 18, backgroundColor: palette.white, alignItems: 'center', justifyContent: 'center' },
  saveSquare: { width: 44, height: 44, borderRadius: radius.lg, backgroundColor: palette.white, alignItems: 'center', justifyContent: 'center' },
  mini: { width: 220, overflow: 'hidden' },
  miniTop: { height: 90, padding: 10, flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  body: { padding: 12, gap: 6 },
  cardTop: { height: 84, padding: 12, flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  cardBody: { padding: 14, gap: 10 },
  tiles: { flexDirection: 'row', gap: 8 },
  actions: { flexDirection: 'row', gap: 10, paddingHorizontal: 14, paddingBottom: 14, paddingTop: 4 },
  programRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 12, paddingHorizontal: 14 },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
});

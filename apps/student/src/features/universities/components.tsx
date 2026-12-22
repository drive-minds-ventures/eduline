import { Image } from 'expo-image';
import { router } from 'expo-router';
import {
  BookOpen,
  Briefcase,
  Building2,
  ChevronRight,
  Cpu,
  FlaskConical,
  GraduationCap,
  Palette,
  Stethoscope,
  Users,
  UtensilsCrossed,
  type LucideIcon,
} from 'lucide-react-native';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View, type ViewStyle } from 'react-native';

import type { FieldCategory, University, UniProgram, User } from '@/data/types';
import { getUniFields, universityBanner, universityLogo } from '@/data/universityData';
import { SaveButton } from '@/features/saved/SaveButton';
import { palette, radius } from '@/theme';
import { Button, Card, FactTile, Icon, IconTile, KeyValueRow, Tag, Text } from '@/ui';

import { admission, admissionLine, isMatched, krwShort, levelLabel, programName, regionLabel, statusTone, topikShort, tuitionRange } from './logic';

/** Soft header colour per university, stable by id (shown while / if there is no banner). */
const tints = [palette.blueSoft, palette.greenSoft, palette.eggshell, palette.purpleSoft];
export function uniTint(id: string) {
  let h = 0;
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return tints[h % tints.length];
}

export function goToUniversity(id: string, tab?: string) {
  router.push({ pathname: '/universities/[id]', params: tab ? { id, tab } : { id } });
}

export function goToProgram(id: string) {
  router.push({ pathname: '/programs/[id]', params: { id } });
}

/* ───────────── Images ───────────── */

/** Campus banner (4:1 photo) with a tinted fallback; children are overlaid. */
export function UniBanner({ university: u, height, style, children }: { university: University; height: number; style?: ViewStyle; children?: ReactNode }) {
  const src = universityBanner(u.slug);
  return (
    <View style={[{ height, backgroundColor: uniTint(u.id), overflow: 'hidden' }, style]}>
      {src != null && <Image source={src} style={StyleSheet.absoluteFill} contentFit="cover" transition={150} accessible={false} />}
      {children}
    </View>
  );
}

const initials = (name: string) =>
  name
    .replace(/\(.*?\)/g, '')
    .replace(/University|of|the|National|Women's|Womans|–.*$/g, ' ')
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .map((w) => w[0])
    .join('')
    .slice(0, 3)
    .toUpperCase() || name[0];

export function UniLogo({ university: u, size = 44 }: { university: University; size?: number }) {
  const src = universityLogo(u.slug);
  return (
    <View style={[styles.logo, { width: size, height: size, borderRadius: size * 0.28 }]}>
      {src != null ? (
        <Image source={src} style={{ width: size - 8, height: size - 8 }} contentFit="contain" accessible={false} />
      ) : (
        <Text variant="smallStrong" color="primary">
          {initials(u.name)}
        </Text>
      )}
    </View>
  );
}

/* ───────────── Tags ───────────── */

export function StatusTag({ university, size }: { university: University; size?: 'sm' | 'md' }) {
  const { status } = admission(university);
  return <Tag label={admissionLine(university)} tone={statusTone[status]} size={size} />;
}

/** "Танд тохирно" when the student's TOPIK meets the requirement, else "Тэтгэлэг 100% хүртэл". */
export function UniversityTopTag({ university: u, user }: { university: University; user: User }) {
  if (isMatched(u, user)) return <Tag label="Танд тохирно" tone="accent" />;
  if (u.scholMax > 0)
    return (
      <View style={styles.whiteTag}>
        <Text variant="smallStrong" color="success">
          Тэтгэлэг {u.scholMax}% хүртэл
        </Text>
      </View>
    );
  return <View />;
}

/* ───────────── Cards ───────────── */

/** Compact card for the Home carousel (M11). */
export function UniversityMiniCard({ university: u, user }: { university: University; user: User }) {
  return (
    <Card padding={0} style={styles.mini}>
      <Pressable accessibilityRole="button" accessibilityLabel={u.name} onPress={() => goToUniversity(u.id)}>
        <UniBanner university={u} height={90} style={styles.bannerRow}>
          <UniversityTopTag university={u} user={user} />
        </UniBanner>
        <View style={styles.body}>
          <Text variant="bodyLgStrong" color="primary" style={{ fontFamily: 'Inter_700Bold' }} numberOfLines={1}>
            {u.name}
          </Text>
          <Text variant="caption" color="textMuted" numberOfLines={1}>
            {regionLabel[u.region]} · {levelLabel[u.level]}
          </Text>
          <Tag label={topikShort(u.lang)} tone="info" />
        </View>
      </Pressable>
      <View style={styles.save}>
        <SaveButton id={u.id} />
      </View>
    </Card>
  );
}

/** Full list card (M16 / M17). */
export function UniversityCard({ university: u, user }: { university: University; user: User }) {
  return (
    <Card padding={0} style={{ overflow: 'hidden' }}>
      <Pressable accessibilityRole="button" accessibilityLabel={u.name} onPress={() => goToUniversity(u.id)}>
        <UniBanner university={u} height={84} style={styles.bannerRow}>
          <UniversityTopTag university={u} user={user} />
        </UniBanner>
        <View style={styles.cardBody}>
          <View style={styles.titleRow}>
            <UniLogo university={u} />
            <View style={{ flex: 1, gap: 2 }}>
              <Text variant="title" color="primary" style={{ fontSize: 17 }}>
                {u.name}
              </Text>
              <Text variant="caption" color="textMuted" numberOfLines={1}>
                {[u.koreanName, regionLabel[u.region]].filter(Boolean).join(' · ')}
              </Text>
            </View>
          </View>
          <View style={styles.tags}>
            <StatusTag university={u} size="sm" />
            {u.womenOnly && <Tag label="Зөвхөн эмэгтэй" tone="purple" size="sm" />}
            {u.agencyFee === 0 && <Tag label="Зуучлал үнэгүй" tone="accent" size="sm" />}
          </View>
          <View style={styles.tiles}>
            <FactTile size="sm" tint={palette.blueSoft} label="Хэлний шаардлага" value={topikShort(u.lang)} />
            <FactTile size="sm" tint={palette.greenSoft} label="Тэтгэлэг" value={u.scholMax ? `${u.scholMax}% хүртэл` : '-'} />
            <FactTile size="sm" tint={palette.eggshell} label="Дотуур байр" value={u.dormMin ? krwShort(u.dormMin) : '-'} />
          </View>
          <KeyValueRow label="Сургалтын төлбөр / улирал" value={tuitionRange(u)} strong divider={false} />
        </View>
      </Pressable>
      <View style={styles.save}>
        <SaveButton id={u.id} />
      </View>
      <View style={styles.actions}>
        <Button label="Дэлгэрэнгүй" variant="outline" size="md" flex onPress={() => goToUniversity(u.id)} />
        <Button label={`Хөтөлбөр · ${u.programCount}`} size="md" flex onPress={() => goToUniversity(u.id, 'programs')} />
      </View>
    </Card>
  );
}

/* ───────────── Program row (M19) ───────────── */

const categoryVisual: Record<FieldCategory, { icon: LucideIcon; bg: string; fg: string }> = {
  eng: { icon: Cpu, bg: palette.eggshell, fg: palette.eggshellText },
  sci: { icon: FlaskConical, bg: palette.blueSoft, fg: palette.navy },
  health: { icon: Stethoscope, bg: palette.redSoft, fg: palette.redDeep },
  biz: { icon: Briefcase, bg: palette.greenSoft, fg: palette.greenText },
  soc: { icon: Users, bg: palette.blueSoft, fg: palette.navy },
  hum: { icon: BookOpen, bg: palette.purpleSoft, fg: palette.purple },
  art: { icon: Palette, bg: palette.purpleSoft, fg: palette.purple },
  arch: { icon: Building2, bg: palette.eggshell, fg: palette.eggshellText },
  edu: { icon: GraduationCap, bg: palette.greenSoft, fg: palette.greenText },
  svc: { icon: UtensilsCrossed, bg: palette.amberSoft, fg: palette.eggshellText },
  other: { icon: BookOpen, bg: palette.blueSoft, fg: palette.navy },
};

export const fieldVisual = (field?: string) => categoryVisual[(field && getUniFields()[field]?.cat) || 'other'];

export function ProgramRow({ program: p, divider = true }: { program: UniProgram; divider?: boolean }) {
  const v = fieldVisual(p.field);
  const meta = [p.college, p.track, p.tuition != null ? krwShort(p.tuition) : null].filter(Boolean).join(' · ');
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={programName(p)}
      onPress={() => goToProgram(p.id)}
      style={({ pressed }) => [styles.programRow, divider && styles.divider, pressed && { backgroundColor: palette.ground }]}>
      <IconTile icon={v.icon} bg={v.bg} fg={v.fg} size={40} iconSize={20} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant="bodyBold" color="primary">
          {programName(p)}
        </Text>
        {p.nameMn && p.nameMn !== p.name && (
          <Text variant="small" color="textMuted" numberOfLines={1}>
            {p.name}
          </Text>
        )}
        <Text variant="caption" color="textMuted" numberOfLines={2}>
          {meta}
        </Text>
      </View>
      <Icon icon={ChevronRight} size={18} color="textMuted" />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  whiteTag: { backgroundColor: palette.white, borderRadius: radius.pill, height: 24, paddingHorizontal: 10, justifyContent: 'center' },
  mini: { width: 220, overflow: 'hidden' },
  // Outside the card's Pressable: on web a button inside a button is invalid HTML. Same corner as bannerRow's padding.
  save: { position: 'absolute', top: 10, right: 10 },
  bannerRow: { padding: 10, flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  body: { padding: 12, gap: 6 },
  logo: { backgroundColor: palette.white, borderWidth: 1, borderColor: palette.line, alignItems: 'center', justifyContent: 'center', overflow: 'hidden' },
  cardBody: { padding: 14, gap: 10 },
  titleRow: { flexDirection: 'row', gap: 12, alignItems: 'center' },
  tags: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
  tiles: { flexDirection: 'row', gap: 8 },
  actions: { flexDirection: 'row', gap: 10, paddingHorizontal: 14, paddingBottom: 14, paddingTop: 4 },
  programRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 12, paddingHorizontal: 14 },
  divider: { borderBottomWidth: 1, borderBottomColor: palette.divider },
});

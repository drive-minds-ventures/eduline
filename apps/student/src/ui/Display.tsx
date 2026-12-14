import { Check, ChevronRight, type LucideIcon } from 'lucide-react-native';
import { isValidElement, type ReactNode } from 'react';
import { Image, Pressable, StyleSheet, View, type ImageSourcePropType, type ViewStyle } from 'react-native';

import { colors, mascots, palette, radius, size, type Group } from '@/theme';

import { Icon } from './Icon';
import { Text } from './Text';

const logoMark = require('@/assets/images/logo-mark.png');

/* ───────────── Tag: pill badge ───────────── */

export type TagTone =
  | 'success' // green-soft / green text — "Дууссан", "Шалгагдсан"
  | 'accent' // mascot green / navy — "Элсэлт явагдаж байна"
  | 'primary' // navy / white — "Одоо хийж байна", "Танд тохирно"
  | 'info' // blue-soft / navy — "D-4", "Шилдэг магадлан итгэмжлэгдсэн"
  | 'warning' // amber — "Дараагийнх", "Шалгаж байна"
  | 'neutral' // grey — "Түгжээтэй", "Хүлээгдэж буй"
  | 'danger' // red-soft — "Дутуу"
  | 'purple' // Phase 2, level test
  | 'onPrimary'; // green tint on navy hero

const tagTones: Record<TagTone, { bg: string; fg: string }> = {
  success: { bg: palette.greenSoft, fg: palette.greenText },
  accent: { bg: palette.lime, fg: palette.navy },
  primary: { bg: palette.navy, fg: palette.white },
  info: { bg: palette.blueSoft, fg: palette.navy },
  warning: { bg: palette.amberSoft, fg: palette.amberText },
  neutral: { bg: palette.divider, fg: palette.slate },
  danger: { bg: palette.redSoft, fg: palette.redDeep },
  purple: { bg: palette.purpleSoft, fg: palette.purple },
  onPrimary: { bg: palette.greenTint, fg: palette.greenOnNavy },
};

export function Tag({ label, tone = 'info', icon, size: s = 'md' }: { label: string; tone?: TagTone; icon?: LucideIcon; size?: 'sm' | 'md' | 'lg' }) {
  const t = tagTones[tone];
  const h = s === 'sm' ? 22 : s === 'lg' ? 26 : size.tag;
  return (
    <View style={[styles.tag, { backgroundColor: t.bg, height: h, paddingHorizontal: s === 'sm' ? 8 : 10 }]}>
      {icon && <Icon icon={icon} size={12} color={t.fg} strokeWidth={2.5} />}
      <Text variant="smallStrong" color={t.fg} style={s === 'sm' && { fontSize: 11 }} numberOfLines={1}>
        {label}
      </Text>
    </View>
  );
}

/* ───────────── Badge: count bubble / dot ───────────── */

export function CountBadge({ count, tone = 'danger' }: { count: number | string; tone?: 'danger' | 'primary' | 'accent' }) {
  const bg = tone === 'danger' ? palette.red : tone === 'accent' ? palette.lime : palette.navy;
  const fg = tone === 'accent' ? palette.navy : palette.white;
  return (
    <View style={[styles.count, { backgroundColor: bg }]}>
      <Text variant="smallStrong" color={fg} style={{ fontSize: 10, lineHeight: 12 }}>
        {count}
      </Text>
    </View>
  );
}

export function Dot({ color = palette.navy, size: d = 9 }: { color?: string; size?: number }) {
  return <View style={{ width: d, height: d, borderRadius: d / 2, backgroundColor: color }} />;
}

/* ───────────── Card ───────────── */

export type CardProps = {
  children: ReactNode;
  onPress?: () => void;
  /** default: white + 1px border · highlight: 2px navy border · dashed: locked/empty · soft: tinted, no border */
  variant?: 'default' | 'highlight' | 'dashed' | 'soft';
  /** Background for `soft` (eg. palette.eggshell). */
  tint?: string;
  padding?: number;
  radius?: number;
  style?: ViewStyle;
  accessibilityLabel?: string;
};

export function Card({ children, onPress, variant = 'default', tint, padding = 16, radius: r = radius.card, style, accessibilityLabel }: CardProps) {
  const base: ViewStyle[] = [
    { borderRadius: r, padding, backgroundColor: palette.white },
    variant === 'default' && { borderWidth: 1, borderColor: colors.border },
    variant === 'highlight' && { borderWidth: 2, borderColor: palette.navy },
    variant === 'dashed' && { borderWidth: 1.5, borderStyle: 'dashed', borderColor: palette.dotIdle, backgroundColor: 'transparent' },
    variant === 'soft' && { backgroundColor: tint ?? palette.blueSoft },
  ].filter(Boolean) as ViewStyle[];

  if (!onPress) return <View style={[...base, style]}>{children}</View>;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
      onPress={onPress}
      style={({ pressed }) => [...base, pressed && { opacity: 0.85 }, style]}>
      {children}
    </Pressable>
  );
}

/* ───────────── IconTile: rounded square with an icon ───────────── */

export function IconTile({
  icon,
  bg = palette.blueSoft,
  fg = palette.navy,
  size: d = 40,
  iconSize,
  radius: r,
}: {
  icon: LucideIcon;
  bg?: string;
  fg?: string;
  size?: number;
  iconSize?: number;
  radius?: number;
}) {
  return (
    <View style={{ width: d, height: d, borderRadius: r ?? (d >= 52 ? 16 : d >= 44 ? 12 : 10), backgroundColor: bg, alignItems: 'center', justifyContent: 'center' }}>
      <Icon icon={icon} size={iconSize ?? Math.round(d * 0.5)} color={fg} />
    </View>
  );
}

/* ───────────── ListRow / MenuRow (M45, M49, M19 program rows) ───────────── */

export type ListRowProps = {
  title: string;
  subtitle?: string;
  icon?: LucideIcon;
  /** Use an IconTile instead of a bare icon. */
  iconTile?: { bg?: string; fg?: string };
  /** Right-side text value, e.g. "Монгол". */
  value?: string;
  /** Any right-side element (Tag, CountBadge, Switch…). */
  right?: ReactNode;
  chevron?: boolean;
  onPress?: () => void;
  divider?: boolean;
  destructive?: boolean;
};

export function ListRow({ title, subtitle, icon, iconTile, value, right, chevron, onPress, divider = true, destructive }: ListRowProps) {
  /** Chevron defaults to on for pressable rows. */
  const showChevron = chevron ?? !!onPress;
  const content = (
    <>
      {icon && (iconTile ? <IconTile icon={icon} bg={iconTile.bg} fg={iconTile.fg} size={36} /> : <Icon icon={icon} size={22} color={destructive ? palette.redDeep : 'primary'} />)}
      <View style={styles.rowText}>
        <Text variant="bodyLgStrong" color={destructive ? palette.redDeep : 'text'} numberOfLines={1}>
          {title}
        </Text>
        {subtitle && (
          <Text variant="caption" color="textMuted" numberOfLines={2}>
            {subtitle}
          </Text>
        )}
      </View>
      {value && (
        <Text variant="body" color="textMuted">
          {value}
        </Text>
      )}
      {right}
      {showChevron && <Icon icon={ChevronRight} size={18} color="textMuted" />}
    </>
  );
  const style = [styles.row, divider && styles.rowDivider];
  if (!onPress) return <View style={style}>{content}</View>;
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [...style, pressed && { backgroundColor: palette.ground }]}>
      {content}
    </Pressable>
  );
}

/* ───────────── KeyValueRow (fees, receipts) ───────────── */

export function KeyValueRow({ label, value, strong, divider = true }: { label: string; value: ReactNode; strong?: boolean; divider?: boolean }) {
  return (
    <View style={[styles.kv, divider && styles.rowDivider]}>
      <Text variant="body" color="textMuted" style={{ flexShrink: 1 }}>
        {label}
      </Text>
      {!isValidElement(value) ? (
        <Text variant={strong ? 'bodyBold' : 'bodyStrong'} color={strong ? 'primary' : 'text'} align="right">
          {value}
        </Text>
      ) : (
        value
      )}
    </View>
  );
}

/* ───────────── FactTile: small label + bold value ───────────── */

export function FactTile({
  label,
  value,
  tone = 'outlined',
  tint,
  size: s = 'md',
  flex = true,
}: {
  label: string;
  value: string;
  tone?: 'outlined' | 'soft' | 'ground';
  /** Custom background (eg. palette.greenSoft) — overrides `tone`. */
  tint?: string;
  /** md: 12/14 text (detail screens) · sm: 11/13 text (list cards) */
  size?: 'sm' | 'md';
  flex?: boolean;
}) {
  return (
    <View
      style={[
        styles.fact,
        s === 'sm' && styles.factSm,
        flex && { flex: 1 },
        !tint && tone === 'outlined' && { backgroundColor: palette.white, borderWidth: 1, borderColor: colors.border },
        !tint && tone === 'soft' && { backgroundColor: palette.blueSoft },
        !tint && tone === 'ground' && { backgroundColor: palette.ground },
        tint ? { backgroundColor: tint } : null,
      ]}>
      <Text variant="small" color="textMuted" numberOfLines={1} style={s === 'sm' && { fontSize: 11, lineHeight: 14 }}>
        {label}
      </Text>
      <Text variant="bodyBold" color="primary" numberOfLines={2} style={s === 'sm' && { fontSize: 13, lineHeight: 17 }}>
        {value}
      </Text>
    </View>
  );
}

/* ───────────── CheckItem: green tick + text (included lists, rules) ───────────── */

export function CheckItem({ children, done = true }: { children: ReactNode; done?: boolean }) {
  return (
    <View style={styles.check}>
      <View style={[styles.checkDot, { backgroundColor: done ? palette.greenSoft : palette.divider }]}>
        <Icon icon={Check} size={13} color={done ? palette.greenText : palette.slate} strokeWidth={3} />
      </View>
      {/* Anything that isn't a single element (strings, numbers, "Label: {value}" arrays) must sit inside <Text> on native. */}
      <View style={{ flex: 1 }}>{isValidElement(children) ? children : <Text variant="body">{children}</Text>}</View>
    </View>
  );
}

/* ───────────── NumberBadge: numbered circle for steps / form sections ───────────── */

export function NumberBadge({ n, state = 'idle', size: d = 30 }: { n: number | string; state?: 'idle' | 'active' | 'done' | 'soft'; size?: number }) {
  const s = {
    idle: { bg: palette.white, fg: palette.slate, border: palette.dotIdle },
    active: { bg: palette.navy, fg: palette.white },
    done: { bg: palette.lime, fg: palette.navy },
    soft: { bg: palette.blueSoft, fg: palette.navy },
  }[state] as { bg: string; fg: string; border?: string };
  return (
    <View style={{ width: d, height: d, borderRadius: d / 2, backgroundColor: s.bg, borderWidth: s.border ? 2 : 0, borderColor: s.border, alignItems: 'center', justifyContent: 'center' }}>
      {state === 'done' ? (
        <Icon icon={Check} size={d * 0.47} color={palette.navy} strokeWidth={3} />
      ) : (
        <Text variant="bodyBold" color={s.fg} style={{ fontSize: d > 30 ? 14 : 13 }}>
          {n}
        </Text>
      )}
    </View>
  );
}

/* ───────────── Progress ───────────── */

/** Thin bar — upload %, form sections, quiz, match scores. */
export function ProgressBar({ value, height = 6, color = palette.forest, track = palette.line }: { value: number; height?: number; color?: string; track?: string }) {
  const pct = Math.max(0, Math.min(1, value)) * 100;
  return (
    <View
      accessibilityRole="progressbar"
      accessibilityValue={{ min: 0, max: 100, now: Math.round(pct) }}
      style={{ height, borderRadius: height / 2, backgroundColor: track, overflow: 'hidden' }}>
      <View style={{ width: `${pct}%`, height, backgroundColor: color, borderRadius: height / 2 }} />
    </View>
  );
}

/** Onboarding steps "▬▬ 1/2" (M07, M05). */
export function ProgressSegments({ total, current, showLabel = true }: { total: number; current: number; showLabel?: boolean }) {
  return (
    <View style={styles.segs} accessibilityLabel={`${current}/${total}`}>
      {Array.from({ length: total }, (_, i) => (
        <View key={i} style={[styles.seg, { backgroundColor: i < current ? palette.navy : palette.line }]} />
      ))}
      {showLabel && (
        <Text variant="caption" color="textMuted" style={{ marginLeft: 6 }}>
          {current}/{total}
        </Text>
      )}
    </View>
  );
}

/** Password strength (M02): 3 bars + label. score 0..3 */
export function PasswordStrength({ score }: { score: 0 | 1 | 2 | 3 }) {
  const labels = ['', 'Сул', 'Дунд', 'Хүчтэй'];
  const color = score <= 1 ? palette.red : palette.forest;
  const text = score <= 1 ? palette.redDeep : palette.greenText;
  return (
    <View style={styles.pw}>
      {[0, 1, 2].map((i) => (
        <View key={i} style={[styles.pwBar, { backgroundColor: i < score ? color : palette.line }]} />
      ))}
      {score > 0 && (
        <Text variant="smallStrong" color={text} style={{ marginLeft: 6, fontFamily: 'Inter_600SemiBold' }}>
          {labels[score]}
        </Text>
      )}
    </View>
  );
}

/* ───────────── Brand ───────────── */

/** Eduline logo: the brand mark + wordmark. On a dark background (`inverse`) the mark sits in a white tile. */
export function Logo({ size: s = 'md', inverse }: { size?: 'sm' | 'md' | 'lg'; inverse?: boolean }) {
  const box = { sm: 30, md: 32, lg: 36 }[s];
  const word = { sm: 18, md: 19, lg: 22 }[s];
  const mark = inverse ? box * 0.72 : box;
  return (
    <View style={styles.logo} accessibilityLabel="Eduline" accessibilityRole="image">
      <View style={{ width: box, height: box, borderRadius: box * 0.28, backgroundColor: inverse ? palette.white : undefined, alignItems: 'center', justifyContent: 'center' }}>
        <Image source={logoMark} style={{ width: mark, height: mark }} resizeMode="contain" accessibilityIgnoresInvertColors />
      </View>
      <Text variant="h4" color={inverse ? palette.white : 'primary'} style={{ fontSize: word, lineHeight: word * 1.25 }}>
        Eduline
      </Text>
    </View>
  );
}

/** Group mascot image, height-driven. */
export function Mascot({ group, height = 120, source }: { group?: Group; height?: number; source?: ImageSourcePropType }) {
  const img = source ?? mascots[group ?? 'higher'];
  return <Image source={img} style={{ height, width: height * 0.8 }} resizeMode="contain" accessibilityIgnoresInvertColors />;
}

/** Circle avatar: initial letter (advisor) or mascot (student). */
export function Avatar({ initial, group, size: d = 44, ring, bg }: { initial?: string; group?: Group; size?: number; ring?: boolean; bg?: string }) {
  const softBg = bg ?? (group ? { academy: palette.eggshell, language: palette.greenSoft, higher: palette.blueSoft }[group] : palette.blueSoft);
  return (
    <View
      style={{
        width: d,
        height: d,
        borderRadius: d / 2,
        backgroundColor: softBg,
        borderWidth: ring ? 2 : 0,
        borderColor: palette.forest,
        alignItems: 'center',
        justifyContent: group ? 'flex-end' : 'center',
        overflow: 'hidden',
      }}>
      {group ? (
        <Image source={mascots[group]} style={{ height: d * 0.86, width: d * 0.86 }} resizeMode="contain" />
      ) : (
        <Text variant="h4" color="primary" style={{ fontSize: d * 0.4, lineHeight: d * 0.5 }}>
          {initial}
        </Text>
      )}
    </View>
  );
}

/* ───────────── Layout helpers ───────────── */

/** Title + optional subtitle + right link ("Бүгд", "Дэлгэрэнгүй ›"). */
export function SectionHeader({ title, subtitle, action, onAction, variant = 'heading' }: { title: string; subtitle?: string; action?: string; onAction?: () => void; variant?: 'heading' | 'card' }) {
  return (
    <View style={styles.section}>
      <View style={{ flex: 1, gap: 2 }}>
        <Text variant={variant === 'heading' ? 'h4' : 'title'} color="primary">
          {title}
        </Text>
        {subtitle && (
          <Text variant="caption" color="textMuted">
            {subtitle}
          </Text>
        )}
      </View>
      {action && (
        <Pressable accessibilityRole="link" onPress={onAction} hitSlop={10}>
          <Text variant="captionStrong" color="link" style={{ fontFamily: 'Inter_700Bold' }}>
            {action}
          </Text>
        </Pressable>
      )}
    </View>
  );
}

/** Tinted info box (M16 visa notice, M28 encryption note). */
export function InfoBanner({ icon, kicker, title, body, tint = palette.blueSoft, fg = palette.navy }: { icon?: LucideIcon; kicker?: string; title?: string; body?: string; tint?: string; fg?: string }) {
  return (
    <View style={[styles.banner, { backgroundColor: tint }]}>
      {icon && <Icon icon={icon} size={20} color={fg} />}
      <View style={{ flex: 1, gap: 4 }}>
        {kicker && (
          <Text variant="kicker" color={fg}>
            {kicker}
          </Text>
        )}
        {title && (
          <Text variant="bodyBold" color={fg}>
            {title}
          </Text>
        )}
        {body && (
          <Text variant="caption" color="textMuted">
            {body}
          </Text>
        )}
      </View>
    </View>
  );
}

export function Divider({ inset = 0 }: { inset?: number }) {
  return <View style={{ height: 1, backgroundColor: colors.divider, marginLeft: inset }} />;
}

/** Neutral placeholder for photos not yet available ("Кампусын зураг"). */
export function ImagePlaceholder({ label, height = 200, radius: r = 0 }: { label?: string; height?: number; radius?: number }) {
  return (
    <View style={{ height, borderRadius: r, backgroundColor: palette.blueSoft, alignItems: 'center', justifyContent: 'center' }}>
      {label && (
        <Text variant="captionStrong" color={palette.blueMuted}>
          {label}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  tag: { flexDirection: 'row', alignItems: 'center', gap: 4, borderRadius: radius.pill, alignSelf: 'flex-start' },
  count: { minWidth: 16, height: 16, borderRadius: 8, paddingHorizontal: 4, alignItems: 'center', justifyContent: 'center' },
  row: { flexDirection: 'row', alignItems: 'center', gap: 14, paddingVertical: 13, paddingHorizontal: 16 },
  rowDivider: { borderBottomWidth: 1, borderBottomColor: colors.divider },
  rowText: { flex: 1, gap: 2 },
  kv: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 12, paddingVertical: 10 },
  fact: { borderRadius: radius.lg, paddingVertical: 10, paddingHorizontal: 12, gap: 2 },
  factSm: { borderRadius: radius.md, paddingVertical: 8, paddingHorizontal: 10 },
  check: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
  checkDot: { width: 22, height: 22, borderRadius: 11, alignItems: 'center', justifyContent: 'center', marginTop: -1 },
  segs: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  seg: { width: 28, height: 5, borderRadius: 3 },
  pw: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  pwBar: { flex: 1, height: 4, borderRadius: 2 },
  logo: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  section: { flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'space-between', gap: 12 },
  banner: { flexDirection: 'row', gap: 12, padding: 14, borderRadius: radius.lgCard, alignItems: 'flex-start' },
});

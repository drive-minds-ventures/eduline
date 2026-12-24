import { ArrowLeft, ChevronDown } from 'lucide-react-native';
import { useEffect, useState, type ReactNode } from 'react';
import {
  KeyboardAvoidingView,
  LayoutAnimation,
  Platform,
  Pressable,
  RefreshControl,
  ScrollView,
  StyleSheet,
  View,
  type ViewStyle,
} from 'react-native';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, palette, screen } from '@/theme';

import { Icon } from './Icon';
import { IconButton } from './IconButton';
import { Text } from './Text';

/* ───────────── Screen ───────────── */

export type ScreenProps = {
  children: ReactNode;
  /** Scroll the body (default true). */
  scroll?: boolean;
  /** Fixed header above the scroll area (eg. <ScreenHeader/>). */
  header?: ReactNode;
  /** Sticky bottom area (eg. CTA button) — rendered inside <StickyFooter/>. */
  footer?: ReactNode;
  /** Side padding: 'list' 20 (tabs, lists) · 'form' 24 (auth/forms) · 'none'. */
  padding?: 'list' | 'form' | 'none';
  /** Vertical gap between direct children. */
  gap?: number;
  background?: string;
  /** Wrap in KeyboardAvoidingView (forms). */
  keyboard?: boolean;
  /** Safe-area edges for the top. Set false when a full-bleed hero handles it. */
  safeTop?: boolean;
  /** Bottom tab bar is shown below this screen — skip bottom inset. */
  inTabs?: boolean;
  contentStyle?: ViewStyle;
  /** Pull to refresh (scrolling screens only). */
  onRefresh?: () => void;
  refreshing?: boolean;
};

export function Screen({
  children,
  scroll = true,
  header,
  footer,
  padding = 'list',
  gap = screen.sectionGap,
  background = colors.background,
  keyboard,
  safeTop = true,
  inTabs,
  contentStyle,
  onRefresh,
  refreshing = false,
}: ScreenProps) {
  // The spinner only for a pull. Shown for a reload on focus too, iOS can leave its gap above the screen after a tab switch.
  const [pulled, setPulled] = useState(false);
  useEffect(() => {
    if (!refreshing) return;
    return () => setPulled(false); // this reload ended
  }, [refreshing]);
  const pull = () => {
    setPulled(true);
    onRefresh?.();
  };
  const px = padding === 'list' ? screen.paddingX : padding === 'form' ? screen.paddingXForm : 0;
  const body: ViewStyle = { paddingHorizontal: px, gap, paddingTop: 16, paddingBottom: footer ? 16 : 32 };
  const edges = [...(safeTop ? (['top'] as const) : []), ...(!footer && !inTabs ? (['bottom'] as const) : [])];

  const inner = (
    <>
      {header}
      {scroll ? (
        <ScrollView
          style={{ flex: 1 }}
          contentContainerStyle={[body, contentStyle]}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
          refreshControl={onRefresh ? <RefreshControl refreshing={pulled && refreshing} onRefresh={pull} tintColor={colors.primary} /> : undefined}>
          {children}
        </ScrollView>
      ) : (
        <View style={[{ flex: 1 }, body, contentStyle]}>{children}</View>
      )}
      {footer && <StickyFooter padding={px || screen.paddingX}>{footer}</StickyFooter>}
    </>
  );

  return (
    <SafeAreaView edges={edges} style={{ flex: 1, backgroundColor: background }}>
      {keyboard ? (
        <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
          {inner}
        </KeyboardAvoidingView>
      ) : (
        inner
      )}
    </SafeAreaView>
  );
}

/* ───────────── ScreenHeader: back button + title (+ right action) ───────────── */

export type ScreenHeaderProps = {
  title?: string;
  subtitle?: string;
  onBack?: () => void;
  right?: ReactNode;
  /** 'compact' = 44px row with small title in the middle; 'large' = back on top, big h1 below. */
  variant?: 'compact' | 'large';
  padding?: number;
};

export function ScreenHeader({ title, subtitle, onBack, right, variant = 'compact', padding = screen.paddingX }: ScreenHeaderProps) {
  if (variant === 'large') {
    return (
      <View style={[styles.headerLarge, { paddingHorizontal: padding }]}>
        <View style={styles.headerRow}>
          {onBack ? <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={onBack} /> : <View />}
          {right}
        </View>
        {title && <Text variant="h1">{title}</Text>}
        {subtitle && (
          <Text variant="captionStrong" color="success">
            {subtitle}
          </Text>
        )}
      </View>
    );
  }
  return (
    <View style={[styles.header, { paddingHorizontal: padding }]}>
      {onBack && <IconButton icon={ArrowLeft} accessibilityLabel="Буцах" onPress={onBack} />}
      <View style={{ flex: 1, gap: 2 }}>
        {title && (
          <Text variant="h4" numberOfLines={1}>
            {title}
          </Text>
        )}
        {subtitle && (
          <Text variant="caption" color="textMuted" numberOfLines={1}>
            {subtitle}
          </Text>
        )}
      </View>
      {right}
    </View>
  );
}

/* ───────────── StickyFooter: white bar with top border + safe-area ───────────── */

export function StickyFooter({ children, padding = screen.paddingX }: { children: ReactNode; padding?: number }) {
  const insets = useSafeAreaInsets();
  return (
    <View style={[styles.footer, { paddingHorizontal: padding, paddingBottom: Math.max(insets.bottom, 16) }]}>{children}</View>
  );
}

/* ───────────── Collapsible (FAQ accordion, form sections) ───────────── */

export function Collapsible({ title, children, initiallyOpen = false, divider = true }: { title: string; children: ReactNode; initiallyOpen?: boolean; divider?: boolean }) {
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <View style={divider && styles.collDivider}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        onPress={() => {
          LayoutAnimation.configureNext(LayoutAnimation.Presets.easeInEaseOut);
          setOpen((o) => !o);
        }}
        style={styles.collHead}>
        <Text variant="bodyLgStrong" style={{ flex: 1 }}>
          {title}
        </Text>
        <View style={{ transform: [{ rotate: open ? '180deg' : '0deg' }] }}>
          <Icon icon={ChevronDown} size={20} color="textMuted" />
        </View>
      </Pressable>
      {open && <View style={styles.collBody}>{children}</View>}
    </View>
  );
}

const styles = StyleSheet.create({
  header: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingTop: 8, paddingBottom: 8, minHeight: 60 },
  headerLarge: { gap: 8, paddingTop: 8, paddingBottom: 4 },
  headerRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  footer: {
    backgroundColor: palette.white,
    borderTopWidth: 1,
    borderTopColor: colors.border,
    paddingTop: 12,
    gap: 10,
  },
  collDivider: { borderBottomWidth: 1, borderBottomColor: colors.divider },
  collHead: { flexDirection: 'row', alignItems: 'center', gap: 12, padding: 16 },
  collBody: { paddingHorizontal: 16, paddingBottom: 16 },
});

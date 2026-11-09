import { router } from 'expo-router';
import { Heart } from 'lucide-react-native';
import { Pressable, StyleSheet } from 'react-native';

import { useSaved, type SavedKind } from '@/state/saved';
import { palette, radius } from '@/theme';
import { Icon, Text } from '@/ui';

/** "♡ 2" header button on the Choose tabs (M12, M14, M16) → M48 Saved. Counts the given kinds. */
export function SavedHeaderButton({ kinds }: { kinds: SavedKind[] }) {
  const count = useSaved((s) => s.keys.filter((k) => kinds.some((kind) => k.startsWith(`${kind}:`))).length);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`Хадгалсан ${count}`}
      onPress={() => router.push('/saved')}
      style={({ pressed }) => [styles.btn, pressed && { opacity: 0.7 }]}>
      <Icon icon={Heart} size={18} color="primary" />
      <Text variant="bodyBold" color="primary">
        {count}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  btn: {
    height: 44,
    paddingHorizontal: 14,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: palette.line,
    backgroundColor: palette.white,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
  },
});

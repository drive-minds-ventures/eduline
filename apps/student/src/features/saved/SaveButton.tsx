import { Heart } from 'lucide-react-native';
import { Pressable, StyleSheet } from 'react-native';

import { useIsSaved, useSaved, type SavedKind } from '@/state/saved';
import { palette, radius } from '@/theme';

/** Heart toggle backed by the saved list (M48). `square` is the 44px header-button size. */
export function SaveButton({
  kind = 'university',
  id,
  variant = 'circle',
}: {
  kind?: SavedKind;
  id: string;
  variant?: 'circle' | 'plain' | 'square';
}) {
  const saved = useIsSaved(kind, id);
  const toggle = useSaved((s) => s.toggle);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={saved ? 'Хадгалснаас хасах' : 'Хадгалах'}
      accessibilityState={{ selected: saved }}
      onPress={() => toggle(kind, id)}
      hitSlop={8}
      style={[variant === 'circle' && styles.circle, variant === 'square' && styles.square]}>
      <Heart size={20} color={saved ? palette.red : palette.navy} fill={saved ? palette.red : 'transparent'} strokeWidth={2} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  circle: { width: 36, height: 36, borderRadius: 18, backgroundColor: palette.white, alignItems: 'center', justifyContent: 'center' },
  square: {
    width: 44,
    height: 44,
    borderRadius: radius.lg,
    backgroundColor: palette.white,
    alignItems: 'center',
    justifyContent: 'center',
  },
});

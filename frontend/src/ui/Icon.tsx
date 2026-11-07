import type { LucideIcon } from 'lucide-react-native';

import { colors, type ColorToken } from '@/theme';

export type IconProps = {
  /** A Lucide icon component, e.g. `import { Bell } from 'lucide-react-native'`. */
  icon: LucideIcon;
  size?: number;
  color?: ColorToken | (string & {});
  strokeWidth?: number;
};

/** All icons are 2px-stroke Lucide outlines, matching the mockup. Decorative by default. */
export function Icon({ icon: Glyph, size = 20, color = 'primary', strokeWidth = 2 }: IconProps) {
  const resolved = (colors as Record<string, string>)[color] ?? color;
  // SVG icons aren't focusable; labels belong on the parent control (Button / IconButton).
  // Don't pass RN-only a11y props here — on web they leak onto the <svg> DOM node.
  return <Glyph size={size} color={resolved} strokeWidth={strokeWidth} />;
}

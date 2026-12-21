import { useSession } from '@/state/session';
import { groupThemes, type Group } from '@/theme';
import { SegmentedControl } from '@/ui';

/**
 * Compact program view switcher shown only when a student is enrolled in 2+ active programs
 * (e.g. academy + language/higher). Switches local UI display without changing backend enrollment.
 */
export function ProgramSwitcher() {
  const user = useSession((s) => s.user);
  const switchProgram = useSession((s) => s.switchProgram);
  const programs = user?.programs ?? [];
  if (!user || programs.length < 2) return null;

  return (
    <SegmentedControl<Group>
      accessibilityLabel="Хөтөлбөр солих"
      options={programs.map((g) => ({ value: g, label: groupThemes[g].title }))}
      value={user.group}
      onChange={switchProgram}
    />
  );
}

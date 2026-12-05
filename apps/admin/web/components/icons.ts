// Icons by name, for presets defined in shared/presets.ts.
import {
  Users, Wallet, Globe, Mic, Hourglass, GraduationCap, FileWarning, AlarmClock, Eye, Banknote, Stamp, Plane, Sparkles,
  School, Inbox, ListFilter, ClipboardList, Landmark, PlaneLanding, Package, ChartColumn, PhoneForwarded, PackageCheck, Languages, CalendarRange, type LucideIcon,
} from 'lucide-react';

export const PRESET_ICONS: Record<string, LucideIcon> = {
  users: Users, wallet: Wallet, globe: Globe, mic: Mic, hourglass: Hourglass, 'graduation-cap': GraduationCap,
  'file-warning': FileWarning, 'alarm-clock': AlarmClock, eye: Eye, banknote: Banknote, stamp: Stamp, plane: Plane,
  sparkles: Sparkles, school: School, inbox: Inbox, 'clipboard-list': ClipboardList, landmark: Landmark, 'plane-landing': PlaneLanding,
  package: Package, 'bar-chart-3': ChartColumn, 'phone-forwarded': PhoneForwarded, 'package-check': PackageCheck, languages: Languages, 'calendar-range': CalendarRange,
};

export const presetIcon = (name?: string): LucideIcon => (name && PRESET_ICONS[name]) || ListFilter;

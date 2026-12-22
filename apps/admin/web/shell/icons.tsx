// The icons and colours a person can give their own sidebar buttons.
import type { CSSProperties } from 'react';
import {
  Anchor, Apple, Award, Banknote, BookOpen, Briefcase, Building2, Calendar, Camera, ChartColumn, Clock, Cloud, Coffee, Compass, Crown, Feather, FileText, Flag,
  Flame, Flower2, Folder, Gem, Gift, Globe, GraduationCap, Heart, House, Key, Leaf, Lightbulb, List, Mail, MapPin, MessageCircle, Moon, Mountain, Music, PawPrint,
  Phone, Pin, Plane, Rocket, Smile, Sparkles, Star, Sun, Target, Ticket, Trophy, User, Users, Wallet, Zap, type LucideIcon,
} from 'lucide-react';

export const ICONS: Record<string, LucideIcon> = {
  house: House, sun: Sun, moon: Moon, star: Star, heart: Heart, flag: Flag, target: Target, trophy: Trophy, award: Award, crown: Crown, gem: Gem, sparkles: Sparkles,
  user: User, users: Users, smile: Smile, message: MessageCircle, mail: Mail, phone: Phone, calendar: Calendar, clock: Clock, list: List, file: FileText, folder: Folder, book: BookOpen,
  school: GraduationCap, building: Building2, briefcase: Briefcase, chart: ChartColumn, wallet: Wallet, money: Banknote, ticket: Ticket, key: Key, plane: Plane, globe: Globe, map: MapPin, compass: Compass,
  mountain: Mountain, leaf: Leaf, flower: Flower2, apple: Apple, coffee: Coffee, music: Music, camera: Camera, bulb: Lightbulb, rocket: Rocket, zap: Zap, flame: Flame, cloud: Cloud,
  gift: Gift, paw: PawPrint, feather: Feather, anchor: Anchor, pin: Pin,
};
/** Hues; the page mixes each with its text colour, so they read on a light and on a dark sidebar (css/shell.css). */
export const COLOURS = ['red', 'orange', 'gold', 'green', 'teal', 'blue', 'violet', 'pink'] as const;
export const isColour = (c: unknown): c is (typeof COLOURS)[number] => (COLOURS as readonly unknown[]).includes(c);

const seg = typeof Intl !== 'undefined' && 'Segmenter' in Intl ? new Intl.Segmenter(undefined, { granularity: 'grapheme' }) : null;
/** The last emoji typed into a box, or '' when there is none. */
export function oneEmoji(s: unknown): string {
  if (typeof s !== 'string') return '';
  const all = (seg ? [...seg.segment(s)].map((x) => x.segment) : [...s]).filter((x) => /\p{Extended_Pictographic}|\p{Regional_Indicator}/u.test(x) && x.length <= 16);
  return all.at(-1) || '';
}

/** A person's icon for a button, or the usual one. */
export function ItemIcon({ icon, usual: Usual, colour, size = 18 }: { icon?: string; usual: LucideIcon; colour?: string; size?: number }) {
  const style = { '--nc': isColour(colour) ? `var(--nc-${colour})` : undefined } as CSSProperties;
  const cls = `nav-icon ${isColour(colour) ? 'nav-icon-own' : ''}`;
  const emoji = icon && !Object.hasOwn(ICONS, icon) ? oneEmoji(icon) : '';
  if (emoji) return <span className="nav-emoji" style={{ width: size, fontSize: size - 1 }} aria-hidden>{emoji}</span>;
  const I = icon && Object.hasOwn(ICONS, icon) ? ICONS[icon] : Usual;
  return <I size={size} className={cls} style={style} aria-hidden />;
}

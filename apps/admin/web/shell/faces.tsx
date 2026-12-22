// Avatars: a photo, an emoji or one of eight drawn faces, with a ring. Colleagues' come from GET /faces.
import type { CSSProperties, ReactNode } from 'react';
import { useFaces, type Face } from '../prefs/faces';
import { photoUrl } from '../prefs/photos';
import { usePrefs } from '../prefs/store';
import { oneEmoji } from './icons';

const eyes = (y = 21, gap = 6.5, r = 1.9) => <><circle cx={20 - gap} cy={y} r={r} fill="#241d1a" /><circle cx={20 + gap} cy={y} r={r} fill="#241d1a" /><circle cx={20 - gap + 0.7} cy={y - 0.7} r={0.6} fill="#fff" /><circle cx={20 + gap + 0.7} cy={y - 0.7} r={0.6} fill="#fff" /></>;
const smile = (y: number) => <path d={`M16.8 ${y}q1.6 2 3.2 0q1.6 2 3.2 0`} fill="none" stroke="#241d1a" strokeWidth="1.2" strokeLinecap="round" />;
const blush = (y = 25.5) => <><ellipse cx="10.6" cy={y} rx="2.4" ry="1.5" fill="#ff8f8f" opacity=".55" /><ellipse cx="29.4" cy={y} rx="2.4" ry="1.5" fill="#ff8f8f" opacity=".55" /></>;
const nose = (y: number, c = '#241d1a') => <path d={`M18.2 ${y}h3.6l-1.8 2z`} fill={c} stroke={c} strokeWidth=".8" strokeLinejoin="round" />;

export const FACES: Record<string, { bg: string; art: ReactNode }> = {
  fox: { bg: '#ffe0c2', art: <><path d="M7 7l10 7-8 8zM33 7l-10 7 8 8z" fill="#e8722c" /><path d="M9.5 10.5l5 3.6-4 3.8zM30.5 10.5l-5 3.6 4 3.8z" fill="#5b2c16" /><path d="M20 11c9 0 13 5 12.5 11C32 28 25 34 20 34S8 28 7.5 22C7 16 11 11 20 11z" fill="#f0843c" /><path d="M20 34c-5 0-11.5-5-12.4-11 4 .5 8 1.5 12.4 5.5 4.4-4 8.4-5 12.4-5.5C31.5 29 25 34 20 34z" fill="#fff6ec" />{eyes(21)}{nose(27.5)}{smile(30.5)}</> },
  panda: { bg: '#d6efdc', art: <><circle cx="9.5" cy="11.5" r="5" fill="#2b2a2e" /><circle cx="30.5" cy="11.5" r="5" fill="#2b2a2e" /><ellipse cx="20" cy="22" rx="13.5" ry="12.5" fill="#fff" /><ellipse cx="13.5" cy="21.5" rx="4" ry="4.8" fill="#2b2a2e" transform="rotate(18 13.5 21.5)" /><ellipse cx="26.5" cy="21.5" rx="4" ry="4.8" fill="#2b2a2e" transform="rotate(-18 26.5 21.5)" /><circle cx="14" cy="21" r="1.7" fill="#fff" /><circle cx="26" cy="21" r="1.7" fill="#fff" />{nose(25.5)}{smile(29)}{blush(27.5)}</> },
  bear: { bg: '#dbe7fb', art: <><circle cx="10" cy="12" r="5" fill="#8a5a3b" /><circle cx="30" cy="12" r="5" fill="#8a5a3b" /><circle cx="10" cy="12" r="2.5" fill="#d9a77f" /><circle cx="30" cy="12" r="2.5" fill="#d9a77f" /><ellipse cx="20" cy="22" rx="13" ry="12" fill="#a06c48" /><ellipse cx="20" cy="27" rx="6" ry="5" fill="#ecd0b4" />{eyes(20)}{nose(24.5)}{smile(28.5)}</> },
  bunny: { bg: '#fbdfe8', art: <><ellipse cx="14" cy="9" rx="3.6" ry="8.5" fill="#fff" transform="rotate(-8 14 9)" /><ellipse cx="26" cy="9" rx="3.6" ry="8.5" fill="#fff" transform="rotate(8 26 9)" /><ellipse cx="14" cy="9.5" rx="1.7" ry="6" fill="#f7b3c6" transform="rotate(-8 14 9.5)" /><ellipse cx="26" cy="9.5" rx="1.7" ry="6" fill="#f7b3c6" transform="rotate(8 26 9.5)" /><ellipse cx="20" cy="24" rx="12.5" ry="11" fill="#fff" />{eyes(22.5)}{nose(26, '#ea7f9d')}{smile(29.5)}{blush(27)}</> },
  tiger: { bg: '#d5f0ee', art: <><circle cx="10" cy="11.5" r="4.6" fill="#f2a035" /><circle cx="30" cy="11.5" r="4.6" fill="#f2a035" /><circle cx="10" cy="11.5" r="2.2" fill="#fff1dc" /><circle cx="30" cy="11.5" r="2.2" fill="#fff1dc" /><ellipse cx="20" cy="22" rx="13" ry="12" fill="#f7b04a" /><path d="M20 10.5v5M16 11.3l1 4M24 11.3l-1 4M7.5 20l4 .8M7.3 24l4-.3M32.5 20l-4 .8M32.7 24l-4-.3" stroke="#3a2416" strokeWidth="1.7" strokeLinecap="round" /><ellipse cx="20" cy="27.5" rx="6.5" ry="4.8" fill="#fff6e8" />{eyes(20.5)}{nose(25, '#c2564b')}{smile(28.8)}</> },
  owl: { bg: '#e7defa', art: <><path d="M8 8l7 5h10l7-5-1 10H9z" fill="#7b5b45" /><ellipse cx="20" cy="22.5" rx="12.5" ry="12" fill="#92705a" /><ellipse cx="20" cy="29" rx="7" ry="5.5" fill="#dcc3a6" /><circle cx="14.3" cy="20" r="5.6" fill="#fff4dc" /><circle cx="25.7" cy="20" r="5.6" fill="#fff4dc" /><circle cx="14.9" cy="20.3" r="2.7" fill="#241d1a" /><circle cx="25.1" cy="20.3" r="2.7" fill="#241d1a" /><circle cx="15.8" cy="19.3" r=".9" fill="#fff" /><circle cx="26" cy="19.3" r=".9" fill="#fff" /><path d="M18 23h4l-2 4z" fill="#f2a035" /></> },
  cat: { bg: '#fdeec0', art: <><path d="M8.5 6.5l8 6-7 6.5zM31.5 6.5l-8 6 7 6.5z" fill="#6f7482" /><path d="M10.3 10l4 3-3.3 3.3zM29.7 10l-4 3 3.3 3.3z" fill="#f3b6c2" /><ellipse cx="20" cy="22" rx="12.8" ry="11.8" fill="#8a90a0" /><ellipse cx="20" cy="27.5" rx="5.5" ry="4" fill="#eceef3" />{eyes(21)}{nose(25, '#e58a9b')}{smile(28.3)}<path d="M4.5 24l5 .8M4.8 28l4.8-.8M35.5 24l-5 .8M35.2 28l-4.8-.8" stroke="#5d6270" strokeWidth=".9" strokeLinecap="round" /></> },
  camel: { bg: '#cfe6fa', art: <><path d="M13 9c2-5 12-5 14 0l-1.5 6h-11z" fill="#8a5a2b" /><ellipse cx="8.5" cy="16" rx="3.8" ry="2.3" fill="#c98f52" transform="rotate(-28 8.5 16)" /><ellipse cx="31.5" cy="16" rx="3.8" ry="2.3" fill="#c98f52" transform="rotate(28 31.5 16)" /><path d="M11 18c0-6 4-8.5 9-8.5s9 2.5 9 8.5c0 5 1.5 6 1.5 10S26 35 20 35s-10.5-3-10.5-7S11 23 11 18z" fill="#d9a263" /><ellipse cx="20" cy="29" rx="8.5" ry="5.3" fill="#efcf9f" />{eyes(19, 5.5)}<path d="M13 16.5q1.5-1.2 3 0M24 16.5q1.5-1.2 3 0" fill="none" stroke="#6b431d" strokeWidth="1.1" strokeLinecap="round" /><circle cx="17" cy="27.5" r=".9" fill="#6b431d" /><circle cx="23" cy="27.5" r=".9" fill="#6b431d" />{smile(30.8)}</> },
};
export const RINGS = ['#e4572e', '#f2a900', '#2e9e5b', '#1295a8', '#2f6fdb', '#8456d8', '#d9488b'];

type Shown = NonNullable<Face['avatar']>;
/** An avatar that can be drawn, or null (someone's odd or old setting shows their initials instead). */
export function goodAvatar(a: unknown): Shown | null {
  const x = a as Shown | null | undefined;
  if (!x || typeof x !== 'object' || typeof x.value !== 'string') return null;
  if (x.kind === 'face') return Object.hasOwn(FACES, x.value) ? x : null;
  if (x.kind === 'emoji') return oneEmoji(x.value) ? x : null;
  return x.kind === 'photo' && /^[0-9a-f-]{36}$/i.test(x.value) ? x : null;
}
export function AvatarArt({ avatar: a, size }: { avatar: Shown; size: number }) {
  const ring = a.ring && /^#[0-9a-f]{6}$/i.test(a.ring) ? a.ring : undefined;
  const style: CSSProperties = { width: size, height: size, ...(ring ? { boxShadow: `0 0 0 ${size > 34 ? 2.5 : 2}px ${ring}` } : {}) };
  if (a.kind === 'photo') return <span className="avatar avatar-own" style={style} aria-hidden><img src={photoUrl(a.value)} alt="" onError={(e) => { e.currentTarget.style.visibility = 'hidden'; }} /></span>;
  if (a.kind === 'emoji') return <span className="avatar avatar-own avatar-emoji" style={{ ...style, fontSize: size * 0.58 }} aria-hidden>{oneEmoji(a.value)}</span>;
  return <span className="avatar avatar-own" style={{ ...style, background: FACES[a.value].bg }} aria-hidden><svg viewBox="0 0 40 40">{FACES[a.value].art}</svg></span>;
}

const plain = (n: string) => n.trim().replace(/\s+/g, ' ').toLowerCase();
/** Whose face: a Bitrix24 user (number), an account (string), or a name that exactly one colleague has (true). */
export function faceOf(faces: Face[] | undefined, staff: number | string | true, name: string): Face | undefined {
  if (!faces || !staff) return undefined;
  if (typeof staff === 'number') return faces.find((f) => f.bitrixUserId === staff);
  if (typeof staff === 'string') return faces.find((f) => f.accountId === staff);
  const same = faces.filter((f) => plain(f.name) === plain(name));
  return same.length === 1 ? same[0] : undefined;
}
export function StaffAvatar({ staff, name, size, usual }: { staff: number | string | true; name: string; size: number; usual: ReactNode }) {
  const a = goodAvatar(faceOf(useFaces().data, staff, name)?.avatar);
  return a ? <AvatarArt avatar={a} size={size} /> : usual;
}
/** The signed-in person's own, at once after they change it. */
export function MyAvatar({ usual, size }: { usual: ReactNode; size: number }) {
  const a = goodAvatar(usePrefs('me')[0].avatar);
  return a ? <AvatarArt avatar={a} size={size} /> : usual;
}

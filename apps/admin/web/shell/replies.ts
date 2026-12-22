import type { SavedReply } from '../prefs/alerts';
import { firstName } from '../lib';

export const MAX_REPLIES = 40;
export const cleanReplies = (v: unknown): SavedReply[] => (Array.isArray(v) ? v : []).filter((r) => r && typeof r.id === 'string' && typeof r.text === 'string').slice(0, MAX_REPLIES);
/** The reply with the student's first name in it. Without a name the gap closes: "Hello {name}!" is "Hello!". */
export function fillReply(text: string, name: string | undefined) {
  const n = name ? firstName(name.trim()) : '';
  return n ? text.replaceAll('{name}', n) : text.replace(/[ ,]*\{name\}/g, '').trim();
}

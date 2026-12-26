// Facebook and Instagram chats (backend modules/social): the calls, and the small rules their screens go by.
import { useQuery } from '@tanstack/react-query';
import type { SocialMessage, SocialPages, SocialThread, SocialThreadLine } from '@eduline/api';
import { api } from './api';
import { goPath } from './backend';

export const FILE_KINDS = ['application/pdf', 'image/jpeg', 'image/png', 'image/gif'];
const MB = 1024 * 1024;

/** Why a file can't go, before it is uploaded; null when it can. Instagram takes smaller pictures. */
export function fileProblem(file: { type: string; size: number }, channel: string): 'fileKind' | 'fileBig' | null {
  if (!FILE_KINDS.includes(file.type)) return 'fileKind';
  return file.size > (channel === 'instagram' && file.type !== 'application/pdf' ? 8 : 10) * MB ? 'fileBig' : null;
}

/** How much of a message is over the limit; Instagram counts bytes, and a Mongolian or Korean letter is two or three. */
export function overLimit(text: string, reply: Pick<SocialThread['reply'], 'maxText' | 'inBytes'>): number {
  const size = reply.inBytes ? new TextEncoder().encode(text.trim()).length : [...text.trim()].length;
  return Math.max(0, size - reply.maxText);
}

/** The time left to answer, in the largest whole unit; null when it is over. */
export function timeLeft(until: string | null, now: number): { unit: 'day' | 'hour' | 'min'; n: number } | null {
  const min = until ? Math.floor((Date.parse(until) - now) / 60_000) : 0;
  if (min <= 0) return null;
  if (min >= 48 * 60) return { unit: 'day', n: Math.floor(min / (24 * 60)) };
  return min >= 60 ? { unit: 'hour', n: Math.floor(min / 60) } : { unit: 'min', n: min };
}

/** Facebook has one name; ours has two. "Бат Болор" → last name Бат, first name Болор; one word is the first name. */
export function splitName(name: string): { lastName: string; firstName: string } {
  const words = name.replace(/^@.*/, '').trim().split(/\s+/).filter(Boolean);
  return words.length < 2 ? { lastName: '', firstName: words[0] || '' } : { lastName: words[0], firstName: words.slice(1).join(' ') };
}

export const newClientId = () => `${Date.now()}-${Math.random().toString(36).slice(2)}`;

export const fileHref = (thread: number, id: string) => goPath(`/api/social/threads/${thread}/files/${id}`);

export function sendSocial(thread: number, body: string, file: File | undefined, clientMessageId: string) {
  if (!file) return api.post<SocialMessage>(`/api/social/threads/${thread}/messages`, { body, clientMessageId });
  const form = new FormData();
  form.append('clientMessageId', clientMessageId);
  form.append('file', file);
  return api.post<SocialMessage>(`/api/social/threads/${thread}/messages`, form);
}

export const useSocialThread = (id: number, enabled = true) => useQuery({
  enabled, queryKey: ['social', 'thread', id], queryFn: () => api.get<SocialThread>(`/api/social/threads/${id}`), refetchInterval: 5_000,
});

/** Without contact: the chats of the person's own students. */
export const useSocialThreads = (enabled: boolean, contact?: number | null) => useQuery({
  queryKey: ['social', 'threads', contact || 0], enabled, retry: false, refetchInterval: 30_000,
  queryFn: () => api.get<{ items: SocialThreadLine[] }>(`/api/social/threads${contact ? `?contact=${contact}` : ''}`),
});

export const useSocialPages = () => useQuery({ queryKey: ['social', 'pages'], queryFn: () => api.get<SocialPages>('/api/social/pages'), refetchInterval: 60_000 });

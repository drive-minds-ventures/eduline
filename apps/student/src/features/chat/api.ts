import type { paths, StudentChatMessage } from '@eduline/api';

import { api } from '@/lib/api';
export { chatSocketConnection } from '@/lib/api';

type MessagePage = paths['/v1/chat/messages']['get']['responses'][200]['content']['application/json'];

export const messagePageSize = 30;

/** A student in two programs has a chat per program. undefined = the main program's (as before the switcher). */
export type ChatProgram = string | undefined;

/** The chat with the KT agent (the KT screen's), which every student has next to their consultant's. */
export const KT_CHAT = 'kt';

/** `?program=…` (with its separator) for a chat route, or nothing for the main program's chat. */
export function programQuery(program: ChatProgram, sep: '?' | '&' = '?') {
  return program ? `${sep}program=${encodeURIComponent(program)}` : '';
}

export async function getChatMessages(program: ChatProgram, before?: number) {
  const query = new URLSearchParams({ limit: String(messagePageSize) });
  if (before !== undefined) query.set('cursor', String(before));
  if (program) query.set('program', program);
  return (await api<MessagePage>(`/v1/chat/messages?${query}`)).items;
}

export function sendChatMessage(program: ChatProgram, body: string, clientMessageId?: string) {
  return api<StudentChatMessage>(`/v1/chat/messages${programQuery(program)}`, { method: 'POST', body: { body, clientMessageId } });
}

export function sendChatAttachment(program: ChatProgram, body: FormData) {
  return api<StudentChatMessage>(`/v1/chat/attachments${programQuery(program)}`, { method: 'POST', body });
}

export function getChatAttachmentURL(program: ChatProgram, id: string) {
  return api<{ url: string }>(`/v1/chat/attachments/${encodeURIComponent(id)}${programQuery(program)}`);
}

import type { paths, StudentChatMessage } from '@eduline/api';

import { api } from '@/lib/api';
export { chatSocketConnection } from '@/lib/api';

type MessagePage = paths['/v1/chat/messages']['get']['responses'][200]['content']['application/json'];

export const messagePageSize = 30;

export async function getChatMessages(before?: number) {
  const query = new URLSearchParams({ limit: String(messagePageSize) });
  if (before !== undefined) query.set('cursor', String(before));
  return (await api<MessagePage>(`/v1/chat/messages?${query}`)).items;
}

export function sendChatMessage(body: string, clientMessageId?: string) {
  return api<StudentChatMessage>('/v1/chat/messages', { method: 'POST', body: { body, clientMessageId } });
}

export function sendChatAttachment(body: FormData) {
  return api<StudentChatMessage>('/v1/chat/attachments', { method: 'POST', body });
}

export function getChatAttachmentURL(id: string) {
  return api<{ url: string }>(`/v1/chat/attachments/${encodeURIComponent(id)}`);
}

import { useEffect, useState } from 'react';
import { goPath } from './backend';
import { useQueryClient } from '@tanstack/react-query';

/** Live chat updates from the Go API's WebSocket (same origin, so the sign-in cookie goes along). */
export function useChatSocket(conversationId: string | null, recordType?: number, recordId?: number, kt = false) {
  const client = useQueryClient();
  const [connectedId, setConnectedId] = useState<string | null>(null);

  useEffect(() => {
    if (!conversationId) return;
    const id = conversationId;
    let stopped = false;
    let socket: WebSocket | undefined;
    let timer: number | undefined;
    let delay = 1000;
    const refresh = () => {
      if (kt) { // the KT agents' inbox (screens/KtChat.tsx)
        void client.invalidateQueries({ queryKey: ['kt', 'chat', conversationId] });
        void client.invalidateQueries({ queryKey: ['kt', 'chats'] });
        void client.invalidateQueries({ queryKey: ['kt', 'me'] });
        return;
      }
      void client.invalidateQueries({ queryKey: ['app', 'msgs', conversationId] });
      void client.invalidateQueries({ queryKey: ['app', 'convs'] });
      if (recordType !== undefined && recordId !== undefined) {
        void client.invalidateQueries({ queryKey: ['app', 'cardmsgs', recordType, recordId] });
      }
    };

    function connect() {
      const path = kt ? `/admin/v1/kt/chats/${encodeURIComponent(id)}/ws` : recordType !== undefined && recordId !== undefined
        ? goPath(`/api/app/record/${recordType}/${recordId}/ws`)
        : `/admin/v1/chat/ws?conversationId=${encodeURIComponent(id)}`;
      const url = new URL(path, window.location.href);
      url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
      socket = new WebSocket(url);
      socket.onopen = () => {
        if (stopped) return;
        setConnectedId(conversationId);
        delay = 1000;
        refresh(); // Catch up after reconnect, including messages saved during the handshake.
      };
      socket.onmessage = () => { if (!stopped) refresh(); };
      socket.onclose = () => {
        if (stopped) return;
        setConnectedId(null);
        timer = window.setTimeout(connect, delay);
        delay = Math.min(delay * 2, 30_000);
      };
      socket.onerror = () => socket?.close();
    }

    connect();
    return () => {
      stopped = true;
      setConnectedId(null);
      window.clearTimeout(timer);
      socket?.close();
    };
  }, [client, conversationId, recordType, recordId, kt]);

  return !!conversationId && connectedId === conversationId;
}

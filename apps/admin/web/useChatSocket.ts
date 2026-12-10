import { useEffect, useState } from 'react';
import { GO, goPath } from './backend';
import { useQueryClient } from '@tanstack/react-query';

/** The same-origin Worker handles dashboard auth and the upstream Go connection. */
export function useChatSocket(conversationId: string | null, recordType?: number, recordId?: number) {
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
      void client.invalidateQueries({ queryKey: ['app', 'msgs', conversationId] });
      void client.invalidateQueries({ queryKey: ['app', 'convs'] });
      if (recordType !== undefined && recordId !== undefined) {
        void client.invalidateQueries({ queryKey: ['app', 'cardmsgs', recordType, recordId] });
      }
    };

    function connect() {
      const path = recordType !== undefined && recordId !== undefined
        ? `/api/app/record/${recordType}/${recordId}/ws`
        : `/api/app/conversations/${encodeURIComponent(id)}/ws`;
      const goSocket = recordType !== undefined && recordId !== undefined ? goPath(path) : `/admin/v1/chat/ws?conversationId=${encodeURIComponent(id)}`;
      const url = new URL(GO ? goSocket : path, window.location.href);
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
  }, [client, conversationId, recordType, recordId]);

  return !!conversationId && connectedId === conversationId;
}

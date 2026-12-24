import type { StudentChatMessage } from '@eduline/api';
import { useFocusEffect } from 'expo-router';
import { useCallback, useRef, useState } from 'react';

import { useNotifications } from '@/features/notifications/notifications';

import { KT_CHAT, chatSocketConnection, getChatMessages, messagePageSize, sendChatAttachment, sendChatMessage, type ChatProgram } from './api';

/** The chat of one program (the screen is keyed by it, so switching programs starts a fresh thread). */
export function useChat(program: ChatProgram) {
  const [messages, setMessages] = useState<StudentChatMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const [live, setLive] = useState(false);
  const [hasOlder, setHasOlder] = useState(false);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const syncedThrough = useRef(0);
  const readingOlder = useRef(false);
  const initialized = useRef(false);

  const merge = useCallback((items: StudentChatMessage[]) => {
    if (!items.length) return;
    setMessages((previous) => {
      const byId = new Map(previous.map((item) => [item.id, item]));
      for (const item of items) byId.set(item.id, item);
      return [...byId.values()].sort((a, b) => b.id - a.id);
    });
  }, []);

  const sync = useCallback(async (active: () => boolean) => {
    const latest = syncedThrough.current;
    let upperBound = latest;
    let before: number | undefined;
    try {
      do {
        const items = await getChatMessages(program, before);
        if (!active()) return;
        if (before === undefined && items[0]) upperBound = Math.max(upperBound, items[0].id);
        merge(items);
        before = items.at(-1)?.id;
        if (!initialized.current) setHasOlder(items.length === messagePageSize);
        initialized.current = true;
        if (!latest || items.length < messagePageSize || before === undefined || before <= latest) break;
      } while (true);
      syncedThrough.current = Math.max(syncedThrough.current, upperBound);
      setError(false);
    } catch {
      if (active()) setError(true);
    } finally {
      if (active()) setLoading(false);
    }
  }, [merge, program]);

  useFocusEffect(useCallback(() => {
    let active = true;
    let socket: WebSocket | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let delay = 1000;

    // The KT chat has its own badge (the KT screen's) and its messages are in the inbox; the tab's is the consultant's.
    const kt = program === KT_CHAT;
    const seen = () => {
      const notes = useNotifications.getState();
      if (kt) notes.ktChatRead();
      else notes.chatRead();
    };

    const reconnect = () => {
      if (!active) return;
      setLive(false);
      retry = setTimeout(() => { void connect(); }, delay);
      delay = Math.min(delay * 2, 15_000);
    };

    async function connect() {
      try {
        const { url, protocols } = await chatSocketConnection(program);
        if (!active) return;
        socket = new WebSocket(url, protocols);
        socket.onopen = () => {
          if (!active) return;
          delay = 1000;
          setLive(true);
          void sync(() => active);
        };
        socket.onmessage = (event) => {
          if (!active || typeof event.data !== 'string') return;
          try {
            const payload = JSON.parse(event.data);
            if (payload.type === 'message' && Number.isSafeInteger(payload.message?.id)) {
              merge([payload.message]);
              if (!payload.message.fromStudent) seen(); // seen as it arrives
            }
          } catch {
            // Ignore an unreadable event. Reconnection also refreshes stored messages.
          }
        };
        socket.onclose = reconnect;
        socket.onerror = () => socket?.close();
      } catch {
        reconnect();
      }
    }

    // On screen: its messages are read (fetching the newest page marks them on the server) and its pushes are quiet.
    const notes = useNotifications.getState();
    const setOpen = kt ? notes.setKtChatOpen : notes.setChatOpen;
    setOpen(true);
    void sync(() => active).then(() => { if (active) seen(); });
    void connect();
    const refresh = setInterval(() => { void sync(() => active); }, 60_000);
    return () => {
      active = false;
      setOpen(false);
      clearTimeout(retry);
      clearInterval(refresh);
      socket?.close();
    };
  }, [merge, sync, program]));

  async function loadOlder() {
    const before = messages.at(-1)?.id;
    if (!hasOlder || before === undefined || readingOlder.current) return;
    readingOlder.current = true;
    setLoadingOlder(true);
    try {
      const items = await getChatMessages(program, before);
      merge(items);
      setHasOlder(items.length === messagePageSize);
      setError(false);
    } catch {
      setError(true);
    } finally {
      readingOlder.current = false;
      setLoadingOlder(false);
    }
  }

  async function send(body: string | FormData, clientMessageId?: string) {
    merge([await (typeof body === 'string' ? sendChatMessage(program, body, clientMessageId) : sendChatAttachment(program, body))]);
  }

  return { messages, loading, error, live, hasOlder, loadingOlder, loadOlder, send, retry: () => sync(() => true) };
}

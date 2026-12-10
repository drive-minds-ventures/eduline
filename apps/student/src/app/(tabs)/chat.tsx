import { ChatThread } from '@/features/chat/ChatThread';
import { useSession } from '@/state/session';

/** M30 — Зөвлөхтэй чат. */
export default function ChatScreen() {
  const accountId = useSession((state) => state.user?.id);
  return accountId ? <ChatThread key={accountId} accountId={accountId} /> : null;
}

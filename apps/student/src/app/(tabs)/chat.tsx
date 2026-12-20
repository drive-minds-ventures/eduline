import { ChatThread } from '@/features/chat/ChatThread';
import { useSession } from '@/state/session';

/** M30 — Зөвлөхтэй чат. */
export default function ChatScreen() {
  const accountId = useSession((state) => state.user?.id);
  return accountId ? <ChatThread key={accountId} accountId={accountId} /> : null;
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

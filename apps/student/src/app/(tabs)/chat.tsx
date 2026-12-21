import { ChatThread } from '@/features/chat/ChatThread';
import { useSession } from '@/state/session';

/** M30 — Зөвлөхтэй чат. */
export default function ChatScreen() {
  const accountId = useSession((state) => state.user?.id);
  // A student in two programs has a chat per program: the one of the program they are looking at.
  const program = useSession((state) => ((state.user?.programs?.length ?? 0) > 1 ? state.user?.group : undefined));
  return accountId ? <ChatThread key={`${accountId}:${program ?? ''}`} accountId={accountId} program={program} /> : null;
}

// A crash here shows "try again" instead of a blank screen (features/appUpdate/ScreenError).
export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

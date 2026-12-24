import { ChatThread } from '@/features/chat/ChatThread';
import { KT_CHAT } from '@/features/chat/api';
import { useSession } from '@/state/session';

/** The student's chat with the KT agent, opened from the KT screen and from the agent's pushes. */
export default function KtChatScreen() {
  const accountId = useSession((state) => state.user?.id);
  return accountId ? <ChatThread key={accountId} accountId={accountId} program={KT_CHAT} /> : null;
}

export { ScreenError as ErrorBoundary } from '@/features/appUpdate/ScreenError';

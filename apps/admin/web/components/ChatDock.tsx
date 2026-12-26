// The chat bubble in the bottom right corner: the staff's own chat and the chats with students, on every page.
import { NavLink } from 'react-router';
import { MessagesSquare } from 'lucide-react';
import type { Me } from '../lib';
import { useTeamChatUnread } from '../teamChat';
import { useTeamChatT } from '../teamChatText';
import { countLabel, useUnreadChats } from './AppPanel';

export function ChatDock({ me, studentInbox }: { me: Me; studentInbox: boolean }) {
  const tc = useTeamChatT();
  const n = useTeamChatUnread(!me.persona.viewAs) + useUnreadChats(studentInbox);
  return <NavLink className="chat-fab" to="/team-chat" aria-label={tc.nav} data-tour="teamchat"><MessagesSquare size={22} />{n > 0 && <span className="nav-count">{countLabel(n)}</span>}</NavLink>;
}

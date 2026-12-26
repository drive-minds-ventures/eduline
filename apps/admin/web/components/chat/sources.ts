// Which kinds of chats a person has: the messenger's tabs.
import { useQuery } from '@tanstack/react-query';
import type { AppConversation, Page } from '../../../shared/appapi';
import { ktAccess } from '../../../shared/perms';
import { TEAMS } from '../../../shared/teams';
import { api } from '../../api';
import { useKtMe } from '../../kt';
import type { Me } from '../../lib';
import type { SourceTab } from '../../messenger';
import { useSocialThreads } from '../../social';
import { useTeamChatUnread } from '../../teamChat';
import { useAppAccess, useUnreadChats } from '../AppPanel';

/** Teams whose people have their own students: they get the students' tab even before the first chat. */
const withStudents = (id: string) => TEAMS.some((t) => t.id === id && t.kind === 'consultant' && t.workspace === 'consultant');

/** The kinds of chats this person has, each with how many are unread. The server decides what is in them; this only
 *  leaves out a tab that would always be empty. */
export function useChatSources(me: Me): SourceTab[] {
  const own = !me.persona.viewAs; // while an admin looks as someone else, only the tabs that screen already had
  const inbox = !!useAppAccess().data?.chatInbox;
  const consultant = own && !inbox && me.actual.appRole === 'consultant';
  const byTeam = consultant && me.persona.teams.some(withStudents);
  const any = useQuery({
    queryKey: ['app', 'convs', 'any'], enabled: consultant && !byTeam, retry: false, staleTime: 10 * 60_000,
    queryFn: () => api.get<Page<AppConversation>>('/api/app/conversations?limit=1'),
  }).data;
  const students = inbox || byTeam || !!any?.items.length;
  const kt = useKtMe().data;
  const seesKt = !!kt?.can.workspace && kt.can.deals && (own || ktAccess(me.persona).deals);
  const unread = useUnreadChats(students);
  const staffUnread = useTeamChatUnread(own);
  // Facebook and Instagram, once one of the person's own students has written there
  const pages = useSocialThreads(!!me.config.social).data?.items || [];
  const out: SourceTab[] = [];
  if (students) out.push({ id: 'students', unread });
  if (pages.length) out.push({ id: 'pages', unread: pages.filter((c) => c.unread).length });
  if (seesKt) out.push({ id: 'kt', unread: kt?.unreadChats ?? 0 });
  if (own) out.push({ id: 'staff', unread: staffUnread });
  return out;
}

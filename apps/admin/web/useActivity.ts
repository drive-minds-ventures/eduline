import { useEffect, useRef } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { StudentActivity } from '@eduline/api';
import { api } from './api';
import { activityText } from './activity';
import { useT } from './i18n';
import { useToast } from './components/ui';

const POLL_MS = 30_000;

/** Mount once (Layout). What this person's students did, for the bell, and a pop-up for each new line on any page: a
 *  message in the dashboard when they are looking at it, a desktop notification when they aren't and have them on
 *  (`desktop`, the same switch as chat alerts). Chats are in the list but pop up by themselves (useChatAlerts).
 *  `popUps` is off while an admin looks at the dashboard as someone else. */
export function useActivity(user: number | null | undefined, popUps: boolean, desktop: boolean, open: (x: StudentActivity) => void): StudentActivity[] {
  const toast = useToast();
  const qc = useQueryClient();
  const { lang } = useT();
  const seen = useRef<{ user: number; ids: Set<string> } | null>(null);
  const latest = useRef({ desktop, open, lang });
  latest.current = { desktop, open, lang };
  const list = useQuery({ queryKey: ['activity', user], enabled: !!user, queryFn: () => api.get<StudentActivity[]>('/api/activity'),
    refetchInterval: POLL_MS, refetchIntervalInBackground: true }).data;

  useEffect(() => {
    if (!user || !list) return;
    const before = seen.current?.user === user ? seen.current.ids : null;
    seen.current = { user, ids: new Set([...(before || []), ...list.map((x) => x.id)]) };
    if (!before || !popUps) return; // what was there when the page opened is in the bell already
    const fresh = list.filter((x) => !before.has(x.id) && x.kind !== 'chat');
    if (!fresh.length) return;
    void qc.invalidateQueries({ queryKey: ['todos'] });
    for (const x of fresh) {
      if (x.dealId) for (const key of ['record', 'extras']) void qc.invalidateQueries({ queryKey: [key, 2, x.dealId] });
      const text = activityText(x, latest.current.lang);
      if (document.visibilityState === 'visible' && document.hasFocus()) { toast(`${x.studentName}: ${text}`); continue; }
      if (!latest.current.desktop) continue;
      // The tag stops two open tabs from showing the same line twice.
      const n = new Notification(x.studentName, { body: text, tag: `eduline-activity-${x.id}` });
      n.onclick = () => { window.focus(); latest.current.open(x); n.close(); };
    }
  }, [list, user, popUps, qc, toast]);
  return list || [];
}

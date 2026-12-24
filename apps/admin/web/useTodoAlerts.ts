import { useEffect, useRef } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { StaffTodo } from '@eduline/api';
import { api } from './api';
import { useToast } from './components/ui';

const POLL_MS = 30_000;

/** Mount once (Layout). Pops up a new to-do that the app gave this person (a contract signed, a form sent) on any page:
 *  a message in the dashboard when they are looking at it, a desktop notification when they aren't and have them on
 *  (`desktop`, the same switch as chat alerts). The to-do itself stays on their home page until it is done. */
export function useTodoAlerts(user: number | null | undefined, desktop: boolean, open: (t: StaffTodo) => void) {
  const toast = useToast();
  const qc = useQueryClient();
  const seen = useRef<{ user: number; ids: Set<string> } | null>(null);
  const latest = useRef({ desktop, open });
  latest.current = { desktop, open };
  const todos = useQuery({ queryKey: ['todos', user], enabled: !!user, queryFn: () => api.get<StaffTodo[]>('/api/todos'),
    refetchInterval: POLL_MS, refetchIntervalInBackground: true }).data;

  useEffect(() => {
    if (!user || !todos) return;
    const ids = new Set(todos.map((x) => x.id));
    const before = seen.current?.user === user ? seen.current.ids : null;
    seen.current = { user, ids: before ? new Set([...before, ...ids]) : ids };
    if (!before) return; // what was there when the page opened is on the home page already
    for (const x of todos) {
      if (before.has(x.id) || !x.alert) continue;
      void qc.invalidateQueries({ queryKey: ['extras', x.entityTypeId, x.itemId] });
      if (document.visibilityState === 'visible' && document.hasFocus()) { toast(`${x.title}: ${x.text}`); continue; }
      if (!latest.current.desktop) continue;
      // The tag stops two open tabs from showing the same to-do twice.
      const n = new Notification(x.title, { body: x.text, tag: `eduline-todo-${x.id}` });
      n.onclick = () => { window.focus(); latest.current.open(x); n.close(); };
    }
  }, [todos, user, qc, toast]);
}

// Pop-ups for more than chat (off until the person turns one on): a red count went up. Uses the counts the dashboard
// already asks for, with the same query keys as the home page, so nothing is asked twice.
import { useEffect, useRef } from 'react';
import { useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import type { StaffTodo } from '@eduline/api';
import { api } from '../api';
import { daysSince, type Me, type Row } from '../lib';
import { useInbox } from '../finance';
import { useKtMe } from '../kt';
import { waitingOn, STALE_DAYS } from '../nextStep';
import { usePrefs } from '../prefs/store';
import type { ChatAlerts } from '../useChatAlerts';
import { useShell } from './text';

type Kind = 'kt' | 'finance' | 'todos' | 'quiet';
/** Students whose deal hasn't moved for a week and isn't with another team. */
export const quietStudents = (rows: Row[]) => new Set(rows.filter((r) => r.entityTypeId === 2 && !waitingOn(r) && daysSince(r.movedTime || r.updatedTime) >= STALE_DAYS).map((r) => r.contactId || r.key)).size;

export function CountAlerts({ me, notify, items }: { me: Me; notify: ChatAlerts['notify']; items: { id: string }[] }) {
  const s = useShell().alerts;
  const nav = useNavigate();
  const also = usePrefs('alerts')[0].also || {};
  const has = (id: string) => items.some((x) => x.id === id);
  const uid = me.persona.bitrixUserId;
  const kt = useKtMe(has('kt')).data;
  const fin = useInbox(has('finance')).data;
  const todos = useQuery({ queryKey: ['todos', uid], enabled: !!also.todos && !!uid, queryFn: () => api.get<StaffTodo[]>('/api/todos'), refetchInterval: 300_000 }).data;
  const work = useQuery({ queryKey: ['mywork', uid, me.persona.viewAs?.label], enabled: !!also.quiet && !!uid, queryFn: () => api.get<{ rows: Row[] }>('/api/mywork'), refetchInterval: 120_000 }).data;
  const now: Record<Kind, { n: number | undefined; to: string }> = {
    kt: { n: kt && (kt.newRequests || 0), to: '/kt/queue' },
    finance: { n: fin && (fin.toApprove || 0) + (fin.toPay || 0) + (fin.payrollToApprove || 0), to: '/finance/todo' },
    todos: { n: todos?.length, to: '/' },
    quiet: { n: work && quietStudents(work.rows || []), to: '/' },
  };
  // The first number after opening the page (or looking as someone else) is only the starting point
  const who = me.persona.viewAs?.label || '';
  const before = useRef<{ who: string; n: Partial<Record<Kind, number>> }>({ who, n: {} });
  useEffect(() => {
    if (before.current.who !== who) before.current = { who, n: {} };
    for (const k of Object.keys(now) as Kind[]) {
      const n = now[k].n;
      if (n === undefined) continue;
      const was = before.current.n[k];
      before.current.n[k] = n;
      if (also[k] && was !== undefined && n > was) notify({ id: `${k}-${n}-${new Date().toDateString()}`, text: s.pop[k](n), go: () => nav(now[k].to) });
    }
  });
  return null;
}

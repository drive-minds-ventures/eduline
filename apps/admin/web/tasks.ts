// The staff's own tasks (the Go API's /admin/v1/tasks): reads, changes, and the small rules the board, the home pages
// and the student card share. What robots ask of a person (/api/todos) is separate data; the board shows both.
import { useEffect, useRef } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { StaffTask, StaffTaskEvent, StaffTaskInput, StaffTaskNews, StaffTaskPerson } from '@eduline/api';
import { api, qs } from './api';
import { useToast } from './components/ui';
import { useTaskT } from './tasksText';

export type { StaffTask, StaffTaskEvent, StaffTaskInput, StaffTaskPerson } from '@eduline/api';
export type Status = StaffTask['status'];
export const STATUSES: Status[] = ['todo', 'doing', 'done'];
export type View = 'mine' | 'given' | 'team';

const K = '/admin/v1/tasks';

/* ───────────── days ───────────── */

/** A day where the person is, as YYYY-MM-DD. */
export const dayIso = (plus = 0, now = new Date()) => {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() + plus);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
};

/** Days until a task is due: negative is late; null without a day, or once it is done. */
export function daysLeft(t: Pick<StaffTask, 'dueOn' | 'status'>, today = dayIso()): number | null {
  return t.dueOn && t.status !== 'done' ? Math.round((Date.parse(t.dueOn) - Date.parse(today)) / 864e5) : null;
}

export type Due = 'all' | 'late' | 'today' | 'week' | 'none';
export interface Filters { text: string; who: string; due: Due; urgent: boolean }
export const NO_FILTERS: Filters = { text: '', who: '', due: 'all', urgent: false };
export const filterCount = (f: Filters) => [f.text.trim(), f.who, f.due !== 'all', f.urgent].filter(Boolean).length;

/** Whether a task passes the filters. "today" and "week" keep late ones: they are still to be done by then. */
export function passes(t: StaffTask, f: Filters, today = dayIso()): boolean {
  const text = f.text.trim().toLowerCase();
  if (text && !`${t.title} ${t.note} ${t.student} ${t.assigneeName}`.toLowerCase().includes(text)) return false;
  if (f.who === 'nobody' ? t.assigneeId !== null : f.who && t.assigneeId !== f.who) return false;
  if (f.urgent && !t.urgent) return false;
  if (f.due === 'all') return true;
  if (f.due === 'none') return !t.dueOn;
  const left = daysLeft(t, today);
  return left !== null && (f.due === 'late' ? left < 0 : left <= (f.due === 'today' ? 0 : 7));
}

/** What belongs on the home page today: due or late, urgent, or something new on it. The rest waits on the board. */
export const forToday = (list: StaffTask[], today = dayIso()) =>
  list.filter((t) => t.status !== 'done' && ((daysLeft(t, today) ?? 1) <= 0 || t.urgent || t.unread));

/* ───────────── reads ───────────── */

// Someone else's change shows within a minute; the board also refreshes when the news does.
const EVERY = 60_000;

export const useTasks = (view: View, o: { team?: string; done?: boolean; enabled?: boolean } = {}) => useQuery({
  queryKey: ['tasks', view, o.team || '', !!o.done], refetchInterval: EVERY, enabled: o.enabled ?? true,
  queryFn: () => api.get<{ items: StaffTask[]; truncated: boolean }>(`${K}?${qs({ view, team: o.team, done: o.done ? 'all' : undefined })}`),
});
export const useStudentTasks = (entityTypeId: number, id: number) => useQuery({
  queryKey: ['tasks', 'student', entityTypeId, id],
  queryFn: () => api.get<{ items: StaffTask[] }>(`${K}?${qs({ view: 'student', record: `${entityTypeId}:${id}` })}`).then((r) => r.items),
});
export const useTask = (id: string | null) => useQuery({
  queryKey: ['tasks', 'one', id], enabled: !!id,
  queryFn: () => api.get<{ task: StaffTask; events: StaffTaskEvent[] }>(`${K}/${id}`),
});
export const usePeople = () => useQuery({
  queryKey: ['task-people'], staleTime: 5 * 60_000,
  queryFn: () => api.get<{ people: StaffTaskPerson[] }>(`${K}/people`).then((r) => r.people),
});
export const useTaskNews = () => useQuery({
  queryKey: ['tasks', 'news'], refetchInterval: EVERY, refetchIntervalInBackground: true,
  queryFn: () => api.get<{ items: StaffTaskNews[]; waiting: number }>(`${K}/news`),
});

/** Mount once (Layout): a pop-up for each new line by a colleague while the dashboard is open. Returns how many tasks
 *  have something new. `popUps` is off while an admin looks at the dashboard as someone else. */
export function useTaskAlerts(person: string, popUps: boolean): number {
  const toast = useToast();
  const qc = useQueryClient();
  const tt = useTaskT();
  const items = useTaskNews().data?.items;
  const seen = useRef<{ person: string; last: number } | null>(null);
  useEffect(() => {
    if (!items) return;
    const before = seen.current?.person === person ? seen.current.last : null;
    seen.current = { person, last: Math.max(before ?? 0, ...items.map((x) => x.eventId)) };
    if (before === null) return; // what was there when the page opened is in the menu's number already
    const fresh = items.filter((x) => x.eventId > before);
    if (!fresh.length) return;
    void qc.invalidateQueries({ queryKey: ['tasks'], predicate: (q) => q.queryKey[1] !== 'news' });
    if (popUps) for (const x of fresh) toast(tt.news(x.kind, x.by, x.title, x.body));
  }, [items, person, popUps, qc, toast, tt]);
  return items?.length || 0;
}

/* ───────────── changes ───────────── */

export function useTaskChange() {
  const qc = useQueryClient();
  const toast = useToast();
  const tt = useTaskT();
  const after = { onSettled: () => qc.invalidateQueries({ queryKey: ['tasks'] }), onError: () => toast(tt.failed, 'error') };
  const move = useMutation({ mutationFn: (x: { id: string } & StaffTaskInput) => { const { id, ...b } = x; return api.patch<StaffTask>(`${K}/${id}`, b); }, ...after });
  return move;
}
export const createTask = (b: StaffTaskInput) => api.post<StaffTask>(K, b);
export const saveTask = (id: string, b: StaffTaskInput) => api.patch<StaffTask>(`${K}/${id}`, b);
export const deleteTask = (id: string) => api.del(`${K}/${id}`);
export const commentTask = (id: string, text: string) => api.post(`${K}/${id}/comments`, { text });
export const seenTask = (id: string) => api.post(`${K}/${id}/seen`);

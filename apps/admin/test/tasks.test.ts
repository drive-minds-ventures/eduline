import { describe, expect, it } from 'vitest';
import { dayIso, daysLeft, filterCount, forToday, NO_FILTERS, passes, type StaffTask } from '../web/tasks';

const today = '2026-12-24';
const task = (x: Partial<StaffTask>): StaffTask => ({
  id: 'a', title: 'Диплом орчуулах', note: '', status: 'todo', urgent: false, dueOn: null, team: 'docs', assigneeId: 'p1', assigneeName: 'Нараа',
  createdBy: 'p2', creatorName: 'Бат', entityTypeId: null, itemId: null, student: '', comments: 0, createdAt: '', doneAt: null, unread: false,
  canEdit: true, canTake: false, canDelete: false, ...x,
});

describe('task days', () => {
  it('uses the day where the person is, across a month end', () => {
    expect(dayIso(0, new Date(2026, 11, 31, 0, 30))).toBe('2026-12-31');
    expect(dayIso(1, new Date(2026, 11, 31, 23, 30))).toBe('2027-01-01');
  });
  it('counts the days left; a finished task is never late', () => {
    expect(daysLeft(task({ dueOn: '2026-12-22' }), today)).toBe(-2);
    expect(daysLeft(task({ dueOn: '2026-12-22', status: 'done' }), today)).toBeNull();
    expect(daysLeft(task({}), today)).toBeNull();
  });
});

describe('filters', () => {
  const f = (x: Partial<typeof NO_FILTERS>) => ({ ...NO_FILTERS, ...x });
  it('finds by title, student or person, whatever the case', () => {
    expect(passes(task({}), f({ text: 'диплом' }), today)).toBe(true);
    expect(passes(task({ student: 'Сараа' }), f({ text: 'сараа' }), today)).toBe(true);
    expect(passes(task({}), f({ text: 'виз' }), today)).toBe(false);
  });
  it('"today" and "week" keep the late ones', () => {
    const late = task({ dueOn: '2026-12-20' });
    for (const due of ['late', 'today', 'week'] as const) expect(passes(late, f({ due }), today)).toBe(true);
    expect(passes(task({ dueOn: '2026-12-31' }), f({ due: 'week' }), today)).toBe(true);
    expect(passes(task({ dueOn: '2027-01-01' }), f({ due: 'week' }), today)).toBe(false);
    expect(passes(task({}), f({ due: 'none' }), today)).toBe(true);
  });
  it('tells a person from nobody', () => {
    expect(passes(task({ assigneeId: null }), f({ who: 'nobody' }), today)).toBe(true);
    expect(passes(task({}), f({ who: 'nobody' }), today)).toBe(false);
    expect(passes(task({}), f({ who: 'p1' }), today)).toBe(true);
  });
  it('counts what is on', () => { expect(filterCount(f({ text: ' ', due: 'late', urgent: true }))).toBe(2); });
});

it('the home page gets what is due, urgent or new, and nothing finished', () => {
  const list = [task({ id: 'due', dueOn: today }), task({ id: 'later', dueOn: '2026-12-30' }), task({ id: 'plain' }), task({ id: 'urgent', urgent: true }),
    task({ id: 'new', unread: true }), task({ id: 'done', status: 'done', dueOn: today, urgent: true })];
  expect(forToday(list, today).map((x) => x.id)).toEqual(['due', 'urgent', 'new']);
});

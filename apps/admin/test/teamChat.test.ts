import { describe, expect, it } from 'vitest';
import type { TeamChatMessage, TeamChatPerson } from '@eduline/api';
import { chatName, eventText, previewText, sameRun, seenBy } from '../web/teamChat';
import { teamChatDicts } from '../web/teamChatText';

const { mn, en, ko } = teamChatDicts;
const msg = (o: Partial<TeamChatMessage>): TeamChatMessage => ({
  id: 1, chatId: 'c', senderId: 'a', senderName: 'Бат', body: 'x', file: null, event: null, replyTo: null, createdAt: '2026-12-24T10:00:00Z', editedAt: null, deleted: false, ...o,
});
const person = (id: string, lastReadId: number): TeamChatPerson => ({ id, name: id, teams: [], lastReadId });

describe('staff chat words', () => {
  it('names a team chat after its team, in the person’s language', () => {
    expect(chatName({ kind: 'team', title: '', team: 'd2mn' }, 'mn', mn)).toBe('D2 Монгол');
    expect(chatName({ kind: 'team', title: '', team: 'd2mn' }, 'ko', ko)).toBe('D2 몽골');
    expect(chatName({ kind: 'direct', title: '', team: '' }, 'en', en)).toBe('Former colleague');
  });
  it('words every line the chat writes itself', () => {
    for (const t of [mn, en, ko]) {
      for (const type of ['created', 'renamed', 'added', 'removed', 'left'] as const) expect(eventText({ type, title: 'Виз', names: ['Болд'] }, 'Бат', t)).toContain('Бат');
    }
  });
  it('shortens the last message', () => {
    const p = { id: 1, senderId: 'a', senderName: 'Бат', body: 'Сайн уу', fileName: '', deleted: false, event: null };
    expect(previewText(p, 'group', 'b', mn)).toBe('Бат: Сайн уу');
    expect(previewText(p, 'direct', 'b', mn)).toBe('Сайн уу');
    expect(previewText(p, 'direct', 'a', mn)).toBe('Та: Сайн уу');
    expect(previewText({ ...p, body: '', fileName: 'a.pdf' }, 'group', 'a', en)).toBe('You: File: a.pdf');
    expect(previewText({ ...p, body: '', deleted: true }, 'group', 'a', en)).toBe('You: Message deleted');
    expect(previewText(null, 'group', 'a', en)).toBe('');
  });
  it('has no em dash', () => {
    for (const t of [mn, en, ko]) expect(Object.values(t).filter((v) => typeof v === 'string').join(' ')).not.toContain('—');
  });
});

describe('staff chat reading', () => {
  it('says who saw my last message', () => {
    const people = [person('a', 9), person('b', 9), person('c', 3)];
    expect(seenBy(msg({ id: 9 }), people, 'a')).toEqual({ all: false, names: ['b'] });
    expect(seenBy(msg({ id: 3 }), people, 'a')).toEqual({ all: true, names: ['b', 'c'] });
    expect(seenBy(msg({ id: 9, senderId: 'b' }), people, 'a')).toBeNull();
    expect(seenBy(msg({ id: 10 }), people, 'a')).toBeNull();
  });
  it('groups one person’s messages within five minutes', () => {
    expect(sameRun(msg({}), msg({ createdAt: '2026-12-24T10:04:00Z' }))).toBe(true);
    expect(sameRun(msg({}), msg({ createdAt: '2026-12-24T10:06:00Z' }))).toBe(false);
    expect(sameRun(msg({}), msg({ senderId: 'b' }))).toBe(false);
    expect(sameRun(undefined, msg({}))).toBe(false);
  });
});

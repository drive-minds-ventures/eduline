import { describe, expect, it } from 'vitest';
import { activityText, BELL_TABS, inTab } from '../web/activity';

const tabsOf = (kind: string) => BELL_TABS.filter((t) => inTab({ kind }, t));

describe('the bell', () => {
  it('puts every kind under all and one tab of its own', () => {
    expect(tabsOf('choices')).toEqual(['all', 'schools']);
    for (const k of ['papers', 'form', 'signed']) expect(tabsOf(k)).toEqual(['all', 'papers']);
    for (const k of ['meeting_booked', 'meeting_cancelled']) expect(tabsOf(k)).toEqual(['all', 'meetings']);
    for (const k of ['placement_test', 'placement_beginner']) expect(tabsOf(k)).toEqual(['all', 'schools']);
    expect(tabsOf('chat')).toEqual(['all', 'chat']);
    expect(tabsOf('something_new')).toEqual(['all']);
  });
  it('formats placement test and beginner notifications', () => {
    expect(activityText({ kind: 'placement_test', data: { level: '2A', score: 6, maxScore: 8 } }, 'mn')).toBe('Түвшин тогтоох тест өглөө: 6/8 → 2A');
    expect(activityText({ kind: 'placement_beginner', data: { level: '1A' } }, 'mn')).toBe('Анхан шат (1A) сонголоо');
    expect(activityText({ kind: 'placement_test', data: { level: '2A', score: 6, maxScore: 8 } }, 'en')).toBe('Completed placement test: 6/8 → 2A');
  });
  it('says what changed in the universities', () => {
    const say = (before: string[], after: string[]) => activityText({ kind: 'choices', data: { before, after } }, 'en');
    expect(say(['A'], ['B'])).toBe('Chose: B (was: A)');
    expect(say(['A', 'B'], ['A'])).toBe('Removed: B');
    expect(say(['A', 'B'], ['B', 'A'])).toBe('Changed the order of their universities: B, A');
  });
});

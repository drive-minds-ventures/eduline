import { beforeAll, describe, expect, it } from 'vitest';
import { chatLink, lookingElsewhere, pickSource, showsAs, type Scene } from '../web/messenger';
import { messengerDicts } from '../web/messengerText';
import { lastLine } from '../web/components/chat/StudentChats';

const scene = (o: Partial<Scene>): Scene => ({ page: false, window: false, dialog: false, reading: false, listed: false, ...o });

describe('where a new message shows', () => {
  it('by the bubble, or inside the open window when that shows something else', () => {
    expect(showsAs(scene({}))).toBe('preview');
    expect(showsAs(scene({ window: true }))).toBe('preview');
    expect(showsAs(scene({ listed: true }))).toBe('preview'); // the list was left open in a window that is closed now
  });
  it('nowhere when it is on the screen already', () => {
    expect(showsAs(scene({ window: true, listed: true }))).toBe('none');
    expect(showsAs(scene({ window: true, reading: true }))).toBe('none');
    expect(showsAs(scene({ reading: true, dialog: true }))).toBe('none');
    expect(showsAs(scene({ page: true }))).toBe('none');
  });
  it('as a line at the bottom while a card or dialog covers the corner', () => {
    expect(showsAs(scene({ dialog: true }))).toBe('line');
    expect(showsAs(scene({ dialog: true, window: true, listed: true }))).toBe('line');
  });
});

describe('the tabs', () => {
  const tabs = [{ id: 'students' as const }, { id: 'staff' as const }];
  it('opens the one asked for, else the last one, else the first', () => {
    expect(pickSource(tabs, 'staff', 'students')).toBe('staff');
    expect(pickSource(tabs, null, 'staff')).toBe('staff');
    expect(pickSource(tabs, 'kt', null)).toBe('students'); // not theirs
    expect(pickSource([], 'staff', 'staff')).toBeUndefined();
  });
  it('links to one chat', () => {
    expect(chatLink()).toBe('/messages');
    expect(chatLink('staff')).toBe('/messages?tab=staff');
    expect(chatLink('kt', 'a b')).toBe('/messages?tab=kt&c=a%20b');
  });
});

describe('two browser tabs', () => {
  const kept = new Map<string, string>();
  beforeAll(() => { Object.assign(globalThis, { localStorage: { getItem: (k: string) => kept.get(k) ?? null } }); });
  it('leaves the message to the tab the person is at, unless that tab has gone quiet', () => {
    expect(lookingElsewhere()).toBe(false);
    kept.set('et_looking', String(Date.now() - 5_000));
    expect(lookingElsewhere()).toBe(true);
    kept.set('et_looking', String(Date.now() - 60_000));
    expect(lookingElsewhere()).toBe(false);
  });
});

describe('words', () => {
  it('shortens a request card to its title and names a bare file', () => {
    const at = '2026-12-26T10:00:00Z';
    expect(lastLine({ lastMessage: 'Материал бөглөх\nhttps://app.eduline.mn/documents', lastMessageAt: at }, 'Файл')).toBe('Материал бөглөх');
    expect(lastLine({ lastMessage: '', lastMessageAt: at }, 'Файл')).toBe('Файл');
    expect(lastLine({ lastMessage: null, lastMessageAt: null }, 'Файл')).toBe('');
  });
  it('has the same words in every language, without em dashes', () => {
    for (const t of Object.values(messengerDicts)) {
      expect(Object.keys(t)).toEqual(Object.keys(messengerDicts.mn));
      expect(JSON.stringify(t)).not.toContain('—');
    }
  });
});

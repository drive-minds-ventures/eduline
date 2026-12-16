import { describe, expect, it } from 'vitest';
import { chatActionUrls, chatBody } from '../web/chatActions';
import { parseChatAction } from '../../student/src/features/chat/chatAction';

describe('advisor chat cards', () => {
  it.each(['form', 'documents'] as const)('opens the student %s screen with or without a note', (key) => {
    for (const note of ['', 'Please review']) {
      const body = chatBody(note, chatActionUrls[key]);
      const { action, text } = parseChatAction(body, 'advisor', false);
      expect(action?.route).toBe('/step3/' + key);
      expect(text).toBe(note);
    }
  });

  it('keeps student and anonymous messages as text', () => {
    const url = chatActionUrls.form;
    expect(parseChatAction(url, 'student', true).action).toBeUndefined();
    expect(parseChatAction(url, null, false).action).toBeUndefined();
  });

  it('only recognizes an exact standalone final link', () => {
    const url = chatActionUrls.documents;
    for (const body of ['see ' + url, url + '?id=1', url + '\nmore', url.replace('.mn', '.mn.example.org')]) {
      expect(parseChatAction(body, 'advisor', false)).toEqual({ action: undefined, text: body });
    }
  });
});

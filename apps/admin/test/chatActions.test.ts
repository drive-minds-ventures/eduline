import { describe, expect, it } from 'vitest';
import { availableActions, chatActionUrls, chatBody } from '../web/chatActions';
import { parseChatAction } from '../../student/src/features/chat/chatAction';

const higher = { group: 'higher', degree: 'ba' } as const;
const { training, choose, schools, form, documents } = chatActionUrls;
describe('advisor chat cards', () => {
  it.each([
    ['academy', 'ba', [training, form], ['/training/register', '/step3/form']],
    ['language', 'ba', [choose, form, documents], ['/choose', '/step3/form', '/step3/documents']],
    ...(['ba', 'ma', 'phd'] as const).map(degree => [
      'higher', degree, [choose, schools, form, documents], ['/choose', '/my-schools', '/step3/form', '/step3/documents'],
    ] as const),
  ] as const)('matches the %s %s menu to student routes', (group, degree, urls, routes) => {
    const profile = { group, degree };
    expect(availableActions(profile)).toEqual(urls);
    for (const note of ['', 'Please review']) {
      urls.forEach((url, i) => {
        const { action, text } = parseChatAction(chatBody(note, url), 'advisor', false, profile);
        expect(action?.route).toBe(routes[i]);
        expect(text).toBe(note);
      });
    }
  });

  it('routes old school links by group and suppresses unsupported actions', () => {
    const academy = { group: 'academy', degree: 'ba' } as const;
    expect(parseChatAction(schools, 'advisor', false, academy).action?.route).toBe('/training/register');
    expect(parseChatAction(schools, 'advisor', false, { ...higher, group: 'language' }).action?.route).toBe('/choose');
    expect(parseChatAction(documents, 'advisor', false, academy).action).toBeUndefined();
    expect(parseChatAction(training, 'advisor', false, higher).action).toBeUndefined();
    expect(availableActions()).toEqual([]);
    expect(availableActions({ group: null, degree: 'ba' })).toEqual([]);
  });

  it('keeps student and anonymous messages as text', () => {
    expect(parseChatAction(form, 'student', true, higher).action).toBeUndefined();
    expect(parseChatAction(form, null, false, higher).action).toBeUndefined();
    expect(parseChatAction(form, 'advisor', false, null).action).toBeUndefined();
  });

  it('only recognizes an exact standalone final link', () => {
    for (const body of ['see ' + documents, documents + '?id=1', documents + '\nmore', documents.replace('.mn', '.mn.example.org')]) {
      expect(parseChatAction(body, 'advisor', false, higher)).toEqual({ action: undefined, text: body });
    }
  });
});

it('opens only recognized advisor form cards and keeps answers out of the URL', () => {
  const prefix = 'https://student.eduline.mn/advisor-form?key=';
  for (const key of ['topik', 'ielts_toefl', 'school_application', 'school_placement_test', 'consultation']) {
    expect(parseChatAction(prefix + key, 'advisor', false, higher).action).toMatchObject({ route: '/advisor-form', key });
  }
  for (const key of ['unknown', 'topik&student=other', '../topik']) {
    expect(parseChatAction(prefix + key, 'advisor', false, higher).action).toBeUndefined();
  }
});

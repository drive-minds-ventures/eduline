import type { AppStudent } from '../shared/appapi';

export const chatActionUrls = {
  training: 'https://student.eduline.mn/training/register',
  choose: 'https://student.eduline.mn/choose',
  schools: 'https://student.eduline.mn/my-schools',
  form: 'https://student.eduline.mn/step3/form',
  documents: 'https://student.eduline.mn/step3/documents',
} as const;

// Older clients can open the last line in the student web app.
export function chatBody(draft: string, actionUrl: string) {
  return [draft.trim(), actionUrl].filter(Boolean).join('\n');
}

export type ActionProfile = Pick<AppStudent, 'group' | 'degree'>;

export function availableActions(profile?: ActionProfile) {
  const { training, choose, schools, form, documents } = chatActionUrls;
  switch (profile?.group) {
    case 'academy': return [training, form];
    case 'language': return [choose, form, documents];
    case 'higher': return [choose, schools, form, documents];
    default: return [];
  }
}

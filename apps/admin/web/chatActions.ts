export const chatActionUrls = {
  form: 'https://student.eduline.mn/step3/form',
  documents: 'https://student.eduline.mn/step3/documents',
} as const;

// Older clients can open the last line in the student web app.
export function chatBody(draft: string, actionUrl: string) {
  return [draft.trim(), actionUrl].filter(Boolean).join('\n');
}

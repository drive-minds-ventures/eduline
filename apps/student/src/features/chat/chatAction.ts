// A normal HTTPS link remains readable in older clients and in push previews.
const chatActions = [
  { url: 'https://student.eduline.mn/step3/form', route: '/step3/form', label: 'Анкет бөглөх', title: 'Элсэлтийн анкет' },
  { url: 'https://student.eduline.mn/step3/documents', route: '/step3/documents', label: 'Материал оруулах', title: 'Сонгосон сургуулийн бичиг баримт' },
] as const;

export function parseChatAction(body: string, senderId: string | null, mine: boolean) {
  const lastLine = body.slice(body.lastIndexOf('\n') + 1);
  const action = !mine && senderId ? chatActions.find((item) => item.url === lastLine) : undefined;
  const text = action ? body.slice(0, -action.url.length).trimEnd() : body;
  return { action, text };
}

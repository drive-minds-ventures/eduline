// Bitrix24 REST through the inbound webhook (secret BITRIX_WEBHOOK_URL). Never log the URL: it is a password.
// Field contract: frontend/docs/BITRIX24_FIELDS.md

export function bitrixBase() {
  return Deno.env.get('BITRIX_WEBHOOK_URL') ?? null;
}

export async function bitrix<T>(base: string, method: string, params: unknown): Promise<T> {
  const url = `${base.replace(/\/?$/, '/')}${method}.json`;
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(params),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok || data.error) {
    throw new Error(`Bitrix ${method}: ${data.error ?? res.status} ${data.error_description ?? ''}`.trim());
  }
  return data.result as T;
}

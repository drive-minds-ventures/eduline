// AES-GCM for people's Bitrix24 tokens at rest in D1. TOKEN_KEY = 32 random bytes, base64url.
const b64u = {
  enc: (b: ArrayBuffer | Uint8Array) => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''),
  dec: (s: string) => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((s.length + 3) % 4)), (c) => c.charCodeAt(0)),
};

async function key(secret: string) {
  const raw = b64u.dec(secret);
  if (raw.length !== 32) throw new Error('TOKEN_KEY must be 32 bytes (base64url)');
  return crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

export async function seal(secret: string, plain: string): Promise<string> {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const ct = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, await key(secret), new TextEncoder().encode(plain));
  return `${b64u.enc(iv)}.${b64u.enc(ct)}`;
}

export async function open(secret: string, sealed: string): Promise<string> {
  const [iv, ct] = sealed.split('.');
  const pt = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: b64u.dec(iv) }, await key(secret), b64u.dec(ct));
  return new TextDecoder().decode(pt);
}

export const randomId = (bytes = 16) => b64u.enc(crypto.getRandomValues(new Uint8Array(bytes)));

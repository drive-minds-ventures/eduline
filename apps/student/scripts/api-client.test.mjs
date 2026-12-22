// Signing out and in again on one phone while requests are still on their way (packages/api/src/client.ts).
// Run from apps/student: node --test scripts/api-client.test.mjs
import assert from 'node:assert/strict';
import test from 'node:test';

import { createApiClient } from '../../../packages/api/src/client.ts';

const session = (who, minutes = 15) => ({
  accountId: who, accessToken: `access-${who}`, refreshToken: `refresh-${who}`,
  accessExpiresAt: new Date(Date.now() + minutes * 60_000).toISOString(),
});
const answer = (status, body) => new Response(body ? JSON.stringify(body) : null, { status });
const settle = () => new Promise((r) => setTimeout(r, 5));

function setup() {
  const kept = new Map();
  const calls = [];
  const server = { reply: () => answer(204) };
  const client = createApiClient({
    baseUrl: 'http://api',
    storage: { get: (k) => kept.get(k) ?? null, set: (k, v) => void kept.set(k, v), remove: (k) => void kept.delete(k) },
    fetch: (url, init) => {
      calls.push({ path: url.replace('http://api', ''), body: init.body && JSON.parse(init.body), token: init.headers.Authorization });
      return Promise.resolve(server.reply(url));
    },
  });
  return { client, calls, kept, server };
}

test('signing out forgets the session before the push token is known, and spares the next person', async () => {
  const { client, calls, kept } = setup();
  await client.setTokens(session('a'));
  let arrive;
  const out = client.logout(new Promise((r) => (arrive = r)));
  await settle();
  assert.equal(kept.size, 0); // an app closed now starts signed out
  await client.setTokens(session('b'));
  arrive('phone-1');
  await out;
  assert.equal(await client.getAccessToken(), 'access-b');
  assert.deepEqual(calls, [{ path: '/v1/auth/logout', body: { refreshToken: 'refresh-a', pushToken: 'phone-1' }, token: undefined }]);
});

for (const [name, reply] of [
  ['a new pair', () => answer(200, session('a2'))],
  ['a refusal', () => answer(401, { error: { code: 'unauthorized' } })],
]) {
  test(`${name} for the old session leaves the next person's alone`, async () => {
    const { client, server } = setup();
    let ended = 0;
    client.onSignedOut(() => ended++);
    await client.setTokens(session('a', 0)); // expired: the next request refreshes first
    let arrive;
    server.reply = () => new Promise((r) => (arrive = r));
    const old = client.getAccessToken();
    await settle();
    server.reply = () => answer(204);
    await client.logout();
    await client.setTokens(session('b'));
    arrive(reply());
    assert.equal(await old, null); // never b's token for a's request
    assert.equal(await client.getAccessToken(), 'access-b');
    assert.equal(ended, 0);
  });
}

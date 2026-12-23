// Saving where the student is in steps 3 and 4 (src/state/step3.ts) against a stubbed API.
// Run from apps/student: node --test scripts/step3-store.test.mjs
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { registerHooks } from 'node:module';
import test, { beforeEach } from 'node:test';

// '@/…' → src/…; the API and the theme (fonts) are stubbed.
const stubs = {
  '@/lib/api': 'export class ApiError extends Error {} export const api = (...a) => globalThis.api(...a);',
  '@/theme': 'export const palette = {};',
};
registerHooks({
  resolve(spec, ctx, next) {
    if (stubs[spec]) return { url: `data:text/javascript,${encodeURIComponent(stubs[spec])}`, shortCircuit: true };
    if (spec.startsWith('@/')) {
      const base = new URL(`../src/${spec.slice(2)}`, import.meta.url).href;
      const url = [`${base}.ts`, `${base}/index.ts`].find((u) => existsSync(new URL(u)));
      return { url, shortCircuit: true };
    }
    return next(spec, ctx);
  },
});
const { useStep3 } = await import('../src/state/step3.ts');
const store = () => useStep3.getState();
const settle = () => new Promise((r) => setTimeout(r, 5));

const user = {
  id: 's1', firstName: 'Бат', phone: '', group: 'language', topik: '', journeyStep: 3, stepDates: {}, account: {},
  choice: { kind: 'school', schoolId: 'x', intake: 'Хавар' },
};
const saved = { started: true, answers: { name: 'Болд', intake: 'Хавар', housing: 'Дотуур байр' }, sections: [{ title: 'Хуучин', fields: [] }], done: [0, 1, 3] };
let get;
let puts;

beforeEach(() => {
  store().reset();
  puts = [];
  get = async () => saved;
  globalThis.api = (_path, opts) => (opts?.method === 'PUT' ? (puts.push(opts.body), Promise.resolve({ visaSubmittedAt: opts.body.submit === 'visa' ? 'now' : null })) : get());
});

test('sending fails while the saved form cannot be read, and works once it can', async () => {
  get = async () => { throw new Error('offline'); };
  assert.equal(typeof (await store().save(user, 'info')), 'string');
  assert.equal(puts.length, 0);

  get = async () => saved;
  assert.equal(await store().save(user, 'info'), null);
  assert.equal(puts.at(-1).submit, 'info');
  assert.equal(puts.at(-1).answers.housing, 'Дотуур байр'); // the saved answers were not overwritten
  assert.deepEqual(puts.at(-1).sections, saved.sections);
});

test('sending waits for a save that is still running', async () => {
  let arrive;
  get = () => new Promise((r) => (arrive = r));
  const first = store().save(user);
  const sent = store().save(user, 'visa');
  await settle();
  assert.equal(puts.length, 0);
  arrive(saved);
  assert.equal(await first, null);
  await settle();
  assert.equal(puts.length, 1);
  arrive(saved);
  assert.equal(await sent, null);
  assert.deepEqual(puts.map((p) => p.submit), [undefined, 'visa']);
  assert.equal(store().visaSent, true);
});

test('a new school replaces only its own answers', async () => {
  await store().save({ ...user, choice: { kind: 'school', schoolId: 'y', intake: 'Намар' } });
  assert.deepEqual(puts.at(-1).answers, { ...saved.answers, intake: 'Намар' });
  assert.deepEqual(puts.at(-1).done, [0, 1, 3]);
});

test('answers already sent to the consultant are not changed by a new choice', async () => {
  get = async () => ({ ...saved, submittedAt: 'now' });
  await store().save({ ...user, choice: { kind: 'school', schoolId: 'y', intake: 'Намар' } });
  assert.deepEqual(puts.at(-1).answers, saved.answers);
});

test('a load or save that ends after sign-out changes nothing', async () => {
  const arrive = [];
  get = () => new Promise((r) => arrive.push(r));
  void store().load(user);
  void store().save(user, 'visa');
  await settle();
  store().reset();
  arrive.forEach((r) => r({ ...saved, visaSubmittedAt: 'now' }));
  await settle();
  assert.equal(arrive.length, 2);
  assert.equal(store().visaSent, false);
  assert.equal(puts.length, 0);
});

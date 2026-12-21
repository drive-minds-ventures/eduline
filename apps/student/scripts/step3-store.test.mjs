// Loading and saving the step 3 form (src/state/step3.ts) against a stubbed API.
// Run from apps/student: node --test scripts/step3-store.test.mjs
import assert from 'node:assert/strict';
import { existsSync } from 'node:fs';
import { registerHooks } from 'node:module';
import test, { beforeEach } from 'node:test';

// '@/…' → src/…; the API, the university data (native storage) and the theme (fonts) are stubbed.
const stubs = {
  '@/lib/api': 'export class ApiError extends Error {} export const api = (...a) => globalThis.api(...a);',
  '@/data/universityData': 'export const findProgram = () => null;',
  '@/theme': 'export const palette = {};',
  '@/features/universities/logic': 'export const programName = () => "";',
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
const saved = { started: true, answers: { name: 'Болд', intake: 'Хавар', housing: 'Дотуур байр' }, done: [0, 1, 3] };
let get;
let puts;

beforeEach(() => {
  store().reset();
  puts = [];
  get = async () => saved;
  globalThis.api = (_path, opts) => (opts?.method === 'PUT' ? (puts.push(opts.body), Promise.resolve({})) : get());
});

test('sending fails while the saved form cannot be read, and works once it can', async () => {
  get = async () => { throw new Error('offline'); };
  store().start(user);
  await settle();
  assert.equal(typeof (await store().save('info')), 'string');
  assert.equal(puts.length, 0);

  get = async () => saved;
  assert.equal(await store().save('info'), null);
  assert.equal(puts.at(-1).submit, 'info');
  assert.equal(puts.at(-1).answers.housing, 'Дотуур байр'); // the saved answers were not overwritten
});

test('sending waits for a load that is still running', async () => {
  let arrive;
  get = () => new Promise((r) => (arrive = r));
  store().start(user);
  const sent = store().save('info');
  await settle();
  assert.equal(puts.length, 0);
  arrive(saved);
  assert.equal(await sent, null);
  assert.equal(puts.at(-1).submit, 'info');
});

test('answers and sections finished before the load are kept and saved', async () => {
  let arrive;
  get = () => new Promise((r) => (arrive = r));
  store().start(user);
  store().setValue('sponsorName', 'Дорж');
  store().setValue('name', 'Бат-Эрдэнэ');
  store().complete(2, 4);
  arrive(saved);
  await settle();
  assert.equal(store().values.name, 'Бат-Эрдэнэ');
  assert.equal(store().values.housing, 'Дотуур байр');
  assert.deepEqual([...store().done].sort(), [0, 1, 2, 3]);
  assert.equal(puts.at(-1).answers.sponsorName, 'Дорж');
});

for (const opened of [true, false]) {
  test(`a new school replaces only its own answers (form ${opened ? 'already' : 'not yet'} opened)`, async () => {
    if (opened) {
      store().start(user);
      await settle();
    }
    store().start({ ...user, choice: { kind: 'school', schoolId: 'y', intake: 'Намар' } }, true);
    await settle();
    assert.equal(store().values.intake, 'Намар');
    assert.equal(store().values.name, 'Болд');
    assert.equal(puts.at(-1).answers.intake, 'Намар');
    assert.deepEqual([...puts.at(-1).done].sort(), [0, 1, 3]);
  });
}

test('a load that ends after sign-out changes nothing', async () => {
  let arrive;
  get = () => new Promise((r) => (arrive = r));
  store().start(user);
  store().reset();
  arrive(saved);
  await settle();
  assert.equal(store().started, false);
  assert.equal(puts.length, 0);
});

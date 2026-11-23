// Creates (or re-links) the three demo accounts shown on the login screen.
// Each becomes a real Supabase user + students row + Bitrix24 contact and deal, named "test …" so staff can delete them.
// No phone numbers on purpose: a made-up phone could match a real student's contact in Bitrix24.
//
// Usage (from the repo root):  node --env-file=frontend/.env supabase/scripts/seed-demo-accounts.mjs
// Safe to re-run: existing accounts sign in, and bitrix-link reuses the contact and deal it already made.
// Keep in sync with frontend/src/data/mock/users.ts (emails, password).

const url = process.env.EXPO_PUBLIC_SUPABASE_URL;
const key = process.env.EXPO_PUBLIC_SUPABASE_KEY;
if (!url || !key) throw new Error('Set EXPO_PUBLIC_SUPABASE_URL and EXPO_PUBLIC_SUPABASE_KEY (see frontend/.env)');

const PASSWORD = 'demo1234';
const demos = [
  { email: 'test.academy@example.com', firstName: 'test Тэмүүлэн', group: 'academy', applyFrom: 'mn', degree: 'ba' },
  { email: 'test.language@example.com', firstName: 'test Номин', group: 'language', applyFrom: 'mn', degree: 'ba' },
  { email: 'test.higher@example.com', firstName: 'test Анужин', group: 'higher', applyFrom: 'mn', degree: 'ba' },
];

async function post(path, body, token) {
  const res = await fetch(`${url}${path}`, {
    method: 'POST',
    headers: { apikey: key, 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: JSON.stringify(body),
  });
  return { status: res.status, data: await res.json().catch(() => ({})) };
}

for (const d of demos) {
  const meta = { first_name: d.firstName, group: d.group, apply_from: d.applyFrom, degree: d.degree };
  let { data } = await post('/auth/v1/signup', { email: d.email, password: PASSWORD, data: meta });
  if (!data.access_token) {
    ({ data } = await post('/auth/v1/token?grant_type=password', { email: d.email, password: PASSWORD }));
  }
  if (!data.access_token) {
    console.error(`${d.email}: could not sign up or sign in`, data.error_code ?? data.msg ?? data);
    continue;
  }
  const link = await post('/functions/v1/bitrix-link', d, data.access_token);
  console.log(`${d.email} (${d.firstName}) → HTTP ${link.status}`, link.data);
}

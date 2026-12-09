// Which server the web app talks to.
//
// - The Cloudflare Worker (today's live site and `npm run dev`): the app is served at / and calls /api/*.
// - The Go API (`npm run build:go`, `npm run dev:go`): the app is served at /admin by the Go API itself and
//   calls /admin/v1/*. Staff sign in with Bitrix24 (cookies), and app-admin screens call the real /admin/v1
//   routes as the signed-in person, with no service account in between.
//
// The screens keep writing the Worker's /api/... paths; goPath() turns each into its Go route. When the Worker
// is deleted (phase 5 of the migration), the screens switch to the Go paths and this table goes away.
export const GO = import.meta.env.VITE_BACKEND === 'go';

/** Where the app lives: the router's basename and the prefix of links into it. */
export const BASE = GO ? '/admin' : '';

/** A path inside the app ("/r/2/101") as a full URL path ("/admin/r/2/101"). */
export const appHref = (p: string) => BASE + p;

/** The Bitrix24 sign-in that lets the dashboard make changes as this person. */
export const bitrixSignInHref = (next = '/') =>
  GO ? `/v1/auth/staff/bitrix/start?next=${encodeURIComponent(next)}` : '/auth/bitrix/start';

const APP_ADMIN: [RegExp, string][] = [
  [/^\/api\/app\/(access|record\/)/, '/admin/v1/crm/app/$1'],
  [/^\/api\/app\/training\/classes\//, '/admin/v1/training/classes/'],
  [/^\/api\/app\/training(\/|$|\?)/, '/v1/training/courses$1'], // read-only course list, public in the API
  [/^\/api\/app\/conversations/, '/admin/v1/chat/conversations'],
  [/^\/api\/app\/students\?(.*)$/, '/admin/v1/students?$1'],
  [/^\/api\/app\//, '/admin/v1/'], // posts, announcements, groups, packages, schools, students/{id}/relink
  [/^\/api\/admin\/staff/, '/admin/v1/staff'],
  [/^\/api\//, '/admin/v1/crm/'],
];

/** The Go route for a Worker path ("/api/record/2/5" → "/admin/v1/crm/record/2/5"). */
export function goPath(p: string): string {
  for (const [re, to] of APP_ADMIN) if (re.test(p)) return p.replace(re, to);
  return p;
}

/** Go: end the sign-in (clears both cookies) and show the sign-in screen. */
export async function signOut() {
  await fetch('/v1/auth/staff/logout', { method: 'POST', credentials: 'same-origin', headers: { 'x-requested-with': 'eduline-admin' } }).catch(() => undefined);
  window.location.assign(appHref('/'));
}

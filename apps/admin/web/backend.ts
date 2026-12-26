// The server behind the web app: the Go API (backend/), which serves the built app at /admin and answers
// /admin/v1/* (and /v1/auth/staff/* for sign-in). Staff sign in with Bitrix24 or, outside production, a password;
// the session lives in cookies.
//
// The screens write short paths (/api/record/2/5, /api/app/posts); goPath() turns each into its Go route, so a
// route can move in the API without touching every screen.

/** Where the app lives: the router's basename and the prefix of links into it. */
export const BASE = '/admin';

/** A path inside the app ("/r/2/101") as a full URL path ("/admin/r/2/101"). */
export const appHref = (p: string) => BASE + p;

/** The Bitrix24 sign-in that lets the dashboard make changes as this person. */
export const bitrixSignInHref = (next = '/') => `/v1/auth/staff/bitrix/start?next=${encodeURIComponent(next)}`;

const APP_ADMIN: [RegExp, string][] = [
  [/^\/api\/app\/(access|status|record\/)/, '/admin/v1/crm/app/$1'],
  [/^\/api\/app\/conversations/, '/admin/v1/chat/conversations'],
  [/^\/api\/app\/students\?(.*)$/, '/admin/v1/students?$1'],
  [/^\/api\/app\//, '/admin/v1/'], // posts, announcements, groups, packages, schools, training, students/{id}/relink
  [/^\/api\/admin\/staff/, '/admin/v1/staff'],
  [/^\/api\/finance\//, '/admin/v1/finance/'], // Санхүү: payroll, bonuses, budget requests, reports
  [/^\/api\/timeclock\//, '/admin/v1/timeclock/'], // Цаг бүртгэл: clock in and out
  [/^\/api\/(settings|change-requests)(\/|\?|$)/, '/admin/v1/$1$2'], // Тохиргоо → Дүрэм, Зөвшөөрөл
  [/^\/api\/social\//, '/admin/v1/social/'], // Facebook and Instagram chats
  [/^\/api\/files(\/|\?|$)/, '/admin/v1/files$1'], // Internal file system (Cloud.mn S3 + Postgres)
  [/^\/api\//, '/admin/v1/crm/'],
];

/** The Go route for a screen's path ("/api/record/2/5" → "/admin/v1/crm/record/2/5"). */
export function goPath(p: string): string {
  for (const [re, to] of APP_ADMIN) if (re.test(p)) return p.replace(re, to);
  return p;
}

/** Go: end the sign-in (clears both cookies) and show the sign-in screen. */
export async function signOut() {
  await fetch('/v1/auth/staff/logout', { method: 'POST', credentials: 'same-origin', headers: { 'x-requested-with': 'eduline-admin' } }).catch(() => undefined);
  window.location.assign(appHref('/'));
}

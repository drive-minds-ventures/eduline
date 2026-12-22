import * as WebBrowser from 'expo-web-browser';

import { api } from '@/lib/api';

/** The published policy: apps/landing-page/privacy.html. */
export const PRIVACY_URL = 'https://app.eduline.mn/privacy.html';
/** The policy's effective date. Change it with the page's date, so new sign-ups record which text they agreed to. */
export const PRIVACY_VERSION = '2026-12-13';

export function openPrivacyPolicy() {
  void WebBrowser.openBrowserAsync(PRIVACY_URL).catch(() => undefined);
}

/** Records the sign-up answers (app.consents). The API takes them only once the account has a profile. */
export async function recordConsents(answers: { privacy: boolean; marketing?: boolean }) {
  await api('/v1/me/consents', { method: 'POST', body: { kind: 'privacy', version: PRIVACY_VERSION, granted: answers.privacy } });
  if (answers.marketing !== undefined) {
    await api('/v1/me/consents', { method: 'POST', body: { kind: 'marketing', version: PRIVACY_VERSION, granted: answers.marketing } });
  }
}

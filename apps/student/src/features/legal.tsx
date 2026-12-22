import * as WebBrowser from 'expo-web-browser';

import { api } from '@/lib/api';
import { palette } from '@/theme';
import { Text } from '@/ui';

// The pages are apps/landing-page/{privacy,terms,support}.html. Each version is the page's effective date: change it
// with the page, so a new sign-up records which text it agreed to.
const PRIVACY = { url: 'https://app.eduline.mn/privacy.html', version: '2026-12-13' };
const TERMS = { url: 'https://app.eduline.mn/terms.html', version: '2026-12-22' };

function open(url: string) {
  void WebBrowser.openBrowserAsync(url).catch(() => undefined);
}

export const openPrivacyPolicy = () => open(PRIVACY.url);
export const openTerms = () => open(TERMS.url);
export const openSupport = () => open('https://app.eduline.mn/support.html');

/** Records the sign-up answers (app.consents). The API takes them only once the account has a profile. */
export async function recordConsents(answers: { accepted: boolean; marketing?: boolean }) {
  const post = (kind: string, version: string, granted: boolean) =>
    api('/v1/me/consents', { method: 'POST', body: { kind, version, granted } });
  // One tick accepts both documents; each is recorded with its own version.
  await post('terms', TERMS.version, answers.accepted);
  await post('privacy', PRIVACY.version, answers.accepted);
  if (answers.marketing !== undefined) await post('marketing', PRIVACY.version, answers.marketing);
}

/** The label of the required sign-up tick, with both documents' links. */
export function LegalConsentLabel() {
  return (
    <Text variant="body">
      <Text variant="bodyStrong" color="link" accessibilityRole="link" onPress={openTerms}>
        Үйлчилгээний нөхцөл
      </Text>
      ,{' '}
      <Text variant="bodyStrong" color="link" accessibilityRole="link" onPress={openPrivacyPolicy}>
        нууцлалын бодлого
      </Text>
      -той танилцаж, хувийн мэдээллээ Eduline-д боловсруулуулахыг зөвшөөрч байна.{' '}
      <Text variant="bodyStrong" color={palette.redDeep}>
        *
      </Text>
    </Text>
  );
}

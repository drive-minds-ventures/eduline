import { Redirect, Stack } from 'expo-router';
import { useEffect, useState } from 'react';

import { api } from '@/lib/api';
import { colors } from '@/theme';

/**
 * Admin dashboard (Module 7), served mainly on web (`npx expo start --web` → /admin).
 * Only staff get in: GET /admin/v1/me answers 403 for everyone else, so the server is the guard;
 * this redirect is only for UX. Screens per module go under src/app/admin/<module>.tsx, with their
 * logic in src/features/admin/<module>/.
 */
export default function AdminLayout() {
  const [state, setState] = useState<'loading' | 'ok' | 'denied'>('loading');

  useEffect(() => {
    api('/admin/v1/me')
      .then(() => setState('ok'))
      .catch(() => setState('denied'));
  }, []);

  if (state === 'loading') return null;
  if (state === 'denied') return <Redirect href="/" />;
  return <Stack screenOptions={{ contentStyle: { backgroundColor: colors.background } }} />;
}

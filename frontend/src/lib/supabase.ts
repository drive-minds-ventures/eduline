import AsyncStorage from '@react-native-async-storage/async-storage';
import { createClient } from '@supabase/supabase-js';
import { AppState, Platform } from 'react-native';

const url = process.env.EXPO_PUBLIC_SUPABASE_URL;
const key = process.env.EXPO_PUBLIC_SUPABASE_KEY;

if (!url || !key) {
  throw new Error('EXPO_PUBLIC_SUPABASE_URL and EXPO_PUBLIC_SUPABASE_KEY must be set (frontend/.env).');
}

/**
 * The one Supabase client. Uses the publishable key, so it can only do what RLS allows.
 * Bitrix24 is never called from the app: the `bitrix-link` edge function holds that secret.
 * The session (access + refresh token) is kept in AsyncStorage so students stay signed in.
 */
export const supabase = createClient(url, key, {
  auth: {
    // AsyncStorage touches `window` on web during static rendering; only pass it where it works.
    ...(Platform.OS !== 'web' || typeof window !== 'undefined' ? { storage: AsyncStorage } : {}),
    autoRefreshToken: true,
    persistSession: true,
    detectSessionInUrl: false,
  },
});

// Refresh tokens only while the app is in the foreground.
if (Platform.OS !== 'web') {
  AppState.addEventListener('change', (state) => {
    if (state === 'active') supabase.auth.startAutoRefresh();
    else supabase.auth.stopAutoRefresh();
  });
}

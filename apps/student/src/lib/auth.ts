import AsyncStorage from '@react-native-async-storage/async-storage';
import { createApiClient, type TokenStorage } from '@eduline/api';
import Constants from 'expo-constants';
import { Platform } from 'react-native';

export type { Tokens } from '@eduline/api';

/**
 * Session for the Eduline API, using the shared client in packages/api (also used by apps/admin).
 * Tokens persist in AsyncStorage so students stay signed in after a restart.
 * TODO: move the refresh token to expo-secure-store (Keychain / Keystore) on native.
 */

/**
 * API base URL. EXPO_PUBLIC_API_URL wins. In development without it, use the machine running Metro
 * (so a phone on the same Wi-Fi reaches the API on port 8080 without editing .env).
 */
export const API_URL = (() => {
  const fromEnv = process.env.EXPO_PUBLIC_API_URL;
  if (fromEnv) return fromEnv.replace(/\/$/, '');
  const host = Constants.expoConfig?.hostUri?.split(':')[0];
  if (__DEV__ && host && Platform.OS !== 'web') return `http://${host}:8080`;
  return 'http://localhost:8080';
})();

// AsyncStorage touches `window` during web static rendering; keep nothing there.
const canStore = Platform.OS !== 'web' || typeof window !== 'undefined';
const storage: TokenStorage = canStore
  ? {
      get: (k) => AsyncStorage.getItem(k),
      set: (k, v) => AsyncStorage.setItem(k, v),
      remove: (k) => AsyncStorage.removeItem(k),
    }
  : { get: () => null, set: () => {}, remove: () => {} };

export const client = createApiClient({ baseUrl: API_URL, storage, storageKey: 'eduline.auth.v1' });

export const { setTokens, hasSession, onSignedOut, getAccessToken, refresh } = client;
export const signOut = client.logout;

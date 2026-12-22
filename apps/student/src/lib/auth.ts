import AsyncStorage from '@react-native-async-storage/async-storage';
import { createApiClient, type TokenStorage } from '@eduline/api';
import { requireOptionalNativeModule } from 'expo';
import Constants from 'expo-constants';
import type * as SecureStoreModule from 'expo-secure-store';
import * as Updates from 'expo-updates';
import { Platform } from 'react-native';

export type { Tokens } from '@eduline/api';

/**
 * Session for the Eduline API, using the shared client in packages/api (also used by apps/admin).
 * Tokens persist so students stay signed in after a restart: in expo-secure-store on native, AsyncStorage on web.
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

/** A store build. Test-only screens (demo-account pickers) stay out: production has no demo accounts. */
export const IS_PRODUCTION = API_URL === 'https://api.eduline.mn';

// Keychain / Keystore on native. A build made before expo-secure-store was added has no such module (an OTA update
// with the same app version reaches it), so it is loaded only when present; without it tokens stay in AsyncStorage.
const secure: typeof SecureStoreModule | null =
  Platform.OS !== 'web' && requireOptionalNativeModule('ExpoSecureStore')
    ? // eslint-disable-next-line @typescript-eslint/no-require-imports -- importing it on such a build would throw
      (require('expo-secure-store') as typeof SecureStoreModule)
    : null;

// AsyncStorage touches `window` during web static rendering; keep nothing there.
const canStore = Platform.OS !== 'web' || typeof window !== 'undefined';
const storage: TokenStorage = secure
  ? {
      get: async (k) => {
        const v = await secure.getItemAsync(k);
        if (v !== null) return v;
        // A sign-in from before the move: move it, so the student stays signed in.
        const old = await AsyncStorage.getItem(k);
        if (old !== null) {
          await secure.setItemAsync(k, old);
          await AsyncStorage.removeItem(k);
        }
        return old;
      },
      set: (k, v) => secure.setItemAsync(k, v),
      remove: async (k) => {
        await secure.deleteItemAsync(k);
        await AsyncStorage.removeItem(k);
      },
    }
  : canStore
    ? {
        get: (k) => AsyncStorage.getItem(k),
        set: (k, v) => AsyncStorage.setItem(k, v),
        remove: (k) => AsyncStorage.removeItem(k),
      }
    : { get: () => null, set: () => {}, remove: () => {} };

/**
 * This build, sent with every request (backend platform/appversion). The server keeps serving older builds for
 * months and can tell one that is too old to update (features/appUpdate); see "Old app versions" in AGENTS.md.
 */
export const APP_VERSION = Constants.expoConfig?.version ?? '';
const buildHeaders: Record<string, string> = APP_VERSION
  ? {
      'X-App-Version': APP_VERSION,
      'X-App-Platform': Platform.OS,
      ...(Updates.updateId ? { 'X-App-Update': Updates.updateId } : {}),
    }
  : {};

export const client = createApiClient({ baseUrl: API_URL, storage, storageKey: 'eduline.auth.v1', headers: buildHeaders });

export const { setTokens, hasSession, onSignedOut, onUpdateRequired, getAccessToken, refresh } = client;
export const signOut = client.logout;
